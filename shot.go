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
	"image/color"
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

type shotResult struct {
	Path      string `json:"path"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Plausible bool   `json:"plausible"`
	Colors    int    `json:"colors"`
	Method    string `json:"method"`
	Note      string `json:"note,omitempty"`
	// BodyBox is where the document body sits inside the picture; empty when
	// the window has no text element. The comparison uses it as the default
	// cut: title bar and status bar differ for reasons that are not the content.
	BodyBox [4]int `json:"bodyBox"`
}

// shotTarget finds the window to photograph: by number from the window list or
// by a title part.
func shotTarget(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	title string, index int) (*wa.IUIAutomationElement, string) {
	var found *wa.IUIAutomationElement
	var header string
	scanWindows(root, walker, func(w winRef) bool {
		if found != nil {
			return true
		}
		hit := false
		if index > 0 {
			hit = w.index == index
		} else if title != "" {
			hit = strings.Contains(strings.ToLower(w.node.name), strings.ToLower(title))
		}
		if hit {
			w.elem.AddRef()
			found = w.elem
			header = w.header()
			return false
		}
		return true
	})
	return found, header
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

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	buf := unsafe.Slice((*byte)(bits), width*height*4)
	for i := 0; i < width*height; i++ {
		b := buf[i*4]
		g := buf[i*4+1]
		r8 := buf[i*4+2]
		a := buf[i*4+3]
		if a == 0 {
			a = 255
		}
		img.Set(i%width, i/width, color.RGBA{R: r8, G: g, B: b, A: a})
	}
	return img, nil
}

// plausibleImage says whether the picture carries information: a blank or
// single-coloured bitmap is what a failed capture looks like.
func plausibleImage(img image.Image, step int) (bool, int) {
	seen := map[uint32]struct{}{}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			r, g, bl, _ := img.At(x, y).RGBA()
			key := uint32(r>>8)<<16 | uint32(g>>8)<<8 | uint32(bl>>8)
			seen[key] = struct{}{}
			if len(seen) > 64 {
				return true, len(seen)
			}
		}
	}
	return len(seen) > 2, len(seen)
}

// shotDefaultPath is the fallback place for a picture: the temporary directory
// of the Windows user, named after the window and the time. Callers that want
// the picture in WSL pass a UNC path with --out.
func shotDefaultPath(title string) string {
	slug := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, title)
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "window"
	}
	return filepath.Join(os.TempDir(), "chen-shots",
		fmt.Sprintf("%s-%s.png", slug, time.Now().Format("20060102-150405")))
}

// takeShot is the one way to a picture: used by the command line and by the
// macro function shot().
func takeShot(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	title string, index int, out string) (shotResult, error) {
	elem, header := shotTarget(root, walker, title, index)
	if elem == nil {
		return shotResult{}, fmt.Errorf("no window %q found", title)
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
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		return shotResult{}, fmt.Errorf("encode: %w", err)
	}
	res := shotResult{
		Path: out, Width: img.Bounds().Dx(), Height: img.Bounds().Dy(),
		Plausible: ok, Colors: colors, Method: "PrintWindow", BodyBox: bodyBox,
	}
	// A small note beside the picture keeps what the picture cannot tell: its
	// size and where the document body sat. A later comparison needs both, and
	// the window may be gone by then.
	if data, err := json.MarshalIndent(res, "", " "); err == nil {
		os.WriteFile(out+".json", append(data, '\n'), 0o644)
	}
	if !ok {
		res.Note = "picture looks blank or single-coloured; PrintWindow often fails on hardware-rendered surfaces"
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
		return
	}
	fmt.Printf("picture: %s (%dx%d, %d colours, %s)\n", res.Path, res.Width, res.Height, res.Colors, res.Method)
	if !res.Plausible {
		fmt.Println("check: not plausible -", res.Note)
		return
	}
	fmt.Println("check: plausible - the picture carries content.")
	if diffRef == "" {
		return
	}
	box := [4]int{}
	if cropBody {
		box = res.BodyBox
		if box == [4]int{} {
			fmt.Println("note: no document body found, comparing the whole picture.")
		}
	} else if crop != "" {
		n, err := parseCrop(crop)
		if err != nil {
			fmt.Fprintln(os.Stderr, "crop:", err)
			os.Exit(2)
		}
		box = n
	}
	regions := reportPictureDiff(diffRef, res.Path, box, pictureBox(diffRef), tile, threshold)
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
