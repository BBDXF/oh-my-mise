function PLUGIN:BackendExecEnv(ctx)
    local file = require("file")
    local json = require("json")
    local env_vars = { { key = "PATH", value = ctx.install_path } }
    local p = file.join_path(ctx.install_path, ".omm-scoop.json")
    if file.exists(p) then
        local side = json.decode(file.read(p))
        for _, d in ipairs(side.path_dirs or {}) do
            local abs = d:match("^%a:[\\/]") or d:sub(1, 1) == "/"
            env_vars[#env_vars + 1] = { key = "PATH", value = abs and d or file.join_path(ctx.install_path, d) }
        end
        for k, v in pairs(side.env_set or {}) do
            env_vars[#env_vars + 1] = { key = k, value = v }
        end
    end
    return { env_vars = env_vars }
end
