# oh-my-mise

> Make [mise](https://mise.jdx.dev) friendlier: one portable toolbox, more package sources, and optional network helpers for China environments.

**oh-my-mise** is a cross-platform companion for mise: a Go CLI plus a Web GUI that bundles a portable mise
and extends it with extra package sources, unified search and GitHub network acceleration.

> 中文完整教程（安装、让 shell 直接调用、工具管理、国内网络加速）：[docs/tutorial.md](docs/tutorial.md)

## Why

- On Windows, [Scoop](https://scoop.sh) has the richest catalog; on Linux, mise is the best fit; Homebrew has ~7,000 Linux formulae.
  There is no single tool that unifies them, and in China environments their downloads are often slow or unreliable.
- mise is extensible (vfox/Lua backend plugins) but has no Scoop or Homebrew source, and no friendly search/GUI.

## Goals

1. **Scoop backend for mise (Windows)** — a vfox backend plugin (`plugins/mise-scoop`) that installs Scoop-bucket
   packages through mise (`mise use scoop:<app>`) without needing Scoop itself. Start with "simple" manifests
   (url + hash + bin); fall back clearly for packages that need PowerShell installer scripts.
   Builds on the semantics of existing Scoop re-implementations (hok/libscoop, rake, sfsu, ...).
2. **Homebrew as an index source (Linux/macOS)** — use brew's formula metadata only as a *discovery index*.
   Resolve each formula to its upstream project (GitHub / GitLab / npm / PyPI / crates.io), propose the
   mise-supported way to install it (`aqua:`, `github:`, `npm:`, `pipx:`, `cargo:`), and install only after
   the user confirms. Source-only or dependency-heavy formulae are flagged as unsupported.
3. **Cross-platform CLI + Web GUI** (Go; native OS window later) that:
   - embeds a **portable mise** (isolated data/config/cache dirs, no system pollution) plus the two features above;
   - provides **unified search** across mise registry, aqua registry, Scoop buckets and the Homebrew index;
   - offers **optional China-environment network support** (off by default, enable only if needed):
     public GitHub proxy mirrors and hosts/IP overrides, with dynamic health-checked lists and checksum
     verification so third-party mirrors are not blindly trusted. It complements, and does not replace,
     whatever network setup (including a VPN/proxy) you already use.

## Roadmap

1. [x] Repo skeleton, CLI framework (`omm`)
2. [x] Research: Scoop alternatives (`docs/research/scoop.md`), GitHub proxy/hosts (`docs/research/github-proxy.md`)
3. [x] `plugins/mise-scoop`: backend plugin with old versions (bucket commit history); verified on Linux, Windows pending
4. [x] Brew index -> upstream resolver (`omm update|search|info`)
5. [x] Unified config (`omm config`, `~/.oh-my-mise/config.toml`)
6. [x] `omm setup` (portable mise + embedded plugins), `omm mise`, `omm install` (candidates -> confirm -> `mise use -g`), `omm doctor`
7. [x] Optional China-env helpers: `omm net` (MirrorHub list, health probe, mise `url_replacements`, local CONNECT proxy with hosts/IP override)
8. [x] Scoop phase 2: built-in extractor + official 7-Zip download, PowerShell hook prelude (from gelato), msi/innosetup (Windows paths unverified)
9. [x] CLI completion: list/uninstall/activate/env/bucket/upgrade/outdated/which/exec, `--json`
10. [x] Daemon + Web GUI: `omm serve` / `omm daemon`, local proxy and scheduled refresh in one process, autostart templates
11. [x] More indexes in unified search: aqua-registry (on), conda-forge (opt-in, `conda.enabled`), Homebrew casks (macOS)
12. [ ] Scoop `depends`, native OS window (winget dropped: its packages are mostly exe/msi installers that need admin, which a portable setup cannot use)
13. [ ] Security hardening (checksums for mirrored downloads, signature of mirror list, ...) — deliberately last

## All of mise, through omm

Commands omm does not define itself are handed to the portable mise, so `omm run build`, `omm tasks`, `omm use scoop:jq`,
`omm set FOO=bar`, `omm trust`, `omm prune` ... work as in mise, with omm's isolated directories, mirrors and the bundled
Scoop plugin (`"scoop:jq" = "latest"` in a project `mise.toml` just works). `omm mise <cmd>` reaches mise's own version of
a command omm shadows (`list`, `doctor`, `env`, ...). `omm usage` prints the full guide (also in the Web GUI).

## Install (release archive)

Download the archive for your OS/arch from the GitHub release (`omm-<version>-<os>-<arch>.tar.gz` / `.zip`, with
`SHA256SUMS`), unpack anywhere, run `omm setup`. The archive contains `omm`, `QUICKSTART.txt` and an `omm-data/`
folder (its presence = portable mode: all data stays next to the binary). Windows also has `omm-gui.exe`
(no console window). Releases are built by `.github/workflows/release.yml` on a `v*` tag; `scripts/package.sh`
builds one archive locally. A step-by-step tutorial (verification, `omm setup`, `omm path install`, tool
management and China-network helpers) lives in [docs/tutorial.md](docs/tutorial.md).

## Quick start

```
omm config init            # writes a commented ~/.oh-my-mise/config.toml
omm setup                  # portable mise (+ scoop plugin on Windows)
omm update                 # force-refresh caches (scoop buckets+index, brew index, ...); omm setup does this up front
omm cache status           # all caches, age, size; one TTL for everything: [cache] ttl
omm search ripgrep
omm search freelens        # fewer than search.github_min_results (default 10; 0=always) local hits -> GitHub repo search appended
omm install ripgrep        # shows candidates, asks, then `mise use -g`
omm net enable mirrors     # optional: GitHub mirror via mise url_replacements (seed mirrors bootstrap the list and setup)
omm versions ripgrep --last 5  # installable versions (old Scoop versions included)
omm self-update --check    # newer omm release? (`omm self-update` verifies the sha256 and swaps the binaries)
omm self-uninstall         # undo PATH/autostart/daemon; --purge also deletes all data
omm path print|install    # opt-in: put omm + installed tools on PATH (shell rc block / Windows user env); `uninstall` reverts
omm serve                  # Web GUI + API (+ local proxy, scheduled refresh); Ctrl+C leaves nothing behind
omm daemon start           # same, in the background; `omm daemon status` prints the login URL
omm daemon autostart print # show what start-at-login would install (`install` to do it)
```

## Standalone vs daemon

`omm` is a plain binary: every command works on its own, writes only under `OMM_HOME`, never starts anything in
the background and never edits shell rc files. The daemon is optional; when one is running, `install`,
`uninstall` and `update` are handed to it (one job queue, its proxy). Use `--standalone` / `OMM_STANDALONE=1` to
ignore it. Data directory: `$OMM_HOME`, else an `omm-data/` folder next to the binary (portable), else
`~/.oh-my-mise`. The Web API listens on loopback only and needs the token from `daemon.json`.

## Layout

```
cmd/omm         Go CLI entrypoint
internal/       core libraries
plugins/        mise plugins (Lua)
web/            Web GUI
docs/research/  research notes
```

## Status

Early planning/research. Nothing is released yet.

## License

MIT, see `LICENSE`. Third-party components: `dist/THIRD-PARTY.txt`.
