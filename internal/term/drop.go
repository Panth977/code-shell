package term

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Files dropped or pasted into a terminal (screenshots, images, documents from
// the user's machine) are stored outside the code dir, so they never clutter
// the workspace. The terminal then gets their absolute path typed in, which is
// what TUIs such as Claude Code expect for attachments.
const (
	maxDropBytes = 100 << 20      // per request
	dropKeep     = 24 * time.Hour // older drops are removed on the next drop
)

// DropDir is where dropped files land.
func DropDir() string { return filepath.Join(os.TempDir(), "codeshell-drops") }

func (m *Manager) handleDrop(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxDropBytes)
	mr, err := r.MultipartReader()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	base := DropDir()
	pruneDrops(base)
	dir := filepath.Join(base, time.Now().Format("20060102-150405")+"-"+newID()[:6])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	saved := []string{}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		name := cleanDropName(part.FileName())
		if name == "" {
			continue
		}
		dst := filepath.Join(dir, name)
		f, err := os.Create(dst)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		_, err = io.Copy(f, part)
		f.Close()
		if err != nil {
			_ = os.Remove(dst)
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		saved = append(saved, dst)
	}
	writeJSON(w, http.StatusOK, saved)
}

// cleanDropName keeps the base name only and drops characters that make a path
// awkward to type in a shell.
func cleanDropName(n string) string {
	n = filepath.Base(filepath.Clean("/" + strings.ReplaceAll(n, "\\", "/")))
	if n == "/" || n == "." || n == ".." {
		return ""
	}
	n = strings.Map(func(r rune) rune {
		switch {
		case r < 32, r == '/', r == '\\', r == '\'', r == '"', r == '`', r == '$':
			return '_'
		}
		return r
	}, n)
	return n
}

func pruneDrops(base string) {
	des, err := os.ReadDir(base)
	if err != nil {
		return
	}
	cut := time.Now().Add(-dropKeep)
	for _, d := range des {
		if fi, err := d.Info(); err == nil && fi.ModTime().Before(cut) {
			_ = os.RemoveAll(filepath.Join(base, d.Name()))
		}
	}
}
