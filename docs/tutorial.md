# oh-my-mise（omm）使用教程

> 面向中文用户的一站式教程：从零安装、让 `omm` 和它安装的工具能在 shell 里直接调用，
> 再到日常管理工具、中国网络加速、Web 界面和卸载，最后附常见问题。

---

## 0. 它是什么

`oh-my-mise`（命令行 `omm`）是一个 **mise 的友好前端 + 便携工具箱**：

- 内置一套 **便携 mise**（数据、配置、缓存全隔离，不污染系统）；
- 统一搜索 / 安装 **mise（registry/aqua）、Scoop、Homebrew、系统包** 等多来源工具；
- 提供 **可选的国内网络加速**（GitHub 镜像、hosts IP 网关、上游代理），默认全部关闭；
- 带一个 **Web GUI** 和一个可选的**后台守护进程**。

`omm` 未定义的命令都会原样传给便携 mise，所以 `omm run`、`omm tasks`、`omm use`、
`omm set`、`omm trust`、`omm prune` 等和 mise 用法一致。

---

## 1. 安装

### 1.1 下载 release 并校验

从 GitHub Releases 下载对应平台的压缩包：

<https://github.com/BBDXF/oh-my-mise/releases>

Linux / macOS 是 `omm-<版本>-<os>-<arch>.tar.gz`，Windows 是 `.zip`，同目录还有一份
`SHA256SUMS`。下载后先校验，例如：

```bash
sha256sum -c SHA256SUMS 2>/dev/null | grep linux-amd64   # 输出 OK 即通过
```

> 国内网络下载 GitHub 慢？可以先开启你已有的代理再下载，或参考第 5 章先把二进制本身
> 放好、用 `omm net` 加速后续的所有下载。

### 1.2 解压到哪：便携模式

解压后目录里有 `omm`（主程序）、`omm-gui`（可选原生窗口/托盘）、`QUICKSTART.txt` 和一个
**`omm-data` 目录**。`omm-data` 存在 = **便携模式**：omm 和它装的所有东西都在程序旁边，
这是默认推荐方式。例如本机安装到 `~/.local/share/oh-my-mise`（按需选择）：

```bash
mkdir -p ~/.local/share/oh-my-mise
tar -xzf omm-<版本>-linux-amd64.tar.gz -C /tmp
cp -r /tmp/omm-<版本>-linux-amd64/* ~/.local/share/oh-my-mise/
```

便携 home 的确定顺序（`omm home` 可查看实际值）：

1. 环境变量 `OMM_HOME`（显式指定）；
2. 程序旁边的 `omm-data` 目录（便携模式）；
3. 默认 `~/.oh-my-mise`。

三个位置的数据彼此独立，可以并存。

### 1.3 初始化

```bash
omm setup
```

`omm setup` 会：下载便携 mise → 写入 omm 自己的隔离目录 → 构建各类索引缓存
（mise registry、Scoop bucket、brew index 等，国内网络可用代理或见第 5 章加速）。
如果当前 shell 有代理，先导出再运行，例如：

```bash
export https_proxy=http://127.0.0.1:7897 http_proxy=http://127.0.0.1:7897
omm setup
```

### 1.4 验证

```bash
omm home        # 便携 home 路径
omm version     # omm 版本 + 便携 mise 版本
omm doctor      # 健康检查：home、config、mise、net、scoop
```

---

## 2. 让 shell 直接调用 omm（PATH）

`omm` 默认**不会**自己改你的 shell 配置，需要你显式做一次 `omm path install`
（可完全撤销）。

### 2.1 先看会改什么，再应用

```bash
omm path print      # 预览：要写到哪个 shell 启动文件、加哪些内容
omm path install    # 应用：写入 ~/.bashrc（或 ~/.zshrc / fish 配置 / Windows 用户环境变量）
```

写入的内容大致是：

```bash
# >>> oh-my-mise >>>
export PATH='/home/oci/.local/share/oh-my-mise':"$PATH"
eval "$(omm activate bash)"
# <<< oh-my-mise <<<
```

即：把 omm 的目录加进 `PATH`，然后执行 `omm activate bash`——它导出 omm 的隔离目录
（`MISE_DATA_DIR` 等）并激活便携 mise，把已装工具的管理目录放进 `PATH`。

### 2.2 生效与验证

```bash
source ~/.bashrc        # 或直接新开一个终端
type omm                # 应指向你安装的目录
omm version
```

此后任何新打开的终端都能直接：

```bash
omm ...                 # omm 本身
<tool> ...              # omm 安装的工具（如 ripgrep 的 rg）
```

### 2.3 撤销

```bash
omm path uninstall      # 精确移除刚才那段（保留一次 .omm-bak 备份）
```

### 2.4 手动方式（不想改文件时）

```bash
eval "$(omm activate bash)"         # 当前 shell 生效，bash/zsh
omm activate fish | source          # fish
omm activate pwsh | Out-String | Invoke-Expression   # PowerShell
```

> Windows 上 `omm path install` 写的是**用户环境变量**（PATH + `MISE_*` 目录），
> 任何 shell 都能用，不需要改 profile。

---

## 3. 搜索、安装与管理工具

工具统一由便携 mise 管理，装入 omm 的隔离目录，版本之间互相隔离、可随时切换。

```bash
omm search ripgrep                        # 跨源搜索（mise/aqua、scoop、brew、系统包）
omm search "fira code"                    # 多关键词搜索
omm search freelens                      # 其他来源结果少于阈值时，追加 GitHub 官方搜索
omm search freelens --source github      # 强制只用 GitHub 官方搜索

omm install ripgrep                       # 显示候选，让你选择（编号或回车选推荐）
omm install ripgrep -y                    # 直接选第一个受支持的候选，装到全局配置
omm install "ripgrep@14.1.1"              # 指定版本
omm install ripgrep --local               # 只写进当前项目的 mise.toml
omm install ripgrep --dry-run             # 只看候选和将执行的命令，不真正安装

omm list               # 已安装/已激活的工具（别名 omm ls）
omm list --installed   # 只看已安装的
omm which rg           # 哪个工具提供了 rg 这个命令
omm outdated           # 检查哪些工具可升级
omm upgrade            # 升级所有已安装工具（mise upgrade）
omm upgrade ripgrep    # 只升级某一个
omm uninstall ripgrep                # 卸载并清理
omm uninstall ripgrep --keep-config  # 只删安装，留着配置条目
omm versions ripgrep --last 5        # 可安装的历史版本
```

> 注意：很多 aqua 工具的可执行名和包名不同，比如 `ripgrep` 包的命令是 **`rg`**，
> 装完之后在终端里调用 `rg`。`omm which <命令名>` 可以帮你查来源。

> 兜底搜索：GitHub 官方搜索是一条**常规来源**，由阈值 `search.github_min_results` 控制
> （默认 `10`：当其他来源返回的结果少于该值时，`omm search` 会追加 GitHub 官方仓库搜索，
> 行首 source 显示 `github`；`omm install` 在候选不足时也会给出 `github:owner/repo` 候选）。
> 例如 GUI 应用 `freelens` 在其它渠道都没有结果，会自动出现 `github  freelensapp/freelens`。
> 调整方式：
> ```bash
> omm config set search.github_min_results 0        # 0 = 总是搜索 GitHub
> omm config set search.github_min_results 999999   # 很大的值 ≈ 关闭 GitHub 搜索
> ```
> 这类候选走 mise 的 github 后端（安装 GitHub Release 里的预编译二进制）；纯 GUI/桌面应用
> 或依赖很多的软件，用系统包管理器或官方安装包通常更合适。

> **`github:owner/repo` 到底装哪个？** 由 mise 的 github 后端决定：它每次只从最新 release 里**自动挑选一个**
> 资产，且必须匹配当前 OS/架构、可执行名匹配。按优先级：
>
> 1. **原生归档**：tar.gz / tar.xz / tar.zst / tar.bz2 / zip —— 首选，下载后解压到安装目录并自动发现可执行文件；
> 2. **单文件可执行**：AppImage / .jar / .phar / .pyz / .exe —— 没有合适归档时才选，直接落地为可执行文件（不解压）；
> 3. **系统安装包**：`.deb` / `.rpm` / `.msi` / `.dmg` / `.pkg` / `.apk` —— **默认不会被自动选中**（mise 认为它们
>    解不开可运行工具）；若 release 只有这些格式，`omm install github:o/r` 会失败。
>    校验和、签名、SBOM 等文件永远不会被选中。
>
> 实测：`git-lfs`（同一 release 发 tar.gz + deb + rpm）装的是 `git-lfs-linux-amd64-v3.8.1.tar.gz`；
> `freelens`（Linux 只发 AppImage/deb/rpm）装的是 `Freelens-*.linux-amd64.AppImage`。
> 若想锁定某个具体格式，在项目的 `mise.toml` 里显式指定：
> ```toml
> [tools]
> "github:owner/repo" = "latest"
> [tool.options."github:owner/repo"]
> asset_pattern = "*.tar.gz"   # 锁定资产（glob）；也可用 matching_regex / url + format
> ```

---

## 4. mise 命令直接透传 + 项目级版本

所有 omm 未定义的命令都会交给便携 mise 执行，语法和 mise 完全一致：

```bash
omm use node@22 ripgrep          # 当前项目需要哪些工具（写入当前目录 mise.toml）
omm install                      # 不加参数 = 安装当前项目 mise.toml 声明的全部工具
omm run npm test                 # 在当前项目要求的工具环境里跑命令
omm tasks                        # 列出 mise-tasks
omm set MISE_ENV=dev             # 设置环境变量
omm trust                        # 信任项目配置
omm prune                        # 清理未使用的版本
omm env                          # 打印 omm 给 mise 加的哪些环境变量
omm exec node@20 -- node --version
```

**项目级版本**：进入有 `mise.toml` 的项目目录后，第 2 章的 `omm activate` 会自动按项目切换
工具版本，不需要任何额外操作。`omm usage` 会打印内置的完整使用指南（Web GUI 里也有）。

---

## 5. 中国网络环境加速（可选，默认全部关闭）

先看当前状态：

```bash
omm net status        # mirrors / hosts_ip / 上游代理 / 镜像排名
omm net probe         # 拉取镜像列表并健康检查、排名
```

### 5.1 镜像（最常用）

```bash
omm net enable mirrors          # 把健康镜像写进 mise 的 url_replacements
omm net disable mirrors         # 关闭
omm config set net.mirror_manual '["https://gh-proxy.com"]'   # 追加自定义镜像
```

开启后，mise 下载 GitHub release 会优先走健康镜像；镜像列表本身的获取、以及
`omm setup` 首次下载 mise 都内置了“种子镜像”兜底，不依赖先能访问 GitHub。

- `GITHUB_TOKEN` 只会发送给直连/上游代理/hosts IP，**不会**发给第三方镜像。
- 安全加强项（可选，默认关）：
  ```bash
  omm config set net.verify_metadata true    # 镜像获取发布元数据时要两个镜像一致
  omm config set net.verify_checksums true   # 安装前校验压缩包 SHA256
  ```

### 5.2 hosts IP 网关

```bash
omm net enable hosts        # 用本地 CONNECT 网关 + GitHub 主机名 IP 直连，无中间人
omm net proxy               # 前台跑网关（或交给守护进程：omm daemon start）
```

网关优先级固定为 **上游代理 > hosts IP > GitHub 镜像**，hosts 失败自动回退镜像。

### 5.3 复用你已有的代理

```bash
omm config set net.upstream_proxy http://127.0.0.1:7897
# 或在启动守护进程/运行命令前导出 https_proxy / http_proxy / all_proxy
```

### 5.4 查看生效结果

```bash
omm net status      # 显示 effective upstream、gateway、镜像排名
omm doctor
```

---

## 6. Web GUI 与守护进程（可选）

```bash
omm gui                       # 打开 Web GUI：原生窗口；没有原生窗口则用浏览器
omm-gui                       # 托盘 + 窗口（Linux 上 `omm gui` 也可以调用它）

omm daemon start              # 后台守护进程（Web GUI + 代理 + 定时刷新，无需终端）
omm daemon status             # 显示地址/令牌；status 输出的 URL 带令牌，可直接打开
omm daemon stop
omm daemon autostart print    # 先看开机自启会装什么
omm daemon autostart install  # 再决定是否安装（systemd user / launchd / 计划任务）
```

GUI 从不自己提供网页：它总是连**一个真正的 `omm` 服务器**——有守护进程就复用，没有就临时起一个
`omm serve` 子进程（窗口/托盘退出时自动停掉）。所以界面内容永远和 `omm serve`/`omm daemon` 一致，
即使 `omm-gui` 是旧版本也只显示 `omm` 提供的内容。

守护进程只监听本机回环地址，访问 Web API 需要 `daemon.json` 里的令牌；默认不自动启动，
纯命令行使用完全可以不启动它。

---

## 7. 更新与卸载

```bash
omm self-update --check        # 只看是否有新版本
omm self-update                # 升级 omm 本体（校验 SHA256，不动你的数据）
omm self-uninstall             # 撤销：停守护进程、删自启、撤 PATH；--purge 再删全部数据
omm path uninstall             # 只撤销第 2 章的 PATH 修改
```

> `omm self-update` 只替换程序本体，配置、已装工具、缓存都不动。

---

## 8. 常见问题（FAQ）

**Q：装了工具，终端里却提示 command not found？**
按顺序检查：

1. 是否新开了终端 / `source ~/.bashrc`（PATH 修改对新终端才生效）；
2. 是否做过 `omm path install`（第 2.1 节），或手动 `eval "$(omm activate bash)"`；
3. 命令名可能和包名不一致：`omm list` 看装了什么，`omm which <命令名>` 查实际二进制；
   例如 `ripgrep` 的命令是 `rg`；
4. `omm doctor` 看便携 home / mise 是否正常；`omm home` 确认数据目录没被换掉
   （比如设置了别的 `OMM_HOME`）。

**Q：数据都放在哪、怎么挪走？**

- omm 本体 + 它的所有数据默认在安装目录（便携）或 `~/.oh-my-mise`；
- 工具装进 `<home>/mise/data/installs/<工具>/<版本>`；
- 只需整体搬走该目录，更新 `~/.bashrc` 里的 `PATH` 即可（或设 `OMM_HOME`）。

**Q：提示 GitHub API 限速 / 401？**
在环境导出 `GITHUB_TOKEN` 再运行，例如 `export GITHUB_TOKEN=ghp_xxx`；或在第 5 章开启
镜像/上游代理后重试。

**Q：`omm setup` 或下载很慢、失败？**
先确认 shell 里有没有可用代理并导出；再 `omm net enable mirrors` 让后续下载走镜像
（seed 镜像能让 `omm setup` 本身也能在无 GitHub 直连时完成）。

**Q：`omm` 会不会偷偷改我的 shell？**
不会。只有 `omm path install` / `omm daemon autostart install` 会写配置文件，且都可精确撤销
（`omm path uninstall` / `omm daemon autostart uninstall`）。

---

更多细节见 `README.md`、`omm usage`（内置指南）和 `docs/design.md`。
