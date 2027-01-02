package mise

import (
	"strings"
	"testing"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/netx"
)

func envMap(env []string) map[string][]string {
	m := map[string][]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = append(m[k], v)
	}
	return m
}

func TestEnvUnifiesProxyWhenHostsIPOn(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:7897")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:7897")
	t.Setenv("ALL_PROXY", "socks5://127.0.0.1:7897")
	t.Setenv("http_proxy", "http://127.0.0.1:7897")
	t.Setenv("https_proxy", "http://127.0.0.1:7897")
	t.Setenv("all_proxy", "socks5://127.0.0.1:7897")
	t.Setenv("NO_PROXY", "corp.internal")
	t.Setenv("no_proxy", "corp.internal")

	cfg := config.Default()
	cfg.Net.HostsIP = true
	cfg.Net.ProxyListen = "127.0.0.1:7789"

	m := envMap(Env(cfg))
	keys := []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy"}
	for _, k := range keys {
		if len(m[k]) != 1 || m[k][0] != "http://127.0.0.1:7789" {
			t.Fatalf("%s = %v, want single unified local proxy", k, m[k])
		}
	}
	if len(m["NO_PROXY"]) != 1 || len(m["no_proxy"]) != 1 {
		t.Fatalf("duplicate NO_PROXY vars: %v / %v", m["NO_PROXY"], m["no_proxy"])
	}
	if strings.Contains(m["NO_PROXY"][0], "7897") {
		t.Fatalf("unexpected NO_PROXY %q", m["NO_PROXY"][0])
	}
	for _, want := range []string{"corp.internal", "127.0.0.1", "localhost", "::1"} {
		if !strings.Contains(m["NO_PROXY"][0], want) {
			t.Fatalf("NO_PROXY %q missing %q", m["NO_PROXY"][0], want)
		}
	}
	for _, kv := range Env(cfg) {
		if strings.Contains(kv, "7897") && netx.IsProxyEnvKey(strings.SplitN(kv, "=", 2)[0]) {
			t.Fatalf("inherited proxy leaked into mise env: %q", kv)
		}
	}
}

func TestEnvLeavesEnvironmentAloneWhenHostsIPOff(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:7897")
	cfg := config.Default()
	cfg.Net.HostsIP = false
	m := envMap(Env(cfg))
	if len(m["HTTP_PROXY"]) != 1 || m["HTTP_PROXY"][0] != "http://127.0.0.1:7897" {
		t.Fatalf("inherited HTTP_PROXY = %v", m["HTTP_PROXY"])
	}
	if _, ok := m["HTTPS_PROXY"]; ok {
		t.Fatalf("hosts_ip off should not inject HTTPS_PROXY: %v", m["HTTPS_PROXY"])
	}
}

func TestOverridesIgnoresMiseEnvProxyWhenHostsIPOn(t *testing.T) {
	t.Setenv("OMM_HOME", t.TempDir())
	cfg := config.Default()
	cfg.Net.HostsIP = true
	cfg.Mise.Env = map[string]string{"HTTPS_PROXY": "http://127.0.0.1:9999", "https_proxy": "http://127.0.0.1:9999"}
	ov := Overrides(cfg)
	seen := map[string]int{}
	for _, kv := range ov {
		k, v, _ := strings.Cut(kv, "=")
		if netx.IsProxyEnvKey(k) {
			seen[k]++
			if strings.HasSuffix(k, "no_proxy") || strings.HasSuffix(k, "NO_PROXY") {
				if !strings.Contains(v, "127.0.0.1") {
					t.Fatalf("override %s has unexpected value %q", k, v)
				}
			} else if v != "http://127.0.0.1:7789" {
				t.Fatalf("override %s has unexpected value %q", k, v)
			}
		}
	}
	for _, k := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy", "NO_PROXY", "no_proxy"} {
		if seen[k] != 1 {
			t.Fatalf("%s appears %d times in overrides: %v", k, seen[k], ov)
		}
	}
}
