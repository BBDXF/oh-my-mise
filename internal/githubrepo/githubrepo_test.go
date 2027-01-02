package githubrepo

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BBDXF/oh-my-mise/internal/config"
)

func clearProxyEnv(t *testing.T) {
	for _, k := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy", "NO_PROXY", "no_proxy"} {
		t.Setenv(k, "")
	}
}

func netConfig() config.Net {
	return config.Default().Net
}

func withServer(t *testing.T, h http.Handler) (url string, restore func()) {
	t.Setenv("OMM_HOME", t.TempDir())
	clearProxyEnv(t)
	s := httptest.NewServer(h)
	old := BaseURL
	BaseURL = s.URL
	return s.URL, func() { s.Close(); BaseURL = old }
}

func TestSearch(t *testing.T) {
	_, restore := withServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/repositories" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if q := r.URL.Query().Get("q"); q != "freelens" {
			t.Errorf("q = %q", q)
		}
		io.WriteString(w, `{"total_count":1,"items":[
			{"full_name":"freelensapp/freelens","description":"An open source Kubernetes IDE",
			 "stargazers_count":3200,"archived":false,"html_url":"https://github.com/freelensapp/freelens"}
		]}`)
	}))
	defer restore()

	repos, err := Search(context.Background(), netConfig(), "freelens", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 1 || repos[0].FullName != "freelensapp/freelens" || repos[0].Name() != "freelens" {
		t.Fatalf("repos = %+v", repos)
	}
}

func TestSearchExcludesNothingHereItSkipsArchivedOnlyInCallers(t *testing.T) {
	_, restore := withServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"total_count":2,"items":[
			{"full_name":"a/active","archived":false},
			{"full_name":"b/old","archived":true}
		]}`)
	}))
	defer restore()

	repos, err := Search(context.Background(), netConfig(), "anything", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 2 {
		t.Fatalf("Search must return the raw list (archived filtering is the caller's job): %+v", repos)
	}
}

func TestSearchRateLimitHint(t *testing.T) {
	_, restore := withServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, `{"message":"API rate limit exceeded for 1.2.3.4"}`)
	}))
	defer restore()

	_, err := Search(context.Background(), netConfig(), "freelens", 5)
	if err == nil || !strings.Contains(err.Error(), "rate-limited") || !strings.Contains(err.Error(), "GITHUB_TOKEN") {
		t.Fatalf("want rate-limit hint, got %v", err)
	}
}

func TestSearchSendsToken(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "ghp_secret")
	_, restore := withServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ghp_secret" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		io.WriteString(w, `{"total_count":0,"items":[]}`)
	}))
	defer restore()

	if _, err := Search(context.Background(), netConfig(), "freelens", 5); err != nil {
		t.Fatal(err)
	}
}

func TestShouldSearch(t *testing.T) {
	cases := []struct {
		local, threshold int
		force            bool
		want             bool
	}{
		{0, 10, false, true},   // few results -> include
		{9, 10, false, true},   // below threshold -> include
		{10, 10, false, false}, // at threshold -> exclude
		{20, 10, false, false},
		{0, 0, false, true},  // 0 = always
		{99, 0, false, true}, // 0 = always
		{99, 10, true, true}, // force wins
	}
	for _, c := range cases {
		if got := ShouldSearch(c.local, c.threshold, c.force); got != c.want {
			t.Errorf("ShouldSearch(%d,%d,%v) = %v, want %v", c.local, c.threshold, c.force, got, c.want)
		}
	}
}
