package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/BBDXF/oh-my-mise/internal/cache"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/internal/service"
)

func (s *Server) routesManage(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/info", s.info)
	mux.HandleFunc("GET /api/outdated", s.outdated)
	mux.HandleFunc("GET /api/versions", s.versions)
	mux.HandleFunc("POST /api/upgrade", s.upgrade)
	mux.HandleFunc("GET /api/buckets", s.buckets)
	mux.HandleFunc("POST /api/buckets", s.bucketAction)
	mux.HandleFunc("POST /api/cache/clean", s.cacheClean)
	mux.HandleFunc("POST /api/setup", s.setup)
}

func (s *Server) info(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.cfg(w)
	if !ok {
		return
	}
	name := r.URL.Query().Get("name")
	if err := service.ValidSpec(name); err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, 200, service.Info(r.Context(), cfg, name, r.URL.Query().Get("check") == "1", nil))
}

func (s *Server) outdated(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.cfg(w)
	if !ok {
		return
	}
	o, err := service.ListOutdated(r.Context(), cfg)
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, o)
}

func (s *Server) upgrade(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Specs []string `json:"specs"` // empty = everything outdated
	}
	_ = readJSON(r, &req)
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
	args := append([]string{"upgrade"}, req.Specs...)
	title := "upgrade " + strings.Join(req.Specs, " ")
	if len(req.Specs) == 0 {
		title = "upgrade all"
	}
	job := s.Jobs.Submit("upgrade", title, func(ctx context.Context, w *logWriter) error {
		fmt.Fprintf(w, "$ mise %s\n", strings.Join(args, " "))
		return service.RunMise(ctx, cfg, w, args...)
	})
	writeJSON(w, 202, s.Jobs.Snapshot(job))
}

func (s *Server) buckets(w http.ResponseWriter, _ *http.Request) {
	cfg, ok := s.cfg(w)
	if !ok {
		return
	}
	writeJSON(w, 200, map[string]any{"enabled": service.Buckets(cfg), "available": service.KnownBucketsAvailable(cfg)})
}

func (s *Server) bucketAction(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"` // add | rm
		Name   string `json:"name"`
		Repo   string `json:"repo"` // owner/repo for a custom bucket; empty for a known one
	}
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, err)
		return
	}
	cfg, ok := s.cfg(w)
	if !ok {
		return
	}
	switch req.Action {
	case "add":
		var repo []string
		if req.Repo != "" {
			repo = []string{req.Repo}
		}
		if err := service.AddBucket(&cfg, req.Name, repo); err != nil {
			fail(w, 400, err)
			return
		}
		if err := cfg.Save(); err != nil {
			fail(w, 500, err)
			return
		}
		job := s.Jobs.Submit("bucket", "add bucket "+req.Name, func(ctx context.Context, w *logWriter) error {
			return refresh.Run(ctx, cfg, []string{"scoop"}, true, func(f string, a ...any) { fmt.Fprintf(w, f+"\n", a...) })
		})
		writeJSON(w, 202, s.Jobs.Snapshot(job))
	case "rm":
		if !service.RemoveBucket(&cfg, req.Name) {
			fail(w, 404, fmt.Errorf("bucket %q is not enabled", req.Name))
			return
		}
		if err := cfg.Save(); err != nil {
			fail(w, 500, err)
			return
		}
		if err := service.DropBucketCache(cfg, req.Name); err != nil {
			fail(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	default:
		fail(w, 400, fmt.Errorf("action must be add or rm"))
	}
}

func (s *Server) cacheClean(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Items []string `json:"items"`
	}
	_ = readJSON(r, &req)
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
	if err := service.CleanCaches(req.Items...); err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// setup = `omm setup`: portable mise, scoop plugin link, caches. Needed on a fresh install before anything else works.
func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Force bool `json:"force"`
	}
	_ = readJSON(r, &req)
	cfg, ok := s.cfg(w)
	if !ok {
		return
	}
	job := s.Jobs.Submit("setup", "setup", func(ctx context.Context, w *logWriter) error {
		return service.Setup(ctx, cfg, req.Force, w)
	})
	writeJSON(w, 202, s.Jobs.Snapshot(job))
}

func (s *Server) versions(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.cfg(w)
	if !ok {
		return
	}
	vs, err := service.Versions(r.Context(), cfg, r.URL.Query().Get("name"))
	if err != nil {
		fail(w, 404, err)
		return
	}
	writeJSON(w, 200, vs)
}
