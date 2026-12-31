-- Helper tools (7-Zip, innounp, dark) installed on demand from the Scoop main bucket into the plugin
-- cache, using our own pipeline with hooks disabled. 7-Zip bootstraps from its .msi via msiexec, so
-- no archiver is needed to get the first archiver.
local file = require("file")

local T = {}

local HELPERS = {
    ["7zip"] = { app = "7zip", exe = "7z.exe" },
    innounp = { app = "innounp", exe = "innounp.exe" },
    dark = { app = "dark", exe = "dark.exe" },
}

local function locate(dir, exe)
    if not file.exists(dir) then return nil end
    local hits = file.glob(file.join_path(dir, "**", exe))
    return hits and hits[1] or nil
end

-- PATH lookup first for 7-Zip (user may have it), then the cached helper, else install it.
function T.ensure(name)
    local h = HELPERS[name]
    if not h then error("unknown helper " .. tostring(name), 0) end
    if RUNTIME.osType ~= "windows" then
        -- on non-Windows hosts a system 7z/7zz is the only option
        if name == "7zip" then
            local cmd = require("cmd")
            for _, c in ipairs({ "7zz", "7z", "7za" }) do
                if pcall(cmd.exec, c .. " i") then return c end
            end
        end
        error("helper " .. name .. " is only provisioned on Windows", 0)
    end
    local dir = file.join_path(RUNTIME.cacheDirPath, "tools", h.app)
    local found = locate(dir, h.exe)
    if found then return found end

    local bucket = require("bucket")
    local pipeline = require("pipeline")
    local m, info = bucket.find("main/" .. h.app)
    if not m then error("cannot bootstrap helper " .. name .. ": " .. tostring(info), 0) end
    local dest = file.join_path(dir, m.version)
    file.mkdir(file.join_path(dir, "dl"))
    pipeline.install(m, info, {
        tool = h.app, install_path = dest, download_path = file.join_path(dir, "dl"),
    }, { hooks = false, helper = true })
    found = locate(dir, h.exe)
    if not found then error("helper " .. name .. " installed but " .. h.exe .. " not found", 0) end
    return found
end

return T
