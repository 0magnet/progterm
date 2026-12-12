//go:build (cgo && unix) || js

package gioterm

import (
	"image"
	"testing"
)

func TestRectsLess(t *testing.T) {
	r := image.Rect(0, 0, 100, 50)
	got := rectsLess(r, []image.Rectangle{image.Rect(20, 10, 60, 40), image.Rect(90, 0, 200, 200)})
	area := 0
	for i, a := range got {
		area += a.Dx() * a.Dy()
		for _, b := range got[i+1:] {
			if a.Overlaps(b) {
				t.Errorf("%v overlaps %v", a, b)
			}
		}
		if a.Overlaps(image.Rect(20, 10, 60, 40)) || a.Overlaps(image.Rect(90, 0, 200, 200)) || !a.In(r) {
			t.Errorf("%v is in a hole or out of %v", a, r)
		}
	}
	if want := 100*50 - 40*30 - 10*50; area != want {
		t.Errorf("area %d, want %d", area, want)
	}
}
