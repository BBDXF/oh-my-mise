package config

// Template is the commented config written by `omm config init`. Keep in sync with Default().
const Template = `# oh-my-mise unified config. Every key is optional; defaults shown.
# Edit by hand or: omm config set <key> <value>

[mise]
bin = ""            # explicit mise binary; empty = portable $OMM_HOME/bin/mise, then PATH
repo = "jdx/mise"   # where 'omm setup' downloads mise from
version = ""        # pin a mise release tag (e.g. "v2026.12.22"); empty = latest
# [mise.env]        # extra environment for every mise run
# MISE_JOBS = "4"

# One refresh interval for ALL caches (brew index, scoop buckets + index, mirror ranking, hosts, version history).
[cache]
ttl = "24h"         # "0" = refresh only via omm update or omm cache refresh

# Helper programs omm downloads itself from their official sites (never via Scoop).
[tools]
prefetch = true     # download 7-Zip at setup (fallback extractor for NSIS/cab/iso); false = only when needed
sevenzip_url = ""   # custom URL (third-party/internal mirror) of this platform's official 7-Zip asset

[brew]
# enabled = true   # use the Homebrew index for discovery (default: true on Linux/macOS, false on Windows)
api = "https://formulae.brew.sh/api/formula.json"   # index used for discovery only

[scoop]
# enabled = false   # install/link the bundled mise-scoop plugin in 'omm setup' (default: true on Windows)
buckets = ["main", "extras", "versions", "java", "nerd-fonts"]
hooks = true        # run manifests' PowerShell hook scripts (needs Windows); false = refuse such packages
# known: main extras versions java nerd-fonts games nonportable php nirsoft sysinternals
# [scoop.extra_buckets]
# mybucket = "owner/repo"

# Search the OS package manager for discovery only (omm never runs system installs; it prints the command).
[system]
enabled = true
managers = []       # empty = auto-detect; or e.g. ["apt"] / ["pacman", "dnf"]

# China-environment helpers. ALL OFF by default; they complement (never replace) your own proxy/VPN.
[net]
mirrors = false     # write mise url_replacements through a health-checked GitHub mirror
mirror_source = "https://raw.githubusercontent.com/mihsian77/MirrorHub/main/data/github/mirrors.json"
mirror_manual = []  # your own prefix mirrors, tried first, e.g. ["https://gh-proxy.com"]
mirror_max = 3
probe_timeout = "8s"
rewrite = ["https://github.com/", "https://raw.githubusercontent.com/", "https://codeload.github.com/"]
hosts_ip = false    # use the local CONNECT proxy with GitHub IP override ('omm net proxy')
hosts_source = "https://raw.hellogithub.com/hosts.json"
proxy_listen = "127.0.0.1:7789"
upstream_proxy = "" # chain through your existing proxy, e.g. "http://127.0.0.1:7890"

[web]
listen = "127.0.0.1:7788"
`
