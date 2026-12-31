-- Runs Scoop manifest hook scripts (pre_install / installer.script / post_install) in PowerShell with
-- lib/prelude.ps1 providing Scoop's variables and helper functions.
local file = require("file")
local cmd = require("cmd")
local json = require("json")
local manifest = require("manifest")

local H = {}

local function ps_exe()
    for _, c in ipairs({ "pwsh.exe", "powershell.exe" }) do
        if pcall(cmd.exec, c .. " -NoProfile -NonInteractive -Command exit") then return c end
    end
    return "powershell.exe"
end

-- Wrap so that `break`/`continue` outside a loop (used by manifests to abort) fails the hook.
function H.wrap(lines)
    return "$__omm_finished = $false\r\ndo {\r\n" .. table.concat(lines, "\r\n") ..
        "\r\n$__omm_finished = $true\r\n} while ($false)\r\nif (-not $__omm_finished) { exit 1 }\r\n"
end

-- Which helpers a script needs (mirrors Scoop's Get-InstallationHelper).
function H.helpers_for(text)
    local need = {}
    -- with omm, Expand-7zipArchive uses the built-in extractor (see prelude.ps1); no 7-Zip helper
    local omm = os.getenv("OMM_EXE")
    if text:find("Expand%-7zipArchive") and not (omm and omm ~= "") then need[#need + 1] = "7zip" end
    if text:find("Expand%-InnoArchive") then need[#need + 1] = "innounp" end
    if text:find("Expand%-DarkArchive") then need[#need + 1] = "dark" end
    return need
end

local function read_prelude()
    return file.read(file.join_path(RUNTIME.pluginDirPath, "lib", "prelude.ps1"))
end

-- Parse the side file written by the prelude: PATH / ENV / PATHVAR records
function H.parse_side(text)
    local r = { paths = {}, env = {}, pathvars = {} }
    for line in (text or ""):gmatch("[^\r\n]+") do
        local kind, name, value = line:match("^([^\t]+)\t([^\t]*)\t(.*)$")
        if kind == "PATH" then r.paths[#r.paths + 1] = value
        elseif kind == "ENV" then r.env[name] = value
        elseif kind == "PATHVAR" then
            r.pathvars[name] = r.pathvars[name] or {}
            table.insert(r.pathvars[name], value)
        end
    end
    return r
end

-- v: { app, version, dir, persist_dir, arch, bucket, cmd, manifest, fnames, urls, work, side, buckets_dir }
function H.run(hook, lines, v)
    if #lines == 0 then return end
    local body = H.wrap(lines)
    local text = table.concat(lines, "\n")
    local env = {
        OMM_APP = v.app, OMM_VERSION = v.version, OMM_DIR = v.dir, OMM_PERSIST_DIR = v.persist_dir,
        OMM_ARCH = v.arch, OMM_BUCKET = v.bucket or "", OMM_CMD = v.cmd or "install",
        OMM_ROOT = RUNTIME.cacheDirPath, OMM_CACHE = v.work, OMM_BUCKETS = file.join_path(RUNTIME.cacheDirPath, "buckets"),
        OMM_FNAME = table.concat(v.fnames or {}, "|"), OMM_URL = table.concat(v.urls or {}, "|"),
        OMM_SIDE = v.side, OMM_CWD = v.dir,
    }
    local tools = require("tools")
    for _, h in ipairs(H.helpers_for(text)) do
        env["OMM_HELPER_" .. h:upper()] = tools.ensure(h)
    end
    local mpath = file.join_path(v.work, "omm-manifest.json")
    local f = assert(io.open(mpath, "w")); f:write(json.encode(v.manifest)); f:close()
    env.OMM_MANIFEST = mpath
    local spath = file.join_path(v.work, "omm-" .. hook .. ".ps1")
    f = assert(io.open(spath, "wb"))
    f:write("\239\187\191" .. read_prelude():gsub("\r?\n", "\r\n") .. "\r\n" .. body) -- BOM: PS reads UTF-8
    f:close()
    local command = string.format('%s -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "%s"', ps_exe(), spath)
    local ok, out = pcall(cmd.exec, command, { cwd = v.dir, env = env })
    if not ok then error(string.format("%s script for %s failed: %s", hook, v.app, tostring(out)), 0) end
    for line in tostring(out):gmatch("[^\r\n]+") do print("scoop: " .. line) end
end

return H
