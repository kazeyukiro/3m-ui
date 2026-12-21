# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · [日本語](./README.ja.md) · [한국어](./README.ko.md) · [Español](./README.es.md) · [Français](./README.fr.md) · [Deutsch](./README.de.md) · [Русский](./README.ru.md) · [Português (Brasil)](./README.pt-BR.md) · [Tiếng Việt](./README.vi.md) · [Bahasa Indonesia](./README.id.md) · [ไทย](./README.th.md) · [Türkçe](./README.tr.md) · [العربية](./README.ar.md) · [हिन्दी](./README.hi.md) · **Polski** · [Українська](./README.uk.md)

**Panel internetowy do zarządzania serwerowym Mihomo**

> **Najpierw wydanie stabilne:** instalacja i aktualizacje domyślnie korzystają wyłącznie z oficjalnych wydań. Wydania wstępne wymagają wyraźnego wyboru. Pełne pakiety instalacyjne i obrazy Docker zawierają przypiętą wersję rdzenia Mihomo — zobacz [Instalacja, aktualizacja i odzyskiwanie](https://3m-ui.top/en/guide/install).

3m-ui to samodzielnie hostowany panel internetowy do zarządzania na Linuxie [Mihomo](https://github.com/MetaCubeX/mihomo) — Listenerami, użytkownikami, subskrypcjami i stanem działania. Panel, zasoby frontendu i sterownik SQLite są skompilowane w jeden plik binarny Go, więc zewnętrzna baza danych nie jest potrzebna.

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> Dokumentacja: [https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · Strona: [https://3m-ui.top/](https://3m-ui.top/)

---

## Funkcje

| Obszar | Możliwości |
|------|------|
| **Węzły** | Listenery oparte na rejestrze protokołów: VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC (v4 / v5) / AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS i inne; Reality (ze skanowaniem celów), samopodpisane certyfikaty TLS, certyfikaty klienckie mTLS, certyfikaty zbiorcze jednym kliknięciem, **mnożnik ruchu**, walidacja wzajemnie wykluczających się pól warstwy transportowej |
| **Użytkownicy i ruch** | **Tworzenie jednym kliknięciem** (losowa nazwa użytkownika/hasło/UUID, opcjonalne powiązanie ze wszystkimi węzłami), przypisywanie węzłów, limity ruchu, **rozliczanie osobno dla każdego węzła** (opłata = rzeczywisty ruch × mnożnik węzła), wygaśnięcie, limity IP/pobierania subskrypcji, liczenie od pierwszego użycia, okresowe odnawianie/reset, tagi grup, scalanie zewnętrznych subskrypcji, operacje zbiorcze, tokeny subskrypcji; **wykresy historii ruchu**, bieżące prędkości wysyłania/pobierania, czyszczenie historii dla użytkownika lub globalnie, konfigurowalna liczba dni przechowywania |
| **Subskrypcje** | Automatyczne rozpoznawanie po UA: Clash/Mihomo YAML, v2ray Base64 (`?target=v2ray` zawsze Base64), sing-box JSON; opcjonalne `?target=`; strona HTML subskrypcji (z kartą trendu ruchu); linki udostępniania TUIC/HY2 z parametrami klienta SNI/`allow_insecure` itp. |
| **Konfiguracja** | Generowanie → walidacja → zastosowanie jako osobne etapy; przy błędzie powrót do poprzedniego `config.yaml` |
| **Telegram** | Alerty i polecenia zarządzające (wymaga Token + Chat ID) |
| **Klaster** | Rejestracja zdalnych paneli, sprawdzanie stanu, synchronizacja kopii węzłów, scalanie subskrypcji; **wybieranie lokalnych węzłów po nazwie i wysyłanie** ich na zdalne panele (domyślnie wyłączone, edytowalna nazwa/port); tokeny API zdalnych paneli przechowywane zaszyfrowane kluczem poświadczeń |
| **Bezpieczeństwo** | Sesje internetowe używają ciasteczek `HttpOnly`, `SameSite=Lax` (`Secure` pod HTTPS), a żądania zapisu wymagają niestandardowego nagłówka chroniącego przed CSRF; klienci API mogą używać Bearer JWT; wymuszona zmiana hasła przy pierwszym logowaniu, dwuskładnikowe TOTP (włączenie/wyłączenie zmienia sesję), opcjonalny **GitHub OAuth**, losowy prefiks `web_path`, szyfrowanie poświadczeń, CORS |
| **Eksploatacja** | Start/stop/aktualizacja rdzenia, Geo, SSL/ACME panelu (w tym dzikie certyfikaty DNS-01), kopie migawkowe i przywracanie, menu SSH, BBR, otwieranie portów zapory, rejestracja **Cloudflare WARP** jednym kliknięciem (WireGuard/MASQUE YAML) |

### Dokumentacja

- [Szybki start (dla początkujących)](https://3m-ui.top/en/guide/quick-start)
- [Instalacja, aktualizacja i odzyskiwanie](https://3m-ui.top/en/guide/install)
- [Historia ruchu i bieżące prędkości](https://3m-ui.top/en/guide/traffic-history)
- [Użytkownicy i ruch](https://3m-ui.top/en/guide/users-traffic) · [Limity użytkowników: IP · pobieranie subskrypcji](https://3m-ui.top/en/guide/users-limits) · [Ruch na węzeł i mnożnik](https://3m-ui.top/en/guide/node-traffic)
- [SSL panelu / ACME (HTTP-01, DNS-01 wildcard)](https://3m-ui.top/en/guide/ssl-cert) · [Zbiorcze stosowanie certyfikatów węzłów](https://3m-ui.top/en/guide/batch-certificate)
- [Formaty subskrypcji i target](https://3m-ui.top/en/guide/subscription-formats) · [Klaster / wysyłanie](https://3m-ui.top/en/guide/cluster) · [Routing (subskrypcja klienta + ruch wychodzący serwera)](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [Menu SSH](https://3m-ui.top/en/guide/ssh-menu) · [Kopie zapasowe i przywracanie](https://3m-ui.top/en/guide/backup-restore) · [Bezpieczeństwo](https://3m-ui.top/en/guide/security)

Frontend: **React + Ant Design + Lucide Icons** (`frontend/`), po zbudowaniu osadzany w jednym pliku binarnym Go.

Artefakty wydań: **w pełni statycznie linkowane** (`CGO_ENABLED=0` + modernc SQLite), bez wymogu systemowego `libsqlite3`, zgodne z glibc / musl.

Pełne pakiety instalacyjne / Docker: `linux/amd64` · `arm64`. Zaawansowany samodzielny plik binarny panelu obsługuje dodatkowo `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x`, dla których należy przygotować zgodny rdzeń.

## Szybki start

Na pierwsze uruchomienie wystarczy pięć kroków; pełny przewodnik znajduje się w [Przewodniku szybkiego startu](https://3m-ui.top/en/guide/quick-start).

1. **Instalacja**: połącz się przez SSH z serwerem Linux (amd64 / arm64, uprawnienia root) i wykonaj polecenie instalacji jednym krokiem poniżej.
2. **Otwórz panel**: po zakończeniu instalator wypisuje `Panel URL`, `Initial administrator` i `Initial password`. Otwórz `Panel URL` w przeglądarce; adres zawiera losowy prefiks ścieżki, a ścieżka główna zwraca 404, co jest normalne. Jeśli go zgubisz, uruchom `sudo 3m-ui` i wybierz **Access info** w menu.
3. **Zaloguj się i zmień hasło**: zaloguj się jako `admin` z hasłem początkowym i ustaw nowe hasło zgodnie z monitem.
4. **Utwórz węzeł jednym kliknięciem**: w karcie tworzenia jednym kliknięciem na górze panelu wybierz typ (zalecany VLESS + REALITY, bez domeny i certyfikatu), nazwę możesz zostawić pustą, a następnie kliknij **Create and get link**. Panel automatycznie utworzy inbound, dedykowanego użytkownika i linki subskrypcji.
5. **Zaimportuj do klienta**: w oknie wyniku wybierz swojego klienta (Mihomo / Clash, sing-box, v2rayN / v2rayNG itp.), skopiuj link subskrypcji lub zeskanuj kod QR, wybierz węzeł i przetestuj połączenie.

### Użyj asystenta AI (opcjonalnie)

Jeśli masz asystenta AI, takiego jak ChatGPT, Claude lub Cursor, wklej mu cały [prompt instalacyjny AI](https://3m-ui.top/en/guide/ai-install-prompt): najpierw wykona kontrole tylko do odczytu, poczeka na Twoje potwierdzenie przed uruchomieniem oficjalnego skryptu, a następnie poprowadzi Cię przez tworzenie węzła i import do klienta.

> Jeśli strona się nie otwiera lub klient nie może się połączyć, sprawdź, czy grupa zabezpieczeń chmury i zapora systemowa zezwalają na port panelu (domyślnie TCP `8080`) oraz rzeczywisty port węzła (tworzenie jednym kliknięciem przydziela wolny port z zakresu `10000–60000`; zezwól na TCP/UDP zależnie od protokołu). Po zalogowaniu zaleca się skonfigurowanie HTTPS dla panelu w ustawieniach systemowych.

---

## Szybka instalacja

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Pełna instalacja obsługuje Linux amd64 / arm64 i automatycznie instaluje panel, przypiętą wersję Mihomo oraz usługę systemową. Początkowa konfiguracja i hasło administratora są generowane przez program; istniejące wartości konfiguracji pozostają bez zmian. Na innych architekturach można użyć `--no-mihomo` z własnym rdzeniem — zobacz [szczegóły instalacji](https://3m-ui.top/en/guide/install). Adres wypisany na końcu instalacji zawiera losowy prefiks `web_path` wygenerowany przy pierwszej instalacji (żądanie samego katalogu głównego zwraca 404); aby go przypomnieć, wybierz **Access info** w menu `3m-ui`.

Główne dane wyjściowe po instalacji:

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <random, shown once; must be changed at first login>
```

### Polecenia zarządzające

`3m-ui` to jedno miejsce zarządzania. Bez argumentów otwiera interaktywne menu SSH; z argumentami wykonuje odpowiednie polecenie:

| Polecenie | Opis |
|------|------|
| `3m-ui` | Otwórz interaktywne menu SSH (usługa, aktualizacje, kopia zapasowa, SSL/ACME, BBR, Geo, zapora, język itp.) |
| `3m-ui status` | Pokaż stan usługi, automatyczne uruchamianie i wersję |
| `3m-ui start` / `restart` / `stop` | Uruchom, zrestartuj lub zatrzymaj usługę panelu |
| `3m-ui enable` / `disable` | Włącz lub wyłącz automatyczne uruchamianie usługi przy starcie |
| `3m-ui logs [-f]` | Pokaż ostatnie logi; z `-f` śledź na bieżąco |
| `3m-ui version` | Pokaż wersję, informacje o kompilacji, kanał aktualizacji i wbudowaną wersję Mihomo |
| `3m-ui update [wersja\|pre]` | Zaktualizuj do najnowszego stabilnego wydania, wskazanej wersji lub wydania wstępnego |
| `3m-ui channel [stable\|pre] [--update]` | Pokaż lub zmień kanał aktualizacji, opcjonalnie zaktualizuj od razu |
| `3m-ui backup` | Zatrzymaj usługę i utwórz pełną migawkę (konfiguracja, dane, certyfikaty, program i definicja usługi), następnie uruchom usługę ponownie |
| `3m-ui restore <snapshot.tar.gz>` | Przywróć instalację i dane z migawki |
| `3m-ui reset-admin` | Wygeneruj nowe losowe hasło administratora; istniejące sesje natychmiast tracą ważność |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | Ratunkowe działanie SSH, gdy panel jest niedostępny — resetuje nasłuch/SSL i powiązaną konfigurację |
| `3m-ui healthcheck` | Sprawdź skonfigurowany panel HTTP/HTTPS |
| `3m-ui config show` | Pokaż bieżący `config.yaml` |
| `3m-ui config port <port>` | Zmień port panelu i zrestartuj (przy włączonym SSL panelu rzeczywisty nasłuch kontrolują ustawienia SSL) |
| `3m-ui lang [zh\|en\|auto]` | Ustaw język menu SSH |
| `3m-ui uninstall [--purge]` | Odinstaluj; `--purge` usuwa również konfigurację i dane |
| `3m-ui help` | Pokaż pomoc poleceń |

Aktualizacja i odinstalowanie:

```bash
# Zalecane (po instalacji)
sudo 3m-ui update
# Konkretna wersja: sudo 3m-ui update v1.0.6
# Wydanie wstępne: sudo 3m-ui update pre
# Przy migracji ze starszej wersji skryptu instalacyjnego najpierw ponownie uruchom najnowsze polecenie instalacji powyżej — konfiguracja i konta zostaną zachowane.

sudo 3m-ui uninstall
```

### Instalacja przez prompt AI

Skopiuj prompt do ChatGPT / Claude / Cursor lub podobnego asystenta i podaj swój system (np. Ubuntu 22.04) oraz czy masz dostęp SSH jako root. Asystent powinien tylko pomóc uruchomić oficjalny skrypt i nie przepisywać go na polecenia z nieznanych źródeł. Pełny prompt i wskazówki znajdują się w [dokumentacji promptu instalacyjnego AI](../ai-install-prompt.md).

Zamiast ręcznie kopiować długi tekst, wczytaj prompt prosto do schowka przez `curl`:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

Prompt kieruje wyłącznie do poniższego oficjalnego polecenia one-liner; każde pobieranie weryfikuje `SHA256SUMS`:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Opcjonalny kanał testowy / przedpremierowy (nie domyślny) opisuje [dokumentacja promptu instalacyjnego AI](../ai-install-prompt.md).

---

## Instalacja Docker

Na linuksowym VPS pobierz `docker-compose.yml` z wydania i uruchom w tym samym katalogu:

```bash
docker compose up -d
docker compose logs 3m-ui
```

Obraz to `ghcr.io/kazeyukiro/3m-ui:latest`, zawierający panel i przypiętą wersję Mihomo; `latest` śledzi wyłącznie wydania stabilne. Konfiguracja, losowe klucze i konto administratora są inicjalizowane automatycznie, a pierwsze hasło jest wyświetlane tylko raz przy pierwszym uruchomieniu. Domyślnie używana jest sieć hosta — po dodaniu węzłów otwórz faktycznie używane porty TCP/UDP. Dostępny jest także `docker-compose.bridge.yml` (mapuje tylko `127.0.0.1:8080`; zapewnij własny TLS reverse proxy i mapowanie portów węzłów), a także informacje o przypinaniu wersji, konfiguracji certyfikatów i przywracaniu — zobacz [dokumentację instalacji](https://3m-ui.top/en/guide/install).

---

## Kompilacja ze źródeł

Wymagane są Node.js ≥ 22.23.4 i Go 1.26. Kompilacja ręczna:

```bash
# Frontend
cd frontend && npm install && npm run build

# Osadzenie i kompilacja backendu (przykład amd64)
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

Możesz też użyć `Makefile`: `make build` (najpierw buduje zasoby frontendu, potem kompiluje dla hosta), `make build-linux` (pełne statyczne kompilacje dla wszystkich oficjalnych architektur Linuxa), `make release` (z skryptami instalacji i aktualizacji).

W czasie działania na maszynie musi być zainstalowany zgodny plik binarny **Mihomo**, a jego ścieżka wskazana w konfiguracji.

---

## Konfiguracja — najważniejsze informacje

Domyślne ścieżki danych i konfiguracji:

| Ścieżka | Przeznaczenie |
|------|------|
| `/etc/3m-ui/config.yaml` | Konfiguracja panelu |
| `/var/lib/3m-ui/3m-ui.db` | Baza SQLite |
| `/var/lib/3m-ui/listener-certs/` | Samopodpisane certyfikaty węzłów (**twórz kopie razem z bazą danych**) |
| `/var/lib/3m-ui/mihomo/` | Katalog roboczy Mihomo i `config.yaml` |
| `/var/lib/3m-ui/backups/` | Migawki z `3m-ui backup` i sprzed aktualizacji |

Często używane zmienne środowiskowe:

| Zmienna | Opis |
|------|------|
| `THREE_M_UI_CONFIG` | Ścieżka pliku konfiguracji, domyślnie `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | Katalog danych, domyślnie `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | Prefiks ścieżki panelu, nadpisuje `server.web_path` |
| `PANEL_PORT` / `THREE_M_UI_PORT` | Nadpisanie portu panelu (używany jako początkowy port przy instalacji) |
| `THREE_M_UI_CHANNEL` | Kanał instalacji/aktualizacji: `stable` (domyślny) lub `pre` |
| `THREE_M_UI_REPO` | Źródło wydań `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | Wartość `1` wymusza weryfikację pochodzenia wydania |
| `THREE_M_UI_MIHOMO_BINARY` | Wskaż zewnętrzny plik binarny rdzenia Mihomo |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | Limit pamięci panelu i współczynnik GC (automatycznie przycinane na maszynach z małą pamięcią) |

Klucze JWT / poświadczeń są generowane losowo przy pierwszej inicjalizacji (każdy po 32 bajty w hex); przy samodzielnym wpisywaniu użyj niezależnych losowych wartości (≥ 32 bajtów), a nie przykładów z dokumentacji. Po zmianie klucza poświadczeń zapisane zaszyfrowane tokeny zdalnego klastra wymagają ponownego zalogowania.

Przy pierwszej inicjalizacji generowany jest 32-znakowy hex `server.web_path`; żądanie samego katalogu głównego bez prefiksu zwraca 404. Zmień go w konfiguracji lub ustaw pusty ciąg, aby przywrócić ścieżkę główną. Port panelu można zmienić przez `3m-ui config port <port>`; po włączeniu HTTPS panelu rzeczywisty port nasłuchu zależy od ustawień SSL panelu i należy go zmieniać w „Ustawieniach systemowych → SSL”. Nowe węzły otrzymują losowy port nasłuchu z zakresu 10000–60000 (lekkie losowanie z pominięciem portów już załadowanych węzłów; obsługiwany jest też zakres odwrotny); można go zmienić ręcznie lub przyciskiem „Losowy port”.

---

## Architektura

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

## Zalecenia dotyczące kopii zapasowych

`3m-ui backup` (oraz przed każdą aktualizacją) tworzy migawkę w formacie `3m-ui-snapshot-v1`, obejmującą konfigurację, klucze szyfrowania, SQLite/WAL, certyfikaty, dane aplikacji, pliki programu i definicję usługi, przechowywaną w `backups/` w katalogu danych. Ręcznie warto skopiować przynajmniej:

1. `3m-ui.db`
2. `listener-certs/`
3. Konfigurację panelu `config.yaml` oraz katalog konfiguracji Mihomo

Przy aktualizacji samego pliku binarnego certyfikaty są w miarę możliwości odtwarzane z dysku; jeśli katalog zaginie, zostaną wygenerowane ponownie jako samopodpisane i klienci będą musieli ponownie pobrać subskrypcję.

---

## Podziękowania

Szczególne podziękowania dla tych projektów open source i społeczności:

- [Mihomo](https://github.com/MetaCubeX/mihomo) — główny silnik proxy i model konfiguracji Listenerów
- [acme.sh](https://github.com/acmesh-official/acme.sh) — składanie/wdrażanie/odnawianie certyfikatów w menu SSH
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — przykłady konfiguracji Listenerów i odniesienia protokołów
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — inspiracje w interakcji panelu i podejściu operacyjnym
- [Gin](https://github.com/gin-gonic/gin) — framework HTTP backendu
- [GORM](https://github.com/go-gorm/gorm) — ORM bazy danych
- [React](https://github.com/facebook/react) — podstawa frontendu
- [Ant Design](https://github.com/ant-design/ant-design) — komponenty UI
- [Lucide](https://github.com/lucide-icons/lucide) — ikony (`lucide-react`, adaptowane przez `frontend/src/icons.tsx`)
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — inspiracje dla konfiguracji routingu Mihomo i lekkich reguł
- [echs-top/proxy](https://github.com/echs-top/proxy) — inspiracje dla reguł Mihomo i schematów grup proxy
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — inspiracje dla zestawów reguł i szablonów routingu mihomo
- [Zustand](https://github.com/pmndrs/zustand) — zarządzanie stanem frontendu
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go, Node.js i cała społeczność open source

Współtwórcy: [Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## Licencja

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

Od commita `226c460` projekt jest objęty licencją **GNU General Public License v3.0**. Wcześniejsze commity i już opublikowane wydania pozostają objęte licencją **Eclipse Public License 2.0 (EPL-2.0)**, która nie może zostać odwołana.

[GNU General Public License v3.0](../../LICENSE)

Komponenty zewnętrzne: [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md).

---

## Języki

Pełne tłumaczenia (18 języków): zobacz linki językowe na górze tej strony lub otwórz główny [README](../../README.md).
