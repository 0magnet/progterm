package glterm

import (
	"image"
	"image/color"
	"testing"
)

func TestNetWMIcon(t *testing.T) {
	icon := image.NewNRGBA(image.Rect(0, 0, 96, 48))
	for y := range 48 {
		for x := range 96 {
			icon.SetNRGBA(x, y, color.NRGBA{R: 0x10, G: 0x20, B: 0x30, A: 0xff})
		}
	}
	got := NetWMIcon(icon)
	at := 0
	for _, n := range iconSizes {
		if n > 96 {
			break // not made larger than it is
		}
		if got[at] != uint32(n) || got[at+1] != uint32(n) { //nolint:gosec // small sizes
			t.Fatalf("size %d: header %d x %d", n, got[at], got[at+1])
		}
		px := got[at+2:]
		// Twice as wide as tall: a clear band above, the image across the middle.
		if px[0] != 0 || px[(n/2)*n+n/2] != 0xff102030 {
			t.Fatalf("size %d: corner %#x, middle %#x", n, px[0], px[(n/2)*n+n/2])
		}
		at += 2 + n*n
	}
	if at != len(got) {
		t.Fatalf("%d items, want %d", len(got), at)
	}
}
