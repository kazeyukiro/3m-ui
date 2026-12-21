# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · [日本語](./README.ja.md) · [한국어](./README.ko.md) · [Español](./README.es.md) · [Français](./README.fr.md) · [Deutsch](./README.de.md) · [Русский](./README.ru.md) · [Português (Brasil)](./README.pt-BR.md) · [Tiếng Việt](./README.vi.md) · [Bahasa Indonesia](./README.id.md) · [ไทย](./README.th.md) · [Türkçe](./README.tr.md) · [العربية](./README.ar.md) · **हिन्दी** · [Polski](./README.pl.md) · [Українська](./README.uk.md)

**Mihomo सर्वर-साइड वेब प्रबंधन पैनल**

> **स्थिर संस्करण प्राथमिकता:** डिफ़ॉल्ट रूप से इंस्टॉलेशन और अपडेट केवल औपचारिक रिलीज़ का उपयोग करते हैं। प्री-रिलीज़ के लिए स्पष्ट चयन आवश्यक है। पूर्ण इंस्टॉल बंडल और Docker इमेज में निश्चित संस्करण का Mihomo कर्नेल शामिल होता है — विवरण के लिए [इंस्टॉलेशन, अपग्रेड और रिकवरी](https://3m-ui.top/en/guide/install) देखें।

3m-ui एक स्व-होस्टेड वेब पैनल है जिससे Linux पर [Mihomo](https://github.com/MetaCubeX/mihomo) के Listener, उपयोगकर्ता, सदस्यता (subscription) और रनटाइम स्थिति का प्रबंधन किया जाता है। पैनल, फ्रंटएंड संसाधन और SQLite ड्राइवर एक ही Go बाइनरी में संकलित होते हैं, इसलिए किसी बाहरी डेटाबेस सेवा की आवश्यकता नहीं होती।

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> दस्तावेज़: [https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · वेबसाइट: [https://3m-ui.top/](https://3m-ui.top/)

---

## विशेषताएँ

| क्षेत्र | क्षमताएँ |
|------|------|
| **नोड** | प्रोटोकॉल रजिस्ट्री आधारित Listener: VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC (v4 / v5) / AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS आदि; Reality (लक्ष्य स्कैनिंग सहित), TLS स्व-हस्ताक्षरित प्रमाणपत्र, mTLS क्लाइंट प्रमाणपत्र, एक-क्लिक बैच प्रमाणपत्र, **ट्रैफ़िक मल्टीप्लायर**, ट्रांसपोर्ट फ़ील्ड पारस्परिक-अनन्यता सत्यापन |
| **उपयोगकर्ता और ट्रैफ़िक** | **एक-क्लिक निर्माण** (यादृच्छिक उपयोगकर्ता नाम/पासवर्ड/UUID, वैकल्पिक रूप से सभी नोड्स से बाइंड), नोड बाइंडिंग, ट्रैफ़िक कोटा, **प्रति नोड मीटरिंग** (बिलिंग = वास्तविक × नोड मल्टीप्लायर), समाप्ति, IP/सदस्यता खिंचाव सीमा, पहले उपयोग से गिनती, आवधिक नवीनीकरण/रीसेट, समूह टैग, बाहरी सदस्यता विलय, बैच ऑपरेशन, सदस्यता टोकन; **ट्रैफ़िक इतिहास चार्ट**, अपलोड/डाउनलोड रीयल-टाइम दर, प्रति उपयोगकर्ता या वैश्विक रूप से इतिहास साफ़ करना, कॉन्फ़िगर करने योग्य इतिहास संरक्षण दिन |
| **सदस्यता** | UA के आधार पर स्वचालित पहचान: Clash/Mihomo YAML, v2ray Base64 (`?target=v2ray` सदैव Base64), sing-box JSON; वैकल्पिक `?target=`; HTML सदस्यता पृष्ठ (ट्रैफ़िक ट्रेंड कार्ड सहित); TUIC/HY2 शेयर लिंक में SNI/`allow_insecure` आदि क्लाइंट पैरामीटर |
| **कॉन्फ़िग** | जनरेट → सत्यापन → लागू करना अलग-अलग; विफल होने पर पिछली `config.yaml` पर वापसी |
| **Telegram** | अलर्ट और प्रबंधन कमांड (Token + Chat ID आवश्यक) |
| **क्लस्टर** | रिमोट पैनल पंजीकरण, स्वास्थ्य जाँच, नोड मिरर सिंक, सदस्यता विलय; **नाम से स्थानीय नोड चुनकर** रिमोट पर पुश (डिफ़ॉल्ट रूप से अक्षम, नाम/पोर्ट संपादन योग्य); रिमोट API Token क्रेडेंशियल कुंजी से एन्क्रिप्ट करके संग्रहीत |
| **सुरक्षा** | वेब सत्र `HttpOnly`, `SameSite=Lax` Cookie का उपयोग करते हैं (HTTPS पर `Secure`), लिखने वाले अनुरोधों में CSRF रोकने हेतु कस्टम हेडर सत्यापन; API क्लाइंट Bearer JWT का उपयोग कर सकते हैं; पहले लॉगिन पर पासवर्ड परिवर्तन अनिवार्य, TOTP दो-स्तरीय सत्यापन (सक्षम/अक्षम करने पर सत्र बदलता है), वैकल्पिक **GitHub OAuth**, यादृच्छिक `web_path` प्रीफ़िक्स, क्रेडेंशियल एन्क्रिप्शन, CORS |
| **संचालन** | कर्नेल प्रारंभ/रोकना/अपडेट, Geo, पैनल SSL/ACME (DNS-01 वाइल्डकार्ड सहित), स्नैपशॉट बैकअप और पुनर्स्थापना, SSH प्रबंधन मेनू, BBR, फ़ायरवॉल पोर्ट खोलना, एक-क्लिक **Cloudflare WARP** पंजीकरण (WireGuard/MASQUE YAML) |

### दस्तावेज़ प्रवेश

- [त्वरित शुरुआत (नौसिखिए)](https://3m-ui.top/en/guide/quick-start)
- [इंस्टॉलेशन, अपग्रेड और रिकवरी](https://3m-ui.top/en/guide/install)
- [ट्रैफ़िक इतिहास और रीयल-टाइम दर](https://3m-ui.top/en/guide/traffic-history)
- [उपयोगकर्ता और ट्रैफ़िक](https://3m-ui.top/en/guide/users-traffic) · [उपयोगकर्ता सीमाएँ: IP · सदस्यता खिंचाव](https://3m-ui.top/en/guide/users-limits) · [प्रति नोड ट्रैफ़िक और मल्टीप्लायर](https://3m-ui.top/en/guide/node-traffic)
- [पैनल SSL / ACME (HTTP-01, DNS-01 वाइल्डकार्ड)](https://3m-ui.top/en/guide/ssl-cert) · [नोड प्रमाणपत्र बैच में लागू करना](https://3m-ui.top/en/guide/batch-certificate)
- [सदस्यता प्रारूप और target](https://3m-ui.top/en/guide/subscription-formats) · [क्लस्टर / पुश](https://3m-ui.top/en/guide/cluster) · [रूटिंग (क्लाइंट सदस्यता + सर्वर आउटबाउंड)](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [SSH प्रबंधन मेनू](https://3m-ui.top/en/guide/ssh-menu) · [बैकअप और पुनर्स्थापना](https://3m-ui.top/en/guide/backup-restore) · [सुरक्षा](https://3m-ui.top/en/guide/security)

फ्रंटएंड: **React + Ant Design + Lucide Icons** (`frontend/`), बिल्ड के बाद एकल Go बाइनरी में एम्बेड किया जाता है।

रिलीज़ आर्टिफ़ैक्ट: **पूर्णतः स्टैटिक लिंक** (`CGO_ENABLED=0` + modernc SQLite), सिस्टम `libsqlite3` की आवश्यकता नहीं, glibc / musl दोनों के साथ संगत।

पूर्ण इंस्टॉल बंडल / Docker: `linux/amd64` · `arm64`। उन्नत स्टैंडअलोन पैनल बाइनरी अतिरिक्त रूप से `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x` का समर्थन करती है, जिनके लिए संगत कर्नेल स्वयं तैयार करना होगा।

## त्वरित शुरुआत

पहली बार उपयोग के लिए पाँच चरण पर्याप्त हैं; पूरी जानकारी [त्वरित शुरुआत गाइड](https://3m-ui.top/en/guide/quick-start) में है।

1. **इंस्टॉलेशन**: Linux सर्वर (amd64 / arm64, root) में SSH से लॉगिन करें और नीचे दिया गया एक-क्लिक इंस्टॉलेशन कमांड चलाएँ।
2. **पैनल खोलें**: इंस्टॉलेशन पूरा होने पर `Panel URL`, `Initial administrator` और `Initial password` प्रिंट होते हैं। `Panel URL` को ब्राउज़र में खोलें; पते में रैंडम पथ प्रीफ़िक्स होता है और रूट पथ 404 लौटाता है, जो सामान्य है। भूल जाने पर `sudo 3m-ui` चलाएँ और मेनू में **Access info** चुनें।
3. **लॉगिन करें और पासवर्ड बदलें**: `admin` और प्रारंभिक पासवर्ड से लॉगिन करें और निर्देशानुसार नया पासवर्ड सेट करें।
4. **एक क्लिक में नोड बनाएँ**: डैशबोर्ड के शीर्ष पर एक क्लिक नोड कार्ड में प्रकार चुनें (VLESS + REALITY अनुशंसित है, डोमेन और प्रमाणपत्र की आवश्यकता नहीं), नाम खाली छोड़ सकते हैं, फिर **Create and get link** पर क्लिक करें। पैनल स्वतः इनबाउंड, समर्पित उपयोगकर्ता और सदस्यता लिंक बनाता है।
5. **क्लाइंट में आयात करें**: परिणाम विंडो में अपना क्लाइंट चुनें (Mihomo / Clash, sing-box, v2rayN / v2rayNG आदि), सदस्यता लिंक कॉपी करें या QR कोड स्कैन करें, फिर नोड चुनकर कनेक्शन जाँचें।

### AI सहायक का उपयोग करें (वैकल्पिक)

यदि आपके पास ChatGPT, Claude या Cursor जैसा AI सहायक है, तो [AI इंस्टॉलेशन प्रॉम्प्ट](https://3m-ui.top/en/guide/ai-install-prompt) को पूरा उसमें पेस्ट करें: यह पहले केवल-पढ़ने वाली जाँच करेगा, आधिकारिक स्क्रिप्ट चलाने से पहले आपकी पुष्टि का इंतज़ार करेगा, और नोड बनाने तथा क्लाइंट में आयात करने तक आपका मार्गदर्शन करेगा।

> यदि पेज नहीं खुलता या क्लाइंट कनेक्ट नहीं होता, तो जाँचें कि क्लाउड सिक्योरिटी ग्रुप और सिस्टम फ़ायरवॉल पैनल पोर्ट (डिफ़ॉल्ट TCP `8080`) और नोड के वास्तविक पोर्ट को अनुमति देते हैं (एक क्लिक निर्माण `10000–60000` में खाली पोर्ट देता है; प्रोटोकॉल के अनुसार TCP/UDP खोलें)। लॉगिन के बाद सिस्टम सेटिंग्स में पैनल के लिए HTTPS कॉन्फ़िगर करना उचित है।

---

## त्वरित इंस्टॉलेशन

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

पूर्ण इंस्टॉलेशन Linux amd64 / arm64 का समर्थन करता है और स्वचालित रूप से पैनल, निश्चित संस्करण का Mihomo और सिस्टम सेवा स्थापित करता है। प्रारंभिक कॉन्फ़िगरेशन और व्यवस्थापक पासवर्ड प्रोग्राम द्वारा स्वयं बनाए जाते हैं; कॉन्फ़िग पहले से मौजूद होने पर उसके मान यथावत रहते हैं। अन्य आर्किटेक्चर पर `--no-mihomo` के साथ स्वयं तैयार किया गया कर्नेल उपयोग किया जा सकता है — देखें [विस्तृत इंस्टॉलेशन निर्देश](https://3m-ui.top/en/guide/install)। इंस्टॉलेशन के अंत में दिखाया गया पता पहली बार यादृच्छिक रूप से बने `web_path` प्रीफ़िक्स के साथ होता है (सीधे रूट पथ पर जाने पर 404 मिलता है); भूल जाने पर `3m-ui` मेनू में **Access info** देखें।

इंस्टॉलेशन के बाद मुख्य आउटपुट:

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <random, shown once; must be changed at first login>
```

### प्रबंधन कमांड

`3m-ui` एकीकृत प्रबंधन प्रवेश बिंदु है। बिना तर्क के चलाने पर इंटरैक्टिव SSH मेनू खुलता है; तर्क देने पर संबंधित सबकमांड चलता है:

| कमांड | विवरण |
|------|------|
| `3m-ui` | इंटरैक्टिव SSH प्रबंधन मेनू खोलें (सेवा, अपडेट, बैकअप, SSL/ACME, BBR, Geo, फ़ायरवॉल, भाषा आदि) |
| `3m-ui status` | सेवा की स्थिति, बूट पर ऑटो-स्टार्ट और संस्करण देखें |
| `3m-ui start` / `restart` / `stop` | पैनल सेवा प्रारंभ, पुनः प्रारंभ, रोकना |
| `3m-ui enable` / `disable` | सेवा का बूट पर स्वतः-प्रारंभ सक्षम या अक्षम करें |
| `3m-ui logs [-f]` | हाल के लॉग देखें; `-f` के साथ लगातार देखें |
| `3m-ui version` | संस्करण, बिल्ड जानकारी, अपडेट चैनल और अंतर्निहित Mihomo संस्करण दिखाएँ |
| `3m-ui update [संस्करण\|pre]` | नवीनतम स्थिर संस्करण, निर्दिष्ट संस्करण या प्री-रिलीज़ पर अपडेट करें |
| `3m-ui channel [stable\|pre] [--update]` | अपडेट चैनल देखें या बदलें, साथ ही तुरंत अपडेट भी कर सकते हैं |
| `3m-ui backup` | सेवा रोककर पूरा स्नैपशॉट बनाएँ (कॉन्फ़िग, डेटा, प्रमाणपत्र, प्रोग्राम और सेवा परिभाषा), फिर सेवा पुनः प्रारंभ करें |
| `3m-ui restore <snapshot.tar.gz>` | स्नैपशॉट से इंस्टॉलेशन और डेटा पुनर्स्थापित करें |
| `3m-ui reset-admin` | नया यादृच्छिक व्यवस्थापक पासवर्ड बनाएँ; पुराने सत्र तुरंत अमान्य हो जाते हैं |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | पैनल तक न पहुँच पाने की स्थिति में SSH रेस्क्यू, लिसन/SSL आदि कॉन्फ़िग रीसेट करें |
| `3m-ui healthcheck` | वर्तमान कॉन्फ़िगरेशन के HTTP/HTTPS पैनल की जाँच करें |
| `3m-ui config show` | वर्तमान `config.yaml` दिखाएँ |
| `3m-ui config port <पोर्ट>` | पैनल पोर्ट बदलकर पुनः प्रारंभ करें (पैनल SSL सक्षम होने पर वास्तविक लिसन SSL सेटिंग्स से तय होता है) |
| `3m-ui lang [zh\|en\|auto]` | SSH मेनू की भाषा सेट करें |
| `3m-ui uninstall [--purge]` | अनइंस्टॉल करें; `--purge` से कॉन्फ़िग और डेटा भी हटते हैं |
| `3m-ui help` | कमांड सहायता दिखाएँ |

अपडेट और अनइंस्टॉल:

```bash
# अनुशंसित (इंस्टॉल के बाद)
sudo 3m-ui update
# निर्दिष्ट संस्करण: sudo 3m-ui update v1.0.6
# प्री-रिलीज़: sudo 3m-ui update pre
# पुराने इंस्टॉल स्क्रिप्ट से माइग्रेट करते समय पहले ऊपर दिया नवीनतम इंस्टॉलेशन कमांड फिर से चलाएँ; कॉन्फ़िग और खाते सुरक्षित रहेंगे।

sudo 3m-ui uninstall
```

### AI प्रॉम्प्ट से इंस्टॉलेशन

प्रॉम्प्ट को ChatGPT / Claude / Cursor जैसे सहायक में कॉपी करें और अपना सिस्टम (जैसे Ubuntu 22.04) तथा root SSH उपलब्ध है या नहीं बताएँ। सहायक को केवल आधिकारिक स्क्रिप्ट चलाने में मदद करनी चाहिए, उसे अज्ञात स्रोत के कमांड में बदलना नहीं चाहिए। पूरा प्रॉम्प्ट और उपयोग निर्देश [AI प्रॉम्प्ट इंस्टॉलेशन दस्तावेज़](../ai-install-prompt.md) में हैं।

बड़ा टेक्स्ट हाथ से कॉपी करने के बजाय `curl` से सीधे क्लिपबोर्ड में लोड करें:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

प्रॉम्प्ट केवल नीचे दी गई आधिकारिक वन-लाइन स्क्रिप्ट का मार्गदर्शन करता है; सभी डाउनलोड `SHA256SUMS` से सत्यापित होते हैं:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

परीक्षण / प्री-रिलीज़ चैनल (वैकल्पिक, डिफ़ॉल्ट नहीं) के लिए [AI प्रॉम्प्ट इंस्टॉलेशन दस्तावेज़](../ai-install-prompt.md) देखें।

---

## Docker इंस्टॉलेशन

Linux VPS पर रिलीज़ से `docker-compose.yml` डाउनलोड करें और उसी डायरेक्टरी में चलाएँ:

```bash
docker compose up -d
docker compose logs 3m-ui
```

इमेज `ghcr.io/kazeyukiro/3m-ui:latest` है, जिसमें पैनल और निश्चित संस्करण का Mihomo शामिल है; `latest` केवल स्थिर रिलीज़ का अनुसरण करता है। कॉन्फ़िगरेशन, यादृच्छिक कुंजियाँ और व्यवस्थापक स्वतः आरंभ होते हैं, और पहला पासवर्ड केवल पहले स्टार्ट पर एक बार दिखाया जाता है। डिफ़ॉल्ट रूप से host नेटवर्क उपयोग होता है; नोड जोड़ने के बाद वास्तव में प्रयुक्त TCP/UDP पोर्ट खोलें। `docker-compose.bridge.yml` भी उपलब्ध है (केवल `127.0.0.1:8080` मैप करता है; TLS रिवर्स प्रॉक्सी और नोड पोर्ट मैपिंग स्वयं प्रबंधित करें), साथ ही संस्करण पिनिंग, प्रमाणपत्र कॉन्फ़िगरेशन और पुनर्स्थापना निर्देश [इंस्टॉलेशन दस्तावेज़](https://3m-ui.top/en/guide/install) में हैं।

---

## स्रोत से बिल्ड

Node.js ≥ 22.23.4 और Go 1.26 आवश्यक हैं। मैनुअल बिल्ड:

```bash
# फ्रंटएंड
cd frontend && npm install && npm run build

# बैकएंड एम्बेड और संकलन (amd64 उदाहरण)
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

`Makefile` का भी उपयोग किया जा सकता है: `make build` (पहले फ्रंटएंड संसाधन बनाकर होस्ट के लिए बिल्ड), `make build-linux` (सभी आधिकारिक Linux आर्किटेक्चर के लिए पूर्ण स्टैटिक बिल्ड), `make release` (इंस्टॉलेशन और अपडेट स्क्रिप्ट सहित)।

रनटाइम पर मशीन पर संगत **Mihomo** बाइनरी स्थापित होनी चाहिए और कॉन्फ़िगरेशन में उसका पथ दिया जाना चाहिए।

---

## कॉन्फ़िगरेशन मुख्य बिंदु

डिफ़ॉल्ट डेटा और कॉन्फ़िगरेशन पथ लगभग इस प्रकार हैं:

| पथ | उद्देश्य |
|------|------|
| `/etc/3m-ui/config.yaml` | पैनल कॉन्फ़िगरेशन |
| `/var/lib/3m-ui/3m-ui.db` | SQLite डेटाबेस |
| `/var/lib/3m-ui/listener-certs/` | नोड स्व-हस्ताक्षरित प्रमाणपत्र (**डेटाबेस के साथ इनका बैकअप लें**) |
| `/var/lib/3m-ui/mihomo/` | Mihomo कार्य डायरेक्टरी और `config.yaml` |
| `/var/lib/3m-ui/backups/` | `3m-ui backup` और अपडेट से पहले बने स्नैपशॉट |

सामान्य पर्यावरण चर:

| चर | विवरण |
|------|------|
| `THREE_M_UI_CONFIG` | कॉन्फ़िग फ़ाइल पथ, डिफ़ॉल्ट `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | डेटा डायरेक्टरी, डिफ़ॉल्ट `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | पैनल पाथ प्रीफ़िक्स, `server.web_path` को ओवरराइड करता है |
| `PANEL_PORT` / `THREE_M_UI_PORT` | पैनल पोर्ट ओवरराइड करें (इंस्टॉलेशन के समय प्रारंभिक पोर्ट के रूप में) |
| `THREE_M_UI_CHANNEL` | इंस्टॉल/अपडेट चैनल: `stable` (डिफ़ॉल्ट) या `pre` |
| `THREE_M_UI_REPO` | रिलीज़ स्रोत `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | `1` सेट करने पर रिलीज़ स्रोत सत्यापन आवश्यक होता है |
| `THREE_M_UI_MIHOMO_BINARY` | बाहरी Mihomo कर्नेल पथ निर्दिष्ट करें |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | पैनल मेमोरी सीमा और GC अनुपात (कम मेमोरी वाली मशीनों पर स्वतः कसा जाता है) |

JWT / क्रेडेंशियल कुंजियाँ पहली बार आरंभ होने पर यादृच्छिक रूप से बनती हैं (प्रत्येक 32 बाइट हेक्स); स्वयं भरने पर स्वतंत्र यादृच्छिक मान (≥ 32 बाइट) उपयोग करें, दस्तावेज़ के उदाहरणों का नहीं। क्रेडेंशियल कुंजी बदलने के बाद एन्क्रिप्ट करके संग्रहीत रिमोट क्लस्टर Token के लिए दोबारा लॉगिन करना होगा।

पहली बार आरंभ होने पर 32 अक्षरों वाला हेक्स `server.web_path` बनता है; प्रीफ़िक्स के बिना रूट पथ पर जाने पर 404 मिलता है। इसे कॉन्फ़िग में बदल सकते हैं या खाली स्ट्रिंग करके रूट पथ बहाल कर सकते हैं। पैनल पोर्ट `3m-ui config port <पोर्ट>` से बदलें; पैनल HTTPS सक्षम होने पर वास्तविक लिसन पोर्ट पैनल SSL सेटिंग्स से नियंत्रित होता है, इसे पैनल के "सिस्टम सेटिंग्स → SSL" में समायोजित करें। नए नोड का डिफ़ॉल्ट लिसन पोर्ट 10000～60000 में यादृच्छिक होता है (हल्का सैंपलिंग, पहले से लोडेड नोड पोर्ट से बचाकर; उलटी श्रेणी भी समर्थित), इसे हाथ से बदल सकते हैं या "यादृच्छिक पोर्ट" बटन दबा सकते हैं।

---

## आर्किटेक्चर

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

## बैकअप अनुशंसाएँ

`3m-ui backup` (और हर अपडेट से पहले) `3m-ui-snapshot-v1` प्रारूप का स्नैपशॉट बनाता है, जिसमें कॉन्फ़िगरेशन, एन्क्रिप्शन कुंजियाँ, SQLite/WAL, प्रमाणपत्र, ऐप डेटा, प्रोग्राम फ़ाइलें और सेवा परिभाषा शामिल होती हैं; यह डेटा डायरेक्टरी के `backups/` में संग्रहीत होता है। हाथ से कम से कम इनका बैकअप लें:

1. `3m-ui.db`
2. `listener-certs/`
3. पैनल `config.yaml` और Mihomo कॉन्फ़िगरेशन डायरेक्टरी

केवल बाइनरी अपडेट करते समय प्रमाणपत्र यथासंभव डिस्क से hydrate किए जाते हैं; डायरेक्टरी खो जाने पर नए स्व-हस्ताक्षरित प्रमाणपत्र बनते हैं और क्लाइंट को सदस्यता दोबारा लेनी होती है।

---

## आभार

इन ओपन-सोर्स परियोजनाओं और समुदायों के प्रति विशेष धन्यवाद:

- [Mihomo](https://github.com/MetaCubeX/mihomo) — मुख्य प्रॉक्सी इंजन और Listener कॉन्फ़िगरेशन मॉडल
- [acme.sh](https://github.com/acmesh-official/acme.sh) — SSH मेनू में प्रमाणपत्र आवेदन/परिनियोजन/नवीनीकरण
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — Listener कॉन्फ़िगरेशन उदाहरण और प्रोटोकॉल संदर्भ
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — पैनल इंटरैक्शन और संचालन विचारों का संदर्भ
- [Gin](https://github.com/gin-gonic/gin) — बैकएंड HTTP फ़्रेमवर्क
- [GORM](https://github.com/go-gorm/gorm) — डेटाबेस ORM
- [React](https://github.com/facebook/react) — फ्रंटएंड आधार
- [Ant Design](https://github.com/ant-design/ant-design) — UI कंपोनेंट
- [Lucide](https://github.com/lucide-icons/lucide) — आइकॉन (`lucide-react`, `frontend/src/icons.tsx` के माध्यम से अनुकूलित)
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — Mihomo रूटिंग कॉन्फ़िग और सरल नियम विचारों का संदर्भ
- [echs-top/proxy](https://github.com/echs-top/proxy) — Mihomo नियम और प्रॉक्सी-ग्रुप योजनाओं का संदर्भ
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — नियम सेट और mihomo रूटिंग टेम्पलेट का संदर्भ
- [Zustand](https://github.com/pmndrs/zustand) — फ्रंटएंड स्टेट प्रबंधन
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go, Node.js और समस्त ओपन-सोर्स समुदाय

योगदानकर्ता: [Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## लाइसेंस

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

commit `226c460` के बाद यह परियोजना **GNU General Public License v3.0** के अंतर्गत है। इससे पहले के commit और पहले प्रकाशित रिलीज़ **Eclipse Public License 2.0 (EPL-2.0)** के अंतर्गत रहते हैं, जिसे वापस नहीं लिया जा सकता।

[GNU General Public License v3.0](../../LICENSE)

तृतीय-पक्ष घटक: [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md)।

---

## भाषाएँ

पूर्ण अनुवाद (18 भाषाएँ): इस पृष्ठ के शीर्ष पर भाषा लिंक देखें, या मुख्य [README](../../README.md) खोलें।
