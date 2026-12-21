# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · **繁體中文** · [日本語](./README.ja.md) · [한국어](./README.ko.md) · [Español](./README.es.md) · [Français](./README.fr.md) · [Deutsch](./README.de.md) · [Русский](./README.ru.md) · [Português (Brasil)](./README.pt-BR.md) · [Tiếng Việt](./README.vi.md) · [Bahasa Indonesia](./README.id.md) · [ไทย](./README.th.md) · [Türkçe](./README.tr.md) · [العربية](./README.ar.md) · [हिन्दी](./README.hi.md) · [Polski](./README.pl.md) · [Українська](./README.uk.md)

**Mihomo 服務端 Web 管理面板**

> **穩定版優先：** 預設安裝與更新只使用正式 Release。預發布需要主動選擇。完整安裝包及 Docker 映像包含固定版本的 Mihomo；詳見 [安裝、升級與還原](https://3m-ui.top/guide/install)。

3m-ui 是自託管的 Web 面板，用於在 Linux 上管理 [Mihomo](https://github.com/MetaCubeX/mihomo) 的 Listener、使用者、訂閱與執行狀態。面板、前端資源與 SQLite 驅動編譯為單一 Go 二進位，不依賴外部資料庫服務。

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> 文件：[https://3m-ui.top/docs/](https://3m-ui.top/docs/) · 官網：[https://3m-ui.top/](https://3m-ui.top/)

---

## 特性

| 類別 | 能力 |
|------|------|
| **節點** | 協定註冊表驅動的 Listener：VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC（v4 / v5）/ AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS 等；Reality（含目標探測）、TLS 自簽、mTLS 用戶端憑證、一鍵批次憑證、**流量倍率**、傳輸層欄位互斥校驗 |
| **使用者與流量** | **一鍵建立**（隨機使用者名稱/密碼/UUID，可選綁定全部節點）、綁定節點、流量限額、**按節點分別計量**（計費 = 實際 × 節點倍率）、到期、IP/訂閱拉取限制、首次使用起算、週期續期/重置、群組標籤、外部訂閱合併、批次操作、訂閱 Token；**流量歷史趨勢圖**、上傳/下載即時速率、按使用者或全域清理歷史、可設定保留天數 |
| **訂閱** | UA 自動識別 Clash/Mihomo YAML、v2ray Base64（`?target=v2ray` 始終 Base64）、sing-box JSON；可選 `?target=`；HTML 訂閱頁（含流量趨勢卡片）；TUIC/HY2 分享鏈含 SNI/`allow_insecure` 等用戶端參數 |
| **設定** | 產生 → 校驗 → 套用 分離；失敗時回滾上一份 `config.yaml` |
| **Telegram** | 告警與管理命令（需 Token + Chat ID） |
| **多機** | 登記遠端面板、健康檢查、同步節點鏡像、合併訂閱；**按名稱選擇本機節點推送**到遠端（預設停用，可改名/連接埠）；遠端 API Token 經憑證金鑰加密儲存 |
| **安全** | Web 工作階段使用 `HttpOnly`、`SameSite=Lax` Cookie（HTTPS 下帶 `Secure`），寫入請求校驗自訂請求標頭以防 CSRF；API 用戶端可用 Bearer JWT；首次登入改密、TOTP 兩步驟驗證（啟用/停用時輪換工作階段）、可選 **GitHub OAuth**、隨機 `web_path` 前綴、憑證加密、CORS |
| **維運** | 核心啟停/更新、Geo、面板 SSL/ACME（含 DNS-01 通用憑證）、快照備份與還原、SSH 管理選單、BBR、防火牆放行、**Cloudflare WARP** 一鍵註冊（WireGuard/MASQUE YAML） |

### 文件入口

- [快速開始（新手）](https://3m-ui.top/guide/quick-start)
- [安裝、升級與還原](https://3m-ui.top/guide/install)
- [流量歷史與即時速率](https://3m-ui.top/guide/traffic-history)
- [使用者與流量](https://3m-ui.top/guide/users-traffic) · [使用者限制：IP · 訂閱拉取](https://3m-ui.top/guide/users-limits) · [按節點流量與倍率](https://3m-ui.top/guide/node-traffic)
- [面板 SSL / ACME（HTTP-01、DNS-01 通用憑證）](https://3m-ui.top/guide/ssl-cert) · [批次套用節點憑證](https://3m-ui.top/guide/batch-certificate)
- [訂閱格式與 target](https://3m-ui.top/guide/subscription-formats) · [多機節點 / 推送](https://3m-ui.top/guide/cluster) · [路由（用戶端訂閱 + 服務端出站）](https://3m-ui.top/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/guide/warp) · [SSH 管理選單](https://3m-ui.top/guide/ssh-menu) · [備份與還原](https://3m-ui.top/guide/backup-restore) · [安全](https://3m-ui.top/guide/security)

前端：**React + Ant Design + Lucide Icons**（`frontend/`），建置後嵌入單一 Go 二進位。

發佈產物：**純靜態連結**（`CGO_ENABLED=0` + modernc SQLite），無需系統 `libsqlite3`，相容 glibc / musl。

完整安裝包 / Docker：`linux/amd64` · `arm64`。進階獨立面板二進位另支援 `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x`，需要自行準備相容核心。

## 快速開始

第一次使用只需五步，完整說明見 [快速開始文件](https://3m-ui.top/guide/quick-start)。

1. **安裝**：SSH 登入 Linux 伺服器（amd64 / arm64，root 權限），執行下文的一鍵安裝指令。
2. **開啟面板**：安裝結束會印出 `Panel URL`、`Initial administrator` 和 `Initial password`。複製 `Panel URL` 到瀏覽器開啟；位址帶隨機路徑前綴，直接存取根路徑回傳 404 屬正常現象，忘記時執行 `sudo 3m-ui` 開啟選單，選擇「访问信息」查看。
3. **登入並改密**：使用使用者名稱 `admin` 與初始密碼登入，依提示設定新密碼。
4. **一鍵建立節點**：儀表板頂部的「一鍵建立節點」卡片中，選擇節點類型（預設推薦 VLESS + REALITY，無需網域與憑證），名稱可以留空，點擊「建立並取得連結」。面板會自動建立入站、專屬使用者與訂閱連結。
5. **匯入用戶端**：在結果視窗選擇正在使用的用戶端（Mihomo / Clash、sing-box、v2rayN / v2rayNG 等），複製訂閱連結或掃描 QR Code，匯入後選取節點並測試連線。

### 使用 AI 助手（選填）

如果你有 ChatGPT、Claude、Cursor 等 AI 助手，可以把[這份 AI 提示詞](https://3m-ui.top/guide/ai-install-prompt)整段貼給 AI：它會先做唯讀檢查，等你確認後再執行官方指令碼，並帶你完成建立節點和匯入用戶端。

> 如果頁面打不開或用戶端連不上，請先檢查雲端服務商安全群組與系統防火牆是否放行面板連接埠（預設 TCP `8080`）以及節點實際連接埠（一鍵建立會在 `10000–60000` 中分配空閒連接埠，依協定需要放行 TCP/UDP）。登入後建議在「系統設定」中為面板設定 HTTPS。

---

## 快速安裝

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

完整安裝支援 Linux amd64 / arm64，自動安裝面板、固定版本的 Mihomo 與系統服務。首次設定與管理員密碼由程式統一產生；設定已存在時保持原值。其他架構可使用 `--no-mihomo` 搭配自行準備的核心，見 [詳細安裝說明](https://3m-ui.top/guide/install)。安裝結束時列印的位址帶有首次安裝隨機產生的 `web_path` 前綴（直接存取根路徑會回傳 404）；忘記時可在 `3m-ui` 選單的「访问信息」中查看。

安裝完成後主要輸出：

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <隨機產生，僅顯示一次；首次登入必須修改>
```

### 管理命令

`3m-ui` 是統一的管理入口。不帶參數時進入互動式 SSH 選單，帶參數時執行對應子命令：

| 命令 | 說明 |
|------|------|
| `3m-ui` | 進入互動式 SSH 管理選單（服務、更新、備份、SSL/ACME、BBR、Geo、防火牆、語言等） |
| `3m-ui status` | 查看服務狀態、開機自啟與版本 |
| `3m-ui start` / `restart` / `stop` | 啟動、重啟、停止面板服務 |
| `3m-ui enable` / `disable` | 開啟或關閉服務開機自啟 |
| `3m-ui logs [-f]` | 查看最近日誌，`-f` 持續跟隨 |
| `3m-ui version` | 顯示版本、建置資訊、更新通道與內建 Mihomo 版本 |
| `3m-ui update [版本\|pre]` | 更新到最新穩定版、指定版本或預發布 |
| `3m-ui channel [stable\|pre] [--update]` | 查看或切換更新通道，可同時立即更新 |
| `3m-ui backup` | 停止服務後產生完整快照（設定、資料、憑證、程式與服務定義），隨後恢復服務 |
| `3m-ui restore <snapshot.tar.gz>` | 用快照還原安裝與資料 |
| `3m-ui reset-admin` | 產生新的隨機管理員密碼，舊工作階段隨即失效 |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | 面板無法存取時的 SSH 救援，重置監聽/SSL 等設定 |
| `3m-ui healthcheck` | 探測目前設定的 HTTP/HTTPS 面板 |
| `3m-ui config show` | 顯示目前的 `config.yaml` |
| `3m-ui config port <連接埠>` | 修改面板連接埠並重啟（啟用面板 SSL 後實際監聽由 SSL 設定控制） |
| `3m-ui lang [zh\|en\|auto]` | 設定 SSH 選單語言 |
| `3m-ui uninstall [--purge]` | 解除安裝；`--purge` 同時刪除設定與資料 |
| `3m-ui help` | 顯示命令說明 |

更新與解除安裝：

```bash
# 推薦（已安裝後）
sudo 3m-ui update
# 指定版本：sudo 3m-ui update v1.0.6
# 預發布：sudo 3m-ui update pre
# 從舊安裝指令碼遷移時，先重新執行上面的最新安裝命令，設定和帳號會保留。

sudo 3m-ui uninstall
```

### AI 提示詞安裝

把提示詞複製到 ChatGPT / Claude / Cursor 等助手，並說明你的系統（如 Ubuntu 22.04）與是否已有 root SSH。助手應只協助執行官方指令碼，不要改寫成不明來源命令。完整提示詞及使用說明見 [AI 提示詞安裝文件](../ai-install-prompt.md)。

無需手動複製大段文字，用 `curl` 直接把純文字提示詞載入剪貼簿再貼上：

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.zh.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.zh.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.zh.txt | wl-copy       # Linux Wayland
```

提示詞只引導使用下方官方一鍵指令碼，所有下載均校驗 `SHA256SUMS`：

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

測試 / 預發布通道（可選，非預設）見 [AI 提示詞安裝文件](../ai-install-prompt.md)。

---

## Docker 安裝

Linux VPS 下載發佈版本中的 `docker-compose.yml`，在同一目錄執行：

```bash
docker compose up -d
docker compose logs 3m-ui
```

映像為 `ghcr.io/kazeyukiro/3m-ui:latest`，包含面板及固定版本的 Mihomo；`latest` 只跟隨穩定版。設定、隨機金鑰與管理員會自動初始化，首次密碼只在首次啟動輸出一次。預設 host 網路，新增節點後放行實際使用的 TCP/UDP 連接埠。另提供 `docker-compose.bridge.yml`（僅對應 `127.0.0.1:8080`，需自備 TLS 反向代理與節點連接埠對應），以及版本固定、憑證設定與持久化還原說明，見 [安裝文件](https://3m-ui.top/guide/install)。

---

## 從原始碼建置

需要 Node.js ≥ 22.23.4、Go 1.26。手動建置：

```bash
# 前端
cd frontend && npm install && npm run build

# 嵌入並編譯後端（範例 amd64）
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

也可以使用 `Makefile`：`make build`（先產生前端資源，再按主機建置）、`make build-linux`（純靜態編譯全部官方 Linux 架構）、`make release`（附帶安裝與更新指令碼）。

執行時需要本機已安裝相容的 **Mihomo** 二進位，並在設定中指向其路徑。

---

## 設定重點

預設資料與設定大致位於：

| 路徑 | 用途 |
|------|------|
| `/etc/3m-ui/config.yaml` | 面板設定 |
| `/var/lib/3m-ui/3m-ui.db` | SQLite |
| `/var/lib/3m-ui/listener-certs/` | 節點自簽憑證（**請與資料庫一併備份**） |
| `/var/lib/3m-ui/mihomo/` | Mihomo 工作目錄與 `config.yaml` |
| `/var/lib/3m-ui/backups/` | `3m-ui backup` 與更新前產生的快照 |

常用環境變數：

| 變數 | 說明 |
|------|------|
| `THREE_M_UI_CONFIG` | 設定檔路徑，預設 `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | 資料目錄，預設 `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | 面板路徑前綴，覆蓋 `server.web_path` |
| `PANEL_PORT` / `THREE_M_UI_PORT` | 覆蓋面板連接埠（安裝時作為初始連接埠） |
| `THREE_M_UI_CHANNEL` | 安裝/更新通道：`stable`（預設）或 `pre` |
| `THREE_M_UI_REPO` | 發佈來源 `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | 設為 `1` 時要求校驗發佈來源 |
| `THREE_M_UI_MIHOMO_BINARY` | 指定外部 Mihomo 核心路徑 |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | 面板記憶體上限與 GC 比例（低記憶體機器自動收緊） |

JWT / 憑證金鑰由首次初始化隨機產生（各 32 位元組十六進位）；如自行填寫，請使用獨立隨機值（≥ 32 位元組），不要使用文件範例。更換憑證金鑰後，已加密儲存的遠端叢集 Token 需要重新登入。

首次初始化會產生 32 位十六進位的 `server.web_path`，省略前綴存取根路徑回傳 404；可在設定中修改或設為空字串以恢復根路徑。面板連接埠可用 `3m-ui config port <連接埠>` 修改；啟用面板 HTTPS 後，實際監聽連接埠由面板 SSL 設定控制，應在面板「系統設定 → SSL」中調整。新建節點預設隨機填寫 10000～60000 的監聽連接埠（輕量抽樣並避開已載入節點連接埠；支援倒序範圍），可手動修改或點擊「隨機連接埠」。

---

## 架構示意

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
     Mihomo (-t 校驗 → 套用 / 回滾)
```

---

## 備份建議

`3m-ui backup`（以及每次更新前）會產生 `3m-ui-snapshot-v1` 格式的快照，涵蓋設定、加密金鑰、SQLite/WAL、憑證、應用程式資料、程式檔案與服務定義，儲存在資料目錄的 `backups/` 下。也可手動至少備份：

1. `3m-ui.db`
2. `listener-certs/`
3. 面板 `config.yaml` 與 Mihomo 設定目錄

僅更新二進位時，憑證會盡量從磁碟 hydrate；若目錄遺失會重新自簽，用戶端需重新拉取訂閱。

---

## 致謝

特別感謝以下開源專案與社群：

- [Mihomo](https://github.com/MetaCubeX/mihomo) — 核心代理引擎及 Listener 設定模型
- [acme.sh](https://github.com/acmesh-official/acme.sh) — SSH 選單的憑證申請/部署/續期
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — Listener 設定範例與協定參考
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — 面板互動與維運思路參考
- [Gin](https://github.com/gin-gonic/gin) — 後端 HTTP 框架
- [GORM](https://github.com/go-gorm/gorm) — 資料庫 ORM
- [React](https://github.com/facebook/react) — 前端基礎
- [Ant Design](https://github.com/ant-design/ant-design) — UI 元件
- [Lucide](https://github.com/lucide-icons/lucide) — 圖示（`lucide-react`，經 `frontend/src/icons.tsx` 適配）
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — Mihomo 分流設定與精簡規則思路參考
- [echs-top/proxy](https://github.com/echs-top/proxy) — Mihomo 規則與策略群組方案參考
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — 規則集與 mihomo 分流範本參考
- [Zustand](https://github.com/pmndrs/zustand) — 前端狀態管理
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go、Node.js 以及整個開源社群

貢獻者：[Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## 授權

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

本專案自 commit `226c460` 之後採用 **GNU General Public License v3.0**。此前的提交與已發佈版本仍受 **Eclipse Public License 2.0（EPL-2.0）** 約束，該授權不可撤回。

[GNU General Public License v3.0](../../LICENSE)

第三方元件見 [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md)。

---

## 多語言版本

完整翻譯（18 種語言）：見頂部語言連結，或開啟主 [README](../../README.md)。
