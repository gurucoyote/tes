package main

import (
	"slices"
	"testing"
)

func TestOrderIndices(t *testing.T) {
	at := func(left, top int32) positioned { return positioned{top: top, left: left, right: left + 100} }
	cases := []struct {
		name string
		p    []positioned
		want []int
	}{
		{"two staggered columns are read one after the other",
			[]positioned{at(300, 50), at(300, 94), at(0, 20), at(0, 64)}, []int{2, 3, 0, 1}},
		{"a lone button beside two columns is still read",
			[]positioned{at(0, 20), at(0, 64), at(300, 50), at(300, 94), at(600, 200)}, []int{0, 1, 2, 3, 4}},
		{"a row above the primary monitor comes before the one that crosses its edge",
			[]positioned{at(0, 30), at(0, -5), at(0, -40)}, []int{2, 1, 0}},
		{"a label left of the primary monitor comes before its field",
			[]positioned{at(20, 10), at(-120, 12)}, []int{1, 0}},
	}
	for _, c := range cases {
		if got := orderIndices(c.p); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// Whatever the layout, the order is a permutation: reading order must never
// lose or repeat an element.
func FuzzOrderIndicesPermutation(f *testing.F) {
	f.Add([]byte{0, 20, 0, 64, 30, 50, 30, 94, 60, 200})
	f.Fuzz(func(t *testing.T, b []byte) {
		var p []positioned
		for i := 0; i+1 < len(b); i += 2 {
			left := int32(b[i])*10 - 1000
			p = append(p, positioned{top: int32(b[i+1])*4 - 400, left: left, right: left + 80})
		}
		got := orderIndices(p)
		slices.Sort(got)
		if len(got) != len(p) {
			t.Fatalf("%d of %d elements left in %v", len(got), len(p), p)
		}
		for i, v := range got {
			if i != v {
				t.Fatalf("not a permutation: %v", got)
			}
		}
	})
}
