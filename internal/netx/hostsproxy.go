package netx

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/cache"
	"github.com/BBDXF/oh-my-mise/internal/config"
)

// GatewayPrefix is served by the local proxy for mise GitHub downloads. Requests to
// <ProxyURL>/__omm/github/<original URL> are fetched with the fixed fallback order:
// upstream proxy -> hosts IP direct -> GitHub mirror prefixes.
const GatewayPrefix = "/__omm/github/"

// Hosts maps domain -> candidate IPs (GitHub520 hosts.json: [[ip, host], ...]).
type Hosts map[string][]string

func hostsCache() string { return cache.Path("hosts") }

// FetchHosts downloads the hosts list and caches it. Source fetching uses the same fallback
// chain as the mirror list, so a GitHub-hosted hosts source can be fetched through mirrors.
func FetchHosts(ctx context.Context, cfg config.Net) (Hosts, error) {
	var pairs [][2]string
	if _, err := FetchSourceJSON(ctx, cfg, cfg.HostsSource, &pairs); err != nil {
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

// Proxy is a local HTTP proxy + GitHub fetch gateway.
//
// Upstream priority is fixed: upstream proxy > hosts IP direct > GitHub mirror fallback.
//   - CONNECT: upstream -> hosts IP -> direct DNS (mirrors cannot serve arbitrary CONNECT).
//   - Gateway (/__omm/github/...): upstream -> hosts IP -> mirror prefixes (in order).
//   - Plain HTTP: same dial order as CONNECT.
type Proxy struct {
	Hosts        Hosts
	Upstream     string          // resolved by UpstreamProxy (config or inherited env)
	Mirrors      []string        // static mirror fallback order (used when MirrorSource is nil)
	MirrorSource func() []string // optional dynamic mirror source (read per request)
	Log          func(format string, a ...any)

	mu         sync.RWMutex
	directTr   *http.Transport
	hostsTr    *http.Transport
	upstreamTr *http.Transport
	fallbackTr *http.Transport
}

func (p *Proxy) logf(f string, a ...any) {
	if p.Log != nil {
		p.Log(f, a...)
	}
}

// SetMirrors replaces the mirror list used by the gateway.
func (p *Proxy) SetMirrors(mirrors []string) {
	p.mu.Lock()
	p.Mirrors = append([]string(nil), mirrors...)
	p.mu.Unlock()
}

// SetHosts replaces the hosts snapshot and the upstream proxy at runtime.
func (p *Proxy) SetHosts(hosts Hosts, upstream string) {
	p.mu.Lock()
	p.Hosts = hosts
	p.Upstream = upstream
	for _, t := range []*http.Transport{p.directTr, p.hostsTr, p.upstreamTr, p.fallbackTr} {
		if t != nil {
			t.CloseIdleConnections()
		}
	}
	p.upstreamTr = nil
	p.mu.Unlock()
}

func (p *Proxy) hostsFor(host string) []string {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	p.mu.RLock()
	defer p.mu.RUnlock()
	ips := p.Hosts[host]
	return append([]string(nil), ips...)
}

func (p *Proxy) upstream() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.Upstream
}

func (p *Proxy) mirrors() []string {
	p.mu.RLock()
	fn := p.MirrorSource
	static := append([]string(nil), p.Mirrors...)
	p.mu.RUnlock()
	if fn != nil {
		return append([]string(nil), fn()...)
	}
	return static
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		p.handleConnect(w, r)
		return
	}
	if strings.HasPrefix(r.URL.EscapedPath(), GatewayPrefix) {
		p.handleGateway(w, r)
		return
	}
	p.forwardHTTP(w, r)
}

func (p *Proxy) handleConnect(w http.ResponseWriter, r *http.Request) {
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

// dial resolves CONNECT with fallback: upstream proxy -> hosts IPs -> direct DNS.
func (p *Proxy) dial(ctx context.Context, host, port string) (net.Conn, string, error) {
	addr := net.JoinHostPort(host, port)
	var errs []string
	if up := p.upstream(); up != "" {
		c, err := dialVia(ctx, up, addr)
		if err == nil {
			return c, "upstream", nil
		}
		errs = append(errs, "upstream: "+err.Error())
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
	}
	d := net.Dialer{Timeout: 6 * time.Second}
	if ips := p.hostsFor(host); len(ips) > 0 {
		for _, ip := range ips {
			if c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, port)); err == nil {
				return c, "hosts:" + ip, nil
			} else {
				errs = append(errs, ip+": "+err.Error())
			}
		}
	}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		errs = append(errs, "direct: "+err.Error())
		return nil, "", fmt.Errorf("%s failed: %s", addr, strings.Join(errs, "; "))
	}
	return c, "direct", nil
}

func (p *Proxy) dialDirectContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, addr)
	}
	d := net.Dialer{Timeout: 10 * time.Second}
	if ips := p.hostsFor(host); len(ips) > 0 {
		var lastErr error
		for _, ip := range ips {
			c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, port))
			if err == nil {
				return c, nil
			}
			lastErr = err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if lastErr != nil {
			// fall through to system DNS for the host
		}
	}
	return d.DialContext(ctx, network, addr)
}

// dialHostsContext dials only the hosts IPs for the domain (no system-DNS fallback). It is used
// by the gateway's hosts step so a failing hosts attempt proceeds directly to the mirror fallback.
func (p *Proxy) dialHostsContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("bad address %q", addr)
	}
	ips := p.hostsFor(host)
	if len(ips) == 0 {
		return nil, fmt.Errorf("no hosts entry for %s", host)
	}
	d := net.Dialer{Timeout: 6 * time.Second}
	var lastErr error
	for _, ip := range ips {
		c, err := d.DialContext(ctx, network, net.JoinHostPort(ip, port))
		if err == nil {
			return c, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("all hosts IPs failed for %s", host)
	}
	return nil, lastErr
}

func (p *Proxy) directTransport() *http.Transport {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.directTr == nil {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.Proxy = nil
		t.DisableCompression = true
		t.DialContext = p.dialDirectContext
		p.directTr = t
	}
	return p.directTr
}

func (p *Proxy) hostsTransport() *http.Transport {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.hostsTr == nil {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.Proxy = nil
		t.DisableCompression = true
		t.DialContext = p.dialHostsContext
		p.hostsTr = t
	}
	return p.hostsTr
}

func (p *Proxy) upstreamTransport() *http.Transport {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.upstreamTr == nil {
		p.upstreamTr = NewUpstreamTransport(p.Upstream)
	}
	return p.upstreamTr
}

func (p *Proxy) fallbackTransport() *http.Transport {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fallbackTr == nil {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.Proxy = nil
		t.DisableCompression = true
		t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, addr)
			}
			c, _, err := p.dial(ctx, host, port)
			return c, err
		}
		p.fallbackTr = t
	}
	return p.fallbackTr
}

func (p *Proxy) handleGateway(w http.ResponseWriter, r *http.Request) {
	target := strings.TrimPrefix(r.URL.EscapedPath(), GatewayPrefix)
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	u, err := url.Parse(target)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		http.Error(w, "invalid gateway target", http.StatusBadRequest)
		return
	}
	var body []byte
	if r.Body != nil && r.Method != http.MethodGet && r.Method != http.MethodHead {
		body, _ = io.ReadAll(r.Body)
		r.Body.Close()
	}

	type attempt struct {
		label string
		url   string
		tr    *http.Transport
	}
	var attempts []attempt
	upstream := p.upstream()
	if upstream != "" {
		attempts = append(attempts, attempt{"upstream", target, p.upstreamTransport()})
	}
	if len(p.hostsFor(u.Hostname())) > 0 {
		attempts = append(attempts, attempt{"hosts", target, p.hostsTransport()})
	}
	for _, m := range p.mirrors() {
		base := strings.TrimRight(m, "/")
		if base == "" {
			continue
		}
		mirrorURL := base + "/" + target
		// Mirrors are the last fallback; try through the preferred upstream first if set,
		// then direct, so a blocked direct path can still use the existing proxy.
		if upstream != "" {
			attempts = append(attempts, attempt{"mirror:" + base + " via upstream", mirrorURL, p.upstreamTransport()})
		}
		attempts = append(attempts, attempt{"mirror:" + base, mirrorURL, p.directTransport()})
	}

	var errs []string
	for _, a := range attempts {
		if r.Context().Err() != nil {
			return
		}
		req, err := gatewayRequest(r, a.url, body)
		if err != nil {
			errs = append(errs, a.label+": "+err.Error())
			continue
		}
		// Do not let the shared transport follow redirects differently per attempt; use a
		// shallow client with no total timeout and stream the final response.
		resp, err := (&http.Client{Transport: a.tr}).Do(req)
		if err != nil {
			errs = append(errs, a.label+": "+err.Error())
			continue
		}
		if retryableGatewayStatus(resp.StatusCode) {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 32<<10))
			resp.Body.Close()
			errs = append(errs, fmt.Sprintf("%s: HTTP %d", a.label, resp.StatusCode))
			continue
		}
		p.logf("github %s %s -> %s (%s)", r.Method, target, a.label, resp.Status)
		streamResponse(w, resp)
		return
	}
	if r.Context().Err() != nil {
		return
	}
	msg := "github fetch failed"
	if len(errs) > 0 {
		msg += ": " + strings.Join(errs, "; ")
	}
	p.logf("%s %s", msg, target)
	http.Error(w, msg, http.StatusBadGateway)
}

func retryableGatewayStatus(code int) bool {
	return code == http.StatusForbidden || code == http.StatusRequestTimeout ||
		code == http.StatusTooManyRequests || code == http.StatusUnavailableForLegalReasons || code >= 500
}

func gatewayRequest(r *http.Request, target string, body []byte) (*http.Request, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, rd)
	if err != nil {
		return nil, err
	}
	copyHeaders(req.Header, r.Header)
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "oh-my-mise")
	}
	return req, nil
}

func (p *Proxy) forwardHTTP(w http.ResponseWriter, r *http.Request) {
	out := r.Clone(r.Context())
	out.RequestURI = ""
	if out.URL.Scheme == "" {
		out.URL.Scheme = "http"
	}
	if out.URL.Host == "" {
		out.URL.Host = r.Host
	}
	removeHopHeaders(out.Header)
	resp, err := p.fallbackTransport().RoundTrip(out)
	if err != nil {
		http.Error(w, "proxy error: "+err.Error(), http.StatusBadGateway)
		return
	}
	streamResponse(w, resp)
}

func streamResponse(w http.ResponseWriter, resp *http.Response) {
	defer resp.Body.Close()
	dst := w.Header()
	for k, vv := range resp.Header {
		if isHopHeader(k) {
			continue
		}
		for _, v := range vv {
			dst.Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

var hopHeaders = map[string]bool{
	"Connection":          true,
	"Proxy-Connection":    true,
	"Keep-Alive":          true,
	"Proxy-Authenticate":  true,
	"Proxy-Authorization": true,
	"Te":                  true,
	"Trailer":             true,
	"Transfer-Encoding":   true,
	"Upgrade":             true,
}

func isHopHeader(k string) bool { return hopHeaders[http.CanonicalHeaderKey(k)] }

func removeHopHeaders(h http.Header) {
	// Connection may list additional hop-by-hop headers.
	if c := h.Values("Connection"); len(c) > 0 {
		for _, v := range c {
			for _, f := range strings.Split(v, ",") {
				if f = strings.TrimSpace(f); f != "" {
					h.Del(f)
				}
			}
		}
	}
	for k := range h {
		if isHopHeader(k) {
			delete(h, k)
		}
	}
}

func copyHeaders(dst, src http.Header) {
	for k, vv := range src {
		if isHopHeader(k) || strings.EqualFold(k, "Host") || strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vv {
			dst.Add(k, v)
		}
	}
}

// dialVia tunnels target through an upstream HTTP(S) proxy or SOCKS5 proxy.
func dialVia(ctx context.Context, upstream, target string) (net.Conn, error) {
	u, err := url.Parse(upstream)
	if err != nil {
		return nil, err
	}
	d := net.Dialer{Timeout: 8 * time.Second}
	switch strings.ToLower(u.Scheme) {
	case "socks5", "socks5h":
		return dialSocks5(ctx, d, u, target)
	case "", "http", "https":
		hostport := u.Host
		if _, _, err := net.SplitHostPort(hostport); err != nil {
			port := "80"
			if strings.EqualFold(u.Scheme, "https") {
				port = "443"
			}
			hostport = net.JoinHostPort(hostport, port)
		}
		c, err := d.DialContext(ctx, "tcp", hostport)
		if err != nil {
			return nil, err
		}
		deadline := handshakeDeadline(ctx)
		_ = c.SetDeadline(deadline)
		if _, err := fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target); err != nil {
			c.Close()
			return nil, err
		}
		buf := make([]byte, 0, 256)
		one := make([]byte, 1)
		for !strings.HasSuffix(string(buf), "\r\n\r\n") && len(buf) < 8192 {
			if _, err := c.Read(one); err != nil {
				c.Close()
				return nil, err
			}
			buf = append(buf, one[0])
		}
		if !strings.Contains(strings.SplitN(string(buf), "\r\n", 2)[0], " 200") {
			c.Close()
			return nil, fmt.Errorf("upstream refused: %s", strings.TrimSpace(strings.SplitN(string(buf), "\r\n", 2)[0]))
		}
		_ = c.SetDeadline(time.Time{})
		return c, nil
	default:
		return nil, fmt.Errorf("unsupported upstream proxy scheme %q", u.Scheme)
	}
}

func handshakeDeadline(ctx context.Context) time.Time {
	dl := time.Now().Add(10 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(dl) {
		dl = d
	}
	return dl
}

func dialSocks5(ctx context.Context, d net.Dialer, u *url.URL, target string) (net.Conn, error) {
	proxyAddr := u.Host
	if _, _, err := net.SplitHostPort(proxyAddr); err != nil {
		proxyAddr = net.JoinHostPort(proxyAddr, "1080")
	}
	c, err := d.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (net.Conn, error) {
		c.Close()
		return nil, err
	}
	_ = c.SetDeadline(handshakeDeadline(ctx))

	methods := []byte{0x00}
	if u.User != nil {
		methods = append(methods, 0x02)
	}
	greet := append([]byte{0x05, byte(len(methods))}, methods...)
	if _, err := c.Write(greet); err != nil {
		return fail(err)
	}
	reply := make([]byte, 2)
	if _, err := io.ReadFull(c, reply); err != nil {
		return fail(err)
	}
	if reply[0] != 0x05 {
		return fail(fmt.Errorf("socks5: bad version %d", reply[0]))
	}
	switch reply[1] {
	case 0x00:
	case 0x02:
		if u.User == nil {
			return fail(fmt.Errorf("socks5: authentication required"))
		}
		user := u.User.Username()
		pass, _ := u.User.Password()
		if len(user) > 255 || len(pass) > 255 {
			return fail(fmt.Errorf("socks5: credentials too long"))
		}
		auth := []byte{0x01, byte(len(user))}
		auth = append(auth, user...)
		auth = append(auth, byte(len(pass)))
		auth = append(auth, pass...)
		if _, err := c.Write(auth); err != nil {
			return fail(err)
		}
		ar := make([]byte, 2)
		if _, err := io.ReadFull(c, ar); err != nil {
			return fail(err)
		}
		if ar[1] != 0x00 {
			return fail(fmt.Errorf("socks5: authentication failed"))
		}
	default:
		return fail(fmt.Errorf("socks5: no acceptable auth method (%d)", reply[1]))
	}

	host, portStr, err := net.SplitHostPort(target)
	if err != nil {
		return fail(err)
	}
	portNum, err := strconv.Atoi(portStr)
	if err != nil || portNum < 0 || portNum > 65535 {
		return fail(fmt.Errorf("socks5: bad target port %q", portStr))
	}
	req := []byte{0x05, 0x01, 0x00}
	if ip := net.ParseIP(host); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			req = append(req, 0x01)
			req = append(req, v4...)
		} else {
			req = append(req, 0x04)
			req = append(req, ip.To16()...)
		}
	} else {
		if len(host) > 255 {
			return fail(fmt.Errorf("socks5: target host too long"))
		}
		req = append(req, 0x03, byte(len(host)))
		req = append(req, host...)
	}
	req = binary.BigEndian.AppendUint16(req, uint16(portNum))
	if _, err := c.Write(req); err != nil {
		return fail(err)
	}
	head := make([]byte, 4)
	if _, err := io.ReadFull(c, head); err != nil {
		return fail(err)
	}
	if head[0] != 0x05 {
		return fail(fmt.Errorf("socks5: bad reply version %d", head[0]))
	}
	if head[1] != 0x00 {
		return fail(fmt.Errorf("socks5: request failed (reply %d)", head[1]))
	}
	var skip int
	switch head[3] {
	case 0x01:
		skip = 4
	case 0x04:
		skip = 16
	case 0x03:
		ln := make([]byte, 1)
		if _, err := io.ReadFull(c, ln); err != nil {
			return fail(err)
		}
		skip = int(ln[0])
	default:
		return fail(fmt.Errorf("socks5: bad address type %d", head[3]))
	}
	if skip > 0 {
		if _, err := io.ReadFull(c, make([]byte, skip)); err != nil {
			return fail(err)
		}
	}
	if _, err := io.ReadFull(c, make([]byte, 2)); err != nil { // bound port
		return fail(err)
	}
	_ = c.SetDeadline(time.Time{})
	return c, nil
}
