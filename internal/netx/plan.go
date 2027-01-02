package netx

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/config"
)

// Network plan (fixed priorities):
//
//	local proxy / upstream  >  hosts IP  >  GitHub mirror
//
// The local gateway (see GatewayPrefix) applies that order for GitHub downloads:
//  1. the resolved upstream proxy (explicit net.upstream_proxy, otherwise an inherited env proxy);
//  2. a direct connection using the hosts list IP (if the domain is listed);
//  3. healthy GitHub mirrors in ranked order (and, if an upstream exists, also via upstream).
//
// If a hosts attempt fails it falls through to the next mirror instead of bypassing the chain.

// UpstreamProxy resolves the effective upstream proxy used by the local CONNECT/fetch gateway.
// Priority: explicit net.upstream_proxy, then the daemon's inherited environment proxy
// (HTTPS_PROXY > HTTP_PROXY > ALL_PROXY, case-insensitive). Empty means direct.
func UpstreamProxy(cfg config.Net) (proxy, source string) {
	if u := strings.TrimSpace(cfg.UpstreamProxy); u != "" {
		if validProxyURL(u) {
			return u, "config"
		}
		return "", "config-invalid"
	}
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		v := strings.TrimSpace(os.Getenv(k))
		if v == "" || !validProxyURL(v) {
			continue
		}
		return v, "env:" + k
	}
	return "", ""
}

func validProxyURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
		return true
	}
	return false
}

// LocalProxyURL returns the loopback URL of the local CONNECT/fetch proxy, suitable for
// HTTP(S)_PROXY and mise url_replacements even when proxy_listen binds 0.0.0.0 or [::].
func LocalProxyURL(cfg config.Net) string {
	host, port, err := net.SplitHostPort(strings.TrimSpace(cfg.ProxyListen))
	if err != nil {
		return "http://" + cfg.ProxyListen
	}
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// GatewayBase is the url_replacements prefix that routes mise's GitHub downloads through the
// local proxy's fallback gateway (upstream > hosts > mirrors). Empty when hosts_ip is off.
func GatewayBase(cfg config.Net) string {
	if !cfg.HostsIP {
		return ""
	}
	return LocalProxyURL(cfg) + GatewayPrefix
}

// GatewayMirrorURLs returns the healthy mirrors in fallback order for the local gateway.
func GatewayMirrorURLs(cfg config.Net) []string {
	if !cfg.Mirrors {
		return nil
	}
	res, ok := LoadResult()
	if !ok {
		return nil
	}
	best := Usable(res, cfg.MirrorMax)
	out := make([]string, 0, len(best))
	for _, m := range best {
		out = append(out, m.URL)
	}
	return out
}

// NoProxyValue merges inherited NO_PROXY/no_proxy with the loopback addresses that must never
// be sent through the local proxy (otherwise mise's gateway requests would recurse).
func NoProxyValue() string {
	var parts []string
	seen := map[string]bool{}
	add := func(raw string) {
		for _, p := range strings.Split(raw, ",") {
			p = strings.TrimSpace(p)
			if p == "" || seen[strings.ToLower(p)] {
				continue
			}
			seen[strings.ToLower(p)] = true
			parts = append(parts, p)
		}
	}
	add(os.Getenv("NO_PROXY"))
	add(os.Getenv("no_proxy"))
	for _, h := range []string{"127.0.0.1", "localhost", "::1"} {
		add(h)
	}
	return strings.Join(parts, ",")
}

// LocalProxyEnv returns the proxy environment omm injects into mise when hosts_ip is enabled.
// It replaces the inherited HTTP(S)_PROXY / ALL_PROXY instead of layering duplicates on top, so
// HTTP and HTTPS both use the local gateway and never fall back to a different inherited proxy.
func LocalProxyEnv(cfg config.Net) []string {
	if !cfg.HostsIP {
		return nil
	}
	px := LocalProxyURL(cfg)
	no := NoProxyValue()
	return []string{
		"HTTP_PROXY=" + px, "http_proxy=" + px,
		"HTTPS_PROXY=" + px, "https_proxy=" + px,
		"ALL_PROXY=" + px, "all_proxy=" + px,
		"NO_PROXY=" + no, "no_proxy=" + no,
	}
}

// IsProxyEnvKey reports whether an environment key is one of the proxy variables managed by omm.
func IsProxyEnvKey(k string) bool {
	switch strings.ToLower(k) {
	case "http_proxy", "https_proxy", "all_proxy", "no_proxy":
		return true
	}
	return false
}

func isLoopbackHost(host string) bool {
	h := strings.Trim(host, "[]")
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// configureUpstreamTransport points t at upstream. HTTP(S) proxies use net/http's native
// forwarding/CONNECT support; SOCKS5 dials via dialVia. Loopback targets always bypass upstream.
func configureUpstreamTransport(t *http.Transport, upstream string) {
	t.Proxy = nil
	if upstream == "" {
		return
	}
	u, err := url.Parse(upstream)
	if err != nil || u.Host == "" {
		return
	}
	switch strings.ToLower(u.Scheme) {
	case "socks5", "socks5h":
		t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, _, splitErr := net.SplitHostPort(addr)
			if splitErr == nil && isLoopbackHost(host) {
				return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, addr)
			}
			return dialVia(ctx, upstream, addr)
		}
	default:
		t.Proxy = func(req *http.Request) (*url.URL, error) {
			if req != nil && req.URL != nil && isLoopbackHost(req.URL.Hostname()) {
				return nil, nil
			}
			return u, nil
		}
	}
}

// NewUpstreamTransport returns a transport that uses upstream (or direct when empty) and never
// transparently re-compresses proxied bodies.
func NewUpstreamTransport(upstream string) *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DisableCompression = true
	configureUpstreamTransport(t, upstream)
	return t
}

// ProbeClient builds an HTTP client that uses the same effective upstream proxy as the local
// gateway, so mirror/hosts health measurements match the path used for real downloads.
func ProbeClient(cfg config.Net) *http.Client {
	upstream, _ := UpstreamProxy(cfg)
	return &http.Client{Transport: NewUpstreamTransport(upstream)}
}

// UpstreamHTTPClient returns a client that always goes through the given proxy URL.
func UpstreamHTTPClient(upstream string) *http.Client {
	return &http.Client{Transport: NewUpstreamTransport(upstream), Timeout: 60 * time.Second}
}

// DirectHTTPClient returns a client that never uses an environment proxy.
func DirectHTTPClient() *http.Client {
	return &http.Client{Transport: NewUpstreamTransport(""), Timeout: 60 * time.Second}
}
