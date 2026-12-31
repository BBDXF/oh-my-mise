-- Bucket handling: download each bucket as a GitHub zip (no git needed; the download goes through
-- mise's http module, so mise `url_replacements` mirrors apply), extract into the plugin cache,
-- and locate manifests. Only latest manifests (HEAD) are available; no history.
local http = require("http")
local file = require("file")
local json = require("json")
local archiver = require("archiver")

local B = {}

-- Known buckets (same set as `scoop bucket known`), with the most commonly used ones enabled by default.
-- Enable more with env OMM_SCOOP_BUCKETS="games,nonportable"; add your own with
-- OMM_SCOOP_EXTRA_BUCKETS="name=owner/repo,name2=owner/repo2".
local KNOWN = {
    main = "ScoopInstaller/Main",
    extras = "ScoopInstaller/Extras",
    versions = "ScoopInstaller/Versions",
    java = "ScoopInstaller/Java",
    ["nerd-fonts"] = "matthewjberger/scoop-nerd-fonts",
    games = "ScoopInstaller/Games",
    nonportable = "ScoopInstaller/Nonportable",
    php = "ScoopInstaller/PHP",
    nirsoft = "ScoopInstaller/Nirsoft",
    sysinternals = "niheaven/scoop-sysinternals",
}
local DEFAULT = { "main", "extras", "versions", "java", "nerd-fonts" }

local function build_list()
    local list, seen = {}, {}
    local function add(name, repo)
        if repo and not seen[name] then
            seen[name] = true
            list[#list + 1] = { name = name, repo = repo }
        end
    end
    for _, n in ipairs(DEFAULT) do add(n, KNOWN[n]) end
    for n in (os.getenv("OMM_SCOOP_BUCKETS") or ""):gmatch("[^,%s]+") do add(n, KNOWN[n]) end
    for pair in (os.getenv("OMM_SCOOP_EXTRA_BUCKETS") or ""):gmatch("[^,%s]+") do
        local n, r = pair:match("^([^=]+)=(.+)$")
        if n then add(n, r) end
    end
    return list
end
B.buckets = build_list()

-- When OMM_SCOOP_DIR is set (by `omm`), buckets and index.json are managed by omm ("omm setup" /
-- "omm update" / cache TTL): this plugin only reads them. Without it the plugin downloads buckets
-- itself into its own cache (standalone use).
local function managed()
    local d = os.getenv("OMM_SCOOP_DIR")
    if d and d ~= "" then return d end
    return nil
end
B.managed = managed

local function root() return file.join_path(managed() or RUNTIME.cacheDirPath, "buckets") end
local function dir_of(b) return file.join_path(root(), b.name) end

-- Buckets are cached on disk and refreshed when older than OMM_SCOOP_BUCKET_TTL hours (default 24).
-- If a refresh fails (offline, mirror down) the stale copy is used rather than failing the command.
local function ttl_seconds()
    local h = tonumber(os.getenv("OMM_SCOOP_BUCKET_TTL") or "") or 24
    return h * 3600
end

local function is_fresh(stamp)
    if not file.exists(stamp) then return false end
    local st = file.stat(stamp)
    return st and st.modified and (os.time() - st.modified) < ttl_seconds()
end

function B.ensure(b, force)
    local dir = dir_of(b)
    if managed() then
        if file.exists(dir) then return dir end
        return nil -- not downloaded by omm yet; find() skips it
    end
    local stamp = file.join_path(dir, ".ok")
    if not force and is_fresh(stamp) then return dir end
    local zip = file.join_path(root(), b.name .. ".zip")
    local ok, err = pcall(http.download_file, { url = "https://github.com/" .. b.repo .. "/archive/HEAD.zip" }, zip)
    if not ok then
        if file.exists(stamp) then return dir end -- stale but usable
        error("cannot download bucket " .. b.name .. ": " .. tostring(err), 0)
    end
    if file.exists(dir) then file.remove(dir, { recursive = true }) end
    file.mkdir(dir)
    archiver.decompress(zip, dir, { strip_components = 1 })
    file.remove(zip)
    local f = assert(io.open(stamp, "w"))
    f:write("ok"); f:close()
    return dir
end

function B.decode(s)
    s = s:gsub("^\239\187\191", "") -- strip UTF-8 BOM
    return json.decode(s)
end

local function read_json(path) return B.decode(file.read(path)) end

local function locate(dir, app)
    local candidates = {
        file.join_path(dir, "bucket", app .. ".json"),
        file.join_path(dir, app .. ".json"),
    }
    for _, p in ipairs(candidates) do
        if file.exists(p) then return p end
    end
    local hits = file.glob(file.join_path(dir, "bucket", "**", app .. ".json"))
    return hits and hits[1] or nil
end

-- tool: "app" or "bucket/app".
-- Returns manifest, info{bucket, repo, relpath} or nil, err
function B.find(tool)
    local want_bucket, app = tool:match("^([^/]+)/(.+)$")
    app = app or tool
    for _, b in ipairs(B.buckets) do
        if not want_bucket or want_bucket == b.name then
            local dir = B.ensure(b)
            local p = dir and locate(dir, app)
            if p then
                local rel = p:sub(#dir + 2):gsub("\\", "/")
                return read_json(p), { bucket = b.name, repo = b.repo, relpath = rel, app = app }
            end
        end
    end
    local hint = managed() and " (buckets are managed by omm: run `omm update scoop`)" or ""
    return nil, "package '" .. tool .. "' not found in the enabled Scoop buckets" .. hint
end

-- every app name in all buckets (for list_tools / search)
function B.list_all()
    local out, seen = {}, {}
    local m = managed()
    if m and file.exists(file.join_path(m, "index.json")) then
        for _, e in ipairs(json.decode(file.read(file.join_path(m, "index.json")))) do
            if not seen[e.name] then seen[e.name] = true; out[#out + 1] = e.name end
        end
        table.sort(out)
        return out
    end
    for _, b in ipairs(B.buckets) do
        local dir = B.ensure(b)
        for _, p in ipairs(dir and file.glob(file.join_path(dir, "bucket", "**", "*.json")) or {}) do
            local n = p:match("([^/\\]+)%.json$")
            if n and not seen[n] then seen[n] = true; out[#out + 1] = n end
        end
    end
    table.sort(out)
    return out
end

return B
