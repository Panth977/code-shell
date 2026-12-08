// Package auth implements a single-user login with an HMAC-signed session cookie.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const cookieName = "codeshell_session"

// Open is the password value that turns login off: every request is treated as
// signed in as the configured user. Only for a codeshell behind something that
// already controls access (a local-only port, a VPN, an authenticating proxy).
const Open = "-"

type Auth struct {
	user, pass string
	ttl        time.Duration
	secret     []byte

	mu       sync.Mutex
	failures map[string]*failure // per client IP
}

type failure struct {
	count int
	until time.Time
}

func New(user, pass string, ttl time.Duration, stateDir string) *Auth {
	return &Auth{user: user, pass: pass, ttl: ttl, secret: loadSecret(stateDir), failures: map[string]*failure{}}
}

// loadSecret keeps sessions valid across restarts when the state dir is writable;
// otherwise every restart logs users out, which is acceptable.
func loadSecret(dir string) []byte {
	if v := os.Getenv("CODESHELL_SECRET"); v != "" {
		s := sha256.Sum256([]byte(v))
		return s[:]
	}
	p := filepath.Join(dir, "secret")
	if b, err := os.ReadFile(p); err == nil {
		if s, err := hex.DecodeString(strings.TrimSpace(string(b))); err == nil && len(s) >= 32 {
			return s
		}
	}
	s := make([]byte, 32)
	_, _ = rand.Read(s)
	if os.MkdirAll(dir, 0o700) == nil {
		_ = os.WriteFile(p, []byte(hex.EncodeToString(s)), 0o600)
	}
	return s
}

func (a *Auth) sign(payload string) string {
	m := hmac.New(sha256.New, a.secret)
	m.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *Auth) token(now time.Time) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(a.user + "|" + strconv.FormatInt(now.Add(a.ttl).Unix(), 10)))
	return payload + "." + a.sign(payload)
}

// IsOpen reports whether login is turned off (password "-").
func (a *Auth) IsOpen() bool { return a.pass == Open }

// Check reports whether the request carries a valid session.
func (a *Auth) Check(r *http.Request) bool {
	if a.IsOpen() {
		return true
	}
	c, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	payload, sig, ok := strings.Cut(c.Value, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(a.sign(payload))) {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return false
	}
	user, exp, ok := strings.Cut(string(raw), "|")
	if !ok || user != a.user {
		return false
	}
	e, err := strconv.ParseInt(exp, 10, 64)
	return err == nil && time.Now().Unix() < e
}

// Require wraps h so unauthenticated requests get 401.
func (a *Auth) Require(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.Check(r) {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

var errLocked = errors.New("too many failed attempts, try again later")

func (a *Auth) login(ip, user, pass string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	f := a.failures[ip]
	if f != nil && time.Now().Before(f.until) {
		return errLocked
	}
	if a.IsOpen() {
		return nil
	}
	uok := subtle.ConstantTimeCompare([]byte(user), []byte(a.user)) == 1
	pok := subtle.ConstantTimeCompare([]byte(pass), []byte(a.pass)) == 1
	if uok && pok {
		delete(a.failures, ip)
		return nil
	}
	if f == nil {
		f = &failure{}
		a.failures[ip] = f
	}
	f.count++
	if f.count >= 5 {
		// back off 30s, 60s, ... up to 15 min
		d := time.Duration(f.count-4) * 30 * time.Second
		if d > 15*time.Minute {
			d = 15 * time.Minute
		}
		f.until = time.Now().Add(d)
	}
	return errors.New("invalid username or password")
}

func (a *Auth) HandleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct{ User, Password string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request")
		return
	}
	if err := a.login(clientIP(r), body.User, body.Password); err != nil {
		code := http.StatusUnauthorized
		if err == errLocked {
			code = http.StatusTooManyRequests
		}
		writeErr(w, code, err.Error())
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: a.token(time.Now()), Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		MaxAge: int(a.ttl.Seconds()),
	})
	a.writeMe(w)
}

func (a *Auth) writeMe(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"user":` + strconv.Quote(a.user) + `,"open":` + strconv.FormatBool(a.IsOpen()) + `}`))
}

func (a *Auth) HandleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", HttpOnly: true, MaxAge: -1, SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

func (a *Auth) HandleMe(w http.ResponseWriter, r *http.Request) {
	if !a.Check(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	a.writeMe(w)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
