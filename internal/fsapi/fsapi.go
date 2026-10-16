// Package fsapi serves plain file operations rooted at the code dir. It does no
// language work: the browser editor gets raw text and sends raw text back.
package fsapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

const maxEditable = 8 << 20 // larger files are not opened in the editor

// Directories skipped by quick-open search (still visible in the tree).
var skipFind = map[string]bool{".git": true, "node_modules": true, ".venv": true, "venv": true, "__pycache__": true, ".cache": true, "dist": true, "build": true, "target": true, "vendor": true}

type API struct{ root string }

func New(root string) *API { return &API{root: root} }

func (a *API) Register(mux *http.ServeMux, wrap func(http.Handler) http.Handler) {
	h := func(p string, f http.HandlerFunc) { mux.Handle(p, wrap(f)) }
	h("GET /api/fs/list", a.list)
	h("GET /api/fs/read", a.read)
	h("PUT /api/fs/write", a.write)
	h("POST /api/fs/create", a.create)
	h("POST /api/fs/mkdir", a.mkdir)
	h("POST /api/fs/rename", a.rename)
	h("POST /api/fs/delete", a.remove)
	h("GET /api/fs/find", a.find)
	h("GET /api/fs/download", a.download)
	h("POST /api/fs/upload", a.upload)
}

// resolve maps a slash path relative to the root onto disk and refuses escapes.
func (a *API) resolve(rel string) (string, error) {
	clean := path.Clean("/" + strings.ReplaceAll(rel, "\\", "/"))
	abs := filepath.Join(a.root, filepath.FromSlash(clean))
	if abs != a.root && !strings.HasPrefix(abs, a.root+string(filepath.Separator)) {
		return "", errors.New("path outside workspace")
	}
	return abs, nil
}

func (a *API) rel(abs string) string {
	r, _ := filepath.Rel(a.root, abs)
	return filepath.ToSlash(r)
}

func version(fi fs.FileInfo) string { return fmt.Sprintf("%d-%d", fi.ModTime().UnixNano(), fi.Size()) }

type entry struct {
	Name string `json:"name"`
	Dir  bool   `json:"dir"`
	Link bool   `json:"link,omitempty"`
	Size int64  `json:"size"`
}

func (a *API) list(w http.ResponseWriter, r *http.Request) {
	p, err := a.resolve(r.URL.Query().Get("path"))
	if err != nil {
		a.fail(w, http.StatusBadRequest, err)
		return
	}
	des, err := os.ReadDir(p)
	if err != nil {
		a.fail(w, statusFor(err), err)
		return
	}
	out := make([]entry, 0, len(des))
	for _, d := range des {
		e := entry{Name: d.Name(), Dir: d.IsDir()}
		if d.Type()&fs.ModeSymlink != 0 {
			e.Link = true
			if fi, err := os.Stat(filepath.Join(p, d.Name())); err == nil {
				e.Dir = fi.IsDir()
			}
		}
		if !e.Dir {
			if fi, err := d.Info(); err == nil {
				e.Size = fi.Size()
			}
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	ok(w, out)
}

func (a *API) read(w http.ResponseWriter, r *http.Request) {
	p, err := a.resolve(r.URL.Query().Get("path"))
	if err != nil {
		a.fail(w, http.StatusBadRequest, err)
		return
	}
	fi, err := os.Stat(p)
	if err != nil {
		a.fail(w, statusFor(err), err)
		return
	}
	if fi.IsDir() {
		a.fail(w, http.StatusBadRequest, errors.New("is a directory"))
		return
	}
	res := map[string]any{"version": version(fi), "size": fi.Size()}
	if fi.Size() > maxEditable {
		res["tooLarge"] = true
		ok(w, res)
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		a.fail(w, statusFor(err), err)
		return
	}
	head := b
	if len(head) > 8000 {
		head = head[:8000]
	}
	if bytes.IndexByte(head, 0) >= 0 || !utf8.Valid(b) {
		res["binary"] = true
	} else {
		res["content"] = string(b)
	}
	ok(w, res)
}

func (a *API) write(w http.ResponseWriter, r *http.Request) {
	p, err := a.resolve(r.URL.Query().Get("path"))
	if err != nil {
		a.fail(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Content string `json:"content"`
		Version string `json:"version"` // expected current version; "" skips the check
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxEditable*2)).Decode(&body); err != nil {
		a.fail(w, http.StatusBadRequest, err)
		return
	}
	mode := fs.FileMode(0o644)
	fi, err := os.Lstat(p)
	switch {
	case err == nil:
		if body.Version != "" {
			if cur, err := os.Stat(p); err == nil && version(cur) != body.Version {
				a.fail(w, http.StatusConflict, errors.New("file changed on disk"))
				return
			}
		}
		mode = fi.Mode().Perm()
	case !errors.Is(err, fs.ErrNotExist):
		a.fail(w, statusFor(err), err)
		return
	}
	if err := atomicWrite(p, []byte(body.Content), mode, err == nil && fi.Mode().IsRegular()); err != nil {
		a.fail(w, statusFor(err), err)
		return
	}
	nfi, err := os.Stat(p)
	if err != nil {
		a.fail(w, statusFor(err), err)
		return
	}
	ok(w, map[string]any{"version": version(nfi)})
}

// atomicWrite replaces regular files via temp+rename so a crash never leaves a
// half-written file. Symlinks and special files are written in place.
func atomicWrite(p string, data []byte, mode fs.FileMode, regular bool) error {
	if !regular {
		return os.WriteFile(p, data, mode)
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".codeshell-*")
	if err != nil {
		return os.WriteFile(p, data, mode)
	}
	tmp := f.Name()
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(tmp, mode)
	}
	if werr == nil {
		werr = os.Rename(tmp, p)
	}
	if werr != nil {
		_ = os.Remove(tmp)
	}
	return werr
}

type pathBody struct {
	Path string `json:"path"`
	From string `json:"from"`
	To   string `json:"to"`
}

func (a *API) decode(w http.ResponseWriter, r *http.Request) (pathBody, bool) {
	var b pathBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&b); err != nil {
		a.fail(w, http.StatusBadRequest, err)
		return b, false
	}
	return b, true
}

func (a *API) create(w http.ResponseWriter, r *http.Request) {
	b, good := a.decode(w, r)
	if !good {
		return
	}
	p, err := a.resolve(b.Path)
	if err != nil || p == a.root {
		a.fail(w, http.StatusBadRequest, errors.New("invalid path"))
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		a.fail(w, statusFor(err), err)
		return
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		a.fail(w, statusFor(err), err)
		return
	}
	f.Close()
	ok(w, map[string]string{"path": a.rel(p)})
}

func (a *API) mkdir(w http.ResponseWriter, r *http.Request) {
	b, good := a.decode(w, r)
	if !good {
		return
	}
	p, err := a.resolve(b.Path)
	if err != nil || p == a.root {
		a.fail(w, http.StatusBadRequest, errors.New("invalid path"))
		return
	}
	if _, err := os.Lstat(p); err == nil {
		a.fail(w, http.StatusConflict, errors.New("already exists"))
		return
	}
	if err := os.MkdirAll(p, 0o755); err != nil {
		a.fail(w, statusFor(err), err)
		return
	}
	ok(w, map[string]string{"path": a.rel(p)})
}

func (a *API) rename(w http.ResponseWriter, r *http.Request) {
	b, good := a.decode(w, r)
	if !good {
		return
	}
	from, err1 := a.resolve(b.From)
	to, err2 := a.resolve(b.To)
	if err1 != nil || err2 != nil || from == a.root || to == a.root {
		a.fail(w, http.StatusBadRequest, errors.New("invalid path"))
		return
	}
	if _, err := os.Lstat(to); err == nil {
		a.fail(w, http.StatusConflict, errors.New("target already exists"))
		return
	}
	if strings.HasPrefix(to, from+string(filepath.Separator)) {
		a.fail(w, http.StatusBadRequest, errors.New("cannot move a folder into itself"))
		return
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		a.fail(w, statusFor(err), err)
		return
	}
	if err := os.Rename(from, to); err != nil {
		a.fail(w, statusFor(err), err)
		return
	}
	ok(w, map[string]string{"path": a.rel(to)})
}

func (a *API) remove(w http.ResponseWriter, r *http.Request) {
	b, good := a.decode(w, r)
	if !good {
		return
	}
	p, err := a.resolve(b.Path)
	if err != nil || p == a.root {
		a.fail(w, http.StatusBadRequest, errors.New("invalid path"))
		return
	}
	if _, err := os.Lstat(p); err != nil {
		a.fail(w, statusFor(err), err)
		return
	}
	if err := os.RemoveAll(p); err != nil {
		a.fail(w, statusFor(err), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// find returns workspace file paths whose path contains every query char in
// order (fuzzy), for the quick-open palette.
func (a *API) find(w http.ResponseWriter, r *http.Request) {
	q := strings.ToLower(r.URL.Query().Get("q"))
	const limit = 200
	const maxScan = 50000
	out := []string{}
	scanned := 0
	errStop := errors.New("stop")
	_ = filepath.WalkDir(a.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != a.root && skipFind[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		scanned++
		if scanned > maxScan {
			return errStop
		}
		rel := a.rel(p)
		if fuzzy(strings.ToLower(rel), q) {
			out = append(out, rel)
			if len(out) >= limit {
				return errStop
			}
		}
		return nil
	})
	ok(w, out)
}

func fuzzy(s, q string) bool {
	i := 0
	for _, c := range s {
		if i < len(q) && byte(c) == q[i] {
			i++
		}
	}
	return i == len(q)
}

func (a *API) download(w http.ResponseWriter, r *http.Request) {
	p, err := a.resolve(r.URL.Query().Get("path"))
	if err != nil {
		a.fail(w, http.StatusBadRequest, err)
		return
	}
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() {
		a.fail(w, http.StatusNotFound, errors.New("not a file"))
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(p)))
	http.ServeFile(w, r, p)
}

func (a *API) upload(w http.ResponseWriter, r *http.Request) {
	dir, err := a.resolve(r.URL.Query().Get("dir"))
	if err != nil {
		a.fail(w, http.StatusBadRequest, err)
		return
	}
	mr, err := r.MultipartReader()
	if err != nil {
		a.fail(w, http.StatusBadRequest, err)
		return
	}
	saved := []string{}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			a.fail(w, http.StatusBadRequest, err)
			return
		}
		name := filepath.Base(filepath.Clean("/" + part.FileName()))
		if name == "/" || name == "." || part.FileName() == "" {
			continue
		}
		dst := filepath.Join(dir, name)
		f, err := os.Create(dst)
		if err != nil {
			a.fail(w, statusFor(err), err)
			return
		}
		_, err = io.Copy(f, part)
		f.Close()
		if err != nil {
			a.fail(w, statusFor(err), err)
			return
		}
		saved = append(saved, a.rel(dst))
	}
	ok(w, saved)
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return http.StatusNotFound
	case errors.Is(err, fs.ErrExist):
		return http.StatusConflict
	case errors.Is(err, fs.ErrPermission):
		return http.StatusForbidden
	}
	return http.StatusInternalServerError
}

func ok(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// fail reports err with workspace-relative paths only.
func (a *API) fail(w http.ResponseWriter, code int, err error) {
	msg := strings.ReplaceAll(err.Error(), a.root+string(filepath.Separator), "")
	msg = strings.ReplaceAll(msg, a.root, ".")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
