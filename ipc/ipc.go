// Package ipc lets a running bt take links from other processes: it listens
// on a Unix socket for magnet links, info hashes and absolute .torrent paths,
// one to a line.
package ipc

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ErrRunning is returned by Listen when another bt is already listening.
var ErrRunning = errors.New("another bt is already running")

const (
	maxLine     = 64 << 10 // a magnet with many trackers runs to a few KiB
	readTimeout = 5 * time.Second
)

// Path is where the socket lives: in $XDG_RUNTIME_DIR, which only this user
// can enter, or else in the temporary directory under a per-user name.
func Path() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir != "" {
		return filepath.Join(dir, "bt.sock")
	}

	return filepath.Join(os.TempDir(), fmt.Sprintf("bt-%d.sock", os.Getuid()))
}

// Server accepts connections until Close.
type Server struct {
	ln   net.Listener
	path string
	add  func(string)
	wg   sync.WaitGroup
}

// Listen starts listening at path, calling add from its own goroutines with
// each line received. A socket left behind by a bt that crashed is replaced;
// one that still answers is left alone, and Listen returns ErrRunning.
func Listen(path string, add func(string)) (*Server, error) {
	ln, err := listen(path)
	if err != nil {
		return nil, err
	}

	s := &Server{
		ln:   ln,
		path: path,
		add:  add,
	}

	s.wg.Add(1)

	go s.serve()

	return s, nil
}

func listen(path string) (net.Listener, error) {
	ln, err := net.Listen("unix", path)
	if err == nil {
		return ln, restrict(ln, path)
	}

	if !errors.Is(err, syscall.EADDRINUSE) {
		return nil, err
	}

	c, dialErr := net.DialTimeout("unix", path, time.Second)
	if dialErr == nil {
		c.Close()

		return nil, ErrRunning
	}

	// nobody answers: a stale socket
	if err := os.Remove(path); err != nil {
		return nil, err
	}

	ln, err = net.Listen("unix", path)
	if err != nil {
		return nil, err
	}

	return ln, restrict(ln, path)
}

// restrict keeps other users from connecting where the directory does not
// already, as in the shared temporary directory.
func restrict(ln net.Listener, path string) error {
	if err := os.Chmod(path, 0o600); err != nil {
		ln.Close()

		return err
	}

	return nil
}

func (s *Server) serve() {
	defer s.wg.Done()

	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}

		s.wg.Add(1)

		go s.handle(c)
	}
}

func (s *Server) handle(c net.Conn) {
	defer s.wg.Done()
	defer c.Close()

	_ = c.SetReadDeadline(time.Now().Add(readTimeout))

	sc := bufio.NewScanner(c)
	sc.Buffer(make([]byte, 0, 4096), maxLine)

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" {
			s.add(line)
		}
	}
}

// Close stops listening, waits for the connections in hand and removes the
// socket.
func (s *Server) Close() error {
	err := s.ln.Close()
	s.wg.Wait()

	return err
}

// Send hands srcs to the bt listening at path. It fails when none is, and
// the caller then starts as the running bt itself.
func Send(path string, srcs []string) error {
	c, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return err
	}

	defer c.Close()

	var b strings.Builder

	for _, s := range srcs {
		b.WriteString(s)
		b.WriteByte('\n')
	}

	_ = c.SetWriteDeadline(time.Now().Add(readTimeout))

	_, err = c.Write([]byte(b.String()))

	return err
}
