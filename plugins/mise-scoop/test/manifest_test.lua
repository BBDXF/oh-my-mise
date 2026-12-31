-- Run: lua test/manifest_test.lua   (from plugins/mise-scoop)
package.path = "./lib/?.lua;" .. package.path
local M = require("manifest")
local n, fail = 0, 0
local function eq(a, b, msg)
    n = n + 1
    if a ~= b then fail = fail + 1; print("FAIL " .. msg .. ": got " .. tostring(a) .. " want " .. tostring(b)) end
end

-- arch
local m = { version = "1", architecture = { ["64bit"] = { url = "u64", hash = "h" }, ["32bit"] = { url = "u32" } } }
eq(M.pick_arch(m, "amd64"), "64bit", "amd64")
eq(M.pick_arch(m, "arm64"), "64bit", "arm64 fallback")
eq(M.pick_arch({ url = "x" }, "amd64"), "64bit", "toplevel url")
eq(M.pick_arch({ architecture = { ["32bit"] = { url = "u" } } }, "amd64"), "32bit", "32bit only")
eq(M.pick_arch({}, "amd64"), nil, "no url")
eq(M.arch_specific({ bin = "a", architecture = { ["64bit"] = { bin = "b" } } }, "bin", "64bit"), "b", "override")
eq(M.arch_specific({ bin = "a" }, "bin", "64bit"), "a", "fallthrough")

-- url
local u, f = M.split_url("https://x.com/a/b.exe#/dl.7z")
eq(u, "https://x.com/a/b.exe", "split base"); eq(f, "dl.7z", "split rename")
u, f = M.split_url("https://x.com/a/b.zip?dl=1")
eq(u, "https://x.com/a/b.zip?dl=1", "query kept"); eq(f, "b.zip", "query stripped from name")

-- hash
eq(M.norm_hash("ABCDEF0123"), "sha256:abcdef0123", "bare")
eq(M.norm_hash("sha512:AB12"), "sha512:ab12", "prefixed")
eq(M.norm_hash("https://x/sums"), nil, "url hash")
eq(M.norm_hash("crc:12"), nil, "bad type")

-- kind
eq(M.kind("a.zip"), "zip", "zip"); eq(M.kind("a.tar.gz"), "tar", "tar"); eq(M.kind("a.tgz"), "7z", "tgz")
eq(M.kind("dl.7z"), "7z", "7z"); eq(M.kind("a.msi"), "msi", "msi"); eq(M.kind("a.exe"), "exe", "exe")

-- simple
eq(M.check_simple({ url = "https://x/a.zip" }, "64bit"), true, "simple")
eq(M.check_simple({ pre_install = "x", url = "u" }, "64bit"), false, "pre_install")
eq(M.check_simple({ innosetup = true, url = "u" }, "64bit"), false, "inno")
eq(M.check_simple({ url = "https://x/a.msi" }, "64bit"), false, "msi")
eq(M.check_simple({ architecture = { ["64bit"] = { post_install = "x", url = "u" } } }, "64bit"), false, "arch post_install")

-- bins
local b = M.bins({ bin = "bin\\rg.exe" }, "64bit")
eq(#b, 1, "bin count"); eq(b[1].target, "bin\\rg.exe", "bin target"); eq(b[1].name, "rg", "bin name")
b = M.bins({ bin = { "a.exe", { "b.exe", "bb", "--x" } } }, "64bit")
eq(#b, 2, "bin2"); eq(b[2].name, "bb", "alias"); eq(b[2].args, "--x", "args")

-- substitute
eq(M.substitute("$dir\\x ${version}", { dir = "C:\\a", version = "1" }), "C:\\a\\x 1", "subst")

print(string.format("%d checks, %d failed", n, fail))
os.exit(fail == 0 and 0 or 1)
