package glterm

import (
	"math"
	"testing"
)

func TestZoomKey(t *testing.T) {
	for _, c := range []struct {
		e    KeyEvent
		want float64
		ok   bool
	}{
		{KeyEvent{Rune: '=', Mods: Ctrl}, 1.1, true},
		{KeyEvent{Rune: '+', Mods: Ctrl | Shift}, 1.1, true},
		{KeyEvent{Rune: '-', Mods: Ctrl}, 1 / 1.1, true},
		{KeyEvent{Rune: '0', Mods: Ctrl}, 1, true},
		{KeyEvent{Rune: '='}, 1, false},                   // typed, not a zoom
		{KeyEvent{Rune: '=', Mods: Ctrl | Alt}, 1, false}, // left to the program
		{KeyEvent{Rune: 'c', Mods: Ctrl}, 1, false},
	} {
		got, ok := ZoomKey(c.e, 1)
		if ok != c.ok || math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%+v: zoom %v %v, want %v %v", c.e, got, ok, c.want, c.ok)
		}
	}
	if got, _ := ZoomKey(KeyEvent{Rune: '=', Mods: Ctrl}, MaxZoom); got != MaxZoom {
		t.Errorf("zoom past MaxZoom: %v", got)
	}
}

func TestPinchZoom(t *testing.T) {
	if got := PinchZoom(1, 100, 200); math.Abs(got-math.Pow(pinchStep, 4)) > 1e-9 {
		t.Errorf("fingers twice as far apart: zoom %v, want the step nearest the square root of 2", got)
	}
	for _, d := range []float32{91, 95, 105, 109} {
		if got := PinchZoom(1, 100, d); got != 1 {
			t.Errorf("fingers moved from 100 to %v moved the zoom to %v, under half a step", d, got)
		}
	}
	if got := PinchZoom(1, 100, 112); math.Abs(got-pinchStep) > 1e-9 {
		t.Errorf("a 12%% spread: zoom %v, want one step %v", got, pinchStep)
	}
	if got := PinchZoom(1.1, 100, 100); math.Abs(got-1.1) > 1e-9 {
		t.Errorf("a pinch that has not moved changed a key zoom of 1.1 to %v", got)
	}
	// A pinch at a large zoom moves by the same steps as at 1.
	big := math.Pow(pinchStep, 10)
	for d, want := range map[float32]float64{100: big, 109: big, 112: big * pinchStep, 89: big / pinchStep} {
		if got := PinchZoom(big, 100, d); math.Abs(got-want) > 1e-9 {
			t.Errorf("from zoom %v, fingers 100 then %v apart: zoom %v, want %v", big, d, got, want)
		}
	}
	if got := PinchZoom(1, 100, 1); got != MinZoom {
		t.Errorf("a pinch to nothing: zoom %v, want %v", got, MinZoom)
	}
}
