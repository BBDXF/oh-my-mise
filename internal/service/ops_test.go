package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/githubrepo"
)

func TestUninstallCommands(t *testing.T) {
	cases := []struct {
		name       string
		specs      []string
		keepConfig bool
		local      bool
		want       [][]string
	}{
		{
			name:  "global removes config and prunes unused install",
			specs: []string{"ripgrep"},
			want:  [][]string{{"unuse", "-g", "ripgrep"}, {"prune", "--yes", "ripgrep"}},
		},
		{
			name:  "local edits project config",
			specs: []string{"ripgrep"},
			local: true,
			want:  [][]string{{"unuse", "ripgrep"}, {"prune", "--yes", "ripgrep"}},
		},
		{
			name:       "keep config only uninstalls",
			specs:      []string{"ripgrep"},
			keepConfig: true,
			want:       [][]string{{"uninstall", "ripgrep"}},
		},
	}
	for _, c := range cases {
		if got := UninstallCommands(c.specs, c.keepConfig, c.local); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

// disabledConfig turns every package index off so Candidates() reaches the GitHub fallback.
func disabledConfig(t *testing.T) config.Config {
	t.Setenv("OMM_HOME", t.TempDir())
	for _, k := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(k, "")
	}
	cfg := config.Default()
	cfg.Scoop.Enabled = false
	cfg.Brew.Enabled = false
	cfg.Aqua.Enabled = false
	cfg.Conda.Enabled = false
	cfg.System.Enabled = false
	return cfg
}

func TestCandidatesGitHubLastResort(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"total_count":1,"items":[{"full_name":"freelensapp/freelens",
			"description":"An open source Kubernetes IDE","stargazers_count":3200,"archived":false}]}`)
	}))
	defer s.Close()
	old := githubrepo.BaseURL
	githubrepo.BaseURL = s.URL
	defer func() { githubrepo.BaseURL = old }()

	cfg := disabledConfig(t)
	cands, err := Candidates(context.Background(), cfg, "freelens", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) == 0 || cands[0].Spec != "github:freelensapp/freelens" {
		t.Fatalf("expected github candidate, got %+v", cands)
	}
	cd := cands[0]
	if cd.Backend != "github" || !cd.Supported || cd.Confidence != 80 {
		t.Fatalf("exact name match should be preferred: %+v", cd)
	}
}

func TestCandidatesGitHubFallbackLowerConfidenceOnPartialMatch(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"total_count":1,"items":[{"full_name":"freelensapp/freelens","archived":false}]}`)
	}))
	defer s.Close()
	old := githubrepo.BaseURL
	githubrepo.BaseURL = s.URL
	defer func() { githubrepo.BaseURL = old }()

	cfg := disabledConfig(t)
	cands, err := Candidates(context.Background(), cfg, "kube-lens", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) == 0 || cands[0].Confidence != 60 {
		t.Fatalf("partial name match should be 60: %+v", cands)
	}
}
