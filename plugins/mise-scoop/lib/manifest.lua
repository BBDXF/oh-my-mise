-- Pure manifest logic (no mise modules) so it can be unit-tested with plain Lua.
-- Semantics follow ScoopInstaller/Scoop lib/manifest.ps1, download.ps1, install.ps1.
local M = {}

function M.as_list(v)
    if v == nil then return {} end
    if type(v) == "table" then return v end
    return { v }
end

-- mise RUNTIME.archType -> Scoop architecture key
local ARCH = { amd64 = "64bit", x86_64 = "64bit", ["386"] = "32bit", x86 = "32bit", arm64 = "arm64" }

function M.arch_key(arch_type) return ARCH[arch_type] end

-- manifest.architecture.<key>.<prop> wins over manifest.<prop>
function M.arch_specific(m, prop, key)
    local a = m.architecture
    if a and key and a[key] and a[key][prop] ~= nil then return a[key][prop] end
    return m[prop]
end

local function has_url(m, key)
    local u = M.arch_specific(m, "url", key)
    return u ~= nil and u ~= "" and not (type(u) == "table" and #u == 0)
end

-- Scoop rule: arch is usable iff it has a url. arm64 falls back to 64bit then 32bit (emulation).
function M.pick_arch(m, arch_type)
    local key = M.arch_key(arch_type)
    if not key then return nil end
    local order = { key }
    if key == "arm64" then order = { "arm64", "64bit", "32bit" }
    elseif key == "64bit" then order = { "64bit", "32bit" } end
    for _, k in ipairs(order) do
        if has_url(m, k) then return k end
    end
    return nil
end

-- "https://x/y.exe#/dl.7z" -> "https://x/y.exe", "dl.7z"; filename defaults to last path segment.
function M.split_url(url)
    local base, rename = url:match("^(.-)#/(.+)$")
    if base then return base, rename end
    base = url:gsub("#.*$", "")
    local name = base:gsub("%?.*$", ""):match("([^/]+)$") or base
    return base, name
end

-- "sha256:abc" / "abc" (bare = sha256) -> "sha256:abc"; hash-as-URL unsupported
function M.norm_hash(h)
    if h == nil or h == "" then return nil end
    if h:match("^https?://") then return nil, "hash given as URL is not supported" end
    local algo, hex = h:match("^(%a+%d*):(%x+)$")
    if algo then
        algo = algo:lower()
        if algo ~= "md5" and algo ~= "sha1" and algo ~= "sha256" and algo ~= "sha512" then
            return nil, "unsupported hash type " .. algo
        end
        return algo .. ":" .. hex:lower()
    end
    if h:match("^%x+$") then return "sha256:" .. h:lower() end
    return nil, "unrecognized hash format"
end

-- kind of a downloaded file: zip | tar | 7z | msi | exe | other
function M.kind(filename)
    local f = filename:lower()
    if f:match("%.zip$") or f:match("%.nupkg$") then return "zip" end
    if f:match("%.tar%.gz$") or f:match("%.tar%.xz$") or f:match("%.tar%.bz2$") then return "tar" end
    if f:match("%.msi$") then return "msi" end
    if f:match("%.7z$") or f:match("%.tgz$") or f:match("%.tar$") or f:match("%.rar$") or f:match("%.gz$")
        or f:match("%.xz$") or f:match("%.zst$") or f:match("%.bz2$") or f:match("%.lzma$")
        or f:match("%.001$") or f:match("%.iso$") or f:match("%.img$") then return "7z" end
    if f:match("%.exe$") then return "exe" end
    return "other"
end

-- Returns true, or false + reason. MVP only handles script-free, archive/portable manifests.
function M.check_simple(m, key)
    if m.innosetup then return false, "uses InnoSetup (phase 2)" end
    for _, p in ipairs({ "installer", "pre_install", "post_install" }) do
        if M.arch_specific(m, p, key) ~= nil then return false, "has " .. p .. " script (needs Scoop/PowerShell)" end
    end
    for _, u in ipairs(M.as_list(M.arch_specific(m, "url", key))) do
        local _, name = M.split_url(u)
        local k = M.kind(name)
        if k == "msi" then return false, "msi package (phase 2)" end
    end
    return true
end

-- bin: "a.exe" | {"a.exe", ["b.exe","alias"], ...} | [target, alias, args]
function M.bins(m, key)
    local b = M.arch_specific(m, "bin", key)
    local out = {}
    if b == nil then return out end
    if type(b) == "string" then b = { b } end
    -- a flat array of strings that is really one [target, alias] pair is ambiguous; Scoop treats
    -- top-level strings as separate bins and nested arrays as [target, alias, args].
    for _, e in ipairs(b) do
        if type(e) == "string" then
            out[#out + 1] = { target = e, name = e:match("([^/\\]+)$"):gsub("%.[^.]+$", "") }
        elseif type(e) == "table" then
            out[#out + 1] = { target = e[1], name = e[2], args = e[3] }
        end
    end
    return out
end

function M.substitute(s, vars)
    if type(s) ~= "string" then return s end
    return (s:gsub("%$%{?([%w_]+)%}?", function(k)
        if vars[k] ~= nil then return vars[k] end
    end))
end

return M
