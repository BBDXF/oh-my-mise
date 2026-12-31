-- Old versions: Scoop bucket commits are named "<app>: Update to version <v>", so one GitHub API call
-- (commits touching the manifest) yields a version -> commit index, and the old manifest is a raw
-- fetch at that commit. Both go through mise's http module (token for api.github.com, url_replacements).
local http = require("http")
local json = require("json")
local file = require("file")
local bucket = require("bucket")

local H = {}
-- Same refresh interval as every omm cache (OMM_CACHE_TTL_HOURS, set by omm; 0 = never expire).
local function ttl()
    local h = tonumber(os.getenv("OMM_CACHE_TTL_HOURS") or "")
    if h == nil then return 24 * 3600 end
    if h <= 0 then return math.huge end
    return h * 3600
end

local function hist_dir()
    local m = bucket.managed()
    return file.join_path(m or RUNTIME.cacheDirPath, "history")
end

local function esc(s) return (s:gsub("(%W)", "%%%1")) end

local function cache_path(info)
    local key = (info.repo .. "_" .. info.relpath):gsub("[^%w%.%-]", "_")
    return file.join_path(hist_dir(), key .. ".json")
end

local function fresh(p)
    if not file.exists(p) then return false end
    local st = file.stat(p)
    return st and st.modified and (os.time() - st.modified) < ttl()
end

-- returns list newest-first: { {version=, sha=}, ... } (empty on API failure)
function H.versions(info)
    local p = cache_path(info)
    if fresh(p) then return json.decode(file.read(p)).list end
    local resp, err = http.try_get({
        url = "https://api.github.com/repos/" .. info.repo .. "/commits?path=" .. info.relpath .. "&per_page=100",
        headers = { Accept = "application/vnd.github+json" },
    })
    if not resp or resp.status_code ~= 200 then
        if file.exists(p) then return json.decode(file.read(p)).list end
        return {}, err or ("HTTP " .. tostring(resp and resp.status_code))
    end
    local list, seen = {}, {}
    local pat = "^" .. esc(info.app) .. ": Update to version (%S+)"
    for _, c in ipairs(json.decode(resp.body)) do
        local subject = (c.commit.message or ""):match("^[^\n]*")
        local v = subject:match(pat)
        if v and not seen[v] then
            seen[v] = true
            list[#list + 1] = { version = v, sha = c.sha }
        end
    end
    file.mkdir(hist_dir())
    local f = io.open(p, "w")
    if f then f:write(json.encode({ list = list })); f:close() end
    return list
end

-- manifest of `version` as of its "Update to version" commit
function H.manifest_at(info, version)
    local list = H.versions(info)
    for _, e in ipairs(list) do
        if e.version == version then
            local url = "https://raw.githubusercontent.com/" .. info.repo .. "/" .. e.sha .. "/" .. info.relpath
            local m = bucket.decode(http.get({ url = url }).body)
            return m
        end
    end
    return nil, "version " .. version .. " not found in the bucket's commit history"
end

return H
