//go:build (cgo && unix) || js

package gioterm

import (
	"testing"

	"github.com/0magnet/gio/f32"
	"github.com/0magnet/gio/io/key"
	"github.com/0magnet/gio/io/pointer"

	"github.com/0magnet/progterm/glterm"
)

// A wheel step says how far it scrolled, so a program can scroll by it
// rather than by a notch, and which way.
func TestAWheelStepSaysHowFarItScrolled(t *testing.T) {
	var held pointer.Buttons
	for _, c := range []struct {
		scroll f32.Point
		mods   key.Modifiers
		button glterm.Button
		want   float32
	}{
		{f32.Pt(0, 37), 0, glterm.WheelDown, 37},
		{f32.Pt(0, -12), 0, glterm.WheelUp, -12},
		{f32.Pt(-20, 0), key.ModShift, glterm.WheelUp, -20},
		{f32.Pt(20, 0), key.ModShift, glterm.WheelDown, 20},
	} {
		got := termMouse(pointer.Event{Kind: pointer.Scroll, Scroll: c.scroll, Modifiers: c.mods}, &held, false)
		if len(got) != 1 || got[0].Button != c.button || got[0].Scroll != c.want {
			t.Errorf("a scroll of %v gave %+v, want %v by %v", c.scroll, got, c.button, c.want)
		}
	}
}

// Through X11 a wheel step is a notch whatever its size, so it says no
// distance and a program takes it as one.
func TestAWheelNotchSaysNoDistance(t *testing.T) {
	var held pointer.Buttons
	got := termMouse(pointer.Event{Kind: pointer.Scroll, Scroll: f32.Pt(0, 10)}, &held, true)
	if len(got) != 1 || got[0].Button != glterm.WheelDown || got[0].Scroll != 0 {
		t.Errorf("an X11 notch down gave %+v, want WheelDown with no distance", got)
	}
}

// A touchpad's drift to a side is no step of the wheel.
func TestASidewaysSlideIsNoWheelStep(t *testing.T) {
	var held pointer.Buttons
	if got := termMouse(pointer.Event{Kind: pointer.Scroll, Scroll: f32.Pt(9, 0)}, &held, false); len(got) != 0 {
		t.Errorf("a slide to the right gave %+v", got)
	}
}
