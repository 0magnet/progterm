//go:build unix || js

package glterm

import (
	"io"
	"os"
	"testing"
	"time"
)

// A program on a TabStream reads what is typed, as typed, and opens the tab's
// surface, which the end of its command closes.
func TestStartStreamSurface(t *testing.T) {
	typed := make(chan string, 1)
	opened := make(chan *TabSurface, 1)
	s, err := StartStream(func(ts *TabStream, _ <-chan os.Signal) int {
		ts.WriteString("\x1b]133;C\x1b\\") //nolint:errcheck,gosec
		sf, err := ts.SurfaceOpen()
		if err != nil {
			t.Error(err)
			return 1
		}
		opened <- sf
		b := make([]byte, 8)
		n, _ := ts.Read(b) //nolint:errcheck
		typed <- string(b[:n])
		ts.WriteString("\x1b]133;D;0\x1b\\") //nolint:errcheck,gosec
		_, err = io.ReadAll(ts)
		if err != nil {
			t.Error(err)
		}
		return 0
	}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	sf := <-opened
	// The mark is drawn by the reading goroutine, a moment after it is written.
	for deadline := time.Now().Add(5 * time.Second); !s.Busy(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("not busy while a command runs")
		}
	}
	s.Input("\x03")
	if got := <-typed; got != "\x03" {
		t.Fatalf("read %q", got)
	}
	select {
	case <-sf.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the command's end did not close the surface")
	}
	s.Close() //nolint:errcheck,gosec
	select {
	case <-s.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the session did not end")
	}
}
