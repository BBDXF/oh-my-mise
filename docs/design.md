# Design (draft v0, pre-research)

Binary: `omm` (Go). Details of Scoop semantics and mirror/hosts sources will be filled in after
`docs/research/*.md` land.

## Principles
- mise stays the installer/version manager. We add *sources*, *search*, *resolution* and *optional network helpers*.
- Portable: everything under `OMM_HOME` (default `~/.oh-my-mise`); mise runs with `MISE_{DATA,CONFIG,CACHE}_DIR` pointed there.
- China-env network helpers are opt-in, OFF by default, and never replace the user's own VPN/proxy.
- Never install from a search hit directly: Resolve -> show candidates -> user confirms -> write mise config -> install.

## Modules (internal/)
| pkg | role |
|---|---|
| config | portable home layout, settings (`config.toml`) |
| mise | locate/run portable mise with isolated dirs |
| source | `Source` interface: `Update`, `Search` over catalogs (mise registry, aqua, scoop buckets, brew formula.json) |
| resolve | `Resolver`: Package -> `[]Candidate` (mise spec, confidence, notes, supported?) |
| netx | optional: `Prober` (health-checked mirror/IP lists), `Rewriter` (explicit URL prefix rewrite), local CONNECT proxy with IP override |
| server | Web GUI: static assets + JSON API over the same core |
| cli | thin cobra commands |

## Commands (skeleton, all stubs except `home`, `serve`)
`search`, `info`, `install`, `update`, `mise`, `doctor`, `home`, `net {status,probe,enable,disable,proxy}`, `serve`.

## Resolution order for a brew hit (draft)
1. same name in mise/aqua registry -> `aqua:`/registry shorthand
2. upstream github.com with a release asset for this OS/arch -> `github:owner/repo`
3. PyPI -> `pipx:`, npm -> `npm:`, crates.io -> `cargo:`
4. otherwise `Supported=false` with explanation (source-only / heavy deps -> use system package manager)

## Network design (draft, to be validated by research)
- HTTPS_PROXY cannot rewrite URLs without TLS MITM; we do not MITM.
- Mechanism A (explicit rewrite): our own downloads (scoop plugin, resolver probes, index fetch) go through `Rewriter`.
- Mechanism B (IP override): local CONNECT proxy dials health-checked GitHub IPs; TLS still validated against github.com.
- Open question: native mise settings for redirecting GitHub downloads (research pending).

## Open questions
- Plugin <-> CLI sharing of mirror config (plugin is Lua; read a JSON file under OMM_HOME?).
- How to bundle/download the portable mise per OS/arch.
- Web GUI stack (plain HTML+htmx vs SPA).
