// codeshell is a lightweight browser workspace for a container: a file editor,
// terminals, and a supervised start.sh that runs on every container start.
package main

import (
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Panth977/code-shell/internal/auth"
	"github.com/Panth977/code-shell/internal/config"
	"github.com/Panth977/code-shell/internal/fsapi"
	"github.com/Panth977/code-shell/internal/gitapi"
	"github.com/Panth977/code-shell/internal/term"
	"github.com/Panth977/code-shell/internal/web"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("codeshell: ")
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	a := auth.New(cfg.User, cfg.Password, cfg.SessionTTL, cfg.StateDir)
	terms := term.NewManager(cfg.Shell, cfg.CodeDir, cfg.Scrollback)
	terms.Start = term.NewStarter(cfg.StartScript, cfg.CodeDir, cfg.Shell, cfg.StartRestart, cfg.Scrollback)
	terms.Start.EnsureScript()
	go terms.Start.Run()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", a.HandleLogin)
	mux.HandleFunc("POST /api/logout", a.HandleLogout)
	mux.HandleFunc("GET /api/me", a.HandleMe)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) })
	protect := func(h http.Handler) http.Handler { return a.Require(csrf(h)) }
	fsapi.New(cfg.CodeDir).Register(mux, protect)
	gitapi.New(cfg.CodeDir).Register(mux, protect)
	var origins []string
	if v := os.Getenv("CODESHELL_ALLOWED_ORIGINS"); v != "" {
		origins = strings.Split(v, ",")
	}
	terms.Register(mux, protect, origins)
	mux.Handle("/", gz(web.Handler()))

	srv := &http.Server{Addr: cfg.Addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		log.Printf("listening on %s, code dir %s, shell %s", cfg.Addr, cfg.CodeDir, cfg.Shell)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	<-sig
	log.Print("stopping: terminating start.sh and terminals")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	_ = srv.Shutdown(ctx)
	cancel()
	terms.Shutdown(8 * time.Second)
}

// csrf rejects cross-site state changes. The session cookie is SameSite=Strict
// already; this also covers browsers/proxies that ignore it.
func csrf(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("X-Codeshell") != "1" {
			http.Error(w, `{"error":"missing X-Codeshell header"}`, http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

var gzPool = sync.Pool{New: func() any { w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed); return w }}

// gzWriter compresses only 200 responses; headers are fixed up at WriteHeader
// because the file server sets Content-Length for the uncompressed size.
type gzWriter struct {
	http.ResponseWriter
	zw       *gzip.Writer
	wrote    bool
	compress bool
}

func (g *gzWriter) WriteHeader(code int) {
	if g.wrote {
		return
	}
	g.wrote = true
	if code == http.StatusOK {
		g.compress = true
		g.Header().Del("Content-Length")
		g.Header().Set("Content-Encoding", "gzip")
		g.zw.Reset(g.ResponseWriter)
	}
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzWriter) Write(b []byte) (int, error) {
	if !g.wrote {
		g.WriteHeader(http.StatusOK)
	}
	if g.compress {
		return g.zw.Write(b)
	}
	return g.ResponseWriter.Write(b)
}

// gz compresses the static UI (the editor bundle is mostly text).
func gz(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept-Encoding")
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || r.Header.Get("Range") != "" {
			h.ServeHTTP(w, r)
			return
		}
		g := &gzWriter{ResponseWriter: w, zw: gzPool.Get().(*gzip.Writer)}
		defer func() {
			if g.compress {
				_ = g.zw.Close()
			}
			gzPool.Put(g.zw)
		}()
		h.ServeHTTP(g, r)
	})
}
