//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package glterm

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"os"
	"testing"
	"time"
)

// surfaceProgram runs prog in a session of its own, with a terminal drawing
// it in a 200 by 100 pixel tab. The program starts once the tab has its size.
func surfaceProgram(t *testing.T, prog func(tty *os.File, sig <-chan os.Signal) int) *Terminal {
	t.Helper()
	g, err := NewGrid(14)
	if err != nil {
		t.Fatal(err)
	}
	ready := make(chan struct{})
	s, err := StartFunc(func(tty *os.File, sig <-chan os.Signal) int {
		<-ready
		return prog(tty, sig)
	}, 20, 5)
	if err != nil {
		t.Fatal(err)
	}
	term := &Terminal{Sess: s, Grid: g, Scale: 2}
	term.Resize(200, 100)
	close(ready)
	t.Cleanup(func() {
		s.Close() //nolint:errcheck,gosec
		waitDone(t, s)
	})
	return term
}

func surfaceWait(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for " + what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A program opens its tab's surface by its terminal, draws on it, takes the
// pointer and keys, and is interrupted by Ctrl+C, after which its command's
// end mark gives the tab its cells back.
func TestTabSurface(t *testing.T) {
	red := color.RGBA{0xff, 0, 0, 0xff}
	opened := make(chan *TabSurface, 1)
	events := make(chan TabSurfaceEvent, 16)
	interrupted := make(chan struct{})
	term := surfaceProgram(t, func(tty *os.File, sig <-chan os.Signal) int {
		tty.WriteString("\x1b]133;C\x1b\\") //nolint:errcheck,gosec // a command starts
		ts, err := TabSurfaceOpen(tty)
		if err != nil {
			t.Error(err)
			return 1
		}
		size, scale := ts.Size()
		if size != image.Pt(200, 100) || scale != 2 {
			t.Errorf("size %v scale %v", size, scale)
		}
		img := image.NewRGBA(image.Rectangle{Max: size})
		img.SetRGBA(10, 10, red)
		ts.Present(img, []image.Rectangle{image.Rect(10, 10, 11, 11)})
		opened <- ts
		go func() {
			for e := range ts.Events() {
				events <- e
			}
		}()
		<-sig
		close(interrupted)
		// As a shell unwinding: the terminal drops what is written as it
		// takes the Ctrl+C, unread, which the end mark must come after.
		time.Sleep(50 * time.Millisecond)
		tty.WriteString("\x1b]133;D;130\x1b\\") //nolint:errcheck,gosec // the command ends
		<-ts.Done()
		<-sig // a shell at its prompt, until the tab closes
		return 0
	})
	ts := <-opened
	surfaceWait(t, "the surface to show", term.SurfaceShown)

	dst := image.NewRGBA(image.Rect(0, 0, 200, 100))
	term.Draw(dst)
	if got := dst.RGBAAt(10, 10); got != red {
		t.Fatalf("drew %v at the presented pixel", got)
	}

	term.Mouse(MouseEvent{X: 5, Y: 6, Button: ButtonLeft, Action: Press})
	term.Text("q")
	term.Resize(300, 120)
	want := []TabSurfaceEvent{
		{Kind: TabSurfacePointer, Mouse: MouseEvent{X: 5, Y: 6, Button: ButtonLeft, Action: Press}},
		{Kind: TabSurfaceKey, Key: KeyEvent{Rune: 'q'}},
		{Kind: TabSurfaceResize, Size: image.Pt(300, 120), Scale: 2},
	}
	for _, w := range want {
		select {
		case e := <-events:
			if e != w {
				t.Fatalf("event %+v, want %+v", e, w)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no event, want %+v", w)
		}
	}

	term.Key(KeyEvent{Rune: 'c', Mods: Ctrl})
	select {
	case <-interrupted:
	case <-time.After(5 * time.Second):
		t.Fatal("Ctrl+C on a surface did not interrupt the program")
	}
	surfaceWait(t, "the command's end to close the surface", func() bool { return !term.SurfaceShown() })
	select {
	case <-ts.Done():
	default:
		t.Fatal("the surface closed without its Done")
	}
	ts.Present(image.NewRGBA(image.Rect(0, 0, 1, 1)), nil) // after Close, nothing
}

// A second surface on the same tab waits for the first to close, and a file
// that is no tab's terminal has none.
func TestTabSurfaceOpenRefused(t *testing.T) {
	result := make(chan error, 3)
	term := surfaceProgram(t, func(tty *os.File, sig <-chan os.Signal) int {
		ts, err := TabSurfaceOpen(tty)
		if err != nil {
			result <- err
			return 1
		}
		_, err = TabSurfaceOpen(tty)
		result <- err
		ts.Close()
		ts.Close()
		again, err := TabSurfaceOpen(tty)
		result <- err
		if again != nil {
			again.Close()
		}
		<-sig
		return 0
	})
	if err := <-result; !errors.Is(err, ErrTabSurfaceTaken) {
		t.Fatalf("second open: %v", err)
	}
	if err := <-result; err != nil {
		t.Fatalf("open after close: %v", err)
	}
	surfaceWait(t, "the surface to close", func() bool { return !term.SurfaceShown() })

	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck
	if _, err := TabSurfaceOpen(f); !errors.Is(err, ErrTabSurfaceNone) {
		t.Fatalf("open on %s: %v", os.DevNull, err)
	}
}

// Closing the tab closes its surface.
func TestTabSurfaceTabClose(t *testing.T) {
	opened := make(chan *TabSurface, 1)
	term := surfaceProgram(t, func(tty *os.File, sig <-chan os.Signal) int {
		ts, err := TabSurfaceOpen(tty)
		if err != nil {
			t.Error(err)
			return 1
		}
		opened <- ts
		<-sig
		return 0
	})
	ts := <-opened
	term.Sess.Close() //nolint:errcheck,gosec
	select {
	case <-ts.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("closing the tab left its surface open")
	}
}

// A layer given to the surface is the terminal's while the surface is open.
func TestTabSurfaceLayer(t *testing.T) {
	opened := make(chan *TabSurface, 1)
	stop := make(chan struct{})
	term := surfaceProgram(t, func(tty *os.File, _ <-chan os.Signal) int {
		ts, err := TabSurfaceOpen(tty)
		if err != nil {
			t.Error(err)
			return 1
		}
		opened <- ts
		<-stop
		ts.Close()
		return 0
	})
	ts := <-opened
	if term.SurfaceLayer() != nil {
		t.Error("a layer before any was given")
	}
	ts.LayerSet("layer")
	if got := term.SurfaceLayer(); got != "layer" {
		t.Errorf("layer %v", got)
	}
	close(stop)
	surfaceWait(t, "the surface to close", func() bool { return !term.SurfaceShown() })
	if term.SurfaceLayer() != nil {
		t.Error("the layer outlived its surface")
	}
}

// An image given to the surface is the terminal's, at its rectangle, while
// the surface is open, and SurfaceFrame changes with each frame presented.
func TestTabSurfaceImage(t *testing.T) {
	opened := make(chan *TabSurface, 1)
	stop := make(chan struct{})
	term := surfaceProgram(t, func(tty *os.File, _ <-chan os.Signal) int {
		ts, err := TabSurfaceOpen(tty)
		if err != nil {
			t.Error(err)
			return 1
		}
		opened <- ts
		<-stop
		ts.Close()
		return 0
	})
	ts := <-opened
	f0, ok := term.SurfaceFrame()
	if !ok {
		t.Fatal("no surface frame with the surface open")
	}
	size, _ := ts.Size()
	ts.Present(image.NewRGBA(image.Rectangle{Max: size}), nil)
	if f1, _ := term.SurfaceFrame(); f1 == f0 {
		t.Error("the surface frame did not change with a frame presented")
	}
	r := image.Rect(0, 0, 50, 20)
	ts.ImageSet(TabSurfaceImage{At: r, Image: "image", Covers: []image.Rectangle{image.Rect(0, 0, 10, 10)}})
	if got := term.SurfaceImage(); got.Image != "image" || got.At != r || len(got.Covers) != 1 {
		t.Errorf("image %+v", got)
	}
	close(stop)
	surfaceWait(t, "the surface to close", func() bool { return !term.SurfaceShown() })
	if got := term.SurfaceImage(); got.Image != nil {
		t.Error("the image outlived its surface")
	}
}

// A surface that hides the strip has it hidden only while it is open.
func TestTabSurfaceStripHidden(t *testing.T) {
	opened := make(chan *TabSurface, 1)
	stop := make(chan struct{})
	term := surfaceProgram(t, func(tty *os.File, _ <-chan os.Signal) int {
		ts, err := TabSurfaceOpen(tty)
		if err != nil {
			t.Error(err)
			return 1
		}
		opened <- ts
		<-stop
		ts.Close()
		return 0
	})
	ts := <-opened
	if term.SurfaceStripHidden() {
		t.Error("the strip hidden before the surface asked")
	}
	ts.StripHiddenSet(true)
	if !term.SurfaceStripHidden() {
		t.Error("the strip shown after the surface hid it")
	}
	close(stop)
	surfaceWait(t, "the surface to close", func() bool { return !term.SurfaceShown() })
	if term.SurfaceStripHidden() {
		t.Error("the strip stayed hidden after the surface closed")
	}
}

// A surface hears keys let go only once it asks for them.
func TestTabSurfaceKeyReleases(t *testing.T) {
	opened := make(chan *TabSurface, 1)
	events := make(chan TabSurfaceEvent, 8)
	stop := make(chan struct{})
	term := surfaceProgram(t, func(tty *os.File, _ <-chan os.Signal) int {
		ts, err := TabSurfaceOpen(tty)
		if err != nil {
			t.Error(err)
			return 1
		}
		opened <- ts
		go func() {
			for e := range ts.Events() {
				events <- e
			}
		}()
		<-stop
		ts.Close()
		return 0
	})
	ts := <-opened
	term.KeyRelease(KeyEvent{Rune: 'z'})
	if term.SurfaceKeyReleases() {
		t.Error("releases wanted before the surface asked")
	}
	ts.KeyReleasesSet(true)
	if !term.SurfaceKeyReleases() {
		t.Error("releases not wanted after the surface asked")
	}
	term.KeyRelease(KeyEvent{Rune: 'x'})
	want := TabSurfaceEvent{Kind: TabSurfaceKeyRelease, Key: KeyEvent{Rune: 'x'}}
	select {
	case e := <-events:
		if e != want {
			t.Errorf("event %+v, want %+v", e, want)
		}
	case <-time.After(5 * time.Second):
		t.Errorf("no event, want %+v", want)
	}
	close(stop)
	surfaceWait(t, "the surface to close", func() bool { return !term.SurfaceShown() })
}

// A command run as the shell starts can open its surface before the window
// has read the prompt's marks written just ahead of it. Those marks do not
// close the surface; its command's end mark does.
func TestTabSurfaceOpenedBeforeThePromptIsRead(t *testing.T) {
	opened := make(chan *TabSurface, 1)
	end := make(chan struct{})
	surfaceProgram(t, func(tty *os.File, sig <-chan os.Signal) int {
		tty.WriteString("\x1b]133;D;0\x1b\\\x1b]133;A\x1b\\$ \x1b]133;B\x1b\\first\r\n\x1b]133;C\x1b\\") //nolint:errcheck,gosec // a prompt and a command
		ts, err := TabSurfaceOpen(tty)
		if err != nil {
			t.Error(err)
			return 1
		}
		opened <- ts
		<-end
		tty.WriteString("\x1b]133;D;0\x1b\\") //nolint:errcheck,gosec // the command ends
		<-sig
		return 0
	})
	ts := <-opened
	time.Sleep(200 * time.Millisecond)
	select {
	case <-ts.Done():
		t.Fatal("the prompt's marks closed the surface")
	default:
	}
	close(end)
	surfaceWait(t, "the end mark to close the surface", func() bool {
		select {
		case <-ts.Done():
			return true
		default:
			return false
		}
	})
}

// SurfaceDrawChanges draws what the frames presented since the last one drawn changed,
// and leaves to Draw what it cannot know.
func TestTabSurfaceDrawChanges(t *testing.T) {
	opened := make(chan *TabSurface, 1)
	stop := make(chan struct{})
	term := surfaceProgram(t, func(tty *os.File, _ <-chan os.Signal) int {
		ts, err := TabSurfaceOpen(tty)
		if err != nil {
			t.Error(err)
			return 1
		}
		opened <- ts
		<-stop
		ts.Close()
		return 0
	})
	ts := <-opened
	size, _ := ts.Size()
	img, dst := image.NewRGBA(image.Rectangle{Max: size}), image.NewRGBA(image.Rectangle{Max: size})
	ts.Present(img, nil)
	f, _ := term.SurfaceFrame()
	if _, _, ok := term.SurfaceDrawChanges(dst, f); ok {
		t.Error("changes since a frame never drawn")
	}
	term.Draw(dst)
	paint := func(r image.Rectangle, v byte) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				img.Pix[img.PixOffset(x, y)] = v
			}
		}
		ts.Present(img, []image.Rectangle{r})
	}
	paint(image.Rect(1, 1, 3, 3), 7)
	paint(image.Rect(4, 2, 9, 5), 8)
	n, drawn, ok := term.SurfaceDrawChanges(dst, f)
	if !ok || len(drawn) != 2 || n <= f || !bytes.Equal(dst.Pix, img.Pix) {
		t.Errorf("frame %d after %d drew %v, %v", n, f, drawn, ok)
	}
	for i := range 3 * undrawnMost {
		paint(image.Rect(i%7, 0, i%7+1, 6), byte(i))
	}
	if n, drawn, ok = term.SurfaceDrawChanges(dst, n); !ok || len(drawn) > undrawnMost || !bytes.Equal(dst.Pix, img.Pix) {
		t.Errorf("many frames drew %d rectangles, %v", len(drawn), ok)
	}
	if _, _, ok = term.SurfaceDrawChanges(image.NewRGBA(image.Rect(0, 0, 3, 3)), n); ok {
		t.Error("changes drawn into an image of another size")
	}
	if _, _, ok = term.SurfaceDrawChanges(dst, 0); ok {
		t.Error("changes since no frame")
	}
	paint(image.Rect(0, 0, 2, 2), 9)
	term.Draw(image.NewRGBA(image.Rectangle{Max: size})) // another image, as a screenshot does
	if _, _, ok = term.SurfaceDrawChanges(dst, n); ok {
		t.Error("changes since a frame older than the last one drawn")
	}
	close(stop)
	surfaceWait(t, "the surface to close", func() bool { return !term.SurfaceShown() })
	if _, _, ok = term.SurfaceDrawChanges(dst, n); ok {
		t.Error("changes of a surface that has closed")
	}
}
