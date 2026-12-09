//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package glterm

import (
	"image"
	"os"
	"os/exec"
	"sync/atomic"
	"testing"
	"time"
)

// waitFor polls cond for up to five seconds.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestSessionBusyShellForeground(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	s, err := Start(sh, nil, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close() //nolint:errcheck,gosec // a test
	time.Sleep(300 * time.Millisecond)
	if s.Busy() {
		t.Fatal("a shell at its prompt is busy")
	}
	s.Input("sleep 30\r")
	waitFor(t, "sleep to take the terminal", s.Busy)
	s.Input("\x03")
	waitFor(t, "the shell to take the terminal back", func() bool { return !s.Busy() })
}

func TestSessionBusyCommandMarks(t *testing.T) {
	release := make(chan struct{})
	hangup := make(chan struct{})
	s, err := StartFunc(func(tty *os.File, sig <-chan os.Signal) int {
		tty.WriteString("\x1b]133;A\x1b\\$ \x1b]133;B\x1b\\") //nolint:errcheck,gosec // a test
		<-release
		tty.WriteString("\x1b]133;C\x1b\\") //nolint:errcheck,gosec // a test
		<-sig
		close(hangup)
		return 0
	}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if s.Busy() {
		t.Fatal("busy at the prompt")
	}
	close(release)
	waitFor(t, "the C mark", s.Busy)
	s.Lock()
	_, ok := s.Term.InputHandler().PreviousPromptLine(5)
	s.Unlock()
	if !ok {
		t.Fatal("the terminal's own OSC 133 handler no longer sees the marks")
	}
	s.Close() //nolint:errcheck,gosec // a test
	select {
	case <-hangup:
	case <-time.After(5 * time.Second):
		t.Fatal("closing the session did not hang up the program run in this process")
	}
}

// TestSessionCloseEndsIdleProgram closes a session whose program, like websh at
// its prompt, ignores the hangup and ends only when its terminal fails.
func TestSessionCloseEndsIdleProgram(t *testing.T) {
	s, err := StartFunc(func(tty *os.File, _ <-chan os.Signal) int {
		b := make([]byte, 64)
		for {
			if _, err := tty.Read(b); err != nil {
				return 0
			}
		}
	}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	s.Input("x") // typing used to make the pty blocking
	s.Resize(100, 30, 800, 600)
	time.Sleep(100 * time.Millisecond)
	s.Close() //nolint:errcheck,gosec // a test
	select {
	case <-s.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the session did not end on Close")
	}
}

// TestSessionDoneWaitsForProgram checks that a closed session is done only once
// its program has returned, as websh does after it has killed what it ran.
func TestSessionDoneWaitsForProgram(t *testing.T) {
	var returned atomic.Bool
	s, err := StartFunc(func(_ *os.File, sig <-chan os.Signal) int {
		<-sig
		time.Sleep(300 * time.Millisecond)
		returned.Store(true)
		return 0
	}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	s.Close() //nolint:errcheck,gosec // a test
	<-s.Done()
	if !returned.Load() {
		t.Fatal("the session was done before its program returned")
	}
}

func TestTabsCloseConfirm(t *testing.T) {
	release := make(chan struct{})
	busy, err := StartFunc(func(tty *os.File, sig <-chan os.Signal) int {
		tty.WriteString("\x1b]133;C\x1b\\") //nolint:errcheck,gosec // a test
		select {
		case <-sig:
		case <-release:
		}
		return 0
	}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer close(release)
	idle, err := StartFunc(func(_ *os.File, sig <-chan os.Signal) int { <-sig; return 0 }, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	ts := &Tabs{}
	ts.Add(&Shown{Term: &Terminal{Sess: busy}, Title: "busy"}, true)
	ts.Add(&Shown{Term: &Terminal{Sess: idle}, Title: "idle"}, false)
	waitFor(t, "the busy tab", busy.Busy)

	ts.TabClose(0)
	if ts.Confirm == nil || ts.Confirm.Tab != ts.List[0] {
		t.Fatal("closing a busy tab asked nothing")
	}
	if ts.ConfirmKey(KeyEvent{Key: KeyEscape}) || ts.Confirm != nil {
		t.Fatal("Escape did not cancel")
	}
	select {
	case <-busy.Done():
		t.Fatal("a canceled close ended the program")
	case <-time.After(100 * time.Millisecond):
	}
	if ts.WindowClose() || ts.Confirm == nil || ts.Confirm.Tab != nil {
		t.Fatal("closing the window with a busy tab asked nothing")
	}
	if !ts.ConfirmKey(KeyEvent{Rune: 'y'}) {
		t.Fatal("confirming a window close does not close it")
	}

	ts.Pick(1)
	ts.TabClose(1)
	if ts.Confirm != nil {
		t.Fatal("closing an idle tab asked")
	}
	waitFor(t, "the idle tab to end", func() bool { return ts.Prune() })

	ts.TabClose(0)
	g := &Grid{CellW: 8, CellH: 16}
	l := LayoutConfirm(ts.Confirm, g, image.Pt(640, 480))
	if ts.ConfirmPress(g, image.Pt(640, 480), l.Close.Min) || ts.Confirm != nil {
		t.Fatal("the Close button did not answer")
	}
	waitFor(t, "the busy tab to end", func() bool { return ts.Prune() })
}
