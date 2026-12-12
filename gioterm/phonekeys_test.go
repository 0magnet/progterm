//go:build (cgo && unix) || js

package gioterm

import (
	"image"
	"testing"

	"github.com/0magnet/gio/io/key"

	"github.com/0magnet/progterm/glterm"
)

// sent is what keys send to the program, in normal cursor mode.
func sent(keys []glterm.KeyEvent) string {
	s := ""
	for _, k := range keys {
		s += glterm.Encode(k, false)
	}
	return s
}

func TestPhoneModifiersVolumeDownIsCtrl(t *testing.T) {
	var m phoneModifiers
	if m.text("c") != nil {
		t.Fatal("text with no modifier is not plain")
	}
	m.volume(key.Event{Name: key.NameVolumeDown, State: key.Press})
	if got := sent(m.text("c")); got != "\x03" {
		t.Fatalf("Volume Down+c = %q, want ^C", got)
	}
	m.volume(key.Event{Name: key.NameVolumeDown, State: key.Release})
	if m.text("c") != nil {
		t.Fatal("Volume Down released, text is still modified")
	}
}

func TestPhoneModifiersVolumeUp(t *testing.T) {
	var m phoneModifiers
	m.volume(key.Event{Name: key.NameVolumeUp, State: key.Press})
	for in, want := range map[string]string{
		"w": "\x1b[A", "a": "\x1b[D", "s": "\x1b[B", "d": "\x1b[C", "e": "\x1b", "t": "\t",
		"u": "_", "l": "|", "h": "~", ".": "\x1c", "b": "\x1bb", "1": "\x1bOP",
		"v": "", "q": "",
	} {
		if got := sent(m.text(in)); got != want {
			t.Errorf("Volume Up+%s = %q, want %q", in, got, want)
		}
	}
	if !m.extraKeysHidden {
		t.Error("Volume Up+q did not put the extra keys away")
	}
}

func TestPhoneModifiersStickyAppliesOnce(t *testing.T) {
	m := phoneModifiers{ctrl: true}
	if got := sent(m.text("cd")); got != "\x03d" {
		t.Fatalf("sticky CTRL then cd = %q, want ^C d", got)
	}
	if m.ctrl || m.text("c") != nil {
		t.Fatal("sticky CTRL stayed on")
	}
	m.alt = true
	if got := glterm.Encode(m.key(glterm.KeyEvent{Key: glterm.KeyLeft}), false); got != "\x1b[1;3D" {
		t.Fatalf("sticky ALT then Left = %q", got)
	}
}

func TestExtraKeyAt(t *testing.T) {
	size := image.Pt(700, 100)
	for _, c := range []struct {
		at   image.Point
		want string
	}{{image.Pt(0, 0), "ESC"}, {image.Pt(699, 0), "PGUP"}, {image.Pt(150, 99), "CTRL"}, {image.Pt(450, 60), "↓"}} {
		k, ok := extraKeyAt(size, c.at)
		if !ok || k.label != c.want {
			t.Errorf("extraKeyAt(%v) = %q, want %q", c.at, k.label, c.want)
		}
	}
	if _, ok := extraKeyAt(size, image.Pt(0, 100)); ok {
		t.Error("a point below the row is a key")
	}
}
