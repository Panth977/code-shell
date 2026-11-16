package term

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanDropName(t *testing.T) {
	for in, want := range map[string]string{
		"shot.png":          "shot.png",
		"../../etc/passwd":  "passwd",
		`C:\Users\a\b.txt`:  "b.txt",
		"it's $HOME`x`.txt": "it_s _HOME_x_.txt",
		"..":                "",
		"":                  "",
	} {
		if got := cleanDropName(in); got != want {
			t.Errorf("cleanDropName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHandleDrop(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "../screen shot.png")
	_, _ = fw.Write([]byte("png-bytes"))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/term/drop", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	(&Manager{}).handleDrop(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var paths []string
	if err := json.Unmarshal(rec.Body.Bytes(), &paths); err != nil || len(paths) != 1 {
		t.Fatalf("paths %v err %v", paths, err)
	}
	p := paths[0]
	if !strings.HasPrefix(p, DropDir()+string(filepath.Separator)) || filepath.Base(p) != "screen shot.png" {
		t.Fatalf("unexpected path %q", p)
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "png-bytes" {
		t.Fatalf("content %q err %v", b, err)
	}
}
