# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · [日本語](./README.ja.md) · [한국어](./README.ko.md) · [Español](./README.es.md) · [Français](./README.fr.md) · [Deutsch](./README.de.md) · [Русский](./README.ru.md) · [Português (Brasil)](./README.pt-BR.md) · [Tiếng Việt](./README.vi.md) · [Bahasa Indonesia](./README.id.md) · [ไทย](./README.th.md) · [Türkçe](./README.tr.md) · **العربية** · [हिन्दी](./README.hi.md) · [Polski](./README.pl.md) · [Українська](./README.uk.md)

**لوحة تحكم ويب لخادم Mihomo**

> **النسخة المستقرة أولاً:** تستخدم عملية التثبيت والتحديث افتراضيًا إصدارات Release الرسمية فقط. تتطلب الإصدارات الأولية اختيارًا صريحًا. تتضمن حزم التثبيت الكاملة وصور Docker إصدارًا مثبّتًا من Mihomo؛ راجع [التثبيت والترقية والاستعادة](https://3m-ui.top/en/guide/install).

‏3m-ui لوحة ويب تُستضاف ذاتيًا لإدارة Listener والمستخدمين والاشتراكات وحالة التشغيل لـ [Mihomo](https://github.com/MetaCubeX/mihomo) على Linux. تُجمَّع اللوحة وموارد الواجهة الأمامية ومشغّل SQLite في ملف Go ثنائي واحد، دون الحاجة إلى خدمة قاعدة بيانات خارجية.

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> التوثيق: [https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · الموقع: [https://3m-ui.top/](https://3m-ui.top/)

---

## المزايا

| المجال | الإمكانات |
|--------|-----------|
| **العقد** | مستمعات (Listener) مبنية على سجل البروتوكولات: VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC (v4 / v5) / AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS وغيرها؛ Reality (مع فحص الهدف)، TLS ذاتي التوقيع، شهادات عميل mTLS، شهادات جماعية بنقرة واحدة، **مضاعف حركة المرور**، التحقق من تعارض حقول طبقة النقل |
| **المستخدمون وحركة المرور** | **إنشاء بنقرة واحدة** (اسم مستخدم/كلمة مرور/UUID عشوائية، مع خيار ربط جميع العقد)، ربط العقد، حصة حركة المرور، **الاحتساب لكل عقدة** (الفاتورة = الفعلي × مضاعف العقدة)، تاريخ الانتهاء، حدود IP/طلبات الاشتراك، بدء العد من أول استخدام، التجديد/إعادة التعيين الدورية، وسوم المجموعات، دمج الاشتراكات الخارجية، عمليات جماعية، رمز الاشتراك؛ **مخططات سجل حركة المرور**، سرعات الرفع/التنزيل اللحظية، مسح السجل لكل مستخدم أو للجميع، أيام الاحتفاظ القابلة للتكوين |
| **الاشتراكات** | اكتشاف تلقائي حسب UA لصيغ Clash/Mihomo YAML وv2ray Base64 (`?target=v2ray` دائمًا Base64) وsing-box JSON؛ `?target=` اختياري؛ صفحة HTML للاشتراك (مع بطاقة اتجاه حركة المرور)؛ روابط مشاركة TUIC/HY2 تتضمن SNI/`allow_insecure` ومعلمات عميل أخرى |
| **التكوين** | إنشاء → تحقق → تطبيق بشكل منفصل؛ عند الفشل يتم الرجوع إلى `config.yaml` السابق |
| **Telegram** | التنبيهات وأوامر الإدارة (تتطلب Token + Chat ID) |
| **العنقود** | تسجيل لوحات بعيدة، فحص الصحة، مزامنة نسخ العقد، دمج الاشتراكات؛ **اختيار العقد المحلية بالاسم ودفعها** إلى البعيد (معطّلة افتراضيًا، يمكن تعديل الاسم/المنفذ)؛ تُخزَّن رموز API البعيدة مشفّرة بمفتاح الاعتماد |
| **الأمان** | جلسات الويب تستخدم كوكيز `HttpOnly` و`SameSite=Lax` (مع `Secure` عبر HTTPS)، وتتحقق طلبات الكتابة من ترويسة مخصصة لمنع CSRF؛ يمكن لعملاء API استخدام Bearer JWT؛ إلزام تغيير كلمة المرور عند أول دخول، تحقق ثنائي TOTP (يدوّر الجلسة عند التفعيل/التعطيل)، **GitHub OAuth** اختياري، بادئة `web_path` عشوائية، تشفير الاعتمادات، CORS |
| **التشغيل** | بدء/إيقاف/تحديث النواة، Geo، SSL/ACME للوحة (بما في ذلك wildcard عبر DNS-01)، النسخ الاحتياطي والاستعادة بلقطات، قائمة SSH، BBR، فتح جدار الحماية، تسجيل **Cloudflare WARP** بنقرة واحدة (WireGuard/MASQUE YAML) |

### التوثيق

- [البدء السريع (للمبتدئين)](https://3m-ui.top/en/guide/quick-start)
- [التثبيت والترقية والاستعادة](https://3m-ui.top/en/guide/install)
- [سجل حركة المرور والسرعات اللحظية](https://3m-ui.top/en/guide/traffic-history)
- [المستخدمون وحركة المرور](https://3m-ui.top/en/guide/users-traffic) · [حدود المستخدم](https://3m-ui.top/en/guide/users-limits) · [حركة المرور لكل عقدة والمضاعف](https://3m-ui.top/en/guide/node-traffic)
- [SSL / ACME للوحة](https://3m-ui.top/en/guide/ssl-cert) · [شهادات العقد الجماعية](https://3m-ui.top/en/guide/batch-certificate)
- [صيغ الاشتراك و target](https://3m-ui.top/en/guide/subscription-formats) · [العنقود / الدفع](https://3m-ui.top/en/guide/cluster) · [التوجيه](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [قائمة SSH](https://3m-ui.top/en/guide/ssh-menu) · [النسخ الاحتياطي والاستعادة](https://3m-ui.top/en/guide/backup-restore) · [الأمان](https://3m-ui.top/en/guide/security)

الواجهة الأمامية: **React + Ant Design + Lucide Icons** (`frontend/`)، تُدمج في ملف Go ثنائي واحد بعد البناء.

مخرجات الإصدار: **ربط ثابت بالكامل** (`CGO_ENABLED=0` + modernc SQLite)، دون الحاجة إلى `libsqlite3` في النظام، متوافقة مع glibc / musl.

الحزم الكاملة / Docker: `linux/amd64` · `arm64`. يدعم الملف الثنائي المستقل المتقدم أيضًا `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x`، ويتطلب تجهيز نواة متوافقة بنفسك.

## البدء السريع

خمس خطوات تكفي للاستخدام الأول؛ الدليل الكامل في [دليل البدء السريع](https://3m-ui.top/en/guide/quick-start).

1. **التثبيت**: اتصل بخادم Linux عبر SSH (amd64 / arm64، بصلاحيات root) ونفّذ أمر التثبيت بخطوة واحدة أدناه.
2. **فتح اللوحة**: بعد التثبيت تُطبع `Panel URL` و`Initial administrator` و`Initial password`. افتح `Panel URL` في المتصفح؛ يحتوي العنوان على بادئة مسار عشوائية والوصول إلى الجذر يعيد 404 وهذا طبيعي. إن نسيت العنوان شغّل `sudo 3m-ui` واختر **Access info** من القائمة.
3. **تسجيل الدخول وتغيير كلمة المرور**: سجّل الدخول باسم `admin` وكلمة المرور الأولية، ثم عيّن كلمة مرور جديدة عند الطلب.
4. **إنشاء عقدة بنقرة واحدة**: في بطاقة الإنشاء بنقرة واحدة أعلى لوحة المعلومات اختر النوع (يُوصى بـ VLESS + REALITY ولا يحتاج نطاقًا أو شهادة)، ويمكن ترك الاسم فارغًا، ثم انقر **Create and get link**. تنشئ اللوحة تلقائيًا المدخل والمستخدم المخصص وروابط الاشتراك.
5. **الاستيراد إلى العميل**: في نافذة النتيجة اختر العميل المستخدم (Mihomo / Clash أو sing-box أو v2rayN / v2rayNG وغيرها)، وانسخ رابط الاشتراك أو امسح رمز QR، ثم اختر العقدة واختبر الاتصال.

### استخدام مساعد ذكاء اصطناعي (اختياري)

إذا كان لديك مساعد ذكاء اصطناعي مثل ChatGPT أو Claude أو Cursor، فالصق فيه [موجه التثبيت بالذكاء الاصطناعي](https://3m-ui.top/en/guide/ai-install-prompt) كاملًا: سيجري فحوصات القراءة فقط أولًا، ثم ينتظر تأكيدك قبل تشغيل السكربت الرسمي، ويرشدك لإنشاء عقدة واستيرادها إلى العميل.

> إذا لم تُفتح الصفحة أو لم يتصل العميل، فتحقق من أن مجموعة الأمان لدى مزود السحابة وجدار الحماية في النظام يسمحان بمنفذ اللوحة (TCP `8080` افتراضيًا) ومنفذ العقدة الفعلي (يخصص الإنشاء بنقرة واحدة منفذًا حرًا بين `10000` و`60000`؛ اسمح بـ TCP/UDP حسب البروتوكول). بعد تسجيل الدخول يُنصح بتهيئة HTTPS للوحة من إعدادات النظام.

---

## التثبيت السريع

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

يدعم التثبيت الكامل Linux amd64 / arm64، ويثبّت اللوحة وإصدار Mihomo المثبّت وخدمة النظام تلقائيًا. يُنشئ البرنامج التكوين الأولي وكلمة مرور المدير؛ وتُحفَظ القيم الحالية إن وُجدت. يمكن للبنى الأخرى استخدام `--no-mihomo` مع نواة تجهّزها بنفسك — راجع [ملاحظات التثبيت](https://3m-ui.top/en/guide/install). يتضمن العنوان المطبوع في النهاية بادئة `web_path` عشوائية أُنشئت عند أول تثبيت (الوصول إلى الجذر مباشرة يعيد 404)؛ اختر **Access info** من قائمة `3m-ui` لمعرفته مجددًا.

المخرجات الرئيسية بعد التثبيت:

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <عشوائية، تُعرض مرة واحدة فقط؛ يجب تغييرها عند أول تسجيل دخول>
```

### أوامر الإدارة

‏`3m-ui` هو نقطة الإدارة الموحدة. بدون معاملات يفتح قائمة SSH التفاعلية، ومع المعاملات ينفّذ الأمر الفرعي المطابق:

| الأمر | الوصف |
|-------|-------|
| `3m-ui` | فتح قائمة SSH التفاعلية (الخدمات، التحديث، النسخ الاحتياطي، SSL/ACME، BBR، Geo، جدار الحماية، اللغة، …) |
| `3m-ui status` | عرض حالة الخدمة والتشغيل التلقائي والإصدار |
| `3m-ui start` / `restart` / `stop` | بدء الخدمة أو إعادة تشغيلها أو إيقافها |
| `3m-ui enable` / `disable` | تفعيل أو تعطيل بدء الخدمة مع الإقلاع |
| `3m-ui logs [-f]` | عرض السجلات الأخيرة؛ `-f` يتابعها مباشرة |
| `3m-ui version` | عرض الإصدار ومعلومات البناء وقناة التحديث وإصدار Mihomo المضمّن |
| `3m-ui update [إصدار\|pre]` | التحديث إلى أحدث مستقر أو إصدار محدد أو إصدار أولي |
| `3m-ui channel [stable\|pre] [--update]` | عرض أو تبديل قناة التحديث، مع إمكانية التحديث الفوري |
| `3m-ui backup` | إيقاف الخدمة وإنشاء لقطة كاملة (التكوين، البيانات، الشهادات، البرنامج، تعريف الخدمة) ثم إعادة تشغيلها |
| `3m-ui restore <snapshot.tar.gz>` | استعادة التثبيت والبيانات من لقطة |
| `3m-ui reset-admin` | إنشاء كلمة مرور مدير عشوائية جديدة؛ تُبطَل الجلسات القديمة فورًا |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | إنقاذ عبر SSH عند تعذّر الوصول إلى اللوحة؛ يعيد تعيين listen/SSL وما يتصل بهما |
| `3m-ui healthcheck` | فحص لوحة HTTP/HTTPS المكوّنة |
| `3m-ui config show` | عرض `config.yaml` الحالي |
| `3m-ui config port <منفذ>` | تغيير منفذ اللوحة وإعادة التشغيل (عند تفعيل SSL للوحة تتحكم إعدادات SSL بمنافذ الاستماع الفعلية) |
| `3m-ui lang [zh\|en\|auto]` | تعيين لغة قائمة SSH |
| `3m-ui uninstall [--purge]` | إلغاء التثبيت (`--purge` يحذف التكوين والبيانات أيضًا) |
| `3m-ui help` | عرض مساعدة الأوامر |

التحديث وإلغاء التثبيت:

```bash
# موصى به (بعد التثبيت)
sudo 3m-ui update
# تثبيت إصدار: sudo 3m-ui update v1.0.6
# إصدار أولي: sudo 3m-ui update pre
# عند الانتقال من سكربت تثبيت قديم، أعد تنفيذ أحدث أمر تثبيت أعلاه أولًا — يُحفَظ التكوين والحسابات.

sudo 3m-ui uninstall
```

### التثبيت عبر موجه الذكاء الاصطناعي

انسخ الموجه إلى ChatGPT / Claude / Cursor أو مساعد مشابه، واذكر نظامك (مثل Ubuntu 22.04) وهل لديك SSH بصلاحيات root. يجب أن يساعد المساعد فقط في تنفيذ السكربت الرسمي، دون إعادة كتابته إلى أوامر من مصادر مجهولة. الموجه الكامل وإرشادات الاستخدام في [مستند موجه التثبيت](../ai-install-prompt.md).

يمكنك أيضًا تحميل الموجه النصي مباشرة إلى الحافظة عبر `curl` ثم لصقه:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

يوجّه الموجه فقط إلى الأمر الرسمي ذي السطر الواحد أدناه، وتتحقق جميع التنزيلات من `SHA256SUMS`:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

لقناة الاختبار / الإصدارات الأولية الاختيارية (غير الافتراضية)، راجع [مستند موجه التثبيت](../ai-install-prompt.md).

---

## التثبيت عبر Docker

على VPS يعمل بـ Linux، نزّل `docker-compose.yml` من الإصدار وشغّله في المجلد نفسه:

```bash
docker compose up -d
docker compose logs 3m-ui
```

الصورة هي `ghcr.io/kazeyukiro/3m-ui:latest` وتتضمن اللوحة وإصدار Mihomo المثبّت؛ تتبع `latest` الإصدارات المستقرة فقط. تُهيَّأ الإعدادات والمفاتيح العشوائية والمدير تلقائيًا، وتُطبع كلمة المرور الأولى مرة واحدة عند أول تشغيل. يُستخدم وضع host للشبكة افتراضيًا — افتح منافذ TCP/UDP المستخدمة فعليًا بعد إضافة العقد. تتوفر أيضًا `docker-compose.bridge.yml` (تعيّن `127.0.0.1:8080` فقط؛ وفّر وكيل عكسي TLS وتعيينات منافذ العقد بنفسك)، إلى جانب ملاحظات تثبيت الإصدار والشهادات والاستعادة — راجع [مستندات التثبيت](https://3m-ui.top/en/guide/install).

---

## البناء من المصدر

يتطلب Node.js ≥ 22.23.4 وGo 1.26. البناء اليدوي:

```bash
# الواجهة الأمامية
cd frontend && npm install && npm run build

# دمج الخلفية وتجميعها (مثال amd64)
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

تتوفر أيضًا أهداف `Makefile`: `make build` (ينشئ موارد الواجهة ثم يبني للمضيف)، `make build-linux` (بناء ثابت لجميع بنى Linux الرسمية)، و`make release` (يضيف سكربتات التثبيت والتحديث).

يتطلب التشغيل وجود ملف **Mihomo** ثنائي متوافق مثبّت على الجهاز ومحدد في التكوين.

---

## ملاحظات التكوين

المسارات الافتراضية للبيانات والتكوين:

| المسار | الغرض |
|--------|-------|
| `/etc/3m-ui/config.yaml` | تكوين اللوحة |
| `/var/lib/3m-ui/3m-ui.db` | قاعدة بيانات SQLite |
| `/var/lib/3m-ui/listener-certs/` | شهادات العقد ذاتية التوقيع (**انسخها احتياطيًا مع قاعدة البيانات**) |
| `/var/lib/3m-ui/mihomo/` | مجلد عمل Mihomo وملف `config.yaml` |
| `/var/lib/3m-ui/backups/` | اللقطات من `3m-ui backup` وقبل التحديثات |

متغيرات البيئة الشائعة:

| المتغير | الوصف |
|---------|-------|
| `THREE_M_UI_CONFIG` | مسار ملف التكوين، الافتراضي `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | مجلد البيانات، الافتراضي `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | بادئة مسار اللوحة، تتجاوز `server.web_path` |
| `PANEL_PORT` / `THREE_M_UI_PORT` | تجاوز منفذ اللوحة (منفذ ابتدائي عند التثبيت) |
| `THREE_M_UI_CHANNEL` | قناة التثبيت/التحديث: `stable` (الافتراضي) أو `pre` |
| `THREE_M_UI_REPO` | مصدر الإصدار `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | القيمة `1` تفرض التحقق من مصدر الإصدار |
| `THREE_M_UI_MIHOMO_BINARY` | مسار صريح لنواة Mihomo خارجية |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | حد ذاكرة اللوحة ونسبة GC (ضبط تلقائي على الأجهزة ذات الذاكرة المنخفضة) |

تُنشأ مفاتيح JWT والاعتمادات عشوائيًا عند التهيئة الأولى (32 بايت hex لكل مفتاح)؛ عند التحديد اليدوي استخدم قيمًا عشوائية مستقلة (≥ 32 بايت) وليس أمثلة التوثيق. بعد تغيير مفتاح الاعتماد تحتاج رموز العنقود البعيدة المشفّرة إلى تسجيل دخول جديد.

تُنشئ التهيئة الأولى قيمة `server.web_path` من 32 حرفًا hex؛ الوصول إلى الجذر دون البادئة يعيد 404. عدّلها في التكوين أو اتركها فارغة لاستعادة الجذر. يُغيَّر منفذ اللوحة عبر `3m-ui config port <منفذ>`؛ بعد تفعيل HTTPS للوحة تتحكم إعدادات SSL بمنافذ الاستماع الفعلية وتُعدَّل من الإعدادات → SSL. تحصل العقد الجديدة افتراضيًا على منفذ عشوائي بين 10000 و60000 (مع تجنّب منافذ العقد المحمّلة)؛ يمكن تعديله يدويًا أو بزر «منفذ عشوائي».

---

## البنية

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
     Mihomo (-t تحقق → تطبيق / تراجع)
```

---

## توصيات النسخ الاحتياطي

ينشئ `3m-ui backup` (وكل تحديث) لقطة بصيغة `3m-ui-snapshot-v1` تشمل التكوين ومفاتيح التشفير وSQLite/WAL والشهادات وبيانات التطبيق وملفات البرنامج وتعريف الخدمة، وتُحفظ في `backups/` داخل مجلد البيانات. يجب أن يتضمن النسخ اليدوي على الأقل:

1. `3m-ui.db`
2. `listener-certs/`
3. ملف `config.yaml` للوحة ومجلد تكوين Mihomo

عند تحديث الملف الثنائي فقط تُستعاد الشهادات من القرص قدر الإمكان؛ وإذا فُقد المجلد تُعاد التوقيع الذاتي وتحتاج العملاء إلى إعادة جلب الاشتراك.

---

## الشكر

شكر خاص لمشاريع ومجتمعات المصادر المفتوحة التالية:

- [Mihomo](https://github.com/MetaCubeX/mihomo) — محرك الوكيل الأساسي ونموذج تكوين Listener
- [acme.sh](https://github.com/acmesh-official/acme.sh) — إصدار/نشر/تجديد الشهادات في قائمة SSH
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — أمثلة تكوين Listener ومرجع البروتوكولات
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — مرجع لتفاعل اللوحة وأفكار التشغيل
- [Gin](https://github.com/gin-gonic/gin) — إطار HTTP للخلفية
- [GORM](https://github.com/go-gorm/gorm) — ORM لقاعدة البيانات
- [React](https://github.com/facebook/react) — أساس الواجهة الأمامية
- [Ant Design](https://github.com/ant-design/ant-design) — مكونات الواجهة
- [Lucide](https://github.com/lucide-icons/lucide) — الأيقونات (`lucide-react`، مُكيَّفة عبر `frontend/src/icons.tsx`)
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — مرجع تكوين توجيه Mihomo والقواعد المبسطة
- [echs-top/proxy](https://github.com/echs-top/proxy) — مرجع قواعد ومجموعات الوكلاء في Mihomo
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — مرجع مجموعات القواعد وقوالب توجيه mihomo
- [Zustand](https://github.com/pmndrs/zustand) — إدارة حالة الواجهة الأمامية
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go وNode.js ومجتمع المصادر المفتوحة بأكمله

المساهمون: [Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## الترخيص

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

بدءًا من الالتزام `226c460`، يُرخَّص هذا المشروع تحت **GNU General Public License v3.0**. تبقى الالتزامات السابقة والإصدارات المنشورة تحت **Eclipse Public License 2.0 (EPL-2.0)** ولا يمكن سحبها.

[GNU General Public License v3.0](../../LICENSE)

مكونات الطرف الثالث: [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md).

---

## اللغات

الترجمات الكاملة (18 لغة): راجع روابط اللغات أعلى الصفحة أو افتح [README](../../README.md) الرئيسي.
