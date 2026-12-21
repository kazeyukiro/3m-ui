# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · [日本語](./README.ja.md) · [한국어](./README.ko.md) · [Español](./README.es.md) · [Français](./README.fr.md) · **Deutsch** · [Русский](./README.ru.md) · [Português (Brasil)](./README.pt-BR.md) · [Tiếng Việt](./README.vi.md) · [Bahasa Indonesia](./README.id.md) · [ไทย](./README.th.md) · [Türkçe](./README.tr.md) · [العربية](./README.ar.md) · [हिन्दी](./README.hi.md) · [Polski](./README.pl.md) · [Українська](./README.uk.md)

**Web-Verwaltungsoberfläche für Mihomo-Server**

> **Stabile Version zuerst:** Installation und Updates verwenden standardmäßig nur offizielle Releases. Vorabversionen müssen ausdrücklich gewählt werden. Vollständige Installationspakete und Docker-Images enthalten eine fest gepinnte Mihomo-Version; siehe [Installation, Upgrade und Wiederherstellung](https://3m-ui.top/en/guide/install).

3m-ui ist ein selbst gehostetes Web-Panel zur Verwaltung von Listenern, Benutzern, Abonnements und Laufzeitstatus von [Mihomo](https://github.com/MetaCubeX/mihomo) unter Linux. Panel, Frontend-Ressourcen und SQLite-Treiber werden in ein einzelnes Go-Binary kompiliert; ein externer Datenbankdienst ist nicht nötig.

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> Dokumentation: [https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · Website: [https://3m-ui.top/](https://3m-ui.top/)

---

## Funktionen

| Bereich | Funktionen |
|---------|------------|
| **Knoten** | Listener auf Basis einer Protokoll-Registry: VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC (v4 / v5) / AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS u. a.; Reality (mit Ziel-Scan), selbstsigniertes TLS, mTLS-Clientzertifikate, Ein-Klick-Sammelzertifikate, **Traffic-Multiplikator**, Validierung sich ausschließender Transportfelder |
| **Benutzer & Traffic** | **Ein-Klick-Erstellung** (zufälliger Benutzername/Passwort/UUID, optional Bindung an alle Knoten), Knotenbindung, Traffic-Kontingent, **Abrechnung pro Knoten** (berechnet = tatsächlich × Knoten-Multiplikator), Ablaufdatum, IP-/Abonnement-Abruflimits, Zählung ab erster Nutzung, periodische Verlängerung/Zurücksetzung, Gruppentags, Zusammenführung externer Abonnements, Massenaktionen, Abonnement-Token; **Traffic-Verlaufsdiagramme**, Live-Upload-/Download-Raten, Verlauf pro Benutzer oder global löschen, konfigurierbare Aufbewahrungstage |
| **Abonnements** | Automatische UA-Erkennung für Clash/Mihomo YAML, v2ray Base64 (`?target=v2ray` immer Base64), sing-box JSON; optionales `?target=`; HTML-Abonnementseite (mit Traffic-Trendkarte); TUIC/HY2-Share-Links mit SNI/`allow_insecure` und weiteren Client-Parametern |
| **Konfiguration** | Erzeugen → Prüfen → Anwenden getrennt; bei Fehlern Rollback auf die vorherige `config.yaml` |
| **Telegram** | Warnmeldungen und Verwaltungsbefehle (Token + Chat ID erforderlich) |
| **Cluster** | Remote-Panels registrieren, Health-Checks, Knotenspiegel synchronisieren, Abonnements zusammenführen; **lokale Knoten per Name auswählen und zum Remote pushen** (standardmäßig deaktiviert, Name/Port editierbar); Remote-API-Token werden mit dem Credential-Schlüssel verschlüsselt gespeichert |
| **Sicherheit** | Websitzungen nutzen `HttpOnly`- und `SameSite=Lax`-Cookies (`Secure` unter HTTPS), Schreibanfragen prüfen einen eigenen Header gegen CSRF; API-Clients können Bearer-JWT verwenden; Passwortänderung bei Erstlogin, TOTP-Zwei-Faktor (rotiert die Sitzung beim Ein-/Ausschalten), optional **GitHub OAuth**, zufälliges `web_path`-Präfix, Credential-Verschlüsselung, CORS |
| **Betrieb** | Kern starten/stoppen/aktualisieren, Geo, Panel-SSL/ACME (inkl. DNS-01-Wildcards), Snapshot-Backup und -Wiederherstellung, SSH-Menü, BBR, Firewall-Freigabe, **Cloudflare WARP** Registrierung per Klick (WireGuard/MASQUE YAML) |

### Dokumentation

- [Schnellstart (Einsteiger)](https://3m-ui.top/en/guide/quick-start)
- [Installation, Upgrade und Wiederherstellung](https://3m-ui.top/en/guide/install)
- [Traffic-Verlauf und Live-Raten](https://3m-ui.top/en/guide/traffic-history)
- [Benutzer & Traffic](https://3m-ui.top/en/guide/users-traffic) · [Benutzerlimits](https://3m-ui.top/en/guide/users-limits) · [Traffic pro Knoten und Multiplikator](https://3m-ui.top/en/guide/node-traffic)
- [Panel-SSL / ACME](https://3m-ui.top/en/guide/ssl-cert) · [Knotenzertifikate per Stapel](https://3m-ui.top/en/guide/batch-certificate)
- [Abonnementformate und target](https://3m-ui.top/en/guide/subscription-formats) · [Cluster / Push](https://3m-ui.top/en/guide/cluster) · [Routing](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [SSH-Menü](https://3m-ui.top/en/guide/ssh-menu) · [Backup & Wiederherstellung](https://3m-ui.top/en/guide/backup-restore) · [Sicherheit](https://3m-ui.top/en/guide/security)

Frontend: **React + Ant Design + Lucide Icons** (`frontend/`), nach dem Build in ein einzelnes Go-Binary eingebettet.

Release-Artefakte: **vollständig statisch gelinkt** (`CGO_ENABLED=0` + modernc SQLite), kein System-`libsqlite3` nötig, kompatibel mit glibc / musl.

Vollpakete / Docker: `linux/amd64` · `arm64`. Das erweiterte eigenständige Panel-Binary unterstützt zusätzlich `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x`; dafür muss ein kompatibler Kernel selbst bereitgestellt werden.

## Schnellstart

Für den ersten Einstieg genügen fünf Schritte; die ausführliche Anleitung steht im [Schnellstart-Leitfaden](https://3m-ui.top/en/guide/quick-start).

1. **Installieren**: per SSH auf dem Linux-Server anmelden (amd64 / arm64, root) und den Ein-Befehl-Installationsbefehl unten ausführen.
2. **Panel öffnen**: nach der Installation werden `Panel URL`, `Initial administrator` und `Initial password` ausgegeben. `Panel URL` im Browser öffnen; die Adresse enthält ein zufälliges Pfadpräfix und der Wurzelpfad liefert 404, was normal ist. Bei Verlust `sudo 3m-ui` ausführen und im Menü **Access info** wählen.
3. **Anmelden und Passwort ändern**: mit `admin` und dem Anfangspasswort anmelden und bei Aufforderung ein neues Passwort festlegen.
4. **Knoten per Klick erstellen**: in der Karte zur Ein-Klick-Erstellung oben im Dashboard einen Typ wählen (VLESS + REALITY wird empfohlen, ohne Domain und Zertifikat), den Namen optional leer lassen und auf **Create and get link** klicken. Das Panel erstellt automatisch den Inbound, einen dedizierten Benutzer und Abo-Links.
5. **In den Client importieren**: im Ergebnisfenster den Client auswählen (Mihomo / Clash, sing-box, v2rayN / v2rayNG usw.), den Abo-Link kopieren oder den QR-Code scannen, dann den Knoten auswählen und die Verbindung testen.

### KI-Assistent verwenden (optional)

Wenn Sie einen KI-Assistenten wie ChatGPT, Claude oder Cursor nutzen, fügen Sie ihm den [KI-Installationsprompt](https://3m-ui.top/en/guide/ai-install-prompt) vollständig ein: Er führt zuerst die schreibgeschützten Prüfungen aus, wartet auf Ihre Bestätigung vor dem offiziellen Skript und begleitet Sie beim Erstellen eines Knotens und dem Import in einen Client.

> Falls die Seite nicht öffnet oder der Client sich nicht verbinden kann, prüfen Sie, ob die Cloud-Sicherheitsgruppe und die System-Firewall den Panel-Port (standardmäßig TCP `8080`) und den tatsächlichen Knoten-Port zulassen (die Ein-Klick-Erstellung vergibt einen freien Port zwischen `10000` und `60000`; je nach Protokoll TCP/UDP zulassen). Nach der Anmeldung empfiehlt sich HTTPS für das Panel in den Systemeinstellungen.

---

## Schnellinstallation

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Die vollständige Installation unterstützt Linux amd64 / arm64 und installiert Panel, gepinnte Mihomo-Version und Systemdienst automatisch. Erstkonfiguration und Admin-Passwort werden vom Programm erzeugt; vorhandene Konfigurationswerte bleiben erhalten. Andere Architekturen können `--no-mihomo` mit eigenem Kernel nutzen; siehe [Installationshinweise](https://3m-ui.top/en/guide/install). Die am Ende ausgegebene URL enthält ein bei der Erstinstallation zufällig erzeugtes `web_path`-Präfix (direkter Zugriff auf die Wurzel liefert 404); **Access info** im `3m-ui`-Menü zeigt sie erneut an.

Wesentliche Ausgabe nach der Installation:

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <zufällig, nur einmal angezeigt; muss beim ersten Login geändert werden>
```

### Verwaltungsbefehle

`3m-ui` ist der einheitliche Einstieg. Ohne Argument öffnet es das interaktive SSH-Menü, mit Argumenten führt es den jeweiligen Unterbefehl aus:

| Befehl | Beschreibung |
|--------|--------------|
| `3m-ui` | Interaktives SSH-Menü öffnen (Dienste, Updates, Backup, SSL/ACME, BBR, Geo, Firewall, Sprache, …) |
| `3m-ui status` | Dienststatus, Autostart und Version anzeigen |
| `3m-ui start` / `restart` / `stop` | Dienst starten, neu starten oder stoppen |
| `3m-ui enable` / `disable` | Autostart aktivieren oder deaktivieren |
| `3m-ui logs [-f]` | Letzte Logs anzeigen; `-f` folgt live |
| `3m-ui version` | Version, Build-Infos, Update-Kanal und mitgeliefertes Mihomo anzeigen |
| `3m-ui update [Version\|pre]` | Auf neueste stabile Version, eine bestimmte Version oder Vorabversion aktualisieren |
| `3m-ui channel [stable\|pre] [--update]` | Update-Kanal anzeigen/wechseln, optional sofort aktualisieren |
| `3m-ui backup` | Dienst stoppen, vollständigen Snapshot erstellen (Konfiguration, Daten, Zertifikate, Programm, Dienstdefinition) und wieder starten |
| `3m-ui restore <snapshot.tar.gz>` | Installation und Daten aus einem Snapshot wiederherstellen |
| `3m-ui reset-admin` | Neues zufälliges Admin-Passwort erzeugen; bestehende Sitzungen werden ungültig |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | SSH-Notfallzugriff bei nicht erreichbarem Panel; setzt Listen/SSL usw. zurück |
| `3m-ui healthcheck` | Das konfigurierte HTTP/HTTPS-Panel prüfen |
| `3m-ui config show` | Aktuelle `config.yaml` anzeigen |
| `3m-ui config port <Port>` | Panel-Port ändern und neu starten (bei aktivem Panel-SSL steuern die SSL-Einstellungen das tatsächliche Listen) |
| `3m-ui lang [zh\|en\|auto]` | Sprache des SSH-Menüs festlegen |
| `3m-ui uninstall [--purge]` | Deinstallieren (`--purge` löscht auch Konfiguration und Daten) |
| `3m-ui help` | Befehlsübersicht anzeigen |

Aktualisieren und deinstallieren:

```bash
# Empfohlen (nach der Installation)
sudo 3m-ui update
# Version festlegen: sudo 3m-ui update v1.0.6
# Vorabversion: sudo 3m-ui update pre
# Beim Umstieg von einem älteren Installationsskript zuerst den aktuellen Installationsbefehl oben erneut ausführen; Konfiguration und Konten bleiben erhalten.

sudo 3m-ui uninstall
```

### Installation per KI-Prompt

Kopiere den Prompt in ChatGPT / Claude / Cursor oder einen ähnlichen Assistenten und nenne dein System (z. B. Ubuntu 22.04) sowie ob Root-SSH vorhanden ist. Der Assistent soll nur beim Ausführen des offiziellen Skripts helfen und es nicht in Befehle unbekannter Herkunft umschreiben. Vollständiger Prompt und Hinweise: [KI-Installationsprompt](../ai-install-prompt.md).

Alternativ den Klartext-Prompt direkt per `curl` in die Zwischenablage laden:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

Der Prompt verweist nur auf den offiziellen Einzeiler unten; alle Downloads prüfen `SHA256SUMS`:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Zum optionalen Test-/Vorabversion-Kanal (nicht Standard) siehe [KI-Installationsprompt](../ai-install-prompt.md).

---

## Docker-Installation

Auf einem Linux-VPS `docker-compose.yml` aus dem Release laden und im selben Verzeichnis ausführen:

```bash
docker compose up -d
docker compose logs 3m-ui
```

Das Image ist `ghcr.io/kazeyukiro/3m-ui:latest` mit Panel und gepinnter Mihomo-Version; `latest` folgt nur stabilen Versionen. Konfiguration, Zufallsgeheimnisse und Admin werden automatisch initialisiert; das erste Passwort wird nur beim ersten Start ausgegeben. Standard ist Host-Netzwerk — nach dem Anlegen von Knoten die tatsächlich genutzten TCP/UDP-Ports öffnen. Zusätzlich gibt es `docker-compose.bridge.yml` (mappt nur `127.0.0.1:8080`; eigenen TLS-Reverse-Proxy und Knoten-Portmappings mitbringen) sowie Hinweise zu Versionspinning, Zertifikaten und Wiederherstellung — siehe [Installationsdokumentation](https://3m-ui.top/en/guide/install).

---

## Aus dem Quellcode bauen

Benötigt Node.js ≥ 22.23.4 und Go 1.26. Manueller Build:

```bash
# Frontend
cd frontend && npm install && npm run build

# Backend einbetten und kompilieren (Beispiel amd64)
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

`Makefile`-Ziele stehen ebenfalls bereit: `make build` (Frontend-Assets erzeugen, dann für den Host bauen), `make build-linux` (rein statische Builds für alle offiziellen Linux-Architekturen), `make release` (inkl. Installations-/Update-Skripten).

Zur Laufzeit muss ein kompatibles **Mihomo**-Binary installiert und in der Konfiguration angegeben sein.

---

## Konfigurationshinweise

Standardpfade für Daten und Konfiguration:

| Pfad | Zweck |
|------|-------|
| `/etc/3m-ui/config.yaml` | Panel-Konfiguration |
| `/var/lib/3m-ui/3m-ui.db` | SQLite-Datenbank |
| `/var/lib/3m-ui/listener-certs/` | Selbstsignierte Knotenzertifikate (**zusammen mit der Datenbank sichern**) |
| `/var/lib/3m-ui/mihomo/` | Arbeitsverzeichnis von Mihomo und `config.yaml` |
| `/var/lib/3m-ui/backups/` | Snapshots von `3m-ui backup` und vor Updates |

Häufige Umgebungsvariablen:

| Variable | Beschreibung |
|----------|--------------|
| `THREE_M_UI_CONFIG` | Pfad der Konfigurationsdatei, Standard `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | Datenverzeichnis, Standard `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | Pfadpräfix des Panels, überschreibt `server.web_path` |
| `PANEL_PORT` / `THREE_M_UI_PORT` | Überschreiben den Panel-Port (bei Installation als Anfangswert) |
| `THREE_M_UI_CHANNEL` | Installations-/Update-Kanal: `stable` (Standard) oder `pre` |
| `THREE_M_UI_REPO` | Release-Quelle `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | `1` erzwingt Release-Herkunftsprüfung |
| `THREE_M_UI_MIHOMO_BINARY` | Expliziter Pfad zu externem Mihomo-Kern |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | Speicherobergrenze und GC-Verhältnis des Panels (bei wenig RAM automatisch angepasst) |

JWT- und Credential-Schlüssel werden bei der Erstinitialisierung zufällig erzeugt (je 32 Byte Hex); bei eigener Angabe unabhängige Zufallswerte (≥ 32 Byte) verwenden, keine Doku-Beispiele. Nach Wechsel des Credential-Schlüssels müssen verschlüsselt gespeicherte Remote-Cluster-Token neu angemeldet werden.

Die Erstinitialisierung erzeugt ein 32-stelliges hexadezimales `server.web_path`; Zugriff auf die Wurzel ohne Präfix liefert 404. In der Konfiguration änderbar oder leer setzbar, um die Wurzel wiederherzustellen. Der Panel-Port lässt sich per `3m-ui config port <Port>` ändern; nach Aktivierung von Panel-HTTPS steuern die SSL-Einstellungen die tatsächlichen Listen-Ports (Einstellungen → SSL). Neue Knoten erhalten standardmäßig einen zufälligen Port zwischen 10000 und 60000 (vermeidet bereits geladene Knoten-Ports); manuell änderbar oder über die Schaltfläche „Zufälliger Port“.

---

## Architektur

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
     Mihomo (-t prüfen → anwenden / zurückrollen)
```

---

## Backup-Empfehlungen

`3m-ui backup` (und jedes Update) erstellt einen Snapshot im Format `3m-ui-snapshot-v1` mit Konfiguration, Verschlüsselungsschlüsseln, SQLite/WAL, Zertifikaten, App-Daten, Programmdateien und Dienstdefinition, gespeichert unter `backups/` im Datenverzeichnis. Manuelle Backups sollten mindestens enthalten:

1. `3m-ui.db`
2. `listener-certs/`
3. Panel-`config.yaml` und Mihomo-Konfigurationsverzeichnis

Bei reinem Binary-Update werden Zertifikate möglichst von der Platte hydriert; geht das Verzeichnis verloren, werden sie neu selbstsigniert und Clients müssen das Abonnement neu abrufen.

---

## Danksagung

Besonderer Dank an folgende Open-Source-Projekte und Communities:

- [Mihomo](https://github.com/MetaCubeX/mihomo) — Kern-Proxy-Engine und Listener-Konfigurationsmodell
- [acme.sh](https://github.com/acmesh-official/acme.sh) — Zertifikatsausstellung/-ausrollung/-erneuerung im SSH-Menü
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — Listener-Beispiele und Protokollreferenz
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — Referenz für Panel-Interaktion und Betrieb
- [Gin](https://github.com/gin-gonic/gin) — Backend-HTTP-Framework
- [GORM](https://github.com/go-gorm/gorm) — Datenbank-ORM
- [React](https://github.com/facebook/react) — Frontend-Grundlage
- [Ant Design](https://github.com/ant-design/ant-design) — UI-Komponenten
- [Lucide](https://github.com/lucide-icons/lucide) — Icons (`lucide-react`, angepasst über `frontend/src/icons.tsx`)
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — Referenz für Mihomo-Routing und vereinfachte Regeln
- [echs-top/proxy](https://github.com/echs-top/proxy) — Referenz für Mihomo-Regeln und Proxy-Gruppen
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — Referenz für Regelsätze und mihomo-Routing-Vorlagen
- [Zustand](https://github.com/pmndrs/zustand) — Frontend-State-Management
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go, Node.js und die gesamte Open-Source-Community

Mitwirkende: [Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## Lizenz

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

Ab Commit `226c460` steht dieses Projekt unter der **GNU General Public License v3.0**. Frühere Commits und bereits veröffentlichte Releases bleiben unter der **Eclipse Public License 2.0 (EPL-2.0)** und können nicht widerrufen werden.

[GNU General Public License v3.0](../../LICENSE)

Drittanbieter-Komponenten: [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md).

---

## Sprachen

Vollständige Übersetzungen (18 Sprachen): siehe die Sprachlinks oben oder die Haupt-[README](../../README.md).
