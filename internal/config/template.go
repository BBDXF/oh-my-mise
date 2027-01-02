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
# casks = true      # also index Homebrew casks (macOS GUI apps); default: true on macOS only

# aqua-registry: ~2.4k tools installable with mise's aqua: backend; makes the ones without a mise short name searchable.
[aqua]
enabled = true
registry_url = "https://raw.githubusercontent.com/aquaproj/aqua-registry/main/registry.yaml"
versions = true     # show the latest version of aqua results (looked up with mise latest, cached; a few seconds at most)

# conda-forge: needs the conda: backend of mise; 24 MB index, off by default.
[conda]
enabled = false
channel_url = "https://conda.anaconda.org/conda-forge"  # or a mirror, e.g. https://mirrors.tuna.tsinghua.edu.cn/anaconda/cloud/conda-forge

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

# Cross-source search (omm's own).
[search]
github_min_results = 10   # GitHub official repository search as a regular source: run it when a query
                          # returns fewer than this many results from the other sources; 0 = always run it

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
verify_metadata = false   # require two mirrors to agree on GitHub release metadata when setup uses a mirror
verify_checksums = false  # verify the downloaded mise archive SHA256 before installing

[web]
listen = "127.0.0.1:7788"
`
