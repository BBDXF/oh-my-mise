-- PATH/env of an installed package: its own dir + what the install recorded in .omm-scoop.json, plus the
-- same for every dependency installed under .omm-deps (recursively).
local function collect(dir, env_vars, depth)
    local file = require("file")
    local json = require("json")
    env_vars[#env_vars + 1] = { key = "PATH", value = dir }
    local p = file.join_path(dir, ".omm-scoop.json")
    if not file.exists(p) then return end
    local side = json.decode(file.read(p))
    for _, d in ipairs(side.path_dirs or {}) do
        local abs = d:match("^%a:[\\/]") or d:sub(1, 1) == "/"
        env_vars[#env_vars + 1] = { key = "PATH", value = abs and d or file.join_path(dir, d) }
    end
    for k, v in pairs(side.env_set or {}) do
        env_vars[#env_vars + 1] = { key = k, value = v }
    end
    if depth < 6 then
        for _, rel in ipairs(side.deps or {}) do
            collect(file.join_path(dir, rel), env_vars, depth + 1)
        end
    end
end

function PLUGIN:BackendExecEnv(ctx)
    local env_vars = {}
    collect(ctx.install_path, env_vars, 0)
    return { env_vars = env_vars }
end
