package server

import (
	"net"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/cache"
	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/netx"
)

type hostEntry struct {
	Host string   `json:"host"`
	IPs  []string `json:"ips"`
}

// netStatus renders everything the Web UI needs to explain which network helpers are currently
// in effect, not just which ones are configured. Values are read from the same sources the
// download/install paths use (mise conf.d file, cached hosts, cached probe result, process env).
func netStatus(cfg config.Config) map[string]any {
	hosts := netx.LoadHosts()
	entries := make([]hostEntry, 0, len(hosts))
	for h, ips := range hosts {
		entries = append(entries, hostEntry{Host: h, IPs: append([]string(nil), ips...)})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Host < entries[j].Host })

	var hostsUpdated string
	if t, ok := cache.Updated("hosts"); ok && len(hosts) > 0 {
		hostsUpdated = t.Format(time.RFC3339)
	}

	active := []netx.Mirror{}
	var probedAt string
	probeTotal, probeOK := 0, 0
	if res, ok := netx.LoadResult(); ok {
		active = netx.Usable(res, cfg.Net.MirrorMax)
		probedAt = res.ProbedAt.Format(time.RFC3339)
		probeTotal = len(res.Mirrors)
		for _, m := range res.Mirrors {
			if m.OK && m.ReleaseOK {
				probeOK++
			}
		}
	}
	effective := ""
	if len(active) > 0 {
		effective = active[0].URL
	}
	route, applied := appliedState(cfg)

	httpProxy := envAny("HTTP_PROXY", "http_proxy")
	httpsProxy := envAny("HTTPS_PROXY", "https_proxy")
	allProxy := envAny("ALL_PROXY", "all_proxy")
	noProxy := envAny("NO_PROXY", "no_proxy")
	envProxy := map[string]string{
		"http":  maskProxy(httpProxy),
		"https": maskProxy(httpsProxy),
		"all":   maskProxy(allProxy),
		"no":    noProxy,
	}

	miseHTTP := maskProxy(httpProxy)
	miseHTTPS := maskProxy(httpsProxy)
	if miseHTTPS == "" {
		miseHTTPS = maskProxy(allProxy)
	}
	miseAll := maskProxy(allProxy)
	if cfg.Net.HostsIP {
		px := maskProxy(netx.LocalProxyURL(cfg.Net))
		miseHTTP, miseHTTPS, miseAll = px, px, px
		noProxy = netx.NoProxyValue()
	}

	upstreamRaw, upstreamSource := netx.UpstreamProxy(cfg.Net)

	return map[string]any{
		"mirrors":            cfg.Net.Mirrors,
		"hosts_ip":           cfg.Net.HostsIP,
		"upstream_proxy":     maskProxy(cfg.Net.UpstreamProxy),
		"upstream_effective": maskProxy(upstreamRaw),
		"upstream_source":    upstreamSource,
		"proxy_listen":       cfg.Net.ProxyListen,
		"proxy_url":          netx.LocalProxyURL(cfg.Net),
		"proxy_running":      cfg.Net.HostsIP && proxyListening(cfg.Net.ProxyListen),
		"gateway_base":       netx.GatewayBase(cfg.Net),
		"hosts_source":       cfg.Net.HostsSource,
		"hosts_count":        len(hosts),
		"hosts_updated":      hostsUpdated,
		"hosts":              entries,
		"rewrite_prefixes":   cfg.Net.Rewrite,
		"active_mirrors":     active,
		"attribution":        netx.Attribution,
		"effective_mirror":   effective,
		"applied_mirror":     applied,
		"applied_route":      route,
		"mise_conf_path":     netx.MiseConfFile(),
		"mirror_probed_at":   probedAt,
		"mirror_total":       probeTotal,
		"mirror_ok":          probeOK,
		"env_proxy":          envProxy,
		"mise_http_proxy":    maskProxy(miseHTTP),
		"mise_https_proxy":   maskProxy(miseHTTPS),
		"mise_all_proxy":     maskProxy(miseAll),
		"mise_no_proxy":      noProxy,
		"mirror_list_source": cfg.Net.MirrorSource,
	}
}

// appliedState parses the managed conf.d file and reports what mise will actually do:
// route = "gateway" (GitHub URLs go through the local gateway), "mirror" (direct mirror rewrite),
// or "none". mirror is only set for direct mirror rules.
func appliedState(cfg config.Config) (route, mirror string) {
	b, err := os.ReadFile(netx.MiseConfFile())
	if err != nil {
		return "none", ""
	}
	gatewayBase := strings.TrimRight(netx.GatewayBase(cfg.Net), "/")
	gatewaySuffix := strings.TrimRight(netx.GatewayPrefix, "/")
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") || !strings.Contains(line, " = ") {
			continue
		}
		parts := strings.SplitN(line, " = ", 2)
		key, err1 := strconv.Unquote(strings.TrimSpace(parts[0]))
		val, err2 := strconv.Unquote(strings.TrimSpace(parts[1]))
		if err1 != nil || err2 != nil {
			continue
		}
		for _, p := range cfg.Net.Rewrite {
			if key == p && strings.HasSuffix(val, p) {
				base := strings.TrimRight(strings.TrimSuffix(val, p), "/")
				if base == "" {
					continue
				}
				if (gatewayBase != "" && base == gatewayBase) || strings.HasSuffix(base, gatewaySuffix) {
					return "gateway", ""
				}
				return "mirror", base
			}
		}
	}
	return "none", ""
}

// appliedMirror returns the direct mirror URL actually written into mise's managed conf.d file, or "".
func appliedMirror(cfg config.Config) string {
	_, mirror := appliedState(cfg)
	return mirror
}

func envAny(names ...string) string {
	for _, n := range names {
		if v := strings.TrimSpace(os.Getenv(n)); v != "" {
			return v
		}
	}
	return ""
}

// maskProxy hides credentials in a proxy URL before it is sent to the browser.
func maskProxy(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || u.User == nil {
		return s
	}
	return u.Redacted()
}

// proxyListening reports whether something accepts TCP connections on the local proxy address.
func proxyListening(addr string) bool {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return false
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		host = "127.0.0.1"
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 250*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}
