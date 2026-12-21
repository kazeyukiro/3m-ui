# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · [日本語](./README.ja.md) · **한국어** · [Español](./README.es.md) · [Français](./README.fr.md) · [Deutsch](./README.de.md) · [Русский](./README.ru.md) · [Português (Brasil)](./README.pt-BR.md) · [Tiếng Việt](./README.vi.md) · [Bahasa Indonesia](./README.id.md) · [ไทย](./README.th.md) · [Türkçe](./README.tr.md) · [العربية](./README.ar.md) · [हिन्दी](./README.hi.md) · [Polski](./README.pl.md) · [Українська](./README.uk.md)

**Mihomo 서버용 웹 관리 패널**

> **안정 버전 우선:** 기본 설치와 업데이트는 정식 Release만 사용합니다. 사전 릴리스는 직접 선택해야 합니다. 전체 설치 패키지와 Docker 이미지에는 고정 버전의 Mihomo가 포함됩니다. 자세한 내용은 [설치, 업그레이드 및 복구](https://3m-ui.top/en/guide/install)를 참고하세요.

3m-ui는 Linux에서 [Mihomo](https://github.com/MetaCubeX/mihomo)의 Listener, 사용자, 구독 및 실행 상태를 관리하는 자가 호스팅 웹 패널입니다. 패널, 프론트엔드 리소스, SQLite 드라이버가 하나의 Go 바이너리로 컴파일되어 외부 데이터베이스 서비스가 필요 없습니다.

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> 문서: [https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · 웹사이트: [https://3m-ui.top/](https://3m-ui.top/)

---

## 기능

| 구분 | 기능 |
|------|------|
| **노드** | 프로토콜 레지스트리 기반 Listener: VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC(v4 / v5) / AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS 등; Reality(대상 스캔 포함), TLS 자체 서명, mTLS 클라이언트 인증서, 원클릭 일괄 인증서, **트래픽 배율**, 전송 계층 필드 상호 배타 검증 |
| **사용자 및 트래픽** | **원클릭 생성**(임의 사용자 이름/비밀번호/UUID, 모든 노드 바인딩 선택 가능), 노드 바인딩, 트래픽 한도, **노드별 개별 계량**(과금 = 실제 × 노드 배율), 만료, IP/구독 요청 제한, 최초 사용 시점부터 계산, 주기 갱신/초기화, 그룹 태그, 외부 구독 병합, 일괄 작업, 구독 Token; **트래픽 기록 차트**, 실시간 업로드/다운로드 속도, 사용자별/전체 기록 정리, 보존 일수 설정 |
| **구독** | UA 자동 감지 — Clash/Mihomo YAML, v2ray Base64(`?target=v2ray`는 항상 Base64), sing-box JSON; 선택적 `?target=`; HTML 구독 페이지(트래픽 추세 카드 포함); TUIC/HY2 공유 링크에 SNI/`allow_insecure` 등 클라이언트 매개변수 포함 |
| **설정** | 생성 → 검증 → 적용 분리; 실패 시 이전 `config.yaml`로 롤백 |
| **Telegram** | 알림 및 관리 명령(Token + Chat ID 필요) |
| **멀티 호스트** | 원격 패널 등록, 상태 확인, 노드 미러 동기화, 구독 병합; **이름으로 선택한 로컬 노드를 원격으로 푸시**(기본 비활성화, 이름/포트 변경 가능); 원격 API Token은 자격 증명 키로 암호화하여 저장 |
| **보안** | 웹 세션은 `HttpOnly`·`SameSite=Lax` 쿠키(HTTPS에서는 `Secure`)를 사용하며, 쓰기 요청은 사용자 지정 헤더로 CSRF 방지; API 클라이언트는 Bearer JWT 사용 가능; 최초 로그인 시 비밀번호 변경, TOTP 2단계 인증(활성화/비활성화 시 세션 회전), 선택적 **GitHub OAuth**, 임의 `web_path` 접두사, 자격 증명 암호화, CORS |
| **운영** | 코어 시작/중지/업데이트, Geo, 패널 SSL/ACME(DNS-01 와일드카드 포함), 스냅샷 백업 및 복원, SSH 관리 메뉴, BBR, 방화벽 허용, **Cloudflare WARP** 원클릭 등록(WireGuard/MASQUE YAML) |

### 문서

- [빠른 시작(초보자용)](https://3m-ui.top/en/guide/quick-start)
- [설치, 업그레이드 및 복구](https://3m-ui.top/en/guide/install)
- [트래픽 기록 및 실시간 속도](https://3m-ui.top/en/guide/traffic-history)
- [사용자 및 트래픽](https://3m-ui.top/en/guide/users-traffic) · [사용자 제한: IP · 구독 요청](https://3m-ui.top/en/guide/users-limits) · [노드별 트래픽 및 배율](https://3m-ui.top/en/guide/node-traffic)
- [패널 SSL / ACME(HTTP-01, DNS-01 와일드카드)](https://3m-ui.top/en/guide/ssl-cert) · [노드 인증서 일괄 적용](https://3m-ui.top/en/guide/batch-certificate)
- [구독 형식 및 target](https://3m-ui.top/en/guide/subscription-formats) · [멀티 호스트 / 푸시](https://3m-ui.top/en/guide/cluster) · [라우팅(클라이언트 구독 + 서버 아웃바운드)](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [SSH 관리 메뉴](https://3m-ui.top/en/guide/ssh-menu) · [백업 및 복원](https://3m-ui.top/en/guide/backup-restore) · [보안](https://3m-ui.top/en/guide/security)

프론트엔드: **React + Ant Design + Lucide Icons**(`frontend/`). 빌드 후 단일 Go 바이너리에 임베드됩니다.

릴리스 산출물: **완전 정적 링크**(`CGO_ENABLED=0` + modernc SQLite). 시스템 `libsqlite3`가 필요 없으며 glibc / musl과 호환됩니다.

전체 설치 패키지 / Docker: `linux/amd64` · `arm64`. 고급 독립 패널 바이너리는 추가로 `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x`를 지원하며, 호환 커널을 직접 준비해야 합니다.

## 빠른 시작

처음 사용하는 분은 다섯 단계로 시작할 수 있습니다. 자세한 안내는 [빠른 시작 문서](https://3m-ui.top/en/guide/quick-start)를 참고하세요.

1. **설치**: Linux 서버(amd64 / arm64, root 권한)에 SSH로 접속한 뒤 아래 원클릭 설치 명령을 실행합니다.
2. **패널 열기**: 설치가 끝나면 `Panel URL`, `Initial administrator`, `Initial password`가 출력됩니다. `Panel URL`을 브라우저에서 여세요. 주소에는 무작위 경로 접두사가 포함되며 루트 경로는 404를 반환하는 것이 정상입니다. 잊었다면 `sudo 3m-ui`를 실행하고 메뉴에서 **Access info**를 선택하세요.
3. **로그인 및 비밀번호 변경**: 사용자 이름 `admin`과 초기 비밀번호로 로그인하고, 안내에 따라 새 비밀번호를 설정합니다.
4. **원클릭 노드 생성**: 대시보드 상단의 원클릭 노드 카드에서 유형을 선택합니다(VLESS + REALITY 권장, 도메인과 인증서 불필요). 이름은 비워 두어도 됩니다. **Create and get link**를 누르면 패널이 인바운드, 전용 사용자, 구독 링크를 자동으로 생성합니다.
5. **클라이언트로 가져오기**: 결과 대화상자에서 사용할 클라이언트(Mihomo / Clash, sing-box, v2rayN / v2rayNG 등)를 선택하고 구독 링크를 복사하거나 QR 코드를 스캔한 뒤, 노드를 선택해 연결을 테스트합니다.

### AI 도우미 사용(선택)

ChatGPT, Claude, Cursor 등의 AI 도우미가 있다면 [AI 설치 프롬프트](https://3m-ui.top/en/guide/ai-install-prompt)를 통째로 붙여 넣으세요. 먼저 읽기 전용 점검을 수행하고, 확인을 받은 뒤 공식 스크립트를 실행하며, 노드 생성과 클라이언트 가져오기까지 안내합니다.

> 페이지가 열리지 않거나 클라이언트가 연결되지 않으면 클라우드 보안 그룹과 시스템 방화벽에서 패널 포트(기본 TCP `8080`)와 노드의 실제 포트(원클릭 생성은 `10000–60000`에서 빈 포트를 할당하며 프로토콜에 따라 TCP/UDP 허용)가 열려 있는지 확인하세요. 로그인 후에는 시스템 설정에서 패널 HTTPS를 설정하는 것이 좋습니다.

---

## 빠른 설치

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

전체 설치는 Linux amd64 / arm64를 지원하며 패널, 고정 버전 Mihomo, 시스템 서비스를 자동으로 설치합니다. 최초 설정과 관리자 비밀번호는 프로그램이 생성하며, 이미 존재하는 설정 값은 유지됩니다. 다른 아키텍처는 `--no-mihomo`와 직접 준비한 코어를 사용할 수 있습니다. 자세한 내용은 [설치 문서](https://3m-ui.top/en/guide/install)를 참고하세요. 설치 완료 시 출력되는 주소에는 최초 설치 시 무작위로 생성된 `web_path` 접두사가 포함됩니다(루트 경로로 직접 접근하면 404). 잊어버린 경우 `3m-ui` 메뉴의 **Access info**에서 확인할 수 있습니다.

설치 완료 후 주요 출력:

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <무작위 생성, 한 번만 표시되며 첫 로그인 시 변경 필수>
```

### 관리 명령

`3m-ui`는 통합 관리 진입점입니다. 인수 없이 실행하면 대화형 SSH 메뉴가 열리고, 인수를 주면 해당 하위 명령을 실행합니다:

| 명령 | 설명 |
|------|------|
| `3m-ui` | 대화형 SSH 관리 메뉴 열기(서비스, 업데이트, 백업, SSL/ACME, BBR, Geo, 방화벽, 언어 등) |
| `3m-ui status` | 서비스 상태, 부팅 시 자동 시작, 버전 표시 |
| `3m-ui start` / `restart` / `stop` | 패널 서비스 시작, 재시작, 중지 |
| `3m-ui enable` / `disable` | 서비스 부팅 시 자동 시작 켜기/끄기 |
| `3m-ui logs [-f]` | 최근 로그 확인(`-f`로 계속 따라가기) |
| `3m-ui version` | 버전, 빌드 정보, 업데이트 채널, 내장 Mihomo 버전 표시 |
| `3m-ui update [버전\|pre]` | 최신 안정 버전, 지정 버전 또는 사전 릴리스로 업데이트 |
| `3m-ui channel [stable\|pre] [--update]` | 업데이트 채널 확인/전환(동시에 즉시 업데이트 가능) |
| `3m-ui backup` | 서비스 중지 후 전체 스냅샷(설정, 데이터, 인증서, 프로그램, 서비스 정의) 생성 후 재시작 |
| `3m-ui restore <snapshot.tar.gz>` | 스냅샷으로 설치 및 데이터 복원 |
| `3m-ui reset-admin` | 새 무작위 관리자 비밀번호 생성, 기존 세션 즉시 무효화 |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | 패널에 접속할 수 없을 때의 SSH 구조. listen/SSL 등 설정 초기화 |
| `3m-ui healthcheck` | 현재 설정의 HTTP/HTTPS 패널 확인 |
| `3m-ui config show` | 현재 `config.yaml` 표시 |
| `3m-ui config port <포트>` | 패널 포트 변경 후 재시작(패널 SSL 활성화 시 실제 listen은 SSL 설정이 제어) |
| `3m-ui lang [zh\|en\|auto]` | SSH 메뉴 언어 설정 |
| `3m-ui uninstall [--purge]` | 제거(`--purge`는 설정과 데이터도 삭제) |
| `3m-ui help` | 명령 도움말 표시 |

업데이트 및 제거:

```bash
# 권장(설치 후)
sudo 3m-ui update
# 버전 지정: sudo 3m-ui update v1.0.6
# 사전 릴리스: sudo 3m-ui update pre
# 이전 설치 스크립트에서 마이그레이션할 때는 위 최신 설치 명령을 먼저 다시 실행하세요(설정과 계정은 유지됩니다).

sudo 3m-ui uninstall
```

### AI 프롬프트로 설치

프롬프트를 ChatGPT / Claude / Cursor 등의 도우미에 붙여 넣고 사용 중인 시스템(예: Ubuntu 22.04)과 root SSH 사용 가능 여부를 알려 주세요. 도우미는 공식 스크립트 실행만 도와야 하며, 출처를 알 수 없는 명령으로 바꾸어서는 안 됩니다. 전체 프롬프트와 사용 방법은 [AI 프롬프트 설치 문서](../ai-install-prompt.md)를 참고하세요.

긴 텍스트를 직접 복사하지 않고 `curl`로 평문 프롬프트를 클립보드에 바로 담아 붙여 넣을 수 있습니다:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

프롬프트는 아래 공식 원라이너만 사용하도록 안내하며, 모든 다운로드에서 `SHA256SUMS`를 검증합니다:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

테스트 / 사전 릴리스 채널(선택 사항, 기본 아님)은 [AI 프롬프트 설치 문서](../ai-install-prompt.md)를 참고하세요.

---

## Docker 설치

Linux VPS에서 릴리스의 `docker-compose.yml`을 다운로드하고 같은 디렉터리에서 실행합니다:

```bash
docker compose up -d
docker compose logs 3m-ui
```

이미지는 `ghcr.io/kazeyukiro/3m-ui:latest`이며 패널과 고정 버전 Mihomo가 포함됩니다. `latest`는 안정 버전만 따라갑니다. 설정, 무작위 시크릿, 관리자는 자동으로 초기화되며 최초 비밀번호는 첫 시작 시 한 번만 출력됩니다. 기본은 host 네트워크입니다. 노드를 추가한 뒤 실제 사용하는 TCP/UDP 포트를 방화벽에서 허용하세요. `docker-compose.bridge.yml`(`127.0.0.1:8080`만 매핑, TLS 리버스 프록시와 노드 포트 매핑 직접 준비) 및 버전 고정, 인증서 설정, 영속화/복원 설명은 [설치 문서](https://3m-ui.top/en/guide/install)에 있습니다.

---

## 소스에서 빌드

Node.js ≥ 22.23.4, Go 1.26이 필요합니다. 수동 빌드:

```bash
# 프론트엔드
cd frontend && npm install && npm run build

# 백엔드에 임베드하여 컴파일(amd64 예시)
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

`Makefile`도 사용할 수 있습니다: `make build`(프론트엔드 리소스 생성 후 호스트용 빌드), `make build-linux`(모든 공식 Linux 아키텍처 정적 컴파일), `make release`(설치/업데이트 스크립트 포함).

실행 시 호환되는 **Mihomo** 바이너리가 설치되어 있어야 하며 설정에서 해당 경로를 지정해야 합니다.

---

## 설정 요점

기본 데이터 및 설정 경로:

| 경로 | 용도 |
|------|------|
| `/etc/3m-ui/config.yaml` | 패널 설정 |
| `/var/lib/3m-ui/3m-ui.db` | SQLite |
| `/var/lib/3m-ui/listener-certs/` | 노드 자체 서명 인증서(**데이터베이스와 함께 백업하세요**) |
| `/var/lib/3m-ui/mihomo/` | Mihomo 작업 디렉터리 및 `config.yaml` |
| `/var/lib/3m-ui/backups/` | `3m-ui backup` 및 업데이트 전 스냅샷 |

자주 쓰는 환경 변수:

| 변수 | 설명 |
|------|------|
| `THREE_M_UI_CONFIG` | 설정 파일 경로, 기본 `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | 데이터 디렉터리, 기본 `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | 패널 경로 접두사, `server.web_path` 덮어쓰기 |
| `PANEL_PORT` / `THREE_M_UI_PORT` | 패널 포트 덮어쓰기(설치 시 초기 포트) |
| `THREE_M_UI_CHANNEL` | 설치/업데이트 채널: `stable`(기본) 또는 `pre` |
| `THREE_M_UI_REPO` | 릴리스 소스 `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | `1`로 설정하면 릴리스 provenance 검증 요구 |
| `THREE_M_UI_MIHOMO_BINARY` | 외부 Mihomo 코어 경로 지정 |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | 패널 메모리 상한 및 GC 비율(저메모리 호스트에서 자동 조정) |

JWT / 자격 증명 키는 최초 초기화 시 무작위로 생성됩니다(각 32바이트 16진수). 직접 지정할 경우 독립적인 무작위 값(≥ 32바이트)을 사용하고 문서 예시를 사용하지 마세요. 자격 증명 키를 변경하면 암호화 저장된 원격 클러스터 Token은 다시 로그인해야 합니다.

최초 초기화 시 32자리 16진수 `server.web_path`가 생성되며, 접두사 없이 루트로 접근하면 404가 반환됩니다. 설정에서 변경하거나 빈 문자열로 설정해 루트 경로로 되돌릴 수 있습니다. 패널 포트는 `3m-ui config port <포트>`로 변경할 수 있으며, 패널 HTTPS를 활성화한 뒤에는 실제 listen 포트가 패널 SSL 설정에 의해 제어되므로 패널의 "설정 → SSL"에서 조정해야 합니다. 새 노드는 기본적으로 10000～60000 범위의 listen 포트가 무작위로 지정되며(이미 로드된 노드의 포트 회피), 수동으로 변경하거나 "무작위 포트" 버튼을 사용할 수 있습니다.

---

## 아키텍처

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
     Mihomo (-t 검증 → 적용 / 롤백)
```

---

## 백업 권장 사항

`3m-ui backup`(및 모든 업데이트 전)은 설정, 암호화 키, SQLite/WAL, 인증서, 앱 데이터, 프로그램 파일, 서비스 정의를 포함하는 `3m-ui-snapshot-v1` 형식 스냅샷을 생성하며 데이터 디렉터리의 `backups/` 아래에 저장됩니다. 수동 백업 시 최소한 다음을 포함하세요:

1. `3m-ui.db`
2. `listener-certs/`
3. 패널 `config.yaml` 및 Mihomo 설정 디렉터리

바이너리만 업데이트할 경우 인증서는 가능한 한 디스크에서 hydrate됩니다. 디렉터리가 사라지면 다시 자체 서명되며 클라이언트는 구독을 다시 받아야 합니다.

---

## 감사의 말

다음 오픈 소스 프로젝트와 커뮤니티에 특별히 감사드립니다:

- [Mihomo](https://github.com/MetaCubeX/mihomo) — 코어 프록시 엔진 및 Listener 설정 모델
- [acme.sh](https://github.com/acmesh-official/acme.sh) — SSH 메뉴의 인증서 발급/배포/갱신
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — Listener 설정 예시 및 프로토콜 참고
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — 패널 상호작용 및 운영 아이디어 참고
- [Gin](https://github.com/gin-gonic/gin) — 백엔드 HTTP 프레임워크
- [GORM](https://github.com/go-gorm/gorm) — 데이터베이스 ORM
- [React](https://github.com/facebook/react) — 프론트엔드 기반
- [Ant Design](https://github.com/ant-design/ant-design) — UI 컴포넌트
- [Lucide](https://github.com/lucide-icons/lucide) — 아이콘(`lucide-react`, `frontend/src/icons.tsx` 경유 적용)
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — Mihomo 라우팅 설정 및 간소화 규칙 참고
- [echs-top/proxy](https://github.com/echs-top/proxy) — Mihomo 규칙 및 프록시 그룹 설계 참고
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — 규칙 세트 및 mihomo 라우팅 템플릿 참고
- [Zustand](https://github.com/pmndrs/zustand) — 프론트엔드 상태 관리
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go, Node.js 및 모든 오픈 소스 커뮤니티

기여자: [Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## 라이선스

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

이 프로젝트는 commit `226c460` 이후 **GNU General Public License v3.0**을 적용합니다. 이전 커밋과 이미 배포된 릴리스는 **Eclipse Public License 2.0(EPL-2.0)**의 적용을 받으며, 해당 라이선스는 철회할 수 없습니다.

[GNU General Public License v3.0](../../LICENSE)

서드파티 구성 요소: [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md).

---

## 언어

전체 번역(18개 언어): 이 페이지 상단의 언어 링크를 보거나 메인 [README](../../README.md)를 여세요.
