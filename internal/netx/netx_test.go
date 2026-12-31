package netx

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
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
