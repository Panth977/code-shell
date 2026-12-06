package gitapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sh(t *testing.T, dir string, args ...string) {
	t.Helper()
	if _, err := git(context.Background(), dir, nil, args...); err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	sh(t, dir, "init", "-q", "-b", "main")
	sh(t, dir, "config", "user.email", "t@example.com")
	sh(t, dir, "config", "user.name", "T")
}

func serve(t *testing.T, root string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	New(root).Register(mux, func(h http.Handler) http.Handler { return h })
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func call(t *testing.T, s *httptest.Server, method, url, body string, out any) int {
	t.Helper()
	req, _ := http.NewRequest(method, s.URL+url, strings.NewReader(body))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			t.Fatalf("%s %s: %v", method, url, err)
		}
	}
	return res.StatusCode
}

type statusRes struct {
	Git   bool   `json:"git"`
	Repos []Repo `json:"repos"`
}

func files(r Repo) map[string]string {
	m := map[string]string{}
	for _, f := range r.Files {
		m[f.Path] = f.X + f.Y
	}
	return m
}

func TestStatusStageCommitShowLog(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	app := filepath.Join(root, "app")
	newRepo(t, app)
	write(t, filepath.Join(app, "a.txt"), "one\ntwo\n")
	write(t, filepath.Join(app, "src/b.go"), "package b\n")
	write(t, filepath.Join(app, "gone.txt"), "x\n")
	sh(t, app, "add", "-A")
	sh(t, app, "commit", "-q", "-m", "first")
	write(t, filepath.Join(app, "a.txt"), "one\nTWO\nthree\n")
	write(t, filepath.Join(app, "new/c.txt"), "c\n")
	os.Remove(filepath.Join(app, "gone.txt"))
	write(t, filepath.Join(root, "plain.txt"), "not in a repo\n") // code dir itself is no repo

	s := serve(t, root)
	var st statusRes
	call(t, s, "GET", "/api/git/status", "", &st)
	if !st.Git || len(st.Repos) != 1 || st.Repos[0].Root != "app" || st.Repos[0].Branch != "main" {
		t.Fatalf("status: %+v", st)
	}
	got := files(st.Repos[0])
	want := map[string]string{"app/a.txt": ".M", "app/new/": "??", "app/gone.txt": ".D"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q (all: %v)", k, got[k], v, got)
		}
	}

	var shown struct {
		Exists  bool   `json:"exists"`
		Content string `json:"content"`
	}
	call(t, s, "GET", "/api/git/show?path=app/a.txt&ref=HEAD", "", &shown)
	if !shown.Exists || shown.Content != "one\ntwo\n" {
		t.Fatalf("show HEAD: %+v", shown)
	}
	call(t, s, "GET", "/api/git/show?path=app/new/c.txt&ref=HEAD", "", &shown)
	if shown.Exists {
		t.Fatal("untracked file exists at HEAD")
	}
	if code := call(t, s, "GET", "/api/git/show?path=app/a.txt&ref=--output=x", "", nil); code != 400 {
		t.Fatalf("bad ref accepted: %d", code)
	}
	if code := call(t, s, "GET", "/api/git/show?path=plain.txt&ref=HEAD", "", nil); code != 404 {
		t.Fatalf("file outside repos: %d", code)
	}

	if code := call(t, s, "POST", "/api/git/stage", `{"paths":["app/a.txt","app/new/"]}`, nil); code != 204 {
		t.Fatalf("stage: %d", code)
	}
	call(t, s, "GET", "/api/git/status", "", &st)
	got = files(st.Repos[0])
	if got["app/a.txt"] != "M." || got["app/new/c.txt"] != "A." {
		t.Fatalf("after stage: %v", got)
	}
	call(t, s, "GET", "/api/git/show?path=app/a.txt&ref=index", "", &shown)
	if shown.Content != "one\nTWO\nthree\n" {
		t.Fatalf("show index: %q", shown.Content)
	}

	if code := call(t, s, "POST", "/api/git/unstage", `{"paths":["app/new/c.txt"]}`, nil); code != 204 {
		t.Fatalf("unstage: %d", code)
	}
	var c struct {
		Sha   string `json:"sha"`
		Error string `json:"error"`
	}
	if code := call(t, s, "POST", "/api/git/commit", `{"repo":"app","message":"second\n\nbody"}`, &c); code != 200 || len(c.Sha) != 40 {
		t.Fatalf("commit: %d %+v", code, c)
	}
	call(t, s, "GET", "/api/git/status", "", &st)
	got = files(st.Repos[0])
	if got["app/a.txt"] != "" || got["app/new/"] != "??" || got["app/gone.txt"] != ".D" {
		t.Fatalf("after commit: %v", got)
	}

	var log []Commit
	call(t, s, "GET", "/api/git/log?repo=app", "", &log)
	if len(log) != 2 || log[0].Subject != "second" || log[1].Subject != "first" {
		t.Fatalf("log: %+v", log)
	}
	var cf struct {
		Files []File `json:"files"`
	}
	call(t, s, "GET", "/api/git/commit?repo=app&sha="+log[0].Short, "", &cf)
	if len(cf.Files) != 1 || cf.Files[0].Path != "app/a.txt" || cf.Files[0].X != "M" {
		t.Fatalf("commit files: %+v", cf.Files)
	}
	call(t, s, "GET", "/api/git/commit?repo=app&sha="+log[1].Sha, "", &cf)
	if len(cf.Files) != 3 {
		t.Fatalf("root commit files: %+v", cf.Files)
	}
	call(t, s, "GET", "/api/git/show?path=app/a.txt&ref="+log[0].Short+"^", "", &shown)
	if shown.Content != "one\ntwo\n" {
		t.Fatalf("show parent: %q", shown.Content)
	}

	// discard: tracked file restored, untracked folder deleted
	if code := call(t, s, "POST", "/api/git/discard", `{"paths":["app/gone.txt"],"untracked":["app/new/"]}`, nil); code != 204 {
		t.Fatalf("discard: %d", code)
	}
	if _, err := os.Stat(filepath.Join(app, "gone.txt")); err != nil {
		t.Fatal("gone.txt not restored")
	}
	if _, err := os.Stat(filepath.Join(app, "new")); !os.IsNotExist(err) {
		t.Fatal("untracked folder not removed")
	}
	call(t, s, "GET", "/api/git/status", "", &st)
	if len(st.Repos[0].Files) != 0 {
		t.Fatalf("clean expected: %+v", st.Repos[0].Files)
	}
}

// The code dir sits inside a bigger repo: only its own part is shown, with
// code-dir-relative paths.
func TestOuterRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	top := t.TempDir()
	newRepo(t, top)
	write(t, filepath.Join(top, "outside.txt"), "o\n")
	write(t, filepath.Join(top, "code/in.txt"), "i\n")
	sh(t, top, "add", "-A")
	sh(t, top, "commit", "-q", "-m", "init")
	write(t, filepath.Join(top, "outside.txt"), "changed\n")
	write(t, filepath.Join(top, "code/in.txt"), "changed\n")

	s := serve(t, filepath.Join(top, "code"))
	var st statusRes
	call(t, s, "GET", "/api/git/status", "", &st)
	if len(st.Repos) != 1 || !st.Repos[0].Outer || st.Repos[0].Root != "" {
		t.Fatalf("status: %+v", st)
	}
	if got := files(st.Repos[0]); len(got) != 1 || got["in.txt"] != ".M" {
		t.Fatalf("files: %v", got)
	}
	var shown struct {
		Content string `json:"content"`
	}
	call(t, s, "GET", "/api/git/show?path=in.txt&ref=HEAD", "", &shown)
	if shown.Content != "i\n" {
		t.Fatalf("show: %q", shown.Content)
	}
	if code := call(t, s, "POST", "/api/git/stage", `{"paths":["in.txt"]}`, nil); code != 204 {
		t.Fatalf("stage: %d", code)
	}
	call(t, s, "GET", "/api/git/status", "", &st)
	if got := files(st.Repos[0]); got["in.txt"] != "M." {
		t.Fatalf("after stage: %v", got)
	}
	var log []Commit
	call(t, s, "GET", "/api/git/log?repo=", "", &log)
	if len(log) != 1 {
		t.Fatalf("log: %+v", log)
	}
}

// A repo above the code dir that ignores it (an orch's workspaces folder) is not shown.
func TestOuterRepoIgnoringCodeDir(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	top := t.TempDir()
	newRepo(t, top)
	write(t, filepath.Join(top, ".gitignore"), "workspaces/\n")
	sh(t, top, "add", "-A")
	sh(t, top, "commit", "-q", "-m", "init")
	ws := filepath.Join(top, "workspaces", "T-1")
	newRepo(t, filepath.Join(ws, "app"))
	s := serve(t, ws)
	var st statusRes
	call(t, s, "GET", "/api/git/status", "", &st)
	if len(st.Repos) != 1 || st.Repos[0].Root != "app" {
		t.Fatalf("status: %+v", st)
	}
}

// .DS_Store and other OS junk are not listed, next to the user's own global excludes.
func TestJunkIgnored(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	saved := extraConfig
	t.Cleanup(func() { extraConfig = saved })
	extraConfig = nil
	write(t, filepath.Join(home, ".config/git/ignore"), "*.secret\n") // the user's own rules still apply
	root := t.TempDir()
	newRepo(t, root)
	write(t, filepath.Join(root, "a.secret"), "x")
	write(t, filepath.Join(root, ".DS_Store"), "x")
	write(t, filepath.Join(root, "src/.DS_Store"), "x")
	write(t, filepath.Join(root, "src/__pycache__/a.pyc"), "x")
	write(t, filepath.Join(root, "src/real.txt"), "x")
	s := serve(t, root) // New() sets up the junk ignore
	var st statusRes
	call(t, s, "GET", "/api/git/status", "", &st)
	if got := files(st.Repos[0]); len(got) != 1 || got["src/"] != "??" {
		t.Fatalf("files: %v", got)
	}
	os.Remove(filepath.Join(root, "src/real.txt"))
	call(t, s, "GET", "/api/git/status", "", &st)
	if got := files(st.Repos[0]); len(got) != 0 {
		t.Fatalf("junk listed: %v", got)
	}
}

// Ignored paths come back separately (whole folders as "dir/"), never as changes.
func TestIgnoredListed(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	newRepo(t, root)
	write(t, filepath.Join(root, ".gitignore"), "node_modules/\n.env\n")
	sh(t, root, "add", "-A")
	sh(t, root, "commit", "-q", "-m", "init")
	write(t, filepath.Join(root, ".env"), "SECRET=1\n")
	write(t, filepath.Join(root, "node_modules/x/index.js"), "x")
	s := serve(t, root)
	var st statusRes
	call(t, s, "GET", "/api/git/status", "", &st)
	r := st.Repos[0]
	if len(r.Files) != 0 {
		t.Fatalf("ignored listed as changes: %+v", r.Files)
	}
	got := map[string]bool{}
	for _, p := range r.Ignored {
		got[p] = true
	}
	if !got[".env"] || !got["node_modules/"] || len(r.Ignored) != 2 {
		t.Fatalf("ignored: %v", r.Ignored)
	}
}
