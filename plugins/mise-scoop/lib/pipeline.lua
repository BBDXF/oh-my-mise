-- The install pipeline: download -> verify -> extract -> pre_install -> installer -> persist ->
-- bin/env bookkeeping -> post_install. Follows Scoop's order (lib/install.ps1).
local manifest = require("manifest")
local extract = require("extract")
local pshook = require("pshook")
local http = require("http")
local file = require("file")
local checksum = require("checksum")
local json = require("json")
local cmd = require("cmd")

local P = {}

local function sep(p)
    if RUNTIME.osType ~= "windows" then return p end -- only Windows needs backslashes
    return (p:gsub("/", "\\"))
end
local function is_abs(p) return p:match("^%a:[\\/]") ~= nil or p:sub(1, 1) == "/" end

local function persist_all(entries, install_path, persist_dir)
    if #entries == 0 then return end
    if RUNTIME.osType ~= "windows" then
        print("scoop: note: persist is only applied on Windows")
        return
    end
    file.mkdir(persist_dir)
    for _, e in ipairs(entries) do
        local src = file.join_path(install_path, (e.source:gsub("[\\/]+$", "")))
        local dst = file.join_path(persist_dir, (e.target:gsub("[\\/]+$", "")))
        local st = file.stat(dst)
        if not st then
            local sst = file.stat(src)
            if sst then
                file.move(src, dst) -- first install: seed persisted data from the package
            elseif e.source:match("[\\/]$") or not e.source:match("%.[^\\/]+$") then
                file.mkdir(dst)
            else
                local f = assert(io.open(dst, "wb")); f:close()
            end
        elseif file.exists(src) then
            file.remove(src, { recursive = true }) -- persisted data wins
        end
        local is_dir = file.stat(dst).is_dir
        cmd.exec(string.format('mklink %s "%s" "%s"', is_dir and "/J" or "/H", sep(src), sep(dst)))
    end
end

-- ctx: { tool, install_path, download_path, version? }; opts: { hooks = bool, helper = bool }
function P.install(m, info, ctx, opts)
    opts = opts or {}
    local key = manifest.pick_arch(m, RUNTIME.archType)
    if not key then error("no download for architecture " .. tostring(RUNTIME.archType), 0) end
    local ok, why = manifest.check_supported(m, key, opts.hooks)
    if not ok then
        error(string.format("scoop:%s is not supported: %s. Use `scoop install %s` instead.", ctx.tool, why, ctx.tool), 0)
    end

    local urls = manifest.as_list(manifest.arch_specific(m, "url", key))
    local hashes = manifest.as_list(manifest.arch_specific(m, "hash", key))
    local edirs = manifest.as_list(manifest.arch_specific(m, "extract_dir", key))
    local etos = manifest.as_list(manifest.arch_specific(m, "extract_to", key))
    file.mkdir(ctx.install_path)
    file.mkdir(ctx.download_path)
    -- Scoop `depends`: installed first, inside this app's directory
    local dep_rels = require("deps").install_all(m, ctx, opts.hooks, opts.dep_chain)

    local fnames = {}
    for i, raw in ipairs(urls) do
        local url, fname = manifest.split_url(raw)
        fnames[#fnames + 1] = fname
        local dl = file.join_path(ctx.download_path, fname)
        http.download_file({ url = url }, dl)
        local h, herr = manifest.norm_hash(hashes[i])
        if not h then
            -- mise does not verify backend downloads; refuse unverifiable artifacts
            error(string.format("scoop:%s: no usable hash for %s (%s)", ctx.tool, fname, herr or "missing"), 0)
        end
        checksum.verify(dl, h) -- raises on mismatch
        local dest = ctx.install_path
        if etos[i] and etos[i] ~= "" then dest = file.join_path(dest, etos[i]) end
        extract.extract(dl, fname, dest, edirs[i], file.join_path(ctx.install_path, ".omm-tmp" .. i), m.innosetup)
    end

    local vars = { dir = ctx.install_path, version = m.version, original_dir = ctx.install_path }
    local persist_dir = file.join_path((ctx.install_path:gsub("[\\/][^\\/]+$", "")), ".persist")
    vars.persist_dir = persist_dir

    local side = file.join_path(ctx.download_path, "omm-side.txt")
    if file.exists(side) then file.remove(side) end
    local function hook(name, lines)
        if opts.hooks and #lines > 0 then
            pshook.run(name, lines, {
                app = ctx.tool, version = m.version, dir = ctx.install_path, persist_dir = persist_dir,
                arch = key, bucket = info and info.bucket, cmd = "install", manifest = m,
                fnames = fnames, urls = urls, work = ctx.download_path, side = side,
            })
        end
    end

    hook("pre_install", manifest.script_lines(manifest.arch_specific(m, "pre_install", key)))

    local inst = manifest.installer(m, key)
    if inst and opts.hooks then
        if inst.file then
            local args = {}
            for _, a in ipairs(inst.args) do args[#args + 1] = '"' .. manifest.substitute(tostring(a), vars) .. '"' end
            local prog = file.join_path(ctx.install_path, inst.file)
            local okp, err = pcall(cmd.exec, '"' .. sep(prog) .. '" ' .. table.concat(args, " "), { cwd = ctx.install_path })
            if not okp then error("installer failed: " .. tostring(err), 0) end
            if not inst.keep then pcall(file.remove, prog) end
        end
        hook("installer", inst.script)
    end

    persist_all(manifest.persist(m, key), ctx.install_path, persist_dir)

    -- bookkeeping for exec_env
    local bins = manifest.bins(m, key)
    local dirs = {}
    for _, b in ipairs(bins) do
        local d = b.target:match("^(.*)[/\\][^/\\]+$")
        if d then dirs[#dirs + 1] = d end
        local base = b.target:match("([^/\\]+)$"):gsub("%.[^.]+$", "")
        if b.args or (b.name and b.name ~= base) then
            print("scoop: note: alias/args for bin '" .. b.target .. "' are not shimmed; its directory is added to PATH")
        end
    end
    for _, p in ipairs(manifest.as_list(manifest.arch_specific(m, "env_add_path", key))) do dirs[#dirs + 1] = p end
    local env_set = {}
    for k, v in pairs(manifest.arch_specific(m, "env_set", key) or {}) do env_set[k] = manifest.substitute(v, vars) end

    hook("post_install", manifest.script_lines(manifest.arch_specific(m, "post_install", key)))

    -- merge what scripts recorded (Add-Path / Set-EnvVar)
    if file.exists(side) then
        local r = pshook.parse_side(file.read(side))
        for _, p in ipairs(r.paths) do dirs[#dirs + 1] = p end
        for k, v in pairs(r.env) do env_set[k] = v end
    end

    local f = assert(io.open(file.join_path(ctx.install_path, ".omm-scoop.json"), "w"))
    f:write(json.encode({ path_dirs = dirs, env_set = env_set, version = m.version, bucket = info and info.bucket, deps = dep_rels }))
    f:close()

    if not opts.helper then
        for _, n in ipairs(manifest.as_list(m.notes)) do print("scoop: " .. manifest.substitute(n, vars)) end
    end
    return true
end

return P
