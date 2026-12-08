// Package config reads codeshell settings from the environment.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr         string        // listen address of the UI/API
	CodeDir      string        // persisted workspace; start.sh lives here
	StartScript  string        // absolute path of start.sh
	StartRestart string        // no | on-failure | always
	StateDir     string        // codeshell's own state (session secret)
	User         string        // login user
	Password     string        // login password (plain, from env); "-" turns login off
	Shell        string        // shell for new terminals
	SessionTTL   time.Duration // login lifetime
	Scrollback   int           // bytes of terminal output kept for reattach
}

func Load() (*Config, error) {
	c := &Config{
		Addr:         env("CODESHELL_ADDR", ":8080"),
		CodeDir:      env("CODESHELL_CODE_DIR", "/code"),
		StartRestart: env("CODESHELL_START_RESTART", "on-failure"),
		StateDir:     env("CODESHELL_STATE_DIR", "/var/lib/codeshell"),
		User:         env("CODESHELL_USER", "admin"),
		Password:     os.Getenv("CODESHELL_PASSWORD"),
		Shell:        os.Getenv("CODESHELL_SHELL"),
		SessionTTL:   7 * 24 * time.Hour,
		Scrollback:   256 * 1024,
	}
	if v := os.Getenv("CODESHELL_SESSION_HOURS"); v != "" {
		h, err := strconv.Atoi(v)
		if err != nil || h <= 0 {
			return nil, fmt.Errorf("CODESHELL_SESSION_HOURS: invalid %q", v)
		}
		c.SessionTTL = time.Duration(h) * time.Hour
	}
	switch c.StartRestart {
	case "no", "on-failure", "always":
	default:
		return nil, fmt.Errorf("CODESHELL_START_RESTART: want no|on-failure|always, got %q", c.StartRestart)
	}
	abs, err := filepath.Abs(c.CodeDir)
	if err != nil {
		return nil, err
	}
	c.CodeDir = abs
	if err := os.MkdirAll(c.CodeDir, 0o755); err != nil {
		return nil, fmt.Errorf("code dir: %w", err)
	}
	c.StartScript = filepath.Join(c.CodeDir, "start.sh")
	if c.Shell == "" {
		c.Shell = pickShell()
	}
	if c.Password == "" {
		b := make([]byte, 9)
		_, _ = rand.Read(b)
		c.Password = hex.EncodeToString(b)
		fmt.Fprintf(os.Stderr, "codeshell: CODESHELL_PASSWORD not set; generated password for %q: %s\n", c.User, c.Password)
	}
	if c.Password == "-" {
		fmt.Fprintf(os.Stderr, "codeshell: CODESHELL_PASSWORD is \"-\": login is OFF, anyone who can reach %s gets a shell\n", c.Addr)
	}
	return c, nil
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func pickShell() string {
	if s := os.Getenv("SHELL"); s != "" {
		if _, err := os.Stat(s); err == nil {
			return s
		}
	}
	for _, s := range []string{"/bin/bash", "/bin/zsh", "/bin/sh"} {
		if _, err := os.Stat(s); err == nil {
			return s
		}
	}
	return "/bin/sh"
}
