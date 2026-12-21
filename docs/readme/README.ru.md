# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · [日本語](./README.ja.md) · [한국어](./README.ko.md) · [Español](./README.es.md) · [Français](./README.fr.md) · [Deutsch](./README.de.md) · **Русский** · [Português (Brasil)](./README.pt-BR.md) · [Tiếng Việt](./README.vi.md) · [Bahasa Indonesia](./README.id.md) · [ไทย](./README.th.md) · [Türkçe](./README.tr.md) · [العربية](./README.ar.md) · [हिन्दी](./README.hi.md) · [Polski](./README.pl.md) · [Українська](./README.uk.md)

**Веб-панель управления сервером Mihomo**

> **Сначала стабильная версия:** установка и обновление по умолчанию используют только официальные Release. Предварительные версии нужно выбирать явно. Полные установочные пакеты и Docker-образы содержат зафиксированную версию Mihomo; подробнее см. [Установка, обновление и восстановление](https://3m-ui.top/en/guide/install).

3m-ui — это самостоятельно размещаемая веб-панель для управления слушателями (Listener), пользователями, подписками и состоянием работы [Mihomo](https://github.com/MetaCubeX/mihomo) в Linux. Панель, ресурсы фронтенда и драйвер SQLite компилируются в один Go-бинарник, поэтому внешняя служба базы данных не нужна.

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> Документация: [https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · Сайт: [https://3m-ui.top/](https://3m-ui.top/)

---

## Возможности

| Раздел | Возможности |
|--------|-------------|
| **Узлы** | Listener на основе реестра протоколов: VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC (v4 / v5) / AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS и др.; Reality (с подбором цели), самоподписанный TLS, клиентские сертификаты mTLS, пакетные сертификаты в один клик, **множитель трафика**, проверка взаимоисключающих полей транспорта |
| **Пользователи и трафик** | **Создание в один клик** (случайные имя/пароль/UUID, опциональная привязка ко всем узлам), привязка узлов, лимит трафика, **учёт по каждому узлу** (списание = фактический × множитель узла), срок действия, ограничения по IP/запросам подписки, отсчёт с первого использования, периодическое продление/сброс, групповые теги, объединение внешних подписок, массовые операции, токен подписки; **графики истории трафика**, скорость отдачи/загрузки в реальном времени, очистка истории по пользователю или полностью, настраиваемый срок хранения |
| **Подписки** | Автоопределение по UA: Clash/Mihomo YAML, v2ray Base64 (`?target=v2ray` всегда Base64), sing-box JSON; опциональный `?target=`; HTML-страница подписки (с карточкой динамики трафика); ссылки TUIC/HY2 с SNI/`allow_insecure` и другими клиентскими параметрами |
| **Конфигурация** | Генерация → проверка → применение раздельно; при ошибке — откат к предыдущему `config.yaml` |
| **Telegram** | Уведомления и команды управления (нужны Token + Chat ID) |
| **Кластер** | Регистрация удалённых панелей, health-check, синхронизация зеркал узлов, объединение подписок; **выбор локальных узлов по имени и отправка** на удалённую панель (по умолчанию отключены, имя/порт можно менять); удалённые API-токены хранятся зашифрованными ключом учётных данных |
| **Безопасность** | Веб-сессии на cookie `HttpOnly`, `SameSite=Lax` (с `Secure` по HTTPS), для записи проверяется собственный заголовок против CSRF; API-клиенты могут использовать Bearer JWT; обязательная смена пароля при первом входе, TOTP-двухфакторка (ротация сессии при включении/выключении), опциональный **GitHub OAuth**, случайный префикс `web_path`, шифрование учётных данных, CORS |
| **Эксплуатация** | Запуск/остановка/обновление ядра, Geo, SSL/ACME панели (включая DNS-01 wildcard), резервные снимки и восстановление, SSH-меню, BBR, открытие портов в фаерволе, **Cloudflare WARP** в один клик (WireGuard/MASQUE YAML) |

### Документация

- [Быстрый старт (для начинающих)](https://3m-ui.top/en/guide/quick-start)
- [Установка, обновление и восстановление](https://3m-ui.top/en/guide/install)
- [История трафика и скорость в реальном времени](https://3m-ui.top/en/guide/traffic-history)
- [Пользователи и трафик](https://3m-ui.top/en/guide/users-traffic) · [Ограничения](https://3m-ui.top/en/guide/users-limits) · [Трафик по узлам и множитель](https://3m-ui.top/en/guide/node-traffic)
- [SSL / ACME панели](https://3m-ui.top/en/guide/ssl-cert) · [Пакетные сертификаты узлов](https://3m-ui.top/en/guide/batch-certificate)
- [Форматы подписок и target](https://3m-ui.top/en/guide/subscription-formats) · [Кластер / отправка](https://3m-ui.top/en/guide/cluster) · [Маршрутизация](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [SSH-меню](https://3m-ui.top/en/guide/ssh-menu) · [Резервное копирование и восстановление](https://3m-ui.top/en/guide/backup-restore) · [Безопасность](https://3m-ui.top/en/guide/security)

Фронтенд: **React + Ant Design + Lucide Icons** (`frontend/`), после сборки встраивается в единый Go-бинарник.

Артефакты релиза: **полностью статическая компоновка** (`CGO_ENABLED=0` + modernc SQLite), системный `libsqlite3` не нужен, совместимо с glibc / musl.

Полные пакеты / Docker: `linux/amd64` · `arm64`. Отдельный расширенный бинарник панели также поддерживает `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x` — совместимое ядро нужно подготовить самостоятельно.

## Быстрый старт

Для первого запуска достаточно пяти шагов; подробное руководство — в [документации быстрого старта](https://3m-ui.top/en/guide/quick-start).

1. **Установка**: подключитесь по SSH к Linux-серверу (amd64 / arm64, права root) и выполните команду установки в одно действие ниже.
2. **Открыть панель**: после установки выводятся `Panel URL`, `Initial administrator` и `Initial password`. Откройте `Panel URL` в браузере; адрес содержит случайный префикс пути, а корневой путь возвращает 404 — это нормально. Если адрес забыт, выполните `sudo 3m-ui` и выберите **Access info** в меню.
3. **Вход и смена пароля**: войдите как `admin` с начальным паролем и задайте новый пароль по запросу.
4. **Создать узел в один клик**: в карточке создания узла в один клик вверху панели выберите тип (рекомендуется VLESS + REALITY, домен и сертификат не нужны), имя можно оставить пустым и нажать **Create and get link**. Панель автоматически создаст входящий узел, отдельного пользователя и ссылки подписки.
5. **Импорт в клиент**: в окне результата выберите клиент (Mihomo / Clash, sing-box, v2rayN / v2rayNG и т. д.), скопируйте ссылку подписки или отсканируйте QR-код, затем выберите узел и проверьте соединение.

### Использовать ИИ-помощника (необязательно)

Если у вас есть ИИ-помощник, например ChatGPT, Claude или Cursor, вставьте в него [ИИ-подсказку для установки](https://3m-ui.top/en/guide/ai-install-prompt) целиком: сначала он выполнит проверки только на чтение, дождётся вашего подтверждения перед запуском официального скрипта и проведёт вас через создание узла и импорт в клиент.

> Если страница не открывается или клиент не подключается, проверьте, что группа безопасности облака и системный брандмауэр разрешают порт панели (по умолчанию TCP `8080`) и фактический порт узла (создание в один клик выделяет свободный порт в диапазоне `10000–60000`; разрешите TCP/UDP по требованиям протокола). После входа рекомендуется настроить HTTPS для панели в системных настройках.

---

## Быстрая установка

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Полная установка поддерживает Linux amd64 / arm64 и автоматически устанавливает панель, зафиксированную версию Mihomo и системную службу. Первичная конфигурация и пароль администратора генерируются программой; существующие значения сохраняются. Для других архитектур можно использовать `--no-mihomo` с собственным ядром — см. [подробную установку](https://3m-ui.top/en/guide/install). Выводимый в конце адрес содержит случайный префикс `web_path`, созданный при первой установке (обращение к корню возвращает 404); посмотреть его снова можно через **Access info** в меню `3m-ui`.

Основной вывод после установки:

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <случайный, показывается один раз; обязательная смена при первом входе>
```

### Команды управления

`3m-ui` — единая точка входа. Без аргументов открывает интерактивное SSH-меню, с аргументами выполняет соответствующую подкоманду:

| Команда | Описание |
|---------|----------|
| `3m-ui` | Открыть интерактивное SSH-меню (службы, обновления, бэкап, SSL/ACME, BBR, Geo, фаервол, язык, …) |
| `3m-ui status` | Показать статус службы, автозапуск и версию |
| `3m-ui start` / `restart` / `stop` | Запустить, перезапустить или остановить службу |
| `3m-ui enable` / `disable` | Включить или отключить автозапуск |
| `3m-ui logs [-f]` | Показать последние логи; `-f` — следить в реальном времени |
| `3m-ui version` | Показать версию, сведения о сборке, канал обновлений и встроенный Mihomo |
| `3m-ui update [версия\|pre]` | Обновить до последней стабильной, указанной версии или pre |
| `3m-ui channel [stable\|pre] [--update]` | Посмотреть/сменить канал обновлений, при желании сразу обновиться |
| `3m-ui backup` | Остановить службу, создать полный снимок (конфигурация, данные, сертификаты, программа, описание службы) и запустить обратно |
| `3m-ui restore <snapshot.tar.gz>` | Восстановить установку и данные из снимка |
| `3m-ui reset-admin` | Сгенерировать новый случайный пароль администратора; старые сессии становятся недействительными |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | Аварийное восстановление по SSH при недоступной панели; сброс listen/SSL и т. п. |
| `3m-ui healthcheck` | Проверить настроенную HTTP/HTTPS панель |
| `3m-ui config show` | Показать текущий `config.yaml` |
| `3m-ui config port <порт>` | Сменить порт панели и перезапустить (при включённом SSL панели реальными портами управляют настройки SSL) |
| `3m-ui lang [zh\|en\|auto]` | Задать язык SSH-меню |
| `3m-ui uninstall [--purge]` | Удалить (`--purge` также удаляет конфигурацию и данные) |
| `3m-ui help` | Показать справку по командам |

Обновление и удаление:

```bash
# Рекомендуется (после установки)
sudo 3m-ui update
# Зафиксировать версию: sudo 3m-ui update v1.0.6
# Предварительная версия: sudo 3m-ui update pre
# При миграции со старого установочного скрипта сначала заново выполните актуальную команду установки выше — конфигурация и аккаунты сохранятся.

sudo 3m-ui uninstall
```

### Установка через ИИ-подсказку

Скопируйте подсказку в ChatGPT / Claude / Cursor или другого ассистента и укажите систему (например, Ubuntu 22.04) и наличие root SSH. Ассистент должен помогать только запускать официальный скрипт и не переписывать его в команды из неизвестных источников. Полная подсказка и инструкции — в [документации ИИ-подсказки](../ai-install-prompt.md).

Также можно загрузить текстовую подсказку прямо в буфер обмена через `curl`:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

Подсказка ведёт только к официальной однострочной команде ниже; все загрузки проверяются по `SHA256SUMS`:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Для необязательного тестового/pre-канала (не по умолчанию) см. [документацию ИИ-подсказки](../ai-install-prompt.md).

---

## Установка через Docker

На Linux VPS скачайте `docker-compose.yml` из релиза и выполните в том же каталоге:

```bash
docker compose up -d
docker compose logs 3m-ui
```

Образ `ghcr.io/kazeyukiro/3m-ui:latest` содержит панель и зафиксированную версию Mihomo; `latest` следует только стабильным версиям. Конфигурация, случайные секреты и администратор инициализируются автоматически, первый пароль выводится только при первом запуске. По умолчанию используется host-сеть — после добавления узлов откройте реально используемые TCP/UDP-порты. Также есть `docker-compose.bridge.yml` (пробрасывает только `127.0.0.1:8080`; TLS-реверс-прокси и порты узлов настраиваются самостоятельно) и описания фиксации версии, сертификатов и восстановления — см. [документацию по установке](https://3m-ui.top/en/guide/install).

---

## Сборка из исходного кода

Требуются Node.js ≥ 22.23.4 и Go 1.26. Ручная сборка:

```bash
# Фронтенд
cd frontend && npm install && npm run build

# Встроить и собрать бэкенд (пример amd64)
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

Также есть цели `Makefile`: `make build` (сначала ресурсы фронтенда, затем сборка под хост), `make build-linux` (полностью статическая сборка для всех официальных Linux-архитектур), `make release` (дополнительно скрипты установки и обновления).

Во время работы нужен совместимый бинарник **Mihomo**, установленный на машине и указанный в конфигурации.

---

## Ключевые настройки

Пути по умолчанию:

| Путь | Назначение |
|------|------------|
| `/etc/3m-ui/config.yaml` | Конфигурация панели |
| `/var/lib/3m-ui/3m-ui.db` | База SQLite |
| `/var/lib/3m-ui/listener-certs/` | Самоподписанные сертификаты узлов (**копируйте вместе с базой**) |
| `/var/lib/3m-ui/mihomo/` | Рабочий каталог Mihomo и `config.yaml` |
| `/var/lib/3m-ui/backups/` | Снимки от `3m-ui backup` и перед обновлениями |

Частые переменные окружения:

| Переменная | Описание |
|------------|----------|
| `THREE_M_UI_CONFIG` | Путь к конфигурации, по умолчанию `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | Каталог данных, по умолчанию `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | Префикс пути панели, переопределяет `server.web_path` |
| `PANEL_PORT` / `THREE_M_UI_PORT` | Переопределяют порт панели (при установке — начальный порт) |
| `THREE_M_UI_CHANNEL` | Канал установки/обновлений: `stable` (по умолчанию) или `pre` |
| `THREE_M_UI_REPO` | Источник релизов `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | `1` требует проверки происхождения релиза |
| `THREE_M_UI_MIHOMO_BINARY` | Явный путь к внешнему ядру Mihomo |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | Лимит памяти панели и коэффициент GC (автонастройка на машинах с малым RAM) |

JWT- и credential-ключи генерируются случайно при первой инициализации (по 32 байта в hex); при ручном задании используйте независимые случайные значения (≥ 32 байт), а не примеры из документации. После смены credential-ключа ранее сохранённые зашифрованные токены удалённого кластера потребуют повторного входа.

Первая инициализация создаёт 32-символьный hex-префикс `server.web_path`; обращение к корню без префикса возвращает 404. Его можно изменить в конфигурации или очистить для возврата к корню. Порт панели меняется через `3m-ui config port <порт>`; после включения HTTPS панели реальными портами управляют настройки SSL, менять их следует в разделе «Настройки → SSL». Новые узлы по умолчанию получают случайный порт 10000–60000 (без уже загруженных портов узлов); его можно изменить вручную или кнопкой «случайный порт».

---

## Архитектура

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
     Mihomo (-t проверка → применить / откатить)
```

---

## Рекомендации по резервному копированию

`3m-ui backup` (и каждое обновление) создаёт снимок в формате `3m-ui-snapshot-v1`, включающий конфигурацию, ключи шифрования, SQLite/WAL, сертификаты, данные приложения, файлы программы и описание службы; хранится в `backups/` каталога данных. При ручном копировании сохраните как минимум:

1. `3m-ui.db`
2. `listener-certs/`
3. `config.yaml` панели и каталог конфигурации Mihomo

При обновлении только бинарника сертификаты по возможности восстанавливаются с диска; если каталог потерян, они создаются заново самоподписанными, и клиентам нужно заново получить подписку.

---

## Благодарности

Особая благодарность следующим открытым проектам и сообществам:

- [Mihomo](https://github.com/MetaCubeX/mihomo) — ядро прокси и модель конфигурации Listener
- [acme.sh](https://github.com/acmesh-official/acme.sh) — выпуск/развёртывание/продление сертификатов в SSH-меню
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — примеры конфигурации Listener и справка по протоколам
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — ориентир по интерфейсу и эксплуатации панели
- [Gin](https://github.com/gin-gonic/gin) — HTTP-фреймворк бэкенда
- [GORM](https://github.com/go-gorm/gorm) — ORM для базы данных
- [React](https://github.com/facebook/react) — основа фронтенда
- [Ant Design](https://github.com/ant-design/ant-design) — UI-компоненты
- [Lucide](https://github.com/lucide-icons/lucide) — иконки (`lucide-react`, адаптированы в `frontend/src/icons.tsx`)
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — ориентир по маршрутизации и упрощённым правилам Mihomo
- [echs-top/proxy](https://github.com/echs-top/proxy) — ориентир по правилам и группам прокси Mihomo
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — ориентир по наборам правил и шаблонам маршрутизации mihomo
- [Zustand](https://github.com/pmndrs/zustand) — управление состоянием фронтенда
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go, Node.js и всему сообществу открытого исходного кода

Участники: [Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## Лицензия

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

Начиная с коммита `226c460`, проект распространяется под **GNU General Public License v3.0**. Более ранние коммиты и уже опубликованные релизы остаются под **Eclipse Public License 2.0 (EPL-2.0)**, которая не может быть отозвана.

[GNU General Public License v3.0](../../LICENSE)

Сторонние компоненты: [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md).

---

## Языки

Полные переводы (18 языков): смотрите ссылки на языки вверху или откройте основной [README](../../README.md).
