package search

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/githubrepo"
)

func TestRunFallsBackToGithubWhenNothingLocal(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	for _, k := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(k, "")
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"total_count":1,"items":[{"full_name":"freelensapp/freelens",
			"description":"An open source Kubernetes IDE","stargazers_count":3200,"archived":false}]}`)
	}))
	defer s.Close()
	old := githubrepo.BaseURL
	githubrepo.BaseURL = s.URL
	defer func() { githubrepo.BaseURL = old }()

	cfg := config.Default()
	cfg.Scoop.Enabled = false
	cfg.Brew.Enabled = false
	cfg.Aqua.Enabled = false
	cfg.Conda.Enabled = false
	cfg.System.Enabled = false

	rows := Run(context.Background(), cfg, "freelens", Options{}, nil)
	found := false
	for _, r := range rows {
		if r.Source == "github" && r.Name == "freelensapp/freelens" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected github fallback row, got %+v", rows)
	}
}

func TestRunForcesGithubWithOption(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	for _, k := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(k, "")
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"total_count":1,"items":[{"full_name":"owner/something","archived":false}]}`)
	}))
	defer s.Close()
	old := githubrepo.BaseURL
	githubrepo.BaseURL = s.URL
	defer func() { githubrepo.BaseURL = old }()

	cfg := config.Default()
	cfg.Scoop.Enabled = false
	cfg.Brew.Enabled = false
	cfg.Aqua.Enabled = false
	cfg.Conda.Enabled = false
	cfg.System.Enabled = false

	rows := Run(context.Background(), cfg, "name-no-matter", Options{GitHub: true}, nil)
	found := false
	for _, r := range rows {
		if r.Source == "github" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected github row with GitHub option, got %+v", rows)
	}
}
