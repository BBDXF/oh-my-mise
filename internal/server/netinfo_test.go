package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/netx"
)

func TestMaskProxy(t *testing.T) {
	if got := maskProxy("http://user:secret@127.0.0.1:7890"); strings.Contains(got, "secret") {
		t.Fatalf("password leaked: %q", got)
	}
	if got := maskProxy("http://127.0.0.1:7890"); got != "http://127.0.0.1:7890" {
		t.Fatalf("plain proxy changed: %q", got)
	}
	if got := maskProxy(""); got != "" {
		t.Fatalf("empty proxy: %q", got)
	}
}

func TestAppliedMirror(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	cfg := config.Default()
	cfg.Net.Mirrors = true
	if got := appliedMirror(cfg); got != "" {
		t.Fatalf("no file: %q", got)
	}
	best := []netx.Mirror{{ID: "m", URL: "https://mirror.example"}}
	if err := netx.ApplyMise(cfg.Net, best); err != nil {
		t.Fatal(err)
	}
	if got := appliedMirror(cfg); got != "https://mirror.example" {
		t.Fatalf("applied = %q", got)
	}
	if err := netx.ApplyMise(cfg.Net, nil); err != nil {
		t.Fatal(err)
	}
	if got := appliedMirror(cfg); got != "" {
		t.Fatalf("after remove: %q", got)
	}
}

func TestStatusIncludesNetworkDetails(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://user:secret@127.0.0.1:7890")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("http_proxy", "")
	t.Setenv("https_proxy", "")
	t.Setenv("ALL_PROXY", "")
	t.Setenv("all_proxy", "")
	_, h := newTest(t)
	w := do(h, "GET", "/api/status", "127.0.0.1:7788",
		map[string]string{"Authorization": "Bearer tok"}, "")
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Net map[string]any `json:"net"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{
		"mirrors", "hosts_ip", "upstream_proxy", "proxy_listen", "proxy_running",
		"hosts_source", "hosts_count", "hosts_updated", "hosts", "rewrite_prefixes",
		"active_mirrors", "attribution", "effective_mirror", "applied_mirror",
		"mise_conf_path", "mirror_probed_at", "mirror_total", "mirror_ok",
		"env_proxy", "mise_https_proxy",
		"upstream_effective", "upstream_source", "proxy_url", "gateway_base",
		"applied_route", "mise_http_proxy", "mise_all_proxy", "mise_no_proxy",
	} {
		if _, ok := body.Net[k]; !ok {
			t.Errorf("missing net.%s in status", k)
		}
	}
	env, _ := body.Net["env_proxy"].(map[string]any)
	if env["http"] != "http://user:xxxxx@127.0.0.1:7890" && !strings.Contains(env["http"].(string), "127.0.0.1:7890") {
		t.Fatalf("env_proxy.http = %v", env["http"])
	}
	if strings.Contains(w.Body.String(), "secret") {
		t.Fatal("proxy password leaked in status response")
	}
}

func TestAppliedGatewayRoute(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	cfg := config.Default()
	cfg.Net.Mirrors = true
	cfg.Net.HostsIP = true
	cfg.Net.ProxyListen = "127.0.0.1:7789"
	best := []netx.Mirror{{ID: "m", URL: "https://mirror.example"}}
	if err := netx.ApplyMise(cfg.Net, best); err != nil {
		t.Fatal(err)
	}
	route, mirror := appliedState(cfg)
	if route != "gateway" || mirror != "" {
		t.Fatalf("gateway state = %q %q", route, mirror)
	}
	if got := appliedMirror(cfg); got != "" {
		t.Fatalf("gateway must not report direct mirror, got %q", got)
	}
	cfg.Net.HostsIP = false
	if err := netx.ApplyMise(cfg.Net, best); err != nil {
		t.Fatal(err)
	}
	route, mirror = appliedState(cfg)
	if route != "mirror" || mirror != "https://mirror.example" {
		t.Fatalf("direct state = %q %q", route, mirror)
	}
}
