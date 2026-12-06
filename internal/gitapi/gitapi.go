// Package gitapi gives the browser a visual view of the git repositories in
// the code dir: which files changed, what changed in them, and the everyday
// actions (stage, unstage, discard, commit, fetch, pull, push, history).
//
// It shells out to the `git` binary; nothing here reimplements git. Paths in
// and out are relative to the code dir, like the rest of the API. A repository
// is either the code dir itself (or a repo that contains it) or any repo found
// up to a few levels below it, so a /code holding several checkouts works.
package gitapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxShow     = 8 << 20 // same cap as the editor
	maxFiles    = 5000    // per repo; more is reported as truncated
	scanDepth   = 4       // how deep below the code dir repos are looked for
	discoverTTL = 15 * time.Second
	netTimeout  = 2 * time.Minute
)

// Directories never searched for nested repositories.
var skipScan = map[string]bool{".git": true, "node_modules": true, ".venv": true, "venv": true, "__pycache__": true, ".cache": true, "dist": true, "build": true, "target": true, "vendor": true}

// A ref the UI may ask for: HEAD, a (short) sha, optionally with ^ / ^N / ~N.
var refRE = regexp.MustCompile(`^(HEAD|[0-9a-fA-F]{4,64})(\^[0-9]?|~[0-9]{1,4})?$`)

type API struct {
	root string // code dir, symlinks resolved (git prints resolved paths)

	mu       sync.Mutex
	repos    []*repo
	scanned  time.Time
	gitFound bool
}

// repo is one working tree. Exactly one of these holds: top is inside the
// code dir (rel is its code-dir-relative path, "" for the code dir itself), or
// top contains the code dir (prefix is the code dir's path inside the repo).
type repo struct {
	top    string
	rel    string
	prefix string // "sub/dir/" when the repo starts above the code dir
}

func New(root string) *API {
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	_, err := exec.LookPath("git")
	if err == nil {
		setupJunkIgnore()
	}
	return &API{root: root, gitFound: err == nil}
}

// OS and editor droppings nobody means to commit. Most people ignore them in a
// global excludes file on their laptop; a container rarely has them, so without
// this every repo would list .DS_Store & co. as untracked.
const junkIgnore = `.DS_Store
._*
.AppleDouble
.Spotlight-V100
.Trashes
Thumbs.db
ehthumbs.db
desktop.ini
__pycache__/
*.pyc
*.swp
*~
`

// extraConfig is added to every git call (see setupJunkIgnore).
var extraConfig []string

// setupJunkIgnore points git at an excludes file holding the user's own
// global excludes (core.excludesFile, or git's default $XDG_CONFIG_HOME/git/ignore)
// followed by junkIgnore, so both apply: git reads only one such file.
func setupJunkIgnore() {
	var own string
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if b, err := exec.CommandContext(ctx, "git", "config", "--global", "--path", "--get", "core.excludesFile").Output(); err == nil {
		own = strings.TrimSpace(string(b))
	}
	if own == "" {
		cfg := os.Getenv("XDG_CONFIG_HOME")
		if cfg == "" {
			if h, err := os.UserHomeDir(); err == nil {
				cfg = filepath.Join(h, ".config")
			}
		}
		if cfg != "" {
			own = filepath.Join(cfg, "git", "ignore")
		}
	}
	content := []byte{}
	if own != "" {
		if b, err := os.ReadFile(own); err == nil {
			content = append(b, '\n')
		}
	}
	content = append(content, "# codeshell defaults\n"+junkIgnore...)
	f := filepath.Join(os.TempDir(), "codeshell-git-ignore")
	if err := os.WriteFile(f, content, 0o644); err != nil {
		return
	}
	extraConfig = []string{"-c", "core.excludesFile=" + f}
}

func (a *API) Register(mux *http.ServeMux, wrap func(http.Handler) http.Handler) {
	h := func(p string, f http.HandlerFunc) { mux.Handle(p, wrap(f)) }
	h("GET /api/git/status", a.status)
	h("GET /api/git/show", a.show)
	h("GET /api/git/log", a.log)
	h("GET /api/git/commit", a.commitFiles)
	h("POST /api/git/stage", a.stage)
	h("POST /api/git/unstage", a.unstage)
	h("POST /api/git/discard", a.discard)
	h("POST /api/git/commit", a.commit)
	h("POST /api/git/fetch", a.remote("fetch"))
	h("POST /api/git/pull", a.remote("pull"))
	h("POST /api/git/push", a.remote("push"))
}

// --- running git -------------------------------------------------------------

type gitError struct{ msg string }

func (e *gitError) Error() string { return e.msg }

// git runs a git command in dir. The working tree in a container is often owned
// by another uid than the server, so safe.directory is relaxed: anyone signed in
// already has a root shell here.
func git(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error) {
	full := append([]string{"-c", "safe.directory=*", "-c", "core.quotepath=false", "-c", "color.ui=false"}, extraConfig...)
	full = append(full, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C", "GIT_PAGER=cat")
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = strings.TrimSpace(out.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		if ctx.Err() == context.DeadlineExceeded {
			msg = "git timed out: " + msg
		}
		return out.Bytes(), &gitError{msg}
	}
	return out.Bytes(), nil
}

func (a *API) run(r *http.Request, rp *repo, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	return git(ctx, rp.top, nil, args...)
}

// --- repository discovery ----------------------------------------------------

func (a *API) discover(force bool) []*repo {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !force && a.repos != nil && time.Since(a.scanned) < discoverTTL {
		return a.repos
	}
	var out []*repo
	seen := map[string]bool{}
	add := func(top string) {
		if t, err := filepath.EvalSymlinks(top); err == nil {
			top = t
		}
		if seen[top] {
			return
		}
		seen[top] = true
		switch {
		case top == a.root:
			out = append(out, &repo{top: top})
		case strings.HasPrefix(top, a.root+string(filepath.Separator)):
			rel, _ := filepath.Rel(a.root, top)
			out = append(out, &repo{top: top, rel: filepath.ToSlash(rel)})
		case strings.HasPrefix(a.root, top+string(filepath.Separator)):
			rel, _ := filepath.Rel(top, a.root)
			out = append(out, &repo{top: top, prefix: filepath.ToSlash(rel) + "/"})
		}
	}
	if a.gitFound {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if b, err := git(ctx, a.root, nil, "rev-parse", "--show-toplevel"); err == nil {
			// a repo above the code dir counts only if it does not ignore the code dir
			// (an orch keeps its workspaces in an ignored folder of its own repo)
			if _, err := git(ctx, a.root, nil, "check-ignore", "-q", "."); err != nil {
				add(strings.TrimSpace(string(b)))
			}
		}
		cancel()
		_ = filepath.WalkDir(a.root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if !d.IsDir() {
				return nil
			}
			if p != a.root {
				if skipScan[d.Name()] {
					return fs.SkipDir
				}
				if strings.Count(strings.TrimPrefix(p, a.root), string(filepath.Separator)) > scanDepth {
					return fs.SkipDir
				}
			}
			if _, err := os.Lstat(filepath.Join(p, ".git")); err == nil {
				add(p)
			}
			return nil
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	a.repos = out
	a.scanned = time.Now()
	return out
}

// toCode maps a repo-relative path to a code-dir-relative one ("" when outside).
func (rp *repo) toCode(p string) (string, bool) {
	if rp.prefix != "" {
		if !strings.HasPrefix(p, rp.prefix) {
			return "", false
		}
		return strings.TrimPrefix(p, rp.prefix), true
	}
	if rp.rel == "" {
		return p, true
	}
	return rp.rel + "/" + p, true
}

// toRepo maps a code-dir-relative path into the repo ("" = the repo root).
func (rp *repo) toRepo(p string) string {
	if rp.prefix != "" {
		return strings.TrimSuffix(rp.prefix+p, "/")
	}
	if rp.rel == "" {
		return p
	}
	return strings.TrimPrefix(strings.TrimPrefix(p, rp.rel), "/")
}

// clean normalises a code-dir-relative path and refuses escapes.
func clean(p string) (string, error) {
	c := path.Clean("/" + strings.ReplaceAll(p, "\\", "/"))
	if strings.Contains(c, "/../") || strings.HasSuffix(c, "/..") {
		return "", errors.New("invalid path")
	}
	return strings.TrimPrefix(c, "/"), nil
}

// repoFor finds the innermost repository holding a code-dir-relative path.
func (a *API) repoFor(p string) (*repo, error) {
	var best *repo
	for _, rp := range a.discover(false) {
		if rp.prefix != "" || rp.rel == "" || p == rp.rel || strings.HasPrefix(p, rp.rel+"/") {
			if best == nil || len(rp.rel) > len(best.rel) {
				best = rp
			}
		}
	}
	if best == nil {
		return nil, errors.New("not in a git repository")
	}
	return best, nil
}

func (a *API) repoByKey(key string) (*repo, error) {
	for _, rp := range a.discover(false) {
		if rp.rel == key {
			return rp, nil
		}
	}
	for _, rp := range a.discover(true) {
		if rp.rel == key {
			return rp, nil
		}
	}
	return nil, errors.New("no such repository")
}

// --- status ------------------------------------------------------------------

// File is one changed path. X is the index (staged) state and Y the working
// tree state, as in `git status --porcelain=v2`: M A D R C T U, '.' for
// unchanged, and '?' '?' for untracked. Untracked folders end in '/'.
type File struct {
	Path     string `json:"path"`
	Orig     string `json:"orig,omitempty"` // rename/copy source
	X        string `json:"x"`
	Y        string `json:"y"`
	Conflict bool   `json:"conflict,omitempty"`
}

type Repo struct {
	Root      string `json:"root"`             // code-dir-relative ("" = the code dir)
	Outer     bool   `json:"outer,omitempty"`  // the repo starts above the code dir
	Branch    string `json:"branch"`           // "" when detached
	Head      string `json:"head"`             // commit sha, "" before the first commit
	Upstream  string `json:"upstream,omitempty"`
	Ahead     int    `json:"ahead"`
	Behind    int    `json:"behind"`
	Files     []File `json:"files"`
	Truncated bool   `json:"truncated,omitempty"`
	// Ignored lists what .gitignore (and the global excludes) hide, for the
	// explorer to dim; a folder that is ignored as a whole ends in '/' and its
	// contents are not listed.
	Ignored []string `json:"ignored"`
	Error     string `json:"error,omitempty"`
}

func (a *API) status(w http.ResponseWriter, r *http.Request) {
	if !a.gitFound {
		ok(w, map[string]any{"git": false, "repos": []Repo{}})
		return
	}
	repos := a.discover(r.URL.Query().Get("rescan") == "1")
	out := make([]Repo, len(repos))
	var wg sync.WaitGroup
	for i, rp := range repos {
		wg.Add(1)
		go func(i int, rp *repo) {
			defer wg.Done()
			out[i] = a.repoStatus(r, rp)
		}(i, rp)
	}
	wg.Wait()
	ok(w, map[string]any{"git": true, "repos": out})
}

func (a *API) repoStatus(r *http.Request, rp *repo) Repo {
	res := Repo{Root: rp.rel, Outer: rp.prefix != "", Files: []File{}, Ignored: []string{}}
	args := []string{"status", "--porcelain=v2", "-z", "--branch", "--untracked-files=normal", "--ignored=traditional"}
	if rp.prefix != "" {
		args = append(args, "--", strings.TrimSuffix(rp.prefix, "/"))
	}
	b, err := a.run(r, rp, args...)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	recs := strings.Split(string(b), "\x00")
	for i := 0; i < len(recs); i++ {
		rec := recs[i]
		if rec == "" {
			continue
		}
		switch rec[0] {
		case '#':
			f := strings.Fields(rec)
			if len(f) < 3 {
				continue
			}
			switch f[1] {
			case "branch.oid":
				if f[2] != "(initial)" {
					res.Head = f[2]
				}
			case "branch.head":
				if f[2] != "(detached)" {
					res.Branch = f[2]
				}
			case "branch.upstream":
				res.Upstream = f[2]
			case "branch.ab":
				if len(f) >= 4 {
					res.Ahead, _ = strconv.Atoi(strings.TrimPrefix(f[2], "+"))
					res.Behind, _ = strconv.Atoi(strings.TrimPrefix(f[3], "-"))
				}
			}
			continue
		}
		var fl File
		switch rec[0] {
		case '1': // 1 XY sub mH mI mW hH hI path
			p := strings.SplitN(rec, " ", 9)
			if len(p) < 9 {
				continue
			}
			fl = File{Path: p[8], X: p[1][:1], Y: p[1][1:]}
		case '2': // 2 XY sub mH mI mW hH hI Xscore path \0 orig
			p := strings.SplitN(rec, " ", 10)
			if len(p) < 10 {
				continue
			}
			fl = File{Path: p[9], X: p[1][:1], Y: p[1][1:]}
			if i+1 < len(recs) {
				i++
				fl.Orig = recs[i]
			}
		case 'u': // u XY sub m1 m2 m3 mW h1 h2 h3 path
			p := strings.SplitN(rec, " ", 11)
			if len(p) < 11 {
				continue
			}
			fl = File{Path: p[10], X: p[1][:1], Y: p[1][1:], Conflict: true}
		case '?':
			fl = File{Path: rec[2:], X: "?", Y: "?"}
		case '!':
			if cp, inside := rp.toCode(rec[2:]); inside && len(res.Ignored) < maxFiles {
				res.Ignored = append(res.Ignored, cp)
			}
			continue
		default:
			continue
		}
		cp, inside := rp.toCode(fl.Path)
		if !inside {
			continue
		}
		fl.Path = cp
		if fl.Orig != "" {
			if o, in := rp.toCode(fl.Orig); in {
				fl.Orig = o
			} else {
				fl.Orig = ""
			}
		}
		if len(res.Files) >= maxFiles {
			res.Truncated = true
			continue
		}
		res.Files = append(res.Files, fl)
	}
	return res
}

// --- file contents at a ref --------------------------------------------------

// show returns a file's text at a ref: ref=HEAD|<sha>[^] for a commit, empty or
// "index" for the staged version. exists=false when the file is not there.
func (a *API) show(w http.ResponseWriter, r *http.Request) {
	p, err := clean(r.URL.Query().Get("path"))
	if err != nil || p == "" {
		fail(w, http.StatusBadRequest, errors.New("invalid path"))
		return
	}
	ref := r.URL.Query().Get("ref")
	if ref == "index" {
		ref = ""
	}
	if ref != "" && !refRE.MatchString(ref) {
		fail(w, http.StatusBadRequest, errors.New("invalid ref"))
		return
	}
	rp, err := a.repoFor(p)
	if err != nil {
		fail(w, http.StatusNotFound, err)
		return
	}
	spec := ref + ":" + rp.toRepo(p)
	if ref == "" {
		spec = ":0:" + rp.toRepo(p)
	}
	size, err := a.run(r, rp, "cat-file", "-s", spec)
	if err != nil {
		ok(w, map[string]any{"exists": false, "content": ""})
		return
	}
	if n, _ := strconv.Atoi(strings.TrimSpace(string(size))); n > maxShow {
		ok(w, map[string]any{"exists": true, "tooLarge": true})
		return
	}
	b, err := a.run(r, rp, "cat-file", "blob", spec)
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	head := b
	if len(head) > 8000 {
		head = head[:8000]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		ok(w, map[string]any{"exists": true, "binary": true})
		return
	}
	ok(w, map[string]any{"exists": true, "content": string(b)})
}

// --- history -----------------------------------------------------------------

type Commit struct {
	Sha     string `json:"sha"`
	Short   string `json:"short"`
	Author  string `json:"author"`
	Email   string `json:"email"`
	Time    int64  `json:"time"`
	Subject string `json:"subject"`
	Refs    string `json:"refs,omitempty"`
}

func (a *API) log(w http.ResponseWriter, r *http.Request) {
	rp, err := a.repoByKey(r.URL.Query().Get("repo"))
	if err != nil {
		fail(w, http.StatusNotFound, err)
		return
	}
	n, _ := strconv.Atoi(r.URL.Query().Get("n"))
	if n <= 0 || n > 500 {
		n = 50
	}
	skip, _ := strconv.Atoi(r.URL.Query().Get("skip"))
	args := []string{"log", "-n", strconv.Itoa(n), "--skip", strconv.Itoa(max(skip, 0)), "--format=%H%x1f%h%x1f%an%x1f%ae%x1f%at%x1f%D%x1f%s%x1e"}
	if rp.prefix != "" {
		args = append(args, "--", strings.TrimSuffix(rp.prefix, "/"))
	}
	b, err := a.run(r, rp, args...)
	out := []Commit{}
	if err != nil { // no commits yet
		ok(w, out)
		return
	}
	for _, rec := range strings.Split(string(b), "\x1e") {
		f := strings.Split(strings.TrimLeft(rec, "\n"), "\x1f")
		if len(f) < 7 {
			continue
		}
		t, _ := strconv.ParseInt(f[4], 10, 64)
		out = append(out, Commit{Sha: f[0], Short: f[1], Author: f[2], Email: f[3], Time: t, Refs: f[5], Subject: f[6]})
	}
	ok(w, out)
}

// commitFiles lists what a commit changed (against its first parent).
func (a *API) commitFiles(w http.ResponseWriter, r *http.Request) {
	sha := r.URL.Query().Get("sha")
	if !refRE.MatchString(sha) {
		fail(w, http.StatusBadRequest, errors.New("invalid sha"))
		return
	}
	rp, err := a.repoByKey(r.URL.Query().Get("repo"))
	if err != nil {
		fail(w, http.StatusNotFound, err)
		return
	}
	full, err := a.run(r, rp, "rev-parse", "--verify", sha+"^{commit}")
	if err != nil {
		fail(w, http.StatusNotFound, err)
		return
	}
	sha = strings.TrimSpace(string(full))
	args := []string{"diff-tree", "-r", "-M", "-z", "--name-status", "--no-commit-id"}
	if _, err := a.run(r, rp, "rev-parse", "--verify", "-q", sha+"^1"); err == nil {
		args = append(args, sha+"^1", sha)
	} else {
		args = append(args, "--root", sha)
	}
	b, err := a.run(r, rp, args...)
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	files := []File{}
	recs := strings.Split(string(b), "\x00")
	for i := 0; i+1 < len(recs); i++ {
		st := recs[i]
		if st == "" {
			continue
		}
		f := File{X: st[:1], Y: "."}
		if st[0] == 'R' || st[0] == 'C' {
			if i+2 >= len(recs) {
				break
			}
			f.Orig, f.Path = recs[i+1], recs[i+2]
			i += 2
		} else {
			f.Path = recs[i+1]
			i++
		}
		cp, in := rp.toCode(f.Path)
		if !in {
			continue
		}
		f.Path = cp
		if f.Orig != "" {
			f.Orig, _ = rp.toCode(f.Orig)
		}
		files = append(files, f)
	}
	ok(w, map[string]any{"sha": sha, "files": files})
}

// --- changing things ---------------------------------------------------------

type pathsBody struct {
	Paths     []string `json:"paths"`
	Untracked []string `json:"untracked"` // discard: paths git does not track (deleted)
}

// byRepo groups code-dir-relative paths by repository (repo-relative paths).
func (a *API) byRepo(paths []string) (map[*repo][]string, error) {
	out := map[*repo][]string{}
	for _, p := range paths {
		c, err := clean(strings.TrimSuffix(p, "/"))
		if err != nil {
			return nil, err
		}
		rp, err := a.repoFor(c)
		if err != nil {
			return nil, err
		}
		rel := rp.toRepo(c)
		if rel == "" {
			rel = "."
		}
		out[rp] = append(out[rp], rel)
	}
	return out, nil
}

func (a *API) eachRepo(w http.ResponseWriter, r *http.Request, paths []string, fn func(rp *repo, rel []string) error) {
	if len(paths) == 0 {
		fail(w, http.StatusBadRequest, errors.New("no paths"))
		return
	}
	groups, err := a.byRepo(paths)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	for rp, rel := range groups {
		if err := fn(rp, rel); err != nil {
			fail(w, http.StatusConflict, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func (a *API) stage(w http.ResponseWriter, r *http.Request) {
	var b pathsBody
	if !decode(w, r, &b) {
		return
	}
	a.eachRepo(w, r, b.Paths, func(rp *repo, rel []string) error {
		_, err := a.run(r, rp, append([]string{"add", "-A", "--"}, rel...)...)
		return err
	})
}

func (a *API) unstage(w http.ResponseWriter, r *http.Request) {
	var b pathsBody
	if !decode(w, r, &b) {
		return
	}
	a.eachRepo(w, r, b.Paths, func(rp *repo, rel []string) error {
		if _, err := a.run(r, rp, "rev-parse", "--verify", "-q", "HEAD"); err != nil {
			// no commit yet: there is nothing to restore from, just forget the paths
			_, err := a.run(r, rp, append([]string{"rm", "--cached", "-r", "-q", "--"}, rel...)...)
			return err
		}
		_, err := a.run(r, rp, append([]string{"restore", "--staged", "--"}, rel...)...)
		return err
	})
}

// discard throws away working-tree changes: tracked files go back to their
// staged (or committed) state, untracked ones are deleted.
func (a *API) discard(w http.ResponseWriter, r *http.Request) {
	var b pathsBody
	if !decode(w, r, &b) {
		return
	}
	if len(b.Paths) > 0 {
		groups, err := a.byRepo(b.Paths)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		for rp, rel := range groups {
			if _, err := a.run(r, rp, append([]string{"restore", "--worktree", "--"}, rel...)...); err != nil {
				fail(w, http.StatusConflict, err)
				return
			}
		}
	}
	if len(b.Untracked) > 0 {
		groups, err := a.byRepo(b.Untracked)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		for rp, rel := range groups {
			if _, err := a.run(r, rp, append([]string{"clean", "-f", "-d", "-q", "--"}, rel...)...); err != nil {
				fail(w, http.StatusConflict, err)
				return
			}
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) commit(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Repo    string `json:"repo"`
		Message string `json:"message"`
		Amend   bool   `json:"amend"`
		All     bool   `json:"all"` // stage every change first (nothing was staged)
	}
	if !decode(w, r, &b) {
		return
	}
	if strings.TrimSpace(b.Message) == "" && !b.Amend {
		fail(w, http.StatusBadRequest, errors.New("commit message is empty"))
		return
	}
	rp, err := a.repoByKey(b.Repo)
	if err != nil {
		fail(w, http.StatusNotFound, err)
		return
	}
	if b.All {
		scope := "."
		if rp.prefix != "" {
			scope = strings.TrimSuffix(rp.prefix, "/")
		}
		if _, err := a.run(r, rp, "add", "-A", "--", scope); err != nil {
			fail(w, http.StatusConflict, err)
			return
		}
	}
	args := []string{"commit", "-q", "--cleanup=strip"}
	if b.Amend {
		args = append(args, "--amend")
		if strings.TrimSpace(b.Message) == "" {
			args = append(args, "--no-edit")
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	if strings.TrimSpace(b.Message) != "" {
		args = append(args, "-F", "-")
		_, err = git(ctx, rp.top, []byte(b.Message), args...)
	} else {
		_, err = git(ctx, rp.top, nil, args...)
	}
	if err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	out, _ := a.run(r, rp, "rev-parse", "HEAD")
	ok(w, map[string]string{"sha": strings.TrimSpace(string(out))})
}

// remote runs fetch / pull (fast-forward only) / push. Credentials must already
// be set up (ssh key, credential helper): git never prompts here.
func (a *API) remote(op string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Repo string `json:"repo"`
		}
		if !decode(w, r, &b) {
			return
		}
		rp, err := a.repoByKey(b.Repo)
		if err != nil {
			fail(w, http.StatusNotFound, err)
			return
		}
		var args []string
		switch op {
		case "fetch":
			args = []string{"fetch", "--prune"}
		case "pull":
			args = []string{"pull", "--ff-only"}
		case "push":
			args = []string{"push"}
			if _, err := a.run(r, rp, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err != nil {
				args = []string{"push", "-u", "origin", "HEAD"}
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), netTimeout)
		defer cancel()
		if _, err := git(ctx, rp.top, nil, args...); err != nil {
			fail(w, http.StatusConflict, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// --- responses ---------------------------------------------------------------

func ok(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}
