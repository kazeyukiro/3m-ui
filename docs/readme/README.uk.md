# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · [日本語](./README.ja.md) · [한국어](./README.ko.md) · [Español](./README.es.md) · [Français](./README.fr.md) · [Deutsch](./README.de.md) · [Русский](./README.ru.md) · [Português (Brasil)](./README.pt-BR.md) · [Tiếng Việt](./README.vi.md) · [Bahasa Indonesia](./README.id.md) · [ไทย](./README.th.md) · [Türkçe](./README.tr.md) · [العربية](./README.ar.md) · [हिन्दी](./README.hi.md) · [Polski](./README.pl.md) · **Українська**

**Веб-панель керування серверним Mihomo**

> **Спершу стабільні версії:** за замовчуванням встановлення та оновлення використовують лише офіційні релізи. Передвипуски потребують явного вибору. Повні пакунки встановлення та Docker-образи містять зафіксовану версію ядра Mihomo — див. [Встановлення, оновлення та відновлення](https://3m-ui.top/en/guide/install).

3m-ui — це самостійно розміщена веб-панель для керування на Linux [Mihomo](https://github.com/MetaCubeX/mihomo): Listener-ами, користувачами, підписками та станом роботи. Панель, ресурси фронтенду та драйвер SQLite скомпільовані в один бінарний файл Go, тож зовнішня база даних не потрібна.

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> Документація: [https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · Сайт: [https://3m-ui.top/](https://3m-ui.top/)

---

## Можливості

| Розділ | Можливості |
|------|------|
| **Вузли** | Listener-и на базі реєстру протоколів: VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC (v4 / v5) / AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / HTTP / SOCKS тощо; Reality (із скануванням цілей), самопідписані TLS-сертифікати, клієнтські сертифікати mTLS, пакетні сертифікати одним кліком, **множник трафіку**, перевірка взаємовиключних полів транспортного рівня |
| **Користувачі та трафік** | **Створення одним кліком** (випадкові ім'я користувача/пароль/UUID, опційна прив'язка до всіх вузлів), прив'язка вузлів, ліміти трафіку, **облік окремо за вузлами** (оплата = фактичний трафік × множник вузла), термін дії, обмеження IP/викачування підписки, облік від першого використання, періодичне поновлення/скидання, теги груп, об'єднання зовнішніх підписок, пакетні дії, токени підписок; **графіки історії трафіку**, поточна швидкість відправлення/завантаження, очищення історії для користувача або глобально, налаштовувана кількість днів зберігання |
| **Підписки** | Автоматичне визначення за UA: Clash/Mihomo YAML, v2ray Base64 (`?target=v2ray` завжди Base64), sing-box JSON; опційний `?target=`; HTML-сторінка підписки (з карткою тренду трафіку); посилання TUIC/HY2 із параметрами клієнта SNI/`allow_insecure` тощо |
| **Конфігурація** | Генерація → перевірка → застосування окремими етапами; у разі помилки відкат до попереднього `config.yaml` |
| **Telegram** | Сповіщення та команди керування (потрібні Token + Chat ID) |
| **Кластер** | Реєстрація віддалених панелей, перевірка стану, синхронізація копій вузлів, об'єднання підписок; **вибір локальних вузлів за назвою та надсилання** на віддалені панелі (типово вимкнено, назва/порт редагуються); токени API віддалених панелей зберігаються зашифрованими ключем облікових даних |
| **Безпека** | Вебсесії використовують cookie `HttpOnly`, `SameSite=Lax` (`Secure` під HTTPS), а запити запису перевіряють власний заголовок для захисту від CSRF; API-клієнти можуть використовувати Bearer JWT; обов'язкова зміна пароля при першому вході, двіфакторна автентифікація TOTP (увімкнення/вимкнення змінює сесію), опційний **GitHub OAuth**, випадковий префікс `web_path`, шифрування облікових даних, CORS |
| **Експлуатація** | Запуск/зупинка/оновлення ядра, Geo, SSL/ACME панелі (з включно DNS-01 wildcard), знімки та відновлення, SSH-меню, BBR, відкриття портів брандмауера, реєстрація **Cloudflare WARP** одним кліком (WireGuard/MASQUE YAML) |

### Документація

- [Швидкий старт (для початківців)](https://3m-ui.top/en/guide/quick-start)
- [Встановлення, оновлення та відновлення](https://3m-ui.top/en/guide/install)
- [Історія трафіку та поточна швидкість](https://3m-ui.top/en/guide/traffic-history)
- [Користувачі та трафік](https://3m-ui.top/en/guide/users-traffic) · [Обмеження користувачів: IP · викачування підписки](https://3m-ui.top/en/guide/users-limits) · [Трафік за вузлами та множник](https://3m-ui.top/en/guide/node-traffic)
- [SSL панелі / ACME (HTTP-01, DNS-01 wildcard)](https://3m-ui.top/en/guide/ssl-cert) · [Пакетне застосування сертифікатів вузлів](https://3m-ui.top/en/guide/batch-certificate)
- [Формати підписок і target](https://3m-ui.top/en/guide/subscription-formats) · [Кластер / надсилання](https://3m-ui.top/en/guide/cluster) · [Маршрутизація (клієнтська підписка + вихід сервера)](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [SSH-меню](https://3m-ui.top/en/guide/ssh-menu) · [Резервні копії та відновлення](https://3m-ui.top/en/guide/backup-restore) · [Безпека](https://3m-ui.top/en/guide/security)

Фронтенд: **React + Ant Design + Lucide Icons** (`frontend/`), після збірки вбудовується в один бінарний файл Go.

Артефакти релізів: **повністю статично зв'язані** (`CGO_ENABLED=0` + modernc SQLite), без потреби в системному `libsqlite3`, сумісні з glibc / musl.

Повні пакунки встановлення / Docker: `linux/amd64` · `arm64`. Розширений автономний бінарний файл панелі додатково підтримує `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x`, для яких потрібно підготувати сумісне ядро самостійно.

## Швидкий старт

Для першого запуску достатньо п’яти кроків; повний посібник — у [Посібнику швидкого старту](https://3m-ui.top/en/guide/quick-start).

1. **Встановлення**: підключіться через SSH до сервера Linux (amd64 / arm64, права root) і виконайте команду встановлення в одну дію нижче.
2. **Відкрийте панель**: після завершення виводяться `Panel URL`, `Initial administrator` і `Initial password`. Відкрийте `Panel URL` у браузері; адреса має випадковий префікс шляху, а кореневий шлях повертає 404 — це нормально. Якщо адресу забуто, виконайте `sudo 3m-ui status`.
3. **Увійдіть і змініть пароль**: увійдіть як `admin` з початковим паролем і встановіть новий пароль за запитом.
4. **Створіть вузол одним кліком**: у картці створення вузла одним кліком угорі панелі виберіть тип (рекомендовано VLESS + REALITY, домен і сертифікат не потрібні), ім’я можна залишити порожнім і натиснути **Create and get link**. Панель автоматично створить вхідний вузол, окремого користувача та посилання підписки.
5. **Імпортуйте в клієнт**: у вікні результату виберіть клієнт (Mihomo / Clash, sing-box, v2rayN / v2rayNG тощо), скопіюйте посилання підписки або відскануйте QR-код, потім виберіть вузол і перевірте з’єднання.

> Якщо сторінка не відкривається або клієнт не підключається, перевірте, чи група безпеки хмари та системний брандмауер дозволяють порт панелі (типово TCP `8080`) і фактичний порт вузла (створення одним кліком виділяє вільний порт у діапазоні `10000–60000`; дозвольте TCP/UDP залежно від протоколу). Після входу рекомендовано налаштувати HTTPS для панелі в системних налаштуваннях.

---

## Швидке встановлення

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Повне встановлення підтримує Linux amd64 / arm64 і автоматично встановлює панель, зафіксовану версію Mihomo та системну службу. Початкову конфігурацію та пароль адміністратора генерує програма; наявні значення конфігурації зберігаються. На інших архітектурах можна використати `--no-mihomo` із власним ядром — див. [докладні інструкції зі встановлення](https://3m-ui.top/en/guide/install). Адреса, виведена наприкінці встановлення, містить випадковий префікс `web_path`, згенерований під час першого встановлення (запит до самого кореня повертає 404); щоб згадати її, виконайте `3m-ui status`.

Основне виведення після встановлення:

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <random, shown once; must be changed at first login>
```

### Команди керування

`3m-ui` — єдина точка керування. Без аргументів відкриває інтерактивне SSH-меню; з аргументами виконує відповідну підкоманду:

| Команда | Опис |
|------|------|
| `3m-ui` | Відкрити інтерактивне SSH-меню (служба, оновлення, резервна копія, SSL/ACME, BBR, Geo, брандмауер, мова тощо) |
| `3m-ui status` | Показати стан служби, версію та адресу панелі |
| `3m-ui start` / `restart` / `stop` | Запустити, перезапустити або зупинити службу панелі |
| `3m-ui enable` / `disable` | Увімкнути або вимкнути автозапуск служби під час завантаження |
| `3m-ui logs [-f]` | Показати останні логи; з `-f` слідкувати в реальному часі |
| `3m-ui version` | Показати версію, дані збірки, канал оновлень і вбудовану версію Mihomo |
| `3m-ui update [версія\|pre]` | Оновити до останньої стабільної версії, вказаної версії або передвипуску |
| `3m-ui channel [stable\|pre] [--update]` | Показати або змінити канал оновлень, за потреби одразу оновити |
| `3m-ui backup` | Зупинити службу та створити повний знімок (конфігурація, дані, сертифікати, програма та визначення служби), потім відновити службу |
| `3m-ui restore <snapshot.tar.gz>` | Відновити встановлення та дані зі знімка |
| `3m-ui reset-admin` | Згенерувати новий випадковий пароль адміністратора; наявні сесії одразу стають недійсними |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | Аварійне відновлення через SSH, коли панель недоступна — скидає налаштування прослуховування/SSL тощо |
| `3m-ui healthcheck` | Перевірити налаштовану HTTP/HTTPS панель |
| `3m-ui config show` | Показати поточний `config.yaml` |
| `3m-ui config port <порт>` | Змінити порт панелі й перезапустити (якщо ввімкнено SSL панелі, фактичним прослуховуванням керують налаштування SSL) |
| `3m-ui lang [zh\|en\|auto]` | Встановити мову SSH-меню |
| `3m-ui uninstall [--purge]` | Видалити; `--purge` також видаляє конфігурацію та дані |
| `3m-ui help` | Показати довідку команд |

Оновлення та видалення:

```bash
# Рекомендовано (після встановлення)
sudo 3m-ui update
# Конкретна версія: sudo 3m-ui update v1.0.6
# Передвипуск: sudo 3m-ui update pre
# Під час переходу зі старого скрипту встановлення спершу повторно виконайте наведену вище команду останнього встановлення — конфігурація та облікові записи збережуться.

sudo 3m-ui uninstall
```

### Встановлення за допомогою AI-промпту

Скопіюйте промпт у ChatGPT / Claude / Cursor або подібного помічника та вкажіть свою систему (наприклад, Ubuntu 22.04) і чи є доступ SSH від root. Помічник має лише допомагати виконати офіційний скрипт і не переписувати його в команди з невідомих джерел. Повний промпт і вказівки — у [документації AI-промпту для встановлення](../ai-install-prompt.md).

Замість ручного копіювання великого тексту завантажте промпт просто в буфер обміну через `curl`:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

Промпт спрямовує лише до офіційного однорядкового скрипту нижче; кожне завантаження перевіряється за `SHA256SUMS`:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Опційний тестовий / передвипусковий канал (не типовий) описано в [документації AI-промпту для встановлення](../ai-install-prompt.md).

---

## Встановлення через Docker

На Linux VPS завантажте `docker-compose.yml` з релізу та виконайте в тому самому каталозі:

```bash
docker compose up -d
docker compose logs 3m-ui
```

Образ — `ghcr.io/kazeyukiro/3m-ui:latest`, містить панель і зафіксовану версію Mihomo; `latest` відстежує лише стабільні релізи. Конфігурація, випадкові ключі та обліковий запис адміністратора ініціалізуються автоматично, а перший пароль виводиться лише один раз під час першого запуску. Типово використовується мережа host — після додавання вузлів відкрийте фактично використовувані порти TCP/UDP. Також доступний `docker-compose.bridge.yml` (мапиться лише `127.0.0.1:8080`; TLS-реверс-проксі та маппінг портів вузлів потрібно забезпечити самостійно), а також відомості про фіксацію версій, налаштування сертифікатів і відновлення — див. [документацію встановлення](https://3m-ui.top/en/guide/install).

---

## Збірка з вихідного коду

Потрібні Node.js ≥ 22.23.4 та Go 1.26. Ручна збірка:

```bash
# Фронтенд
cd frontend && npm install && npm run build

# Вбудовування й компіляція бекенду (приклад amd64)
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

Також можна використати `Makefile`: `make build` (спершу збирає ресурси фронтенду, потім компілює для хоста), `make build-linux` (повністю статичні збірки для всіх офіційних архітектур Linux), `make release` (зі скриптами встановлення та оновлення).

Під час роботи на машині має бути встановлений сумісний бінарний файл **Mihomo**, а шлях до нього — вказаний у конфігурації.

---

## Основні налаштування

Типові шляхи даних і конфігурації:

| Шлях | Призначення |
|------|------|
| `/etc/3m-ui/config.yaml` | Конфігурація панелі |
| `/var/lib/3m-ui/3m-ui.db` | База SQLite |
| `/var/lib/3m-ui/listener-certs/` | Самопідписані сертифікати вузлів (**створюйте резервну копію разом із базою даних**) |
| `/var/lib/3m-ui/mihomo/` | Робочий каталог Mihomo і `config.yaml` |
| `/var/lib/3m-ui/backups/` | Знімки з `3m-ui backup` і перед оновленням |

Поширені змінні середовища:

| Змінна | Опис |
|------|------|
| `THREE_M_UI_CONFIG` | Шлях до файлу конфігурації, типово `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | Каталог даних, типово `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | Префікс шляху панелі, перекриває `server.web_path` |
| `PANEL_PORT` / `THREE_M_UI_PORT` | Перевизначити порт панелі (використовується як початковий порт під час встановлення) |
| `THREE_M_UI_CHANNEL` | Канал встановлення/оновлення: `stable` (типовий) або `pre` |
| `THREE_M_UI_REPO` | Джерело релізів `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | Значення `1` вимагає перевірки походження релізу |
| `THREE_M_UI_MIHOMO_BINARY` | Вказати шлях до зовнішнього ядра Mihomo |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | Ліміт пам'яті панелі та частка GC (автоматично зменшуються на машинах із малою пам'яттю) |

Ключі JWT / облікових даних генеруються випадково під час першої ініціалізації (по 32 байти в hex); якщо вводите власні, використовуйте незалежні випадкові значення (≥ 32 байт), а не приклади з документації. Після зміни ключа облікових даних збережені зашифровані токени віддаленого кластера потрібно ввести повторно (увійти знову).

Під час першої ініціалізації генерується 32-символьний hex `server.web_path`; запит до кореневої адреси без префікса повертає 404. Змініть його в конфігурації або встановіть порожній рядок, щоб відновити кореневий шлях. Порт панелі можна змінити командою `3m-ui config port <порт>`; після ввімкнення HTTPS панелі фактичний порт прослуховування визначається налаштуваннями SSL панелі й має змінюватися в розділі «Системні налаштування → SSL». Нові вузли отримують випадковий порт прослуховування в діапазоні 10000–60000 (легке вибіркове генерування з униканням портів уже завантажених вузлів; підтримується й зворотний діапазон); його можна змінити вручну або кнопкою «Випадковий порт».

---

## Архітектура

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

## Рекомендації щодо резервного копіювання

`3m-ui backup` (і перед кожним оновленням) створює знімок формату `3m-ui-snapshot-v1`, що охоплює конфігурацію, ключі шифрування, SQLite/WAL, сертифікати, дані застосунку, файли програми та визначення служби; він зберігається в `backups/` у каталозі даних. Вручну варто принаймні зберегти:

1. `3m-ui.db`
2. `listener-certs/`
3. Конфігурацію панелі `config.yaml` і каталог конфігурації Mihomo

Під час оновлення лише бінарного файлу сертифікати максимально відновлюються з диска; якщо каталог втрачено, вони створюються заново як самопідписані, і клієнтам доведеться повторно завантажити підписку.

---

## Подяки

Особлива вдячність цим проєктам з відкритим кодом і спільнотам:

- [Mihomo](https://github.com/MetaCubeX/mihomo) — основне ядро проксі та модель конфігурації Listener-ів
- [acme.sh](https://github.com/acmesh-official/acme.sh) — подання/розгортання/поновлення сертифікатів у SSH-меню
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — приклади конфігурації Listener-ів і довідник протоколів
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — ідеї взаємодії з панеллю та експлуатації
- [Gin](https://github.com/gin-gonic/gin) — HTTP-фреймворк бекенду
- [GORM](https://github.com/go-gorm/gorm) — ORM бази даних
- [React](https://github.com/facebook/react) — основа фронтенду
- [Ant Design](https://github.com/ant-design/ant-design) — UI-компоненти
- [Lucide](https://github.com/lucide-icons/lucide) — іконки (`lucide-react`, адаптовано через `frontend/src/icons.tsx`)
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — ідеї конфігурації маршрутизації Mihomo та спрощених правил
- [echs-top/proxy](https://github.com/echs-top/proxy) — ідеї правил Mihomo та схем груп проксі
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — ідеї наборів правил і шаблонів маршрутизації mihomo
- [Zustand](https://github.com/pmndrs/zustand) — керування станом фронтенду
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go, Node.js і вся спільнота відкритого коду

Учасники: [Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## Ліцензія

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

Починаючи з коміту `226c460`, проєкт ліцензується за **GNU General Public License v3.0**. Попередні коміти та вже опубліковані релізи залишаються під **Eclipse Public License 2.0 (EPL-2.0)**, яку не можна відкликати.

[GNU General Public License v3.0](../../LICENSE)

Сторонні компоненти: [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md).

---

## Мови

Повні переклади (18 мов): див. посилання на мови на початку цієї сторінки або відкрийте основний [README](../../README.md).
