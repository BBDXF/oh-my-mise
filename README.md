# oh-my-mise

> Make [mise](https://mise.jdx.dev) friendlier: one portable toolbox, more package sources, and optional network helpers for China environments.

**oh-my-mise** is a cross-platform companion for mise: a Go CLI plus a Web GUI that bundles a portable mise
and extends it with extra package sources, unified search and GitHub network acceleration.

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

1. [x] Repo skeleton + CLI framework (`omm`, stubs) + `docs/design.md` (draft)
2. [x] Research: Scoop alternatives — `docs/research/scoop.md`
3. [~] Research: GitHub proxy / hosts sources — `docs/research/github-proxy.md` (in progress)
4. [x] `plugins/mise-scoop` MVP (verified on Linux; Windows pending)
5. [~] Brew source resolver: `omm update/search/info` done; `omm install` (confirm + write mise config) pending
6. [ ] Go CLI core, network layer (mirror probing, rewrite/DNS override), Web GUI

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
