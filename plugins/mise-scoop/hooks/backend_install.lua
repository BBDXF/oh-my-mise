function PLUGIN:BackendInstall(ctx)
    local bucket = require("bucket")
    local manifest = require("manifest")
    local extract = require("extract")
    local http = require("http")
    local file = require("file")
    local checksum = require("checksum")
    local json = require("json")

    local m, info = bucket.find(ctx.tool)
    if not m then error(info, 0) end
    if ctx.version ~= m.version then
        local old, herr = require("history").manifest_at(info, ctx.version)
        if not old then error(string.format("scoop:%s@%s: %s", ctx.tool, ctx.version, herr), 0) end
        m = old
    end
    local bname = info.bucket

    local key = manifest.pick_arch(m, RUNTIME.archType)
    if not key then error("no download for architecture " .. tostring(RUNTIME.archType), 0) end
    local ok, why = manifest.check_simple(m, key)
    if not ok then
        error(string.format("scoop:%s is not supported yet: %s. Use `scoop install %s` instead.", ctx.tool, why, ctx.tool), 0)
    end

    local urls = manifest.as_list(manifest.arch_specific(m, "url", key))
    local hashes = manifest.as_list(manifest.arch_specific(m, "hash", key))
    local edirs = manifest.as_list(manifest.arch_specific(m, "extract_dir", key))
    local etos = manifest.as_list(manifest.arch_specific(m, "extract_to", key))

    for i, raw in ipairs(urls) do
        local url, fname = manifest.split_url(raw)
        local dl = file.join_path(ctx.download_path, fname)
        http.download_file({ url = url }, dl)
        local h, herr = manifest.norm_hash(hashes[i])
        if h then
            checksum.verify(dl, h) -- raises on mismatch
        else
            -- mise does not verify backend downloads; refuse unverifiable artifacts by default
            error(string.format("scoop:%s: no usable hash for %s (%s)", ctx.tool, fname, herr or "missing"), 0)
        end
        local dest = ctx.install_path
        if etos[i] and etos[i] ~= "" then dest = file.join_path(dest, etos[i]) end
        extract.extract(dl, fname, dest, edirs[i], file.join_path(ctx.install_path, ".omm-tmp" .. i))
    end

    -- record what exec_env needs
    local bins = manifest.bins(m, key)
    local dirs = {}
    for _, b in ipairs(bins) do
        local d = b.target:match("^(.*)[/\\][^/\\]+$")
        if d then dirs[#dirs + 1] = d end
        if b.args or (b.name and b.name ~= b.target:match("([^/\\]+)$"):gsub("%.[^.]+$", "")) then
            print("scoop: note: alias/args for bin '" .. b.target .. "' are not shimmed; add it to PATH only")
        end
    end
    local vars = { dir = ctx.install_path, version = m.version }
    for _, p in ipairs(manifest.as_list(manifest.arch_specific(m, "env_add_path", key))) do
        dirs[#dirs + 1] = p
    end
    local env_set = {}
    for k, v in pairs(manifest.arch_specific(m, "env_set", key) or {}) do
        env_set[k] = manifest.substitute(v, vars)
    end
    local side = { path_dirs = dirs, env_set = env_set, version = m.version, bucket = bname }
    local f = assert(io.open(file.join_path(ctx.install_path, ".omm-scoop.json"), "w"))
    f:write(json.encode(side)); f:close()

    local notes = manifest.as_list(m.notes)
    for _, n in ipairs(notes) do print("scoop: " .. manifest.substitute(n, vars)) end
    return {}
end
