//go:build (cgo && unix) || js

package gioterm

import (
	"testing"

	"github.com/0magnet/gio/f32"
	"github.com/0magnet/gio/io/pointer"

	"github.com/0magnet/progterm/glterm"
)

func touchAt(kind pointer.Kind, id pointer.ID, x, y float32) pointer.Event {
	return pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: id, Position: f32.Pt(x, y)}
}

// One finger on a surface is the pointer: a press, moves and a release.
func TestSurfaceTouchOneFingerIsThePointer(t *testing.T) {
	var s surfaceTouch
	want := []glterm.Action{glterm.Press, glterm.Move, glterm.Release}
	for i, e := range []pointer.Event{
		touchAt(pointer.Press, 1, 10, 10),
		touchAt(pointer.Drag, 1, 20, 30),
		touchAt(pointer.Release, 1, 20, 30),
	} {
		out := s.event(e)
		if out.pinch != nil || len(out.mouse) != 1 || out.mouse[0].Action != want[i] {
			t.Fatalf("event %d gave %+v, want a %v", i, out, want[i])
		}
	}
}

// A second finger starts a pinch at the fingers' middle, the pinch follows
// them, and the finger left when it ends is dropped until it is up.
func TestSurfaceTouchTwoFingersPinch(t *testing.T) {
	var s surfaceTouch
	s.event(touchAt(pointer.Press, 1, 100, 100))
	out := s.event(touchAt(pointer.Press, 2, 200, 100))
	if p := out.pinch; p == nil || p.Phase != glterm.PinchStart || p.X != 150 || p.Y != 100 || p.Dist != 100 {
		t.Fatalf("second finger gave %+v, want a pinch start at 150,100 100 apart", out)
	}
	if out := s.event(touchAt(pointer.Drag, 1, 0, 100)); out.pinch != nil || len(out.mouse) != 0 {
		t.Fatalf("a finger moving gave %+v at once, want it kept for the frame's end", out)
	}
	s.event(touchAt(pointer.Drag, 2, 300, 100))
	p := s.flush()
	if p == nil || p.Phase != glterm.PinchMove || p.Dist != 300 || p.X != 150 {
		t.Fatalf("both fingers moving gave %+v at the frame's end, want a pinch move 300 apart about 150", p)
	}
	if s.flush() != nil {
		t.Fatal("a frame with no move gave a pinch move")
	}
	out = s.event(touchAt(pointer.Release, 2, 300, 100))
	if p := out.pinch; p == nil || p.Phase != glterm.PinchEnd {
		t.Fatalf("a finger let go gave %+v, want the pinch's end", out)
	}
	for _, e := range []pointer.Event{touchAt(pointer.Drag, 1, 120, 100), touchAt(pointer.Release, 1, 120, 100)} {
		if out := s.event(e); out.pinch != nil || len(out.mouse) != 0 {
			t.Fatalf("the finger left gave %+v, want nothing", out)
		}
	}
	if out := s.event(touchAt(pointer.Press, 3, 5, 5)); len(out.mouse) != 1 || out.mouse[0].Action != glterm.Press {
		t.Fatalf("a new touch gave %+v, want a press", out)
	}
}
