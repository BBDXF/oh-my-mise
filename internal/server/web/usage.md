# oh-my-mise 使用说明

omm 是 mise 的伴侣工具：给便携 mise 增加 Scoop 软件源、brew/aqua/conda 发现、统一搜索与配置，以及可选的国内网络辅助。
**mise 的全部功能都可以直接通过 omm 使用**，并自动带上 omm 的隔离目录、镜像设置和 scoop 插件。

## 快速开始

```
omm setup                 # 下载便携 mise、桶和索引（只需一次）
omm search ripgrep        # 统一搜索（scoop / mise / brew / aqua / conda / 系统包），带版本
omm install ripgrep       # 列出候选 → 你确认 → 安装
omm list                  # 已安装的工具
omm gui                   # 本界面（原生窗口）；omm serve 在浏览器里打开
```

## GitHub 官方搜索与 `github:` 安装

`github:owner/repo` 是一条**常规来源**，由阈值 `search.github_min_results` 控制（默认 `10`；`0` = 总是搜索）：
当其它来源返回的结果少于该值时，`omm search` 会追加 GitHub 官方仓库搜索，例如 GUI 应用
`freelens` → `github  freelensapp/freelens`；`omm install <名>` 候选不足时同样给出 `github:owner/repo` 候选。

`omm config set search.github_min_results 0` 可改为总是搜索。请求走与网关一致的回退链，`GITHUB_TOKEN` 不会发送给第三方镜像。

### `github:owner/repo` 到底装哪个

由 mise 的 github 后端决定，每次只自动挑选**一个**资产（须匹配当前 OS/架构、可执行名匹配）。按优先级：

- **原生归档**：tar.gz / tar.xz / tar.zst / tar.bz2 / zip —— 首选，下载后解压到安装目录并自动发现可执行文件；
- **单文件可执行**：AppImage / .jar / .phar / .pyz / .exe —— 无合适归档时退回，直接落地为可执行文件（不解压）；
- **系统安装包**：`.deb` / `.rpm` / `.msi` / `.dmg` / `.pkg` / `.apk` —— **默认不会自动选中**；release 只发这些格式时安装会失败。校验和、签名、SBOM 文件也永远不会被选中。

要锁定具体格式，在项目 `mise.toml` 里显式指定：

```toml
[tools]
"github:owner/repo" = "latest"
[tool.options."github:owner/repo"]
asset_pattern = "*.tar.gz"   # glob；也可用 url + format
```

## 两类命令

**1. omm 自己的命令**（有增强：多源搜索、候选确认、缓存等）

| 命令 | 作用 |
|---|---|
| `setup` / `update` / `cache` | 初始化、刷新索引、缓存状态与清理 |
| `search` / `info` / `versions` | 搜索、包详情、可安装版本 |
| `install` / `uninstall` / `list` | 安装（需确认）、卸载、已装列表 |
| `upgrade` / `outdated` / `which` / `exec` | 同名 mise 命令的直通 |
| `bucket` | 管理 Scoop 桶 |
| `config` / `net` | 统一配置、国内网络辅助（默认关闭） |
| `activate` / `env` / `path` | shell 激活、环境变量、写入 PATH（需你主动执行，可撤销） |
| `serve` / `gui` / `daemon` | Web 界面、原生窗口、后台守护进程 |
| `doctor` / `version` / `home` | 诊断、版本、数据目录 |
| `self-update` / `self-uninstall` | 更新 omm、卸载 omm 的改动 |

**2. 其余一切都交给 mise**

不是上表中的命令，会原样交给便携 mise 执行：

```
omm run build            # mise run：项目任务
omm tasks                # 列出任务
omm use scoop:jq@1.8     # 写入当前项目 mise.toml 并安装
omm set FOO=bar          # 项目环境变量
omm trust                # 信任当前目录的配置
omm prune                # 清理未使用的版本
omm lock / watch / generate / ...
```

和上表同名、但想用 **mise 自己的版本**时，用 `omm mise <命令>`：例如 `omm mise ls --current`、`omm mise doctor`、`omm mise env`。

## 在项目里使用（mise.toml）

在项目目录放一个 `mise.toml`，工具可以来自任何后端，包括 omm 带的 `scoop:`：

```toml
[tools]
node = "22"
"scoop:jq" = "latest"
"aqua:BurntSushi/ripgrep" = "latest"

[env]
APP_ENV = "dev"

[tasks.check]
description = "lint and test"
run = ["jq --version", "echo $APP_ENV"]
```

```
omm trust                # 首次信任
omm install              # 无参数：按 mise.toml 安装全部工具
omm run check            # 运行任务（环境和 PATH 已就绪）
omm exec -- jq --version
```

让命令行里直接能用这些工具：执行一次 `omm path install`（写入 shell 配置/用户环境变量，`omm path uninstall` 撤销），
之后进入项目目录即自动生效。

## 工具来源

- **scoop:名字**：Scoop 桶里的软件（Windows 为主，支持旧版本，见 `omm versions 名字`）。会执行桶里的 PowerShell 钩子，候选里会标注。
- **名字**：mise 自带 registry；**aqua:owner/repo**：aqua-registry；**conda:名字**：conda-forge（默认关闭，`conda.enabled`）。
- **brew**：只作为发现索引，解析到上游（GitHub/npm/PyPI）再生成 mise 安装方式；系统包管理器只显示你该执行的命令，omm 不会运行。
- 指定版本：`omm install ripgrep@14.1.0`；仅当前项目：`omm install ripgrep --local`。

## 目录与便携模式

数据目录优先级：环境变量 `OMM_HOME` → 程序旁边的 `omm-data/` 目录 → `~/.oh-my-mise`。
解压发布包即为便携模式；删除 `omm-data/` 则改用用户目录。配置文件：`<数据目录>/config.toml`（`omm config show` 查看生效值）。

## 国内网络辅助（可选，默认关闭）

```
omm net enable mirrors   # 通过健康检查过的 GitHub 镜像下载（写入 mise url_replacements）
omm net enable hosts     # 本地网关：上游代理 > hosts IP > GitHub 镜像，需要后台运行（omm daemon start 或 omm gui）
omm config set net.upstream_proxy http://127.0.0.1:7890   # 显式指定本地网关的上游代理
```

启用 `hosts_ip` 后，mise 的 GitHub 下载会先经过本地网关（`http://127.0.0.1:7789/__omm/github/...`），按固定优先级尝试：

1. 上游代理：`net.upstream_proxy`，未设置时自动继承守护进程环境里的 `HTTPS_PROXY` / `HTTP_PROXY` / `ALL_PROXY`；
2. hosts IP 直连（仅域名在 hosts 列表中时）；
3. GitHub 健康镜像（按探测排名依次尝试）。

如果 hosts IP 失败会自动回退到 GitHub 镜像。mise 的 `HTTP_PROXY`、`HTTPS_PROXY`、`ALL_PROXY` 会统一指向本地网关，并自动把 `127.0.0.1`、`localhost`、`::1` 加入 `NO_PROXY`。启用 `hosts_ip` 时，守护进程只按其启动时的代理环境解析上游代理；修改环境变量后请重启守护进程。

拉取镜像列表和 hosts 列表本身也不依赖先访问 GitHub：`mirror_source` 和 GitHub 上的自定义 `hosts_source` 会按“上游代理 → 缓存的 hosts IP → 镜像（手动镜像、已缓存健康镜像、内置种子镜像）→ 直连”回退（未启用 `net.mirrors` 时直连优先，直连失败仍会用种子镜像兜底）。内置种子镜像只有在通过原始文件内容校验和发布包 Range 校验后才会被判定为可用。默认的 `hosts_source` 域名 `raw.hellogithub.com` 是 HellogitHub 的独立服务，不是 GitHub 本身。

`omm setup` 首次安装便携 mise 时使用同一套引导回退链：GitHub API 发布信息查询和 mise 压缩包下载都支持“上游代理 → hosts IP → 镜像 → 直连”。以下两项加强校验默认关闭，可按需开启：

```bash
omm config set net.verify_metadata true   # 通过镜像获取发布元数据时要求两个不同镜像结果一致
omm config set net.verify_checksums true  # 安装前校验 mise 压缩包的 SHA256
```

`GITHUB_TOKEN` 只会发送给直连、上游代理或 hosts IP 路径，不会发送给第三方镜像。

镜像列表来自 MirrorHub（节点由 MirrorHub 提供）。这些功能不会替代你自己的代理或 VPN。

## 后台与托盘

- `omm daemon start|stop|status`：后台运行 Web/API、本地代理和定时刷新；`omm daemon autostart print|install` 设置开机自启。
- `omm-gui`：托盘图标 + 窗口，关闭窗口不退出，托盘菜单"退出"才停止。
- 所有命令在没有守护进程时都能独立运行；`--standalone` 或 `OMM_STANDALONE=1` 可强制忽略守护进程。

## 常见问题

- **提示未初始化**：运行 `omm setup`（或在页面顶部点“初始化”）。
- **GitHub 限流**：设置环境变量 `GITHUB_TOKEN`。
- **某个 Scoop 包不能装**：看候选里的备注（钩子、msi、InnoSetup、依赖的桶是否已启用）；`scoop.hooks=false` 会拒绝带脚本的包。
- **卸载 omm**：`omm self-uninstall`（只撤销改动）；`--purge` 同时删除全部数据。
