# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · **日本語** · [한국어](./README.ko.md) · [Español](./README.es.md) · [Français](./README.fr.md) · [Deutsch](./README.de.md) · [Русский](./README.ru.md) · [Português (Brasil)](./README.pt-BR.md) · [Tiếng Việt](./README.vi.md) · [Bahasa Indonesia](./README.id.md) · [ไทย](./README.th.md) · [Türkçe](./README.tr.md) · [العربية](./README.ar.md) · [हिन्दी](./README.hi.md) · [Polski](./README.pl.md) · [Українська](./README.uk.md)

**Mihomo サーバー向け Web 管理パネル**

> **安定版優先：** 既定のインストールと更新は正式 Release のみを使用します。プレリリースは明示的に選択した場合に限られます。完全インストールパッケージおよび Docker イメージには固定バージョンの Mihomo が同梱されます。詳細は [インストール・アップグレード・復元](https://3m-ui.top/en/guide/install) を参照してください。

3m-ui は、Linux 上で [Mihomo](https://github.com/MetaCubeX/mihomo) の Listener、ユーザー、購読、稼働状態を管理するセルフホスト型 Web パネルです。パネル、フロントエンド資産、SQLite ドライバを単一の Go バイナリにコンパイルするため、外部データベースサービスは不要です。

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> ドキュメント：[https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · ウェブサイト：[https://3m-ui.top/](https://3m-ui.top/)

---

## 機能

| 区分 | 内容 |
|------|------|
| **ノード** | プロトコルレジストリ駆動の Listener：VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC（v4 / v5）/ AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS など；Reality（ターゲットスキャン付き）、TLS 自己署名、mTLS クライアント証明書、ワンクリック一括証明書、**トラフィック倍率**、トランスポート層フィールドの排他検証 |
| **ユーザーとトラフィック** | **ワンクリック作成**（ランダムなユーザー名/パスワード/UUID、全ノードへのバインドも選択可）、ノードのバインド、トラフィック上限、**ノードごとの個別計量**（課金 = 実測値 × ノード倍率）、有効期限、IP/購読取得制限、初回利用からの起算、周期的な更新/リセット、グループタグ、外部購読のマージ、一括操作、購読 Token；**トラフィック履歴グラフ**、アップロード/ダウンロードのリアルタイム速度、ユーザー別/全体の履歴削除、保持日数の設定 |
| **購読** | UA による自動判別 — Clash/Mihomo YAML、v2ray Base64（`?target=v2ray` は常に Base64）、sing-box JSON；任意の `?target=`；HTML 購読ページ（トラフィック傾向カード付き）；TUIC/HY2 の共有リンクに SNI/`allow_insecure` などのクライアントパラメータを含める |
| **設定** | 生成 → 検証 → 適用を分離；失敗時は直前の `config.yaml` にロールバック |
| **Telegram** | アラートと管理コマンド（Token + Chat ID が必要） |
| **マルチホスト** | リモートパネルの登録、ヘルスチェック、ノードミラーの同期、購読のマージ；**名前で選択したローカルノードをリモートへプッシュ**（既定は無効、名前やポートは変更可能）；リモート API Token は資格情報キーで暗号化して保存 |
| **セキュリティ** | Web セッションは `HttpOnly`・`SameSite=Lax` Cookie（HTTPS では `Secure`）を使用し、書き込みリクエストはカスタムヘッダーで CSRF を防止；API クライアントは Bearer JWT を利用可能；初回ログイン時のパスワード変更、TOTP 二段階認証（有効化/無効化でセッションをローテーション）、任意の **GitHub OAuth**、ランダムな `web_path` プレフィックス、資格情報の暗号化、CORS |
| **運用** | コアの起動/停止/更新、Geo、パネル SSL/ACME（DNS-01 ワイルドカードを含む）、スナップショットのバックアップと復元、SSH 管理メニュー、BBR、ファイアウォール開放、**Cloudflare WARP** のワンクリック登録（WireGuard/MASQUE YAML） |

### ドキュメント

- [クイックスタート（初心者向け）](https://3m-ui.top/en/guide/quick-start)
- [インストール・アップグレード・復元](https://3m-ui.top/en/guide/install)
- [トラフィック履歴とリアルタイム速度](https://3m-ui.top/en/guide/traffic-history)
- [ユーザーとトラフィック](https://3m-ui.top/en/guide/users-traffic) · [ユーザー制限：IP · 購読取得](https://3m-ui.top/en/guide/users-limits) · [ノードごとのトラフィックと倍率](https://3m-ui.top/en/guide/node-traffic)
- [パネル SSL / ACME（HTTP-01、DNS-01 ワイルドカード）](https://3m-ui.top/en/guide/ssl-cert) · [ノード証明書の一括適用](https://3m-ui.top/en/guide/batch-certificate)
- [購読フォーマットと target](https://3m-ui.top/en/guide/subscription-formats) · [マルチホスト / プッシュ](https://3m-ui.top/en/guide/cluster) · [ルーティング（クライアント購読 + サーバー側アウトバウンド）](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [SSH 管理メニュー](https://3m-ui.top/en/guide/ssh-menu) · [バックアップと復元](https://3m-ui.top/en/guide/backup-restore) · [セキュリティ](https://3m-ui.top/en/guide/security)

フロントエンド：**React + Ant Design + Lucide Icons**（`frontend/`）。ビルド後は単一の Go バイナリに埋め込まれます。

リリース成果物：**完全な静的リンク**（`CGO_ENABLED=0` + modernc SQLite）。システムの `libsqlite3` は不要で、glibc / musl に対応します。

完全インストールパッケージ / Docker：`linux/amd64` · `arm64`。スタンドアロンパネルバイナリはさらに `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x` に対応します（互換カーネルは各自で用意してください）。

## クイックスタート

初めての方は 5 ステップで利用を開始できます。詳しい手順は [クイックスタートガイド](https://3m-ui.top/en/guide/quick-start) を参照してください。

1. **インストール**：Linux サーバー（amd64 / arm64、root 権限）に SSH ログインし、下記のワンクリックインストールコマンドを実行します。
2. **パネルを開く**：インストール完了時に `Panel URL`、`Initial administrator`、`Initial password` が表示されます。`Panel URL` をブラウザーで開いてください。URL にはランダムなパスプレフィックスがあり、ルートパスは 404 を返すのが正常です。忘れた場合は `sudo 3m-ui` を実行し、メニューから **Access info** を選んで確認できます。
3. **ログインしてパスワード変更**：ユーザー名 `admin` と初期パスワードでログインし、画面の指示に従って新しいパスワードを設定します。
4. **ワンクリックでノード作成**：ダッシュボード上部のワンクリックノード作成カードで種類を選びます（おすすめは VLESS + REALITY で、ドメインや証明書は不要です）。名前は空欄でも構いません。**Create and get link** をクリックすると、パネルがインバウンド、専用ユーザー、購読リンクを自動で作成します。
5. **クライアントにインポート**：結果ダイアログで使用するクライアント（Mihomo / Clash、sing-box、v2rayN / v2rayNG など）を選び、購読リンクをコピーするか QR コードを読み取り、ノードを選択して接続をテストします。

### AI アシスタントを使う（任意）

ChatGPT、Claude、Cursor などの AI アシスタントがある場合は、[AI インストールプロンプト](https://3m-ui.top/en/guide/ai-install-prompt)をそのまま貼り付けてください。読み取り専用の確認を行い、承認後に公式スクリプトを実行し、ノード作成とクライアントへのインポートまで案内します。

> ページが開かない、またはクライアントが接続できない場合は、クラウドのセキュリティグループとシステムファイアウォールでパネルのポート（既定は TCP `8080`）とノードの実際のポート（ワンクリック作成では `10000–60000` の空きポートを割り当てます。プロトコルに応じて TCP/UDP を許可）が許可されているか確認してください。ログイン後はシステム設定でパネルの HTTPS を設定することをおすすめします。

---

## クイックインストール

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

完全インストールは Linux amd64 / arm64 に対応し、パネル、固定バージョンの Mihomo、システムサービスを自動的にセットアップします。初期設定と管理者パスワードはプログラムが生成し、既存の設定値は保持されます。その他のアーキテクチャでは `--no-mihomo` と独自のカーネルを使用できます。詳細は [インストール手順](https://3m-ui.top/en/guide/install) を参照してください。インストール完了時に表示される URL には初回インストールでランダム生成された `web_path` プレフィックスが含まれます（ルートパスへ直接アクセスすると 404 になります）。忘れた場合は `3m-ui` メニューの **Access info** で確認できます。

インストール完了後の主な出力：

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <ランダム生成。一度だけ表示され、初回ログイン時に変更が必要>
```

### 管理コマンド

`3m-ui` は統一管理エントリです。引数なしで対話式 SSH メニューを開き、引数を指定すると対応するサブコマンドを実行します：

| コマンド | 説明 |
|---------|------|
| `3m-ui` | 対話式 SSH 管理メニューを開く（サービス、更新、バックアップ、SSL/ACME、BBR、Geo、ファイアウォール、言語など） |
| `3m-ui status` | サービスの状態、自動起動、バージョンを表示 |
| `3m-ui start` / `restart` / `stop` | パネルサービスの起動、再起動、停止 |
| `3m-ui enable` / `disable` | サービスの自動起動を有効化 / 無効化 |
| `3m-ui logs [-f]` | 最近のログを表示（`-f` で追尾） |
| `3m-ui version` | バージョン、ビルド情報、更新チャネル、同梱 Mihomo のバージョンを表示 |
| `3m-ui update [バージョン\|pre]` | 最新安定版、指定バージョン、またはプレリリースへ更新 |
| `3m-ui channel [stable\|pre] [--update]` | 更新チャネルの表示・切替（同時にすぐ更新も可能） |
| `3m-ui backup` | サービスを停止して完全スナップショット（設定、データ、証明書、プログラム、サービス定義）を作成し、再起動 |
| `3m-ui restore <snapshot.tar.gz>` | スナップショットからインストールとデータを復元 |
| `3m-ui reset-admin` | 新しいランダム管理者パスワードを生成（既存セッションは無効化） |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | パネルにアクセスできない場合の SSH レスキュー。listen/SSL などの設定をリセット |
| `3m-ui healthcheck` | 現在の設定で HTTP/HTTPS パネルを確認 |
| `3m-ui config show` | 現在の `config.yaml` を表示 |
| `3m-ui config port <ポート>` | パネルのポートを変更して再起動（パネル SSL 有効時は SSL 設定が実際の listen を制御） |
| `3m-ui lang [zh\|en\|auto]` | SSH メニューの言語を設定 |
| `3m-ui uninstall [--purge]` | アンインストール（`--purge` で設定とデータも削除） |
| `3m-ui help` | コマンドヘルプを表示 |

更新とアンインストール：

```bash
# 推奨（インストール済み）
sudo 3m-ui update
# バージョン指定：sudo 3m-ui update v1.0.6
# プレリリース：sudo 3m-ui update pre
# 旧インストールスクリプトから移行する場合は、先に上記の最新インストールコマンドを再実行してください（設定とアカウントは保持されます）。

sudo 3m-ui uninstall
```

### AI プロンプトによるインストール

プロンプトを ChatGPT / Claude / Cursor などのアシスタントに貼り付け、使用システム（例：Ubuntu 22.04）と root SSH が利用可能かを伝えてください。アシスタントは公式スクリプトの実行のみを補助し、出所不明のコマンドへ書き換えてはなりません。完全なプロンプトと使用説明は [AI プロンプトインストールドキュメント](../ai-install-prompt.md) を参照してください。

長いテキストを手動でコピーせず、`curl` でプレーンテキストのプロンプトを直接クリップボードに読み込んで貼り付けられます：

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

プロンプトは下記の公式ワンライナーのみを使用するよう案内し、すべてのダウンロードで `SHA256SUMS` を検証します：

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

テスト / プレリリースチャネル（任意、既定では無効）は [AI プロンプトインストールドキュメント](../ai-install-prompt.md) を参照してください。

---

## Docker インストール

Linux VPS でリリースに含まれる `docker-compose.yml` をダウンロードし、同じディレクトリで実行します：

```bash
docker compose up -d
docker compose logs 3m-ui
```

イメージは `ghcr.io/kazeyukiro/3m-ui:latest` で、パネルと固定バージョンの Mihomo を含みます。`latest` は安定版のみに追従します。設定、ランダムシークレット、管理者は自動的に初期化され、初期パスワードは初回起動時に一度だけ出力されます。既定は host ネットワークです。ノード追加後、実際に使用する TCP/UDP ポートを開放してください。`docker-compose.bridge.yml`（`127.0.0.1:8080` のみをマップ。TLS リバースプロキシとノードポートのマッピングは自前で用意）、バージョン固定、証明書設定、永続化・復元の説明は [インストールドキュメント](https://3m-ui.top/en/guide/install) にあります。

---

## ソースからビルド

Node.js ≥ 22.23.4、Go 1.26 が必要です。手動ビルド：

```bash
# フロントエンド
cd frontend && npm install && npm run build

# バックエンドに埋め込んでコンパイル（amd64 の例）
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

`Makefile` も利用できます：`make build`（フロントエンド資産を生成してからホスト向けにビルド）、`make build-linux`（公式 Linux アーキテクチャを純静的コンパイル）、`make release`（インストール・更新スクリプトも同梱）。

実行時には互換性のある **Mihomo** バイナリが必要で、設定でそのパスを指定します。

---

## 設定のポイント

既定のデータと設定の場所：

| パス | 用途 |
|------|------|
| `/etc/3m-ui/config.yaml` | パネル設定 |
| `/var/lib/3m-ui/3m-ui.db` | SQLite |
| `/var/lib/3m-ui/listener-certs/` | ノードの自己署名証明書（**データベースと一緒にバックアップしてください**） |
| `/var/lib/3m-ui/mihomo/` | Mihomo 作業ディレクトリと `config.yaml` |
| `/var/lib/3m-ui/backups/` | `3m-ui backup` と更新前のスナップショット |

よく使う環境変数：

| 変数 | 説明 |
|------|------|
| `THREE_M_UI_CONFIG` | 設定ファイルパス（既定 `/etc/3m-ui/config.yaml`） |
| `THREE_M_UI_DATA_DIR` | データディレクトリ（既定 `/var/lib/3m-ui`） |
| `THREE_M_UI_WEB_PATH` | パネルのパスプレフィックス（`server.web_path` を上書き） |
| `PANEL_PORT` / `THREE_M_UI_PORT` | パネルポートの上書き（インストール時は初期ポート） |
| `THREE_M_UI_CHANNEL` | インストール/更新チャネル：`stable`（既定）または `pre` |
| `THREE_M_UI_REPO` | リリース元 `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | `1` でリリース provenance 検証を必須化 |
| `THREE_M_UI_MIHOMO_BINARY` | 外部 Mihomo カーネルのパスを指定 |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | パネルのメモリ上限と GC 比率（低メモリ環境では自動調整） |

JWT / 資格情報キーは初回初期化でランダム生成されます（各 32 バイトの 16 進数）。手動指定する場合は独立したランダム値（≥ 32 バイト）を使用し、ドキュメントの例は使わないでください。資格情報キーを変更すると、暗号化保存されたリモートクラスター Token は再ログインが必要になります。

初回初期化では 32 文字の 16 進数 `server.web_path` が生成され、プレフィックスなしでルートにアクセスすると 404 が返ります。設定で変更するか空文字にするとルートパスに戻せます。パネルのポートは `3m-ui config port <ポート>` で変更できます。パネル HTTPS を有効にすると実際の listen ポートはパネル SSL 設定で制御されるため、パネルの「設定 → SSL」で調整してください。新規ノードの listen ポートは既定で 10000～60000 の範囲からランダムに設定され（既に読み込まれたノードのポートを避けます）、手動変更や「ランダムポート」ボタンで再生成できます。

---

## アーキテクチャ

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
     Mihomo (-t 検証 → 適用 / ロールバック)
```

---

## バックアップの推奨

`3m-ui backup`（および各更新前）は `3m-ui-snapshot-v1` 形式のスナップショットを作成します。設定、暗号化キー、SQLite/WAL、証明書、アプリデータ、プログラムファイル、サービス定義を含み、データディレクトリの `backups/` に保存されます。手動でバックアップする場合は少なくとも次を含めてください：

1. `3m-ui.db`
2. `listener-certs/`
3. パネルの `config.yaml` と Mihomo の設定ディレクトリ

バイナリのみを更新する場合、証明書は可能な限りディスクから hydrate されます。ディレクトリが失われると再自己署名され、クライアントは購読を再取得する必要があります。

---

## 謝辞

以下のオープンソースプロジェクトとコミュニティに特に感謝します：

- [Mihomo](https://github.com/MetaCubeX/mihomo) — コアプロキシエンジンと Listener 設定モデル
- [acme.sh](https://github.com/acmesh-official/acme.sh) — SSH メニューでの証明書申請/配備/更新
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — Listener 設定例とプロトコル参考
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — パネル操作と運用の参考
- [Gin](https://github.com/gin-gonic/gin) — バックエンド HTTP フレームワーク
- [GORM](https://github.com/go-gorm/gorm) — データベース ORM
- [React](https://github.com/facebook/react) — フロントエンド基盤
- [Ant Design](https://github.com/ant-design/ant-design) — UI コンポーネント
- [Lucide](https://github.com/lucide-icons/lucide) — アイコン（`lucide-react`、`frontend/src/icons.tsx` 経由で適用）
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — Mihomo 分流設定と簡素化ルールの参考
- [echs-top/proxy](https://github.com/echs-top/proxy) — Mihomo ルールとプロキシグループ設計の参考
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — ルールセットと mihomo 分流テンプレートの参考
- [Zustand](https://github.com/pmndrs/zustand) — フロントエンド状態管理
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go、Node.js、そしてオープンソースコミュニティ全体

コントリビューター：[Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## ライセンス

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

本プロジェクトは commit `226c460` 以降 **GNU General Public License v3.0** の下で提供されます。それ以前のコミットおよび公開済みリリースは **Eclipse Public License 2.0（EPL-2.0）** の下にあり、このライセンスは撤回できません。

[GNU General Public License v3.0](../../LICENSE)

サードパーティコンポーネント：[THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md)。

---

## 言語

完全な翻訳（18 言語）：このページ上部の言語リンクをご覧いただくか、メインの [README](../../README.md) を開いてください。
