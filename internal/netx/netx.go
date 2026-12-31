// Package netx is the optional China-environment network layer (all off by default):
//   - mirrors.go: fetch a MirrorHub-style list, health-probe, rank, cache, and render
//     mise `url_replacements` (mise's own HTTP client + vfox plugins; no MITM, no proxy).
//   - hostsproxy.go: local HTTP CONNECT proxy that dials known GitHub IPs (for git/curl etc).
package netx

// Attribution is required by the MirrorHub license terms when its list is used.
const Attribution = "Mirror list by MirrorHub (https://mihsian77.github.io/MirrorHub/) - 节点由 MirrorHub 提供"
