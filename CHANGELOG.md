# Changelog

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
