// Package netx is the optional China-environment network layer. Disabled by
// default. Two independent mechanisms:
//   - Rewriter: explicit URL rewriting to prefix mirrors, for downloads we issue.
//   - HostsProxy: local HTTP CONNECT proxy that dials chosen GitHub IPs (no MITM).
//
// Both draw from a health-checked, cached candidate list (Prober).
package netx

import "context"

type Mirror struct {
	URL       string // prefix, e.g. https://gh-proxy.com/
	LatencyMS int
	OK        bool
}

type Prober interface {
	// Refresh fetches candidate lists, probes them, ranks and caches the result.
	Refresh(ctx context.Context) error
	Best() []Mirror
}

type Rewriter interface {
	Rewrite(rawURL string) string // returns rawURL unchanged if disabled/not applicable
}
