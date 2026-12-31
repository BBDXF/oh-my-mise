# GitHub access from mainland China: mirror sources, hosts sources, mise integration

Research notes for the mise-hub local rewrite proxy.
Date: 2026-12-31. Method: real fetches of every source below (raw files, GitHub API,
HTML pages) done from this machine; mirror data files quoted/counts verified live.
**Caveat: no latency sweeps of the mirrors themselves were run from this machine**
(WSL, not in mainland China) — latency figures quoted are the sources' own probe data.
Anything marked *(unverified)* was not confirmed live.

---

## 1. Machine-readable mirror lists

All sources converge on the same community pool (gh-proxy.com, ghfast.top, ghproxy.net,
edgeone.gh-proxy.org, ...). Recommendation: use **MirrorHub** as primary (only source with
machine-readable health + content verification + per-node capability), the others as
cross-check/fallback.

### 1.1 mihsian77/MirrorHub — PRIMARY (MIT, auto-updated several times/day)

Repo: `mihsian77/MirrorHub` (4 stars, pushed 2026-12-31T05:08:52Z, license MIT).
Commits touching `data/github/mirrors.json`: 2026-12-31T05:08, 2026-12-30T23:18,
2026-12-30T13:44 — i.e. multiple updates per day, machine-generated.
Header declares: `"license": "MIT"`, `"attribution_required": true`,
`"attribution_text": "节点由 MirrorHub 提供"`, `"freshness_hours": 14`.

Raw URLs (default branch `main`):

| File | Raw URL | Content |
|---|---|---|
| bootstrap | `https://raw.githubusercontent.com/mihsian77/MirrorHub/main/data/github/bootstrap.json` | 8 cold-start nodes |
| mirrors | `https://raw.githubusercontent.com/mihsian77/MirrorHub/main/data/github/mirrors.json` | 50 verified nodes |
| status | `https://raw.githubusercontent.com/mihsian77/MirrorHub/main/data/github/status.json` | 85 nodes w/ health |

MirrorHub's own bootstrap path (for cold start when GitHub raw is unreachable):
`https://mirrorhub-feedback.netlify.app/v1/data/mirrors.json` (from bootstrap.json `fetch_path`).

**bootstrap.json** — cold-start list; `nodes[]`: `{id, url, url_template: "{node_url}/{github_url}", latency_ms}`.
Policy in-file: try in `latency` ascending order; fall back to a bundled snapshot.
Current top nodes: `gh-proxy.gdpicp.top` (137 ms), `sina.dev` (166), `github.cnxiaobai.com` (258),
`ghproxy.mirror.skybyte.me` (270), `ghproxy.stevenzxs.cn` (355), `gh.dpik.top` (364),
`cdn.crashmc.com` (411), `gitproxy.127731.xyz` (441).

**mirrors.json** — the curated list. Top-level keys: `schema_version, source, source_url,
license, attribution_*, updated_at, verified_policy, usage_policy, allowlist_policy,
freshness_hours, contract, by_capability, count, nodes`. `count: 50`.
Node schema:

```json
{
  "id": "gh-proxy-gdpicp-top", "url": "https://gh-proxy.gdpicp.top", "domain": "...",
  "apex": "gdpicp.top", "category": "universal_proxy",
  "latency_ms": 137, "bandwidth_mbps": 2.0,
  "capabilities": ["clone", "raw", "release"],          // subset of clone/raw/release/api
  "url_template": "{node_url}/{github_url}",
  "last_verified_at": "2026-12-31T05:08:46Z",
  "verification_evidence": {"url": "...", "http_status": 200, "content_matched": true, "checked_at": "..."},
  "success_rate": 1.0, "checks_total": 34, "failure_reasons": {},
  "range_ok": true, "release_range_ok": true
}
```

`contract` gives the four URL forms MirrorHub verified:

```
raw:     {node}/https://raw.githubusercontent.com/{owner}/{repo}/{ref}/{path}
release: {node}/https://github.com/{owner}/{repo}/releases/download/{tag}/{file}
clone:   git clone {node}/https://github.com/{owner}/{repo}.git
api:     {node}/https://api.github.com/{path}
```

45 of 50 nodes support `release`; capability counts: api 45, clone 48, raw 50, release 45 *(counted from the file)*.
Top latency nodes in mirrors.json: `hk.gh-proxy.org` 55 ms (api,clone,raw,release),
`v6.gh-proxy.org` 58, `edgeone.gh-proxy.org` 72, `axisnow.gh-proxy.org` 74,
`cdn.gh-proxy.org` 79, `v4.gh-proxy.org` 95, `git.820828.xyz` 108, `gh.996986.xyz` 112.
(`cdn.jsdelivr.net`/`gcore.jsdelivr.net` appear as raw-only nodes.)
Note the probe location of MirrorHub is not stated — treat latencies as CN/HK-leaning *(unverified)*.

**status.json** — live health, schema `{version, checked_at, summary{total,online,verified,unstable,...},
nodes{id -> {status, latency_ms, avg_latency_ms, consecutive_failures, last_check, history[10],
bandwidth_mbps, verified, capabilities, verified_at, checks_total, checks_passed,
failure_reasons, last_verified_url, last_verified_http_status, range_ok, range_error,
release_range_ok, release_range_error}}}`.
Snapshot 2026-12-31T05:08:46Z: total 85, online 76, verified 75, unstable 9, offline 0, dead 0.
Example node `gh-proxy-com`: latency 177 ms, avg 162, bandwidth 2.6 Mbps, capabilities
`raw,release,clone,api`, 34/34 checks passed, `release_range_ok: true`.

### 1.2 dasong-hu/github-access — flat list, no health data

Raw: `https://raw.githubusercontent.com/dasong-hu/github-access/main/scripts/mirrors.json`
Schema: flat JSON array of 146 URL strings (trailing slash), e.g. `https://gh-proxy.com/`,
`https://ghfast.top/`, `https://cdn.gh-proxy.org/`. No license (repo `license: null`),
**one commit total** (file added 2026-12-24, never updated since), no health/capability data.
Useful only as a seed/dedupe corpus. 0 stars.

### 1.3 XIU2/UserScript — embedded JS list, manually curated, GPL-3.0

Raw: `https://raw.githubusercontent.com/XIU2/UserScript/master/GithubEnhanced-High-Speed-Download.user.js`
(repo GPL-3.0, 10.3k stars, last push 2026-09-07).
Not JSON: arrays of `['<prefix>/https://github.com', '<region>', '<note>']` inside
`download_url_us` (release/download, ~24 uncommented), `clone_url` (~5 active),
`raw_url` (~9 active, incl. `fastly.jsdelivr.net/gh`). Commented-out entries mark dead
mirrors — nice signal but requires JS parsing. No update schedule; no API.
 GPL-3.0 applies to the script text, so extract hosts (facts) rather than shipping the file.

### 1.4 Kototoro-app/Kototoro — docs/github-mirrors.json, Apache-2.0

Raw: `https://raw.githubusercontent.com/Kototoro-app/Kototoro/devel/docs/github-mirrors.json`
(default branch is `devel`, not `main`).
Schema: `{version: "2.0.0", updatedAt: "2026-08-31", source, mirrors: [{id, name, host,
strategy: "PREFIX"|"NATIVE", note}]}` — **27 mirrors**, all PREFIX, derived from XIU2's list.
Hand-maintained (updatedAt is 4 months old). The app syncs it via a CDN-first candidate chain
(jsdmirror → jsdelivr → fastly → gcore → raw.githubusercontent as last resort), a good
pattern for our own list fetching. Repo Apache-2.0, 802 stars.

### 1.5 mirroradar.com — HTML-embedded JSON, 6 mirrors

Page: `https://mirroradar.com/`. Data is inlined:
`<script type="application/json" id="gh-mirror-data">` with 6 entries
`{id, name, prefix, homepage, capabilities: ["release","archive","raw","clone"], note}`
(gh-proxy.com, xsadwsd.kdns.fr, github.ednovas.xyz, tvv.tw, ghproxy.imciel.com, fastgit.cc).
Client-side auto-probe JS (`auto-probe.*.js`) measures latency in the browser; **no public
API endpoint**, no license. Scrape the HTML if needed; low value (6 mirrors).

### 1.6 moretools.app — server-rendered HTML, ~114 prefixes

Page: `https://www.moretools.app/en/github-proxy` (Next.js). Mirror prefixes are rendered
server-side into the HTML (`font-mono` spans, e.g. `https://gh-proxy.com/`, `https://ghfast.top/`,
`https://ghproxy.net/`, `https://mirror.ghproxy.com`-style entries, incl. some unique ones:
`ghproxy.cc`, `hub.gitmirror.com`, `gitproxy.click`, `proxy.yaoyaoling.net`, `tvv.tw`).
Count extracted: **114 distinct prefixes**. No public API, no license stated; overlaps the
github-access list heavily. HTML-scrape only; good for discovering names absent elsewhere.

### 1.7 Recommendation

1. Primary feed: MirrorHub `mirrors.json` (rich, verified, auto-updated, MIT w/ attribution).
2. Bootstrap: MirrorHub `bootstrap.json` (8 nodes) + netlify `fetch_path` fallback.
3. Health: MirrorHub `status.json` for cold-start ranking; own probes for runtime.
4. Cross-check/expansion: github-access flat list + moretools scrape; dedupe by apex domain.
5. Keep XIU2/Kototoro as schema inspiration and last-resort static fallback (bundle a snapshot).

---

## 2. Hosts / IP sources (DNS override, no admin rights)

### 2.1 521xueweihan/GitHub520 — PRIMARY

- Hosts text: `https://raw.hellogithub.com/hosts` — standard hosts format, 40 entries,
  footer `# Update time: 2026-12-31T15:53:24+08:00` (updated daily via GitHub Action).
- JSON: `https://raw.hellogithub.com/hosts.json` — array of `[ip, host]` pairs, 40 entries,
  no timestamp field in the JSON itself (use the hosts footer or HTTP `Last-Modified`).
- Repo: 30.9k stars, pushed 2026-12-31T08:12Z, **no license file** (repo API `license: null`);
  content is factual IP→domain data.
- Domains covered: `github.com` (20.6.7.17), `api.github.com` (20.205.243.168),
  `codeload.github.com` (20.247.166.65), `objects.githubusercontent.com`,
  `raw.githubusercontent.com`, `media/avatars[0-5]/camo/cloud/desktop/favicons/user-images/
  private-user-images.githubusercontent.com` (all 185.199.110.133 — Fastly),
  `gist.github.com`, `github.githubassets.com`, `github.io`, `github.blog`, `githubstatus.com`,
  `github.community`, `central/live/alive/collector/education.github.com`,
  `pipelines.actions.githubusercontent.com`, `vscode.dev`,
  legacy S3 buckets: `github-cloud.s3.amazonaws.com`, `github-com.s3.amazonaws.com`,
  `github-production-release-asset-2e65be.s3.amazonaws.com`,
  `github-production-repository-file-5c1aeb.s3.amazonaws.com`,
  `github-production-user-asset-6210df.s3.amazonaws.com`,
  `github.global.ssl.fastly.net`, `github.map.fastly.net`.
- **Not covered**: `release-assets.githubusercontent.com`, `ghcr.io`, `pkg.github.com`,
  `objects.githubusercontent.com` alternate IPs (single Fastly IP only).

### 2.2 ineo6/hosts — MIT, daily

- Raw: `https://raw.githubusercontent.com/ineo6/hosts/master/hosts` (GitLab mirror:
  `https://gitlab.com/ineo6/hosts`). ~37 entries, footer `# Update at: 2026-12-31 08:52:29`
  (daily). Repo MIT, 5.4k stars.
- Different IP set (looks like a different GitHub region/POP): `github.com` 20.29.134.23,
  `api.github.com` 20.29.134.17, `codeload.github.com` 20.29.134.24, Fastly IPs
  185.199.108-111.x, plus `raw.github.com`, `copilot-proxy.githubusercontent.com`.
- No JSON variant (hosts text only) — parse it.
- Use as the second opinion: if GitHub520 IPs fail, try ineo6's.

### 2.3 "No admin rights" reality

Writing `/etc/hosts` (or Windows `drivers\etc\hosts`) needs root. Without admin rights the
DNS override must live **inside our process**: a Go custom `net.Resolver`/`DialContext` that
resolves the pinned domains to the known-good IPs itself (hosts-file semantics implemented
in the dialer). This also lets us pick per-domain IPs and re-resolve on failure. This is the
recommended approach; the hosts files above are just the IP databases. *(Design note, not a
source.)*

### 2.4 release-assets.githubusercontent.com

Absent from both GitHub520 and ineo6 (checked by grep of both files). Release asset
downloads 302 from `github.com/.../releases/download/...` to
`objects.githubusercontent.com` (newer) or the S3 `github-production-release-asset-*`
buckets (older) — both of which ARE covered. `release-assets.githubusercontent.com` is used
by newer asset flows; pin it too if observed, or route release downloads through a prefix
mirror instead. *(Partially unverified — domain observed in the wild, not in these lists.)*

---

## 3. Mirror testing (status: planned, not yet run)

Instruction cut-off: the latency sweep was not executed from this machine. Planned matrix:

- Candidates: top-15 distinct from MirrorHub mirrors.json (by latency, capability=release):
  `hk.gh-proxy.org`, `v6.gh-proxy.org`, `edgeone.gh-proxy.org`, `axisnow.gh-proxy.org`,
  `cdn.gh-proxy.org`, `v4.gh-proxy.org`, `git.820828.xyz`, `gh.996986.xyz`, `gp.871201.xyz`,
  `edgeone.gh-proxy.com`, `github.boringhex.top`, `gh.198962.xyz`, `github.788787.xyz`,
  `hub.ddayh.com`, `github.ihnic.com` + direct GitHub baseline.
- Probes (short timeouts, ~8 s):
  1. Release asset, range request first bytes:
     `{mirror}/https://github.com/BurntSushi/ripgrep/releases/download/14.1.1/ripgrep-14.1.1-x86_64-unknown-linux-musl.tar.gz`
     with `Range: bytes=0-1023` → expect 206, check `Content-Range`, measure TTFB + throughput
     (download the 1 KiB).
  2. Raw: `{mirror}/https://raw.githubusercontent.com/octocat/Hello-World/master/README` → 200 + body check.
  3. API: `{mirror}/https://api.github.com/repos/octocat/Hello-World` → 200 + JSON check.
  4. Clone: `git ls-remote {mirror}/https://github.com/octocat/Hello-World.git HEAD` (cheap).
- Scoring: EWMA of TTFB, success rate over N probes, Range support flag, bandwidth sample.
- **Caveat**: this machine is not in mainland China; results measure generic reachability,
  NOT CN reachability. MirrorHub's own numbers (section 1.1) are the CN-leaning signal.

---

## 4. URL prefix forms and mise integration

### 4.1 Prefix forms seen in the wild

| Form | Example | Users |
|---|---|---|
| `{mirror}/{full-absolute-url}` | `https://gh-proxy.com/https://github.com/o/r/releases/download/...` | gh-proxy.com family, ghfast.top, ghproxy.net, MirrorHub contract, kototoro PREFIX |
| `{mirror}/github.com/{path}` | `https://cors.isteed.cc/github.com/o/r/...`, `https://raw.ihtw.moe/github.com/...` | XIU2 entries |
| `{mirror}/{host-no-slash}/{path}` (query style) | `https://down.npee.cn/?https://github.com/...` | npee |
| jsDelivr `gh` for raw only | `https://fastly.jsdelivr.net/gh/o/r@ref/path` | XIU2 raw list; 50 MB limit, no `v1.2.3`-style branch refs |
| jsDelivr CN endpoints | `cdn.jsdmirror.com`, `testingcf.jsdelivr.net`, `gcore.jsdelivr.net` | kototoro sync chain, MirrorHub raw nodes |
| hosts pinning | IP → domain in resolver | GitHub520/ineo6 |
| ghcr/brew bottles | `HOMEBREW_BOTTLE_DOMAIN` → USTC/TUNA (`https://mirrors.ustc.edu.cn/ghcr.io/v2/...`, TUNA equivalent) | *(unverified — not fetched this session)* |
| npmmirror binaries | `NVM_NODEJS_ORG_MIRROR`, `ELECTRON_MIRROR`, etc. → `https://npmmirror.com/mirrors/...` | *(unverified)* |

### 4.2 What mise natively supports (quoted from mise.jdx.dev, v2026.12.22)

**`url_replacements` — THE native mechanism** (`https://mise.jdx.dev/url-replacements.html`,
settings ref `configuration/settings.html`):

> "The `url_replacements` setting rewrites the URLs that mise's HTTP client requests, so
> release metadata and artifact downloads can go through an internal mirror or proxy. It also
> covers Conda channel metadata and the HTTP requests that vfox plugins make through their
> `http` module. It does not rewrite requests made by asdf plugin scripts, commands a plugin
> runs (such as `curl`), Git, or an external package manager; configure those clients
> separately."

Official GitHub example from the docs (prefix-mirror friendly, no regex needed):

```toml
[settings.url_replacements]
"https://github.com/"     = "http://pkgproxy.internal:8080/generic/github/"
"https://api.github.com/" = "http://pkgproxy.internal:8080/generic/github-api/"
```

Key semantics (all quoted/paraphrased from the docs page):
- Plain key matches **anywhere** in the URL, every occurrence replaced; include scheme +
  trailing slash to pin one host. `regex:` prefix = Rust regex, first match replaced,
  `$1` captures supported.
- Rules run in order; **first rule that changes the URL wins** (no chaining).
- `MISE_URL_REPLACEMENTS` (JSON object env var) **replaces** the combined rules.
- Credentials (`Authorization`, tokens, `user:pass@`) are **dropped when the rule changes
  host** — good security property for public mirrors.
- "Reroute the API only if the proxy serves it: doing so also stops mise from using
  `mise-versions` for GitHub release and attestation metadata." + rerouted API can't confirm
  repo renames → attestations must name the repo exactly.
- "URL replacements are routing rules, not an allow list."

**Per-tool mirror settings:**
- `node.mirror_url` / `MISE_NODE_MIRROR_URL` — default `"https://nodejs.org/dist/"`;
  "When unset, mise uses `NODE_BUILD_MIRROR_URL` from the environment, then the default."
  (nodejs.org dist mirror — CN mirrors: npmmirror/tsinghua, *(unverified)*.)
- `go.download_mirror` / `MISE_GO_DOWNLOAD_MIRROR` — default `"https://dl.google.com/go"`.
- `go.repo` / `MISE_GO_REPO` — repo used to list versions.
- `zig.use_community_mirrors` / `MISE_ZIG_USE_COMMUNITY_MIRRORS` — default `true`;
  "Every download is verified against the Zig Software Foundation's signing key, so a mirror
  cannot alter it." (model case for mirror+signature.)
- `npm.provenance_mirrors` / `MISE_NPM_PROVENANCE_MIRRORS` — pull-through npm registry
  mirrors that also serve attestations.
- `http.credentials` — per-host credentials for authenticated mirrors ("For a mirror or
  private server that needs a login on every read..."; global-only; applies after
  `url_replacements`).
- `extra_ca_certs` / `MISE_EXTRA_CA_CERTS` (global-only) — "PEM bundle of CA certificates
  mise trusts in addition to its usual roots... Use it when mise's HTTPS traffic passes
  through a proxy whose CA is not in the system trust store, such as a traffic-inspecting
  proxy." ← the MITM escape hatch, officially supported.
- `use_versions_host` — fetches version lists + "public GitHub release metadata and
  attestations from mise-versions before upstream APIs"; `url_replacements` on api.github.com
  disables mise-versions for that metadata.
- `github_relay.*` (`MISE_GITHUB_RELAY_*`) — **not a mirror**: it's the `mise ssh`
  private-repo relay (`bootstrap/github-relay.html`: remote host borrows local GitHub creds
  over SSH; clone/fetch, releases, archives; read-only; 8 MiB body cap). Do not confuse.

**Gap**: `url_replacements` covers mise's own HTTP client (core backends: github, aqua,
vfox http module, conda). It does NOT cover: git itself, asdf/plugin `curl` calls, brew,
npm/pip/cargo direct downloads. Those need separate handling (git `insteadOf`, env mirrors,
or the MITM proxy below).

### 4.3 The HTTPS problem and three designs

An `HTTPS_PROXY`-style local proxy receives `CONNECT host:443` — after that the tunnel is
opaque TLS. Without TLS interception the proxy can see SNI/host but **cannot rewrite paths**,
so a "rewrite proxy" behind plain `HTTPS_PROXY` is useless for prefix mirroring unless:
(i) the rewrite happens where the URL is constructed (before TLS), or
(ii) the proxy terminates TLS (MITM) and re-dials.

| Design | How | Covers | Cost |
|---|---|---|---|
| **A. Explicit URL rewrite (recommended)** | Our CLI/plugin rewrites URLs at request time; for mise also emit `[settings.url_replacements]` / `MISE_URL_REPLACEMENTS`; for git use `url.<mirror>/https://github.com/.insteadOf https://github.com/` | mise installs, our CLI, git | none (no root, no CA) |
| **B. MITM transparent proxy** | Local proxy with its own CA; `HTTPS_PROXY=http://127.0.0.1:port` + `extra_ca_certs`/`MISE_EXTRA_CA_CERTS` (mise) or `SSL_CERT_FILE` (curl/go) | everything incl. asdf curl, brew, npm | CA install (user-level trust; system-wide needs root), end-to-end TLS to GitHub lost → checksum policy mandatory |
| **C. Per-tool base URLs** | `node.mirror_url`, `go.download_mirror`, `HOMEBREW_BOTTLE_DOMAIN`, `NVM_NODEJS_ORG_MIRROR`, aqua/mise per-tool mirror options | specific tools only | per-tool config sprawl; no API/raw coverage |

**Recommended: A as primary, B as opt-in "transparent mode".**
- A: our Go CLI owns URL construction (download links, clone URLs, API calls) → rewrite to
  the ranked mirror prefix; write/merge `url_replacements` into mise global config
  (or export `MISE_URL_REPLACEMENTS`) so mise's own downloads follow; set git `insteadOf`
  for clones; hosts-style IP pinning implemented as a custom Go resolver for direct
  fallback (section 2.3).
- B: ship as an optional mode for third-party tools; generate the local CA once, require
  `extra_ca_certs`; rely on section-5 checksum policy because TLS end-to-end is gone.
- C: opportunistically set per-tool mirrors when known (node → npmmirror, go →
  golang.polari.cn / dl.google mirror, brew bottles → USTC/TUNA).

---

## 5. Trust & security

### 5.1 Integrity anchors (verify content, don't trust the mirror)

- **mise.lock** — pins per-artifact sha256 (and tree digests via `verify_installs`);
  install-time verification against the lock is the strongest anchor.
- **aqua registry checksums** — `pkg/checksum` entries in the aqua registry for aqua-installed
  tools; mise verifies against them.
- **GitHub release digests** — the release API exposes asset digests; attestations/SLSA
  (`MISE_GITHUB_SLSA`, `github.slsa`/attestation settings) provide provenance.
- **Upstream signatures** (zig model): verify against the vendor key regardless of transport.
- **MirrorHub content verification** — `verification_evidence.content_matched` means the
  source already compared real content against expectations; prefer verified nodes.

### 5.2 Risks of third-party prefix mirrors

- Content tampering/substitution (mirror controls bytes) — mitigated only by checksums.
- Metadata leakage: mirror sees your IP, repo names, tokens in URLs (stripped by mise when
  host changes, but our own code must strip too), download timing.
- Stale/incorrect caching (some mirrors cache ~10 min–2 h; wrong `Content-Range` behavior —
  MirrorHub even tracks `range_ok`/`release_range_ok` per node).
- Domain churn: `.xyz`/`.top` domains expire; allowlist/blocklist policy needed (MirrorHub
  ships `domain_allowlist.json`/`domain_blocklist.json`).
- Hosts-IP staleness: GitHub rotates IPs; a pinned IP can go dark between updates (daily
  updates limit the window; always keep direct fallback).

### 5.3 Recommended policy

1. **Checksum-first**: every asset download verified against mise.lock/aqua/known digest;
   a checksum mismatch = poison → blacklist that mirror for a cooldown, retry next.
2. Mirrors are **untrusted transport**; original GitHub URLs (metadata) are preferred when
   reachable; mirror only for downloads when direct fails or is slow.
3. Never send GitHub tokens to mirror hosts (strip on host change, like mise does).
4. Prefer nodes with `verified: true` + `release_range_ok: true` (MirrorHub data).
5. Attribution: MirrorHub data requires `节点由 MirrorHub 提供` in product UI
   (`attribution_required: true`) — put it in settings/about.
6. Pin the list sources by content hash where possible; fetch mirror lists via the
   jsDelivr-chain pattern (Kototoro) so refreshing doesn't depend on GitHub.

---

## 6. Health-check algorithm & config shape

### 6.1 Algorithm

1. **Seed**: bootstrap.json (8 nodes) → fetch mirrors.json via each seed in latency order
   (MirrorHub fetch_path as netlify fallback) → merge status.json health.
2. **Probe** (per candidate, parallel, 5 s timeout):
   - raw probe: `GET {mirror}/https://raw.githubusercontent.com/octocat/Hello-World/master/README`
     (small, stable, content-comparable) → status + body hash + TTFB.
   - release probe: `Range: bytes=0-1023` on a known release asset → require 206 + valid
     Content-Range (many mirrors break ranges).
   - api probe (only for nodes claiming `api`).
3. **Score**: `score = 0.6·(1/ewma_ttfb) + 0.3·success_rate + 0.1·bandwidth_score`;
   capability filter first (need `release` for assets, etc.).
4. **Cache**: ranked list in `~/.cache` (or mise cache dir) with TTL 15 min; refresh in
   background; cold start uses last cache, then bootstrap.json.
5. **Failover at runtime**: on timeout/5xx/bad-range/**checksum mismatch** → mark node
   `degraded` (2 consecutive failures) or `poisoned` (checksum mismatch, 1 h cooldown),
   advance to next candidate; re-probe poisoned/degraded nodes lazily.
6. **Direct fallback**: after all mirrors fail → direct GitHub via pinned-IP resolver
   (GitHub520 IPs, then ineo6 IPs), then normal DNS.

### 6.2 Config shape (JSON; TOML equivalent for mise section)

```json
{
  "version": 1,
  "sources": [
    {"id": "mirrorhub", "url": "https://raw.githubusercontent.com/mihsian77/MirrorHub/main/data/github/mirrors.json",
     "format": "mirrorhub.mirrors.v1", "license": "MIT", "attribution": "节点由 MirrorHub 提供"},
    {"id": "mirrorhub-bootstrap", "url": ".../bootstrap.json", "format": "mirrorhub.bootstrap.v1"},
    {"id": "mirrorhub-status", "url": ".../status.json", "format": "mirrorhub.status.v1"}
  ],
  "hosts_sources": [
    {"id": "github520", "url": "https://raw.hellogithub.com/hosts", "format": "hosts", "ttl_hours": 24},
    {"id": "ineo6", "url": "https://raw.githubusercontent.com/ineo6/hosts/master/hosts", "format": "hosts", "ttl_hours": 24}
  ],
  "policy": {
    "probe": {"timeout_s": 5, "interval_min": 15, "concurrency": 8},
    "failover": {"degraded_after": 2, "poison_cooldown_h": 1, "max_candidates": 5},
    "verify_checksums": true,
    "strip_credentials_on_host_change": true,
    "prefer": ["verified", "release_range_ok"]
  },
  "rewrite": {
    "mode": "prefix",
    "templates": {
      "release": "{node}/https://github.com/{owner}/{repo}/releases/download/{tag}/{file}",
      "raw": "{node}/https://raw.githubusercontent.com/{owner}/{repo}/{ref}/{path}",
      "api": "{node}/https://api.github.com/{path}",
      "clone": "{node}/https://github.com/{owner}/{repo}.git"
    },
    "mise": {"url_replacements": {"https://github.com/": "<selected-node>/"}, "api_rule": false}
  }
}
```

(`mise.api_rule: false` by default per docs: rerouting only release downloads keeps
mise-versions working; only reroute api.github.com if the mirror truly proxies it.)

---

## Source index

| Source | URL | Fetched 2026-12-31 |
|---|---|---|
| MirrorHub mirrors | raw.githubusercontent.com/mihsian77/MirrorHub/main/data/github/mirrors.json | ✅ 50 nodes |
| MirrorHub status | .../status.json | ✅ 85 nodes, summary |
| MirrorHub bootstrap | .../bootstrap.json | ✅ 8 nodes |
| github-access | raw.githubusercontent.com/dasong-hu/github-access/main/scripts/mirrors.json | ✅ 146 URLs |
| XIU2 userscript | raw.githubusercontent.com/XIU2/UserScript/master/GithubEnhanced-High-Speed-Download.user.js | ✅ parsed |
| Kototoro | raw.githubusercontent.com/Kototoro-app/Kototoro/devel/docs/github-mirrors.json | ✅ 27 mirrors |
| mirroradar | mirroradar.com (inline `#gh-mirror-data`) | ✅ 6 mirrors |
| moretools.app | www.moretools.app/en/github-proxy | ✅ 114 prefixes |
| GitHub520 | raw.hellogithub.com/hosts + /hosts.json | ✅ 40 entries, daily |
| ineo6/hosts | raw.githubusercontent.com/ineo6/hosts/master/hosts | ✅ ~37 entries, daily |
| mise docs | mise.jdx.dev/url-replacements.html, /configuration/settings.html, /bootstrap/github-relay.html | ✅ quoted |