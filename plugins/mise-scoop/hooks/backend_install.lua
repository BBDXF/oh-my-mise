function PLUGIN:BackendInstall(ctx)
    local bucket = require("bucket")
    local pipeline = require("pipeline")

    local m, info = bucket.find(ctx.tool)
    if not m then error(info, 0) end
    if ctx.version ~= m.version then
        local old, herr = require("history").manifest_at(info, ctx.version)
        if not old then error(string.format("scoop:%s@%s: %s", ctx.tool, ctx.version, herr), 0) end
        m = old
    end
    -- hooks (PowerShell scripts) are on unless OMM_SCOOP_HOOKS=0
    local hooks = os.getenv("OMM_SCOOP_HOOKS") ~= "0"
    pipeline.install(m, info, ctx, { hooks = hooks })
    return {}
end
