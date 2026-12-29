package main

// The parts of the office, event and screenshot readers that need no Windows
// API, so that `go test` covers them on any host (see pure.go).

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// observerEvent is one line the GUI may show. It carries data only.
type observerEvent struct {
	Time   string `json:"time"`
	Kind   string `json:"kind"` // dialog, appeared, vanished, title
	Window string `json:"window"`
	Detail string `json:"detail,omitempty"`
}

// condense removes the noise before anything is shown: the same event on the
// same window within the quiet time is one event, and at most one event leaves
// per interval. An event that comes too early waits for its turn. One look at
// the windows often finds several changes at once, and dropping all but the
// first lost the dialog that had just opened (the GUI had the same loss,
// tes-3lf).
func condense(in <-chan observerEvent, every time.Duration, quiet time.Duration) <-chan observerEvent {
	out := make(chan observerEvent, 16)
	go func() {
		defer close(out)
		lastSeen := map[string]time.Time{}
		var lastSent time.Time
		for e := range in {
			key := e.Kind + "|" + e.Window
			if t, ok := lastSeen[key]; ok && time.Since(t) < quiet {
				lastSeen[key] = time.Now()
				continue
			}
			time.Sleep(time.Until(lastSent.Add(every)))
			lastSeen[key] = time.Now()
			lastSent = time.Now()
			out <- e
		}
	}()
	return out
}

// samePath reports whether two names lead to the same file. Windows ignores
// case, and the same file can be named through a share or a relative path.
func samePath(a, b string) bool {
	if ia, err := os.Stat(a); err == nil {
		if ib, err := os.Stat(b); err == nil {
			return os.SameFile(ia, ib)
		}
	}
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	return errA == nil && errB == nil && strings.EqualFold(aa, bb)
}

// imageFromBGRA copies the top-down 32 bit rows of a DIB section. The fourth
// byte is not an opacity: GDI writes 0 there, themed drawing anything between.
// A window picture is opaque, and taking the byte over changed the colours.
func imageFromBGRA(buf []byte, width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := 0; i+3 < len(buf) && i+3 < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = buf[i+2], buf[i+1], buf[i], 255
	}
	return img
}

// shotSlug turns a window title into a file name. A browser puts the whole
// page title there, and a name over 255 characters cannot be created.
func shotSlug(title string) string {
	slug := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, title)
	slug = strings.Trim(slug[:min(len(slug), 80)], "-")
	if slug == "" {
		return "window"
	}
	return slug
}

// plausibleImage says whether the picture carries information, and how many
// colours it has (counted up to 65). A blank or single-coloured bitmap is what
// a failed capture looks like. A surface that did not draw itself stays black
// inside a title bar that did, so a picture that is black for nine tenths
// counts as failed too.
func plausibleImage(img image.Image, step int) (bool, int) {
	seen := map[uint32]struct{}{}
	black, total := 0, 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			r, g, bl, _ := img.At(x, y).RGBA()
			key := uint32(r>>8)<<16 | uint32(g>>8)<<8 | uint32(bl>>8)
			if len(seen) <= 64 {
				seen[key] = struct{}{}
			}
			total++
			if key == 0 {
				black++
			}
		}
	}
	return len(seen) > 2 && black*10 < total*9, len(seen)
}

// shorten cuts a text after n characters. Cutting bytes split umlauts; the
// broken half came back from a JSON file as a replacement character, and an
// unchanged paragraph was reported as different text.
func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "..."
	}
	return s
}

// notSupported is the answer for an attribute the program does not know.
const notSupported = "not supported"

// formatOrder keeps the report in a fixed, readable order instead of map
// order. It names every feature a baseline holds.
var formatOrder = []string{"style", "font", "size", "weight", "italic",
	"underline", "strikethrough", "subscript", "superscript", "alignment",
	"indentFirstLine", "indentLeading", "indentTrailing", "lineSpacing"}

// formatChanges names the features that differ between two readings of one
// paragraph. A feature that only one of them holds is no change: a baseline
// from an older tes does not carry all of them, and wrote "mixed" where the
// program does not support the feature.
func formatChanges(before, after map[string]string) []string {
	var parts []string
	for _, key := range formatOrder {
		b, hadBefore := before[key]
		a, hasNow := after[key]
		if hadBefore && hasNow && a != b && a != notSupported && b != notSupported {
			parts = append(parts, fmt.Sprintf("%s %q to %q", key, b, a))
		}
	}
	return parts
}

// pickName finds the one name that is meant: the exact one first, otherwise
// the only one that contains the text. Two hits are no choice; a write into the
// first of them would end up in the wrong file.
func pickName(names []string, want string) (int, error) {
	hit := -1
	var hits []string
	for i, name := range names {
		if strings.EqualFold(name, want) {
			return i, nil
		}
		if strings.Contains(strings.ToLower(name), strings.ToLower(want)) {
			hit = i
			hits = append(hits, name)
		}
	}
	switch len(hits) {
	case 0:
		return -1, fmt.Errorf("no %q open, only %q", want, names)
	case 1:
		return hit, nil
	}
	return -1, fmt.Errorf("%q fits %d of them: %q", want, len(hits), hits)
}
