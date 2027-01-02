// Package server is the daemon's HTTP surface: a JSON API over internal/service (the same core the CLI
// uses), long-running jobs with streamed logs, and the embedded Web GUI. It listens on loopback only
// and every /api call needs the token published in daemon.json (see auth.go).
package server

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/cache"
	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/mise"
	"github.com/BBDXF/oh-my-mise/internal/netx"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/internal/search"
	"github.com/BBDXF/oh-my-mise/internal/service"
	toml "github.com/pelletier/go-toml/v2"
)

//go:embed web
var webFS embed.FS

// Usage returns the usage guide (the same Markdown the Web GUI shows under 使用说明; `omm usage` prints it).
func Usage() string {
	b, _ := webFS.ReadFile("web/usage.md")
	return string(b)
}

type Server struct {
	Token   string
	Addr    string // host:port the server is reachable at (Host-header check)
	Version string
	Jobs    *Jobs
	// OnConfigChange is called after the config file was rewritten through the API (proxy reconcile etc.).
	OnConfigChange func()
	// Shutdown stops the whole daemon (set by daemon.Run); lets `omm daemon stop` work the same on every OS.
	Shutdown func()
}

func New(ctx context.Context, addr, token, version string) *Server {
	return &Server{Token: token, Addr: addr, Version: version, Jobs: NewJobs(ctx)}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, map[string]any{"ok": true}) })
	mux.HandleFunc("GET /api/status", s.status)
	mux.HandleFunc("GET /api/search", s.search)
	mux.HandleFunc("GET /api/candidates", s.candidates)
	mux.HandleFunc("GET /api/tools", s.tools)
	mux.HandleFunc("POST /api/install", s.install)
	mux.HandleFunc("POST /api/uninstall", s.uninstall)
	mux.HandleFunc("POST /api/update", s.update)
	mux.HandleFunc("POST /api/net/{action}", s.netAction)
	mux.HandleFunc("POST /api/reconcile", s.reconcile)
	mux.HandleFunc("GET /api/config", s.getConfig)
	mux.HandleFunc("PUT /api/config", s.putConfig)
	mux.HandleFunc("POST /api/shutdown", s.shutdown)
	mux.HandleFunc("GET /api/jobs", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, s.Jobs.All()) })
	mux.HandleFunc("GET /api/jobs/{id}", s.job)
	mux.HandleFunc("GET /api/jobs/{id}/events", s.jobEvents)
	s.routesManage(mux)
	web, _ := fs.Sub(webFS, "web")
	mux.Handle("/", http.FileServerFS(web))
	return s.guard(mux)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	return dec.Decode(v)
}

func (s *Server) cfg(w http.ResponseWriter) (config.Config, bool) {
	c, err := config.Load()
	if err != nil {
		fail(w, 500, err)
		return c, false
	}
	return c, true
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.cfg(w)
	if !ok {
		return
	}
	enabled := map[string]bool{}
	for _, n := range refresh.Enabled(cfg) {
		enabled[n] = true
	}
	ttl := cfg.CacheTTL()
	type row struct {
		Item    string `json:"item"`
		Enabled bool   `json:"enabled"`
		State   string `json:"state"`
		Updated string `json:"updated,omitempty"`
		Size    int64  `json:"size"`
	}
	var caches []row
	for _, e := range cache.Status() {
		x := row{Item: e.Name, Enabled: enabled[e.Name], State: "missing", Size: e.Size}
		if e.Present {
			x.State = "fresh"
			t := ttl
			if e.Name == "tools" {
				t = 0
			}
			if cache.Stale(e.Name, t) {
				x.State = "stale"
			}
			if !e.Updated.IsZero() {
				x.Updated = e.Updated.Format(time.RFC3339)
			}
		}
		caches = append(caches, x)
	}
	_, miseErr := mise.Find(cfg)
	cwd, _ := os.Getwd()
	writeJSON(w, 200, map[string]any{
		"mise_ready": miseErr == nil,
		"version":    s.Version, "home": config.Home(), "cwd": cwd, "config_path": config.Path(), "ttl": cfg.Cache.TTL,
		"caches": caches,
		"net":    netStatus(cfg),
		"scoop":  map[string]any{"enabled": cfg.Scoop.Enabled, "hooks": cfg.Scoop.Hooks, "buckets": cfg.Scoop.Buckets},
	})
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.cfg(w)
	if !ok {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		fail(w, 400, fmt.Errorf("q is required"))
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	rows := search.Run(r.Context(), cfg, q, search.Options{Limit: limit, Latest: r.URL.Query().Get("latest") == "1"}, nil)
	if src := r.URL.Query().Get("source"); src != "" {
		keep := map[string]bool{}
		for _, x := range strings.Split(src, ",") {
			keep[x] = true
		}
		var f []search.Row
		for _, x := range rows {
			if keep[x.Source] {
				f = append(f, x)
			}
		}
		rows = f
	}
	if rows == nil {
		rows = []search.Row{}
	}
	writeJSON(w, 200, rows)
}

func (s *Server) candidates(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.cfg(w)
	if !ok {
		return
	}
	name := r.URL.Query().Get("name")
	if err := service.ValidSpec(name); err != nil {
		fail(w, 400, err)
		return
	}
	c, err := service.Candidates(r.Context(), cfg, name, r.URL.Query().Get("check") == "1", nil)
	if err != nil {
		fail(w, 404, err)
		return
	}
	writeJSON(w, 200, c)
}

func (s *Server) tools(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.cfg(w)
	if !ok {
		return
	}
	t, err := service.ListTools(r.Context(), cfg, r.URL.Query().Get("installed") == "1")
	if err != nil {
		fail(w, 500, err)
		return
	}
	if t == nil {
		t = []service.Tool{}
	}
	writeJSON(w, 200, t)
}

type installReq struct {
	Name    string `json:"name"`    // what the user searched for (candidates are re-derived from it)
	Spec    string `json:"spec"`    // the candidate the user picked
	Version string `json:"version"` // optional pin
	Local   bool   `json:"local"`
	Dir     string `json:"dir"` // project directory for local installs (empty = daemon cwd)
}

// projectDir validates an optional project directory for local operations and expands a leading ~.
func projectDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", nil
	}
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if dir == "~" {
			dir = home
		} else {
			dir = filepath.Join(home, dir[2:])
		}
	}
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("project directory must be an absolute path: %s", dir)
	}
	st, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("project directory: %w", err)
	}
	if !st.IsDir() {
		return "", fmt.Errorf("project directory is not a directory: %s", dir)
	}
	return filepath.Clean(dir), nil
}

// install runs `mise use` only for a spec that is a supported candidate of name, or an explicit backend spec
// ("github:o/r"). The Web UI therefore cannot install something the user was not shown.
func (s *Server) install(w http.ResponseWriter, r *http.Request) {
	var req installReq
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, err)
		return
	}
	cfg, ok := s.cfg(w)
	if !ok {
		return
	}
	if err := service.ValidSpec(req.Spec); err != nil {
		fail(w, 400, err)
		return
	}
	if req.Version != "" {
		if err := service.ValidSpec(req.Version); err != nil {
			fail(w, 400, err)
			return
		}
	}
	if !strings.Contains(req.Spec, ":") || req.Name != "" {
		cands, err := service.Candidates(r.Context(), cfg, req.Name, false, nil)
		if err != nil {
			fail(w, 404, err)
			return
		}
		found := false
		for _, c := range cands {
			if c.Supported && c.Spec == req.Spec {
				found = true
			}
		}
		if !found {
			fail(w, 400, fmt.Errorf("%q is not a supported candidate for %q", req.Spec, req.Name))
			return
		}
	}
	var dir string
	if req.Local {
		var err error
		dir, err = projectDir(req.Dir)
		if err != nil {
			fail(w, 400, err)
			return
		}
	}
	args := service.UseArgs(req.Spec, req.Version, req.Local)
	job := s.Jobs.Submit("install", "install "+req.Spec, func(ctx context.Context, w *logWriter) error {
		if dir != "" {
			fmt.Fprintf(w, "$ cd %s && mise %s\n", dir, strings.Join(args, " "))
		} else {
			fmt.Fprintf(w, "$ mise %s\n", strings.Join(args, " "))
		}
		return service.RunMiseDir(ctx, cfg, w, dir, args...)
	})
	writeJSON(w, 202, s.Jobs.Snapshot(job))
}

func (s *Server) uninstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Specs      []string `json:"specs"`
		KeepConfig bool     `json:"keep_config"`
		Local      bool     `json:"local"`
		Dir        string   `json:"dir"` // project directory for local removals (empty = daemon cwd)
	}
	if err := readJSON(r, &req); err != nil || len(req.Specs) == 0 {
		fail(w, 400, fmt.Errorf("specs required"))
		return
	}
	for _, sp := range req.Specs {
		if err := service.ValidSpec(sp); err != nil {
			fail(w, 400, err)
			return
		}
	}
	cfg, ok := s.cfg(w)
	if !ok {
		return
	}
	var dir string
	if req.Local && !req.KeepConfig {
		var err error
		dir, err = projectDir(req.Dir)
		if err != nil {
			fail(w, 400, err)
			return
		}
	}
	cmds := service.UninstallCommands(req.Specs, req.KeepConfig, req.Local)
	job := s.Jobs.Submit("uninstall", "uninstall "+strings.Join(req.Specs, " "), func(ctx context.Context, w *logWriter) error {
		for _, args := range cmds {
			if dir != "" {
				fmt.Fprintf(w, "$ cd %s && mise %s\n", dir, strings.Join(args, " "))
			} else {
				fmt.Fprintf(w, "$ mise %s\n", strings.Join(args, " "))
			}
			if err := service.RunMiseDir(ctx, cfg, w, dir, args...); err != nil {
				return err
			}
		}
		return nil
	})
	writeJSON(w, 202, s.Jobs.Snapshot(job))
}

func (s *Server) update(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Items []string `json:"items"`
	}
	_ = readJSON(r, &req)
	cfg, ok := s.cfg(w)
	if !ok {
		return
	}
	known := map[string]bool{}
	for _, n := range cache.Names() {
		known[n] = true
	}
	for _, it := range req.Items {
		if !known[it] {
			fail(w, 400, fmt.Errorf("unknown cache item %q", it))
			return
		}
	}
	job := s.Jobs.Submit("update", "refresh caches", func(ctx context.Context, w *logWriter) error {
		err := refresh.Run(ctx, cfg, req.Items, true, func(f string, a ...any) { fmt.Fprintf(w, f+"\n", a...) })
		if s.OnConfigChange != nil {
			s.OnConfigChange()
		}
		return err
	})
	writeJSON(w, 202, s.Jobs.Snapshot(job))
}

// reconcile asks the daemon to re-read config and re-apply the network plan (used by CLI commands
// that change config on disk while a daemon is running).
func (s *Server) reconcile(w http.ResponseWriter, _ *http.Request) {
	if s.OnConfigChange != nil {
		s.OnConfigChange()
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) netAction(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.cfg(w)
	if !ok {
		return
	}
	var req struct {
		What string `json:"what"` // mirrors | hosts (enable/disable)
	}
	_ = readJSON(r, &req)
	action := r.PathValue("action")
	switch action {
	case "probe", "enable", "disable":
	default:
		fail(w, 404, fmt.Errorf("unknown action"))
		return
	}
	if action != "probe" {
		on := action == "enable"
		switch req.What {
		case "mirrors":
			cfg.Net.Mirrors = on
		case "hosts":
			cfg.Net.HostsIP = on
		default:
			fail(w, 400, fmt.Errorf("what must be mirrors or hosts"))
			return
		}
		if err := cfg.Save(); err != nil {
			fail(w, 500, err)
			return
		}
		if s.OnConfigChange != nil {
			s.OnConfigChange()
		}
	}
	job := s.Jobs.Submit("net", "net "+action, func(ctx context.Context, w *logWriter) error {
		var err error
		if action == "probe" {
			if _, err = netx.Probe(ctx, cfg.Net); err != nil {
				return err
			}
		}
		err = service.ApplyMirrors(ctx, cfg, action == "probe", w)
		if s.OnConfigChange != nil {
			s.OnConfigChange()
		}
		return err
	})
	writeJSON(w, 202, s.Jobs.Snapshot(job))
}

func (s *Server) getConfig(w http.ResponseWriter, _ *http.Request) {
	b, err := os.ReadFile(config.Path())
	text := string(b)
	if err != nil {
		text = config.Template
	}
	writeJSON(w, 200, map[string]string{"path": config.Path(), "text": text})
}

func (s *Server) putConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, err)
		return
	}
	c := config.Default()
	dec := toml.NewDecoder(strings.NewReader(req.Text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		fail(w, 400, fmt.Errorf("invalid config: %w", err))
		return
	}
	if err := os.WriteFile(config.Path(), []byte(req.Text), 0o644); err != nil {
		fail(w, 500, err)
		return
	}
	if s.OnConfigChange != nil {
		s.OnConfigChange()
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) job(w http.ResponseWriter, r *http.Request) {
	j := s.Jobs.Get(r.PathValue("id"))
	if j == nil {
		fail(w, 404, fmt.Errorf("no such job"))
		return
	}
	off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	b, done := j.log.readFrom(off)
	writeJSON(w, 200, map[string]any{"job": s.Jobs.Snapshot(j), "log": string(b), "next": off + len(b), "done": done})
}

// jobEvents streams the log as Server-Sent Events: `data:` lines are log text (JSON-encoded), `event: end` closes.
func (s *Server) jobEvents(w http.ResponseWriter, r *http.Request) {
	j := s.Jobs.Get(r.PathValue("id"))
	if j == nil {
		fail(w, 404, fmt.Errorf("no such job"))
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		fail(w, 500, fmt.Errorf("streaming unsupported"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch, unsub := j.log.subscribe()
	defer unsub()
	off := 0
	for {
		b, done := j.log.readFrom(off)
		if len(b) > 0 {
			enc, _ := json.Marshal(string(b))
			fmt.Fprintf(w, "data: %s\n\n", enc)
			off += len(b)
		}
		if done && len(b) == 0 {
			snap, _ := json.Marshal(s.Jobs.Snapshot(j))
			fmt.Fprintf(w, "event: end\ndata: %s\n\n", snap)
			fl.Flush()
			return
		}
		fl.Flush()
		if done {
			continue // flush the final `end` event now instead of waiting for a wake-up
		}
		select {
		case <-ch:
		case <-r.Context().Done():
			return
		case <-time.After(15 * time.Second):
			fmt.Fprint(w, ": keepalive\n\n")
		}
	}
}

func (s *Server) shutdown(w http.ResponseWriter, _ *http.Request) {
	if s.Shutdown == nil {
		fail(w, 501, fmt.Errorf("shutdown not available"))
		return
	}
	writeJSON(w, 202, map[string]bool{"ok": true})
	go func() { time.Sleep(200 * time.Millisecond); s.Shutdown() }()
}
