//go:build unix || js

package tabshell

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/0magnet/progterm/glterm"
)

// screen is the session's lines as text.
func screen(s *glterm.Session) string {
	s.Lock()
	defer s.Unlock()
	b := s.Term.Buffer()
	var lines []string
	for i := 0; i < b.Lines.Length(); i++ {
		lines = append(lines, b.TranslateBufferLineToString(i, true, 0, -1))
	}
	return strings.Join(lines, "\n")
}

// waitFor waits for want on the screen.
func waitFor(t *testing.T, s *glterm.Session, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(screen(s), want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%q never showed; the screen:\n%s", want, screen(s))
}

func start(t *testing.T, opt Options) *glterm.Session {
	t.Helper()
	s, err := glterm.StartStream(func(ts *glterm.TabStream, sig <-chan os.Signal) int {
		return Run(ts, sig, opt)
	}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		s.Close() //nolint:errcheck,gosec
		select {
		case <-s.Done():
		case <-time.After(5 * time.Second):
			t.Error("the session did not end")
		}
	})
	return s
}

// A line typed at the prompt runs, and its output shows.
func TestRunLine(t *testing.T) {
	s := start(t, Options{Host: "test"})
	waitFor(t, s, "test:")
	s.Input("echo hel''lo\r")
	waitFor(t, s, "hello")
}

// Ctrl+C ends a command the embedder runs, and the prompt comes back.
func TestCtrlCEndsCommand(t *testing.T) {
	ended := make(chan struct{}, 1)
	s := start(t, Options{Host: "test", Exec: func(ctx context.Context, args []string) (int, bool) {
		if args[0] != "hold" {
			return 0, false
		}
		<-ctx.Done()
		ended <- struct{}{}
		return 130, true
	}})
	waitFor(t, s, "test:")
	s.Input("hold\r")
	for deadline := time.Now().Add(5 * time.Second); !s.Busy(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("not busy while a command runs")
		}
	}
	s.Input("\x03")
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("Ctrl+C did not end the command")
	}
	s.Input("echo again\r")
	waitFor(t, s, "again")
}

// A command reading lines gets them as typed, echoed.
func TestCookedRead(t *testing.T) {
	s := start(t, Options{Host: "test"})
	waitFor(t, s, "test:")
	s.Input("read x; echo got-$x\r")
	time.Sleep(100 * time.Millisecond)
	s.Input("abc\x7fd\r")
	waitFor(t, s, "got-abd")
}

// exit ends the program, and so the session.
func TestExit(t *testing.T) {
	s, err := glterm.StartStream(func(ts *glterm.TabStream, sig <-chan os.Signal) int {
		return Run(ts, sig, Options{})
	}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, "websh:")
	s.Input("exit 3\r")
	select {
	case <-s.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("exit did not end the session")
	}
}

// Options.Run runs before anything is typed, shown at the first prompt, and
// the prompt comes back after it.
func TestRunFirstLine(t *testing.T) {
	s := start(t, Options{Host: "test", Run: "echo fir''st"})
	waitFor(t, s, "echo fir''st")
	waitFor(t, s, "first")
	s.Input("echo sec''ond\r")
	waitFor(t, s, "second")
}
