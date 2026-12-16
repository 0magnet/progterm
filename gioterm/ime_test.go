package gioterm

import (
	"strings"
	"testing"

	"github.com/0magnet/gio/io/input"
	"github.com/0magnet/gio/io/key"
)

// TestIMEMirror replays what Gboard sent for "hello" and a correction, and
// checks the terminal ends up with the text the input method shows.
func TestIMEMirror(t *testing.T) {
	var m imeMirror
	var out []rune
	apply := func(start, end int, text string) {
		erase, typed := m.edit(key.EditEvent{Range: key.Range{Start: start, End: end}, Text: text})
		out = append(out[:len(out)-erase], []rune(typed)...)
	}
	for i, c := range "hello" {
		apply(i, i, string(c))
	}
	apply(0, 5, "Hello,") // a correction replaces the word
	apply(6, 6, " wörld")
	apply(8, 9, "o")  // an edit in the middle retypes the tail
	apply(11, 12, "") // the keyboard's delete
	if got, want := string(out), "Hello, worl"; got != want {
		t.Fatalf("terminal has %q, want %q", got, want)
	}
	if got := string(m.text); got != string(out) {
		t.Fatalf("mirror has %q, terminal %q", got, string(out))
	}
	apply(-1, 99, "x") // out of range clamps to the whole text
	if string(m.text) != "x" || string(out) != "x" {
		t.Fatalf("clamped edit gave mirror %q, terminal %q", string(m.text), string(out))
	}
	m.backspace()
	m.backspace()
	m.settle()
	if len(m.text) != 0 {
		t.Fatalf("backspace left %q", string(m.text))
	}
}

func TestIMEMirrorReport(t *testing.T) {
	m := imeMirror{text: []rune("añb")}
	tag := new(int)
	var cmds []string
	m.report(func(c input.Command) {
		switch c := c.(type) {
		case key.SnippetCmd:
			cmds = append(cmds, "snippet "+c.Text)
			if c.Range != (key.Range{End: 3}) {
				t.Errorf("snippet range %v", c.Range)
			}
		case key.SelectionCmd:
			cmds = append(cmds, "selection")
			if c.Range != (key.Range{Start: 3, End: 3}) {
				t.Errorf("selection %v", c.Range)
			}
		}
	}, tag)
	if got := strings.Join(cmds, ","); got != "snippet añb,selection" {
		t.Fatalf("report sent %s", got)
	}
}

// TestIMEMirrorNewLine checks that ending a line keeps the text, so the
// input method is not restarted, and that nothing before the line is erased.
func TestIMEMirrorNewLine(t *testing.T) {
	var m imeMirror
	m.edit(key.EditEvent{Range: key.Range{}, Text: "ls"})
	m.newLine()
	if string(m.text) != "ls" || m.base != 2 {
		t.Fatalf("after a line: text %q, base %d", string(m.text), m.base)
	}
	erase, typed := m.edit(key.EditEvent{Range: key.Range{Start: 0, End: 2}, Text: "pwd"})
	if erase != 0 || typed != "pwd" || string(m.text) != "lspwd" {
		t.Fatalf("an edit before the line erased %d, typed %q, left %q", erase, typed, string(m.text))
	}
	m.backspace()
	m.backspace()
	m.backspace()
	m.backspace()
	m.settle()
	if string(m.text) != "ls" {
		t.Fatalf("backspace past the line left %q", string(m.text))
	}
	m.text = make([]rune, imeMax+1)
	m.newLine()
	if len(m.text) != 0 || m.base != 0 {
		t.Fatalf("a long text was kept: %d runes, base %d", len(m.text), m.base)
	}
}

// TestIMEMirrorComposingPastBase is a keyboard composing a word whose start
// was already sent, as a held modifier key leaves it: the start is not sent again.
func TestIMEMirrorComposingPastBase(t *testing.T) {
	var m imeMirror
	m.edit(key.EditEvent{Text: "c"})
	m.newLine()
	for _, c := range []struct {
		end   int
		text  string
		erase int
		typed string
	}{{1, "cw", 0, "w"}, {2, "cwls", 1, "wls"}} {
		erase, typed := m.edit(key.EditEvent{Range: key.Range{Start: 0, End: c.end}, Text: c.text})
		if erase != c.erase || typed != c.typed {
			t.Fatalf("composing %q: erase %d typed %q, want %d %q", c.text, erase, typed, c.erase, c.typed)
		}
	}
	if string(m.text) != "cwls" {
		t.Fatalf("mirror has %q", string(m.text))
	}
}

// TestIMEMirrorHeldBackspace is Gboard's held Backspace: the reported text
// stays as it is while the key repeats, since a restart would end the repeat,
// and an edit after it lands where the terminal's text ends.
func TestIMEMirrorHeldBackspace(t *testing.T) {
	var m imeMirror
	var out []rune
	apply := func(start, end int, text string) {
		erase, typed := m.edit(key.EditEvent{Range: key.Range{Start: start, End: end}, Text: text})
		out = append(out[:len(out)-erase], []rune(typed)...)
	}
	backspace := func() {
		m.backspace()
		if len(out) > 0 {
			out = out[:len(out)-1]
		}
	}
	apply(0, 0, "echo")
	m.newLine()
	apply(4, 4, " hello")
	for range 3 {
		backspace()
	}
	if string(m.text) != "echo hello" {
		t.Fatalf("backspace changed the reported text to %q", string(m.text))
	}
	apply(10, 10, "p") // typed after: Gboard's range counts the erased runes
	if got := string(out); got != "echo hep" || string(m.text) != got {
		t.Fatalf("terminal %q, mirror %q, want %q", got, string(m.text), "echo hep")
	}
	for range 2 {
		backspace()
	}
	apply(7, 8, "") // the keyboard's own delete erases one more
	if got := string(out); got != "echo " || string(m.text) != got {
		t.Fatalf("terminal %q, mirror %q, want %q", got, string(m.text), "echo ")
	}
	for range 9 {
		m.backspace() // past the line's start: the line before is kept
	}
	m.newLine()
	if string(m.text) != "echo" {
		t.Fatalf("backspace past the line left %q", string(m.text))
	}
}

// A keypad key's own text is dropped once, as the surface had the key;
// other text, and the same text again, is typed.
func TestIMEKeypadTypedOnce(t *testing.T) {
	var m imeMirror
	m.keypadPressed("1")
	if m.keypadTyped(0, "2") {
		t.Fatal("text other than the keypad key's was dropped")
	}
	m.keypadPressed("1")
	if !m.keypadTyped(0, "1") {
		t.Fatal("the keypad key's own text was typed")
	}
	if m.keypadTyped(0, "1") {
		t.Fatal("a second 1 after the keypad key's was dropped")
	}
}
