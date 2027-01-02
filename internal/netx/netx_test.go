package netx

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/config"
)

// fakeMirror emulates a prefix proxy: GET /<original url>.
func fakeMirror(t *testing.T, rawOK, releaseOK bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "raw.githubusercontent.com") && rawOK:
			io.WriteString(w, "Hello World!\n")
		case strings.Contains(r.URL.Path, "releases/download") && releaseOK:
			w.WriteHeader(206)
			w.Write([]byte{0x1f, 0x8b, 8, 0})
		default:
			io.WriteString(w, "<html>landing page</html>")
		}
	}))
}

func TestProbeOne(t *testing.T) {
	good := fakeMirror(t, true, true)
	defer good.Close()
	m := ProbeOne(context.Background(), Mirror{URL: good.URL}, 3*time.Second)
	if !m.OK || !m.Verified || !m.ReleaseOK {
		t.Fatalf("good mirror rejected: %+v", m)
	}
	landing := fakeMirror(t, false, false)
	defer landing.Close()
	m = ProbeOne(context.Background(), Mirror{URL: landing.URL}, 3*time.Second)
	if m.OK || m.Err == "" {
		t.Fatalf("landing page accepted: %+v", m)
	}
	rawOnly := fakeMirror(t, true, false)
	defer rawOnly.Close()
	m = ProbeOne(context.Background(), Mirror{URL: rawOnly.URL}, 3*time.Second)
	if !m.OK || m.ReleaseOK {
		t.Fatalf("raw-only mirror should be ok but not release-ok: %+v", m)
	}
}

func TestProbeRankAndRender(t *testing.T) {
	good := fakeMirror(t, true, true)
	defer good.Close()
	bad := fakeMirror(t, false, false)
	defer bad.Close()
	t.Setenv("OMM_HOME", t.TempDir())
	cfg := config.Default().Net
	cfg.MirrorSource = "" // no remote list: manual only
	cfg.MirrorManual = []string{bad.URL, good.URL + "/"}
	res, err := Probe(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	best := Usable(res, 3)
	if len(best) != 1 || best[0].URL != good.URL {
		t.Fatalf("usable = %+v", best)
	}
	out := RenderMise(cfg, best)
	want := `"https://github.com/" = "` + good.URL + `/https://github.com/"`
	if !strings.Contains(out, want) || !strings.Contains(out, "[settings.url_replacements]") {
		t.Fatalf("render:\n%s", out)
	}
	if got := Rewrite(cfg, best, "https://github.com/a/b/releases/download/v1/x.zip"); got != good.URL+"/https://github.com/a/b/releases/download/v1/x.zip" {
		t.Fatalf("rewrite: %s", got)
	}
	if Rewrite(cfg, best, "https://example.com/x") != "https://example.com/x" {
		t.Fatal("non-matching URL rewritten")
	}
	// apply / remove the managed file
	cfg.Mirrors = true
	if err := ApplyMise(cfg, best); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(MiseConfFile()); err != nil {
		t.Fatal("conf not written")
	}
	cfg.Mirrors = false
	if err := ApplyMise(cfg, best); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(MiseConfFile()); err == nil {
		t.Fatal("conf not removed when disabled")
	}
}

func TestCandidatesFromList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"nodes":[
		 {"id":"a","url":"https://a.example","url_template":"{node_url}/{github_url}","capabilities":["clone","raw","release"]},
		 {"id":"b","url":"https://b.example","url_template":"{node_url}/{github_url}","capabilities":["raw"]},
		 {"id":"c","url":"https://c.example","url_template":"https://{node_url}/gh/{owner}/{repo}@{ref}/{path}","capabilities":["release"]}]}`)
	}))
	defer srv.Close()
	cfg := config.Default().Net
	cfg.MirrorSource = srv.URL
	cfg.MirrorManual = []string{"https://m.example"}
	c, err := Candidates(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(c) != 2 || c[0].Source != "manual" || c[1].ID != "a" {
		t.Fatalf("candidates = %+v", c)
	}
}

// The proxy must dial the overridden IP for a hosts entry and tunnel bytes.
func TestProxyHostsOverride(t *testing.T) {
	echo, _ := net.Listen("tcp", "127.0.0.1:0")
	defer echo.Close()
	go func() {
		for {
			c, err := echo.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()
	port := echo.Addr().(*net.TCPAddr).Port
	p := &Proxy{Hosts: Hosts{"fake.github.test": {"127.0.0.1"}}}
	px := httptest.NewServer(p)
	defer px.Close()

	c, err := net.Dial("tcp", strings.TrimPrefix(px.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	io.WriteString(c, "CONNECT fake.github.test:"+itoa(port)+" HTTP/1.1\r\nHost: x\r\n\r\n")
	buf := make([]byte, 39)
	c.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := io.ReadFull(c, buf); err != nil || !strings.Contains(string(buf), "200") {
		t.Fatalf("no 200: %q %v", buf, err)
	}
	io.WriteString(c, "ping")
	got := make([]byte, 4)
	if _, err := io.ReadFull(c, got); err != nil || string(got) != "ping" {
		t.Fatalf("echo: %q %v", got, err)
	}
}

func itoa(i int) string { return strconv.Itoa(i) }

func TestUpstreamProxyResolution(t *testing.T) {
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(k, "")
	}
	cfg := config.Default().Net
	if up, src := UpstreamProxy(cfg); up != "" || src != "" {
		t.Fatalf("no proxy: %q %q", up, src)
	}
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:7897")
	if up, src := UpstreamProxy(cfg); up != "http://127.0.0.1:7897" || src != "env:HTTPS_PROXY" {
		t.Fatalf("env proxy: %q %q", up, src)
	}
	cfg.UpstreamProxy = "http://127.0.0.1:7890"
	if up, src := UpstreamProxy(cfg); up != "http://127.0.0.1:7890" || src != "config" {
		t.Fatalf("config proxy: %q %q", up, src)
	}
	cfg.UpstreamProxy = "not a url"
	if up, src := UpstreamProxy(cfg); up != "" || src != "config-invalid" {
		t.Fatalf("invalid config proxy: %q %q", up, src)
	}
}

func TestLocalProxyEnvAndNoProxy(t *testing.T) {
	t.Setenv("NO_PROXY", "corp.internal,127.0.0.1")
	t.Setenv("no_proxy", "other.internal")
	cfg := config.Default().Net
	cfg.HostsIP = true
	cfg.ProxyListen = "0.0.0.0:7789"
	env := LocalProxyEnv(cfg)
	got := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		got[k] = v
	}
	for _, k := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy"} {
		if got[k] != "http://127.0.0.1:7789" {
			t.Fatalf("%s = %q", k, got[k])
		}
	}
	no := got["NO_PROXY"]
	for _, want := range []string{"corp.internal", "other.internal", "127.0.0.1", "localhost", "::1"} {
		if !strings.Contains(no, want) {
			t.Fatalf("NO_PROXY %q missing %q", no, want)
		}
	}
	cfg.HostsIP = false
	if len(LocalProxyEnv(cfg)) != 0 {
		t.Fatal("hosts_ip off must not inject proxy env")
	}
}

func TestRenderMiseGatewayAndApply(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	cfg := config.Default().Net
	cfg.HostsIP = true
	cfg.Mirrors = true
	cfg.ProxyListen = "127.0.0.1:7789"
	best := []Mirror{{ID: "m", URL: "https://mirror.example"}}

	out := RenderMise(cfg, best)
	want := `"https://github.com/" = "http://127.0.0.1:7789/__omm/github/https://github.com/"`
	if !strings.Contains(out, want) {
		t.Fatalf("gateway render:\n%s", out)
	}
	if strings.Contains(out, "mirror.example") {
		t.Fatalf("gateway render should not bake a mirror directly:\n%s", out)
	}
	// hosts_ip alone is enough to route GitHub through the gateway (upstream/hosts work without mirrors).
	cfg.Mirrors = false
	if err := ApplyMise(cfg, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(MiseConfFile()); err != nil {
		t.Fatalf("gateway conf not written: %v", err)
	}
	if got := RenderMise(cfg, nil); !strings.Contains(got, "/__omm/github/https://github.com/") {
		t.Fatalf("hosts-only render:\n%s", got)
	}
	// Turning both helpers off removes the managed file.
	cfg.HostsIP = false
	if err := ApplyMise(cfg, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(MiseConfFile()); err == nil {
		t.Fatal("conf not removed when both helpers are off")
	}
}

func TestGatewayFallbackOrder(t *testing.T) {
	const target = "http://fake.github.test:1/file"
	var mirrorCalls int
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mirrorCalls++
		io.WriteString(w, "mirror-ok")
	}))
	defer mirror.Close()

	// 1) hosts entry exists but its IP/port fails -> must fall back to the GitHub mirror.
	p := &Proxy{
		Hosts:   Hosts{"fake.github.test": {"127.0.0.1"}},
		Mirrors: []string{mirror.URL},
	}
	px := httptest.NewServer(p)
	defer px.Close()
	resp, err := http.Get(px.URL + GatewayPrefix + target)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(body) != "mirror-ok" || mirrorCalls != 1 {
		t.Fatalf("hosts failure fallback: status=%d body=%q mirrorCalls=%d", resp.StatusCode, body, mirrorCalls)
	}

	// 2) a working upstream proxy wins over hosts and mirror.
	var upstreamCalls int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls++
		io.WriteString(w, "upstream-ok")
	}))
	defer upstream.Close()
	hostTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "host-ok")
	}))
	defer hostTarget.Close()
	targetURL, _ := url.Parse(hostTarget.URL)
	hostTargetURL := "http://fake.github.test:" + targetURL.Port() + "/file"
	p2 := &Proxy{
		Hosts:    Hosts{"fake.github.test": {"127.0.0.1"}},
		Upstream: upstream.URL,
		Mirrors:  []string{mirror.URL},
	}
	px2 := httptest.NewServer(p2)
	defer px2.Close()
	resp2, err := http.Get(px2.URL + GatewayPrefix + hostTargetURL)
	if err != nil {
		t.Fatal(err)
	}
	body2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if resp2.StatusCode != 200 || string(body2) != "upstream-ok" || upstreamCalls != 1 {
		t.Fatalf("upstream priority: status=%d body=%q upstreamCalls=%d", resp2.StatusCode, body2, upstreamCalls)
	}

	// 3) without upstream, a working hosts IP is used before the mirror.
	p3 := &Proxy{
		Hosts:   Hosts{"fake.github.test": {"127.0.0.1"}},
		Mirrors: []string{mirror.URL},
	}
	px3 := httptest.NewServer(p3)
	defer px3.Close()
	resp3, err := http.Get(px3.URL + GatewayPrefix + hostTargetURL)
	if err != nil {
		t.Fatal(err)
	}
	body3, _ := io.ReadAll(resp3.Body)
	resp3.Body.Close()
	if resp3.StatusCode != 200 || string(body3) != "host-ok" || mirrorCalls != 1 {
		t.Fatalf("hosts priority: status=%d body=%q mirrorCalls=%d", resp3.StatusCode, body3, mirrorCalls)
	}
}
