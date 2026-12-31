function PLUGIN:BackendListTools(ctx)
    local bucket = require("bucket")
    local tools = {}
    for _, n in ipairs(bucket.list_all()) do tools[#tools + 1] = { name = n } end
    return { tools = tools }
end
