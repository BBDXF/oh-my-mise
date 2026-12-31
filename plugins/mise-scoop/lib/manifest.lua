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

local HOOKS = { "installer", "pre_install", "post_install" }

-- True if the manifest carries PowerShell for this arch (needs the hook runner).
function M.uses_scripts(m, key)
    for _, p in ipairs(HOOKS) do
        local v = M.arch_specific(m, p, key)
        if v ~= nil then
            if p ~= "installer" then return true end
            -- installer object: only .script is PowerShell; file/args is a plain program
            if type(v) == "table" and v.script ~= nil then return true end
        end
    end
    return false
end

-- true, or false + reason. Scripts are allowed only when hooks are enabled.
function M.check_supported(m, key, hooks)
    if not hooks and M.uses_scripts(m, key) then
        return false, "has PowerShell hook scripts and hooks are disabled (scoop.hooks=false)"
    end
    return true
end

-- Script lines of a hook (string or array) -> list of lines
function M.script_lines(v)
    if v == nil then return {} end
    if type(v) == "string" then return { v } end
    local out = {}
    for _, l in ipairs(v) do out[#out + 1] = tostring(l) end
    return out
end

-- installer: { file?, args?, script?, keep? }; returns normalized table or nil
function M.installer(m, key)
    local v = M.arch_specific(m, "installer", key)
    if type(v) ~= "table" then return nil end
    return { file = v.file, args = M.as_list(v.args), script = M.script_lines(v.script), keep = v.keep }
end

-- persist entries -> list of { source=, target= }
function M.persist(m, key)
    local out = {}
    local p = m.persist
    if p == nil then return out end
    if type(p) == "string" then p = { p } end
    for _, e in ipairs(p) do
        if type(e) == "string" then out[#out + 1] = { source = e, target = e }
        elseif type(e) == "table" then out[#out + 1] = { source = e[1], target = e[2] or e[1] } end
    end
    return out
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
