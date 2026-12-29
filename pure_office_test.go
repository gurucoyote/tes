package main

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// One look at the windows can find several changes at once. All of them have to
// arrive; only a repetition on the same window is noise.
func TestCondenseKeepsDifferentEventsOfOneLook(t *testing.T) {
	in := make(chan observerEvent, 4)
	in <- observerEvent{Kind: "vanished", Window: "Splash"}
	in <- observerEvent{Kind: "dialog", Window: "Save changes?"}
	in <- observerEvent{Kind: "dialog", Window: "Save changes?"}
	in <- observerEvent{Kind: "appeared", Window: "Setup"}
	close(in)
	var got []string
	for e := range condense(in, 20*time.Millisecond, time.Second) {
		got = append(got, e.Window)
	}
	if len(got) != 3 || got[1] != "Save changes?" || got[2] != "Setup" {
		t.Errorf("got %q, want Splash, Save changes? and Setup once each", got)
	}
}

// picture is a grey image with one black square, written as PNG.
func picture(t *testing.T, name string, square image.Rectangle) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 200, 200))
	for i := range img.Pix {
		img.Pix[i] = 200
		if i%4 == 3 {
			img.Pix[i] = 255
		}
	}
	for y := square.Min.Y; y < square.Max.Y; y++ {
		for x := square.Min.X; x < square.Max.X; x++ {
			img.Set(x, y, color.Black)
		}
	}
	path := filepath.Join(t.TempDir(), name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPictureDiffWithCut(t *testing.T) {
	plain := picture(t, "plain.png", image.Rectangle{})
	// The square lies in the lower right part, inside the cut.
	marked := picture(t, "marked.png", image.Rect(170, 170, 190, 190))
	atOther := picture(t, "other.png", image.Rect(120, 120, 140, 140))
	cut := [4]int{100, 100, 100, 100}

	if n := reportPictureDiff(plain, marked, cut, cut, 16, 8); n != 1 {
		t.Errorf("change inside the cut: %d regions, want 1", n)
	}
	if n := reportPictureDiff(marked, marked, cut, cut, 16, 8); n != 0 {
		t.Errorf("same picture: %d regions, want 0", n)
	}
	// The same content at another place, each picture cut with its own box.
	if n := reportPictureDiff(marked, atOther, [4]int{100, 100, 50, 50}, [4]int{150, 150, 50, 50}, 16, 8); n != 0 {
		t.Errorf("same body at two places: %d regions, want 0", n)
	}
	// A cut outside the picture is not a comparison of the whole picture.
	if n := reportPictureDiff(plain, plain, [4]int{500, 500, 50, 50}, [4]int{500, 500, 50, 50}, 16, 8); n != -1 {
		t.Errorf("cut outside the picture: %d, want -1", n)
	}
}

func TestDiffBoxes(t *testing.T) {
	none, crop := [4]int{}, [4]int{1, 2, 30, 40}
	body, refBody := [4]int{5, 5, 90, 90}, [4]int{9, 9, 90, 90}
	for _, c := range []struct {
		name                     string
		cropBody                 bool
		crop, body, refBody      [4]int
		wantBox, wantReferenceBx [4]int
	}{
		{"no cut keeps both whole", false, none, body, refBody, none, none},
		{"rectangle applies to both", false, crop, body, refBody, crop, crop},
		{"each its own body", true, none, body, refBody, body, refBody},
		{"reference without a note", true, none, body, none, none, none},
	} {
		box, ref := diffBoxes(c.cropBody, c.crop, c.body, c.refBody)
		if box != c.wantBox || ref != c.wantReferenceBx {
			t.Errorf("%s: got %v and %v", c.name, box, ref)
		}
	}
}

func TestSamePath(t *testing.T) {
	path := picture(t, "base.png", image.Rectangle{})
	dir := filepath.Dir(path)
	if !samePath(path, filepath.Join(dir, "..", filepath.Base(dir), "base.png")) {
		t.Error("the same file through another spelling was not recognised")
	}
	if !samePath(filepath.Join(dir, "new.png"), filepath.Join(dir, "NEW.png")) {
		t.Error("a file that does not exist yet was not recognised")
	}
	if samePath(path, filepath.Join(dir, "new.png")) {
		t.Error("two different files count as one")
	}
}

func TestImageFromBGRAIsOpaque(t *testing.T) {
	// Two pixels in GDI order, blue first; the fourth byte is no opacity.
	img := imageFromBGRA([]byte{10, 20, 200, 0, 10, 20, 200, 100}, 2, 1)
	want := color.RGBA{R: 200, G: 20, B: 10, A: 255}
	for x := range 2 {
		if got := img.RGBAAt(x, 0); got != want {
			t.Errorf("pixel %d: %v, want %v", x, got, want)
		}
	}
}

func TestShotSlug(t *testing.T) {
	for in, want := range map[string]string{"": "window", "Übung 1.docx - Word": "bung-1-docx---Word"} {
		if got := shotSlug(in); got != want {
			t.Errorf("shotSlug(%q) = %q, want %q", in, got, want)
		}
	}
	if n := len(shotSlug(strings.Repeat("Seite ", 100))); n > 80 {
		t.Errorf("a long title gives a name of %d characters", n)
	}
}

func TestPlausibleImage(t *testing.T) {
	// A colourful title bar of the given height over a body of one colour.
	window := func(bar int, body color.Color) image.Image {
		img := image.NewRGBA(image.Rect(0, 0, 400, 400))
		for y := range 400 {
			for x := range 400 {
				if y < bar {
					img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 90, A: 255})
				} else {
					img.Set(x, y, body)
				}
			}
		}
		return img
	}
	for _, c := range []struct {
		name string
		img  image.Image
		want bool
	}{
		{"blank", window(0, color.White), false},
		{"title bar over an undrawn black body", window(20, color.Black), false},
		{"title bar over an empty white page", window(20, color.White), true},
		{"half of the window drawn", window(200, color.Black), true},
	} {
		if got, n := plausibleImage(c.img, 4); got != c.want {
			t.Errorf("%s: plausible %v with %d colours, want %v", c.name, got, n, c.want)
		}
	}
}

func TestShortenKeepsWholeCharacters(t *testing.T) {
	text := strings.Repeat("a", 59) + "\u00e4\u00f6"
	got := shorten(text, 60)
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var back string
	if err := json.Unmarshal(raw, &back); err != nil || back != got {
		t.Errorf("%q comes back from a baseline as %q", got, back)
	}
	if short := "k\u00fcrzer"; shorten(short, 60) != short {
		t.Error("a short text was changed")
	}
}

func TestFormatChanges(t *testing.T) {
	before := map[string]string{"size": "12.0 pt", "alignment": "left", "indentLeading": "0.0 pt", "subscript": "mixed"}
	after := map[string]string{"size": "12.0 pt", "alignment": "centered", "indentLeading": "36.0 pt", "style": "Titel", "subscript": notSupported}
	got := strings.Join(formatChanges(before, after), "; ")
	if want := `alignment "left" to "centered"; indentLeading "0.0 pt" to "36.0 pt"`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestPickName(t *testing.T) {
	names := []string{"Plan-alt.xlsx", "Plan.xlsx", "Kosten.xlsx"}
	for want, index := range map[string]int{"plan.xlsx": 1, "kosten": 2, "alt": 0, "Plan": -1, "Umsatz": -1} {
		if got, err := pickName(names, want); got != index || (err != nil) != (index < 0) {
			t.Errorf("pickName(%q) = %d, %v, want %d", want, got, err, index)
		}
	}
}

func TestOfficeNumber(t *testing.T) {
	double := func(f float64) int64 { return int64(math.Float64bits(f)) }
	for _, c := range []struct {
		vt   uint16
		val  int64
		want string
	}{
		{5, double(1234567), "1234567"},
		{5, double(-0.05), "-0.05"},
		{5, double(42), "42"},
		{6, 425000, "42.5"},
		{6, 1000000, "100"},
		{6, 0, "0"},
		{6, -500, "-0.05"},
		{6, math.MinInt64, "-922337203685477.5808"},
		{10, 0x800A07FA, "#N/A"},
		{4, int64(math.Float32bits(9999999)), "9999999"}, // Word: sizes differ in the selection
		{4, int64(math.Float32bits(11.5)), "11.5"},
		{10, -2146826281, "#DIV/0!"}, // the same kind of number, sign extended
		{10, 0x80004005, "error 0x80004005"},
	} {
		if got, ok := officeNumber(c.vt, c.val); !ok || got != c.want {
			t.Errorf("officeNumber(%d, %d) = %q, want %q", c.vt, c.val, got, c.want)
		}
	}
	if _, ok := officeNumber(8, 0); ok {
		t.Error("a string is no number")
	}
}

func TestCellCountOfAWholeSheet(t *testing.T) {
	if n := cellCount(1048576, 16384); n != 1<<34 {
		t.Errorf("a whole sheet has %d cells, want %d", n, int64(1)<<34)
	}
}

func TestCellHolds(t *testing.T) {
	for _, c := range []struct {
		want, formula, display string
		holds                  bool
	}{
		{"42", "42", "42,00 \u20ac", true},
		{"0.5", "0.5", "50 %", true},
		{" 42", "42", "42", true},
		{"Notiz", "Notiz", "Notiz", true},
		{"=sum(b1:b2)", "=SUM(B1:B2)", "7", true},
		{"42.0", "42", "42", true},
		{"1e3", "1000", "1000", true},
		{"42", "41", "41", false},
		{"Notiz", "notiz", "notiz", false},
		{"42", "", "", false},
	} {
		if got := cellHolds(c.want, c.formula, c.display); got != c.holds {
			t.Errorf("cellHolds(%q, %q, %q) = %v", c.want, c.formula, c.display, got)
		}
	}
}

func TestEndsWithText(t *testing.T) {
	if !endsWithText("Eins\rNotiz von tes\r", "Notiz von tes") || !endsWithText("Eins\rzwei\rdrei\r", "zwei\ndrei\n") {
		t.Error("the appended text was not recognised")
	}
	if endsWithText("Notiz von tes\rEins\r", "Notiz von tes") {
		t.Error("an old occurrence counts as appended")
	}
}

func TestNumberArgs(t *testing.T) {
	interval, rounds := 2, 10
	if err := numberArgs([]string{"5"}, &interval, &rounds); err != nil || interval != 5 || rounds != 10 {
		t.Errorf("interval %d, rounds %d, %v", interval, rounds, err)
	}
	for _, args := range [][]string{{"5s"}, {"1", "2", "3"}} {
		if numberArgs(args, &interval, &rounds) == nil {
			t.Errorf("%q was accepted", args)
		}
	}
}
