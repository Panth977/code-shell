// Package term runs processes on pseudo-terminals and lets browsers attach to
// them over websockets. Output is kept in a scrollback buffer so a reload or a
// second tab re-attaches to the same terminal.
package term

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
)

// Frame is one message to a viewer: raw terminal output, or a JSON control text.
type Frame struct {
	Data []byte
	Text bool
}

type Session struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Kind    string    `json:"kind"` // "shell" | "start"
	Created time.Time `json:"created"`

	scrollback int

	mu     sync.Mutex
	buf    []byte
	subs   map[chan Frame]struct{}
	ptmx   *os.File
	cmd    *exec.Cmd
	cols   uint16
	rows   uint16
	closed bool
}

func newSession(id, title, kind string, scrollback int) *Session {
	return &Session{ID: id, Title: title, Kind: kind, Created: time.Now(), scrollback: scrollback, subs: map[chan Frame]struct{}{}, cols: 120, rows: 30}
}

// childEnv is the container env minus codeshell's own secrets.
func childEnv() []string {
	out := []string{"TERM=xterm-256color", "COLORTERM=truecolor"}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "CODESHELL_PASSWORD", "CODESHELL_SECRET", "TERM", "COLORTERM":
			continue
		}
		out = append(out, kv)
	}
	return out
}

// start runs cmd on a fresh pty, streaming output to viewers. The returned
// wait blocks until the process exits and gives its exit code.
func (s *Session) start(cmd *exec.Cmd) (wait func() int, err error) {
	cmd.Env = childEnv()
	s.mu.Lock()
	size := &pty.Winsize{Cols: s.cols, Rows: s.rows}
	s.mu.Unlock()
	ptmx, err := pty.StartWithSize(cmd, size) // child gets its own session => own process group
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.ptmx, s.cmd = ptmx, cmd
	s.mu.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		b := make([]byte, 32*1024)
		for {
			n, err := ptmx.Read(b)
			if n > 0 {
				s.emit(append([]byte(nil), b[:n]...))
			}
			if err != nil {
				return
			}
		}
	}()
	return func() int { return s.wait(cmd, ptmx, done) }, nil
}

func (s *Session) wait(cmd *exec.Cmd, ptmx *os.File, done chan struct{}) int {
	werr := cmd.Wait()
	// The shell may have left background children holding the pty; give the
	// reader a moment to drain, then close so it unblocks.
	select {
	case <-done:
	case <-time.After(300 * time.Millisecond):
	}
	ptmx.Close()
	<-done
	s.mu.Lock()
	s.ptmx, s.cmd = nil, nil
	s.mu.Unlock()

	code := 0
	if werr != nil {
		var ee *exec.ExitError
		if errors.As(werr, &ee) {
			code = ee.ExitCode()
		} else {
			code = -1
		}
	}
	return code
}

// emit appends output to scrollback and fans it out.
func (s *Session) emit(p []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buf = append(s.buf, p...)
	if over := len(s.buf) - s.scrollback; over > 0 {
		s.buf = append(s.buf[:0:0], s.buf[over:]...)
	}
	s.broadcast(Frame{Data: p})
}

// notify sends a control message (JSON) to every viewer.
func (s *Session) notify(json string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.broadcast(Frame{Data: []byte(json), Text: true})
}

func (s *Session) broadcast(f Frame) {
	for ch := range s.subs {
		select {
		case ch <- f:
		default: // too slow: drop it; the browser reconnects and gets scrollback
			delete(s.subs, ch)
			close(ch)
		}
	}
}

// Attach returns the scrollback so far and a channel of everything after it.
func (s *Session) Attach() ([]byte, chan Frame) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := make(chan Frame, 512)
	if s.closed {
		close(ch)
	} else {
		s.subs[ch] = struct{}{}
	}
	return append([]byte(nil), s.buf...), ch
}

func (s *Session) Detach(ch chan Frame) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.subs[ch]; ok {
		delete(s.subs, ch)
		close(ch)
	}
}

func (s *Session) Write(p []byte) error {
	s.mu.Lock()
	f := s.ptmx
	s.mu.Unlock()
	if f == nil {
		return io.ErrClosedPipe
	}
	_, err := f.Write(p)
	return err
}

func (s *Session) Resize(cols, rows uint16) {
	if cols == 0 || rows == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cols, s.rows = cols, rows
	if s.ptmx != nil {
		_ = pty.Setsize(s.ptmx, &pty.Winsize{Cols: cols, Rows: rows})
	}
}

// signal sends sig to the whole process group of the running process.
func (s *Session) signal(sig syscall.Signal) bool {
	s.mu.Lock()
	cmd := s.cmd
	s.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return false
	}
	if err := syscall.Kill(-cmd.Process.Pid, sig); err != nil {
		_ = cmd.Process.Signal(sig)
	}
	return true
}

func (s *Session) running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cmd != nil
}

// stop terminates the process group: SIGTERM, then SIGKILL after grace.
func (s *Session) stop(grace time.Duration) {
	if !s.signal(syscall.SIGTERM) {
		return
	}
	deadline := time.Now().Add(grace)
	for time.Now().Before(deadline) {
		if !s.running() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	s.signal(syscall.SIGKILL)
}

// close disconnects all viewers for good.
func (s *Session) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	for ch := range s.subs {
		close(ch)
	}
	s.subs = map[chan Frame]struct{}{}
}
