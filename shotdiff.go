//go:build windows

package main

// Comparing two screenshots. The picture is the last resort, not the first
// look: text and formatting come from the text range, the picture catches what
// attributes do not carry (spacing, table lines, page breaks). Measured
// 11.11.2026: PrintWindow gives byte-identical pictures for an unchanged Word
// window, Excel differs by a single pixel, and only what is visible in the
// window is compared at all.
//
// The rule from the design talk stays: text first, then tiles, pixels only
// inside a tile. Output is one sentence per changed area, because the reader
// hears it instead of looking at a marked picture.

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"sort"

	wa "github.com/hnakamur/w32uiautomation"
)

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// region is a changed area in picture coordinates.
type region struct {
	Left, Top, Right, Bottom int
}

// boxes resolves a region into words a listener can follow.
func (r region) describe(imgW, imgH int) string {
	centerX := (r.Left + r.Right) / 2
	centerY := (r.Top + r.Bottom) / 2
	side := "links"
	switch {
	case centerX >= 2*imgW/3:
		side = "rechts"
	case centerX >= imgW/3:
		side = "in der Mitte"
	}
	place := "mittig"
	switch {
	case centerY < imgH/4:
		place = "oben"
	case centerY >= 3*imgH/4:
		place = "unten"
	}
	return fmt.Sprintf("%s %s (im Ausschnitt x %d bis %d, y %d bis %d, %d mal %d Pixel)",
		place, side, r.Left, r.Right, r.Top, r.Bottom, r.Right-r.Left, r.Bottom-r.Top)
}

// tileDifference is the mean absolute channel difference of two rectangles,
// 0 for equal pictures and 255 for black against white.
func tileDifference(a, b image.Image, x0, y0, x1, y1 int) float64 {
	total, count := 0.0, 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			ar, ag, ab, _ := a.At(x, y).RGBA()
			br, bg, bb, _ := b.At(x, y).RGBA()
			total += float64(absInt(int64(ar>>8)-int64(br>>8)) +
				absInt(int64(ag>>8)-int64(bg>>8)) +
				absInt(int64(ab>>8)-int64(bb>>8)))
			count += 3
		}
	}
	if count == 0 {
		return 0
	}
	return total / float64(count)
}

// comparePictures returns the areas whose tiles differ by more than threshold.
func comparePictures(before, after image.Image, tile int, threshold float64) []region {
	w := before.Bounds().Dx()
	h := before.Bounds().Dy()
	if after.Bounds().Dx() < w {
		w = after.Bounds().Dx()
	}
	if after.Bounds().Dy() < h {
		h = after.Bounds().Dy()
	}
	var hits []region
	for y := 0; y < h; y += tile {
		for x := 0; x < w; x += tile {
			x1, y1 := x+tile, y+tile
			if x1 > w {
				x1 = w
			}
			if y1 > h {
				y1 = h
			}
			if tileDifference(before, after, x, y, x1, y1) > threshold {
				hits = append(hits, region{x, y, x1, y1})
			}
		}
	}
	return mergeRegions(hits)
}

// mergeRegions joins touching tiles, so one changed area gives one sentence.
func mergeRegions(hits []region) []region {
	if len(hits) == 0 {
		return nil
	}
	out := append([]region{}, hits...)
	joined := true
	for joined {
		joined = false
		for i := 0; i < len(out) && !joined; i++ {
			for j := i + 1; j < len(out); j++ {
				a, b := out[i], out[j]
				if b.Left > a.Right+1 || b.Right < a.Left-1 ||
					b.Top > a.Bottom+1 || b.Bottom < a.Top-1 {
					continue
				}
				out[i] = region{minInt(a.Left, b.Left), minInt(a.Top, b.Top),
					maxInt(a.Right, b.Right), maxInt(a.Bottom, b.Bottom)}
				out = append(out[:j], out[j+1:]...)
				joined = true
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Top != out[j].Top {
			return out[i].Top < out[j].Top
		}
		return out[i].Left < out[j].Left
	})
	return out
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

// pictureBox reads the body box from the note beside a picture, written when
// the picture was taken. Without the note the picture is compared whole.
func pictureBox(path string) [4]int {
	raw, err := os.ReadFile(path + ".json")
	if err != nil {
		return [4]int{}
	}
	var res shotResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return [4]int{}
	}
	return res.BodyBox
}

// loadPicture reads a saved PNG.
func loadPicture(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}

// cropImage cuts a picture to the given box; an empty box keeps it whole.
func cropImage(img image.Image, box [4]int) image.Image {
	if box[0] == 0 && box[1] == 0 && box[2] == 0 && box[3] == 0 {
		return img
	}
	b := img.Bounds()
	left := minInt(maxInt(box[0], b.Min.X), b.Max.X)
	top := minInt(maxInt(box[1], b.Min.Y), b.Max.Y)
	right := minInt(maxInt(box[0]+box[2], left), b.Max.X)
	bottom := minInt(maxInt(box[1]+box[3], top), b.Max.Y)
	if right-left < 8 || bottom-top < 8 {
		return img
	}
	return img.(interface {
		SubImage(r image.Rectangle) image.Image
	}).SubImage(image.Rect(left, top, right, bottom))
}

// reportPictureDiff prints the comparison in sentences and returns the number
// of changed areas.
func reportPictureDiff(reference, current string, box, refBox [4]int, tile int, threshold float64) int {
	before, err := loadPicture(reference)
	if err != nil {
		fmt.Println("cannot read the reference picture:", err)
		return -1
	}
	after, err := loadPicture(current)
	if err != nil {
		fmt.Println("cannot read the new picture:", err)
		return -1
	}
	// Each picture is cut with its own body box: two windows rarely sit at the
	// same place, so the offset of the document differs even at equal size.
	before = cropImage(before, refBox)
	after = cropImage(after, box)
	if before.Bounds().Dx() != after.Bounds().Dx() || before.Bounds().Dy() != after.Bounds().Dy() {
		fmt.Printf("nicht vergleichbar: vorher %dx%d, jetzt %dx%d Pixel.\n",
			before.Bounds().Dx(), before.Bounds().Dy(), after.Bounds().Dx(), after.Bounds().Dy())
		return -1
	}
	regions := comparePictures(before, after, tile, threshold)
	if len(regions) == 0 {
		fmt.Println("vergleich: keine Unterschiede.")
		return 0
	}
	w, h := before.Bounds().Dx(), before.Bounds().Dy()
	area := 0
	for _, r := range regions {
		area += (r.Right - r.Left) * (r.Bottom - r.Top)
	}
	fmt.Printf("vergleich: %d Regionen geaendert, %.1f Prozent der Flaeche.\n",
		len(regions), 100*float64(area)/float64(w*h))
	for i, r := range regions {
		fmt.Printf("- Region %d, %s.\n", i+1, r.describe(w, h))
	}
	return len(regions)
}
