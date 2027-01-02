package netx

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BBDXF/oh-my-mise/internal/config"
)

func clearProxyEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "all_proxy", "no_proxy"} {
		t.Setenv(k, "")
	}
}

func withSeedMirrors(t *testing.T, mirrors ...string) {
	t.Helper()
	old := seedMirrors
	seedMirrors = mirrors
	t.Cleanup(func() { seedMirrors = old })
}

func githubLikeNet() config.Net {
	cfg := config.Default().Net
	// Use an unreachable loopback source so direct fallback fails instantly in tests while still
	// matching Rewrite and therefore exercising the mirror chain.
	cfg.MirrorSource = "http://127.0.0.1:1/mirrors.json"
	cfg.Rewrite = append(cfg.Rewrite, "http://127.0.0.1:1/")
	cfg.MirrorManual = nil
	return cfg
}

func TestCandidatesBootstrapFromSeedMirror(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	clearProxyEnv(t)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/mirrors.json") {
			io.WriteString(w, `{"nodes":[
			 {"id":"seed-list","url":"https://seed-list.example","url_template":"{node_url}/{github_url}","capabilities":["release"]}]}`)
			return
		}
		http.Error(w, "unexpected", http.StatusNotFound)
	}))
	defer fake.Close()
	withSeedMirrors(t, fake.URL)

	cfg := githubLikeNet()
	c, err := Candidates(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(c) != 1 || c[0].URL != "https://seed-list.example" || c[0].Source != "list" {
		t.Fatalf("candidates = %+v", c)
	}
}

func TestCandidatesFallBackToSeedsWhenListUnreachable(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	clearProxyEnv(t)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unreachable", http.StatusInternalServerError)
	}))
	defer fake.Close()
	withSeedMirrors(t, fake.URL)

	c, err := Candidates(context.Background(), githubLikeNet())
	if err != nil {
		t.Fatal(err)
	}
	if len(c) != 1 || c[0].URL != fake.URL || c[0].Source != "seed" {
		t.Fatalf("fallback candidates = %+v", c)
	}
}

func TestFetchHostsGitHubSourceViaSeedMirror(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	clearProxyEnv(t)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/hosts.json") {
			io.WriteString(w, `[["1.2.3.4","github.com"],["5.6.7.8","raw.githubusercontent.com"]]`)
			return
		}
		http.Error(w, "unexpected", http.StatusNotFound)
	}))
	defer fake.Close()
	withSeedMirrors(t, fake.URL)

	cfg := githubLikeNet()
	cfg.HostsSource = "http://127.0.0.1:1/hosts.json"
	h, err := FetchHosts(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(h["github.com"]) != 1 || h["github.com"][0] != "1.2.3.4" {
		t.Fatalf("hosts = %+v", h)
	}
	if len(LoadHosts()["raw.githubusercontent.com"]) != 1 {
		t.Fatalf("hosts were not cached: %+v", LoadHosts())
	}
}

func TestFetchSourceJSONOptsMirrorConsensusAndTokenStripped(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	clearProxyEnv(t)
	var calls int
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "" {
			t.Errorf("mirror received Authorization header: %q", r.Header.Get("Authorization"))
		}
		io.WriteString(w, `{"tag_name":"v1.2.3","assets":[]}`)
	})
	m1 := httptest.NewServer(handler)
	defer m1.Close()
	m2 := httptest.NewServer(handler)
	defer m2.Close()
	withSeedMirrors(t, m1.URL, m2.URL)

	cfg := githubLikeNet()
	cfg.MirrorSource = "http://127.0.0.1:1/mirrors.json"
	var out struct {
		Tag string `json:"tag_name"`
	}
	via, err := FetchSourceJSONOpts(context.Background(), cfg, cfg.MirrorSource,
		SourceOptions{Header: http.Header{"Authorization": {"Bearer secret"}}, VerifyMirror: true}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if out.Tag != "v1.2.3" || !strings.HasPrefix(via, "mirror:") || calls != 2 {
		t.Fatalf("tag=%q via=%q calls=%d", out.Tag, via, calls)
	}
}

func TestFetchSourceJSONSingleMirrorAllowedByDefault(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	clearProxyEnv(t)
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"tag_name":"v1.2.3"}`)
	}))
	defer good.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unreachable", http.StatusInternalServerError)
	}))
	defer bad.Close()
	withSeedMirrors(t, good.URL, bad.URL)

	cfg := githubLikeNet()
	cfg.MirrorSource = "http://127.0.0.1:1/mirrors.json"
	var out struct {
		Tag string `json:"tag_name"`
	}
	if _, err := FetchSourceJSONOpts(context.Background(), cfg, cfg.MirrorSource, SourceOptions{}, &out); err != nil {
		t.Fatal(err)
	}
	if out.Tag != "v1.2.3" {
		t.Fatalf("tag = %q", out.Tag)
	}
}

func TestFetchSourceJSONOptsMirrorMismatchRejected(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	clearProxyEnv(t)
	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"tag_name":"v1.2.3"}`)
	}))
	defer m1.Close()
	m2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"tag_name":"v9.9.9"}`)
	}))
	defer m2.Close()
	withSeedMirrors(t, m1.URL, m2.URL)

	cfg := githubLikeNet()
	cfg.MirrorSource = "http://127.0.0.1:1/mirrors.json"
	var out map[string]any
	_, err := FetchSourceJSONOpts(context.Background(), cfg, cfg.MirrorSource, SourceOptions{VerifyMirror: true}, &out)
	if err == nil || !strings.Contains(err.Error(), "different metadata") {
		t.Fatalf("expected mismatch error, got %v", err)
	}
}

func TestFetchSourceJSONOptsRequiresTwoMirrorsWhenTrustedFails(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	clearProxyEnv(t)
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"tag_name":"v1.2.3"}`)
	}))
	defer good.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unreachable", http.StatusInternalServerError)
	}))
	defer bad.Close()
	withSeedMirrors(t, good.URL, bad.URL)

	cfg := githubLikeNet()
	cfg.MirrorSource = "http://127.0.0.1:1/mirrors.json"
	var out map[string]any
	_, err := FetchSourceJSONOpts(context.Background(), cfg, cfg.MirrorSource, SourceOptions{VerifyMirror: true}, &out)
	if err == nil || !strings.Contains(err.Error(), "only one mirror") {
		t.Fatalf("expected single-mirror error, got %v", err)
	}
}

func TestDownloadSourceFileFallback(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	clearProxyEnv(t)
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "mirror broken", http.StatusBadGateway)
	}))
	defer bad.Close()
	const payload = "archive-bytes"
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("mirror received Authorization header: %q", r.Header.Get("Authorization"))
		}
		io.WriteString(w, payload)
	}))
	defer good.Close()
	withSeedMirrors(t, bad.URL, good.URL)

	cfg := githubLikeNet()
	dst := filepath.Join(t.TempDir(), "asset.bin")
	via, err := DownloadSourceFile(context.Background(), cfg, "http://127.0.0.1:1/asset.bin",
		http.Header{"Authorization": {"Bearer secret"}}, dst)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != payload || !strings.Contains(via, good.URL) {
		t.Fatalf("body=%q via=%q", b, via)
	}
}

func cacheHosts(t *testing.T, h Hosts) {
	t.Helper()
	b, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(hostsCache()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hostsCache(), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFetchSourceJSONHostsRoute(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	clearProxyEnv(t)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"ok":true}`)
	}))
	defer target.Close()
	src := target.URL + "/source.json"
	u, err := url.Parse(target.URL)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default().Net
	cfg.MirrorManual = []string{"http://127.0.0.1:1"} // would fail if attempted
	withSeedMirrors(t, "http://127.0.0.1:1")
	cacheHosts(t, Hosts{u.Hostname(): {"127.0.0.1"}})

	var out map[string]bool
	via, err := FetchSourceJSON(context.Background(), cfg, src, &out)
	if err != nil {
		t.Fatal(err)
	}
	if via != "hosts" || !out["ok"] {
		t.Fatalf("via=%q out=%v", via, out)
	}
}
