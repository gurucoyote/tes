//go:build windows

package main

// A picture of one window as a check: does the document look the way it
// should? This is not a control path - actions stay on UIA and never on pixels.
//
// PrintWindow with PW_RENDERFULLCONTENT (2) is the first way: it asks the
// window to draw itself into a bitmap, so it also works when the window is
// covered. Surfaces with hardware rendering (Office, browsers) often hand back
// an empty picture; that is measured, not assumed, and reported as such.

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	wa "github.com/hnakamur/w32uiautomation"
)

var (
	procGetWindowRect = syscall.NewLazyDLL("user32.dll").NewProc("GetWindowRect")
	procPrintWindow   = syscall.NewLazyDLL("user32.dll").NewProc("PrintWindow")
	procGetDC         = syscall.NewLazyDLL("user32.dll").NewProc("GetDC")
	procReleaseDC     = syscall.NewLazyDLL("user32.dll").NewProc("ReleaseDC")
	procCreateCompatD = syscall.NewLazyDLL("gdi32.dll").NewProc("CreateCompatibleDC")
	procCreateDIBSect = syscall.NewLazyDLL("gdi32.dll").NewProc("CreateDIBSection")
	procSelectObject  = syscall.NewLazyDLL("gdi32.dll").NewProc("SelectObject")
	procDeleteObject  = syscall.NewLazyDLL("gdi32.dll").NewProc("DeleteObject")
	procDeleteDC      = syscall.NewLazyDLL("gdi32.dll").NewProc("DeleteDC")
)

type rect struct{ left, top, right, bottom int32 }

// BITMAPINFOHEADER, 40 bytes: biPlanes and biBitCount are 16 bit, everything
// else 32 bit. A wrong layout makes CreateDIBSection fail with a nonsense size.
type bitmapInfoHeader struct {
	size, width, height          int32
	planes, bitCount             uint16
	compression, sizeImage       int32
	xPelsPerMeter, yPelsPerMeter int32
	clrUsed, clrImportant        int32
}

// documentBodyBox returns the document area inside the window picture, in
// picture coordinates. Without a text element the box stays empty and the
// comparison uses the whole picture.
func documentBodyBox(win *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker) [4]int {
	// Word offers the page area as an element with the automation id "Body";
	// its parent carries the same text and covers the whole window frame
	// (measured 11.11.2026: 1263x552 instead of 816x440). Prefer the named one.
	body := findById(win, walker, "Body", 14)
	if body == nil {
		body = findTextKind(win, walker, 12)
	}
	if body == nil {
		return [4]int{}
	}
	defer body.Release()
	wr, err := win.Get_CurrentBoundingRectangle()
	if err != nil {
		return [4]int{}
	}
	br, err := body.Get_CurrentBoundingRectangle()
	if err != nil {
		return [4]int{}
	}
	left := int(br.Left - wr.Left)
	top := int(br.Top - wr.Top)
	width := int(br.Right - br.Left)
	height := int(br.Bottom - br.Top)
	if width < 16 || height < 16 {
		return [4]int{}
	}
	return [4]int{left, top, width, height}
}

// findById searches a subtree for an element with the given automation id.
func findById(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	id string, maxDepth int) *wa.IUIAutomationElement {
	var found *wa.IUIAutomationElement
	var walk func(x *wa.IUIAutomationElement, depth int) bool
	walk = func(x *wa.IUIAutomationElement, depth int) bool {
		if depth > maxDepth {
			return true
		}
		child, err := walker.GetFirstChildElement(x)
		if err != nil || child == nil {
			return true
		}
		for {
			if got, err := child.Get_CurrentAutomationId(); err == nil && got == id {
				child.AddRef()
				found = child
				child.Release()
				return false
			}
			if !walk(child, depth+1) {
				child.Release()
				return false
			}
			next, err := walker.GetNextSiblingElement(child)
			child.Release()
			if err != nil || next == nil {
				return true
			}
			child = next
		}
	}
	walk(e, 1)
	return found
}

// ambiguousWindow is the refusal of a title that fits several windows. Taking
// the first one photographs, reads or watches the wrong document (review A2).
type ambiguousWindow struct {
	title   string
	headers []string
}

func (e *ambiguousWindow) Error() string {
	return fmt.Sprintf("refused: %q matches %d windows, that is not one target\n  %s\nuse --pick N, or name a longer part of the title",
		e.title, len(e.headers), strings.Join(e.headers, "\n  "))
}

// refuseAmbiguous ends the command with the exit code for "not one target" and
// hands every other error back.
func refuseAmbiguous(err error) error {
	if _, ok := err.(*ambiguousWindow); ok {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
	return err
}

// oneWindow finds exactly one window: by number from the window list, by a
// part of its title, or the foreground window when both are empty. The caller
// releases the element.
func oneWindow(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	title string, index int) (*wa.IUIAutomationElement, string, error) {
	var hits []*wa.IUIAutomationElement
	var headers []string
	fg := foregroundWindow()
	scanWindows(root, walker, func(w winRef) bool {
		hit := false
		switch {
		case index > 0:
			hit = w.index == index
		case title != "":
			hit = strings.Contains(strings.ToLower(w.node.name), strings.ToLower(title))
		default:
			h, _ := w.elem.Get_CurrentNativeWindowHandle()
			hit = uintptr(h) == fg
		}
		if hit {
			// The scan releases its element after the callback.
			w.elem.AddRef()
			hits = append(hits, w.elem)
			headers = append(headers, w.header())
		}
		return true
	})
	switch len(hits) {
	case 1:
		return hits[0], headers[0], nil
	case 0:
		if index > 0 {
			return nil, "", fmt.Errorf("no window with number %d", index)
		}
		return nil, "", fmt.Errorf("no window %q found, use --pick or give a title", title)
	}
	for _, e := range hits {
		e.Release()
	}
	return nil, "", &ambiguousWindow{title: title, headers: headers}
}

// captureWindow draws the window into a bitmap and returns it as an image.
func captureWindow(handle uintptr) (image.Image, error) {
	var r rect
	if ok, _, _ := procGetWindowRect.Call(handle, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return nil, fmt.Errorf("GetWindowRect failed")
	}
	width, height := int(r.right-r.left), int(r.bottom-r.top)
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("window has no area (%dx%d)", width, height)
	}
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return nil, fmt.Errorf("GetDC failed")
	}
	defer procReleaseDC.Call(0, screenDC)
	memDC, _, _ := procCreateCompatD.Call(screenDC)
	if memDC == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(memDC)

	bi := bitmapInfoHeader{
		size:     int32(unsafe.Sizeof(bitmapInfoHeader{})),
		width:    int32(width),
		height:   -int32(height), // top-down rows
		planes:   1,
		bitCount: 32,
	}
	var bits unsafe.Pointer
	dib, _, dErr := procCreateDIBSect.Call(memDC, uintptr(unsafe.Pointer(&bi)), 0,
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if dib == 0 || bits == nil {
		return nil, fmt.Errorf("CreateDIBSection failed (dc=%d size=%d %dx%d err=%v)",
			memDC, bi.size, bi.width, bi.height, dErr)
	}
	defer procDeleteObject.Call(dib)
	old, _, _ := procSelectObject.Call(memDC, dib)
	defer procSelectObject.Call(memDC, old)

	ok, _, _ := procPrintWindow.Call(handle, memDC, 2) // PW_RENDERFULLCONTENT
	if ok == 0 {
		return nil, fmt.Errorf("PrintWindow failed")
	}

	return imageFromBGRA(unsafe.Slice((*byte)(bits), width*height*4), width, height), nil
}

// shotDefaultPath is the fallback place for a picture: the temporary directory
// of the Windows user, named after the window and the time. Callers that want
// the picture in WSL pass a UNC path with --out.
func shotDefaultPath(title string) string {
	return filepath.Join(os.TempDir(), "tes-shots",
		fmt.Sprintf("%s-%s.png", shotSlug(title), time.Now().Format("20060102-150405")))
}

// takeShot is the one way to a picture: used by the command line and by the
// macro function shot().
func takeShot(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	title string, index int, out string) (shotResult, error) {
	if title == "" && index <= 0 {
		return shotResult{}, errNeedTarget()
	}
	elem, header, err := oneWindow(root, walker, title, index)
	if err != nil {
		return shotResult{}, err
	}
	defer elem.Release()
	h, err := elem.Get_CurrentNativeWindowHandle()
	if err != nil || uintptr(h) == 0 {
		return shotResult{}, fmt.Errorf("window %q has no handle", header)
	}
	img, err := captureWindow(uintptr(h))
	if err != nil {
		return shotResult{}, fmt.Errorf("%s: %w", header, err)
	}
	ok, colors := plausibleImage(img, 4)
	bodyBox := documentBodyBox(elem, walker)
	if out == "" {
		name, _ := elem.Get_CurrentName()
		out = shotDefaultPath(name)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return shotResult{}, fmt.Errorf("directory: %w", err)
	}
	f, err := os.Create(out)
	if err != nil {
		return shotResult{}, fmt.Errorf("create: %w", err)
	}
	err = png.Encode(f, img)
	// A full disk or a lost share often shows only when the file is closed.
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return shotResult{}, fmt.Errorf("write %s: %w", out, err)
	}
	res := shotResult{
		Path: out, Width: img.Bounds().Dx(), Height: img.Bounds().Dy(),
		Plausible: ok, Colors: colors, Method: "PrintWindow", BodyBox: bodyBox,
	}
	if !ok {
		res.Note = "picture looks blank, single-coloured or almost entirely black; PrintWindow often fails on hardware-rendered surfaces"
	}
	// A small note beside the picture keeps what the picture cannot tell: its
	// size and where the document body sat. A later comparison needs both, and
	// the window may be gone by then.
	if data, err := json.MarshalIndent(res, "", " "); err == nil {
		os.WriteFile(out+".json", append(data, '\n'), 0o644)
	}
	return res, nil
}

// modeShot is the command line form: --shot [--in TITLE | --pick N] [--out PATH].
func modeShot(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker, args []string) {
	title, out := "", ""
	index := 0
	jsonOut := false
	diffRef, crop := "", ""
	cropBody := false
	tile, threshold := 16, 8.0
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--json":
			jsonOut = true
		case args[i] == "--in" && i+1 < len(args):
			title = args[i+1]
			i++
		case args[i] == "--out" && i+1 < len(args):
			out = args[i+1]
			i++
		case args[i] == "--diff" && i+1 < len(args):
			diffRef = args[i+1]
			i++
		case args[i] == "--crop" && i+1 < len(args):
			crop = args[i+1]
			i++
		case args[i] == "--crop-body":
			cropBody = true
		case args[i] == "--tile" && i+1 < len(args):
			tile = intArg(args, i+1, 16)
			i++
		case args[i] == "--threshold" && i+1 < len(args):
			if v, err := strconv.ParseFloat(args[i+1], 64); err == nil {
				threshold = v
			}
			i++
		case args[i] == "--pick" && i+1 < len(args):
			n, err := strconv.Atoi(args[i+1])
			if err != nil {
				fmt.Fprintln(os.Stderr, "no window number:", args[i+1])
				os.Exit(2)
			}
			index = n
			i++
		case strings.HasPrefix(args[i], "--"):
			fmt.Fprintf(os.Stderr, "--shot does not take %s\n", args[i])
			os.Exit(2)
		default:
			if title == "" {
				title = args[i]
			}
		}
	}
	// Everything that can be refused is refused before a file is written.
	var cropBox [4]int
	if crop != "" {
		var err error
		if cropBox, err = parseCrop(crop); err != nil {
			fmt.Fprintln(os.Stderr, "crop:", err)
			os.Exit(2)
		}
	}
	if cropBody && crop != "" {
		fmt.Fprintln(os.Stderr, "give one of --crop and --crop-body")
		os.Exit(2)
	}
	if diffRef != "" && jsonOut {
		fmt.Fprintln(os.Stderr, "--json does not go with --diff: the comparison answers in sentences and by exit code")
		os.Exit(2)
	}
	if diffRef != "" && out != "" && samePath(diffRef, out) {
		fmt.Fprintln(os.Stderr, "--out would overwrite the reference picture of --diff")
		os.Exit(2)
	}
	res, err := takeShot(root, walker, title, index, out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "shot:", err)
		os.Exit(3)
	}
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		enc.Encode(res)
		if !res.Plausible {
			os.Exit(3)
		}
		return
	}
	fmt.Printf("picture: %s (%dx%d, %d colours, %s)\n", res.Path, res.Width, res.Height, res.Colors, res.Method)
	if !res.Plausible {
		fmt.Println("check: not plausible -", res.Note)
		os.Exit(3)
	}
	fmt.Println("check: plausible - the picture carries content.")
	if diffRef == "" {
		return
	}
	box, refBox := diffBoxes(cropBody, cropBox, res.BodyBox, pictureBox(diffRef))
	if cropBody && box == [4]int{} {
		fmt.Println("note: no document body known for both pictures, comparing the whole pictures.")
	}
	regions := reportPictureDiff(diffRef, res.Path, box, refBox, tile, threshold)
	if regions > 0 {
		os.Exit(1)
	}
	if regions < 0 {
		os.Exit(2)
	}
}

// parseCrop reads x,y,width,height from the command line.
func parseCrop(text string) ([4]int, error) {
	var out [4]int
	parts := strings.Split(text, ",")
	if len(parts) != 4 {
		return out, fmt.Errorf("expected x,y,width,height, got %q", text)
	}
	for i, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			return out, fmt.Errorf("not a number: %q", p)
		}
		out[i] = v
	}
	return out, nil
}
