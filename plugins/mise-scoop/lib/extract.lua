local file = require("file")
local cmd = require("cmd")
local archiver = require("archiver")
local manifest = require("manifest")

local X = {}

local function sep(p) return (p:gsub("/", "\\")) end

-- Find a 7-Zip executable: PATH (7z/7zz) or the Scoop-installed one.
local function find_7z()
    for _, c in ipairs({ "7z", "7zz", "7za" }) do
        local ok = pcall(cmd.exec, c .. " i", {})
        if ok then return c end
    end
    return nil
end

local function is_dir(p)
    local s = file.stat(p)
    return s and s.is_dir
end

-- Move the entries of src into dest, merging directories that already exist.
function X.move_into(src, dest)
    file.mkdir(dest)
    for _, p in ipairs(file.list(src)) do
        local name = p:match("([^/\\]+)$")
        local target = file.join_path(dest, name)
        if file.exists(target) and is_dir(p) and is_dir(target) then
            X.move_into(p, target)
            file.remove(p, { recursive = true })
        else
            file.move(p, target)
        end
    end
end

-- Extract `archive` into `dest`, honoring extract_dir (a subdir of the archive to hoist).
function X.extract(archive, filename, dest, extract_dir, tmp)
    local kind = manifest.kind(filename)
    if kind == "exe" or kind == "other" then
        file.mkdir(dest)
        file.move(archive, file.join_path(dest, filename))
        return
    end
    file.mkdir(tmp)
    if kind == "zip" or kind == "tar" then
        archiver.decompress(archive, tmp)
    elseif kind == "7z" then
        local z = find_7z()
        if not z then
            error("7-Zip is required to extract " .. filename ..
                " (install it first, e.g. `mise use -g 7zip` or `scoop install 7zip`)", 0)
        end
        cmd.exec(string.format('%s x "%s" -o"%s" -y', z, sep(archive), sep(tmp)))
    else
        error("unsupported archive type: " .. filename, 0)
    end
    local src = tmp
    if extract_dir and extract_dir ~= "" then src = file.join_path(tmp, extract_dir) end
    if not file.exists(src) then error("extract_dir '" .. tostring(extract_dir) .. "' not found in " .. filename, 0) end
    X.move_into(src, dest)
    file.remove(tmp, { recursive = true })
end

return X
