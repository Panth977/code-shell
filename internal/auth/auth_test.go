package auth

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOpenSkipsLogin(t *testing.T) {
	a := New("admin", Open, time.Hour, t.TempDir())
	r := httptest.NewRequest("GET", "/api/fs/list", nil)
	if !a.Check(r) {
		t.Fatal("open mode: Check without a cookie should pass")
	}
	w := httptest.NewRecorder()
	a.HandleMe(w, httptest.NewRequest("GET", "/api/me", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"open":true`) {
		t.Fatalf("me: %d %s", w.Code, w.Body)
	}
}

func TestPasswordRequired(t *testing.T) {
	a := New("admin", "secret", time.Hour, t.TempDir())
	if a.Check(httptest.NewRequest("GET", "/", nil)) {
		t.Fatal("no cookie should fail")
	}
	if a.login("1.2.3.4", "admin", Open) == nil {
		t.Fatal(`"-" must not be accepted as a password when a real one is set`)
	}
	w := httptest.NewRecorder()
	a.HandleLogin(w, httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"user":"admin","password":"secret"}`)))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"open":false`) {
		t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	r := httptest.NewRequest("GET", "/", nil)
	for _, c := range w.Result().Cookies() {
		r.AddCookie(c)
	}
	if !a.Check(r) {
		t.Fatal("session cookie should pass")
	}
}
