# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · [日本語](./README.ja.md) · [한국어](./README.ko.md) · [Español](./README.es.md) · [Français](./README.fr.md) · [Deutsch](./README.de.md) · [Русский](./README.ru.md) · [Português (Brasil)](./README.pt-BR.md) · [Tiếng Việt](./README.vi.md) · **Bahasa Indonesia** · [ไทย](./README.th.md) · [Türkçe](./README.tr.md) · [العربية](./README.ar.md) · [हिन्दी](./README.hi.md) · [Polski](./README.pl.md) · [Українська](./README.uk.md)

**Panel web manajemen server Mihomo**

> **Utamakan versi stabil:** instalasi dan pembaruan secara bawaan hanya memakai Release resmi. Pra-rilis harus dipilih secara eksplisit. Paket instalasi lengkap dan image Docker menyertakan versi Mihomo yang dipatok; lihat [Instalasi, peningkatan, dan pemulihan](https://3m-ui.top/en/guide/install).

3m-ui adalah panel web yang dihosting sendiri untuk mengelola Listener, pengguna, langganan, dan status operasi [Mihomo](https://github.com/MetaCubeX/mihomo) di Linux. Panel, aset frontend, dan driver SQLite dikompilasi menjadi satu biner Go, tanpa layanan basis data eksternal.

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> Dokumentasi: [https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · Situs web: [https://3m-ui.top/](https://3m-ui.top/)

---

## Fitur

| Area | Kemampuan |
|------|-----------|
| **Node** | Listener berbasis registri protokol: VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC (v4 / v5) / AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS dan lainnya; Reality (dengan pemindaian target), TLS self-signed, sertifikat klien mTLS, sertifikat batch sekali klik, **pengali lalu lintas**, validasi eksklusivitas bidang transport |
| **Pengguna & lalu lintas** | **Buat sekali klik** (nama pengguna/kata sandi/UUID acak, opsional ikat semua node), ikat node, kuota lalu lintas, **pengukuran per node** (tagihan = aktual × pengali node), kedaluwarsa, batas IP/permintaan langganan, mulai dihitung dari pemakaian pertama, perpanjangan/reset berkala, tag grup, penggabungan langganan eksternal, tindakan massal, Token langganan; **grafik riwayat lalu lintas**, kecepatan unggah/unduh waktu nyata, pembersihan riwayat per pengguna atau global, hari retensi yang dapat diatur |
| **Langganan** | Deteksi otomatis UA untuk Clash/Mihomo YAML, v2ray Base64 (`?target=v2ray` selalu Base64), sing-box JSON; `?target=` opsional; halaman HTML langganan (dengan kartu tren lalu lintas); tautan berbagi TUIC/HY2 menyertakan SNI/`allow_insecure` dan parameter klien lain |
| **Konfigurasi** | Buat → validasi → terapkan terpisah; kembali ke `config.yaml` sebelumnya bila gagal |
| **Telegram** | Peringatan dan perintah manajemen (perlu Token + Chat ID) |
| **Klaster** | Daftarkan panel jarak jauh, pemeriksaan kesehatan, sinkronkan cermin node, gabungkan langganan; **pilih node lokal berdasarkan nama lalu dorong** ke panel jarak jauh (bawaan nonaktif, nama/port bisa diubah); token API jarak jauh disimpan terenkripsi dengan kunci kredensial |
| **Keamanan** | Sesi web memakai cookie `HttpOnly` dan `SameSite=Lax` (`Secure` di HTTPS), permintaan tulis memeriksa header khusus untuk mencegah CSRF; klien API dapat memakai Bearer JWT; wajib ganti kata sandi saat login pertama, autentikasi dua langkah TOTP (merotasi sesi saat diaktifkan/dinonaktifkan), **GitHub OAuth** opsional, prefiks `web_path` acak, enkripsi kredensial, CORS |
| **Operasional** | Mulai/hentikan/perbarui inti, Geo, SSL/ACME panel (termasuk wildcard DNS-01), pencadangan dan pemulihan snapshot, menu SSH, BBR, pembukaan firewall, registrasi **Cloudflare WARP** sekali klik (YAML WireGuard/MASQUE) |

### Dokumentasi

- [Mulai cepat (pemula)](https://3m-ui.top/en/guide/quick-start)
- [Instalasi, peningkatan, dan pemulihan](https://3m-ui.top/en/guide/install)
- [Riwayat lalu lintas dan kecepatan waktu nyata](https://3m-ui.top/en/guide/traffic-history)
- [Pengguna & lalu lintas](https://3m-ui.top/en/guide/users-traffic) · [Batas pengguna](https://3m-ui.top/en/guide/users-limits) · [Lalu lintas per node dan pengali](https://3m-ui.top/en/guide/node-traffic)
- [SSL / ACME panel](https://3m-ui.top/en/guide/ssl-cert) · [Sertifikat node massal](https://3m-ui.top/en/guide/batch-certificate)
- [Format langganan dan target](https://3m-ui.top/en/guide/subscription-formats) · [Klaster / push](https://3m-ui.top/en/guide/cluster) · [Perutean](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [Menu SSH](https://3m-ui.top/en/guide/ssh-menu) · [Pencadangan dan pemulihan](https://3m-ui.top/en/guide/backup-restore) · [Keamanan](https://3m-ui.top/en/guide/security)

Frontend: **React + Ant Design + Lucide Icons** (`frontend/`), disematkan ke dalam satu biner Go setelah dibangun.

Artefak rilis: **tertaut statis penuh** (`CGO_ENABLED=0` + modernc SQLite), tanpa `libsqlite3` sistem, kompatibel dengan glibc / musl.

Paket lengkap / Docker: `linux/amd64` · `arm64`. Biner panel mandiri lanjutan juga mendukung `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x`, memerlukan inti yang kompatibel dan Anda siapkan sendiri.

## Mulai cepat

Lima langkah sudah cukup untuk pertama kali; panduan lengkap ada di [Panduan mulai cepat](https://3m-ui.top/en/guide/quick-start).

1. **Instal**: masuk SSH ke server Linux (amd64 / arm64, root) lalu jalankan perintah instalasi sekali jalan di bawah.
2. **Buka panel**: setelah selesai, installer mencetak `Panel URL`, `Initial administrator`, dan `Initial password`. Buka `Panel URL` di browser; alamatnya memiliki awalan jalur acak dan akar langsung mengembalikan 404, itu normal. Jika lupa, jalankan `sudo 3m-ui` dan pilih **Access info** di menu.
3. **Masuk dan ganti kata sandi**: masuk sebagai `admin` dengan kata sandi awal, lalu atur kata sandi baru saat diminta.
4. **Buat node sekali klik**: pada kartu buat node sekali klik di bagian atas dasbor, pilih jenis (VLESS + REALITY direkomendasikan, tanpa domain dan sertifikat), nama boleh dikosongkan, lalu klik **Create and get link**. Panel otomatis membuat inbound, pengguna khusus, dan tautan langganan.
5. **Impor ke klien**: di dialog hasil pilih klien Anda (Mihomo / Clash, sing-box, v2rayN / v2rayNG, …), salin tautan langganan atau pindai kode QR, lalu pilih node dan uji koneksi.

### Gunakan asisten AI (opsional)

Jika Anda memiliki asisten AI seperti ChatGPT, Claude, atau Cursor, tempelkan seluruh [prompt instalasi AI](https://3m-ui.top/en/guide/ai-install-prompt) ke dalamnya: asisten akan menjalankan pemeriksaan hanya-baca terlebih dahulu, menunggu konfirmasi Anda sebelum menjalankan skrip resmi, lalu memandu Anda membuat node dan mengimpornya ke klien.

> Jika halaman tidak terbuka atau klien tidak bisa terhubung, periksa apakah security group cloud dan firewall sistem mengizinkan port panel (default TCP `8080`) serta port node yang sebenarnya (pembuatan sekali klik memilih port kosong di `10000–60000`; izinkan TCP/UDP sesuai protokol). Setelah masuk, disarankan mengatur HTTPS untuk panel di pengaturan sistem.

---

## Instalasi cepat

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Instalasi lengkap mendukung Linux amd64 / arm64, memasang panel, Mihomo versi terpaku, dan layanan sistem secara otomatis. Konfigurasi awal dan kata sandi admin dibuat oleh program; nilai konfigurasi yang sudah ada dipertahankan. Arsitektur lain dapat memakai `--no-mihomo` dengan inti sendiri — lihat [catatan instalasi](https://3m-ui.top/en/guide/install). URL yang dicetak di akhir menyertakan prefiks `web_path` acak yang dibuat saat instalasi pertama (mengakses akar akan mengembalikan 404); pilih **Access info** di menu `3m-ui` untuk melihatnya lagi.

Keluaran utama setelah instalasi:

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <acak, ditampilkan sekali; wajib diganti saat login pertama>
```

### Perintah manajemen

`3m-ui` adalah pintu masuk manajemen tunggal. Tanpa argumen membuka menu SSH interaktif; dengan argumen menjalankan subperintah yang sesuai:

| Perintah | Deskripsi |
|----------|-----------|
| `3m-ui` | Buka menu SSH interaktif (layanan, pembaruan, cadangan, SSL/ACME, BBR, Geo, firewall, bahasa, …) |
| `3m-ui status` | Tampilkan status layanan, mulai otomatis saat boot, dan versi |
| `3m-ui start` / `restart` / `stop` | Mulai, mulai ulang, atau hentikan layanan |
| `3m-ui enable` / `disable` | Aktifkan atau nonaktifkan layanan saat boot |
| `3m-ui logs [-f]` | Tampilkan log terbaru; `-f` mengikuti log secara langsung |
| `3m-ui version` | Tampilkan versi, info build, kanal pembaruan, dan Mihomo bawaan |
| `3m-ui update [versi\|pre]` | Perbarui ke versi stabil terbaru, versi tertentu, atau pra-rilis |
| `3m-ui channel [stable\|pre] [--update]` | Lihat atau ganti kanal pembaruan, opsional langsung memperbarui |
| `3m-ui backup` | Hentikan layanan, buat snapshot lengkap (konfigurasi, data, sertifikat, program, definisi layanan), lalu jalankan kembali |
| `3m-ui restore <snapshot.tar.gz>` | Pulihkan instalasi dan data dari snapshot |
| `3m-ui reset-admin` | Buat kata sandi admin acak baru; sesi lama langsung tidak berlaku |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | Penyelamatan SSH saat panel tak terjangkau; reset listen/SSL dan terkait |
| `3m-ui healthcheck` | Uji panel HTTP/HTTPS yang dikonfigurasi |
| `3m-ui config show` | Tampilkan `config.yaml` saat ini |
| `3m-ui config port <port>` | Ubah port panel dan mulai ulang (jika SSL panel aktif, port listen sebenarnya dikendalikan pengaturan SSL) |
| `3m-ui lang [zh\|en\|auto]` | Atur bahasa menu SSH |
| `3m-ui uninstall [--purge]` | Copot pemasangan (`--purge` juga menghapus konfigurasi dan data) |
| `3m-ui help` | Tampilkan bantuan perintah |

Pembaruan dan pencopotan:

```bash
# Disarankan (setelah terpasang)
sudo 3m-ui update
# Pin versi: sudo 3m-ui update v1.0.6
# Pra-rilis: sudo 3m-ui update pre
# Saat bermigrasi dari skrip instalasi lama, jalankan ulang perintah instalasi terbaru di atas terlebih dahulu — konfigurasi dan akun dipertahankan.

sudo 3m-ui uninstall
```

### Instalasi dengan prompt AI

Salin prompt ke ChatGPT / Claude / Cursor atau asisten serupa, lalu jelaskan sistem Anda (mis. Ubuntu 22.04) dan apakah sudah ada SSH root. Asisten hanya boleh membantu menjalankan skrip resmi dan tidak boleh menulis ulang menjadi perintah dari sumber tak dikenal. Prompt lengkap dan panduan penggunaan ada di [dokumentasi prompt instalasi AI](../ai-install-prompt.md).

Anda juga dapat memuat prompt teks biasa langsung ke papan klip dengan `curl` lalu menempelkannya:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

Prompt hanya mengarahkan ke perintah resmi satu baris di bawah ini; setiap unduhan memverifikasi `SHA256SUMS`:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Untuk kanal uji / pra-rilis opsional (bukan bawaan), lihat [dokumentasi prompt instalasi AI](../ai-install-prompt.md).

---

## Instalasi Docker

Di VPS Linux, unduh `docker-compose.yml` dari rilis dan jalankan di direktori yang sama:

```bash
docker compose up -d
docker compose logs 3m-ui
```

Image-nya `ghcr.io/kazeyukiro/3m-ui:latest`, berisi panel dan Mihomo versi terpaku; `latest` hanya mengikuti rilis stabil. Konfigurasi, rahasia acak, dan admin diinisialisasi otomatis; kata sandi pertama hanya dicetak saat mulai pertama. Jaringan host dipakai secara bawaan — buka port TCP/UDP yang benar-benar digunakan setelah menambahkan node. Tersedia juga `docker-compose.bridge.yml` (hanya memetakan `127.0.0.1:8080`; siapkan reverse proxy TLS dan pemetaan port node sendiri), beserta catatan pin versi, sertifikat, dan pemulihan — lihat [dokumentasi instalasi](https://3m-ui.top/en/guide/install).

---

## Bangun dari kode sumber

Memerlukan Node.js ≥ 22.23.4 dan Go 1.26. Build manual:

```bash
# Frontend
cd frontend && npm install && npm run build

# Sematkan dan kompilasi backend (contoh amd64)
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

Tersedia juga target `Makefile`: `make build` (buat aset frontend lalu build untuk host), `make build-linux` (build statis untuk semua arsitektur Linux resmi), dan `make release` (sertakan skrip instalasi/pembaruan).

Saat berjalan diperlukan biner **Mihomo** yang kompatibel, terpasang di mesin dan ditunjuk di konfigurasi.

---

## Catatan konfigurasi

Lokasi bawaan data dan konfigurasi:

| Jalur | Kegunaan |
|-------|----------|
| `/etc/3m-ui/config.yaml` | Konfigurasi panel |
| `/var/lib/3m-ui/3m-ui.db` | Basis data SQLite |
| `/var/lib/3m-ui/listener-certs/` | Sertifikat self-signed node (**cadangkan bersama basis data**) |
| `/var/lib/3m-ui/mihomo/` | Direktori kerja Mihomo dan `config.yaml` |
| `/var/lib/3m-ui/backups/` | Snapshot dari `3m-ui backup` dan sebelum pembaruan |

Variabel lingkungan umum:

| Variabel | Deskripsi |
|----------|-----------|
| `THREE_M_UI_CONFIG` | Jalur file konfigurasi, bawaan `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | Direktori data, bawaan `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | Prefiks jalur panel, menimpa `server.web_path` |
| `PANEL_PORT` / `THREE_M_UI_PORT` | Menimpa port panel (port awal saat instalasi) |
| `THREE_M_UI_CHANNEL` | Kanal instalasi/pembaruan: `stable` (bawaan) atau `pre` |
| `THREE_M_UI_REPO` | Sumber rilis `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | `1` mewajibkan verifikasi asal rilis |
| `THREE_M_UI_MIHOMO_BINARY` | Jalur eksplisit inti Mihomo eksternal |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | Batas memori panel dan rasio GC (disetel otomatis pada mesin RAM kecil) |

Kunci JWT / kredensial dibuat acak saat inisialisasi pertama (masing-masing 32 byte hex); jika diisi sendiri, gunakan nilai acak independen (≥ 32 byte), bukan contoh dokumentasi. Setelah mengganti kunci kredensial, token klaster jarak jauh terenkripsi perlu login ulang.

Inisialisasi pertama membuat `server.web_path` heksadesimal 32 karakter; akses akar tanpa prefiks mengembalikan 404. Ubah di konfigurasi atau kosongkan untuk mengembalikan jalur akar. Port panel diubah dengan `3m-ui config port <port>`; setelah HTTPS panel aktif, port listen sebenarnya dikendalikan pengaturan SSL panel dan disesuaikan di Pengaturan → SSL. Node baru secara bawaan mendapat port acak 10000–60000 (menghindari port node yang sudah dimuat); bisa diubah manual atau tombol «port acak».

---

## Arsitektur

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
     Mihomo (-t validasi → terapkan / kembalikan)
```

---

## Rekomendasi pencadangan

`3m-ui backup` (dan setiap pembaruan) membuat snapshot format `3m-ui-snapshot-v1` yang mencakup konfigurasi, kunci enkripsi, SQLite/WAL, sertifikat, data aplikasi, file program, dan definisi layanan, disimpan di `backups/` dalam direktori data. Pencadangan manual minimal mencakup:

1. `3m-ui.db`
2. `listener-certs/`
3. `config.yaml` panel dan direktori konfigurasi Mihomo

Saat hanya memperbarui biner, sertifikat sedapat mungkin dipulihkan dari disk; jika direktori hilang, sertifikat dibuat ulang self-signed dan klien perlu mengambil ulang langganan.

---

## Ucapan terima kasih

Terima kasih khusus kepada proyek dan komunitas sumber terbuka berikut:

- [Mihomo](https://github.com/MetaCubeX/mihomo) — mesin proxy inti dan model konfigurasi Listener
- [acme.sh](https://github.com/acmesh-official/acme.sh) — penerbitan/penerapan/perpanjangan sertifikat di menu SSH
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — contoh konfigurasi Listener dan referensi protokol
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — referensi interaksi panel dan operasional
- [Gin](https://github.com/gin-gonic/gin) — kerangka HTTP backend
- [GORM](https://github.com/go-gorm/gorm) — ORM basis data
- [React](https://github.com/facebook/react) — fondasi frontend
- [Ant Design](https://github.com/ant-design/ant-design) — komponen UI
- [Lucide](https://github.com/lucide-icons/lucide) — ikon (`lucide-react`, diadaptasi melalui `frontend/src/icons.tsx`)
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — referensi perutean dan aturan ringkas Mihomo
- [echs-top/proxy](https://github.com/echs-top/proxy) — referensi aturan dan grup proxy Mihomo
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — referensi kumpulan aturan dan templat perutean mihomo
- [Zustand](https://github.com/pmndrs/zustand) — manajemen status frontend
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go, Node.js, dan seluruh komunitas sumber terbuka

Kontributor: [Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## Lisensi

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

Sejak commit `226c460`, proyek ini dilisensikan di bawah **GNU General Public License v3.0**. Commit sebelumnya dan rilis yang sudah diterbitkan tetap di bawah **Eclipse Public License 2.0 (EPL-2.0)** yang tidak dapat dicabut.

[GNU General Public License v3.0](../../LICENSE)

Komponen pihak ketiga: [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md).

---

## Bahasa

Terjemahan lengkap (18 bahasa): lihat tautan bahasa di bagian atas halaman ini atau buka [README](../../README.md) utama.
