local file = require("file")
local cmd = require("cmd")
local archiver = require("archiver")
local manifest = require("manifest")

local X = {}

local function sep(p)
    if RUNTIME.osType ~= "windows" then return p end -- only Windows needs backslashes
    return (p:gsub("/", "\\"))
end
local function tools() return require("tools") end -- lazy: tools -> pipeline -> extract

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

-- Command lines (pure, unit-tested) -----------------------------------------------------------

function X.cmd_7z(exe, archive, dest)
    return string.format('"%s" x "%s" -o"%s" -xr!*.nsis -y', sep(exe), sep(archive), sep(dest))
end

function X.cmd_omm(omm, archive, dest)
    return string.format('"%s" extract "%s" "%s"', sep(omm), sep(archive), sep(dest))
end

function X.cmd_msi(msi, target)
    return string.format('msiexec /a "%s" /qn TARGETDIR="%s"', sep(msi), sep(target))
end

-- innounp: -c{app} selects the app dir; extract_dir "sub" -> -c{app}\sub; "{x}" is passed through
function X.cmd_inno(exe, file_, dest, extract_dir)
    local c
    if extract_dir and extract_dir ~= "" then
        if extract_dir:sub(1, 1) == "{" then c = "-c" .. extract_dir
        else c = "-c{app}\\" .. extract_dir end
    else
        c = "-c{app}"
    end
    return string.format('"%s" -x -d"%s" "%s" -y %s', sep(exe), sep(dest), sep(file_), c)
end

-- Extract `archive` into `dest`, honoring extract_dir (a subdir of the archive to hoist).
-- `inno` = manifest.innosetup (an .exe that is an Inno Setup installer).
function X.extract(archive, filename, dest, extract_dir, tmp, inno)
    local kind = manifest.kind(filename)
    if inno and kind == "exe" then
        local exe = tools().ensure("innounp")
        file.mkdir(tmp)
        cmd.exec(X.cmd_inno(exe, archive, tmp, extract_dir))
        X.move_into(tmp, dest)
        file.remove(tmp, { recursive = true })
        return
    end
    if kind == "exe" or kind == "other" then
        file.mkdir(dest)
        file.move(archive, file.join_path(dest, filename))
        return
    end
    file.mkdir(tmp)
    local base = tmp
    if kind == "zip" or kind == "tar" then
        archiver.decompress(archive, tmp)
    elseif kind == "msi" then
        if RUNTIME.osType ~= "windows" then error("msi extraction needs Windows (msiexec)", 0) end
        cmd.exec(X.cmd_msi(archive, file.join_path(tmp, "SourceDir")))
        base = file.join_path(tmp, "SourceDir")
    elseif kind == "7z" then
        local omm = os.getenv("OMM_EXE")
        if omm and omm ~= "" then
            -- built-in extractor (7z/SFX/rar/xz/zst/tgz...): no external 7-Zip needed
            cmd.exec(X.cmd_omm(omm, archive, tmp))
        else
            cmd.exec(X.cmd_7z(tools().ensure("7zip"), archive, tmp)) -- standalone use without omm
        end
    else
        error("unsupported archive type: " .. filename, 0)
    end
    local src = base
    if extract_dir and extract_dir ~= "" then src = file.join_path(base, (extract_dir:gsub("\\", "/"))) end
    if not file.exists(src) then error("extract_dir '" .. tostring(extract_dir) .. "' not found in " .. filename, 0) end
    X.move_into(src, dest)
    file.remove(tmp, { recursive = true })
end

return X
