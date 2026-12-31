-- Scoop `depends`: each dependency is installed (recursively, with the same pipeline) into
-- <app install dir>/.omm-deps/<dep>, and its PATH/env is added to the app's by backend_exec_env.
-- Self-contained on purpose: uninstalling the app removes its dependencies, nothing is shared or
-- garbage-collected. Dependencies that omm already provides (7-Zip, innounp, dark) are skipped.
local D = {}

local PROVIDED = { ["7zip"] = true, innounp = true, dark = true }

-- "bucket/app" or "app" -> app
function D.app_of(name) return (name:gsub("^.*/", "")) end

-- Normalised dependency list of a manifest (string or array), minus what omm provides, deduplicated.
function D.list(m)
    local raw = m.depends
    if raw == nil then return {} end
    if type(raw) == "string" then raw = { raw } end
    local out, seen = {}, {}
    for _, name in ipairs(raw) do
        local app = D.app_of(name)
        if not PROVIDED[app] and not seen[app] then
            seen[app] = true
            out[#out + 1] = name
        end
    end
    return out
end

local MAX_DEPTH = 5

-- Installs every dependency of m under ctx.install_path/.omm-deps. Returns the relative dirs (for the
-- side file). `chain` is the list of apps being installed (cycle guard).
function D.install_all(m, ctx, hooks, chain)
    local names = D.list(m)
    if #names == 0 then return {} end
    local bucket = require("bucket")
    local pipeline = require("pipeline")
    local file = require("file")
    chain = chain or { ctx.tool }
    if #chain > MAX_DEPTH then error("scoop: dependency chain too deep: " .. table.concat(chain, " -> "), 0) end

    local rels = {}
    for _, name in ipairs(names) do
        local app = D.app_of(name)
        for _, c in ipairs(chain) do
            if c == app then error("scoop: dependency cycle: " .. table.concat(chain, " -> ") .. " -> " .. app, 0) end
        end
        local dm, dinfo = bucket.find(name)
        if not dm then
            error(string.format("scoop:%s depends on '%s', which is not available: %s", ctx.tool, name, tostring(dinfo)), 0)
        end
        local rel = ".omm-deps/" .. app
        local dest = file.join_path(ctx.install_path, ".omm-deps", app)
        if not file.exists(file.join_path(dest, ".omm-scoop.json")) then
            print("scoop: installing dependency " .. name .. " " .. tostring(dm.version))
            local next_chain = {}
            for i, c in ipairs(chain) do next_chain[i] = c end -- (no table.unpack in mise's Lua)
            next_chain[#next_chain + 1] = app
            pipeline.install(dm, dinfo, {
                tool = app, install_path = dest, download_path = ctx.download_path,
            }, { hooks = hooks, dep_chain = next_chain })
        end
        rels[#rels + 1] = rel
    end
    return rels
end

return D
