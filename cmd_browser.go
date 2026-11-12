//go:build windows

package main

// chen browser: a walk window that hosts a foreign browser window.
//
// The browser is started by chen with its own profile, so nothing touches the
// user's session. Then its top-level window is reparented into a walk
// CustomWidget. Two things need work beyond the raw SetParent:
//
//   - The browser keeps its own drawn title bar. Hiding it works by moving the
//     child up by the height of its NonClientView, which the host clips away.
//     The height is measured through UIA, because Chromium draws the caption
//     inside its client area and GetClientRect cannot see it.
//   - The child has to follow every resize of the widget.
//
// Measured 12.11.2026: page visible, NVDA could type into a field of the
// embedded page, UIA reached Document RootWebArea at depth 16 (202 nodes).

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"github.com/spf13/cobra"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

var browserFlags struct {
	url     string
	exe     string
	title   string
	width   int
	height  int
	profile string
	keep    bool
	frame   bool
	attach  int
	overlay bool
	plain   bool
}

func newBrowserCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "browser",
		Short: "Open a browser inside a chen window",
		Long: `Start a Chromium-based browser with its own profile and embed its window
in a walk window, so the page lives inside a chen window instead of beside it.

The browser must support --app and --user-data-dir: Chrome, Edge, Chromium and
the Playwright builds all do. Nothing is written to the normal browser profile.

The embedded window keeps working for a screen reader: the UIA tree of the page
stays reachable, and keys typed into a field go through. The browser's own title
bar is clipped away; the caption height is measured through UIA.

  chen browser --url https://example.org
  chen browser --url file:///C:/Temp/probe.html --size 1000x700
  chen browser --url https://example.org --exe "C:\...\chrome.exe" --keep

Closing the chen window closes the browser, unless --keep is given.`,
		Example: `  chen browser --url https://example.org
  chen browser --url file:///C:/Temp/probe.html --frame`,
		RunE: func(c *cobra.Command, args []string) error {
			return runBrowser()
		},
	}
	f := cmd.Flags()
	f.StringVar(&browserFlags.url, "url", "", "page to open (required)")
	f.StringVar(&browserFlags.exe, "exe", "", "browser binary; default is the first Chrome, Edge or Chromium found")
	f.StringVar(&browserFlags.title, "title", "", "window title; default is the page URL")
	f.IntVar(&browserFlags.width, "width", 1100, "window width in pixels")
	f.IntVar(&browserFlags.height, "height", 760, "window height in pixels")
	f.StringVar(&browserFlags.profile, "profile", "", "profile directory; default is a fresh one under the temp folder")
	f.BoolVar(&browserFlags.keep, "keep", false, "leave the browser running when the window closes")
	f.BoolVar(&browserFlags.frame, "frame", false, "keep the browser's own title bar instead of clipping it")
	f.BoolVar(&browserFlags.overlay, "overlay", false, "keep the browser window separate and only lay it over the widget; keeps the page readable for chen")
	f.BoolVar(&browserFlags.plain, "plain", false, "parent the browser directly into the widget, without a clip window")
	f.IntVar(&browserFlags.attach, "attach", 0, "embed the window of this running process instead of starting one")
	return cmd
}

var browserProcess *exec.Cmd
var browserCaption int32

func runBrowser() error {
	if browserFlags.url == "" && browserFlags.attach == 0 {
		return fmt.Errorf("browser: --url is required")
	}
	exe := browserFlags.exe
	if exe == "" {
		var err error
		exe, err = findBrowserExe()
		if err != nil {
			return err
		}
	}
	if _, err := os.Stat(exe); err != nil {
		return fmt.Errorf("browser: %s not found", exe)
	}

	profile := browserFlags.profile
	if profile == "" {
		profile = filepath.Join(os.TempDir(), fmt.Sprintf("chen-browser-%d", os.Getpid()))
	}

	args := []string{
		"--user-data-dir=" + profile,
		"--no-first-run",
		"--no-default-browser-check",
		// chen wants the tree: without this Chromium builds its accessibility
		// tree only on demand, and the page stayed invisible to chen even
		// though it painted (measured 12.11.2026: BrowserView empty, 19 nodes).
		"--force-renderer-accessibility",
		// Chromium marks windows it thinks are covered as occluded and then
		// stops drawing and exposing them. Inside a host window that guess goes
		// wrong, so the calculation is off.
		"--disable-features=CalculateNativeWinOcclusion",
		"--app=" + browserFlags.url,
		fmt.Sprintf("--window-size=%d,%d", browserFlags.width, browserFlags.height),
	}
	pid := int32(browserFlags.attach)
	if pid == 0 {
		browserProcess = exec.Command(exe, args...)
		if err := browserProcess.Start(); err != nil {
			return fmt.Errorf("browser: start: %w", err)
		}
		pid = int32(browserProcess.Process.Pid)
	} else {
		browserFlags.keep = true
	}

	child, err := waitForWindow(pid, 20*time.Second)
	if err != nil {
		browserProcess.Process.Kill()
		return err
	}
	// Let the page finish its first layout as a normal window. Chromium builds
	// the accessibility tree for a top-level window; the page area stayed empty
	// in chen's read when the window was reparented too early (measured
	// 12.11.2026: 19 nodes, no RootWebArea).
	time.Sleep(3 * time.Second)

	title := browserFlags.title
	if title == "" {
		title = browserFlags.url
	}

	var mw *walk.MainWindow
	var host *walk.CustomWidget
	var foreign win.HWND
	var clip win.HWND

	place := func() {
		if foreign == 0 || host == nil {
			return
		}
		var r win.RECT
		if !win.GetClientRect(host.Handle(), &r) {
			return
		}
		if debugBrowser() {
			fmt.Fprintf(os.Stderr, "debug place: client=%dx%d\n", r.Right, r.Bottom)
		}
		logo := int32(0)
		if !browserFlags.frame {
			logo = browserCaption
		}
		// The browser is shifted up by its own caption height. That shift goes
		// on a plain container window, never on the browser: Chromium corrects
		// its own bounds when it sits at a negative position and ends up with
		// double height (measured 12.11.2026: 1084 became 2214).
		if browserFlags.overlay {
			var top win.POINT
			top.X, top.Y = 0, 0
			win.ClientToScreen(host.Handle(), &top)
			win.SetWindowPos(foreign, win.HWND_TOP, top.X, top.Y-logo, r.Right, r.Bottom+logo,
				win.SWP_SHOWWINDOW)
			return
		}
		if browserFlags.plain {
			win.SetWindowPos(foreign, 0, 0, -logo, r.Right, r.Bottom+logo,
				win.SWP_NOZORDER|win.SWP_FRAMECHANGED|win.SWP_SHOWWINDOW)
			return
		}
		win.SetWindowPos(clip, 0, 0, -logo, r.Right, r.Bottom+logo,
			win.SWP_NOZORDER|win.SWP_FRAMECHANGED|win.SWP_SHOWWINDOW)
		win.SetWindowPos(foreign, 0, 0, 0, r.Right, r.Bottom+logo,
			win.SWP_NOZORDER|win.SWP_FRAMECHANGED|win.SWP_SHOWWINDOW)
	}

	ui := MainWindow{
		AssignTo: &mw,
		Title:    title,
		Size:     Size{Width: browserFlags.width, Height: browserFlags.height},
		Layout:   VBox{MarginsZero: true},
		Children: []Widget{
			CustomWidget{
				AssignTo:            &host,
				ClearsBackground:    true,
				InvalidatesOnResize: true,
				Paint: func(canvas *walk.Canvas, update walk.Rectangle) error {
					return nil
				},
				OnSizeChanged: func() { place() },
			},
		},
	}
	if err := ui.Create(); err != nil {
		stopBrowser()
		return fmt.Errorf("browser: create window: %w", err)
	}

	foreign = child
	browserCaption = captionHeight(child, pid)

	if browserFlags.overlay {
		// The browser stays a top-level window of its own process. Chromium
		// exposes the page tree only for such a window; as a child it keeps
		// quiet (measured 12.11.2026: 19 nodes, no RootWebArea).
		ex := win.GetWindowLongPtr(foreign, win.GWL_EXSTYLE)
		win.SetWindowLongPtr(foreign, win.GWL_EXSTYLE, ex|win.WS_EX_TOOLWINDOW)
		browserCaption = 0
		place()
		mw.SizeChanged().Attach(func() { place() })
		mw.BoundsChanged().Attach(func() { place() })
		mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
			if !browserFlags.keep {
				stopBrowser()
			}
		})
		mw.Run()
		return nil
	}

	parent := host.Handle()
	if !browserFlags.plain {
		class, _ := syscall.UTF16PtrFromString("STATIC")
		clip = win.CreateWindowEx(0, class, nil,
			win.WS_CHILD|win.WS_VISIBLE|win.WS_CLIPCHILDREN, 0, 0, 100, 100,
			host.Handle(), 0, win.GetModuleHandle(nil), nil)
		if clip == 0 {
			stopBrowser()
			return fmt.Errorf("browser: could not create the clip window")
		}
		parent = clip
	}

	style := win.GetWindowLongPtr(foreign, win.GWL_STYLE)
	style &^= win.WS_POPUP | win.WS_CAPTION | win.WS_THICKFRAME
	style |= win.WS_CHILD | win.WS_VISIBLE
	win.SetWindowLongPtr(foreign, win.GWL_STYLE, style)
	win.SetParent(foreign, parent)
	place()
	go wakeAccessibility(foreign, 15)

	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if !browserFlags.keep {
			stopBrowser()
		}
	})
	mw.Run()
	return nil
}

func debugBrowser() bool {
	return os.Getenv("CHEN_BROWSER_DEBUG") != ""
}

func stopBrowser() {
	if browserProcess == nil || browserProcess.Process == nil {
		return
	}
	// The started process is the browser's main process; killing it takes the
	// renderers with it because Chromium watches its parent.
	browserProcess.Process.Kill()
}

// waitForWindow looks for a top-level window of the process through UIA, which
// is already set up for this command.
func waitForWindow(pid int32, limit time.Duration) (win.HWND, error) {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		time.Sleep(300 * time.Millisecond)
		elem := firstWindowOfProcess(uiaRoot, uiaWalker, pid)
		if elem == nil {
			continue
		}
		h, err := elem.Get_CurrentNativeWindowHandle()
		elem.Release()
		if err == nil && h != 0 {
			return win.HWND(h), nil
		}
	}
	return 0, fmt.Errorf("browser: no window of the started browser appeared")
}

// captionHeight returns the height of the browser's own title bar.
//
// Chromium draws that bar inside its client area, so GetClientRect cannot see
// it. The honest source is the rectangle of the page area: everything above the
// BrowserView is caption. Measuring the NonClientView instead gives the whole
// frame and throws the geometry off (measured 12.11.2026: 753 px instead of 46,
// the child window ended up at double height).
func captionHeight(handle win.HWND, pid int32) int32 {
	root := firstWindowOfProcess(uiaRoot, uiaWalker, pid)
	if root == nil {
		return 0
	}
	defer root.Release()

	var wr win.RECT
	if !win.GetWindowRect(handle, &wr) {
		return 0
	}
	top, ok := topOfClass(root, "BrowserView", 6)
	if !ok {
		return 0
	}
	logo := top - wr.Top
	if logo < 0 || logo > 400 {
		return 0
	}
	return logo
}

// topOfClass walks down a few levels and returns the smallest top of an element
// with the given class name, which is the page area.
func topOfClass(e *wa.IUIAutomationElement, class string, depth int) (int32, bool) {
	if depth <= 0 || e == nil {
		return 0, false
	}
	var best int32
	found := false
	for ch, err := uiaWalker.GetFirstChildElement(e); err == nil && ch != nil; {
		if cls, cerr := ch.Get_CurrentCurrentClassName(); cerr == nil && strings.EqualFold(cls, class) {
			if r, rerr := ch.Get_CurrentBoundingRectangle(); rerr == nil {
				if top := int32(r.Top); !found || top < best {
					best = top
					found = true
				}
			}
		}
		if deeper, ok := topOfClass(ch, class, depth-1); ok && (!found || deeper < best) {
			best = deeper
			found = true
		}
		next, nerr := uiaWalker.GetNextSiblingElement(ch)
		ch.Release()
		if nerr != nil {
			break
		}
		ch = next
	}
	return best, found
}

// IID_IAccessible, from oleacc.h. Asking for it through
// AccessibleObjectFromWindow is the same request a screen reader makes, and it
// is what tells Chromium to build its accessibility tree.
var IID_IAccessible = &ole.GUID{0x618736e0, 0x3c3d, 0x11cf,
	[8]byte{0x81, 0x0c, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}

// wakeAccessibility asks the renderer for its tree. Chromium builds the
// accessibility tree on demand; inside a foreign host the demand never arrives,
// so the page stayed invisible to chen while it painted (measured 12.11.2026).
func wakeAccessibility(browser win.HWND, attempts int) {
	for i := 0; i < attempts; i++ {
		render := childWindowOfClass(uintptr(browser), "Chrome_RenderWidgetHostHWND")
		if render != 0 {
			var punk unsafe.Pointer
			hr, _, _ := procAccessibleFromWindow.Call(
				render,
				uintptr(objidClient),
				uintptr(unsafe.Pointer(IID_IAccessible)),
				uintptr(unsafe.Pointer(&punk)))
			if hr == 0 && punk != nil {
				(*ole.IUnknown)(punk).Release()
				return
			}
		}
		time.Sleep(700 * time.Millisecond)
	}
}

// findBrowserExe looks in the usual places, newest version first.
func findBrowserExe() (string, error) {
	candidates := []string{
		`C:\Program Files\Google\Chrome\Application`,
		`C:\Program Files (x86)\Google\Chrome\Application`,
		`C:\Program Files (x86)\Microsoft\Edge\Application`,
		`C:\Program Files\Microsoft\Edge\Application`,
	}
	for _, dir := range candidates {
		// Chrome keeps chrome.exe beside the version folders on some builds and
		// inside them on others; check both, newest version first.
		if _, err := os.Stat(filepath.Join(dir, "chrome.exe")); err == nil {
			return filepath.Join(dir, "chrome.exe"), nil
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var versions []string
		for _, e := range entries {
			if e.IsDir() && e.Name() != "SetupMetrics" && e.Name() != "PlatformExperienceHelper" {
				if _, err := os.Stat(filepath.Join(dir, e.Name(), "chrome.exe")); err == nil {
					versions = append(versions, e.Name())
				}
			}
		}
		if len(versions) == 0 {
			continue
		}
		// names sort as versions here: dotted numbers only
		newest := versions[0]
		for _, v := range versions {
			if versionLess(newest, v) {
				newest = v
			}
		}
		return filepath.Join(dir, newest, "chrome.exe"), nil
	}
	return "", fmt.Errorf("browser: no Chrome or Edge found, give one with --exe")
}

func versionLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		na, _ := strconv.Atoi(pa[i])
		nb, _ := strconv.Atoi(pb[i])
		if na != nb {
			return na < nb
		}
	}
	return len(pa) < len(pb)
}
