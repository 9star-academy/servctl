<div align="center">

<img src="docs/assets/readme/hero-banner.svg" alt="servctl — 一条命令将程序注册为 systemd 常驻服务" width="100%">

<p>
  <a href="#一键安装">一键安装</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="#环境变量增量管理">环境变量</a> ·
  <a href="#日常管理">日常管理</a> ·
  <a href="#九星学院运维套件">九星套件</a> ·
  <a href="#开发和验证">开发验证</a>
</p>

</div>

---

Go 编写，**无第三方 Go 依赖，不运行额外守护进程**。进程由系统原生 `systemd` 管理，日志由 `journald` 管理，适用于运行 systemd 的 Linux 服务器（Ubuntu 20.04+，amd64 / arm64）。

| 能力 | 说明 |
| --- | --- |
| **一行注册与原子更新** | 生成 unit、校验、启动并设开机自启；`--replace` 原地原子替换，失败自动回滚原配置 |
| **持久化就绪探活** | `--wait-port` / `--health-url` 自动记录在 unit 头部，`restart` / `start` 时自动复跑验活 |
| **环境变量增量管理** | `servctl env list\|set\|unset` 直接增删改变量，无需重敲整条 `install --replace` |
| **资源配额与交互菜单** | `servctl list` 自动展示 `已用/上限`（如 `68.0MiB/256M`）；终端直接输入 `sudo servctl` 打开中文编号菜单 |

<p align="center">
  <img src="docs/assets/readme/preview-cli.svg" alt="servctl 终端实机示例：服务列表、环境变量管理与分级日志" width="100%">
</p>

## 一键安装

```bash
curl -fsSL https://raw.githubusercontent.com/9star-academy/servctl/main/scripts/install.sh | sudo bash
```

安装脚本自动识别 `amd64` / `arm64`，下载最新正式 Release、校验 SHA-256 并原子安装到 `/usr/local/bin/servctl`（失败不会覆盖已有版本，再次运行不会中断已托管服务）。

<details>
<summary><strong>更多安装选项：指定版本 / 镜像源 / 自定义目录 / 自更新 / 支持边界</strong></summary>

### 支持环境
- Linux + 正在运行的 systemd，面向 Ubuntu 20.04+（systemd 240+）。不支持没有 systemd 的普通 Docker 容器。
- Linux amd64 / arm64 发布包，服务器无需安装 Go。
- 安装工具及修改系统服务需要 `sudo`；业务进程使用 `--user` 指定的已有本地用户。
- 程序应是对应服务器操作系统/CPU 的可执行文件，或带有效 shebang 的可执行脚本，并以前台方式运行。不直接运行 `.go` 源码。

### 先检查脚本或指定版本安装
```bash
curl -fL https://raw.githubusercontent.com/9star-academy/servctl/main/scripts/install.sh -o /tmp/servctl-install.sh
less /tmp/servctl-install.sh
sudo bash /tmp/servctl-install.sh v0.4.0
```

验证安装：
```bash
servctl --version
servctl --help
servctl list
```

### 自定义目录与国内镜像
- 自定义安装目录：`sudo env SERVCTL_INSTALL_DIR=/opt/bin bash /tmp/servctl-install.sh`（需自行加入 `PATH`）。
- 访问 GitHub 受限时可通过 `SERVCTL_REPO_URL=https://你的镜像地址/9star-academy/servctl` 指定镜像仓库（`install.sh` 与 `servctl update` 均支持，且仍强制 HTTPS 与 SHA-256 校验）。
- 若提示“仓库尚未发布正式 Release”，请先检查 [Releases](https://github.com/9star-academy/servctl/releases) 与 [Actions](https://github.com/9star-academy/servctl/actions) 是否已完成正式版构建（包含 `servctl_linux_amd64.tar.gz`、`servctl_linux_arm64.tar.gz` 与 `checksums.txt`）。

### 更新 servctl
```bash
sudo servctl update
servctl --version
```
- 每次执行 `update` 检查 GitHub 最新正式版，通过 SHA-256 校验后原子替换；更新期间已托管业务进程持续运行。
- 自定义安装目录可直接执行完整路径的 `servctl update`（必要时加 `sudo`）。源码构建的 `dev` 版本可通过重编译或安装脚本升级。

</details>

## 快速开始

以 `ubuntu` 用户运行 `/www/wwwroot/myapp/myapp`（监听 8200）为例：

```bash
chmod +x /www/wwwroot/myapp/myapp

# 1. 注册并启动服务（带内存上限与 HTTP 健康探活）
sudo servctl install myapp \
  --exec /www/wwwroot/myapp/myapp \
  --workdir /www/wwwroot/myapp \
  --user ubuntu \
  --memory-max 256M \
  --health-url http://127.0.0.1:8200/health \
  -- --port 8200

# 2. 查看所有托管服务与日志
servctl list
sudo servctl logs myapp -f -n 50
```

> [!TIP]
> 在 Linux 交互式终端直接运行 `sudo servctl`（不带参数）即可打开中文编号菜单，按编号点选服务执行重启、查日志、改环境变量或卸载。

<details>
<summary><strong>完整安装参数、安全说明与原地更新（<code>--replace</code>）</strong></summary>

```bash
sudo servctl install myapp \
  --exec /www/wwwroot/myapp/myapp \
  --workdir /www/wwwroot/myapp \
  --user ubuntu \
  --env APP_ENV=production \
  --env-file /etc/myapp/secrets.env \
  --desc "MyApp API" \
  --restart on-failure \
  --restart-sec 5s \
  --memory-max 512M \
  --cpu-quota 150% \
  --after postgresql.service \
  --wait-port 8200 \
  --health-url http://127.0.0.1:8200/health \
  --ready-timeout 20s \
  -- --port 8200
```

- `myapp` 生成 `/etc/systemd/system/myapp.service`，不必与可执行文件名一致；`--user` 必填且不会因 `sudo` 变为 root。
- `--workdir` 默认当前目录；最后一级目录名不能以空格结尾（防止部分 systemd 版本丢失末尾空格）。相对程序路径相对当前执行目录解析。
- `--` 后的应用参数原样传递，不经过 shell，`$HOME`、`%n` 不会展开；勿把密码放进参数里，敏感信息建议使用 `0600 root:root` 的 `--env-file`。
- `--memory-max` / `--cpu-quota` 通过 cgroup 限制资源；`--after` 追加依赖单元；`--no-enable` / `--no-start` 按需跳过自启或启动。
- `--replace` 原地更新已有的 servctl 托管服务（先 `systemd-analyze verify`，原子替换并重启；若启动或就绪检查失败则自动回滚原配置并重启原服务）。拒绝覆盖非 servctl 托管的系统服务。
- `--wait-port` / `--health-url` / `--ready-timeout`（默认 `15s`）会在 `active` 后继续验证业务就绪，并自动记录在 unit 头部注释中供后续 `restart` / `start` 复跑。未传时仅检查 2 秒进程存活，请自行用 `ss -ltnp` 或健康接口二次确认。
- servctl 不修改业务文件权限，也不配置 Nginx、端口、DNS、防火墙或安全组。

</details>

## 环境变量增量管理

修改已托管服务的内联环境变量时，无需重敲整条 `install --replace`：

```bash
servctl env list myapp
sudo servctl env set myapp GIN_MODE=release PORT=8200
sudo servctl env unset myapp DEBUG
```

修改前自动通过 `systemd-analyze verify` 校验，原子写入并重载；若服务当前处于 `active` 状态会自动重启并复跑已保存的就绪探活。

## 日常管理

| 操作 | 命令 |
| --- | --- |
| 打开交互式菜单 | `sudo servctl` |
| 列出托管服务 | `servctl list`（支持 `--json`、`--all`、`--failed`） |
| 增量管环境变量 | `servctl env list\|set\|unset myapp [...]` |
| 查看配置 / 状态 | `servctl show myapp` / `servctl status myapp` |
| 查看 / 追踪日志 | `sudo servctl logs myapp -f -n 100 --since "1 hour ago" --level err` |
| 启停 / 重启 | `sudo servctl start\|stop\|restart myapp`（自动复跑已保存探活） |
| 开机自启开关 | `sudo servctl enable myapp` / `sudo servctl disable myapp` |
| 卸载服务 / 自更新 | `sudo servctl uninstall myapp` / `sudo servctl update` |

<details>
<summary><strong>操作已有系统服务、<code>list</code> 字段说明与行为边界</strong></summary>

### 操作非托管系统服务
`status`、`show`、`logs`、`start`、`stop`、`restart`、`enable`、`disable` 同样支持系统自带或手工创建的 unit（支持 `.service` 后缀及 `getty@tty1.service` 实例名）：
```bash
servctl status nginx.service
sudo servctl logs nginx -f -n 100
sudo servctl restart nginx
```

### `servctl list` 字段与参数说明
- 默认仅列出 `/etc/systemd/system/` 中带 servctl 标记的普通 `.service` 文件（含已停止与失败服务）；加 `--all` 查看系统全部非模板服务（JSON 中通过 `managed` 区分）；加 `--failed` 仅筛选失败服务；加 `--json` 输出结构化 JSON。
- `NAME`（不含 `.service`）、`STATE`（`active`/`inactive`/`failed`）、`AUTOSTART`（`enabled`/`disabled` 等 systemd 原始值）、`PID`、`UPTIME`、`RESTARTS`、`USER`。
- `MEM` 显示当前内存占用；配置了 `--memory-max` 时自动显示为 `当前/上限`（如 `84.0MiB/256M`），JSON 附带 `memory_max` 字段。交互终端按状态着色，管道或 `NO_COLOR=1` 自动关闭。

### 行为边界
- `stop` 不改自启，`enable`/`disable` 不启停当前进程；默认 `Restart=on-failure`、`RestartSec=3`、60 秒内最多重启 5 次，触发限流修复后执行 `sudo systemctl reset-failed myapp && sudo servctl start myapp`。
- `status` 透传 `systemctl status` 退出码；`uninstall` 仅删 servctl 标记的 unit，**绝不删除程序、配置、日志或数据库**。
- systemd 不继承交互终端环境，环境变量请使用 `env set`、`--env` 或 `--env-file`。

</details>

## 九星学院运维套件

| 工具 | 职责 | 核心特点 |
| --- | --- | --- |
| [ShellReady](https://github.com/9star-academy/ShellReady) | 新机终端与 BBR | 一条命令配好 Zsh、Starship、Atuin、zoxide、trzsz 与 BBR |
| **servctl**（当前） | 常驻服务托管 | systemd service、原子回滚、持久化健康探活、环境变量增量管理 |
| [bakctl](https://github.com/9star-academy/bakctl) | 加密冷备与恢复 | 文件 / SQLite / PostgreSQL、AES-256-GCM、本地 / S3 / R2、试恢复校验 |
| [cronctl](https://github.com/9star-academy/cronctl) | 定时调度与告警 | systemd timer、同环境试跑、7 次节拍趋势、Bark / TG / 飞书 / 钉钉推送 |

## 开发和验证

```bash
go test -race -coverprofile=coverage.out ./...
go vet ./...
bash scripts/test-install.sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/servctl-linux-amd64 ./cmd/servctl
```

<details>
<summary><strong>Linux 实机冒烟测试与 GitHub Release 发布流程</strong></summary>

### 实机 systemd 冒烟检查（请在一次性测试机执行）
```bash
go build -o /tmp/servctl ./cmd/servctl
sudo bash scripts/test-systemd.sh /tmp/servctl
```
覆盖运行用户、工作目录、特殊字符参数、环境变量、资源限制、重复安装保护、`--replace` 回滚、启停/重启、卸载保留业务文件及 `list`（含 `--json`）。开机自启重启验收请在非生产测试机执行。

### 发布正式版本
CI 通过后推送语义化 tag，`.github/workflows/release.yml` 自动测试、构建 `servctl_linux_{amd64,arm64}.tar.gz` + `checksums.txt`、发布 Release 并执行在线安装/升级验证：
```bash
git tag v0.4.0
git push origin v0.4.0
```

</details>

---

基于 [MIT License](LICENSE) 开源 · ReedTang666 ♥️ you
