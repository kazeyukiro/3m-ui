# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · [日本語](./README.ja.md) · [한국어](./README.ko.md) · [Español](./README.es.md) · [Français](./README.fr.md) · [Deutsch](./README.de.md) · [Русский](./README.ru.md) · [Português (Brasil)](./README.pt-BR.md) · [Tiếng Việt](./README.vi.md) · [Bahasa Indonesia](./README.id.md) · [ไทย](./README.th.md) · **Türkçe** · [العربية](./README.ar.md) · [हिन्दी](./README.hi.md) · [Polski](./README.pl.md) · [Українська](./README.uk.md)

**Mihomo sunucuları için web yönetim paneli**

> **Önce kararlı sürüm:** kurulum ve güncellemeler varsayılan olarak yalnızca resmi Release sürümlerini kullanır. Ön sürümler açıkça seçilmelidir. Tam kurulum paketleri ve Docker imajları sabitlenmiş bir Mihomo sürümü içerir; ayrıntılar için [Kurulum, Yükseltme ve Kurtarma](https://3m-ui.top/en/guide/install) sayfasına bakın.

3m-ui, Linux üzerinde [Mihomo](https://github.com/MetaCubeX/mihomo) Listener'larını, kullanıcıları, abonelikleri ve çalışma durumunu yöneten kendi kendine barındırılan bir web panelidir. Panel, ön uç varlıkları ve SQLite sürücüsü tek bir Go ikilisine derlenir; harici veritabanı hizmeti gerekmez.

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> Belgeler: [https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · Web sitesi: [https://3m-ui.top/](https://3m-ui.top/)

---

## Özellikler

| Alan | Yetenekler |
|------|------------|
| **Düğümler** | Protokol kayıt defteri tabanlı Listener'lar: VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC (v4 / v5) / AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS ve daha fazlası; Reality (hedef taramasıyla), kendinden imzalı TLS, mTLS istemci sertifikaları, tek tıkla toplu sertifikalar, **trafik çarpanı**, taşıma katmanı alan çakışma doğrulaması |
| **Kullanıcılar ve trafik** | **Tek tıkla oluşturma** (rastgele kullanıcı adı/parola/UUID, isteğe bağlı tüm düğümlere bağlama), düğüm bağlama, trafik kotası, **düğüm başına ölçüm** (ücret = gerçek × düğüm çarpanı), süre bitimi, IP/abonelik isteği sınırları, ilk kullanımdan başlayan sayım, periyodik yenileme/sıfırlama, grup etiketleri, harici abonelik birleştirme, toplu işlemler, abonelik Token'ı; **trafik geçmişi grafikleri**, gerçek zamanlı yükleme/indirme hızları, kullanıcı bazlı veya genel geçmiş temizliği, yapılandırılabilir saklama günleri |
| **Abonelikler** | UA otomatik algılama: Clash/Mihomo YAML, v2ray Base64 (`?target=v2ray` her zaman Base64), sing-box JSON; isteğe bağlı `?target=`; HTML abonelik sayfası (trafik eğilim kartıyla); SNI/`allow_insecure` ve diğer istemci parametrelerini taşıyan TUIC/HY2 paylaşım bağlantıları |
| **Yapılandırma** | Oluştur → doğrula → uygula ayrı adımlar; başarısızlıkta önceki `config.yaml` dosyasına geri döner |
| **Telegram** | Uyarılar ve yönetim komutları (Token + Chat ID gerekir) |
| **Küme** | Uzak panelleri kaydetme, sağlık kontrolü, düğüm aynalarını eşitleme, abonelikleri birleştirme; **yerel düğümleri ada göre seçip uzak panele gönderme** (varsayılan devre dışı, ad/port düzenlenebilir); uzak API Token'ları kimlik bilgisi anahtarıyla şifrelenerek saklanır |
| **Güvenlik** | Web oturumları `HttpOnly`, `SameSite=Lax` çerezleri kullanır (HTTPS'te `Secure`), yazma istekleri CSRF'ye karşı özel bir başlıkla denetlenir; API istemcileri Bearer JWT kullanabilir; ilk girişte parola değişimi zorunlu, TOTP iki adımlı doğrulama (etkinleştirme/devre dışı bırakmada oturumu döndürür), isteğe bağlı **GitHub OAuth**, rastgele `web_path` öneki, kimlik bilgisi şifreleme, CORS |
| **İşletim** | Çekirdeği başlatma/durdurma/güncelleme, Geo, panel SSL/ACME (DNS-01 joker dahil), anlık görüntüyle yedekleme ve geri yükleme, SSH menüsü, BBR, güvenlik duvarı açma, tek tıkla **Cloudflare WARP** kaydı (WireGuard/MASQUE YAML) |

### Belgeler

- [Hızlı başlangıç (yeni başlayanlar)](https://3m-ui.top/en/guide/quick-start)
- [Kurulum, yükseltme ve kurtarma](https://3m-ui.top/en/guide/install)
- [Trafik geçmişi ve gerçek zamanlı hızlar](https://3m-ui.top/en/guide/traffic-history)
- [Kullanıcılar ve trafik](https://3m-ui.top/en/guide/users-traffic) · [Kullanıcı sınırları](https://3m-ui.top/en/guide/users-limits) · [Düğüm başına trafik ve çarpan](https://3m-ui.top/en/guide/node-traffic)
- [Panel SSL / ACME](https://3m-ui.top/en/guide/ssl-cert) · [Toplu düğüm sertifikaları](https://3m-ui.top/en/guide/batch-certificate)
- [Abonelik biçimleri ve target](https://3m-ui.top/en/guide/subscription-formats) · [Küme / gönderme](https://3m-ui.top/en/guide/cluster) · [Yönlendirme](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [SSH menüsü](https://3m-ui.top/en/guide/ssh-menu) · [Yedekleme ve geri yükleme](https://3m-ui.top/en/guide/backup-restore) · [Güvenlik](https://3m-ui.top/en/guide/security)

Ön uç: **React + Ant Design + Lucide Icons** (`frontend/`), derlendikten sonra tek bir Go ikilisine gömülür.

Sürüm çıktıları: **tamamen statik bağlantılı** (`CGO_ENABLED=0` + modernc SQLite), sistem `libsqlite3` gerekmez, glibc / musl uyumludur.

Tam paketler / Docker: `linux/amd64` · `arm64`. Gelişmiş bağımsız panel ikilisi ayrıca `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x` destekler; uyumlu çekirdeği kendiniz hazırlamalısınız.

## Hızlı başlangıç

İlk kullanım için beş adım yeterlidir; ayrıntılı anlatım [Hızlı başlangıç kılavuzunda](https://3m-ui.top/en/guide/quick-start) yer alır.

1. **Kurulum**: Linux sunucuya (amd64 / arm64, root) SSH ile bağlanın ve aşağıdaki tek adımlı kurulum komutunu çalıştırın.
2. **Paneli açın**: kurulum sonunda `Panel URL`, `Initial administrator` ve `Initial password` yazdırılır. `Panel URL` adresini tarayıcıda açın; adres rastgele bir yol öneki içerir ve kök yol 404 döndürür, bu normaldir. Unutursanız `sudo 3m-ui` çalıştırıp menüden **Access info** seçin.
3. **Oturum açın ve parolayı değiştirin**: `admin` kullanıcısı ve ilk parolayla oturum açın, istendiğinde yeni bir parola belirleyin.
4. **Tek tıkla düğüm oluşturun**: panelin üstündeki tek tıkla düğüm oluşturma kartında tür seçin (VLESS + REALITY önerilir, alan adı ve sertifika gerekmez), adı boş bırakabilirsiniz ve **Create and get link** düğmesine basın. Panel girişi, özel kullanıcıyı ve abonelik bağlantılarını otomatik oluşturur.
5. **İstemciye aktarın**: sonuç penceresinde istemcinizi seçin (Mihomo / Clash, sing-box, v2rayN / v2rayNG vb.), abonelik bağlantısını kopyalayın veya QR kodunu tarayın, ardından düğümü seçip bağlantıyı test edin.

### Bir yapay zeka asistanı kullanın (isteğe bağlı)

ChatGPT, Claude veya Cursor gibi bir yapay zeka asistanınız varsa [yapay zeka kurulum istemini](https://3m-ui.top/en/guide/ai-install-prompt) olduğu gibi yapıştırın: önce salt okunur kontrolleri yapar, resmi betiği çalıştırmadan önce onayınızı bekler, ardından düğüm oluşturma ve istemciye aktarma konusunda size yol gösterir.

> Sayfa açılmıyorsa veya istemci bağlanamıyorsa bulut güvenlik grubunun ve sistem güvenlik duvarının panel portuna (varsayılan TCP `8080`) ve düğümün gerçek portuna izin verdiğinden emin olun (tek tıkla oluşturma `10000–60000` aralığında boş bir port atar; protokole göre TCP/UDP izni verin). Oturum açtıktan sonra sistem ayarlarında panel için HTTPS yapılandırmanız önerilir.

---

## Hızlı kurulum

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Tam kurulum Linux amd64 / arm64 destekler; paneli, sabitlenmiş Mihomo sürümünü ve sistem hizmetini otomatik kurar. İlk yapılandırma ve yönetici parolası program tarafından oluşturulur; mevcut yapılandırma değerleri korunur. Diğer mimariler kendi çekirdekleriyle `--no-mihomo` kullanabilir — bkz. [kurulum notları](https://3m-ui.top/en/guide/install). Sonunda yazdırılan URL, ilk kurulumda rastgele oluşturulan `web_path` önekini içerir (kök yol doğrudan 404 döner); tekrar görmek için `3m-ui` menüsünde **Access info** seçin.

Kurulum sonrası ana çıktı:

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <rastgele, yalnızca bir kez gösterilir; ilk girişte değiştirilmelidir>
```

### Yönetim komutları

`3m-ui` tek yönetim girişidir. Argümansız çalıştırıldığında etkileşimli SSH menüsünü açar, argümanla ilgili alt komutu çalıştırır:

| Komut | Açıklama |
|-------|----------|
| `3m-ui` | Etkileşimli SSH menüsünü aç (hizmetler, güncellemeler, yedek, SSL/ACME, BBR, Geo, güvenlik duvarı, dil, …) |
| `3m-ui status` | Hizmet durumunu, otomatik başlatmayı ve sürümü göster |
| `3m-ui start` / `restart` / `stop` | Hizmeti başlat, yeniden başlat veya durdur |
| `3m-ui enable` / `disable` | Açılışta otomatik başlatmayı aç/kapat |
| `3m-ui logs [-f]` | Son günlükleri göster; `-f` canlı takip eder |
| `3m-ui version` | Sürüm, derleme bilgisi, güncelleme kanalı ve dahili Mihomo'yu göster |
| `3m-ui update [sürüm\|pre]` | En son kararlı sürüme, belirli sürüme veya ön sürüme güncelle |
| `3m-ui channel [stable\|pre] [--update]` | Güncelleme kanalını göster/değiştir, isteğe bağlı hemen güncelle |
| `3m-ui backup` | Hizmeti durdur, tam anlık görüntü oluştur (yapılandırma, veri, sertifikalar, program, hizmet tanımı) ve yeniden başlat |
| `3m-ui restore <snapshot.tar.gz>` | Kurulumu ve verileri anlık görüntüden geri yükle |
| `3m-ui reset-admin` | Yeni rastgele yönetici parolası oluştur; eski oturumlar geçersiz olur |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | Panel erişilemezse SSH kurtarma; listen/SSL ve ilgili ayarları sıfırlar |
| `3m-ui healthcheck` | Yapılandırılmış HTTP/HTTPS panelini sınar |
| `3m-ui config show` | Mevcut `config.yaml` dosyasını göster |
| `3m-ui config port <port>` | Panel portunu değiştir ve yeniden başlat (panel SSL açıksa gerçek dinleme portlarını SSL ayarları yönetir) |
| `3m-ui lang [zh\|en\|auto]` | SSH menüsü dilini ayarla |
| `3m-ui uninstall [--purge]` | Kaldır (`--purge` yapılandırma ve verileri de siler) |
| `3m-ui help` | Komut yardımını göster |

Güncelleme ve kaldırma:

```bash
# Önerilen (kurulumdan sonra)
sudo 3m-ui update
# Sürüm sabitle: sudo 3m-ui update v1.0.6
# Ön sürüm: sudo 3m-ui update pre
# Eski kurulum betiğinden geçişte önce yukarıdaki güncel kurulum komutunu yeniden çalıştırın — yapılandırma ve hesaplar korunur.

sudo 3m-ui uninstall
```

### Yapay zekâ istemiyle kurulum

İstemi ChatGPT / Claude / Cursor veya benzeri bir asistana yapıştırın; sisteminizi (ör. Ubuntu 22.04) ve root SSH erişiminiz olup olmadığını belirtin. Asistan yalnızca resmi betiği çalıştırmaya yardımcı olmalı, bilinmeyen kaynaklardan komutlar uydurmamalıdır. Tam istem ve kullanım notları için [AI kurulum istemi belgesine](../ai-install-prompt.md) bakın.

Uzun metni elle kopyalamak yerine `curl` ile düz metin istemi doğrudan panoya yükleyip yapıştırabilirsiniz:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

İstem yalnızca aşağıdaki resmi tek satırlık komutu yönlendirir; tüm indirmeler `SHA256SUMS` ile doğrulanır:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

İsteğe bağlı test / ön sürüm kanalı (varsayılan değil) için [AI kurulum istemi belgesine](../ai-install-prompt.md) bakın.

---

## Docker ile kurulum

Linux VPS'de sürümdeki `docker-compose.yml` dosyasını indirip aynı dizinde çalıştırın:

```bash
docker compose up -d
docker compose logs 3m-ui
```

İmaj `ghcr.io/kazeyukiro/3m-ui:latest` olup paneli ve sabitlenmiş Mihomo sürümünü içerir; `latest` yalnızca kararlı sürümleri izler. Yapılandırma, rastgele gizli anahtarlar ve yönetici otomatik başlatılır; ilk parola yalnızca ilk başlatmada yazdırılır. Varsayılan olarak host ağı kullanılır — düğüm ekledikten sonra gerçekte kullanılan TCP/UDP portlarını açın. Ayrıca `docker-compose.bridge.yml` (yalnızca `127.0.0.1:8080` eşler; TLS ters proxy ve düğüm port eşlemelerini kendiniz sağlarsınız) ile sürüm sabitleme, sertifika yapılandırması ve geri yükleme notları mevcuttur — bkz. [kurulum belgeleri](https://3m-ui.top/en/guide/install).

---

## Kaynaktan derleme

Node.js ≥ 22.23.4 ve Go 1.26 gerekir. Elle derleme:

```bash
# Ön uç
cd frontend && npm install && npm run build

# Arka uca göm ve derle (amd64 örneği)
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

`Makefile` hedefleri de vardır: `make build` (önce ön uç varlıklarını oluşturur, sonra ana makine için derler), `make build-linux` (tüm resmi Linux mimarileri için tam statik derleme), `make release` (kurulum/güncelleme betiklerini ekler).

Çalışma sırasında makinede uyumlu bir **Mihomo** ikilisi kurulu olmalı ve yapılandırmada yolu belirtilmelidir.

---

## Yapılandırma notları

Varsayılan veri ve yapılandırma yolları:

| Yol | Amaç |
|-----|------|
| `/etc/3m-ui/config.yaml` | Panel yapılandırması |
| `/var/lib/3m-ui/3m-ui.db` | SQLite veritabanı |
| `/var/lib/3m-ui/listener-certs/` | Düğüm kendinden imzalı sertifikaları (**veritabanıyla birlikte yedekleyin**) |
| `/var/lib/3m-ui/mihomo/` | Mihomo çalışma dizini ve `config.yaml` |
| `/var/lib/3m-ui/backups/` | `3m-ui backup` ve güncelleme öncesi anlık görüntüleri |

Sık kullanılan ortam değişkenleri:

| Değişken | Açıklama |
|----------|----------|
| `THREE_M_UI_CONFIG` | Yapılandırma dosyası yolu, varsayılan `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | Veri dizini, varsayılan `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | Panel yol öneki, `server.web_path` değerini geçersiz kılar |
| `PANEL_PORT` / `THREE_M_UI_PORT` | Panel portunu geçersiz kılar (kurulumda başlangıç portu) |
| `THREE_M_UI_CHANNEL` | Kurulum/güncelleme kanalı: `stable` (varsayılan) veya `pre` |
| `THREE_M_UI_REPO` | Sürüm kaynağı `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | `1` ise sürüm kökeni doğrulaması zorunlu olur |
| `THREE_M_UI_MIHOMO_BINARY` | Harici Mihomo çekirdeği yolu |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | Panel bellek sınırı ve GC oranı (düşük RAM'li makinelerde otomatik ayarlanır) |

JWT ve kimlik bilgisi anahtarları ilk başlatmada rastgele oluşturulur (her biri 32 bayt hex); kendiniz girerseniz bağımsız rastgele değerler (≥ 32 bayt) kullanın, belge örneklerini kullanmayın. Kimlik bilgisi anahtarını değiştirdikten sonra şifreli saklanan uzak küme Token'ları için yeniden giriş gerekir.

İlk başlatma 32 karakterlik hex `server.web_path` oluşturur; önek olmadan kök yola erişim 404 döner. Yapılandırmadan değiştirin veya kök yola dönmek için boş bırakın. Panel portu `3m-ui config port <port>` ile değiştirilir; panel HTTPS etkinleştikten sonra gerçek dinleme portlarını panel SSL ayarları belirler ve Ayarlar → SSL bölümünden ayarlanmalıdır. Yeni düğümler varsayılan olarak 10000–60000 arasında rastgele port alır (yüklü düğüm portlarından kaçınır); elle değiştirilebilir veya «rastgele port» düğmesi kullanılabilir.

---

## Mimari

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
     Mihomo (-t doğrula → uygula / geri al)
```

---

## Yedekleme önerileri

`3m-ui backup` (ve her güncelleme) yapılandırma, şifreleme anahtarları, SQLite/WAL, sertifikalar, uygulama verileri, program dosyaları ve hizmet tanımını kapsayan `3m-ui-snapshot-v1` biçiminde bir anlık görüntü oluşturur ve veri dizinindeki `backups/` altında saklar. Elle yapılan yedekler en az şunları içermelidir:

1. `3m-ui.db`
2. `listener-certs/`
3. Panelin `config.yaml` dosyası ve Mihomo yapılandırma dizini

Yalnızca ikili güncellendiğinde sertifikalar mümkünse diskten hydrate edilir; dizin kaybolursa yeniden kendinden imzalanır ve istemcilerin aboneliği tekrar çekmesi gerekir.

---

## Teşekkürler

Aşağıdaki açık kaynak projelere ve topluluklara özel teşekkürler:

- [Mihomo](https://github.com/MetaCubeX/mihomo) — temel proxy motoru ve Listener yapılandırma modeli
- [acme.sh](https://github.com/acmesh-official/acme.sh) — SSH menüsünde sertifika alma/dağıtma/yenileme
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — Listener yapılandırma örnekleri ve protokol başvurusu
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — panel etkileşimi ve işletim fikirleri için referans
- [Gin](https://github.com/gin-gonic/gin) — arka uç HTTP çerçevesi
- [GORM](https://github.com/go-gorm/gorm) — veritabanı ORM'i
- [React](https://github.com/facebook/react) — ön uç temeli
- [Ant Design](https://github.com/ant-design/ant-design) — arayüz bileşenleri
- [Lucide](https://github.com/lucide-icons/lucide) — simgeler (`lucide-react`, `frontend/src/icons.tsx` üzerinden uyarlanmıştır)
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — Mihomo yönlendirme yapılandırması ve sadeleştirilmiş kural referansı
- [echs-top/proxy](https://github.com/echs-top/proxy) — Mihomo kuralları ve proxy grubu referansı
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — kural kümeleri ve mihomo yönlendirme şablonları referansı
- [Zustand](https://github.com/pmndrs/zustand) — ön uç durum yönetimi
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go, Node.js ve tüm açık kaynak topluluğu

Katkıda bulunanlar: [Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## Lisans

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

`226c460` commit'inden itibaren bu proje **GNU General Public License v3.0** altında lisanslıdır. Önceki commit'ler ve yayınlanmış sürümler geri alınamayan **Eclipse Public License 2.0 (EPL-2.0)** kapsamında kalır.

[GNU General Public License v3.0](../../LICENSE)

Üçüncü taraf bileşenler: [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md).

---

## Diller

Tam çeviriler (18 dil): bu sayfanın üstündeki dil bağlantılarına bakın veya ana [README](../../README.md) dosyasını açın.
