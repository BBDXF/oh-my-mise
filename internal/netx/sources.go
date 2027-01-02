package netx

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/config"
)

// seedMirrors is the built-in bootstrap pool used when the remote mirror list cannot be
// fetched (for example when raw.githubusercontent.com is unreachable and no proxy is set).
// Entries are only candidates: Probe verifies raw content and the release range request
// before a mirror is ever treated as healthy.
var seedMirrors = []string{
	"https://edgeone.gh-proxy.org",
	"https://gh-proxy.org",
	"https://v4.gh-proxy.org",
	"https://gh-proxy.com",
	"https://edgeone.gh-proxy.com",
	"https://hk.gh-proxy.com",
	"https://cdn.gh-proxy.org",
	"https://ghproxy.mirror.skybyte.me",
	"https://github.1ms.xx.kg",
}

// isGitHubURL reports whether u is a GitHub URL that can be fetched through a prefix-style
// mirror. It includes the configured url_replacements prefixes plus the well-known GitHub hosts
// used during setup (API, release assets, raw files).
func isGitHubURL(cfg config.Net, raw string) bool {
	for _, p := range cfg.Rewrite {
		if p != "" && strings.HasPrefix(raw, p) {
			return true
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "github.com", "api.github.com", "raw.githubusercontent.com", "codeload.github.com",
		"objects.githubusercontent.com", "release-assets.githubusercontent.com":
		return true
	}
	if strings.HasSuffix(host, ".githubusercontent.com") {
		return true
	}
	return strings.HasPrefix(host, "github-production-release-asset-")
}

// sourceMirrorPrefixes lists mirrors to try for fetching source data, in priority order:
// user-configured manual mirrors, previously verified cached mirrors, then built-in seeds.
func sourceMirrorPrefixes(cfg config.Net) []string {
	var out []string
	seen := map[string]bool{}
	add := func(u string) {
		u = strings.TrimRight(strings.TrimSpace(u), "/")
		if u != "" && !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	for _, u := range cfg.MirrorManual {
		add(u)
	}
	if res, ok := LoadResult(); ok {
		for _, m := range Usable(res, cfg.MirrorMax) {
			add(m.URL)
		}
	}
	for _, u := range seedMirrors {
		add(u)
	}
	return out
}

// cachedMirrorURLs returns healthy mirrors from the last saved probe result.
func cachedMirrorURLs(cfg config.Net) []string {
	res, ok := LoadResult()
	if !ok {
		return nil
	}
	var out []string
	for _, m := range Usable(res, cfg.MirrorMax) {
		out = append(out, m.URL)
	}
	return out
}

// hostsOnlyTransport dials domains present in hosts from those IPs only (for the hosts step of
// source fetching). Domains without an entry fall back to system DNS, which covers redirects.
func hostsOnlyTransport(hosts Hosts) *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	t.DisableCompression = true
	t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return (&net.Dialer{Timeout: 8 * time.Second}).DialContext(ctx, network, addr)
		}
		ips := hosts[strings.ToLower(strings.TrimSuffix(host, "."))]
		if len(ips) == 0 {
			return (&net.Dialer{Timeout: 8 * time.Second}).DialContext(ctx, network, addr)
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
			lastErr = fmt.Errorf("no hosts IPs for %s", host)
		}
		return nil, lastErr
	}
	return t
}

func sourceHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

type sourceAttempt struct {
	label  string
	url    string
	tr     *http.Transport
	mirror bool
}

// buildSourceAttempts returns the ordered fallback routes for a source/download URL:
// upstream proxy > cached hosts IP > mirrors (manual/cached/seed) > direct.
func buildSourceAttempts(cfg config.Net, rawURL string) []sourceAttempt {
	var out []sourceAttempt
	upstream, _ := UpstreamProxy(cfg)
	if upstream != "" {
		out = append(out, sourceAttempt{label: "upstream", url: rawURL, tr: NewUpstreamTransport(upstream)})
	}
	hosts := LoadHosts()
	if host := sourceHost(rawURL); host != "" && len(hosts[host]) > 0 {
		out = append(out, sourceAttempt{label: "hosts", url: rawURL, tr: hostsOnlyTransport(hosts)})
	}
	addMirrors := func() {
		for _, m := range sourceMirrorPrefixes(cfg) {
			out = append(out, sourceAttempt{
				label:  "mirror:" + m,
				url:    m + "/" + rawURL,
				tr:     NewUpstreamTransport(""),
				mirror: true,
			})
		}
	}
	direct := sourceAttempt{label: "direct", url: rawURL, tr: NewUpstreamTransport("")}
	// When mirrors are enabled, keep the fixed gateway priority (mirrors before direct).
	// With mirrors disabled, try direct first so normal users do not send metadata to public
	// mirrors unnecessarily; still fall back to mirrors if direct is unreachable.
	if isGitHubURL(cfg, rawURL) && cfg.Mirrors {
		addMirrors()
		out = append(out, direct)
	} else {
		out = append(out, direct)
		if isGitHubURL(cfg, rawURL) {
			addMirrors()
		}
	}
	return out
}

// SourceOptions controls source/download requests.
type SourceOptions struct {
	// Header is sent to trusted routes only (upstream/hosts/direct); credentials such as
	// GitHub tokens are never forwarded to third-party mirrors.
	Header http.Header
	// VerifyMirror requires two distinct mirror routes to return identical JSON when no
	// trusted route succeeds. Use it for metadata whose integrity is security-relevant
	// (for example release metadata containing asset digests).
	VerifyMirror bool
}

func attemptRequest(ctx context.Context, a sourceAttempt, header http.Header) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.url, nil)
	if err != nil {
		return nil, err
	}
	for k, vv := range header {
		if a.mirror && strings.EqualFold(k, "Authorization") {
			continue
		}
		for _, v := range vv {
			req.Header.Add(k, v)
		}
	}
	return req, nil
}

func fetchAttemptBytes(ctx context.Context, a sourceAttempt, header http.Header, to time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	req, err := attemptRequest(ctx, a, header)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Transport: a.tr}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

func canonicalJSON(b []byte) ([]byte, error) {
	var v any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

// FetchSourceJSON downloads and decodes a JSON source (mirror list, hosts list, GitHub release
// metadata, ...) using the same priority chain as the gateway:
//
//	upstream proxy > cached hosts IP > mirrors (manual/cached/seed) > direct
//
// This removes the bootstrap dependency on raw.githubusercontent.com: built-in seed mirrors can
// fetch the remote mirror list, GitHub-hosted hosts files, API metadata and release assets when
// direct GitHub access fails.
func FetchSourceJSON(ctx context.Context, cfg config.Net, rawURL string, out any) (string, error) {
	return FetchSourceJSONOpts(ctx, cfg, rawURL, SourceOptions{}, out)
}

// FetchSourceJSONOpts is FetchSourceJSON with options for headers and mirror cross-checking.
func FetchSourceJSONOpts(ctx context.Context, cfg config.Net, rawURL string, opts SourceOptions, out any) (string, error) {
	if strings.TrimSpace(rawURL) == "" {
		return "", fmt.Errorf("empty source URL")
	}
	to := cfg.Timeout()
	if to <= 0 {
		to = 8 * time.Second
	}
	var errs []string
	var mirrorRaw, mirrorCanon []byte
	var mirrorLabel, mismatch string
	for _, a := range buildSourceAttempts(cfg, rawURL) {
		if ctx.Err() != nil {
			break
		}
		ato := to
		if a.mirror && ato > 5*time.Second {
			ato = 5 * time.Second
		}
		body, err := fetchAttemptBytes(ctx, a, opts.Header, ato)
		if err != nil {
			errs = append(errs, a.label+": "+err.Error())
			continue
		}
		if a.mirror && opts.VerifyMirror {
			canon, err := canonicalJSON(body)
			if err != nil {
				errs = append(errs, a.label+": invalid JSON: "+err.Error())
				continue
			}
			if mirrorRaw == nil {
				mirrorRaw, mirrorCanon, mirrorLabel = body, canon, a.label
				continue
			}
			if bytes.Equal(canon, mirrorCanon) {
				if err := json.Unmarshal(mirrorRaw, out); err != nil {
					return "", fmt.Errorf("source %s: %w", rawURL, err)
				}
				return mirrorLabel, nil
			}
			if mismatch == "" {
				mismatch = fmt.Sprintf("mirrors %s and %s returned different metadata (possible tampering)", mirrorLabel, a.label)
			}
			continue
		}
		if err := json.Unmarshal(body, out); err != nil {
			errs = append(errs, a.label+": invalid JSON: "+err.Error())
			continue
		}
		return a.label, nil
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if mismatch != "" {
		return "", fmt.Errorf("source %s: %s", rawURL, mismatch)
	}
	if mirrorRaw != nil {
		return "", fmt.Errorf("source %s: only one mirror route succeeded (%s); refusing unverified metadata: %s", rawURL, mirrorLabel, strings.Join(errs, "; "))
	}
	return "", fmt.Errorf("source %s failed: %s", rawURL, strings.Join(errs, "; "))
}

// FetchSourceBytes downloads a small source document (e.g. a signature/checksum file) through
// the same fallback chain.
func FetchSourceBytes(ctx context.Context, cfg config.Net, rawURL string, header http.Header) ([]byte, string, error) {
	if strings.TrimSpace(rawURL) == "" {
		return nil, "", fmt.Errorf("empty source URL")
	}
	to := cfg.Timeout()
	if to <= 0 {
		to = 8 * time.Second
	}
	var errs []string
	for _, a := range buildSourceAttempts(cfg, rawURL) {
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		ato := to
		if a.mirror && ato > 5*time.Second {
			ato = 5 * time.Second
		}
		b, err := fetchAttemptBytes(ctx, a, header, ato)
		if err != nil {
			errs = append(errs, a.label+": "+err.Error())
			continue
		}
		return b, a.label, nil
	}
	return nil, "", fmt.Errorf("source %s failed: %s", rawURL, strings.Join(errs, "; "))
}

// DownloadSourceFile downloads url into dst using the same fallback chain as FetchSourceJSON.
// Each failed attempt truncates dst before retrying; on success dst contains the full body.
func DownloadSourceFile(ctx context.Context, cfg config.Net, rawURL string, header http.Header, dst string) (string, error) {
	if strings.TrimSpace(rawURL) == "" {
		return "", fmt.Errorf("empty download URL")
	}
	var errs []string
	for _, a := range buildSourceAttempts(cfg, rawURL) {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		req, err := attemptRequest(ctx, a, header)
		if err != nil {
			errs = append(errs, a.label+": "+err.Error())
			continue
		}
		f, err := os.Create(dst)
		if err != nil {
			return "", err
		}
		if a.tr.ResponseHeaderTimeout == 0 {
			a.tr.ResponseHeaderTimeout = 15 * time.Second
		}
		resp, err := (&http.Client{Transport: a.tr}).Do(req)
		if err != nil {
			f.Close()
			errs = append(errs, a.label+": "+err.Error())
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 32<<10))
			resp.Body.Close()
			f.Close()
			errs = append(errs, fmt.Sprintf("%s: HTTP %d", a.label, resp.StatusCode))
			continue
		}
		_, copyErr := io.Copy(f, resp.Body)
		resp.Body.Close()
		closeErr := f.Close()
		if copyErr != nil {
			errs = append(errs, a.label+": "+copyErr.Error())
			continue
		}
		if closeErr != nil {
			errs = append(errs, a.label+": "+closeErr.Error())
			continue
		}
		return a.label, nil
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return "", fmt.Errorf("download %s failed: %s", rawURL, strings.Join(errs, "; "))
}
