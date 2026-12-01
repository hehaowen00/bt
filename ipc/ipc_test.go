package ipc

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

type recorder struct {
	mu   sync.Mutex
	got  []string
	seen chan struct{}
}

func newRecorder() *recorder {
	return &recorder{
		seen: make(chan struct{}, 16),
	}
}

func (r *recorder) add(s string) {
	r.mu.Lock()
	r.got = append(r.got, s)
	r.mu.Unlock()
	r.seen <- struct{}{}
}

func (r *recorder) wait(t *testing.T, n int) []string {
	t.Helper()

	for range n {
		select {
		case <-r.seen:
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for %d lines", n)
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.got)
}

func send(t *testing.T, path, text string) {
	t.Helper()

	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}

	defer c.Close()

	if _, err := c.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
}

func TestReceivesLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bt.sock")
	r := newRecorder()

	s, err := Listen(path, r.add)
	if err != nil {
		t.Fatal(err)
	}

	defer s.Close()

	send(t, path, "magnet:?xt=urn:btih:aa\n\n  magnet:?xt=urn:btih:bb  \nmagnet:?xt=urn:btih:cc")

	got := r.wait(t, 3)
	want := []string{"magnet:?xt=urn:btih:aa", "magnet:?xt=urn:btih:bb", "magnet:?xt=urn:btih:cc"}

	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}

	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode %v, want 0600", fi.Mode().Perm())
	}
}

func TestSecondListenerRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bt.sock")

	s, err := Listen(path, func(string) {})
	if err != nil {
		t.Fatal(err)
	}

	defer s.Close()

	_, err = Listen(path, func(string) {})
	if !errors.Is(err, ErrRunning) {
		t.Fatalf("got %v, want ErrRunning", err)
	}
}

func TestReplacesStaleSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bt.sock")

	// a socket file nobody listens on, as a crash leaves behind
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}

	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	ln.Close()

	r := newRecorder()

	s, err := Listen(path, r.add)
	if err != nil {
		t.Fatal(err)
	}

	defer s.Close()

	send(t, path, "abc\n")

	got := r.wait(t, 1)
	if got[0] != "abc" {
		t.Fatalf("got %q", got)
	}
}

func TestCloseRemovesSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bt.sock")

	s, err := Listen(path, func(string) {})
	if err != nil {
		t.Fatal(err)
	}

	s.Close()

	_, err = os.Stat(path)
	if !os.IsNotExist(err) {
		t.Fatalf("socket still there: %v", err)
	}
}

func TestSend(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bt.sock")

	err := Send(path, []string{"x"})
	if err == nil {
		t.Fatal("Send with nobody listening succeeded")
	}

	r := newRecorder()

	s, err := Listen(path, r.add)
	if err != nil {
		t.Fatal(err)
	}

	defer s.Close()

	err = Send(path, []string{"magnet:?xt=urn:btih:aa", "/tmp/a.torrent"})
	if err != nil {
		t.Fatal(err)
	}

	got := r.wait(t, 2)
	want := []string{"magnet:?xt=urn:btih:aa", "/tmp/a.torrent"}

	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
