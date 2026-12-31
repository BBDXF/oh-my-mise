package netx

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/cache"
	"github.com/BBDXF/oh-my-mise/internal/config"
)

// Hosts maps domain -> candidate IPs (GitHub520 hosts.json: [[ip, host], ...]).
type Hosts map[string][]string

func hostsCache() string { return cache.Path("hosts") }

// FetchHosts downloads the hosts list and caches it.
func FetchHosts(ctx context.Context, cfg config.Net) (Hosts, error) {
	var pairs [][2]string
	if err := getJSON(ctx, cfg.HostsSource, cfg.Timeout(), &pairs); err != nil {
		return LoadHosts(), fmt.Errorf("hosts source %s: %w", cfg.HostsSource, err)
	}
	h := Hosts{}
	for _, p := range pairs {
		h[strings.ToLower(p[1])] = append(h[strings.ToLower(p[1])], p[0])
	}
	if len(h) == 0 {
		return LoadHosts(), fmt.Errorf("hosts source returned no entries")
	}
	_ = os.MkdirAll(filepath.Dir(hostsCache()), 0o755)
	b, _ := json.MarshalIndent(h, "", " ")
	_ = os.WriteFile(hostsCache(), b, 0o644)
	_ = cache.Touch("hosts")
	return h, nil
}

func LoadHosts() Hosts {
	h := Hosts{}
	if b, err := os.ReadFile(hostsCache()); err == nil {
		_ = json.Unmarshal(b, &h)
	}
	return h
}

// Proxy is a local HTTP CONNECT proxy. For hosts in Hosts it dials the listed IPs instead of using
// system DNS (TLS still validates the real hostname, so no MITM). Everything else is dialed directly,
// or through Upstream if set (your existing proxy is never replaced, only chained).
type Proxy struct {
	Hosts    Hosts
	Upstream string // http://host:port
	Log      func(format string, a ...any)
	mu       sync.RWMutex
}

func (p *Proxy) logf(f string, a ...any) {
	if p.Log != nil {
		p.Log(f, a...)
	}
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodConnect {
		http.Error(w, "only CONNECT is supported (HTTPS); use direct access for plain HTTP", http.StatusNotImplemented)
		return
	}
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		host, port = r.Host, "443"
	}
	dst, via, err := p.dial(r.Context(), strings.ToLower(host), port)
	if err != nil {
		p.logf("CONNECT %s failed: %v", r.Host, err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	p.logf("CONNECT %s via %s", r.Host, via)
	hj, ok := w.(http.Hijacker)
	if !ok {
		dst.Close()
		http.Error(w, "hijack unsupported", http.StatusInternalServerError)
		return
	}
	c, _, err := hj.Hijack()
	if err != nil {
		dst.Close()
		return
	}
	_, _ = c.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
	go func() { _, _ = io.Copy(dst, c); dst.Close() }()
	go func() { _, _ = io.Copy(c, dst); c.Close() }()
}

func (p *Proxy) dial(ctx context.Context, host, port string) (net.Conn, string, error) {
	d := net.Dialer{Timeout: 6 * time.Second}
	p.mu.RLock()
	ips := p.Hosts[host]
	p.mu.RUnlock()
	// IP override first: only meaningful when we connect directly (an upstream proxy resolves for itself).
	if p.Upstream == "" {
		for _, ip := range ips {
			if c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, port)); err == nil {
				return c, ip, nil
			}
		}
	}
	if p.Upstream != "" {
		c, err := dialVia(ctx, d, p.Upstream, net.JoinHostPort(host, port))
		return c, "upstream", err
	}
	c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	return c, "direct", err
}

func dialVia(ctx context.Context, d net.Dialer, upstream, target string) (net.Conn, error) {
	u, err := url.Parse(upstream)
	if err != nil {
		return nil, err
	}
	c, err := d.DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target)
	buf := make([]byte, 0, 256)
	one := make([]byte, 1)
	for !strings.HasSuffix(string(buf), "\r\n\r\n") && len(buf) < 4096 {
		if _, err := c.Read(one); err != nil {
			c.Close()
			return nil, err
		}
		buf = append(buf, one[0])
	}
	if !strings.Contains(strings.SplitN(string(buf), "\r\n", 2)[0], " 200") {
		c.Close()
		return nil, fmt.Errorf("upstream refused: %s", strings.SplitN(string(buf), "\r\n", 2)[0])
	}
	return c, nil
}
