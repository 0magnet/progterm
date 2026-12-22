//go:build unix || js

package glterm

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/0magnet/xterm-go/vt"
)

// clipboardKept is a Clipboard that keeps what it is given.
type clipboardKept struct{ clipboard, primary string }

func (c *clipboardKept) Set(primary bool, text string) {
	if primary {
		c.primary = text
	} else {
		c.clipboard = text
	}
}

func (c *clipboardKept) Get(bool, func(string)) {}

// logTerminal is a terminal of 30 by 10 cells with a scroll bar and room for
// scrollback lines, that a program logs numbered lines to.
type logTerminal struct {
	*Terminal
	clip *clipboardKept
	img  *image.RGBA
	next int
}

func newLogTerminal(t *testing.T, scrollback int) *logTerminal {
	t.Helper()
	g, err := NewGrid(16)
	if err != nil {
		t.Fatal(err)
	}
	o := vt.NewOptions()
	o.Cols, o.Rows, o.Scrollback = 30, 10, scrollback
	clip := &clipboardKept{}
	l := &logTerminal{Terminal: &Terminal{Sess: &Session{Term: vt.NewTerminal(o)}, Grid: g, Clip: clip, ScrollBar: true}, clip: clip}
	l.Resize(31*g.CellW, 10*g.CellH)
	l.img = image.NewRGBA(l.size)
	return l
}

func (l *logTerminal) log(lines int) {
	for range lines {
		l.Sess.Term.WriteString(fmt.Sprintf("line %05d\r\n", l.next))
		l.next++
	}
	l.Draw(l.img)
}

func (l *logTerminal) mouse(b Button, a Action, x, y int) {
	l.Mouse(MouseEvent{X: float32(x), Y: float32(y), Button: b, Action: a})
}

// cellMouse is mouse in the middle of a cell.
func (l *logTerminal) cellMouse(b Button, a Action, col, row int) {
	l.mouse(b, a, col*l.Grid.CellW+l.Grid.CellW/2, row*l.Grid.CellH+l.Grid.CellH/2)
}

func (l *logTerminal) row(row int) string {
	b := l.Sess.Term.Buffer()
	return b.TranslateBufferLineToString(b.YDisp+row, true, 0, 30)
}

func (l *logTerminal) following() bool {
	b := l.Sess.Term.Buffer()
	return b.YDisp == b.YBase && !l.Sess.Term.ViewportHeld()
}

// highlighted is the rows of the view with the selection's color in them.
func (l *logTerminal) highlighted() string {
	var rows []string
	for row := range 10 {
		if l.img.RGBAAt(0, row*l.Grid.CellH) == selBG {
			rows = append(rows, l.row(row))
		}
	}
	return strings.Join(rows, "\n")
}

// A selection stays on its text, and the view on the selection, as output
// arrives: with room in the scrollback, and with a full one dropping lines.
func TestSelectionStaysOnItsText(t *testing.T) {
	for _, scrollback := range []int{5000, 200} {
		t.Run(fmt.Sprint(scrollback), func(t *testing.T) {
			l := newLogTerminal(t, scrollback)
			l.log(400)
			want := l.row(3) + "\n" + l.row(4) + "\n" + l.row(5)
			top := l.row(0)

			l.cellMouse(ButtonLeft, Press, 0, 3)
			l.log(20)
			l.cellMouse(ButtonNone, Move, 15, 4)
			l.log(20)
			l.cellMouse(ButtonNone, Move, 15, 5)
			l.cellMouse(ButtonLeft, Release, 15, 5)
			if l.clip.primary != want {
				t.Fatalf("dragged over %q, selected %q", want, l.clip.primary)
			}
			l.log(100)
			if got := l.row(0); got != top {
				t.Errorf("the view moved from %q to %q", top, got)
			}
			if got := l.highlighted(); got != want {
				t.Errorf("highlighted %q, want %q", got, want)
			}
			l.Key(KeyEvent{Rune: 'C', Mods: Ctrl | Shift})
			if l.clip.clipboard != want {
				t.Errorf("copied %q, want %q", l.clip.clipboard, want)
			}
		})
	}
}

// A selection whose first lines the scrollback has dropped keeps the rest,
// and one dropped whole is gone, with the view following again.
func TestSelectionDroppedFromTheScrollback(t *testing.T) {
	l := newLogTerminal(t, 50)
	l.log(100) // a full buffer: lines 41 to 99, and the cursor's
	l.cellMouse(ButtonLeft, Press, 2, 0)
	l.cellMouse(ButtonNone, Move, 9, 2)
	l.cellMouse(ButtonLeft, Release, 9, 2)
	if want := "ne 00091\nline 00092\nline 00093"; l.clip.primary != want {
		t.Fatalf("selected %q, want %q", l.clip.primary, want)
	}
	l.log(52)
	if got := l.Sel.Text(l.Sess.Term); got != "line 00093" {
		t.Errorf("with two lines dropped, selected %q", got)
	}
	l.lastDown = time.Time{}
	l.log(1)
	if !l.Sel.Empty(l.Sess.Term) || l.Sel.Text(l.Sess.Term) != "" {
		t.Errorf("selected %q, which is gone", l.Sel.Text(l.Sess.Term))
	}
	if !l.following() {
		t.Error("the view is held with nothing selected")
	}
}

// The view stays where the user scrolled back to, and follows again from the
// end, after typing, and after a click that selects nothing.
func TestViewFollows(t *testing.T) {
	l := newLogTerminal(t, 200)
	l.log(400)
	if !l.following() {
		t.Fatal("the view does not follow the output")
	}
	l.cellMouse(WheelUp, Press, 5, 5)
	top := l.row(0)
	l.log(30)
	if got := l.row(0); got != top {
		t.Errorf("scrolled back, the view moved from %q to %q", top, got)
	}
	// A click there selects nothing and leaves it scrolled back.
	l.cellMouse(ButtonLeft, Press, 5, 5)
	l.cellMouse(ButtonLeft, Release, 5, 5)
	l.lastDown = time.Time{}
	l.log(1)
	if got := l.row(0); got != top {
		t.Errorf("a click moved the view from %q to %q", top, got)
	}
	for range 20 {
		l.cellMouse(WheelDown, Press, 5, 5)
	}
	if l.log(1); !l.following() {
		t.Error("not following from the end")
	}

	l.cellMouse(ButtonLeft, Press, 5, 5)
	l.cellMouse(ButtonLeft, Release, 5, 5)
	l.lastDown = time.Time{}
	if l.log(1); !l.following() {
		t.Error("not following after a click")
	}

	l.cellMouse(ButtonLeft, Press, 0, 5)
	l.cellMouse(ButtonNone, Move, 5, 5)
	l.cellMouse(ButtonLeft, Release, 5, 5)
	if l.log(5); l.following() {
		t.Error("following with a selection")
	}
	// What a key press does once it is not a shortcut, without a pty.
	l.Sel.Clear()
	l.Sess.Input("x")
	if l.log(5); !l.following() {
		t.Error("not following after typing")
	}
}

// A double click selects the word under it though lines arrive between.
func TestDoubleClickWhileOutputArrives(t *testing.T) {
	l := newLogTerminal(t, 200)
	l.log(400)
	want := strings.Fields(l.row(4))[1]
	l.cellMouse(ButtonLeft, Press, 7, 4)
	l.cellMouse(ButtonLeft, Release, 7, 4)
	l.log(3)
	l.cellMouse(ButtonLeft, Press, 7, 4)
	l.cellMouse(ButtonLeft, Release, 7, 4)
	if l.clip.primary != want {
		t.Errorf("selected %q, want %q", l.clip.primary, want)
	}
}

func TestScrollBar(t *testing.T) {
	l := newLogTerminal(t, 200)
	x := 30*l.Grid.CellW + l.Grid.CellW/2
	l.log(5)
	if _, _, ok := l.scrollBarRects(); ok {
		t.Fatal("a scroll bar with no scrollback")
	}
	l.log(400)
	track, thumb, ok := l.scrollBarRects()
	if !ok || thumb.Max.Y != track.Max.Y {
		t.Fatalf("following, the thumb is %v in %v", thumb, track)
	}
	if got := l.img.RGBAAt(x, thumb.Min.Y+1); got != scrollThumbBG {
		t.Errorf("the thumb is drawn %v", got)
	}

	// A press on the track pages, and selects nothing.
	b := l.Sess.Term.Buffer()
	l.mouse(ButtonLeft, Press, x, 1)
	l.mouse(ButtonLeft, Release, x, 1)
	if got := b.YBase - b.YDisp; got != 9 {
		t.Errorf("a press on the track scrolled back %d lines, want 9", got)
	}
	if l.dragging || !l.Sel.Empty(l.Sess.Term) {
		t.Error("a press on the track selects")
	}

	// The thumb drags to the top, stays there as output arrives, and back.
	_, thumb, _ = l.scrollBarRects()
	l.mouse(ButtonLeft, Press, x, thumb.Min.Y+2)
	l.mouse(ButtonNone, Move, 0, -50)
	if b.YDisp != 0 {
		t.Errorf("dragged to the top, the view is at line %d", b.YDisp)
	}
	l.mouse(ButtonNone, Move, x, 2+track.Dy()/2)
	if got := b.YDisp; got < b.YBase/3 || got > b.YBase*2/3+thumb.Dy() {
		t.Errorf("dragged to the middle, the view is at line %d of %d", got, b.YBase)
	}
	top := l.row(0)
	l.log(20)
	if got := l.row(0); got != top {
		t.Errorf("held by its thumb, the view moved from %q to %q", top, got)
	}
	l.mouse(ButtonNone, Move, x, 2*track.Dy())
	l.mouse(ButtonLeft, Release, x, 2*track.Dy())
	if l.log(1); !l.following() {
		t.Error("not following from the end")
	}
}
