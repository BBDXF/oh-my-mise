# mise-hub

Cross-platform (Go CLI + Web GUI) companion for [mise](https://mise.jdx.dev): bundles a portable mise,
a Scoop backend plugin (Windows), a Homebrew-index resolver (maps brew formulae to mise-installable
upstreams after user confirmation), unified search, and GitHub proxy / hosts support for CN networks.

## Roadmap
1. Research: Scoop re-implementations (docs/research/scoop.md)
2. Research: GitHub proxy / hosts sources (docs/research/github-proxy.md)
3. `plugins/mise-scoop` — vfox backend plugin (Lua)
4. Brew source resolver (formula.json -> github:/aqua:/npm:/pipx:/cargo: candidates, confirm, install)
5. Go CLI core + local rewrite proxy + Web GUI

See docs/research for findings.
