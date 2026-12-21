# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · [日本語](./README.ja.md) · [한국어](./README.ko.md) · [Español](./README.es.md) · [Français](./README.fr.md) · [Deutsch](./README.de.md) · [Русский](./README.ru.md) · [Português (Brasil)](./README.pt-BR.md) · **Tiếng Việt** · [Bahasa Indonesia](./README.id.md) · [ไทย](./README.th.md) · [Türkçe](./README.tr.md) · [العربية](./README.ar.md) · [हिन्दी](./README.hi.md) · [Polski](./README.pl.md) · [Українська](./README.uk.md)

**Bảng điều khiển web cho máy chủ Mihomo**

> **Ưu tiên bản ổn định:** mặc định cài đặt và cập nhật chỉ dùng Release chính thức. Bản phát hành trước phải chủ động chọn. Gói cài đặt đầy đủ và ảnh Docker đi kèm phiên bản Mihomo cố định; xem [Cài đặt, nâng cấp và khôi phục](https://3m-ui.top/en/guide/install).

3m-ui là bảng điều khiển web tự lưu trữ dùng để quản lý Listener, người dùng, gói đăng ký và trạng thái hoạt động của [Mihomo](https://github.com/MetaCubeX/mihomo) trên Linux. Bảng điều khiển, tài nguyên frontend và trình điều khiển SQLite được biên dịch thành một tệp nhị phân Go duy nhất, không cần dịch vụ cơ sở dữ liệu bên ngoài.

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> Tài liệu: [https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · Trang web: [https://3m-ui.top/](https://3m-ui.top/)

---

## Tính năng

| Nhóm | Khả năng |
|------|----------|
| **Nút** | Listener dựa trên sổ đăng ký giao thức: VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC (v4 / v5) / AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS v.v.; Reality (kèm dò mục tiêu), TLS tự ký, chứng chỉ client mTLS, chứng chỉ hàng loạt một cú nhấp, **hệ số lưu lượng**, kiểm tra tương thích loại trừ trường tầng vận chuyển |
| **Người dùng và lưu lượng** | **Tạo một cú nhấp** (tên người dùng/mật khẩu/UUID ngẫu nhiên, tùy chọn liên kết mọi nút), liên kết nút, hạn mức lưu lượng, **tính theo từng nút** (tính phí = thực tế × hệ số nút), hết hạn, giới hạn IP/lượt lấy gói, bắt đầu tính từ lần dùng đầu, gia hạn/đặt lại định kỳ, thẻ nhóm, gộp gói đăng ký bên ngoài, thao tác hàng loạt, Token gói đăng ký; **biểu đồ lịch sử lưu lượng**, tốc độ tải lên/xuống thời gian thực, xóa lịch sử theo người dùng hoặc toàn bộ, cấu hình số ngày giữ dữ liệu |
| **Gói đăng ký** | Tự nhận diện theo UA: Clash/Mihomo YAML, v2ray Base64 (`?target=v2ray` luôn là Base64), sing-box JSON; `?target=` tùy chọn; trang HTML gói đăng ký (có thẻ xu hướng lưu lượng); liên kết TUIC/HY2 kèm SNI/`allow_insecure` và các tham số client khác |
| **Cấu hình** | Tạo → kiểm tra → áp dụng tách biệt; thất bại thì khôi phục `config.yaml` trước đó |
| **Telegram** | Cảnh báo và lệnh quản trị (cần Token + Chat ID) |
| **Cụm** | Đăng ký bảng điều khiển từ xa, kiểm tra sức khỏe, đồng bộ bản sao nút, gộp gói đăng ký; **chọn nút cục bộ theo tên và đẩy** sang máy từ xa (mặc định tắt, sửa được tên/cổng); token API từ xa được lưu mã hóa bằng khóa thông tin xác thực |
| **Bảo mật** | Phiên web dùng cookie `HttpOnly`, `SameSite=Lax` (`Secure` khi HTTPS), yêu cầu ghi kiểm tra header tùy chỉnh để chống CSRF; client API có thể dùng Bearer JWT; buộc đổi mật khẩu lần đăng nhập đầu, xác thực hai lớp TOTP (xoay phiên khi bật/tắt), **GitHub OAuth** tùy chọn, tiền tố `web_path` ngẫu nhiên, mã hóa thông tin xác thực, CORS |
| **Vận hành** | Khởi động/dừng/cập nhật lõi, Geo, SSL/ACME bảng điều khiển (gồm wildcard DNS-01), sao lưu và khôi phục ảnh chụp, menu SSH, BBR, mở tường lửa, đăng ký **Cloudflare WARP** một cú nhấp (YAML WireGuard/MASQUE) |

### Tài liệu

- [Bắt đầu nhanh (cho người mới)](https://3m-ui.top/en/guide/quick-start)
- [Cài đặt, nâng cấp và khôi phục](https://3m-ui.top/en/guide/install)
- [Lịch sử lưu lượng và tốc độ thời gian thực](https://3m-ui.top/en/guide/traffic-history)
- [Người dùng và lưu lượng](https://3m-ui.top/en/guide/users-traffic) · [Giới hạn người dùng](https://3m-ui.top/en/guide/users-limits) · [Lưu lượng theo nút và hệ số](https://3m-ui.top/en/guide/node-traffic)
- [SSL / ACME bảng điều khiển](https://3m-ui.top/en/guide/ssl-cert) · [Áp dụng chứng chỉ nút hàng loạt](https://3m-ui.top/en/guide/batch-certificate)
- [Định dạng gói đăng ký và target](https://3m-ui.top/en/guide/subscription-formats) · [Cụm / đẩy](https://3m-ui.top/en/guide/cluster) · [Định tuyến](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [Menu SSH](https://3m-ui.top/en/guide/ssh-menu) · [Sao lưu và khôi phục](https://3m-ui.top/en/guide/backup-restore) · [Bảo mật](https://3m-ui.top/en/guide/security)

Frontend: **React + Ant Design + Lucide Icons** (`frontend/`), được nhúng vào một tệp Go duy nhất sau khi build.

Sản phẩm phát hành: **liên kết tĩnh hoàn toàn** (`CGO_ENABLED=0` + modernc SQLite), không cần `libsqlite3` của hệ thống, tương thích glibc / musl.

Gói đầy đủ / Docker: `linux/amd64` · `arm64`. Tệp nhị phân bảng điều khiển độc lập nâng cao còn hỗ trợ `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x`, cần tự chuẩn bị nhân tương thích.

## Bắt đầu nhanh

Chỉ cần năm bước để bắt đầu; hướng dẫn đầy đủ nằm trong [Hướng dẫn bắt đầu nhanh](https://3m-ui.top/en/guide/quick-start).

1. **Cài đặt**: đăng nhập SSH vào máy chủ Linux (amd64 / arm64, quyền root) và chạy lệnh cài đặt một bước bên dưới.
2. **Mở bảng điều khiển**: khi cài xong sẽ in ra `Panel URL`, `Initial administrator` và `Initial password`. Mở `Panel URL` trong trình duyệt; địa chỉ có tiền tố đường dẫn ngẫu nhiên và truy cập gốc sẽ trả về 404, đây là điều bình thường. Nếu quên, chạy `sudo 3m-ui` và chọn **Access info** trong menu.
3. **Đăng nhập và đổi mật khẩu**: đăng nhập bằng `admin` và mật khẩu ban đầu, sau đó đặt mật khẩu mới theo hướng dẫn.
4. **Tạo nút bằng một cú nhấp**: trong thẻ tạo nút một cú nhấp ở đầu bảng điều khiển, chọn loại nút (khuyến nghị VLESS + REALITY, không cần tên miền hay chứng chỉ), có thể để trống tên rồi bấm **Create and get link**. Bảng điều khiển sẽ tự động tạo inbound, người dùng riêng và liên kết đăng ký.
5. **Nhập vào ứng dụng khách**: trong hộp thoại kết quả chọn ứng dụng khách (Mihomo / Clash, sing-box, v2rayN / v2rayNG, …), sao chép liên kết đăng ký hoặc quét mã QR, sau đó chọn nút và kiểm tra kết nối.

### Dùng trợ lý AI (tùy chọn)

Nếu bạn có trợ lý AI như ChatGPT, Claude hoặc Cursor, hãy dán toàn bộ [lời nhắc cài đặt AI](https://3m-ui.top/en/guide/ai-install-prompt) vào: trợ lý sẽ kiểm tra chỉ đọc trước, chờ bạn xác nhận rồi mới chạy script chính thức, và hướng dẫn bạn tạo nút cùng nhập vào ứng dụng khách.

> Nếu trang không mở được hoặc ứng dụng khách không kết nối, hãy kiểm tra nhóm bảo mật của nhà cung cấp đám mây và tường lửa hệ thống đã mở cổng bảng điều khiển (mặc định TCP `8080`) và cổng thực tế của nút (tạo một cú nhấp cấp cổng trống trong khoảng `10000–60000`; mở TCP/UDP tùy theo giao thức). Sau khi đăng nhập, nên cấu hình HTTPS cho bảng điều khiển trong cài đặt hệ thống.

---

## Cài đặt nhanh

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Cài đặt đầy đủ hỗ trợ Linux amd64 / arm64, tự động cài bảng điều khiển, Mihomo phiên bản cố định và dịch vụ hệ thống. Cấu hình ban đầu và mật khẩu quản trị do chương trình tạo; giá trị cấu hình hiện có được giữ nguyên. Kiến trúc khác có thể dùng `--no-mihomo` với nhân tự chuẩn bị — xem [hướng dẫn cài đặt](https://3m-ui.top/en/guide/install). Địa chỉ in ra cuối có tiền tố `web_path` ngẫu nhiên tạo ở lần cài đầu (truy cập gốc trả về 404); dùng **Access info** trong menu `3m-ui` để xem lại.

Kết quả chính sau khi cài:

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <ngẫu nhiên, chỉ hiển thị một lần; bắt buộc đổi khi đăng nhập lần đầu>
```

### Lệnh quản trị

`3m-ui` là điểm vào thống nhất. Không có tham số sẽ mở menu SSH tương tác; có tham số sẽ chạy lệnh con tương ứng:

| Lệnh | Mô tả |
|------|-------|
| `3m-ui` | Mở menu SSH tương tác (dịch vụ, cập nhật, sao lưu, SSL/ACME, BBR, Geo, tường lửa, ngôn ngữ, …) |
| `3m-ui status` | Xem trạng thái dịch vụ, tự khởi động và phiên bản |
| `3m-ui start` / `restart` / `stop` | Khởi động, khởi động lại hoặc dừng dịch vụ |
| `3m-ui enable` / `disable` | Bật hoặc tắt tự khởi động cùng hệ thống |
| `3m-ui logs [-f]` | Xem nhật ký gần đây; `-f` theo dõi liên tục |
| `3m-ui version` | Hiển thị phiên bản, thông tin build, kênh cập nhật và Mihomo đi kèm |
| `3m-ui update [phiên bản\|pre]` | Cập nhật lên bản ổn định mới nhất, phiên bản chỉ định hoặc bản phát hành trước |
| `3m-ui channel [stable\|pre] [--update]` | Xem hoặc đổi kênh cập nhật, có thể cập nhật ngay |
| `3m-ui backup` | Dừng dịch vụ, tạo ảnh chụp đầy đủ (cấu hình, dữ liệu, chứng chỉ, chương trình và định nghĩa dịch vụ) rồi khởi động lại |
| `3m-ui restore <snapshot.tar.gz>` | Khôi phục cài đặt và dữ liệu từ ảnh chụp |
| `3m-ui reset-admin` | Tạo mật khẩu quản trị ngẫu nhiên mới; phiên cũ mất hiệu lực ngay |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | Cứu hộ qua SSH khi không truy cập được bảng điều khiển; đặt lại listen/SSL và liên quan |
| `3m-ui healthcheck` | Kiểm tra bảng điều khiển HTTP/HTTPS đã cấu hình |
| `3m-ui config show` | Hiển thị `config.yaml` hiện tại |
| `3m-ui config port <cổng>` | Đổi cổng bảng điều khiển và khởi động lại (khi bật SSL bảng điều khiển, cổng lắng nghe thực tế do cài đặt SSL điều khiển) |
| `3m-ui lang [zh\|en\|auto]` | Đặt ngôn ngữ menu SSH |
| `3m-ui uninstall [--purge]` | Gỡ cài đặt (`--purge` xóa cả cấu hình và dữ liệu) |
| `3m-ui help` | Hiển thị trợ giúp lệnh |

Cập nhật và gỡ cài đặt:

```bash
# Khuyến nghị (sau khi đã cài đặt)
sudo 3m-ui update
# Ghim phiên bản: sudo 3m-ui update v1.0.6
# Bản phát hành trước: sudo 3m-ui update pre
# Khi chuyển từ script cài đặt cũ, hãy chạy lại lệnh cài đặt mới nhất ở trên trước — cấu hình và tài khoản được giữ nguyên.

sudo 3m-ui uninstall
```

### Cài đặt bằng lời nhắc AI

Sao chép lời nhắc vào ChatGPT / Claude / Cursor hoặc trợ lý tương tự, nêu hệ điều hành (vd. Ubuntu 22.04) và việc đã có SSH root hay chưa. Trợ lý chỉ nên hỗ trợ chạy script chính thức, không viết lại thành lệnh từ nguồn không rõ. Lời nhắc đầy đủ và hướng dẫn xem tại [tài liệu lời nhắc AI](../ai-install-prompt.md).

Cũng có thể nạp lời nhắc văn bản thuần vào clipboard bằng `curl` rồi dán:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

Lời nhắc chỉ hướng dẫn dùng lệnh chính thức một dòng dưới đây; mọi tệp tải về đều được kiểm tra `SHA256SUMS`:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Kênh thử nghiệm / bản phát hành trước (tùy chọn, không mặc định) xem [tài liệu lời nhắc AI](../ai-install-prompt.md).

---

## Cài đặt bằng Docker

Trên VPS Linux, tải `docker-compose.yml` từ release và chạy trong cùng thư mục:

```bash
docker compose up -d
docker compose logs 3m-ui
```

Ảnh là `ghcr.io/kazeyukiro/3m-ui:latest`, gồm bảng điều khiển và Mihomo phiên bản cố định; `latest` chỉ theo bản ổn định. Cấu hình, khóa bí mật ngẫu nhiên và quản trị được khởi tạo tự động, mật khẩu đầu chỉ in một lần khi khởi động lần đầu. Mặc định dùng mạng host — sau khi thêm nút hãy mở các cổng TCP/UDP thực tế đang dùng. Có thêm `docker-compose.bridge.yml` (chỉ ánh xạ `127.0.0.1:8080`; cần tự chuẩn bị reverse proxy TLS và ánh xạ cổng nút), cùng hướng dẫn ghim phiên bản, chứng chỉ và khôi phục — xem [tài liệu cài đặt](https://3m-ui.top/en/guide/install).

---

## Build từ mã nguồn

Yêu cầu Node.js ≥ 22.23.4 và Go 1.26. Build thủ công:

```bash
# Frontend
cd frontend && npm install && npm run build

# Nhúng và biên dịch backend (ví dụ amd64)
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

Cũng có các mục tiêu `Makefile`: `make build` (tạo tài nguyên frontend rồi build cho máy chủ), `make build-linux` (biên dịch tĩnh cho mọi kiến trúc Linux chính thức), `make release` (kèm script cài đặt và cập nhật).

Khi chạy cần có tệp nhị phân **Mihomo** tương thích được cài trên máy và trỏ tới trong cấu hình.

---

## Lưu ý cấu hình

Đường dẫn dữ liệu và cấu hình mặc định:

| Đường dẫn | Mục đích |
|-----------|----------|
| `/etc/3m-ui/config.yaml` | Cấu hình bảng điều khiển |
| `/var/lib/3m-ui/3m-ui.db` | Cơ sở dữ liệu SQLite |
| `/var/lib/3m-ui/listener-certs/` | Chứng chỉ tự ký của nút (**sao lưu cùng cơ sở dữ liệu**) |
| `/var/lib/3m-ui/mihomo/` | Thư mục làm việc của Mihomo và `config.yaml` |
| `/var/lib/3m-ui/backups/` | Ảnh chụp từ `3m-ui backup` và trước khi cập nhật |

Biến môi trường thường dùng:

| Biến | Mô tả |
|------|-------|
| `THREE_M_UI_CONFIG` | Đường dẫn tệp cấu hình, mặc định `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | Thư mục dữ liệu, mặc định `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | Tiền tố đường dẫn bảng điều khiển, ghi đè `server.web_path` |
| `PANEL_PORT` / `THREE_M_UI_PORT` | Ghi đè cổng bảng điều khiển (cổng ban đầu khi cài đặt) |
| `THREE_M_UI_CHANNEL` | Kênh cài đặt/cập nhật: `stable` (mặc định) hoặc `pre` |
| `THREE_M_UI_REPO` | Nguồn phát hành `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | Đặt `1` để yêu cầu xác minh nguồn gốc bản phát hành |
| `THREE_M_UI_MIHOMO_BINARY` | Chỉ định đường dẫn lõi Mihomo bên ngoài |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | Giới hạn bộ nhớ và tỷ lệ GC của bảng điều khiển (tự điều chỉnh trên máy ít RAM) |

Khóa JWT / thông tin xác thực được tạo ngẫu nhiên khi khởi tạo lần đầu (mỗi khóa 32 byte dạng hex); nếu tự điền, hãy dùng giá trị ngẫu nhiên độc lập (≥ 32 byte), không dùng ví dụ trong tài liệu. Sau khi đổi khóa thông tin xác thực, các token cụm từ xa đã mã hóa cần đăng nhập lại.

Lần khởi tạo đầu tạo `server.web_path` gồm 32 ký tự hex; truy cập gốc không có tiền tố trả về 404. Có thể sửa trong cấu hình hoặc để chuỗi rỗng để trả lại đường dẫn gốc. Đổi cổng bảng điều khiển bằng `3m-ui config port <cổng>`; khi bật HTTPS bảng điều khiển, cổng lắng nghe thực tế do cài đặt SSL điều khiển, hãy chỉnh trong Cài đặt → SSL. Nút mới mặc định được gán cổng ngẫu nhiên 10000–60000 (tránh cổng các nút đã tải), có thể sửa tay hoặc nhấn nút «cổng ngẫu nhiên».

---

## Kiến trúc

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
     Mihomo (-t kiểm tra → áp dụng / khôi phục)
```

---

## Khuyến nghị sao lưu

`3m-ui backup` (và mỗi lần cập nhật) tạo ảnh chụp định dạng `3m-ui-snapshot-v1` gồm cấu hình, khóa mã hóa, SQLite/WAL, chứng chỉ, dữ liệu ứng dụng, tệp chương trình và định nghĩa dịch vụ, lưu trong `backups/` của thư mục dữ liệu. Sao lưu thủ công nên gồm tối thiểu:

1. `3m-ui.db`
2. `listener-certs/`
3. `config.yaml` của bảng điều khiển và thư mục cấu hình Mihomo

Khi chỉ cập nhật tệp nhị phân, chứng chỉ được khôi phục từ đĩa nếu có thể; nếu mất thư mục, chứng chỉ được tự ký lại và client cần lấy lại gói đăng ký.

---

## Ghi công

Đặc biệt cảm ơn các dự án và cộng đồng mã nguồn mở sau:

- [Mihomo](https://github.com/MetaCubeX/mihomo) — lõi proxy và mô hình cấu hình Listener
- [acme.sh](https://github.com/acmesh-official/acme.sh) — cấp/triển khai/gia hạn chứng chỉ trong menu SSH
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — ví dụ cấu hình Listener và tham khảo giao thức
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — tham khảo tương tác và vận hành bảng điều khiển
- [Gin](https://github.com/gin-gonic/gin) — framework HTTP backend
- [GORM](https://github.com/go-gorm/gorm) — ORM cơ sở dữ liệu
- [React](https://github.com/facebook/react) — nền tảng frontend
- [Ant Design](https://github.com/ant-design/ant-design) — thành phần UI
- [Lucide](https://github.com/lucide-icons/lucide) — biểu tượng (`lucide-react`, tích hợp qua `frontend/src/icons.tsx`)
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — tham khảo định tuyến và quy tắc rút gọn Mihomo
- [echs-top/proxy](https://github.com/echs-top/proxy) — tham khảo quy tắc và nhóm proxy Mihomo
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — tham khảo bộ quy tắc và mẫu định tuyến mihomo
- [Zustand](https://github.com/pmndrs/zustand) — quản lý trạng thái frontend
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go, Node.js và toàn bộ cộng đồng mã nguồn mở

Người đóng góp: [Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## Giấy phép

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

Từ commit `226c460` trở đi, dự án này được cấp phép theo **GNU General Public License v3.0**. Các commit trước đó và các phiên bản đã phát hành vẫn thuộc **Eclipse Public License 2.0 (EPL-2.0)**, không thể thu hồi.

[GNU General Public License v3.0](../../LICENSE)

Thành phần bên thứ ba: [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md).

---

## Ngôn ngữ

Bản dịch đầy đủ (18 ngôn ngữ): xem liên kết ngôn ngữ ở đầu trang hoặc mở [README](../../README.md) chính.
