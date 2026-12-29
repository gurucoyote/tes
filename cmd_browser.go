//go:build windows

//lint:file-ignore ST1001 the declarative DSL is imported dot-style on purpose

package main

// tes browser: a walk window that hosts a foreign browser window.
//
// The browser is started by tes with its own profile, so nothing touches the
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
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"github.com/spf13/cobra"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

// engineDebugPage prints what the page says, so a run can be checked without a
// screen. Only active with TES_BROWSER_DEBUG.
func engineDebugPage() {
	if !debugBrowser() || engineDriver == nil {
		return
	}
	go func() {
		time.Sleep(1500 * time.Millisecond)
		if title, err := engineDriver.pageTitle(); err != nil {
			fmt.Fprintln(os.Stderr, "debug webkit page:", err)
		} else {
			fmt.Fprintln(os.Stderr, "debug webkit page:", title)
		}
	}()
}

// engineDriver is the open pipe of the Playwright engine in use (WebKit,
// Firefox or Chromium over the DevTools pipe). It lives at package level
// because stopBrowser and the toolbar need it.
var engineDriver pageDriver

var browserFlags struct {
	url      string
	exe      string
	title    string
	width    int
	height   int
	profile  string
	keep     bool
	frame    bool
	attach   int
	overlay  bool
	toolbar  bool
	separate bool
	embed    bool
	plain    bool
	engine   string
	headless bool
}

func newBrowserCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "browser",
		Short: "Open a browser inside a tes window",
		Long: `Start a Chromium-based browser with its own profile and embed its window
in a walk window, so the page lives inside a tes window instead of beside it.

The browser must support --app and --user-data-dir: Chrome, Edge, Chromium and
the Playwright builds all do. Nothing is written to the normal browser profile.

The embedded window keeps working for a screen reader: the UIA tree of the page
stays reachable, and keys typed into a field go through. The browser's own title
bar is clipped away; the caption height is measured through UIA.

  tes browser --url https://example.org
  tes browser --url file:///C:/Temp/probe.html --width 1000 --height 700
  tes browser --url https://example.org --exe "C:\...\chrome.exe" --keep
  tes browser --url https://example.org --headless

Closing the tes window closes the browser, unless --keep is given.`,
		Example: `  tes browser --url https://example.org
  tes browser --url file:///C:/Temp/probe.html --frame`,
		Args: cobra.NoArgs,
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
	f.StringVar(&browserFlags.profile, "profile", "", "profile directory; default is tes-browser-profile under the temp folder")
	f.BoolVar(&browserFlags.keep, "keep", false, "leave the browser running when the window closes")
	f.BoolVar(&browserFlags.frame, "frame", false, "keep the browser's own title bar instead of clipping it")
	f.BoolVar(&browserFlags.separate, "separate", true, "leave the browser in its own window, which NVDA can read as a page")
	f.BoolVar(&browserFlags.embed, "embed", false, "put the browser into the tes window; NVDA reaches it only through object navigation")
	f.BoolVar(&browserFlags.toolbar, "toolbar", false, "show a bar with back, forward, reload and an address field above the page")
	f.BoolVar(&browserFlags.overlay, "overlay", false, "keep the browser window separate and only lay it over the widget; keeps the page readable for tes")
	f.BoolVar(&browserFlags.plain, "plain", false, "parent the browser directly into the widget, without a clip window")
	f.IntVar(&browserFlags.attach, "attach", 0, "embed the window of this running process instead of starting one")
	f.StringVar(&browserFlags.engine, "engine", "chromium", "browser engine: chromium over the DevTools port, chromium-pipe, or the Playwright builds firefox and webkit, which need --exe")
	f.BoolVar(&browserFlags.headless, "headless", false, "open no window at all: load the page for act and wk, until Ctrl+C or the end of tes")
	return cmd
}

// pipeEngine is a browser behind a pipe.
type pipeEngine interface {
	pageDriver
	attachPage() error
	ended() <-chan struct{}
}

func startEngine(exe, profile string, headless bool) (pipeEngine, error) {
	args := engineArgs(browserFlags.engine, profile, headless)
	switch browserFlags.engine {
	case "webkit":
		return startWebkit(exe, args)
	case "firefox":
		return startFirefox(exe, args)
	}
	return startChromiumPipe(exe, args)
}

// runHeadless keeps a browser without a window running for other tes calls.
// Chromium is driven over the pipe here as well: when tes ends, however it
// ends, the pipe closes and the browser quits. Nobody would see one that stayed.
func runHeadless(exe, profile string) error {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	drv, err := startEngine(exe, profile, true)
	if err != nil {
		return fmt.Errorf("browser: %w", err)
	}
	defer drv.close()
	if err := drv.attachPage(); err != nil {
		return fmt.Errorf("browser: page: %w", err)
	}
	if err := drv.navigate(browserFlags.url); err != nil {
		return fmt.Errorf("browser: %w", err)
	}
	if _, err := startRelay(drv, profile, nil); err != nil {
		return fmt.Errorf("browser: relay: %w", err)
	}
	defer os.Remove(filepath.Join(profile, relayFile))
	fmt.Printf("browser without a window: pid %d, profile %s\n", drv.pid(), profile)
	select {
	case <-stop:
		return nil
	case <-drv.ended():
		return fmt.Errorf("browser: the browser has ended")
	}
}

var browserProcess *os.Process

// firstShow is the state a browser is asked to open its window in. One that is
// going to be embedded must not take the foreground for the time before that.
// Chromium follows it only without --window-size and --window-position, and
// hidden is no choice: it shows and activates the window then
// (browser_window_state.cc, hwnd_message_handler.cc).
func firstShow() uint16 {
	if browserFlags.separate {
		return 0
	}
	return win.SW_SHOWNOACTIVATE
}

// park puts a window that will be embedded outside the screen until then.
func park(h win.HWND) {
	win.SetWindowPos(h, 0, -20000, -20000, 0, 0, win.SWP_NOSIZE|win.SWP_NOZORDER|win.SWP_NOACTIVATE)
}

var browserCaption int32

func runBrowser() error {
	if browserFlags.url == "" && browserFlags.attach == 0 {
		return fmt.Errorf("browser: --url is required")
	}

	if browserFlags.headless && (browserFlags.embed || browserFlags.overlay || browserFlags.toolbar ||
		browserFlags.keep || browserFlags.attach != 0) {
		return fmt.Errorf("browser: --headless has no window: not with --embed, --overlay, --toolbar, --keep or --attach")
	}

	if browserFlags.embed || browserFlags.overlay {
		browserFlags.separate = false
	}

	exe := browserFlags.exe
	if browserFlags.attach == 0 {
		if err := checkEngine(browserFlags.engine, exe); err != nil {
			return err
		}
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
	}

	profile := browserFlags.profile
	if profile == "" {
		// One fixed profile, not one per process: the actor has to find the
		// running browser again, and DevToolsActivePort lives in the profile
		// (measured 12.11.2026, tes-bx4).
		profile = filepath.Join(os.TempDir(), "tes-browser-profile")
	}

	if browserFlags.headless {
		return runHeadless(exe, profile)
	}

	var mw *walk.MainWindow
	var host *walk.CustomWidget
	var foreign win.HWND
	var cdp *cdpConn
	var browserPID int32
	var relayOpen bool

	// launch starts one browser window and leaves its handle in foreign.
	launch := func(url string) error {
		args := []string{
			"--user-data-dir=" + profile,
			"--no-first-run",
			"--no-default-browser-check",
			// tes wants the tree: without this Chromium builds its
			// accessibility tree only on demand, and the page stayed invisible
			// to tes even though it painted (measured 12.11.2026).
			"--force-renderer-accessibility",
			"--disable-features=CalculateNativeWinOcclusion",
			// Back, forward and reload go through the DevTools protocol, so the
			// live session survives. The port is picked by the browser and
			// written into DevToolsActivePort in the profile.
			"--remote-debugging-port=0",
			"--app=" + url,
		}
		if browserFlags.separate {
			args = append(args, fmt.Sprintf("--window-size=%d,%d", browserFlags.width, browserFlags.height))
		}
		var err error
		if browserProcess, err = startWindowed(exe, args, firstShow()); err != nil {
			return fmt.Errorf("browser: start: %w", err)
		}
		pid := int32(browserProcess.Pid)
		browserPID = pid
		child, err := waitForWindow(pid, 20*time.Second)
		if err != nil {
			stopBrowser()
			return err
		}
		if !browserFlags.separate {
			park(child)
		}
		// Let the page finish its first layout as a normal window.
		time.Sleep(2 * time.Second)
		foreign = child
		browserCaption = captionHeight(child, pid)
		cdp = nil
		if c, err := cdpAttach(profile, 6*time.Second); err == nil {
			cdp = c
		} else if debugBrowser() {
			fmt.Fprintln(os.Stderr, "debug cdp:", err)
		}
		if browserFlags.overlay && !browserFlags.separate {
			// The browser stays a top-level window: Chromium exposes the page
			// tree only for such a window (measured 12.11.2026: as a child it
			// ends at 19 nodes and no RootWebArea).
			ex := win.GetWindowLongPtr(foreign, win.GWL_EXSTYLE)
			win.SetWindowLongPtr(foreign, win.GWL_EXSTYLE, ex|win.WS_EX_TOOLWINDOW)
			browserCaption = 0
		}
		return nil
	}

	// launchEngine starts one of the Playwright engines. None of them answers
	// on a DevTools port: tes talks over the inherited pipe and creates the
	// page through it. The classic CDP path stays for standard Chrome and Edge.
	launchEngine := func(url string) error {
		drv, err := startEngine(exe, profile, false)
		if err != nil {
			return fmt.Errorf("browser: %s: %w", browserFlags.engine, err)
		}
		engineDriver = drv
		browserPID = drv.pid()
		parked := make(chan struct{})
		go func() {
			defer close(parked)
			if browserFlags.separate {
				return
			}
			if h, err := waitForWindow(drv.pid(), 30*time.Second); err == nil {
				park(h)
			}
		}()
		if err := drv.attachPage(); err != nil {
			stopBrowser()
			return fmt.Errorf("browser: %s page: %w", browserFlags.engine, err)
		}
		// Firefox and WebKit open the window together with the page.
		child, err := waitForWindow(drv.pid(), 30*time.Second)
		if err != nil {
			stopBrowser()
			return err
		}
		<-parked // or it would move the window out of the widget again
		if !browserFlags.separate {
			park(child)
		}
		foreign = child
		browserCaption = 0
		if err := drv.navigate(url); err != nil {
			// The window stays: it shows the error page, and the address can
			// be corrected.
			fmt.Fprintf(os.Stderr, "browser: %s: %v\n", browserFlags.engine, err)
		}
		if port, err := startRelay(drv, profile, func() { focusRenderer(foreign) }); err != nil {
			fmt.Fprintln(os.Stderr, "browser: tes wk cannot reach this window:", err)
		} else {
			relayOpen = true
			if debugBrowser() {
				fmt.Fprintln(os.Stderr, "debug relay: port", port)
			}
		}
		if debugBrowser() {
			time.Sleep(2 * time.Second)
			if title, err := drv.pageTitle(); err != nil {
				fmt.Fprintln(os.Stderr, "debug page:", err)
			} else {
				fmt.Fprintln(os.Stderr, "debug page:", title)
			}
		}
		return nil
	}

	title := browserFlags.title
	if title == "" {
		title = browserFlags.url
	}

	place := func() {
		if debugBrowser() {
			fmt.Fprintf(os.Stderr, "debug place: foreign=%v host=%v\n", foreign, host != nil)
		}
		if foreign == 0 || host == nil || browserFlags.separate {
			return // a separate window is the user's to place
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
			// The widget's own screen rectangle, straight from Windows. Asking
			// ClientToScreen for the same point came back as 0,0 and the
			// browser landed in the screen corner (measured 12.11.2026).
			var wr win.RECT
			if !win.GetWindowRect(host.Handle(), &wr) {
				return
			}
			// This runs again and again, so it must neither activate the
			// browser nor lift it over the window the user works in.
			flags := uint32(win.SWP_NOACTIVATE | win.SWP_SHOWWINDOW)
			if front := foregroundWindow(); front != uintptr(mw.Handle()) && front != uintptr(foreign) {
				flags |= win.SWP_NOZORDER
			}
			win.SetWindowPos(foreign, win.HWND_TOP, wr.Left, wr.Top-logo,
				wr.Right-wr.Left, wr.Bottom-wr.Top+logo, flags)
			return
		}
		// Child mode: the caption is stripped, so the browser fills the widget
		// from 0,0. A negative offset is what broke both the size (Chromium
		// recalculates) and the accessibility tree.
		win.SetWindowPos(foreign, 0, 0, 0, r.Right, r.Bottom,
			win.SWP_NOZORDER|win.SWP_NOACTIVATE|win.SWP_FRAMECHANGED|win.SWP_SHOWWINDOW)
	}

	// restorePageFocus gives the keyboard focus back to the page after walk has
	// taken it. walk's layout calls focusFirstCandidateDescendant whenever
	// win.GetFocus() is 0, and for a focused child of another process it is 0 on
	// walk's own thread, so every layout pulled the focus out of the page (walk
	// layout.go:326-333, read in the source on 16.11.2026, tes-dcz). The short
	// delay lets walk's deferred focus call run first; nothing happens unless
	// tes's window is in front.
	var lastPageFocus time.Time
	restorePageFocus := func() {
		if browserFlags.separate || foreign == 0 {
			return
		}
		if time.Since(lastPageFocus) < 150*time.Millisecond {
			return
		}
		lastPageFocus = time.Now()
		go func() {
			time.Sleep(120 * time.Millisecond)
			if !foreignWindowInFront(foreign) {
				return
			}
			focusRenderer(foreign)
		}()
	}

	// The bar keeps its own history: back and forward reopen a page from the
	// list instead of restoring a live session. Chromium's own buttons are not
	// reachable in app mode, and without a debugging port tes cannot ask the
	// browser to go back.
	var settle, adopt func()
	history := []string{}
	pos := -1
	if browserFlags.url != "" {
		history = []string{browserFlags.url}
		pos = 0
	}

	startAt := func(url string) {
		stopBrowser()
		var err error
		if browserFlags.engine != "chromium" && browserFlags.engine != "" {
			err = launchEngine(url)
		} else {
			err = launch(url)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return
		}
		if !browserFlags.separate && !browserFlags.overlay {
			adopt()
		}
		settle()
	}

	// refreshAddress is set below, once the bar exists.
	var refreshAddress func()

	goTo := func(url string) {
		if url == "" {
			return
		}
		// The page may have moved on by a link, so the same address again is
		// an order like any other.
		if pos < 0 || history[pos] != url {
			history = append(history[:pos+1], url)
			pos = len(history) - 1
		}
		if cdp != nil {
			if err := cdp.navigate(url); err != nil {
				fmt.Fprintln(os.Stderr, "browser:", err)
			}
			go func() {
				time.Sleep(1200 * time.Millisecond)
				focusRenderer(foreign)
			}()
			return
		}
		if engineDriver != nil {
			// WebKit keeps its page: no restart, navigate in place.
			if err := engineDriver.navigate(url); err != nil {
				fmt.Fprintln(os.Stderr, "browser:", err)
			}
			engineDebugPage()
			go func() {
				time.Sleep(1200 * time.Millisecond)
				focusRenderer(foreign)
				refreshAddress()
			}()
			return
		}
		startAt(url)
	}

	var address *walk.LineEdit
	refreshAddress = func() {
		if address == nil {
			return
		}
		go func() {
			time.Sleep(400 * time.Millisecond)
			href := ""
			if cdp != nil {
				href = cdp.href()
			} else if engineDriver != nil {
				if h, err := engineDriver.href(); err == nil {
					href = h
				}
			}
			if href != "" && mw != nil {
				mw.Synchronize(func() { address.SetText(href) })
			}
		}()
	}
	children := []Widget{}
	if browserFlags.toolbar {
		children = append(children, Composite{
			Layout: HBox{},
			Children: []Widget{
				PushButton{Text: "Back", OnClicked: func() {
					if cdp != nil {
						cdp.eval("history.back()")
						refreshAddress()
						return
					}
					if engineDriver != nil {
						engineDriver.evalJS("history.back()")
						refreshAddress()
						engineDebugPage()
						return
					}
					if pos > 0 {
						pos--
						startAt(history[pos])
						if address != nil {
							address.SetText(history[pos])
						}
					}
				}},
				PushButton{Text: "Forward", OnClicked: func() {
					if cdp != nil {
						cdp.eval("history.forward()")
						refreshAddress()
						return
					}
					if engineDriver != nil {
						engineDriver.evalJS("history.forward()")
						refreshAddress()
						engineDebugPage()
						return
					}
					if pos >= 0 && pos < len(history)-1 {
						pos++
						startAt(history[pos])
						if address != nil {
							address.SetText(history[pos])
						}
					}
				}},
				PushButton{Text: "Neu laden", OnClicked: func() {
					if cdp != nil {
						cdp.eval("location.reload()")
						return
					}
					if engineDriver != nil {
						engineDriver.evalJS("location.reload()")
						refreshAddress()
						engineDebugPage()
						return
					}
					if pos >= 0 {
						startAt(history[pos])
					}
				}},
				LineEdit{
					AssignTo:      &address,
					Text:          browserFlags.url,
					StretchFactor: 1,
					OnKeyDown: func(key walk.Key) {
						if key == walk.KeyReturn && address != nil {
							goTo(address.Text())
						}
					},
				},
				PushButton{Text: "Open", OnClicked: func() {
					if address != nil {
						goTo(address.Text())
					}
				}},
				// Somebody who lost the page puts the focus back into it without
				// touching the mouse.
				PushButton{Text: "Page", OnClicked: func() {
					if browserFlags.separate {
						win.SetForegroundWindow(foreign)
						return
					}
					focusRenderer(foreign)
				}},
			},
		})
	}
	children = append(children, CustomWidget{
		AssignTo:            &host,
		ClearsBackground:    true,
		InvalidatesOnResize: true,
		StretchFactor:       1,
		// Without WS_CLIPCHILDREN walk paints the background over the rectangle
		// of the embedded browser on every erase and paint, which flickers and
		// wipes the page (walk sets the bit for its own WebView only,
		// webview.go:107; tes-4zx, 16.11.2026).
		Style: win.WS_CLIPCHILDREN,
		Paint: func(canvas *walk.Canvas, update walk.Rectangle) error {
			return nil
		},
		OnSizeChanged: func() {
			place()
			restorePageFocus()
		},
	})

	// settle places the window and keeps placing it for a moment: Chromium
	// applies its own remembered bounds shortly after start and would otherwise
	// win the race (measured 12.11.2026: the window sat at 0,0).
	settle = func() {
		place()
		go func() {
			for range 8 {
				time.Sleep(400 * time.Millisecond)
				mw.Synchronize(func() { place() })
			}
		}()
	}

	// adopt makes the browser a child of the widget.
	//
	// Only the child bit is added. Stripping WS_CAPTION made Chromium rebuild
	// the window as a top-level one and the page tree vanished (measured
	// 12.11.2026), so the browser keeps its small caption.
	var ownStyle uintptr
	adopt = func() {
		style := win.GetWindowLongPtr(foreign, win.GWL_STYLE)
		if style&win.WS_CHILD == 0 {
			ownStyle = style
		}
		style &^= win.WS_POPUP
		style |= win.WS_CHILD | win.WS_VISIBLE
		win.SetWindowLongPtr(foreign, win.GWL_STYLE, style)
		win.SetParent(foreign, host.Handle())
	}

	// release gives a browser that stays its own window back. Windows destroys
	// the children of a window with it, also those of another process.
	release := func() {
		if foreign == 0 || host == nil {
			return
		}
		if browserFlags.overlay {
			ex := win.GetWindowLongPtr(foreign, win.GWL_EXSTYLE)
			win.SetWindowLongPtr(foreign, win.GWL_EXSTYLE, ex&^win.WS_EX_TOOLWINDOW)
			return
		}
		var at win.RECT
		if win.GetParent(foreign) != host.Handle() || !win.GetWindowRect(host.Handle(), &at) {
			return
		}
		win.SetParent(foreign, 0)
		win.SetWindowLongPtr(foreign, win.GWL_STYLE, ownStyle)
		win.SetWindowPos(foreign, 0, at.Left, at.Top, 0, 0,
			win.SWP_NOSIZE|win.SWP_NOZORDER|win.SWP_NOACTIVATE|win.SWP_FRAMECHANGED)
	}

	// watchLayout holds the browser inside the widget. Chromium rebuilds and
	// moves its window at moments we do not control: first paint, navigation,
	// a DPI change. Without this the page landed outside the visible area and
	// only the bar stayed visible (reported by Martin 12.11.2026).
	watchLayout := func() {
		go func() {
			for {
				time.Sleep(700 * time.Millisecond)
				if host == nil || mw == nil {
					continue
				}
				if foreign == 0 || win.GetWindowLongPtr(foreign, win.GWL_STYLE) == 0 {
					// The process of --attach is the user's: its next window
					// is not the one that was asked for.
					if browserPID == 0 || browserFlags.attach != 0 {
						continue
					}
					if w, err := waitForWindow(browserPID, 2*time.Second); err == nil {
						foreign = w
						browserCaption = captionHeight(w, browserPID)
					} else {
						continue
					}
				}
				done := make(chan struct{})
				mw.Synchronize(func() {
					defer close(done)
					if browserFlags.overlay {
						place()
						return
					}
					if win.GetParent(foreign) != host.Handle() {
						adopt()
					}
					place()
				})
				<-done
			}
		}()
	}

	ui := MainWindow{
		AssignTo: &mw,
		Title:    title,
		Size:     Size{Width: browserFlags.width, Height: browserFlags.height},
		Layout:   VBox{MarginsZero: true},
		Children: children,
	}
	if err := ui.Create(); err != nil {
		stopBrowser()
		return fmt.Errorf("browser: create window: %w", err)
	}

	if address != nil {
		// walk puts every label in its own window, so the address field has no
		// name NVDA could read. The MSAA annotation is what tes gui uses.
		setAccessibleName(address.Handle(), "Adresse")
	}

	// The window is up before the browser starts, so an empty frame plus bar is
	// visible at once. Starting first left the window hidden for up to fourteen
	// seconds and looked like a hang (reported 12.11.2026).
	embed := func() {
		if browserFlags.separate {
			// The browser keeps its own window on purpose. Embedding it made
			// NVDA see it only through object navigation (reported twice,
			// 12.11.2026), so the bar drives it from outside over the DevTools
			// protocol instead.
			return
		}
		if browserFlags.overlay {
			ex := win.GetWindowLongPtr(foreign, win.GWL_EXSTYLE)
			win.SetWindowLongPtr(foreign, win.GWL_EXSTYLE, ex|win.WS_EX_TOOLWINDOW)
			browserCaption = 0
			settle()
			watchLayout()
			return
		}
		adopt()
		place()
		watchLayout()
		go func() {
			for range 10 {
				time.Sleep(700 * time.Millisecond)
				if focusRenderer(foreign) {
					return
				}
			}
		}()
	}

	startBrowser := func() error {
		if browserFlags.attach != 0 {
			browserFlags.keep = true
			child, err := waitForWindow(int32(browserFlags.attach), 20*time.Second)
			if err != nil {
				return err
			}
			foreign = child
			browserCaption = captionHeight(child, int32(browserFlags.attach))
		} else if browserFlags.engine != "" && browserFlags.engine != "chromium" {
			if err := launchEngine(browserFlags.url); err != nil {
				return err
			}
		} else if err := launch(browserFlags.url); err != nil {
			return err
		}
		embed()
		return nil
	}

	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if browserFlags.keep {
			release()
		} else {
			stopBrowser()
		}
	})

	failed := make(chan error, 1)
	go func() {
		err := startBrowser()
		if err == nil {
			return
		}
		if browserFlags.toolbar {
			// The bar can still open another address.
			fmt.Fprintln(os.Stderr, err)
			return
		}
		failed <- err
		mw.Synchronize(func() { mw.Close() })
	}()
	mw.Run()
	if relayOpen {
		os.Remove(filepath.Join(profile, relayFile))
	}
	select {
	case err := <-failed:
		return err
	default:
		return nil
	}
}

var rendererFocusFound win.HWND

// One callback per program run with shared state: syscall.NewCallback draws
// from a small pool and a per-call allocation leaks it (tes-69d, A5).
var findRendererCallback = syscall.NewCallback(func(h win.HWND, _ uintptr) uintptr {
	buf := make([]uint16, 256)
	win.GetClassName(h, &buf[0], len(buf))
	if win.UTF16PtrToString(&buf[0]) == "Chrome_RenderWidgetHostHWND" {
		rendererFocusFound = h
		return 0 // stop the enumeration
	}
	return 1
})

// focusRenderer puts the keyboard focus into the page itself. NVDA decides to
// offer browse mode from the focused element; while the focus stays on the bar
// the page is only reachable through object navigation (reported 12.11.2026).
//
// Two rules keep this honest (tes-kjy, 16.11.2026):
//   - It never acts from the background. If tes's window is not in front, a
//     focus change would pull the focus away from whatever Martin is doing.
//   - The focus is set through UIA, not through Win32 SetFocus: a Win32
//     SetFocus cannot cross a process boundary, so the old call on chrome.exe
//     silently did nothing.
func focusRenderer(browser win.HWND) bool {
	if browser == 0 || !foreignWindowInFront(browser) {
		return false
	}
	browserEnumMu.Lock()
	rendererFocusFound = 0
	win.EnumChildWindows(browser, findRendererCallback, 0)
	found := rendererFocusFound
	browserEnumMu.Unlock()
	if found == 0 {
		return false
	}
	return focusElementInFront(uintptr(found))
}

// foreignWindowInFront answers whether the top-level window of a foreign window
// is the foreground window right now.
func foreignWindowInFront(h win.HWND) bool {
	r, _, _ := procGetAncestor.Call(uintptr(h), 2) // GA_ROOT
	if r == 0 {
		return false
	}
	return r == foregroundWindow()
}

func debugBrowser() bool {
	return os.Getenv("TES_BROWSER_DEBUG") != ""
}

func stopBrowser() {
	if engineDriver != nil {
		engineDriver.close()
		engineDriver = nil
		return
	}
	if browserProcess == nil {
		return
	}
	// The started process is the browser's main process; killing it takes the
	// renderers with it because Chromium watches its parent. The profile is
	// free only when it has ended.
	browserProcess.Kill()
	browserProcess.Wait()
	browserProcess = nil
}

var (
	browserEnumMu   sync.Mutex
	mainWindowPID   uint32
	mainWindowFound win.HWND
)

// A main window has no owner and is no tool window: menus, tooltips and
// bubbles of a browser are top-level windows too. Same callback pattern as
// findRendererCallback.
var mainWindowCallback = syscall.NewCallback(func(h win.HWND, _ uintptr) uintptr {
	if windowPID(uintptr(h)) != mainWindowPID || !win.IsWindowVisible(h) || win.GetWindow(h, win.GW_OWNER) != 0 ||
		win.GetWindowLongPtr(h, win.GWL_EXSTYLE)&win.WS_EX_TOOLWINDOW != 0 {
		return 1
	}
	mainWindowFound = h
	return 0 // stop the enumeration
})

// waitForWindow looks for the main window of the process. It asks user32 and
// not UIA: it runs outside the thread that the UIA objects belong to.
func waitForWindow(pid int32, limit time.Duration) (win.HWND, error) {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		browserEnumMu.Lock()
		mainWindowPID, mainWindowFound = uint32(pid), 0
		procEnumWindows.Call(mainWindowCallback, 0)
		h := mainWindowFound
		browserEnumMu.Unlock()
		if h != 0 {
			return h, nil
		}
		time.Sleep(30 * time.Millisecond)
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

// findBrowserExe looks in the usual places, newest version first.
func findBrowserExe() (string, error) {
	candidates := []struct{ dir, exe string }{
		{`C:\Program Files\Google\Chrome\Application`, "chrome.exe"},
		{`C:\Program Files (x86)\Google\Chrome\Application`, "chrome.exe"},
		{`C:\Program Files (x86)\Microsoft\Edge\Application`, "msedge.exe"},
		{`C:\Program Files\Microsoft\Edge\Application`, "msedge.exe"},
	}
	for _, c := range candidates {
		if path := findExeIn(c.dir, c.exe); path != "" {
			return path, nil
		}
	}
	return "", fmt.Errorf("browser: no Chrome or Edge found, give one with --exe")
}
