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

[brew]
# enabled = true   # use the Homebrew index for discovery (default: true on Linux/macOS, false on Windows)
api = "https://formulae.brew.sh/api/formula.json"   # index used for discovery only
ttl = "24h"         # refresh the cached index when older than this ("0" = only via omm update)

[scoop]
# enabled = false   # install/link the bundled mise-scoop plugin in 'omm setup' (default: true on Windows)
buckets = ["main", "extras", "versions", "java", "nerd-fonts"]
hooks = true        # run manifests' PowerShell hook scripts (needs Windows); false = refuse such packages
refresh_ttl = "24h" # re-download buckets after this long (stale copy is used if the refresh fails)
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
probe_ttl = "6h"
rewrite = ["https://github.com/", "https://raw.githubusercontent.com/", "https://codeload.github.com/"]
hosts_ip = false    # use the local CONNECT proxy with GitHub IP override ('omm net proxy')
hosts_source = "https://raw.hellogithub.com/hosts.json"
proxy_listen = "127.0.0.1:7789"
upstream_proxy = "" # chain through your existing proxy, e.g. "http://127.0.0.1:7890"

[web]
listen = "127.0.0.1:7788"
`
