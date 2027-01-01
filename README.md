# 3m-ui

<p align="center">
  <img src="frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: **README** · [English](./docs/readme/README.en.md) · [简体中文](./docs/readme/README.zh-CN.md) · [繁體中文](./docs/readme/README.zh-TW.md) · [日本語](./docs/readme/README.ja.md) · [한국어](./docs/readme/README.ko.md) · [Español](./docs/readme/README.es.md) · [Français](./docs/readme/README.fr.md) · [Deutsch](./docs/readme/README.de.md) · [Русский](./docs/readme/README.ru.md) · [Português (Brasil)](./docs/readme/README.pt-BR.md) · [Tiếng Việt](./docs/readme/README.vi.md) · [Bahasa Indonesia](./docs/readme/README.id.md) · [ไทย](./docs/readme/README.th.md) · [Türkçe](./docs/readme/README.tr.md) · [العربية](./docs/readme/README.ar.md) · [हिन्दी](./docs/readme/README.hi.md) · [Polski](./docs/readme/README.pl.md) · [Українська](./docs/readme/README.uk.md)

**Mihomo 服务端 Web 管理面板**

> **稳定版优先：** 默认安装和更新只使用正式 Release。预发布需要主动选择。完整安装包及 Docker 镜像包含固定版本的 Mihomo；详见 [安装、升级与恢复](https://3m-ui.top/guide/install)。

3m-ui 是自托管的 Web 面板，用于在 Linux 上管理 [Mihomo](https://github.com/MetaCubeX/mihomo) 的 Listener、用户、订阅和运行状态。面板、前端资源与 SQLite 驱动编译为单个 Go 二进制，不依赖外部数据库服务。

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](./backend/go.mod)
<a href="https://linux.do" alt="LINUX DO">
      <img src="https://img.shields.io/badge/LINUX-DO-FFB003.svg?logo=data:image/svg%2bxml;base64,DQo8c3ZnIHhtbG5zPSJodHRwOi8vd3d3LnczLm9yZy8yMDAwL3N2ZyIgd2lkdGg9IjEwMCIgaGVpZ2h0PSIxMDAiPjxwYXRoIGQ9Ik00Ni44Mi0uMDU1aDYuMjVxMjMuOTY5IDIuMDYyIDM4IDIxLjQyNmM1LjI1OCA3LjY3NiA4LjIxNSAxNi4xNTYgOC44NzUgMjUuNDV2Ni4yNXEtMi4wNjQgMjMuOTY4LTIxLjQzIDM4LTExLjUxMiA3Ljg4NS0yNS40NDUgOC44NzRoLTYuMjVxLTIzLjk3LTIuMDY0LTM4LjAwNC0yMS40M1EuOTcxIDY3LjA1Ni0uMDU0IDUzLjE4di02LjQ3M0MxLjM2MiAzMC43ODEgOC41MDMgMTguMTQ4IDIxLjM3IDguODE3IDI5LjA0NyAzLjU2MiAzNy41MjcuNjA0IDQ2LjgyMS0uMDU2IiBzdHlsZT0ic3Ryb2tlOm5vbmU7ZmlsbC1ydWxlOmV2ZW5vZGQ7ZmlsbDojZWNlY2VjO2ZpbGwtb3BhY2l0eToxIi8+PHBhdGggZD0iTTQ3LjI2NiAyLjk1N3EyMi41My0uNjUgMzcuNzc3IDE1LjczOGE0OS43IDQ5LjcgMCAwIDEgNi44NjcgMTAuMTU3cS00MS45NjQuMjIyLTgzLjkzIDAgOS43NS0xOC42MTYgMzAuMDI0LTI0LjM4N2E2MSA2MSAwIDAgMSA5LjI2Mi0xLjUwOCIgc3R5bGU9InN0cm9rZTpub25lO2ZpbGwtcnVsZTpldmVub2RkO2ZpbGw6IzE5MTkxOTtmaWxsLW9wYWNpdHk6MSIvPjxwYXRoIGQ9Ik03Ljk4IDcwLjkyNmMyNy45NzctLjAzNSA1NS45NTQgMCA4My45My4xMTNRODMuNDI2IDg3LjQ3MyA2Ni4xMyA5NC4wODZxLTE4LjgxIDYuNTQ0LTM2LjgzMi0xLjg5OC0xNC4yMDMtNy4wOS0yMS4zMTctMjEuMjYyIiBzdHlsZT0ic3Ryb2tlOm5vbmU7ZmlsbC1ydWxlOmV2ZW5vZGQ7ZmlsbDojZjlhZjAwO2ZpbGwtb3BhY2l0eToxIi8+PC9zdmc+" />
    </a>
> 文档：[https://3m-ui.top/docs/](https://3m-ui.top/docs/) · 官网：[https://3m-ui.top/](https://3m-ui.top/)

---

## 特性

| 类别 | 能力 |
|------|------|
| **节点** | 协议注册表驱动的 Listener：VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC（v4 / v5）/ AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / HTTP / SOCKS 等；Reality（含目标探测）、TLS 自签、mTLS 客户端证书、一键批量证书、**流量倍率**、传输层字段互斥校验 |
| **用户与流量** | **一键创建**（随机用户名/密码/UUID，可选绑定全部节点）、绑定节点、流量限额、**按节点分别计量**（计费 = 实际 × 节点倍率）、到期、IP/订阅拉取限制、首次使用起算、周期续期/重置、分组标签、外部订阅合并、批量操作、订阅 Token；**流量历史趋势图**、上传/下载实时速率、按用户或全局清理历史、可配置保留天数 |
| **订阅** | UA 自动识别 Clash/Mihomo YAML、Shadowrocket / v2ray Base64（`?target=shadowrocket`、`?target=v2ray` 始终 Base64）、sing-box JSON；可选 `?target=`；HTML 订阅页（含流量趋势卡片与 Shadowrocket 一键导入）；TUIC/HY2 分享链含 SNI/`allow_insecure` 等客户端参数 |
| **配置** | 生成 → 校验 → 应用 分离；失败回滚上一份 `config.yaml` |
| **Telegram** | 告警与管理命令（需 Token + Chat ID） |
| **多机** | 登记远程面板、健康检查、同步节点镜像、合并订阅；**按名称选择本机节点推送**到远程（默认禁用，可改名/端口）；远端 API Token 经凭据密钥加密存储 |
| **安全** | Web 会话使用 `HttpOnly`、`SameSite=Lax` Cookie（HTTPS 下带 `Secure`），写请求校验自定义请求头防 CSRF；API 客户端可用 Bearer JWT；首登改密、TOTP 两步验证（启用/关闭时轮换会话）、可选 **GitHub OAuth**、随机 `web_path` 前缀、凭据加密、CORS |
| **运维** | 核心启停/更新、Geo、面板 SSL/ACME（含 DNS-01 通配符）、快照备份与恢复、SSH 管理菜单、BBR、防火墙放行、**Cloudflare WARP** 一键注册（WireGuard/MASQUE YAML） |

### 文档入口

- [快速开始（新手）](https://3m-ui.top/guide/quick-start)
- [安装、升级与恢复](https://3m-ui.top/guide/install)
- [流量历史与实时速率](https://3m-ui.top/guide/traffic-history)
- [用户与流量](https://3m-ui.top/guide/users-traffic) · [用户限制：IP · 订阅拉取](https://3m-ui.top/guide/users-limits) · [按节点流量与倍率](https://3m-ui.top/guide/node-traffic)
- [面板 SSL / ACME（HTTP-01、DNS-01 通配符）](https://3m-ui.top/guide/ssl-cert) · [批量应用节点证书](https://3m-ui.top/guide/batch-certificate)
- [订阅格式与 target](https://3m-ui.top/guide/subscription-formats) · [多机节点 / 推送](https://3m-ui.top/guide/cluster) · [路由（客户端订阅 + 服务端出站）](https://3m-ui.top/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/guide/warp) · [SSH 管理菜单](https://3m-ui.top/guide/ssh-menu) · [备份与恢复](https://3m-ui.top/guide/backup-restore) · [安全](https://3m-ui.top/guide/security)

前端：**React + Ant Design + Lucide Icons**（`frontend/`），构建后嵌入单一 Go 二进制。

发布产物：**纯静态链接**（`CGO_ENABLED=0` + modernc SQLite），无需系统 `libsqlite3`，兼容 glibc / musl。

完整安装包 / Docker：`linux/amd64` · `arm64`。高级独立面板二进制另外支持 `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x`，需要自行准备兼容内核。

---

## 快速开始

第一次使用只需五步，完整说明见 [快速开始文档](https://3m-ui.top/guide/quick-start)。

1. **安装**：SSH 登录 Linux 服务器（amd64 / arm64，root 权限），执行下文的[一键安装命令](#快速安装)。
2. **打开面板**：安装结束会打印 `Panel URL`、`Initial administrator` 和 `Initial password`。复制 `Panel URL` 到浏览器打开；地址带随机路径前缀，直接访问根路径返回 404 属正常现象，忘记时运行 `sudo 3m-ui` 打开菜单，选择「访问信息」查看。
3. **登录并改密**：使用用户名 `admin` 和初始密码登录，按提示设置新密码。
4. **一键创建节点**：仪表盘顶部的「一键创建节点」卡片中，选择节点类型（默认推荐 VLESS + REALITY，无需域名和证书），名称可以留空，点击「创建并获取链接」。面板会自动创建入站、专属用户与订阅链接。
5. **导入客户端**：在结果弹窗选择正在使用的客户端（Mihomo / Clash、sing-box、v2rayN / v2rayNG 等），复制订阅链接或扫描二维码，导入后选中节点并测试连接。

### Shadowrocket（小火箭）

在「分享/订阅」中选好用户，点击「一键导入 Shadowrocket」。一键创建节点后，也可以在结果弹窗里选择 Shadowrocket，直接导入或用小火箭扫描订阅二维码。

手动订阅时，在用户的订阅地址末尾加上 `?target=shadowrocket`。服务端参照 Sub-Store `producers/shadowrocket.js` 规范返回仅含 `proxies:` 的 Clash/Mihomo YAML 节点列表（`Content-Type: text/yaml`，含本机入站、远程集群镜像及用户配置的外部订阅节点），分流规则由小火箭本地管理。支持 VLESS、VMess（含 REALITY）、Trojan（含 REALITY）、Shadowsocks/SSR、Hysteria/Hysteria2、TUIC、AnyTLS、Snell（v1–v6）、Mieru、HTTP/HTTPS、SOCKS5/Mixed、WireGuard 以及 **NaiveProxy**（2.2.30+ / 2.2.79 UoT）、**TrustTunnel**（2.2.81+）、**Sudoku**（2.2.92+）；并包含 **ShadowQUIC**（按 Mihomo 字段原样输出；2027-01-01 真机实测小火箭能识别该节点并通过延迟测试）；会跳过小火箭尚不支持的 Tsubasa 等协议，以及 Hysteria2 的 webrtc 混淆节点。如果没有兼容节点，接口返回 HTTP 422，内置订阅页会隐藏小火箭的导入和复制按钮。

### 使用 AI 助手安装（可选）

如果你有 ChatGPT、Claude、Cursor 等 AI 助手，可以把下面整段内容直接粘贴给 AI：它会先做只读检查，等你确认后再运行官方脚本，并带你完成创建节点和导入客户端。完整说明见 [AI 提示词安装文档](https://3m-ui.top/guide/ai-install-prompt)。

<details>
<summary>AI 提示词（点击展开复制）</summary>

```text
请帮我在这台 Linux 服务器上安装 3m-ui（Mihomo 服务端 Web 管理面板）。我是新手，请用简单直白的中文说明，少用术语；需要我操作时一次只给一步。

如果你不能直接在这台服务器上执行命令，请把要执行的命令逐条发给我，说明在哪里粘贴，并等我贴回输出后再继续，不要一次给出全部命令。

一、只读检查（先不要改动系统；唯一例外是缺少 curl 时可以先安装 curl）
逐条执行并给出实际输出，最后用一两句话告诉我：是否适合安装、有哪些注意事项。
1. 权限：确认当前用户是 root 或可以使用 sudo；不满足就停下说明。
2. 架构：uname -m。x86_64 对应 amd64，aarch64 对应 arm64，可使用完整包（面板 + Mihomo 内核）；其他架构需要 --no-mihomo 并自备内核，先停下告诉我。
3. init 系统：/run/systemd/system 存在且 systemctl 可用为 systemd；否则 rc-service 可用为 openrc；两者都没有就停下。
4. 是否已安装：command -v 3m-ui，以及 /etc/3m-ui、/var/lib/3m-ui 是否存在。如果已安装，只允许 sudo 3m-ui update，不要重装覆盖。
5. 端口：用 ss -ltn 检查 8080 是否被占用。被占用时不要结束占用进程，告诉我占用者，并选一个空闲端口作为替代，安装命令改为 curl ... | sudo env PANEL_PORT=<空闲端口> sh（该变量只对新安装生效）。
6. 网络：curl -fsSI --max-time 8 https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh 是否成功，以及 github.com 是否可访问。任一失败就停下，不要切换镜像源或改用第三方脚本。
7. 缺少 curl 时先说明再安装；不要顺便升级其他软件。

二、等我确认后再安装
把检查结果用大白话总结，并列出需要放行的端口（面板端口，以及之后创建节点所需的节点端口），然后暂停，等我回复「安装」。
只运行下面这一条，保持原样，不要拆开或改写：
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
禁止：改写或代理下载地址、追加未说明的参数、替换第三方镜像、先执行 sudo su、关闭防火墙或 SELinux、修改 SSH 配置、删除 /etc/3m-ui 或数据库。

三、安装后验证（把关键输出告诉我）
1. 从安装输出中记下 Panel URL、Initial administrator（admin）和 Initial password。初始密码只在这里告诉我一次，并提醒不要发到公开渠道；如果遗失，可用 sudo 3m-ui reset-admin 重置。
2. 执行 sudo 3m-ui status，确认服务状态为运行中（Status: running / 状态: 运行中）；执行 sudo 3m-ui healthcheck（无输出且退出码为 0 表示面板正常）；执行 sudo 3m-ui version。
3. 明确告诉我：浏览器要打开 Panel URL（形如 http://服务器IP:8080/随机串/）。随机路径必须保留，直接访问 http://服务器IP:8080/ 返回 404 属正常现象，不要因此修改配置或重装。如果地址丢了，运行 sudo 3m-ui 打开菜单，选择「访问信息」查看。
4. 用大白话告诉我下一步怎么做：
   - 在浏览器打开 Panel URL，用 admin 和初始密码登录，按提示修改密码；
   - 登录后点击仪表盘顶部的「一键创建节点」卡片，选择 VLESS + REALITY（推荐，无需域名和证书），名称可留空，点击「创建并获取链接」；
   - 在结果弹窗里选择客户端（Mihomo / Clash、sing-box、v2rayN / v2rayNG 等），复制订阅链接或扫描二维码导入，选中节点并测试连接；
   - 如果页面打不开或客户端连不上，先确认云安全组 / 本机防火墙已放行面板端口和节点实际端口（节点端口在 10000–60000 中分配，按协议需要放行 TCP/UDP），并检查面板「设置 → 网络」里的公网地址。你只告诉我需要放行哪些端口，不要自行修改防火墙或安全组。

四、失败时
先执行 sudo 3m-ui logs 查看报错，再给出简单的排查步骤；不要臆造命令、不要用重装掩盖问题、不要切换到非官方来源。已安装后要修改面板端口，使用 sudo 3m-ui config port <端口>。只有面板完全无法访问且原因不明时，才考虑 sudo 3m-ui reset-config --panel --yes，执行前先说明它会停止服务并清空监听与 SSL 设置。

参考文档：https://3m-ui.top/guide/quick-start · https://3m-ui.top/guide/ai-install-prompt · https://github.com/kazeyukiro/3m-ui
```

</details>

> 如果页面打不开或客户端连不上，请先检查云厂商安全组和系统防火墙是否放行面板端口（默认 TCP `8080`）以及节点实际端口（一键创建会在 `10000–60000` 中分配空闲端口，按协议需要放行 TCP/UDP）。登录后建议在「系统设置」中为面板配置 HTTPS。

---

## 快速安装

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

完整安装支持 Linux amd64 / arm64，自动安装面板、固定版本的 Mihomo 和系统服务。首次配置与管理员密码由程序统一生成；配置已存在时保持原值。其他架构可使用 `--no-mihomo` 配合自行准备的内核，见 [详细安装说明](https://3m-ui.top/guide/install)。安装结束时打印的地址带有首次安装随机生成的 `web_path` 前缀（直接访问根路径会返回 404）；忘记时可在 `3m-ui` 菜单的「访问信息」中查看。

安装完成后主要输出：

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <随机生成，仅显示一次；首次登录必须修改>
```

### 管理命令

`3m-ui` 是统一的管理入口。不带参数时进入交互式 SSH 菜单，带参数时执行对应子命令：

| 命令 | 说明 |
|------|------|
| `3m-ui` | 进入交互式 SSH 管理菜单（服务、更新、备份、SSL/ACME、BBR、Geo、防火墙、语言等） |
| `3m-ui status` | 查看服务状态、开机自启与版本 |
| `3m-ui start` / `restart` / `stop` | 启动、重启、停止面板服务 |
| `3m-ui enable` / `disable` | 开启或关闭服务开机自启 |
| `3m-ui logs [-f]` | 查看最近日志，`-f` 持续跟随 |
| `3m-ui version` | 显示版本、构建信息、更新通道与内置 Mihomo 版本 |
| `3m-ui update [版本\|pre]` | 更新到最新稳定版、指定版本或预发布 |
| `3m-ui channel [stable\|pre] [--update]` | 查看或切换更新通道，可同时立即更新 |
| `3m-ui backup` | 停止服务后生成完整快照（配置、数据、证书、程序与服务定义），随后恢复服务 |
| `3m-ui restore <snapshot.tar.gz>` | 用快照恢复安装与数据 |
| `3m-ui reset-admin` | 生成新的随机管理员密码，旧会话随即失效 |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | 面板无法访问时的 SSH 救援，重置监听/SSL 等配置 |
| `3m-ui healthcheck` | 探测当前配置的 HTTP/HTTPS 面板 |
| `3m-ui config show` | 显示当前 `config.yaml` |
| `3m-ui config port <端口>` | 修改面板端口并重启（启用面板 SSL 后实际监听由 SSL 设置控制） |
| `3m-ui lang [zh\|en\|auto]` | 设置 SSH 菜单语言 |
| `3m-ui uninstall [--purge]` | 卸载；`--purge` 同时删除配置与数据 |
| `3m-ui help` | 显示命令帮助 |

更新与卸载：

```bash
# 推荐（已安装后）
sudo 3m-ui update
# 指定版本：sudo 3m-ui update v1.0.6
# 预发布：sudo 3m-ui update pre
# 从旧安装脚本迁移时，先重新执行上面的最新安装命令，配置和账号会保留。

sudo 3m-ui uninstall
```

### AI 提示词安装

把提示词复制到 ChatGPT / Claude / Cursor 等助手，并说明你的系统（如 Ubuntu 22.04）与是否已有 root SSH。助手应只协助执行官方脚本，不要改写成不明来源命令。完整提示词及使用说明见 [AI 提示词安装文档](docs/ai-install-prompt.md)。

无需手动复制大段文本，用 `curl` 直接把纯文本提示词加载到剪贴板再粘贴：

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.zh.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.zh.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.zh.txt | wl-copy       # Linux Wayland
```

提示词只引导使用下方官方一键脚本，所有下载均校验 `SHA256SUMS`：

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

测试 / 预发布通道（可选，非默认）见 [AI 提示词安装文档](docs/ai-install-prompt.md)。

---

## Docker 安装

Linux VPS 下载发布版本中的 `docker-compose.yml`，在同一目录执行：

```bash
docker compose up -d
docker compose logs 3m-ui
```

镜像为 `ghcr.io/kazeyukiro/3m-ui:latest`，包含面板及固定版本的 Mihomo；`latest` 只跟随稳定版。配置、随机密钥和管理员会自动初始化，首次密码只在首次启动输出一次。默认 host 网络，新增节点后放行实际使用的 TCP/UDP 端口。另提供 `docker-compose.bridge.yml`（仅映射 `127.0.0.1:8080`，需自备 TLS 反代与节点端口映射），以及版本固定、证书配置和持久化恢复说明，见 [安装文档](https://3m-ui.top/guide/install)。

---

## 从源码构建

需要 Node.js ≥ 22.23.4、Go 1.26。手动构建：

```bash
# 前端
cd frontend && npm install && npm run build

# 嵌入并编译后端（示例 amd64）
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

也可以使用 `Makefile`：`make build`（先生成前端资源，再按宿主机构建）、`make build-linux`（纯静态编译全部官方 Linux 架构）、`make release`（附带安装与更新脚本）。

运行时需要本机已安装兼容的 **Mihomo** 二进制，并在配置中指向其路径。

---

## 配置要点

默认数据与配置大致位于：

| 路径 | 用途 |
|------|------|
| `/etc/3m-ui/config.yaml` | 面板配置 |
| `/var/lib/3m-ui/3m-ui.db` | SQLite |
| `/var/lib/3m-ui/listener-certs/` | 节点自签证书（**请与数据库一并备份**） |
| `/var/lib/3m-ui/mihomo/` | Mihomo 工作目录与 `config.yaml` |
| `/var/lib/3m-ui/backups/` | `3m-ui backup` 与更新前生成的快照 |

常用环境变量：

| 变量 | 说明 |
|------|------|
| `THREE_M_UI_CONFIG` | 配置文件路径，默认 `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | 数据目录，默认 `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | 面板路径前缀，覆盖 `server.web_path` |
| `PANEL_PORT` / `THREE_M_UI_PORT` | 覆盖面板端口（安装时作为初始端口） |
| `THREE_M_UI_CHANNEL` | 安装/更新通道：`stable`（默认）或 `pre` |
| `THREE_M_UI_REPO` | 发布源 `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | 设为 `1` 时要求校验发布来源 |
| `THREE_M_UI_MIHOMO_BINARY` | 指定外部 Mihomo 内核路径 |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | 面板内存上限与 GC 比例（低内存机器自动收紧） |

JWT / 凭据密钥由首次初始化随机生成（各 32 字节十六进制）；如自行填写，请使用独立随机值（≥ 32 字节），不要使用文档示例。更换凭据密钥后，已加密保存的远端集群 Token 需要重新登录。

首次初始化会生成 32 位十六进制的 `server.web_path`，省略前缀访问根路径返回 404；可在配置中修改或设为空字符串以恢复根路径。面板端口可用 `3m-ui config port <端口>` 修改；启用面板 HTTPS 后，实际监听端口由面板 SSL 设置控制，应在面板「系统设置 → SSL」中调整。新建节点默认随机填写 10000～60000 的监听端口（轻量抽样并避开已加载节点端口；支持倒序范围），可手动修改或点击「随机端口」。

---

## 架构示意

```text
  Browser (Ant Design + Lucide)
        │  REST + HttpOnly Cookie / Bearer JWT
        ▼
  Gin API  ── Telegram Bot
        │
   Service layer (users / listeners / sub / cluster / traffic / …)
        │
   SQLite · certstore · visual config
        │
        ▼
     Mihomo (-t 校验 → 应用 / 回滚)
```

---

## 备份建议

`3m-ui backup`（以及每次更新前）会生成 `3m-ui-snapshot-v1` 格式的快照，覆盖配置、加密密钥、SQLite/WAL、证书、应用数据、程序文件与服务定义，保存在数据目录的 `backups/` 下。也可手动至少备份：

1. `3m-ui.db`
2. `listener-certs/`
3. 面板 `config.yaml` 与 Mihomo 配置目录

若现有数据库丢失、损坏或 SSL 设置无法读取，可在原安装路径运行 `sudo 3m-ui restore /绝对路径/快照.tar.gz --offline`。请只使用自己保存的可信完整快照。离线模式先在隔离目录检查快照及其数据库，不查询旧库。确认后脚本停服、另存现有文件，再执行替换和健康检查。离线模式要求当前安装具有支持该选项的管理脚本和面板程序。两种恢复模式都会检查快照，快照中的外部路径和绝对符号链接不受支持。

Web 导出的 ZIP 包含数据库和可选的 Mihomo 配置。跨机器恢复还需要原面板配置中的凭据密钥和节点证书，建议使用上面的完整快照。Web 恢复返回 HTTP 202 表示已校验并排队，切换在面板重启时进行。若没有进程管理器，请手动重启。切换前会生成 `backups/pre-restore-*.zip`，切换失败或中断时会回滚。重新登录后可通过 `GET /api/v1/system/backup/restore-status`（加上面板前缀）或数据库旁的 `3m-ui.db.restore-status.json` 核对恢复编号、结果和备份文件名。

仅更新二进制时，证书会尽量从磁盘 hydrate；若目录丢失会重新自签，客户端需重新拉取订阅。

---

## 致谢

特别感谢以下开源项目和社区：

- [Mihomo](https://github.com/MetaCubeX/mihomo) — 核心代理引擎及 Listener 配置模型
- [acme.sh](https://github.com/acmesh-official/acme.sh) — SSH 菜单的证书申请/部署/续期
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — Listener 配置示例与协议参考
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — 面板交互与运维思路参考
- [Gin](https://github.com/gin-gonic/gin) — 后端 HTTP 框架
- [GORM](https://github.com/go-gorm/gorm) — 数据库 ORM
- [React](https://github.com/facebook/react) — 前端基础
- [Ant Design](https://github.com/ant-design/ant-design) — UI 组件
- [Lucide](https://github.com/lucide-icons/lucide) — 图标（`lucide-react`，经 `frontend/src/icons.tsx` 适配）
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — Mihomo 分流配置与精简规则思路参考
- [echs-top/proxy](https://github.com/echs-top/proxy) — Mihomo 规则与策略组方案参考
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — 规则集与 mihomo 分流模板参考
- [Zustand](https://github.com/pmndrs/zustand) — 前端状态管理
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go、Node.js 以及整个开源社区

贡献者：[Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## 许可证

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](./LICENSE)

本项目自 commit `226c460` 之后采用 **GNU General Public License v3.0**。此前的提交与已发布版本仍受 **Eclipse Public License 2.0（EPL-2.0）** 约束，该授权不可撤回。

[GNU General Public License v3.0](./LICENSE)

第三方组件见 [THIRD-PARTY-NOTICES.md](./THIRD-PARTY-NOTICES.md)。

---

---

## English & other languages

Full translations (18 languages): see the language links at the top, or open [README.en.md](./docs/readme/README.en.md).
