package term

import (
	"fmt"
	"os"
	"os/exec"
	"sync"
	"time"
)

// DefaultStartScript is written to the code dir on first boot when it has no start.sh.
const DefaultStartScript = `#!/usr/bin/env bash
# start.sh — run by codeshell on every container start, restart and recreate.
#
# Anything you install or start from a terminal is temporary. Put what must
# come back after a restart here: dependency installs, migrations, and the
# long-running process itself (keep it in the foreground, last).
#
# Example (Node):
#   command -v node >/dev/null || (apt-get update && apt-get install -y nodejs npm)
#   npm ci
#   exec node index.js
#
# Example (Python):
#   command -v python3 >/dev/null || (apt-get update && apt-get install -y python3 python3-venv)
#   [ -d .venv ] || python3 -m venv .venv
#   .venv/bin/pip install -r requirements.txt
#   exec .venv/bin/python main.py
set -e
echo "start.sh: nothing to run yet — edit /code/start.sh and press Restart."
`

// StartState is what the UI shows for start.sh.
type StartState struct {
	State     string `json:"state"` // running | stopped | exited | waiting | missing
	PID       int    `json:"pid,omitempty"`
	ExitCode  *int   `json:"exitCode,omitempty"`
	StartedAt int64  `json:"startedAt,omitempty"` // unix ms
	Restarts  int    `json:"restarts"`
	Policy    string `json:"policy"`
	NextRunAt int64  `json:"nextRunAt,omitempty"` // unix ms, while waiting
}

// Starter supervises start.sh: runs it on boot, applies the restart policy,
// and lets the UI restart or stop it.
type Starter struct {
	Session *Session
	script  string
	dir     string
	shell   string
	policy  string

	mu       sync.Mutex
	state    StartState
	wantRun  bool          // false after Stop / Shutdown
	kick     chan struct{} // wakes the loop for an immediate (re)start
	shutdown bool
	loopDone chan struct{}
}

func NewStarter(script, dir, shell, policy string, scrollback int) *Starter {
	return &Starter{
		Session: newSession("start", "start.sh", "start", scrollback),
		script:  script, dir: dir, shell: shell, policy: policy,
		state:    StartState{State: "stopped", Policy: policy},
		kick:     make(chan struct{}, 1),
		loopDone: make(chan struct{}),
	}
}

// EnsureScript seeds a starter start.sh when the code dir has none.
func (st *Starter) EnsureScript() {
	if _, err := os.Stat(st.script); os.IsNotExist(err) {
		_ = os.WriteFile(st.script, []byte(DefaultStartScript), 0o755)
	}
}

func (st *Starter) State() StartState {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.state
}

func (st *Starter) setState(f func(s *StartState)) {
	st.mu.Lock()
	f(&st.state)
	st.mu.Unlock()
	st.Session.notify(`{"type":"state"}`)
}

func (st *Starter) banner(msg string) {
	st.Session.emit([]byte(fmt.Sprintf("\r\n\x1b[2m── %s · %s ──\x1b[0m\r\n", msg, time.Now().Format("2006-01-02 15:04:05"))))
}

func (st *Starter) command() *exec.Cmd {
	if fi, err := os.Stat(st.script); err == nil && fi.Mode()&0o111 != 0 {
		if b, err := os.ReadFile(st.script); err == nil && len(b) > 2 && string(b[:2]) == "#!" {
			c := exec.Command(st.script)
			c.Dir = st.dir
			return c
		}
	}
	sh := "/bin/sh"
	if _, err := os.Stat("/bin/bash"); err == nil {
		sh = "/bin/bash"
	}
	c := exec.Command(sh, st.script)
	c.Dir = st.dir
	return c
}

// Run is the supervisor loop; call once in a goroutine.
func (st *Starter) Run() {
	defer close(st.loopDone)
	st.mu.Lock()
	st.wantRun = true
	st.mu.Unlock()
	backoff := time.Second
	first := true
	for {
		st.mu.Lock()
		if st.shutdown {
			st.mu.Unlock()
			return
		}
		want := st.wantRun
		st.mu.Unlock()
		if !want {
			<-st.kick
			continue
		}

		if _, err := os.Stat(st.script); err != nil {
			st.setState(func(s *StartState) { s.State = "missing"; s.PID = 0 })
			st.banner("no start.sh in code dir — create it and press Start")
			st.mu.Lock()
			st.wantRun = false
			st.mu.Unlock()
			continue
		}

		if first {
			st.banner("start.sh starting")
		} else {
			st.banner("start.sh restarting")
		}
		began := time.Now()
		wait, err := st.Session.start(st.command())
		code := -1
		if err != nil {
			st.Session.emit([]byte(fmt.Sprintf("\x1b[31mcould not start start.sh: %v\x1b[0m\r\n", err)))
		} else {
			pid := 0
			st.Session.mu.Lock()
			if st.Session.cmd != nil && st.Session.cmd.Process != nil {
				pid = st.Session.cmd.Process.Pid
			}
			st.Session.mu.Unlock()
			st.setState(func(s *StartState) {
				s.State, s.PID, s.ExitCode, s.StartedAt, s.NextRunAt = "running", pid, nil, began.UnixMilli(), 0
				if !first {
					s.Restarts++
				}
			})
			code = wait()
		}
		first = false
		c := code
		st.banner(fmt.Sprintf("start.sh exited with code %d", code))

		st.mu.Lock()
		stopRequested := !st.wantRun || st.shutdown
		st.mu.Unlock()
		restart := !stopRequested && (st.policy == "always" || (st.policy == "on-failure" && code != 0))
		// a manual Restart() kicks while the old process is dying
		manual := false
		select {
		case <-st.kick:
			manual = !stopRequested
		default:
		}
		if manual {
			backoff = time.Second
			st.setState(func(s *StartState) { s.State, s.PID, s.ExitCode = "exited", 0, &c })
			continue
		}
		if !restart {
			st.mu.Lock()
			st.wantRun = false
			st.mu.Unlock()
			state := "exited"
			if stopRequested {
				state = "stopped"
			}
			st.setState(func(s *StartState) { s.State, s.PID, s.ExitCode = state, 0, &c })
			continue
		}
		if time.Since(began) > time.Minute {
			backoff = time.Second
		}
		next := time.Now().Add(backoff)
		st.setState(func(s *StartState) { s.State, s.PID, s.ExitCode, s.NextRunAt = "waiting", 0, &c, next.UnixMilli() })
		st.banner(fmt.Sprintf("restarting in %s (policy %s)", backoff, st.policy))
		select {
		case <-time.After(backoff):
		case <-st.kick:
			backoff = time.Second
			continue
		}
		backoff *= 2
		if backoff > time.Minute {
			backoff = time.Minute
		}
	}
}

func (st *Starter) poke() {
	select {
	case st.kick <- struct{}{}:
	default:
	}
}

// Restart stops the running script (if any) and starts it again.
func (st *Starter) Restart() {
	st.mu.Lock()
	st.wantRun = true
	st.mu.Unlock()
	st.poke()
	go st.Session.stop(10 * time.Second)
}

// Stop terminates the script and keeps it stopped until Restart.
func (st *Starter) Stop() {
	st.mu.Lock()
	st.wantRun = false
	waiting := st.state.State == "waiting"
	st.mu.Unlock()
	if waiting { // cancel a pending auto-restart
		st.setState(func(s *StartState) { s.State, s.NextRunAt = "stopped", 0 })
		st.poke()
	}
	go st.Session.stop(10 * time.Second)
}

// Shutdown stops the script for container stop and ends the loop.
func (st *Starter) Shutdown(grace time.Duration) {
	st.mu.Lock()
	st.shutdown = true
	st.wantRun = false
	st.mu.Unlock()
	st.poke()
	st.Session.stop(grace)
	select {
	case <-st.loopDone:
	case <-time.After(grace + time.Second):
	}
}
