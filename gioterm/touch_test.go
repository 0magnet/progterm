//go:build (cgo && unix) || js

package gioterm

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/0magnet/gio/f32"
	"github.com/0magnet/gio/io/pointer"

	"github.com/0magnet/progterm/glterm"
)

func describe(es []glterm.MouseEvent) string {
	var s []string
	for _, e := range es {
		s = append(s, fmt.Sprintf("%v/%v@%v,%v", e.Button, e.Action, e.X, e.Y))
	}
	return strings.Join(s, " ")
}

func TestTouch(t *testing.T) {
	t0 := time.Unix(0, 0)
	ev := func(k pointer.Kind, x float32) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Touch, Position: f32.Pt(x, 5)}
	}
	left, right := glterm.ButtonLeft, glterm.ButtonRight
	tests := []struct {
		name string
		run  func(*touch) []glterm.MouseEvent
		want []glterm.MouseEvent
	}{
		{"tap", func(tc *touch) []glterm.MouseEvent {
			tc.event(ev(pointer.Press, 10), t0, 8, 16)
			return tc.event(ev(pointer.Release, 11), t0.Add(100*time.Millisecond), 8, 16)
		}, []glterm.MouseEvent{{X: 10, Y: 5, Button: left, Action: glterm.Press}, {X: 11, Y: 5, Button: left, Action: glterm.Release}}},

		{"drag selects", func(tc *touch) []glterm.MouseEvent {
			tc.event(ev(pointer.Press, 10), t0, 8, 16)
			out := tc.event(ev(pointer.Drag, 13), t0, 8, 16) // within the slop
			out = append(out, tc.event(ev(pointer.Drag, 40), t0, 8, 16)...)
			return append(out, tc.event(ev(pointer.Release, 40), t0, 8, 16)...)
		}, []glterm.MouseEvent{{X: 10, Y: 5, Button: left, Action: glterm.Press}, {X: 40, Y: 5, Action: glterm.Move}, {X: 40, Y: 5, Action: glterm.Move}, {X: 40, Y: 5, Button: left, Action: glterm.Release}}},

		{"vertical drag scrolls a line a row", func(tc *touch) []glterm.MouseEvent {
			at := func(y float32) pointer.Event {
				return pointer.Event{Kind: pointer.Drag, Source: pointer.Touch, Position: f32.Pt(10, y)}
			}
			tc.event(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, Position: f32.Pt(10, 100)}, t0, 8, 16)
			out := tc.event(at(105), t0, 8, 16)                // within the slop
			out = append(out, tc.event(at(140), t0, 8, 16)...) // down two rows: two lines up
			out = append(out, tc.event(at(110), t0, 8, 16)...) // back up past a row: one line down
			return append(out, tc.event(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, Position: f32.Pt(10, 110)}, t0, 8, 16)...)
		}, []glterm.MouseEvent{
			{X: 10, Y: 140, Button: glterm.WheelUp, Action: glterm.Press, Lines: 1},
			{X: 10, Y: 140, Button: glterm.WheelUp, Action: glterm.Press, Lines: 1},
			{X: 10, Y: 110, Button: glterm.WheelDown, Action: glterm.Press, Lines: 1},
		}},

		{"long press selects the word and opens the menu below it, with no room above", func(tc *touch) []glterm.MouseEvent {
			tc.event(ev(pointer.Press, 10), t0, 8, 16)
			if out := tc.expire(t0.Add(longPress-time.Millisecond), 16, 22); out != nil {
				return out
			}
			out := tc.expire(t0.Add(longPress), 16, 22)
			out = append(out, tc.event(ev(pointer.Drag, 50), t0, 8, 16)...)
			return append(out, tc.event(ev(pointer.Release, 50), t0, 8, 16)...)
		}, []glterm.MouseEvent{{X: 10, Y: 5, Button: left, Action: glterm.Press}, {X: 10, Y: 5, Button: left, Action: glterm.Release}, {X: 10, Y: 5, Button: left, Action: glterm.Press}, {X: 10, Y: 5, Button: left, Action: glterm.Release}, {X: 10, Y: 38, Button: right, Action: glterm.Press}}},
	}
	for _, tt := range tests {
		var tc touch
		if got := tt.run(&tc); describe(got) != describe(tt.want) {
			t.Errorf("%s: sent %s, want %s", tt.name, describe(got), describe(tt.want))
		}
	}
}

func TestPinch(t *testing.T) {
	ev := func(k pointer.Kind, id pointer.ID, x float32) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Touch, PointerID: id, Position: f32.Pt(x, 50)}
	}
	var p pinch
	var tc touch
	zoom := 1.0
	t0 := time.Unix(0, 0)

	// One finger starts a selection; the pinch leaves it alone.
	tc.event(ev(pointer.Press, 1, 100), t0, 8, 16)
	if p.event(ev(pointer.Press, 1, 100), &zoom) {
		t.Fatal("one finger was taken for a pinch")
	}
	tc.event(ev(pointer.Drag, 1, 140), t0, 8, 16)

	// A second finger makes it a pinch, and the selection is let go.
	if !p.event(ev(pointer.Press, 2, 200), &zoom) {
		t.Fatal("two fingers were not a pinch")
	}
	if got := describe(tc.abort()); got != describe([]glterm.MouseEvent{{X: 100, Y: 50, Button: glterm.ButtonLeft, Action: glterm.Release}}) {
		t.Errorf("the selection was not let go: %s", got)
	}

	// Fingers twice as far apart, 100 to 200 becoming 100 to 300.
	p.event(ev(pointer.Drag, 2, 300), &zoom)
	if zoom < 1.4 || zoom > 1.5 {
		t.Errorf("fingers twice as far apart gave zoom %v", zoom)
	}

	// The pinch keeps the touch until the last finger is up.
	if !p.event(ev(pointer.Release, 2, 300), &zoom) || !p.event(ev(pointer.Drag, 1, 120), &zoom) {
		t.Error("the finger left after a pinch was let through")
	}
	if !p.event(ev(pointer.Release, 1, 120), &zoom) || p.on {
		t.Error("the pinch did not end with the last finger")
	}
	if p.event(ev(pointer.Press, 3, 10), &zoom) {
		t.Error("a new touch after the pinch was taken by it")
	}
}

// TestPinchAfterCancel checks that a pinch cut off by a cancel, as Gio sends
// when the window loses focus for Home, leaves nothing behind. The fingers'
// releases never come, and the next pinch must scale from its own start.
func TestPinchAfterCancel(t *testing.T) {
	ev := func(k pointer.Kind, id pointer.ID, x float32) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Touch, PointerID: id, Position: f32.Pt(x, 50)}
	}
	var p pinch
	var tc touch
	var sp surfaceTouch
	zoom := 1.0
	p.event(ev(pointer.Press, 0, 100), &zoom)
	p.event(ev(pointer.Press, 1, 200), &zoom)
	p.event(ev(pointer.Drag, 1, 300), &zoom)
	before := zoom
	if before <= 1 {
		t.Fatalf("the first pinch did not zoom: %v", before)
	}

	touchCancel(nil, &tc, &p, &sp)
	if p.on || len(p.at) != 0 || len(p.down) != 0 {
		t.Fatalf("the cancel left the pinch on %v with fingers %v %v", p.on, p.at, p.down)
	}

	// Back in the app, one finger drags. It is not a pinch and moves no zoom.
	if p.event(ev(pointer.Press, 0, 500), &zoom) || p.event(ev(pointer.Drag, 0, 900), &zoom) {
		t.Fatal("one finger after the cancel was taken for a pinch")
	}
	if zoom != before {
		t.Fatalf("one finger after the cancel changed the zoom from %v to %v", before, zoom)
	}

	// A fresh pinch starts from its own fingers and the zoom it found.
	if !p.event(ev(pointer.Press, 1, 1000), &zoom) || zoom != before {
		t.Fatalf("the fresh pinch's start moved the zoom from %v to %v", before, zoom)
	}
	p.event(ev(pointer.Drag, 1, 1000), &zoom)
	if zoom != before {
		t.Fatalf("a fresh pinch that has not moved changed the zoom from %v to %v", before, zoom)
	}
	p.event(ev(pointer.Drag, 1, 1100), &zoom) // 100 apart becoming 200
	if want := glterm.PinchZoom(before, 100, 200); zoom != want {
		t.Errorf("the fresh pinch gave zoom %v, want %v from its own start", zoom, want)
	}
}

// TestPinchFingerLiftedElsewhere checks that a finger lifted over the strip or
// the extra keys, whose release the terminal never sees, is still forgotten.
func TestPinchFingerLiftedElsewhere(t *testing.T) {
	ev := func(k pointer.Kind, id pointer.ID, x float32) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Touch, PointerID: id, Position: f32.Pt(x, 50)}
	}
	var p pinch
	zoom := 1.0

	// A finger pressed on the terminal and lifted over the strip.
	p.event(ev(pointer.Press, 1, 100), &zoom)
	if p.eventAnywhere(ev(pointer.Release, 1, 100), &zoom) {
		t.Fatal("a lone finger's release was taken by the pinch")
	}
	if p.event(ev(pointer.Press, 0, 300), &zoom) {
		t.Fatal("the finger lifted over the strip stayed down as a second finger")
	}

	// A pinch whose fingers both lift over the extra keys ends.
	p.event(ev(pointer.Press, 1, 400), &zoom)
	if !p.on {
		t.Fatal("two fingers were not a pinch")
	}
	if !p.eventAnywhere(ev(pointer.Release, 0, 300), &zoom) || !p.eventAnywhere(ev(pointer.Release, 1, 400), &zoom) {
		t.Fatal("the pinch did not take its fingers' releases off the terminal")
	}
	if p.on || len(p.at) != 0 {
		t.Fatalf("the pinch stayed on %v with fingers %v", p.on, p.at)
	}
	if p.event(ev(pointer.Press, 2, 10), &zoom) || zoom != 1 {
		t.Errorf("a new finger after the pinch was taken by it, zoom %v", zoom)
	}
}

// TestPinchDistIsTheFirstTwoFingers checks that a third finger does not pick
// another pair at random, which made the zoom jump.
func TestPinchDistIsTheFirstTwoFingers(t *testing.T) {
	ev := func(id pointer.ID, x float32) pointer.Event {
		return pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: id, Position: f32.Pt(x, 0)}
	}
	var p pinch
	zoom := 1.0
	for i, x := range []float32{100, 200, 900} {
		p.event(ev(pointer.ID(i), x), &zoom)
	}
	for range 20 {
		if d := p.dist(); d != 100 {
			t.Fatalf("dist %v, want 100 between the first two fingers", d)
		}
	}
}

// TestKeyboardOnPointer checks that only a tap on the terminal brings up the
// keyboard, as each event is asked about before the touch takes it.
func TestKeyboardOnPointer(t *testing.T) {
	t0 := time.Unix(0, 0)
	ev := func(k pointer.Kind, x, y float32) pointer.Event {
		return pointer.Event{Kind: k, Source: pointer.Touch, Position: f32.Pt(x, y)}
	}
	shown := func(tc *touch, es ...pointer.Event) (n int) {
		now := t0
		for _, e := range es {
			if keyboardOnPointer(e, tc, true) {
				n++
			}
			now = now.Add(100 * time.Millisecond)
			tc.expire(now, 16, 22)
			tc.event(e, now, 8, 16)
		}
		return n
	}
	if n := shown(&touch{}, ev(pointer.Press, 10, 10), ev(pointer.Release, 11, 10)); n != 1 {
		t.Errorf("a tap showed the keyboard %d times", n)
	}
	if n := shown(&touch{}, ev(pointer.Press, 10, 10), ev(pointer.Drag, 10, 60), ev(pointer.Release, 10, 60)); n != 0 {
		t.Error("a scroll showed the keyboard")
	}
	if n := shown(&touch{}, ev(pointer.Press, 10, 10), ev(pointer.Drag, 60, 12), ev(pointer.Release, 60, 12)); n != 0 {
		t.Error("a selection showed the keyboard")
	}
	long := []pointer.Event{ev(pointer.Press, 10, 10)}
	for range 6 {
		long = append(long, ev(pointer.Drag, 10, 10))
	}
	if n := shown(&touch{}, append(long, ev(pointer.Release, 10, 10))...); n != 0 {
		t.Error("a long press showed the keyboard")
	}
	if !keyboardOnPointer(ev(pointer.Press, 10, 10), &touch{}, false) {
		t.Error("a press off the terminal, on the tab strip, did not show the keyboard")
	}
	mouse := pointer.Event{Kind: pointer.Press, Source: pointer.Mouse}
	if !keyboardOnPointer(mouse, &touch{}, true) {
		t.Error("a mouse press did not show the keyboard")
	}
}
