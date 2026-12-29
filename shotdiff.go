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
	"math"
	"os"
	"sort"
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

// shotResult is what a capture reports, and the note beside the picture.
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

// region is a changed area in picture coordinates.
type region struct {
	Left, Top, Right, Bottom int
}

// boxes resolves a region into words a listener can follow.
func (r region) describe(imgW, imgH int) string {
	centerX := (r.Left + r.Right) / 2
	centerY := (r.Top + r.Bottom) / 2
	side := "left"
	switch {
	case centerX >= 2*imgW/3:
		side = "right"
	case centerX >= imgW/3:
		side = "middle"
	}
	place := "centered"
	switch {
	case centerY < imgH/4:
		place = "top"
	case centerY >= 3*imgH/4:
		place = "bottom"
	}
	return fmt.Sprintf("%s %s (in region x %d to %d, y %d to %d, %d by %d pixels)",
		place, side, r.Left, r.Right, r.Top, r.Bottom, r.Right-r.Left, r.Bottom-r.Top)
}

// tileDifference is the mean absolute channel difference of two rectangles,
// 0 for equal pictures and 255 for black against white. The coordinates count
// from the corner of each picture: a cropped one keeps the coordinates of its
// original, and At outside the bounds answers black for both.
func tileDifference(a, b image.Image, x0, y0, x1, y1 int) float64 {
	total, count := 0.0, 0
	oa, ob := a.Bounds().Min, b.Bounds().Min
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			ar, ag, ab, _ := a.At(oa.X+x, oa.Y+y).RGBA()
			br, bg, bb, _ := b.At(ob.X+x, ob.Y+y).RGBA()
			total += math.Abs(float64(ar>>8)-float64(br>>8)) +
				math.Abs(float64(ag>>8)-float64(bg>>8)) +
				math.Abs(float64(ab>>8)-float64(bb>>8))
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

// cropImage cuts a picture to the given box; an empty box keeps it whole. A
// box that leaves nothing to compare is an error: comparing the whole picture
// instead would answer a question nobody asked.
func cropImage(img image.Image, box [4]int) (image.Image, error) {
	if box == [4]int{} {
		return img, nil
	}
	b := img.Bounds()
	left := minInt(maxInt(box[0], b.Min.X), b.Max.X)
	top := minInt(maxInt(box[1], b.Min.Y), b.Max.Y)
	right := minInt(maxInt(box[0]+box[2], left), b.Max.X)
	bottom := minInt(maxInt(box[1]+box[3], top), b.Max.Y)
	if right-left < 8 || bottom-top < 8 {
		return nil, fmt.Errorf("the cut x %d, y %d, %d by %d leaves less than 8 pixels of a %dx%d picture",
			box[0], box[1], box[2], box[3], b.Dx(), b.Dy())
	}
	return img.(interface {
		SubImage(r image.Rectangle) image.Image
	}).SubImage(image.Rect(left, top, right, bottom)), nil
}

// diffBoxes says how the new picture and the reference are cut. The body sits
// at a different place in each window, so each picture gets its own box; a
// rectangle from the command line applies to both. Without a cut, or when one
// picture has no known body, both stay whole: cutting only one of them makes
// every comparison fail on the size.
func diffBoxes(cropBody bool, crop, body, refBody [4]int) (box, refBox [4]int) {
	if !cropBody {
		return crop, crop
	}
	if body == [4]int{} || refBody == [4]int{} {
		return [4]int{}, [4]int{}
	}
	return body, refBody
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
	if before, err = cropImage(before, refBox); err != nil {
		fmt.Println("cannot cut the reference picture:", err)
		return -1
	}
	if after, err = cropImage(after, box); err != nil {
		fmt.Println("cannot cut the new picture:", err)
		return -1
	}
	if before.Bounds().Dx() != after.Bounds().Dx() || before.Bounds().Dy() != after.Bounds().Dy() {
		fmt.Printf("not comparable: before %dx%d, now %dx%d pixels.\n",
			before.Bounds().Dx(), before.Bounds().Dy(), after.Bounds().Dx(), after.Bounds().Dy())
		return -1
	}
	regions := comparePictures(before, after, tile, threshold)
	if len(regions) == 0 {
		fmt.Println("comparison: no differences.")
		return 0
	}
	w, h := before.Bounds().Dx(), before.Bounds().Dy()
	area := 0
	for _, r := range regions {
		area += (r.Right - r.Left) * (r.Bottom - r.Top)
	}
	fmt.Printf("comparison: %d regions changed, %.1f percent of the area.\n",
		len(regions), 100*float64(area)/float64(w*h))
	for i, r := range regions {
		fmt.Printf("- region %d, %s.\n", i+1, r.describe(w, h))
	}
	return len(regions)
}
