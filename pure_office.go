package main

// The parts of the office, event and screenshot readers that need no Windows
// API, so that `go test` covers them on any host (see pure.go).

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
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

// officeNumber writes the number kinds of a COM VARIANT that need care. Go
// prints a double from a million on as 1.234567e+06, and go-ole has no value at
// all for a currency amount (an integer in ten thousandths) or a cell error.
func officeNumber(vt uint16, val int64) (string, bool) {
	switch vt {
	case 4: // VT_R4, for example Font.Size in Word
		return strconv.FormatFloat(float64(math.Float32frombits(uint32(val))), 'f', -1, 32), true
	case 5: // VT_R8
		return strconv.FormatFloat(math.Float64frombits(uint64(val)), 'f', -1, 64), true
	case 6: // VT_CY
		sign := ""
		n := uint64(val)
		if val < 0 {
			sign, n = "-", -n
		}
		text := fmt.Sprintf("%s%d.%04d", sign, n/10000, n%10000)
		return strings.TrimRight(strings.TrimRight(text, "0"), "."), true
	case 10: // VT_ERROR
		// Excel hands out CVErr numbers under the prefix 0x800A.
		names := map[uint32]string{2000: "#NULL!", 2007: "#DIV/0!", 2015: "#VALUE!",
			2023: "#REF!", 2029: "#NAME?", 2036: "#NUM!", 2042: "#N/A"}
		if name, ok := names[uint32(val)-0x800A0000]; ok {
			return name, true
		}
		return fmt.Sprintf("error 0x%08X", uint32(val)), true
	}
	return "", false
}

// cellCount multiplies in 64 bits: a whole sheet has 2^34 cells, which is 0 in
// the int of a 32-bit program and passed every size limit.
func cellCount(rows, columns int) int64 {
	return int64(rows) * int64(columns)
}

// cellHolds decides whether a cell took the written value. The display alone
// cannot tell: 42 in a currency cell reads "42,00 EUR". Formula is the content
// without the number format, and Excel writes function names in capitals.
func cellHolds(want, formula, display string) bool {
	if strings.TrimSpace(want) == display || want == formula {
		return true
	}
	if number, ok := typedValue(want).(float64); ok {
		got, err := strconv.ParseFloat(formula, 64)
		return err == nil && got == number
	}
	return strings.HasPrefix(want, "=") && strings.EqualFold(want, formula)
}

// endsWithText looks for the appended text where it was put, at the end. The
// same words somewhere else in the document prove nothing. Word ends every
// paragraph with a CR, whatever line ends the text came with.
func endsWithText(body, text string) bool {
	line := strings.NewReplacer("\r\n", "\r", "\n", "\r")
	return strings.HasSuffix(strings.TrimSpace(line.Replace(body)), strings.TrimSpace(line.Replace(text)))
}

// numberArgs writes positional numbers into the flag values, in order. A word
// where a number belongs is an error: ignoring it ran the command with other
// values than the caller had named.
func numberArgs(args []string, targets ...*int) error {
	if len(args) > len(targets) {
		return fmt.Errorf("unexpected argument %q", args[len(targets)])
	}
	for i, arg := range args {
		n, err := strconv.Atoi(arg)
		if err != nil {
			return fmt.Errorf("%q is not a number", arg)
		}
		*targets[i] = n
	}
	return nil
}
