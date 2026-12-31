-- MVP: only the bucket's current manifest version is installable.
function PLUGIN:BackendListVersions(ctx)
    local bucket = require("bucket")
    local m, err = bucket.find(ctx.tool)
    if not m then error(err, 0) end
    return { versions = { m.version } }
end
