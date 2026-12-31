-- Pure command-line builders and hook helpers. Run from plugins/mise-scoop: lua test/commands_test.lua
package.path = "./lib/?.lua;" .. package.path
-- stub the mise modules the libs require at load time
for _, n in ipairs({ "file", "cmd", "archiver", "http", "checksum", "json", "bucket", "tools", "pipeline" }) do
    package.preload[n] = function() return {} end
end
RUNTIME = { osType = "windows", archType = "amd64", cacheDirPath = "C:\\c", pluginDirPath = "C:\\p" }
local X = require("extract")
local H = require("pshook")
local n, fail = 0, 0
local function eq(a, b, msg)
    n = n + 1
    if a ~= b then fail = fail + 1; print("FAIL " .. msg .. ": got " .. tostring(a) .. " want " .. tostring(b)) end
end

eq(X.cmd_7z("C:/t/7z.exe", "C:/d/a.7z", "C:/x"), '"C:\\t\\7z.exe" x "C:\\d\\a.7z" -o"C:\\x" -xr!*.nsis -y', "7z")
eq(X.cmd_omm("C:/o/omm.exe", "C:/d/a.7z", "C:/x"), '"C:\\o\\omm.exe" extract "C:\\d\\a.7z" "C:\\x"', "omm extract")
eq(X.cmd_msi("C:/d/a.msi", "C:/x/SourceDir"), 'msiexec /a "C:\\d\\a.msi" /qn TARGETDIR="C:\\x\\SourceDir"', "msi")
eq(X.cmd_inno("i.exe", "s.exe", "d", nil), '"i.exe" -x -d"d" "s.exe" -y -c{app}', "inno default")
eq(X.cmd_inno("i.exe", "s.exe", "d", "bin"), '"i.exe" -x -d"d" "s.exe" -y -c{app}\\bin', "inno subdir")
eq(X.cmd_inno("i.exe", "s.exe", "d", "{tmp}"), '"i.exe" -x -d"d" "s.exe" -y -c{tmp}', "inno brace")

local w = H.wrap({ "a", "b" })
eq(w:find("do {\r\na\r\nb\r\n", 1, true) ~= nil, true, "wrap body")
eq(w:find("exit 1", 1, true) ~= nil, true, "wrap exit")
local need = H.helpers_for("Expand-7zipArchive x\nExpand-InnoArchive y")
eq(#need, 2, "helpers n"); eq(need[1], "7zip", "h1"); eq(need[2], "innounp", "h2")
local real_getenv = os.getenv
os.getenv = function(k) if k == "OMM_EXE" then return "C:\\omm.exe" end return real_getenv(k) end
need = H.helpers_for("Expand-7zipArchive x\nExpand-InnoArchive y")
eq(#need, 1, "with omm no 7zip helper"); eq(need[1], "innounp", "only innounp")
os.getenv = real_getenv
eq(#H.helpers_for("Remove-Item x"), 0, "no helpers")
local r = H.parse_side("PATH\t\tC:\\a\nENV\tFOO\tbar\nPATHVAR\tLIB\tC:\\l\nPATH\t\tC:\\b\n")
eq(#r.paths, 2, "side paths"); eq(r.paths[2], "C:\\b", "side p2"); eq(r.env.FOO, "bar", "side env"); eq(r.pathvars.LIB[1], "C:\\l", "side pathvar")
local D = require("deps")
eq(#D.list({}), 0, "no depends")
local dl = D.list({ depends = { "7zip", "main/curl", "versions/ffmpeg-shared-4.4.1", "curl", "innounp" } })
eq(#dl, 2, "provided + dup removed"); eq(dl[1], "main/curl", "dep1"); eq(dl[2], "versions/ffmpeg-shared-4.4.1", "dep2")
eq(D.list({ depends = "git" })[1], "git", "string depends")
eq(D.app_of("versions/ffmpeg-shared-4.4.1"), "ffmpeg-shared-4.4.1", "app_of")
eq(D.app_of("git"), "git", "app_of plain")
print(string.format("%d checks, %d failed", n, fail))
os.exit(fail == 0 and 0 or 1)
