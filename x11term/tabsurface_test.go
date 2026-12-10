//go:build unix && !android && !ios

package x11term

import (
	"image"
	"image/color"
	"image/draw"
	"os"
	"testing"
	"time"

	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"

	"github.com/0magnet/progterm/glterm"
)

// A program in a tab draws on its TabSurface, which the window shows and
// sends the pointer to. Ctrl+C interrupts the program, and the cells come
// back when its command ends.
func TestXvfbTabSurface(t *testing.T) {
	disp := xvfb(t)
	o := newOther(t, disp)
	red := color.RGBA{0xff, 0, 0, 0xff}
	pressed := make(chan glterm.MouseEvent, 1)
	interrupted := make(chan struct{})
	run := func(tty *os.File, sig <-chan os.Signal) int {
		tty.WriteString("\x1b]133;C\x1b\\") //nolint:errcheck,gosec // a command starts
		ts, err := glterm.TabSurfaceOpen(tty)
		if err != nil {
			t.Error(err)
			return 1
		}
		size, _ := ts.Size()
		img := image.NewRGBA(image.Rectangle{Max: size})
		draw.Draw(img, img.Bounds(), &image.Uniform{red}, image.Point{}, draw.Src)
		ts.Present(img, nil)
		go func() {
			for e := range ts.Events() {
				if e.Kind == glterm.TabSurfacePointer && e.Mouse.Action == glterm.Press {
					select {
					case pressed <- e.Mouse:
					default:
					}
				}
			}
		}()
		<-sig
		close(interrupted)
		// As a shell unwinding: the terminal drops what is written as it
		// takes the Ctrl+C, unread, which the end mark must come after.
		time.Sleep(50 * time.Millisecond)
		tty.WriteString("\x1b]133;D;130\x1b\\") //nolint:errcheck,gosec // the command ends
		<-sig                                   // the window's hangup
		return 0
	}
	w, err := open(glterm.Options{Run: run, Font: "Go Mono 10", Title: "x11term-test"}, disp)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- w.run() }()
	eventually(t, "the first tab", func() bool { return on(w, func() int { return len(w.ts.List) }) == 1 })
	xproto.SetInputFocusChecked(o.c, xproto.InputFocusParent, w.win, xproto.TimeCurrentTime).Check() //nolint:errcheck,gosec // seen below

	pixel := func(x, y int) color.RGBA {
		img, err := xproto.GetImage(o.c, xproto.ImageFormatZPixmap, xproto.Drawable(w.win), int16(x), int16(y), 1, 1, 0xffffffff).Reply() //nolint:gosec // small
		if err != nil || len(img.Data) < 3 {
			return color.RGBA{}
		}
		return color.RGBA{img.Data[2], img.Data[1], img.Data[0], 0xff}
	}
	at := image.Pt(30, w.stripH+20)
	eventually(t, "the surface drawn", func() bool { return pixel(at.X, at.Y) == red })

	xtest.FakeInput(o.c, xproto.MotionNotify, 0, 0, o.root, int16(at.X), int16(at.Y), 0)  //nolint:gosec // small
	xtest.FakeInput(o.c, xproto.ButtonPress, 1, 0, o.root, int16(at.X), int16(at.Y), 0)   //nolint:gosec // small
	xtest.FakeInput(o.c, xproto.ButtonRelease, 1, 0, o.root, int16(at.X), int16(at.Y), 0) //nolint:gosec // small
	select {
	case e := <-pressed:
		if e.Button != glterm.ButtonLeft || int(e.X) != at.X || int(e.Y) != at.Y-w.stripH {
			t.Fatalf("press %+v, want the left button at %d,%d", e, at.X, at.Y-w.stripH)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the surface had no press")
	}

	o.press(xkControlL, 'c')
	select {
	case <-interrupted:
	case <-time.After(5 * time.Second):
		t.Fatal("Ctrl+C did not interrupt the program")
	}
	eventually(t, "the cells back", func() bool { return pixel(at.X, at.Y) != red })

	msg := xproto.ClientMessageEvent{Format: 32, Window: w.win, Type: w.at.wmProtocols,
		Data: xproto.ClientMessageDataUnionData32New([]uint32{uint32(w.at.wmDelete), 0, 0, 0, 0})}
	xproto.SendEvent(o.c, false, w.win, 0, string(msg.Bytes()))
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the window did not close")
	}
}
