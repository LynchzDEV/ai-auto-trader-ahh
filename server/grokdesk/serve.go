package grokdesk

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// MarkFunc returns public mark prices by symbol.
type MarkFunc func(ctx context.Context) (map[string]float64, string, error)

// PublicMarks fetches mark prices from the public premiumIndex endpoint (no keys).
func PublicMarks(c *Config) MarkFunc {
	m := &Market{Base: c.BaseURL, Tries: 2, HTTP: &http.Client{Timeout: 8 * time.Second}}
	return func(ctx context.Context) (map[string]float64, string, error) {
		p, err := m.PremiumAll(ctx)
		if err != nil {
			return nil, "", err
		}
		out := make(map[string]float64, len(p))
		for s, v := range p {
			out[s] = v.Mark
		}
		return out, m.Sources["premium"], nil
	}
}

// ServeOptions configures the read-only HTTP view.
type ServeOptions struct {
	StaticDir    string        // built client (client/dist); empty serves the API only
	Marks        MarkFunc      // nil disables live marks
	MarkInterval time.Duration // minimum time between mark fetches (default 5s)
	View         ViewOptions
}

// ViewServer serves the desk snapshot over HTTP. It only ever reads desk files.
type ViewServer struct {
	V    *Viewer
	Opts ServeOptions

	mu        sync.Mutex
	marks     map[string]float64
	markAt    time.Time
	markSrc   string
	markErr   string
	fetching  bool
	lastTry   time.Time
	wantMarks bool
}

// NewViewServer builds the handler for cfg.
func NewViewServer(c *Config, o ServeOptions) *ViewServer {
	if o.MarkInterval <= 0 {
		o.MarkInterval = 5 * time.Second
	}
	return &ViewServer{V: NewViewer(c, o.View), Opts: o}
}

func (s *ViewServer) markInfo() (map[string]float64, MarkInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mi := MarkInfo{Enabled: s.Opts.Marks != nil, Source: s.markSrc, Error: s.markErr}
	if !s.markAt.IsZero() {
		mi.At = s.markAt.UTC().Format(time.RFC3339)
		mi.AgeSec = int64(time.Since(s.markAt).Seconds())
	}
	return s.marks, mi
}

// refreshMarks starts a background fetch when marks are stale; it never blocks a request.
func (s *ViewServer) refreshMarks() {
	if s.Opts.Marks == nil {
		return
	}
	s.mu.Lock()
	if !s.wantMarks || s.fetching || time.Since(s.lastTry) < s.Opts.MarkInterval {
		s.mu.Unlock()
		return
	}
	s.fetching, s.lastTry = true, time.Now()
	s.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		m, src, err := s.Opts.Marks(ctx)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.fetching = false
		if err != nil {
			s.markErr = err.Error()
			return
		}
		s.marks, s.markAt, s.markSrc, s.markErr = m, time.Now(), src, ""
	}()
}

// Snapshot returns the current view, marking open positions to the latest public prices.
func (s *ViewServer) Snapshot() (*Snapshot, error) {
	marks, mi := s.markInfo()
	if !mi.Enabled || mi.At == "" || mi.AgeSec > 300 {
		marks = nil
	}
	snap, err := s.V.Snapshot(marks, mi)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.wantMarks = len(snap.Positions) > 0
	s.mu.Unlock()
	s.refreshMarks()
	return snap, nil
}

// Handler returns the HTTP routes. Every route is GET/HEAD only.
func (s *ViewServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/grokdesk/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "desk": s.V.C.Name, "paper_only": true, "read_only": true})
	})
	mux.HandleFunc("/api/grokdesk/snapshot", func(w http.ResponseWriter, r *http.Request) {
		snap, err := s.Snapshot()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, snap)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})
	if s.Opts.StaticDir != "" {
		mux.Handle("/", spaHandler(s.Opts.StaticDir))
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte("grokdesk read-only API: GET /api/grokdesk/snapshot (start with --static client/dist for the UI)\n"))
		})
	}
	return readOnly(mux)
}

func readOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "read-only: only GET is allowed"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// spaHandler serves the built client; unknown paths get index.html and "/" goes to the desk page.
func spaHandler(dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/grokdesk", http.StatusFound)
			return
		}
		p := filepath.Join(dir, filepath.FromSlash(path.Clean("/"+r.URL.Path)))
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			if strings.HasPrefix(r.URL.Path, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			fs.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, filepath.Join(dir, "index.html"))
	})
}
