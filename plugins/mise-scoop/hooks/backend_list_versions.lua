-- Versions = current manifest version + every "<app>: Update to version X" commit of the manifest.
function PLUGIN:BackendListVersions(ctx)
    local bucket = require("bucket")
    local history = require("history")
    local m, info = bucket.find(ctx.tool)
    if not m then error(info, 0) end
    local seen, out = { [m.version] = true }, {}
    for _, e in ipairs(history.versions(info)) do -- newest first
        if not seen[e.version] then
            seen[e.version] = true
            out[#out + 1] = e.version
        end
    end
    -- mise wants oldest first: history is newest-first, so reverse, then append HEAD
    local rev = {}
    for i = #out, 1, -1 do rev[#rev + 1] = out[i] end
    rev[#rev + 1] = m.version
    return { versions = rev }
end
