# Scoop → mise backend plugin: research notes

Research for `plugins/mise-scoop`: a mise **vfox backend plugin** (Lua 5.1) that installs
Scoop-bucket packages on Windows **without requiring the Scoop PowerShell install**.

- Date: 2026-12-31. Status legend: **[V]** verified from source/docs in this session,
  **[U]** background knowledge, unverified — re-check before relying on it.
- Method: shallow clones in `/tmp/opencode/scoop-research/` (Scoop core + 8 bucket repos +
  7 alternative implementations), a Python manifest analyzer (`analyze2.py`), and the mise
  plugin docs. Clone/read status per repo is noted in §2.

---

## 1. TL;DR

- **Scoop is ~60% "simple" manifests.** Of 4,913 manifests in main+extras+versions, 60.2%
  have no installer/pre_install/post_install/uninstaller scripts (top-level or per-arch),
  no `innosetup`, no `.msi` URL; 49.0% are also pure-archive URLs (zip/7z/tar/…). main alone
  is 83.1% simple. **[V]**
- **Reference semantics live in 6 PowerShell files**: `lib/manifest.ps1`, `lib/install.ps1`,
  `lib/decompress.ps1`, `lib/download.ps1`, `lib/buckets.ps1`, `lib/core.ps1` (+ `versions.ps1`,
  `shortcuts.ps1`, `depends.ps1`, `schema.json`). All key behaviors are cited with file:line in §3. **[V]**
- ** mise already has the hard parts**: `http.download_file`, `checksum.verify`
  (`"<algo>:<hex>"` — same prefix syntax as Scoop hashes), `archiver.decompress` (zip/tar.*
  only), `cmd.exec` with a PowerShell shell escape hatch, `metadata.depends` for helper tools,
  and a per-plugin persistent cache dir. Backend hook contract: `BackendListVersions` /
  `BackendInstall` / `BackendExecEnv` (+ optional `BackendUninstall`, `BackendListTools`,
  `BackendSearchTools`). mise does **not** verify backend downloads — the plugin must. **[V]**
- **No standalone Scoop backend plugin found yet**: mise's only Scoop integration is the
  bootstrap *package-manager* plugin that shells out to `scoop` on PATH
  (jdx/mise discussion #13311 / PR #13324, `crates/mise-system-packages/src/scoop.rs`).
  A GitHub-wide search for a `vfox-scoop`/`mise-scoop` backend was not completed — **[U]**.
- **MVP**: bucket index (git clone or zipball) → manifest resolve → arch pick → download +
  hash verify → extract zip/7z/tar (7z via bundled/fetched 7-Zip) → shims/PATH + env +
  persist; everything else aborts with a clear "needs Scoop/PowerShell" message.

---

## 2. Existing candidates

### 2.1 Scoop itself (the reference) — https://github.com/ScoopInstaller/Scoop **[V]**

PowerShell, no compiled code. Install pipeline (`lib/install.ps1:16-90` `install_app`):

```
Get-Manifest → version check → arch pick → versiondir
  → Invoke-ScoopDownload (download + cache + hash check, per URL)
  → Invoke-Extraction   (decompress.ps1, dispatch by filename)
  → pre_install hook    (PowerShell scriptblock)
  → Invoke-Installer    (installer.file/args, then installer.script hook)
  → link_current        (junction apps/<app>/current → <version>)
  → create_shims (bin) → startmenu shortcuts → PS modules
  → env_add_path → env_set → persist_data → post_install hook
  → save scoop-manifest.json + scoop-install.json → show notes
```

### 2.2 mise/vfox ecosystem **[V unless noted]**

- **Bootstrap scoop manager** (mise ≥ 2026.9): `[bootstrap.packages] "scoop:ripgrep"`,
  `"scoop:extras/vscode"` — Rust code in `crates/mise-system-packages/src/scoop.rs` that runs
  `scoop install/bucket add/update/export`; **requires scoop on PATH** (docs:
  `docs/bootstrap/packages/scoop.md`; discussion jdx/mise#13311, PR #13324). Useful as prior
  art for name syntax (`bucket/app`, `latest`, pinned versions) and for the oh-my-mise GUI,
  not as an implementation.
- **vfox backend docs**: https://mise.jdx.dev/dev-tools/backends/vfox.html — `vfox:owner/repo`
  installs; plugin discovery via the `mise-plugins` org and https://github.com/version-fox/vfox-plugins.
- **Dedicated scoop backend plugin**: none found in the searches run here. Check the vfox
  plugin index and `mise-plugins` org for `scoop` before building — cheap check, not done. **[U]**
- Note: backend/plugin Lua is embedded in the mise binary (`crates/vfox`, PR jdx/mise#7369);
  backend hooks are a mise addition (upstream vfox CLI doesn't run them).

### 2.3 Scoop re-implementations (cloned to `/tmp/opencode/scoop-research/`, deep-read pending)

All were cloned `--depth 1`; **source reading was interrupted by the write-now instruction**,
so the "notes" column is background knowledge marked **[U]** — verify each against its README:

| Repo | Dir | Lang | Notes **[U]** |
|---|---|---|---|
| [chawyehsu/hok](https://github.com/chawyehsu/hok) | `hok/` | Rust | "libscoop" — Scoop manifest parser/installer library + CLI; goal: Scoop semantics without PowerShell; CN-community provenance (scoop-cn circles). Best-documented candidate to mine for semantics. |
| [nidara-duo/rake](https://github.com/nidara-duo/rake) | `rake/` | Rust (?) | Scoop-compatible installer; low visibility. |
| [winpax/sfsu](https://github.com/winpax/sfsu) | `sfsu/` | Go | Scoop-compatible installer; pairs with [winpax/sprinkles](https://github.com/winpax/sprinkles) (shim manager, replaces Scoop's shim exe). |
| [Bios-Marcel/spoon](https://github.com/Bios-Marcel/spoon) | `spoon/` | Go | Installs Scoop manifests standalone; author also active around scoop tooling. |
| [Ash258/Scoop-Core](https://github.com/Ash258/Scoop-Core) | `Scoop-Core/` | Go + PS | "Shovel" — Scoop core rewrite by a Scoop maintainer; most likely to mirror core semantics closely (incl. how PS script hooks are run). |
| [usegelato/gelato](https://github.com/usegelato/gelato) | `gelato/` | ? | Scoop-compatible installer, low visibility. |
| [DarbotLM/scooper](https://github.com/DarbotLM/scooper) | `scooper/` | Go (?) | Scoop app installer/manager. |

Other standalone-manifest installers (PowerShell-only scripts, e.g. gist-sized "install one
scoop manifest" scripts, `scoop-install`-style one-offs) exist but were not catalogued. **[U]**
Notable pattern to steal regardless: **Scoop-Core/Shovel** and **sfsu** both show how to run
manifest PS hooks from a non-PS host (spawn `powershell.exe` with a prelude defining Scoop's
helper functions); hok/libscoop shows a full manifest model in a typed language.

---

## 3. Manifest spec semantics (verified from Scoop source)

Paths below are relative to the Scoop clone root. `schema.json` (685 lines) is the JSON schema
for manifests (property list cross-checked against the wiki; field-level spot-check **[U]**).

### 3.1 Manifest lookup & resolution — `lib/manifest.ps1`

- `Get-Manifest` (`:34-98`): app spec can be `app`, `bucket/app`, a URL/UNC path to a manifest
  JSON, or a local `.json` path. Installed apps re-resolve via `scoop-install.json`.
- `Find-AppBucket` (`:100-113`): scan all local buckets in `Get-LocalBucket` order; first hit
  wins, multiple hits warn.
- `manifest_path` (`:1-2`): `Get-ChildItem <bucketdir> -Filter <app>.json -Recurse` — **buckets
  may contain manifests in subdirectories**; lookup is recursive. A `<bucket>/deprecated/` dir
  is also searched (`:71-73`).
- `arch_specific(prop, manifest, arch)` (`:156-163`): **the core override rule** —
  `manifest.architecture.<arch>.<prop>` wins, else top-level `manifest.<prop>`. Applies to
  `url`, `hash`, `installer`, `uninstaller`, `extract_dir`, `extract_to`, `pre_install`,
  `post_install`, `pre_uninstall`, `post_uninstall`, `bin`, `env_add_path`, `env_set`,
  `shortcuts` (helpers at `:337-342`).
- `Get-SupportedArchitecture` (`:165-181`): arch is valid iff `arch_specific 'url'` is non-empty.
  **arm64 fallback**: if manifest has no `arm64` url → Windows 11 (build ≥ 22000) uses `64bit`,
  Windows 10 uses `32bit` (x64/x86 emulation).
- Real-world shape **[V]**: 78.3% of main+extras+versions manifests use `architecture` blocks;
  only 25.7% have a top-level `url`.

### 3.2 Version — `lib/install.ps1:8-33`, `lib/manifest.ps1:306-335`

- `version` is a required string; charset regex `^[A-Za-z0-9_.+\-]+\z` (`install.ps1:8-14`,
  kept in sync with schema.json).
- `version: "nightly"` → resolved to `nightly-YYYYMMDD`, hash check skipped.
- Historical/versioned manifests: see §5.

### 3.3 URL — `lib/download.ps1`

- `url` is a string, an **array** (multiple files; installer-first ordering matters for
  `installer.args`), or arch-overridden. Array elements may themselves be objects per schema
  (e.g. `{"64bit": ...}` inside arch blocks — handled by `arch_specific` returning whatever
  type; `@(...)` coercion at use sites).
- **Download filename** (`url_filename`, `:691-693`): `(Split-Path $url -Leaf).split('?')[0]`.
  Because `Split-Path -Leaf` cuts at the last `/`, the fragment syntax **`url#/<name>` renames
  the downloaded file to `<name>`** — this is how `#/dl.7z` works: `foo.7z.exe#/dl.7z` saves as
  `dl.7z` and is then extracted as 7z. `url_remote_filename` (`:695-711`) is display-only and
  parses the URI properly (query-string filenames, fragment fallback).
- Redirects re-append the `#/…` fragment (`:139-143`).
- Special hosts (`handle_special_urls`, `:604-641`): FossHub (API resolve), SourceForge
  (rewrite to `downloads.sourceforge.net/project/...`), GitHub private-repo assets (token via
  `api.github.com`). Request headers (`:89-112`): Scoop UA, `Referer = strip_filename(url)`
  (except sourceforge/portableapps), `Cookie` from manifest `cookie` object, GitHub token
  (`SCOOP_GH_TOKEN`/`GH_TOKEN`/`GITHUB_TOKEN`/config) for `api.github.com`, per-host
  `PRIVATE_HOSTS` header injection.
- Cache: `cache_path` (`lib/core.ps1`) = `<cachedir>/<app>#<version>#<sanitized-url>` (newer:
  sha256[0:7] of url + extension). Download → `<cached>.download` → move; copy to app dir.
- Aria2 helper optional (`aria2-enabled` config); metalink handling; fallback to plain downloader.

### 3.4 Hash — `lib/download.ps1:715-773`

- `hash_for_url` (`:715-726`): **hashes pair positionally with the url array** (index i of
  `url` ↔ index i of `hash`).
- `get_hash` (`:761-773`): `"<type>:<hex>"` prefix; allowed types `md5`, `sha1`, `sha256`,
  `sha512`; **bare hex defaults to sha256**. Case-insensitive compare.
- No hash → warn and print the computed sha256, continue (`:728-733`). Hash failure deletes the
  cache entry and aborts.
- `hash` may be a string, an array (paired with urls), or arch-overridden; per-arch hash
  objects also appear in the wild. **Hash-as-URL** (hash value being a `https://` URL to a
  checksum file) is documented in the Scoop wiki **[U]** — I did *not* find explicit handling
  in `download.ps1`; verify against `libexec/scoop-install.ps1`/wiki before implementing.
  Rare in practice (my analyzer saw very few; exact count unverified).
- Distribution in main+extras+versions **[V]**: 97.2% of manifests have a hash; 86.7% of all
  manifests carry a 64-hex (sha256) hash; prefixed sha512/sha1/md5 are a small minority
  (per-format counts not broken out — script limitation, not Scoop behavior).

### 3.5 Extraction — `lib/decompress.ps1` + `lib/depends.ps1:134-146`

Dispatch (`Invoke-Extraction`, `:3-61`) by **downloaded filename** regex:

| Filename | Handler | Tool |
|---|---|---|
| `.zip` | `Expand-7zipArchive` if 7zip helper present, else `Expand-ZipArchive` (PS `Expand-Archive`) | 7zip / PowerShell |
| `.msi` | `Expand-MsiArchive` | `lessmsi x` or `msiexec /a <msi> /qn TARGETDIR=...\SourceDir` |
| `.exe` **and** `manifest.innosetup` | `Expand-InnoArchive` | `innounp -x -d<dest> <file> -y [-c{app}[-<subdir>]]` |
| matches 7zip regex | `Expand-7zipArchive` | 7zip |
| anything else | no extraction (file stays in app dir) | — |

- 7zip requirement regex (`depends.ps1:134-146`):
  `\.(001|7z|bz(ip)?2?|gz|img|iso|lzma|lzh|nupkg|rar|tar|t[abgpx]z2?|t?zst|xz)(\.[^\d.]+)?$`
  — note `.001` split parts, `.nupkg`, `.img`, `.iso`, `.rar`, zstd.
- `Expand-7zipArchive` (`:63-145`): `7z x <path> -o<dest> -xr!*.nsis -y`; `extract_dir` is
  applied as include-filter `-ir!<extract_dir>\*` then the subdir is **moved up**
  (`movedir`) and emptied temp dir removed. **tar files** (`.tar`, `.t[abgpx]z2?`): 7z extracts
  the outer container, then Scoop lists (`7z l`) to find the inner `*.tar` and extracts *that*
  (double extraction; `extract_dir` filter skipped for tar). Overwrite modes, split-archive
  cleanup (`.001`, `.part1.rar`).
- `extract_to` (`:16-19, 49-58`): paired positionally with the url array — url *i* extracts
  into `<dest>/<extract_to[i]>`. `extract_dir`/`extract_to` are also arch-overridable.
- MSI: lessmsi preferred (`use_lessmsi` config) else `msiexec /a`; result may land in
  `SourceDir\` which is then moved up (`:206-214`).
- Inno: `innounp-unicode` or `innounp` helper; `-c{app}` or `-c{app}<sub>` for extract_dir.
- WiX burn bundles: `Expand-DarkArchive` (`:303-352`, `dark`/`wixtoolset` helper) — not wired
  into the main dispatch I read; appears used for bundle-type URLs (exact call site unverified).
- **Helpers are Scoop-installed apps** (`Get-HelperPath`, `core.ps1:476-540`): `7zip`
  (`7zip/7z.exe`), `Lessmsi` (`lessmsi/lessmsi.exe`), `Innounp` (`innounp-unicode/innounp.exe`
  or `innounp/innounp.exe`), `Dark` (`dark/dark.exe` or `wixtoolset/wix.exe`), `Aria2`,
  `Git` — resolved via `Get-AppFilePath` (i.e. scoop's own app store), else PATH for git.
  `Get-InstallationHelper` (`depends.ps1:80-133`) auto-installs the needed helpers based on
  url + script content before installing.

### 3.6 Scripts & installers — `lib/install.ps1:92-176`

- Hooks `pre_install` / `post_install` / `pre_uninstall` / `post_uninstall` / `installer` /
  `uninstaller` are **PowerShell source** (string or string array, joined with `\r\n`, run via
  `[scriptblock]::Create(...)` + `Invoke-Command`) — `Invoke-HookScript` (`:151-176`),
  arch-overridable via `arch_specific`.
- `Invoke-Installer` (`:92-149`): `installer` is an object `{ file?, args?, keep?, script?,
  short_path?, installer? }` (schema-level; file/args/script verified in source). `installer.file`
  (or first url filename) must exist in `$dir`; `args` get `$dir`, `$global`, `$version`
  substitution; `.ps1` runs in-session (`& $progName @fnArgs`), anything else is an external
  command; deleted afterwards unless `keep: true`. `installer.script` runs as the final hook.
- Script environment: Scoop runs hooks **inside the Scoop PowerShell session**, so manifest
  scripts can use `$dir`, `$version`, `$original_dir`, `$persist_dir`, `$fname` and Scoop's
  helper functions (`ensure`, `fname`, `substitute`, `add_path`, `install_msmod`, `shim`, …).
  A non-PS host must inject a prelude or accept that scripts using Scoop helpers break.
  (This is the single biggest compatibility surface — see risks.)

### 3.7 bin / shims — `lib/install.ps1:178-201`, `lib/core.ps1:949`

- `bin` forms: **string** `"foo.exe"`, **array of strings**, or **array of arrays**
  `[target, name, args?]` (`shim_def`: array entry passes through; string entry becomes
  `(target, name=strip_ext(fname), nil)`). No object form in the wild (0/4913 **[V]**).
- Target resolution: `$dir\<target>` → absolute `<target>` → `Get-Command <target>` (PATH).
  Shim args substitute `$dir`, `$original_dir`, `$persist_dir`.
- Shims are Scoop's own exe shims (`.shim` JSON + `.exe`/`.cmd`/`.ps1` wrappers) in
  `<basedir>/shims`; `current` is a **junction** `apps/<app>/current → <version>`
  (`link_current`, `:242-262`; `NO_JUNCTION` config supported).

### 3.8 shortcuts / env / persist / depends / notes

- `shortcuts` (`lib/shortcuts.ps1:1-22`): array (or array-of-arrays) `[target, name, args?,
  icon?]` → `.lnk` in `%StartMenu%\Programs\Scoop Apps` (WScript.Shell COM). Start-menu only —
  not PATH.
- `env_add_path` (`install.ps1:317-327`): string or array of dirs relative to `$dir`; added to
  user (or system) PATH via Scoop's path bookkeeping (`SCOOP_*` env var / isolated path).
- `env_set` (`:339-350`): object `{ NAME = value }`; values expanded with
  `ExpandString` (`$dir`, `$version`, `$persist_dir`, …); set in user/system env **and**
  current process.
- `persist` (`:435-502`): string, array, or `[source, target]` pairs. Files/dirs in the
  version dir are **moved** to `<basedir>/persist/<app>` and **junction** (dir) /
  **hardlink** (file) created back; existing persist data wins (source backed up as
  `*.original`). NTFS/junction-specific.
- `depends` (`lib/depends.ps1:1-78`): array of app names (or `bucket/app`); topological
  resolution with cycle detection; missing bucket → hint to `scoop bucket add`. `suggest` is
  advisory only. 144/4913 (2.9%) **[V]**.
- `notes` (`install.ps1:363-370`): string/array printed after install, `$dir`/`$original_dir`/
  `$persist_dir` substituted. 737/4913 (15.0%) **[V]**.
- Misc properties seen in schema/wiki: `description`, `homepage`, `license` (string or
  `{identifier,url}`), `cookie`, `architecture`, `log_script` (installer script logging),
  `installer.short_path`/`installer.installer` (MSI helpers), `os_specific`/`os_requires`
  (schema-level **[U]**), `min_os_version`.

### 3.9 Directory layout (for reference; mise uses its own) — `lib/core.ps1:368-386`

```
<scoopdir>/                      root (or $SCOOP / %USERPROFILE%\scoop)
  apps/<app>/<version>/          version dirs (+ current junction)
  apps/<app>/<ver>/scoop-manifest.json, scoop-install.json
  persist/<app>/                 persisted data
  shims/                         shim exes
  modules/                       PowerShell modules
  cache/                         download cache (app#version#url)
  workspace/                     usermanifests (autoupdate-generated manifests)
  buckets/<name>/                bucket git clones (manifests under bucket/ subdir if present)
```

---

## 4. Buckets

### 4.1 Official buckets — `Scoop/buckets.json` **[V]**

| Name | Repo | Manifests (top-level `bucket/*.json`, 2026-12-31) **[V]** |
|---|---|---|
| main | ScoopInstaller/Main | 1,774 |
| extras | ScoopInstaller/Extras | 2,486 |
| versions | ScoopInstaller/Versions | 653 |
| nirsoft | ScoopInstaller/Nirsoft | (not cloned) |
| sysinternals | ScoopInstaller/Sysinternals | (not cloned) |
| php | ScoopInstaller/PHP | 391 |
| nerd-fonts | **matthewjberger/scoop-nerd-fonts** (note: not ScoopInstaller org) | (clone 404'd under ScoopInstaller; not retried) |
| nonportable | ScoopInstaller/Nonportable | 135 |
| java | ScoopInstaller/Java | 338 |
| games | ScoopInstaller/Games | 430 |

Community buckets are arbitrary git repos (`scoop bucket add <name> <repo>`); e.g.
`abgox/abgo_bucket` (CN, see rasa.github.io/scoop-directory for a generated cross-bucket
directory **[V, search result]**).

### 4.2 Fetch & layout — `lib/buckets.ps1` **[V]**

- `add_bucket` (`:123-170`): **git clone only** (git required; `git ls-remote` check first).
  No zip fetch in core — zip-installed buckets are just directories users place manually
  (they work; only `scoop update`/history features degrade).
- Layout: `<bucketsdir>/<name>` = repo root; manifests normally in the **inner `bucket/`
  subdir** (`Find-BucketDirectory`, `:3-29`: use `<name>/bucket` if it exists, else `<name>`).
  `apps_in_bucket` (`:52-54`) and `list_buckets` (`:104-121`) enumerate `*.json` **recursively**
  — subdirs inside `bucket/` are legal (main/extras keep category subdirs like `bucket/` flat
  today, but `deprecated/` and third-party buckets nest).
- `Get-LocalBucket` (`:56-75`): known buckets (buckets.json order) first, then the rest
  alphabetically — this is the resolution order for unqualified app names.
- `deprecated/` subdir per bucket is consulted for removed apps (`manifest.ps1:71-73`).

### 4.3 CN mirrors **[U — verify before shipping]**

- **lzwme/scoop-proxy-cn** — GitHub-proxy front for Scoop: proxy bucket downloads + a
  `scoop-proxy-cn` mode; buckets fetched through a ghproxy-style prefix. Also ships
  prebuilt bucket mirrors.
- **Gitee mirrors** — community mirrors of Main/Extras/Versions on gitee (e.g. under
  `gitee.com/scoop*` / Scoop-cn circles); usable as `scoop bucket add main <gitee-url>`.
- **scoop-cn** community (scoop-cn.app circles) — CN docs, bucket mirrors, proxy config.
- **ghproxy-prefix pattern** — generic: any bucket URL `https://github.com/...` rewritten to
  `https://<ghproxy>/https://github.com/...` for clone and for release downloads; hashes still
  verify content, so mirrors are integrity-safe (this is exactly oh-my-mise's mirror story).
- **spc** — listed in the task brief; identity not confirmed in this session (possibly a
  scoop proxy/collector service). **[U]**
- For the plugin: treat mirrors as a *transport* option (bucket clone URL + URL rewriting on
  release downloads) with checksum verification unchanged; health-check the mirror list.

### 4.4 Real counts & "simple" fraction — `analyze2.py` on cloned buckets **[V]**

Counted 2026-12-31 from `--depth 1` clones of ScoopInstaller/{main,extras,versions}
(+ nonportable, java, php, games for context). Script: `/tmp/opencode/scoop-research/analyze2.py`
(keep it — it's the reproducible evidence).

**Totals**: main 1,774 + extras 2,486 + versions 653 = **4,913 manifests** (0 bad JSON).
(nonportable 135, java 338, php 391, games 430.)

**URL shape**: top-level `url` 25.7%; `architecture` block 78.3%; url arrays (mirrors) 2.7%;
`#/dl.7z` fragment 11.0% (540); other `#/rename` fragments 11.6% (572).

**First-url extension distribution** (manifests containing that ext):

| ext | count | % | | ext | count | % |
|---|---|---|---|---|---|---|
| .zip | 2,688 | 54.7 | | .nupkg | 80 | 1.6 |
| .exe | 1,312 | 26.7 | | .jar | 41 | 0.8 |
| .7z | 227 | 4.6 | | .tgz | 24 | 0.5 |
| .msi | 192 | 3.9 | | .xz/.lzma/.zst | 42 | 0.9 |
| .gz | 152 | 3.1 | | other (ps1/reg/ico/…) | ~90 | ~1.8 |

**.exe caveat**: many `.exe` URLs are 7z/zip SFX containers (often with `#/dl.7z`) or plain
portable binaries, not installers — the true "no PowerShell needed" set is meaningfully
larger than the archive-only figure below.

**Feature usage** (top-level unless noted):

| feature | n | % | | feature | n | % |
|---|---|---|---|---|---|---|
| architecture block | 3,848 | 78.3 | | innosetup | 171 | 3.5 |
| pre_install | 956 | 19.5 | | .msi url | 186 | 3.8 |
| post_install | 475 | 9.7 | | shortcuts | 2,213 | 45.0 |
| pre_uninstall | 135 | 2.7 | | env_set | 290 | 5.9 |
| post_uninstall | 26 | 0.5 | | env_add_path | 250 | 5.1 |
| uninstaller | 227 | 4.6 | | persist | 1,176 | 23.9 |
| installer (script/file) | 332 | 6.8 | | depends | 144 | 2.9 |
| per-arch scripts | 182 | 3.7 | | extract_dir | 976 | 19.9 |
| **any scripts (top or arch)** | **1,599** | **32.5** | | extract_to | 62 | 1.3 |
| bin string | 2,638 | 53.7 | | checkver | 4,465 | 90.9 |
| bin array | 893 | 18.2 | | autoupdate | 4,507 | 91.7 |
| no hash | 136 | 2.8 | | notes | 737 | 15.0 |

**"Simple" definition used**: no `installer`/`pre_install`/`post_install`/`pre_uninstall`/
`post_uninstall`/`uninstaller` at top level **or** in any architecture block, no `innosetup`,
no `.msi` url.

- **Simple: 2,960 / 4,913 = 60.2%** (main alone: 1,474 / 1,774 = **83.1%**)
- **Simple + all urls archive-typed (zip/7z/tar*/gz/nupkg/jar/…): 2,405 / 4,913 = 49.0%**
  (the rest are .exe/.bat/.ps1/no-extension urls — many of those .exe are SFX/`#/dl.7z`
  containers extractable with 7zip anyway)

---

## 5. Version handling

How Scoop installs `app@version` / old versions **[V]**:

1. **versions bucket**: `ScoopInstaller/Versions` holds one pinned manifest per old release
   (e.g. `7zip19.00-helper.json`). `scoop install app@1.2.3` finds `bucket/versions/app.json`
   … actually via `Find-AppBucket` over all buckets; the versions bucket is the curated old
   catalog (653 manifests).
2. **Git history of the bucket manifest** (`manifest.ps1:210-303`,
   `Find-HistoricalManifestInGit`, config `USE_GIT_HISTORY` default **true**):
   - HEAD fast-path: `git show HEAD:<path>`, compare `version`.
   - Pickaxe: `git log --follow -n 1 --format=%H -G 'version.: .<escaped-version>' -- <path>`
     (quote-stripped regex because of Windows cmdline), `-S` literal fallback; then
     `git show <commit>^:<path>` and `<commit>:<path>`, first whose `version` matches wins.
   - Requires a **full (non-shallow) bucket clone**.
3. **SQLite cache** (`USE_SQLITE_CACHE` config, `database.ps1`): prebuilt DB of historical
   manifest text, exact-match lookup.
4. **autoupdate synthesis** (`generate_user_manifest`, `manifest.ps1:306-335`): if no
   historical manifest and the manifest has `autoupdate`, run `Invoke-AutoUpdate`
   (`lib/autoupdate.ps1`) to rewrite url/hash templates for the requested version and write
   the result to `workspace/<app>.json`. (autoupdate template syntax: `$version`, `$url`,
   `basename`, `extension`, `archive`, `strip_tracking`, `json`/`regex`/`python` checkver
   engines — full syntax study not done in this session; 91.7% of manifests carry it.)
- `Select-CurrentVersion` / `Get-InstalledVersion` (`versions.ps1:31-108`): current version
  from `current/scoop-manifest.json`; installed versions = version dirs with
  `scoop-install.json`, sorted by mtime.
- `Compare-Version` (`versions.ps1:110-228`): semver-ish — `+`→`-` (post-release), numeric
  segments compared as numbers, `alpha|beta|rc|pre` rank below release, `nightly` special-cased
  (`UPDATE_NIGHTLY` compares by date).

**Recommended strategy for the mise plugin**:

- `BackendListVersions`: return the versions you can actually resolve — MVP: `[manifest.version]`
  only (single version per app), optionally + versions-bucket entries for that app. mise keeps
  oldest-first order; add `aliases` if you expose moving names.
- `BackendInstall(app@version)`: resolve in order — (1) bucket HEAD manifest if version matches;
  (2) versions bucket manifest; (3) **bucket git history** (maintain a persistent clone per
  bucket in `RUNTIME.cacheDirPath`; `git log -G` pickaxe like Scoop, or cheaper: a maintained
  per-app version index built from `git log` at index-build time); (4) optional autoupdate
  synthesis **last** (big surface; defer past MVP).
- Do **not** implement checkver/autoupdate generation in MVP — it's a manifest-*generation*
  concern (Scoop's `scoop checkver`/`scoop update` CI), not install.

---

## 6. Extraction on Windows from Lua (mise modules)

From https://mise.jdx.dev/plugin-lua-modules.html (fetched 2026-12-31) **[V]**:

- **`http`**: `download_file({url, headers}, path)` (streams to disk; raises on HTTP error;
  dirs auto-created); `get` capped at 128 MiB; retries on 408/429/5xx (`MISE_HTTP_RETRIES`,
  default 3); follows mise `url_replacements` + netrc; **api.github.com gets the user's GitHub
  token automatically** (don't attach it to github.com release-download URLs — redirect host
  rejects it); header names lower-cased in responses. → Covers Scoop's download step incl.
  CN mirror rewriting via url_replacements/mirror option.
- **`checksum`**: `verify(path, "<algo>:<hex>")`, algos sha256(default)/sha512/sha1/md5,
  case-insensitive. **Exactly Scoop's `get_hash` syntax** — pass bare Scoop hashes as
  `"sha256:"..h`. `digest(path, algo)` for computing new hashes.
- **`archiver.decompress(archive, dest, {strip_components})`**: **only `.tar.gz`, `.tar.xz`,
  `.tar.bz2`, `.zip` chosen by file name — `.tgz` raises, and there is no 7z support.**
  Has symlink-escape + `extract_max_ratio` guards. → For 7z (and .tgz, .rar, split parts,
  `-ir!` extract_dir filtering, tar double-extraction) you must shell out to **7-Zip**.
- **`cmd.exec`/`cmd.stream`**: shell code via `cmd /C` on Windows; `shell` option takes a
  program+args list — docs' example is literally
  `{ "powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command" }`
  (note: mise ≤ 2026.12.1 ignores `shell`; end PS commands with `; exit $LASTEXITCODE`).
  `cmd.stream` holds an exclusive lock (for interactive/visible work).
- **`file`**: read/exists/stat/list/glob/join_path/move/symlink/mkdir/remove — **no copy**
  (shell out or read+write). Relative paths resolve against CWD, not the install dir.
- **`json`**: encode/decode; `null` is a truthy sentinel; empty table encodes as `{}` (use
  care with array-vs-object for `bin`, `url`, `persist`, `shortcuts`).
- **`strings`/`semver`/`html`/`env`/`log`**: split/join/trim/prefix/suffix/contains;
  semver.compare/parse/sort (numeric-only, not full precedence); CSS-selector HTML parsing
  (useful for checkver later); `env.setenv` (process-only); log levels.
- **`RUNTIME`**: `osType` (`windows`), `archType` (`amd64`/`arm64`/…), `cacheDirPath`
  (persistent per-plugin cache under `$MISE_CACHE_DIR/plugins/<name>` — the right home for
  bucket clones and the 7zip helper), `pluginDirPath`. `mise lock` runs PreInstall per target
  platform, so pick artifacts from `RUNTIME`, not `uname`.
- **`metadata.lua`**: `depends = { "7zip" }` puts a mise-managed tool on PATH for hooks
  (verify `7zip` exists in the mise registry/aqua — **[U]**; fallback: download 7-Zip
  portable ourselves into `cacheDirPath` and invoke its `7z.exe`); `systemDependencies` for
  PATH checks.
- **Backend contract** (https://mise.jdx.dev/backend-plugin-development.html) **[V]**:
  hooks `backend_list_versions.lua` (→ `{versions={...oldest first}, aliases?}`),
  `backend_install.lua` (ctx: tool/version/install_path/download_path/options; **mise does not
  verify anything you download** — checksum yourself; must return a table),
  `backend_exec_env.lua` (→ `{env_vars={{key,value},...}, watch_files?, cacheable?}`; no PATH
  entry ⇒ mise adds `<install_path>/bin`), optional `backend_uninstall.lua`,
  `backend_list_tools.lua`, `backend_search_tools.lua` (for `mise search`/completion; cached).
  Install dir: `~/.local/share/mise/installs/<plugin>-<tool>/<version>`.

### What to do per archive type (recommendation)

| type | MVP approach |
|---|---|
| .zip | `archiver.decompress` (native) |
| .tar.gz/.tar.xz/.tar.bz2 | `archiver.decompress` |
| .7z, .tgz, .gz(single), .lzma, .xz, .zst, split .001, .rar, .nupkg(=zip), SFX `#/dl.7z` | fetch/depend on **7-Zip** (`7z x -y -o<dest>`; extract_dir via `-ir!` + move, mirroring Scoop) — one external tool covers ~95% of the archive long tail |
| .msi | **lessmsi** (`lessmsi x <msi> <dest>`) — small single exe, fetch on demand; else `msiexec /a` (needs admin-ish TARGETDIR handling) |
| InnoSetup `.exe` (`innosetup: true`) | **innounp** (`innounp -x -d<dest> <file> -y -c{app}`) — fetch on demand |
| NSIS `.exe` without innosetup flag | Scoop doesn't extract these either (they're usually portable binaries or need `installer` script) → treat as unsupported/fallback |
| bare .exe/.bat/.ps1/no-ext | no extraction; copy into install dir; shim/PATH |

---

## 7. Recommended MVP scope & architecture

```
plugins/mise-scoop/
  metadata.lua            name="scoop", depends={"7zip"} (or self-fetch), systemDependencies?
  hooks/
    backend_list_versions.lua   # versions for scoop:<app> (HEAD + versions bucket)
    backend_install.lua         # the whole pipeline below
    backend_exec_env.lua        # PATH (bin dirs + env_add_path) + env_set vars
    backend_uninstall.lua       # remove persist junctions/links, shims bookkeeping
    backend_list_tools.lua      # from bucket index (all apps)
    backend_search_tools.lua    # query over index (description/name)
  lib/
    buckets.lua     # clone/refresh bucket repos into RUNTIME.cacheDirPath; build index
                    #   (app → {bucket, version, manifest_path, simple?}); mirror/proxy options
    manifest.lua    # json decode (BOM-tolerant), arch_specific resolution, arch pick
                    #   (64bit/32bit/arm64 + Win11 arm64→64bit fallback rule)
    download.lua    # http.download_file with #/rename → target name; cookie/proxy/mirror opts
    verify.lua      # checksum.verify("sha256:"..h) etc.; positional url/hash pairing
    extract.lua     # archiver for zip/tar.*; 7z.exe for everything else; extract_dir/extract_to
    shim.lua        # bin entries → PATH dirs (or mise shims); shortcuts → optional .lnk via PowerShell
    psrun.lua       # (phase 2) powershell.exe prelude runner for pre/post_install hooks
```

**Install pipeline (MVP)**:
1. Resolve `tool[@version]` → bucket + manifest (index; `bucket/app` syntax like mise bootstrap).
2. Pick arch (Scoop rule incl. arm64 fallback); require a url for it.
3. **Gate**: manifest is "simple" (no scripts/innosetup/msi/depends-into-script) → proceed;
   else `error("…needs Scoop/PowerShell — see docs", 0)` (phase 2: PS-hook runner).
4. Download each url (`#/name` → filename), verify hash positionally.
5. Extract (archiver or 7z), apply `extract_dir` (move-up) / `extract_to` (pairing).
6. Place into `ctx.install_path`; `bin` → record shim/PATH list; `env_add_path`/`env_set`
   → persist into a small JSON sidecar in install_path that `BackendExecEnv` reads
   (expand `$dir`/`$version`; PATH entries returned one per entry).
7. `persist` → move to a persist dir + junction/hardlink (or MVP: copy, document limitation).
8. Print `notes` (substituted). Return `{}`.

**Phase 2**: innosetup (innounp) + msi (lessmsi); PS hook runner via
`cmd.exec` + powershell shell with a Scoop-helper prelude (`ensure`, `fname`, `substitute`,
`$dir`/`$version`/`$persist_dir`); versions-bucket/git-history old versions; depends
resolution; shortcuts (.lnk via COM through PowerShell); aria2/mirror multi-source downloads.

**Bucket fetching**: `git clone --depth 1` per bucket into cacheDirPath (git is near-universal
on dev Windows boxes; Scoop itself requires it) **or** GitHub zipball via `http` (no git
dependency, but loses history for old versions — keep git if you want §5 step 3). Index build:
walk `bucket/` recursively, parse each JSON once, cache `index.json`. Refresh: `mise cache`
TTL or explicit `oh-my-mise` command. CN: mirror/ghproxy URL option per bucket + url rewriting
for downloads (hashes still verify content).

---

## 8. Risks

1. **PS hook compatibility is the long tail** (32.5% of manifests have scripts): scripts run
   in *Scoop's* PS session and may call Scoop helper functions (`ensure`, `substitute`,
   `add_path`, `install_msmod`, `shim`, `Get-ExternalCommand`…). A prelude must replicate
   enough of `lib/core.ps1`; residual breakage is inevitable → clear error + "install with
   real Scoop" fallback message. (Mitigation: MVP gate on simple manifests = 60.2% coverage,
   main bucket 83.1%.)
2. **archiver.decompress is narrow** (zip/tar.* only, `.tgz` raises, no 7z, no extract_dir
   filter, `strip_components` only 0/1) → hard dependency on a 7-Zip binary; supply it via
   `depends`/self-fetch and handle its absence gracefully.
3. **Junctions/persist**: Scoop persist uses NTFS junctions + hardlinks; mise installs are
   per-version dirs — cross-version persist semantics need a design decision (junction vs
   copy vs symlink; `file.symlink` needs dev mode/admin on Windows unless using dir links).
4. **Shims**: Scoop shims are exes with arg/PATH bookkeeping; mise wants PATH dirs or its own
   shims. `bin` targets can be absolute paths or PATH-resolved names (`Get-Command` fallback) —
   edge cases (bin pointing at another app, `.ps1`/`.bat` bins needing cmd wrappers).
5. **Hash edge cases**: hash-as-URL (unverified in source), per-arch hash arrays, missing hash
   (2.8%), `nightly` (no hash check), BOM/CRLF JSON, `url` arrays with `extract_to` pairing.
6. **Version resolution**: git-history pickaxe needs full clones (main bucket full history is
   large); versions bucket covers only 653 apps; autoupdate synthesis is a big template
   surface. MVP should resolve HEAD-only and say so.
7. **Mirror/proxy trust**: third-party ghproxy/gitee mirrors serve bytes + bucket indexes;
   content hashes protect artifact downloads but **bucket index tampering** is only as good as
   the mirror → health-check list + (ideally) signed/verified index refresh; align with
   oh-my-mise's github-proxy research doc.
8. **GitHub rate limits** for bucket z克隆/zipballs and api.github.com (mitigated by mise's
   automatic token on api.github.com; zipball downloads don't get it).
9. **`cmd.exec` shell quirks on Windows**: `cmd /C` quoting of paths with spaces/`&`/`%`;
   `shell` option ignored by mise ≤ 2026.12.1; PS `-Command` exit codes need `; exit
   $LASTEXITCODE`.
10. **Architecture fallback rule** (arm64→64bit on Win11 only) + manifests with arch-conditional
    *scripts* (3.7%) that a naive resolver misses.
11. **`mise lock` / multi-platform**: RUNTIME describes the lock target; scoop is Windows-only
    anyway, but hook code must not assume host arch.
12. **Ecosystem drift**: buckets move fast (manifests gained `architecture`-nested urls,
    `deprecated/` dirs, sqlite cache, license objects); pin the analyzer/tests to re-run
    against fresh clones.
13. **Competitive/existing work**: if a `vfox-scoop` already exists in the vfox index (or
    appears), prefer building on it — do the 10-minute search first.

---

## 9. Evidence appendix

- Clones: `/tmp/opencode/scoop-research/{Scoop,hok,rake,sfsu,spoon,Scoop-Core,gelato,scooper,
  bucket-main,bucket-extras,bucket-versions,bucket-nonportable,bucket-java,bucket-php,bucket-games}`
  (shallow; `/tmp` — re-clone if lost; only `Scoop/lib/*`, `buckets.json`, and the bucket
  `bucket/*.json` trees matter).
- Analyzer: `/tmp/opencode/scoop-research/analyze2.py` (v2, arch-aware; `analyze.py` is the
  superseded v1). Run: `python3 analyze2.py main extras versions`.
- Scoop source files cited: `lib/manifest.ps1` (354 L), `lib/install.ps1` (569 L),
  `lib/decompress.ps1` (352 L), `lib/download.ps1` (776 L), `lib/buckets.ps1` (217 L),
  `lib/core.ps1`, `lib/versions.ps1` (299 L), `lib/shortcuts.ps1`, `lib/depends.ps1`,
  `lib/autoupdate.ps1`, `lib/database.ps1`, `schema.json` (685 L), `buckets.json`.
- Docs: https://mise.jdx.dev/plugin-lua-modules.html,
  https://mise.jdx.dev/backend-plugin-development.html,
  https://mise.jdx.dev/dev-tools/backends/vfox.html,
  https://github.com/jdx/mise/blob/main/docs/bootstrap/packages/scoop.md,
  https://github.com/jdx/mise/blob/main/crates/mise-system-packages/src/scoop.rs,
  jdx/mise discussions #13311, #5620; PRs #13324, #7369.
- Buckets/schema background: Scoop wiki (Saved-Apps/Manifest, buckets) — cited where marked **[U]**.
---

## 10. Addendum (2026-12-31): versions, default buckets, 7z, PowerShell hooks

**Versions** [V]: bucket commits are named `<app>: Update to version <v>` (ripgrep: 15 such commits in one API page; vscode likewise).
One `GET api.github.com/repos/<repo>/commits?path=bucket/<app>.json&per_page=100` gives a version->sha index; the old manifest is a raw
fetch at that sha. Implemented in `plugins/mise-scoop/lib/history.lua`; verified on Linux: `mise ls-remote scoop:ripgrep` -> 11.0.2..16.0.0,
`mise install scoop:ripgrep@14.1.0` OK. Limits: 100 commits/page (no pagination yet), API rate limit (mise injects token on api.github.com),
old URLs may be dead, other buckets may not follow the commit naming. Versions bucket (653) = parallel majors/channels (cuda 32, nodejs 19, php 15, python 12 ...) -> use `scoop:versions/<name>`.

**Buckets** (stars 2026-12-31): Extras 2200, Main 1899, nerd-fonts(matthewjberger) 467, Games 376, Java 316, Versions 299, Nirsoft 177, Nonportable 118, PHP 57, Sysinternals 55;
third-party CN-friendly: chawyehsu/dorado 1243, duzyn/scoop-cn 618, lzwme/scoop-proxy-cn 435. Default enabled: main, extras, versions, java, nerd-fonts; others via env.

**7z**: every implementation shells out to 7-Zip (hok included). `mise registry`: `7zip`/`7z` -> `aqua:ip7z/7zip`; on Windows aqua uses `7zNNNN-extra.7z` -> `7za.exe`
(whether mise unpacks .7z natively: unverified). ip7z/7zip releases also ship `7zr.exe` (standalone, .7z only) = bootstrap for extracting extra.7z; `.msi`/`-x64.exe` also exist.

**PowerShell hooks** (4260 main+extras manifests; 1335 = 31% have scripts): most are plain PS using `$dir` (1263), `$persist_dir` (468), Remove-Item/Test-Path/New-Item/Set-Content/Copy-Item;
Scoop helpers used: Expand-7zipArchive 229, ensure 83, Invoke-ExternalCommand 43, Expand-MsiArchive 26, Expand-InnoArchive 14, Set-EnvVar 12, Add-Path 10. Existing preludes to reuse:
- `usegelato/gelato` crates/gelato/src/prelude.ps1 (470 lines, **MIT**) + script.rs (runs hook via `powershell -File`, vars through env, BOM, env-change file)
- `DarbotLM/scooper` crates/scoop-rs/src/internal/ps.rs (Apache-2.0, ~1000 lines incl. prelude)
- `nidara-duo/rake` rake-core/src/infra/script.rs (585 lines; single-quote escaping; optional dot-sourcing of Scoop lib)
- `sfsu` src/scripts.rs (Apache-2.0, writes script file + runs powershell)
- Scoop-Core (Shovel) is the original PS code.
