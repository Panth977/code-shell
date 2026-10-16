package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// I2: the built UI uses relative asset URLs (vite base './'), so it renders at / and under any prefix a proxy strips
// (e.g. /x/codeshell/). Skipped when the UI is not built (`make web`).
func TestRelativeAssetsAtRootAndUnderPrefix(t *testing.T) {
	srv := httptest.NewServer(Handler())
	defer srv.Close()
	get := func(url string) (int, string) {
		r, err := http.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	code, index := get(srv.URL + "/")
	if code == http.StatusNotFound && strings.Contains(index, "not built") {
		t.Skip("UI not built")
	}
	refs := regexp.MustCompile(`(?:src|href)="([^"]+\.(?:js|css))"`).FindAllStringSubmatch(index, -1)
	if len(refs) == 0 {
		t.Fatalf("no assets in index.html: %s", index)
	}
	// a proxy at /x/codeshell/ that strips the prefix
	prefixed := httptest.NewServer(http.StripPrefix("/x/codeshell", Handler()))
	defer prefixed.Close()
	for _, m := range refs {
		ref := m[1]
		if strings.HasPrefix(ref, "/") {
			t.Fatalf("absolute asset URL %q breaks under a path prefix", ref)
		}
		rel := strings.TrimPrefix(ref, "./")
		for _, base := range []string{srv.URL + "/", prefixed.URL + "/x/codeshell/"} {
			if c, body := get(base + rel); c != 200 || strings.HasPrefix(body, "<!doctype html>") {
				t.Fatalf("%s%s → %d (index fallback: %v)", base, rel, c, strings.HasPrefix(body, "<!doctype html>"))
			}
		}
	}
}
