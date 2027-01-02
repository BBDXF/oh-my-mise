# Changelog

## v0.4.5
- Tray icon on XFCE (and other hosts that prefer the SNI `IconName` property): also call `systray.SetIconName` with a standard theme icon (`application-x-executable`) as a fallback, so the tray no longer shows a blank slot on hosts that ignore `IconPixmap`; hosts that honour `IconPixmap` still show the generated icon.
- Web usage guide / tutorial: the GitHub-search and `github:`-install sections are rewritten from `>` blockquotes into standard Markdown (`##`/`###` headers, `-` lists, fenced code blocks) so the embedded renderer formats them cleanly.

## v0.4.4
- Web usage guide rendering: the Markdown renderer now supports `>` blockquotes (strips the `>` prefix, recursively renders the inner content so code blocks / lists / inline markup work inside a quote, styled with a left border). The GitHub-search section of the usage guide is written as blockquotes, which previously rendered with a stray `>` on every line and mangled the paragraph breaks.
- Docs: `docs/tutorial.md` notes that the GUI never serves the page itself — it always connects to a real `omm` server (reuses a running daemon, or starts a short-lived `omm serve` child for the window's lifetime), so its content always matches `omm serve`/`omm daemon` even if `omm-gui` is an older build.

## v0.4.3
- The Web GUI never serves the page itself anymore: `omm gui` and the `omm-gui` tray/window now connect to a real `omm` server (reusing a running daemon, otherwise starting a short-lived `omm serve` child for the window's lifetime). The GUI therefore always shows exactly the content the `omm` binary provides, regardless of how old the omm-gui build is — no more duplicate embedded web copy being served. `gui.EnsureServer` centralizes reuse-or-spawn plus lifecycle cleanup.

## v0.4.2
- Documentation: explain which GitHub release asset mise's `github:` backend actually installs (native archives like tar.gz/zip first, single-file binaries like AppImage second, system installers `.deb`/`.rpm`/`.msi`/`.dmg` never auto-selected) plus how to pin one via `[tool.options."github:owner/repo"] asset_pattern`. Added to `docs/tutorial.md` and the Web usage guide (embedded `usage.md`).

## v0.4.1
- GitHub official repository search (`api.github.com/search/repositories`) as a **regular search source**, gated by the new `search.github_min_results` threshold (default `10`: run it when the other sources return fewer results; `0` = always; `--source github` forces it). `omm install` falls back to `github:owner/repo` candidates with exact-name match (confidence 80) and release-asset checks when nothing local matched, with dedup against existing candidates.
- Requests reuse the unified fallback chain (upstream proxy > hosts IP > mirrors > direct) and never forward `GITHUB_TOKEN` to third-party mirrors; GitHub 403 rate-limits print a `GITHUB_TOKEN` hint. Documentation (`docs/tutorial.md`, Web usage guide, README) updated.

## v0.4.0 (2027-01-02)
- Network plan A for `hosts_ip`: mise GitHub downloads go through the local gateway (`http://127.0.0.1:7789/__omm/github/...`) with a fixed chain `upstream proxy > hosts IP > healthy GitHub mirrors`; when hosts fails it automatically falls back to mirrors instead of direct. Effective upstream resolves from `net.upstream_proxy` or inherited `HTTPS_PROXY`/`HTTP_PROXY`/`ALL_PROXY`; mise proxy env is unified to the gateway with loopback `NO_PROXY`; local proxy supports HTTP/SOCKS5 upstreams and hot-reloads hosts/mirrors.
- Bootstrap without direct GitHub: built-in seed mirrors plus a source fallback chain (`upstream > hosts > mirrors > direct`) for mirror lists, hosts lists, `omm setup` release metadata and the mise archive. Single-mirror metadata is allowed by default; opt-in `net.verify_metadata` (two-mirror agreement) and `net.verify_checksums` (mise archive SHA256) restore stricter checks. GitHub tokens are never forwarded to mirrors.
- Daemon/CLI/Web network state: `POST /api/reconcile` plus CLI notifications apply config/network changes immediately; status API and Web panel show effective upstream, gateway route, unified mise proxy env and mirror fallback; setup refreshes hosts when `hosts_ip` is enabled.
- Web GUI: search results open the detail modal; local install/uninstall has a project-scope selector with an explicit project directory; version picker toggles between list and manual input without layout jumps; job console shows real job status and reconnect state; Linux native-window errors now explain the required `omm-gui` helper and GTK/WebKit runtime libraries.
- Search and commands: multi-word queries in mise search, brew index and system package managers; apt multi-word search avoids `--names-only`; `omm uninstall` runs `unuse` + `prune` unless `--keep-config`; Web install/uninstall APIs accept a project directory for local operations.

## v0.3.0 (2027-01-01)
- Every non-omm command is passed to the portable mise (`omm run`, `omm tasks`, `omm use`, `omm set`, `omm trust`, `omm prune`, ...), with omm's isolated dirs, mirrors and the scoop plugin; `omm install` without arguments = `mise install`; `omm usage` prints the guide, also shown in the Web GUI (使用说明).
- `omm-gui` now has a system-tray icon (open window, refresh caches, check for updates, quit); closing the window keeps the tray. `omm-gui --no-tray` = plain window. On desktops without a tray host (stock GNOME) it falls back to a plain window. Unverified on real desktops.

## v0.2.0 (2026-01-01)
- Scoop `depends` (installed into the app's own `.omm-deps`, PATH/env merged), aqua versions in search (cached).
- Web GUI: package info, outdated/upgrade, bucket management, cache clean, setup banner.
- `omm self-update` (release archive, sha256-verified), `omm self-uninstall [--purge]`, `omm versions <tool>`.
- Security: the portable mise download is verified against the release's sha256 (mirrors are untrusted transports).
- Web GUI: version picker for installs (`/api/versions`); aqua `http` packages skip version lookups.
- `omm daemon stop` is graceful on every OS (API shutdown), `scripts/windows-verify.ps1` for Windows verification.

## v0.1.1
- Linux `omm` is pure Go (no webkit dependency); the native window lives in `omm-gui`.

## v0.1.0 (withdrawn)
- First public build; Linux binary required libwebkit2gtk at start-up.
