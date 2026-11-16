package term

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
)

type sessionView struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Kind    string    `json:"kind"`
	Created time.Time `json:"created"`
}

func view(s *Session) sessionView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return sessionView{s.ID, s.Title, s.Kind, s.Created}
}

// Register mounts the terminal and start.sh endpoints.
func (m *Manager) Register(mux *http.ServeMux, wrap func(http.Handler) http.Handler, origins []string) {
	h := func(p string, f http.HandlerFunc) { mux.Handle(p, wrap(f)) }

	h("GET /api/term", func(w http.ResponseWriter, r *http.Request) {
		out := []sessionView{}
		for _, s := range m.List() {
			out = append(out, view(s))
		}
		writeJSON(w, http.StatusOK, out)
	})
	h("POST /api/term", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Cols, Rows uint16 }
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&b)
		s, err := m.NewShell(b.Cols, b.Rows)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, view(s))
	})
	h("DELETE /api/term/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !m.Kill(r.PathValue("id")) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such terminal"})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	h("PATCH /api/term/{id}", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Title string }
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&b)
		t := strings.TrimSpace(b.Title)
		if t == "" || len(t) > 60 || !m.Rename(r.PathValue("id"), t) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cannot rename"})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	h("GET /api/term/{id}/ws", func(w http.ResponseWriter, r *http.Request) {
		s := m.Get(r.PathValue("id"))
		if s == nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such terminal"})
			return
		}
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: origins, CompressionMode: websocket.CompressionContextTakeover})
		if err != nil {
			return
		}
		serveWS(r.Context(), c, s)
	})

	// where terminals start (absolute), so the UI can type absolute paths
	h("GET /api/term/info", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"codeDir": m.cwd, "dropDir": DropDir()})
	})
	h("POST /api/term/drop", m.handleDrop)

	h("GET /api/start", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, m.Start.State())
	})
	h("POST /api/start/restart", func(w http.ResponseWriter, r *http.Request) {
		m.Start.Restart()
		w.WriteHeader(http.StatusNoContent)
	})
	h("POST /api/start/stop", func(w http.ResponseWriter, r *http.Request) {
		m.Start.Stop()
		w.WriteHeader(http.StatusNoContent)
	})
}

// serveWS bridges one browser terminal to a session.
// Binary frames carry terminal bytes both ways; text frames carry JSON control.
func serveWS(ctx context.Context, c *websocket.Conn, s *Session) {
	defer c.CloseNow()
	c.SetReadLimit(1 << 20)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	snap, ch := s.Attach()
	defer s.Detach(ch)

	go func() {
		defer cancel()
		for {
			typ, data, err := c.Read(ctx)
			if err != nil {
				return
			}
			if typ == websocket.MessageBinary {
				_ = s.Write(data)
				continue
			}
			var msg struct {
				Type       string
				Cols, Rows uint16
			}
			if json.Unmarshal(data, &msg) == nil && msg.Type == "resize" {
				s.Resize(msg.Cols, msg.Rows)
			}
		}
	}()

	if len(snap) > 0 {
		if err := c.Write(ctx, websocket.MessageBinary, snap); err != nil {
			return
		}
	}
	for {
		select {
		case <-ctx.Done():
			return
		case f, ok := <-ch:
			if !ok {
				c.Close(websocket.StatusNormalClosure, "closed")
				return
			}
			typ := websocket.MessageBinary
			if f.Text {
				typ = websocket.MessageText
			}
			wctx, wcancel := context.WithTimeout(ctx, 10*time.Second)
			err := c.Write(wctx, typ, f.Data)
			wcancel()
			if err != nil {
				return
			}
		}
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
