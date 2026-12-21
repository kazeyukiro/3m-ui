# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · **English** · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · [日本語](./README.ja.md) · [한국어](./README.ko.md) · [Español](./README.es.md) · [Français](./README.fr.md) · [Deutsch](./README.de.md) · [Русский](./README.ru.md) · [Português (Brasil)](./README.pt-BR.md) · [Tiếng Việt](./README.vi.md) · [Bahasa Indonesia](./README.id.md) · [ไทย](./README.th.md) · [Türkçe](./README.tr.md) · [العربية](./README.ar.md) · [हिन्दी](./README.hi.md) · [Polski](./README.pl.md) · [Українська](./README.uk.md)

**Mihomo server-side web management panel**

> **Stable first:** installation and updates use formal releases only by default. Pre-releases require an explicit choice. Full install bundles and Docker images ship a pinned Mihomo core — see [Installation, Upgrade and Recovery](https://3m-ui.top/en/guide/install).

3m-ui is a self-hosted web panel for managing [Mihomo](https://github.com/MetaCubeX/mihomo) listeners, users, subscriptions and runtime status on Linux. The panel, its frontend assets and the SQLite driver are compiled into a single Go binary, so no external database service is required.

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> Documentation: [https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · Website: [https://3m-ui.top/](https://3m-ui.top/)

---

## Features

| Area | Capabilities |
|------|--------------|
| **Nodes** | Protocol-registry-driven listeners: VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC (v4 / v5) / AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS and more; REALITY (with target scanning), self-signed TLS, mTLS client certificates, one-click batch certificates, **traffic multiplier**, transport-field exclusivity validation |
| **Users & traffic** | **One-click create** (random username/password/UUID, optionally bind all nodes), node binding, traffic quota, **per-node metering** (billed = actual × node multiplier), expiry, IP/subscription pull limits, start counting on first use, periodic renewal/reset, group tags, external subscription merge, batch actions, subscription tokens; **traffic-history charts**, live upload/download rates, per-user or global history cleanup, configurable retention days |
| **Subscriptions** | UA auto-detection for Clash/Mihomo YAML, v2ray Base64 (`?target=v2ray` is always Base64), sing-box JSON (including Naive outbounds); optional `?target=`; HTML subscription page (with a traffic-trend card); TUIC/HY2 share links carrying SNI/`allow_insecure` and other client parameters |
| **Config** | Generate → validate → apply, kept separate; rolls back to the previous `config.yaml` on failure |
| **Telegram** | Alerts and management commands (requires Token + Chat ID) |
| **Cluster** | Register remote panels, health checks, sync node mirrors, merge subscriptions; **select local nodes by name and push them** to remotes (created disabled by default, name/port editable); remote API tokens are stored encrypted with the credential key |
| **Security** | Web sessions use `HttpOnly`, `SameSite=Lax` cookies (`Secure` over HTTPS), with a custom request header checked on writes to prevent CSRF; API clients may use Bearer JWT; forced password change on first login, TOTP two-factor (rotates the session when enabled/disabled), optional **GitHub OAuth**, random `web_path` prefix, credential encryption, CORS |
| **Operations** | Core start/stop/update, Geo, panel SSL/ACME (including DNS-01 wildcards), snapshot backup and restore, SSH management menu, BBR, firewall opening, one-click **Cloudflare WARP** registration (WireGuard/MASQUE YAML) |

### Documentation

- [Quick start (beginners)](https://3m-ui.top/en/guide/quick-start)
- [Installation, upgrade and recovery](https://3m-ui.top/en/guide/install)
- [Traffic history and live rates](https://3m-ui.top/en/guide/traffic-history)
- [Users & traffic](https://3m-ui.top/en/guide/users-traffic) · [User limits: IP · subscription pulls](https://3m-ui.top/en/guide/users-limits) · [Per-node traffic and multiplier](https://3m-ui.top/en/guide/node-traffic)
- [Panel SSL / ACME (HTTP-01, DNS-01 wildcard)](https://3m-ui.top/en/guide/ssl-cert) · [Batch node certificates](https://3m-ui.top/en/guide/batch-certificate)
- [Subscription formats and target](https://3m-ui.top/en/guide/subscription-formats) · [Cluster / push](https://3m-ui.top/en/guide/cluster) · [Routing (client subscription + server egress)](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [SSH management menu](https://3m-ui.top/en/guide/ssh-menu) · [Backup and restore](https://3m-ui.top/en/guide/backup-restore) · [Security](https://3m-ui.top/en/guide/security)

Frontend: **React + Ant Design + Lucide Icons** (`frontend/`), embedded into a single Go binary after building.

Release artifacts: **purely statically linked** (`CGO_ENABLED=0` + modernc SQLite), no system `libsqlite3` required, compatible with glibc / musl.

Full install bundles / Docker: `linux/amd64` · `arm64`. The advanced standalone panel binary additionally supports `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x`, which require you to prepare a compatible kernel yourself.

## Quick start

Five steps are enough for a first run; the full walkthrough is in the [Quick start guide](https://3m-ui.top/en/guide/quick-start).

1. **Install**: SSH into the Linux server (amd64 / arm64, root) and run the one-click install command below.
2. **Open the panel**: the installer prints `Panel URL`, `Initial administrator` and `Initial password`. Open `Panel URL` in a browser; the address carries a random path prefix and the bare root returns 404, which is expected. Run `sudo 3m-ui` and choose **Access info** from the menu if you lose it.
3. **Sign in and change the password**: sign in as `admin` with the initial password and set a new password when prompted.
4. **Create a node in one click**: in the one-click node card at the top of the dashboard, choose a type (VLESS + REALITY is recommended and needs no domain or certificate), leave the name empty if you like, then click **Create and get link**. The panel creates the inbound, a dedicated user and subscription links automatically.
5. **Import into a client**: in the result dialog pick your client (Mihomo / Clash, sing-box, v2rayN / v2rayNG, …), copy the subscription link or scan the QR code, then select the node and test the connection.

### Use an AI assistant (optional)

If you have an AI assistant such as ChatGPT, Claude or Cursor, paste the [AI install prompt](https://3m-ui.top/en/guide/ai-install-prompt) into it: it runs the read-only checks first, waits for your confirmation before running the official installer, and walks you through creating a node and importing it into a client.

> If the page will not open or the client cannot connect, make sure your cloud security group and system firewall allow the panel port (TCP `8080` by default) and the node's actual port (one-click creation allocates a free port in `10000–60000`; allow TCP/UDP as the protocol requires). Once signed in, configure HTTPS for the panel under system settings.

---

## Quick install

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Full installation supports Linux amd64 / arm64 and installs the panel, a pinned Mihomo core and the system service automatically. First-time configuration and the admin password are generated by the program; existing configuration values are preserved. Other architectures can use `--no-mihomo` with a self-prepared core — see [installation notes](https://3m-ui.top/en/guide/install). The URL printed at the end carries a random `web_path` prefix generated on first install (requesting the bare root returns 404); choose **Access info** in the `3m-ui` menu to see it again.

Main output after installation:

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <random, shown once; must be changed at first login>
```

### Management commands

`3m-ui` is the single management entry point. With no arguments it opens the interactive SSH menu; with arguments it runs the matching subcommand:

| Command | Description |
|---------|-------------|
| `3m-ui` | Open the interactive SSH menu (services, updates, backup, SSL/ACME, BBR, Geo, firewall, language, …) |
| `3m-ui status` / `version` | Show service status and boot autostart / version, build info, update channel and bundled Mihomo |
| `3m-ui start` / `restart` / `stop` | Start, restart or stop the panel service |
| `3m-ui enable` / `disable` | Enable or disable the service at boot |
| `3m-ui logs [-f]` | Show recent logs, or follow them with `-f` |
| `3m-ui update [version\|pre]` / `channel [stable\|pre] [--update]` | Update, or view/switch the update channel and optionally update immediately |
| `3m-ui backup` / `restore <snapshot.tar.gz>` | Stop the service and create a full snapshot, then resume it / restore installation and data from a snapshot |
| `3m-ui reset-admin` | Generate a new random admin password; existing sessions become invalid |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | SSH rescue when the panel is unreachable, resetting listen/SSL and related settings |
| `3m-ui healthcheck` / `config show` | Probe the configured HTTP/HTTPS panel / print current `config.yaml` |
| `3m-ui config port <port>` | Change the panel port and restart (with panel SSL enabled, real listeners follow SSL settings) |
| `3m-ui lang [zh\|en\|auto]` | Set the SSH menu language |
| `3m-ui uninstall [--purge]` / `help` | Uninstall (`--purge` also deletes config and data) / show command help |

Update and uninstall:

```bash
# Recommended (once installed)
sudo 3m-ui update
# Pin a version: sudo 3m-ui update v1.0.6
# Pre-release: sudo 3m-ui update pre
# When migrating from an older install script, re-run the latest install command above first — configuration and accounts are preserved.

sudo 3m-ui uninstall
```

### Install with an AI prompt

Copy the prompt into ChatGPT / Claude / Cursor or a similar assistant, and tell it your system (e.g. Ubuntu 22.04) and whether you already have root SSH. The assistant should only help run the official script and must not rewrite it into commands from unknown sources. See the [AI install prompt doc](../ai-install-prompt.md) for the full prompt and usage notes.

Alternatively load the plain-text prompt straight into your clipboard with `curl` and paste it:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

The prompt only guides the assistant to the official one-liner below; every download verifies `SHA256SUMS`:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

For the optional test / pre-release channel (not the default), see the [AI install prompt doc](../ai-install-prompt.md).

---

## Docker install

On a Linux VPS, download `docker-compose.yml` from the release and run in the same directory:

```bash
docker compose up -d
docker compose logs 3m-ui
```

The image is `ghcr.io/kazeyukiro/3m-ui:latest`, containing the panel and a pinned Mihomo core; `latest` tracks stable releases only. Configuration, random secrets and the admin account are initialized automatically, and the first password is printed once on first start. Host networking is used by default — open the TCP/UDP ports actually used after adding nodes. A `docker-compose.bridge.yml` is also provided (maps only `127.0.0.1:8080`; bring your own TLS reverse proxy and node port mappings), along with version pinning, certificate configuration and restore notes — see the [install docs](https://3m-ui.top/en/guide/install).

---

## Build from source

Requires Node.js ≥ 22.23.4 and Go 1.26. Manual build:

```bash
# Frontend
cd frontend && npm install && npm run build

# Embed and compile the backend (amd64 example)
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

`Makefile` targets are also available: `make build` (builds frontend assets, then the host target), `make build-linux` (pure static builds for all official Linux architectures), and `make release` (also bundles install/update scripts).

A compatible **Mihomo** binary must be installed on the machine and pointed to in the configuration.

---

## Configuration notes

Default data and configuration paths:

| Path | Purpose |
|------|---------|
| `/etc/3m-ui/config.yaml` | Panel configuration |
| `/var/lib/3m-ui/3m-ui.db` | SQLite database |
| `/var/lib/3m-ui/listener-certs/` | Node self-signed certificates (**back these up together with the database**) |
| `/var/lib/3m-ui/mihomo/` | Mihomo working directory and `config.yaml` |
| `/var/lib/3m-ui/backups/` | Snapshots from `3m-ui backup` and pre-update snapshots |

Common environment variables:

| Variable | Description |
|----------|-------------|
| `THREE_M_UI_CONFIG` | Config file path, default `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | Data directory, default `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | Panel path prefix, overrides `server.web_path` |
| `PANEL_PORT` / `THREE_M_UI_PORT` | Override the panel port (used as the initial port at install time) |
| `THREE_M_UI_CHANNEL` | Install/update channel: `stable` (default) or `pre` |
| `THREE_M_UI_REPO` | Release source `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | Set to `1` to require release provenance verification |
| `THREE_M_UI_MIHOMO_BINARY` | Explicit external Mihomo core path |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | Panel memory cap and GC ratio (auto-tuned on low-RAM hosts) |

JWT and credential secrets are generated randomly at first initialization (32-byte hex each); when setting your own, use independent random values (≥ 32 bytes) rather than documentation examples. After changing the credential key, saved encrypted remote cluster tokens must be logged in again.

The first initialization generates a 32-character hex `server.web_path`; requesting the bare root returns 404. Change it in the config or set it to an empty string to restore the root path. Use `3m-ui config port <port>` to change the panel port; once panel HTTPS is enabled, the actual listeners are controlled by panel SSL settings and should be adjusted under Settings → SSL in the panel. New nodes get a random listening port in the 10000–60000 range (sampling that avoids ports of already loaded nodes); edit it manually or use the "random port" button.

### Naive inbound and subscriptions

Naive is a Chromium/Cronet-based HTTP/QUIC tunnel protocol. The panel supports creating Naive listeners, exporting Mihomo / sing-box subscriptions for clients, and migrating Naive inbounds from s-ui / sing-box backups.

| Item | Detail |
|------|--------|
| **Core requirement** | A Naive listener requires a core build with Naive support; the default stable Mihomo `v1.19.35` distributed with the project **does not** include Naive. Use a Naive-capable build (e.g. MetaCubeX/mihomo `Prerelease-Alpha`) and point to it with `THREE_M_UI_MIHOMO_BINARY` |
| **Transport & TLS** | `network: ["tcp"]` provides HTTPS (HTTP/2, HTTP/1.1); `["udp"]` provides QUIC (HTTP/3) and requires a certificate and private key; a tcp-only listener may omit both for plaintext HTTP/1.1 on trusted networks |
| **Self-signed certs** | Panel-generated self-signed certificates are valid for **365 days**. Chromium-based clients (Mihomo / sing-box Naive uses Cronet) reject certificates valid for more than 398 days with `cert validity too long`, so multi-year self-signed certs are not used |
| **sing-box subscriptions** | Naive nodes are exported as native sing-box `naive` outbounds (`username`/`password`, `quic`, `quic_congestion_control`, and a restricted TLS object with `server_name`/`certificate` only); clients need a sing-box build with `with_naive_outbound`. sing-box requires TLS for Naive outbounds, so Mihomo plaintext HTTP-mode nodes cannot be represented and are skipped in sing-box subscriptions |
| **Migration** | Migrating from s-ui / sing-box backups preserves the native `naive` type (no longer downgraded to `http`) and maps `network` / `quic_congestion_control`; source certificates are stored as file paths and are not imported — the panel self-signs on enable when QUIC is used |

> Firewall rules must match the configured `network`: open TCP for `tcp` and UDP for `udp` (QUIC).

---

## Architecture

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
     Mihomo (-t validate → apply / roll back)
```

---

## Backup recommendations

`3m-ui backup` (and every update) creates a `3m-ui-snapshot-v1` snapshot covering configuration, encryption keys, SQLite/WAL, certificates, app data, program files and the service definition, stored under `backups/` in the data directory. Manual backups should include at least:

1. `3m-ui.db`
2. `listener-certs/`
3. The panel `config.yaml` and the Mihomo configuration directory

When only the binary is updated, certificates are hydrated from disk whenever possible; if the directory is lost they are re-self-signed and clients need to re-pull the subscription.

---

## Acknowledgements

Special thanks to these open-source projects and communities:

- [Mihomo](https://github.com/MetaCubeX/mihomo) — core proxy engine and listener configuration model
- [acme.sh](https://github.com/acmesh-official/acme.sh) — certificate issuance/deployment/renewal in the SSH menu
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — listener configuration examples and protocol reference
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — reference for panel interaction and operations ideas
- [Gin](https://github.com/gin-gonic/gin) — backend HTTP framework
- [GORM](https://github.com/go-gorm/gorm) — database ORM
- [React](https://github.com/facebook/react) — frontend foundation
- [Ant Design](https://github.com/ant-design/ant-design) — UI components
- [Lucide](https://github.com/lucide-icons/lucide) — icons (`lucide-react`, adapted via `frontend/src/icons.tsx`)
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — reference for Mihomo routing config and lite rule ideas
- [echs-top/proxy](https://github.com/echs-top/proxy) — reference for Mihomo rules and proxy-group schemes
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — reference for rule sets and mihomo routing templates
- [Zustand](https://github.com/pmndrs/zustand) — frontend state management
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go, Node.js and the entire open-source community

Contributors: [Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## License

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

From commit `226c460` onward, this project is licensed under the **GNU General Public License v3.0**. Earlier commits and already published releases remain under the **Eclipse Public License 2.0 (EPL-2.0)**, which cannot be revoked.

[GNU General Public License v3.0](../../LICENSE)

Third-party components: [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md).

---

## Languages

Full translations (18 languages): see the language links at the top of this page, or open the main [README](../../README.md).
