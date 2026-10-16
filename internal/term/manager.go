package term

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os/exec"
	"sort"
	"sync"
	"time"
)

// Manager owns the ad-hoc shell sessions plus the start.sh session.
type Manager struct {
	shell      string
	cwd        string
	scrollback int

	mu       sync.Mutex
	sessions map[string]*Session
	counter  int

	Start *Starter
}

func NewManager(shell, cwd string, scrollback int) *Manager {
	return &Manager{shell: shell, cwd: cwd, scrollback: scrollback, sessions: map[string]*Session{}}
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// List returns live sessions, start.sh first, then by creation.
func (m *Manager) List() []*Session {
	m.mu.Lock()
	out := make([]*Session, 0, len(m.sessions)+1)
	for _, s := range m.sessions {
		out = append(out, s)
	}
	m.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Created.Before(out[j].Created) })
	if m.Start != nil {
		out = append([]*Session{m.Start.Session}, out...)
	}
	return out
}

func (m *Manager) Get(id string) *Session {
	if m.Start != nil && id == m.Start.Session.ID {
		return m.Start.Session
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[id]
}

// NewShell starts an interactive login shell in the code dir. The session is
// removed when the shell exits; nothing it started survives a container restart.
func (m *Manager) NewShell(cols, rows uint16) (*Session, error) {
	m.mu.Lock()
	m.counter++
	s := newSession(newID(), fmt.Sprintf("%s %d", baseName(m.shell), m.counter), "shell", m.scrollback)
	m.sessions[s.ID] = s
	m.mu.Unlock()
	if cols > 0 && rows > 0 {
		s.cols, s.rows = cols, rows
	}

	cmd := exec.Command(m.shell, "-l")
	cmd.Dir = m.cwd
	wait, err := s.start(cmd)
	if err != nil {
		m.mu.Lock()
		delete(m.sessions, s.ID)
		m.mu.Unlock()
		return nil, err
	}
	go func() {
		code := wait()
		s.notify(fmt.Sprintf(`{"type":"exit","code":%d}`, code))
		m.mu.Lock()
		delete(m.sessions, s.ID)
		m.mu.Unlock()
		s.close()
	}()
	return s, nil
}

// Kill terminates a shell session (its whole process group).
func (m *Manager) Kill(id string) bool {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s == nil {
		return false
	}
	go s.stop(3 * time.Second)
	return true
}

func (m *Manager) Rename(id, title string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	if s == nil {
		return false
	}
	s.mu.Lock()
	s.Title = title
	s.mu.Unlock()
	return true
}

// Shutdown stops start.sh and every shell, used on container stop.
func (m *Manager) Shutdown(grace time.Duration) {
	var wg sync.WaitGroup
	if m.Start != nil {
		wg.Add(1)
		go func() { defer wg.Done(); m.Start.Shutdown(grace) }()
	}
	for _, s := range m.List() {
		if s.Kind == "shell" {
			wg.Add(1)
			go func(s *Session) { defer wg.Done(); s.stop(grace) }(s)
		}
	}
	wg.Wait()
}

func baseName(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}
