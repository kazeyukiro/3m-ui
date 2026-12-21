# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · [日本語](./README.ja.md) · [한국어](./README.ko.md) · [Español](./README.es.md) · [Français](./README.fr.md) · [Deutsch](./README.de.md) · [Русский](./README.ru.md) · [Português (Brasil)](./README.pt-BR.md) · [Tiếng Việt](./README.vi.md) · [Bahasa Indonesia](./README.id.md) · **ไทย** · [Türkçe](./README.tr.md) · [العربية](./README.ar.md) · [हिन्दी](./README.hi.md) · [Polski](./README.pl.md) · [Українська](./README.uk.md)

**แผงควบคุมเว็บสำหรับเซิร์ฟเวอร์ Mihomo**

> **ให้ความสำคัญกับเวอร์ชันเสถียร:** การติดตั้งและอัปเดตใช้เฉพาะ Release ทางการเป็นค่าเริ่มต้น เวอร์ชันก่อนเผยแพร่ต้องเลือกเองอย่างชัดเจน แพ็กเกจติดตั้งแบบเต็มและอิมเมจ Docker มาพร้อม Mihomo เวอร์ชันที่ตรึงไว้ ดู [การติดตั้ง การอัปเกรด และการกู้คืน](https://3m-ui.top/en/guide/install)

3m-ui เป็นแผงควบคุมเว็บที่โฮสต์เองสำหรับจัดการ Listener ผู้ใช้ การสมัครสมาชิก และสถานะการทำงานของ [Mihomo](https://github.com/MetaCubeX/mihomo) บน Linux แผงควบคุม ทรัพยากรฟรอนต์เอนด์ และไดรเวอร์ SQLite ถูกคอมไพล์เป็นไบนารี Go เดียว จึงไม่ต้องใช้บริการฐานข้อมูลภายนอก

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> เอกสาร: [https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · เว็บไซต์: [https://3m-ui.top/](https://3m-ui.top/)

---

## คุณสมบัติ

| หมวด | ความสามารถ |
|------|-------------|
| **โหนด** | Listener ขับเคลื่อนด้วยทะเบียนโปรโตคอล: VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC (v4 / v5) / AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS ฯลฯ; Reality (พร้อมสแกนเป้าหมาย), TLS เซ็นเอง, ใบรับรองไคลเอนต์ mTLS, ใบรับรองแบบกลุ่มในคลิกเดียว, **ตัวคูณทราฟฟิก**, ตรวจสอบความขัดแย้งของฟิลด์ชั้นขนส่ง |
| **ผู้ใช้และทราฟฟิก** | **สร้างในคลิกเดียว** (ชื่อผู้ใช้/รหัสผ่าน/UUID แบบสุ่ม เลือกผูกทุกโหนดได้), ผูกโหนด, โควตาทราฟฟิก, **คิดแยกตามโหนด** (คิดเงิน = จริง × ตัวคูณโหนด), วันหมดอายุ, จำกัด IP/การดึงการสมัครสมาชิก, เริ่มนับจากการใช้งานครั้งแรก, ต่ออายุ/รีเซ็ตเป็นรอบ, แท็กกลุ่ม, รวมการสมัครสมาชิกภายนอก, ดำเนินการหลายรายการ, Token การสมัครสมาชิก; **กราฟประวัติทราฟฟิก**, ความเร็วอัปโหลด/ดาวน์โหลดแบบเรียลไทม์, ล้างประวัติรายผู้ใช้หรือทั้งหมด, ตั้งจำนวนวันเก็บข้อมูลได้ |
| **การสมัครสมาชิก** | ตรวจ UA อัตโนมัติสำหรับ Clash/Mihomo YAML, v2ray Base64 (`?target=v2ray` เป็น Base64 เสมอ), sing-box JSON; เลือก `?target=` ได้; หน้า HTML การสมัครสมาชิก (การ์ดแนวโน้มทราฟฟิก); ลิงก์แชร์ TUIC/HY2 มี SNI/`allow_insecure` และพารามิเตอร์ไคลเอนต์อื่น |
| **การกำหนดค่า** | สร้าง → ตรวจสอบ → นำไปใช้ แยกกัน; ล้มเหลวจะย้อนกลับ `config.yaml` ก่อนหน้า |
| **Telegram** | การแจ้งเตือนและคำสั่งจัดการ (ต้องมี Token + Chat ID) |
| **คลัสเตอร์** | ลงทะเบียนแผงระยะไกล ตรวจสุขภาพ ซิงก์สำเนาโหนด รวมการสมัครสมาชิก; **เลือกโหนดท้องถิ่นตามชื่อและผลักไปยังระยะไกล** (ปิดเป็นค่าเริ่มต้น แก้ชื่อ/พอร์ตได้); Token API ระยะไกลถูกเข้ารหัสเก็บด้วยคีย์ข้อมูลรับรอง |
| **ความปลอดภัย** | เซสชันเว็บใช้คุกกี้ `HttpOnly`, `SameSite=Lax` (`Secure` เมื่อ HTTPS) คำขอ escrita ตรวจเฮดเดอร์กำหนดเองเพื่อกัน CSRF; ไคลเอนต์ API ใช้ Bearer JWT ได้; บังคับเปลี่ยนรหัสผ่านเมื่อเข้าสู่ระบบครั้งแรก, ยืนยันตัวตนสองขั้น TOTP (หมุนเวียนเซสชันเมื่อเปิด/ปิด), **GitHub OAuth** แบบเลือกได้, คำนำหน้า `web_path` สุ่ม, เข้ารหัสข้อมูลรับรอง, CORS |
| **ปฏิบัติการ** | เริ่ม/หยุด/อัปเดตแกนกลาง, Geo, SSL/ACME ของแผง (รวม DNS-01 wildcard), สำรองและกู้คืนด้วยสแนปช็อต, เมนู SSH, BBR, เปิดพอร์ตไฟร์วอลล์, ลงทะเบียน **Cloudflare WARP** ในคลิกเดียว (YAML WireGuard/MASQUE) |

### เอกสาร

- [เริ่มต้นอย่างรวดเร็ว (สำหรับมือใหม่)](https://3m-ui.top/en/guide/quick-start)
- [การติดตั้ง การอัปเกรด และการกู้คืน](https://3m-ui.top/en/guide/install)
- [ประวัติทราฟฟิกและความเร็วเรียลไทม์](https://3m-ui.top/en/guide/traffic-history)
- [ผู้ใช้และทราฟฟิก](https://3m-ui.top/en/guide/users-traffic) · [ขีดจำกัดผู้ใช้](https://3m-ui.top/en/guide/users-limits) · [ทราฟฟิกตามโหนดและตัวคูณ](https://3m-ui.top/en/guide/node-traffic)
- [SSL / ACME ของแผง](https://3m-ui.top/en/guide/ssl-cert) · [ใบรับรองโหนดแบบกลุ่ม](https://3m-ui.top/en/guide/batch-certificate)
- [รูปแบบการสมัครสมาชิกและ target](https://3m-ui.top/en/guide/subscription-formats) · [คลัสเตอร์ / การผลัก](https://3m-ui.top/en/guide/cluster) · [การกำหนดเส้นทาง](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [เมนู SSH](https://3m-ui.top/en/guide/ssh-menu) · [สำรองและกู้คืน](https://3m-ui.top/en/guide/backup-restore) · [ความปลอดภัย](https://3m-ui.top/en/guide/security)

ฟรอนต์เอนด์: **React + Ant Design + Lucide Icons** (`frontend/`) หลัง-build จะถูกฝังในไบนารี Go เดียว

อาร์ติแฟกต์รีลีส: **ลิงก์แบบสแตติกทั้งหมด** (`CGO_ENABLED=0` + modernc SQLite) ไม่ต้องใช้ `libsqlite3` ของระบบ รองรับ glibc / musl

แพ็กเกจเต็ม / Docker: `linux/amd64` · `arm64` ไบนารีแผงแบบอิสระขั้นสูงรองรับเพิ่ม `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x` ซึ่งต้องเตรียมเคอร์เนลที่เข้ากันได้เอง

## เริ่มต้นอย่างรวดเร็ว

สำหรับการใช้งานครั้งแรกใช้เพียงห้าขั้นตอน คู่มือแบบละเอียดอยู่ใน [คู่มือเริ่มต้นอย่างรวดเร็ว](https://3m-ui.top/en/guide/quick-start)

1. **ติดตั้ง**: SSH เข้าเซิร์ฟเวอร์ Linux (amd64 / arm64 สิทธิ์ root) แล้วรันคำสั่งติดตั้งในขั้นตอนเดียวด้านล่าง
2. **เปิดแผงควบคุม**: เมื่อติดตั้งเสร็จจะแสดง `Panel URL`, `Initial administrator` และ `Initial password` ให้เปิด `Panel URL` ในเบราว์เซอร์ ที่อยู่มีคำนำหน้าพาธแบบสุ่มและการเข้าถึงพาธรากจะได้ 404 ซึ่งเป็นปกติ หากลืมให้รัน `sudo 3m-ui` แล้วเลือก **Access info** จากเมนู
3. **เข้าสู่ระบบและเปลี่ยนรหัสผ่าน**: เข้าสู่ระบบด้วย `admin` และรหัสผ่านเริ่มต้น แล้วตั้งรหัสผ่านใหม่ตามที่ระบบแจ้ง
4. **สร้างโหนดในคลิกเดียว**: ในการ์ดสร้างโหนดคลิกเดียวด้านบนแดชบอร์ด เลือกประเภท (แนะนำ VLESS + REALITY ไม่ต้องใช้โดเมนและใบรับรอง) จะเว้นชื่อว่างก็ได้ แล้วคลิก **Create and get link** แผงควบคุมจะสร้างอินบาวด์ ผู้ใช้เฉพาะ และลิงก์สมัครสมาชิกให้อัตโนมัติ
5. **นำเข้าสู่ไคลเอนต์**: ในหน้าต่างผลลัพธ์เลือกไคลเอนต์ที่ใช้ (Mihomo / Clash, sing-box, v2rayN / v2rayNG ฯลฯ) คัดลอกลิงก์สมัครสมาชิกหรือสแกน QR โค้ด แล้วเลือกโหนดและทดสอบการเชื่อมต่อ

### ใช้ผู้ช่วย AI (ไม่บังคับ)

หากคุณมีผู้ช่วย AI เช่น ChatGPT, Claude หรือ Cursor ให้วาง[พรอมต์ติดตั้ง AI](https://3m-ui.top/en/guide/ai-install-prompt) ทั้งหมดลงไป ผู้ช่วยจะตรวจสอบแบบอ่านอย่างเดียวก่อน รอการยืนยันจากคุณก่อนรันสคริปต์ทางการ แล้วพาคุณสร้างโหนดและนำเข้าไคลเอนต์

> หากเปิดหน้าไม่ได้หรือไคลเอนต์เชื่อมต่อไม่ได้ ให้ตรวจสอบว่ากลุ่มความปลอดภัยของผู้ให้บริการคลาวด์และไฟร์วอลล์ของระบบเปิดพอร์ตแผงควบคุม (ค่าเริ่มต้น TCP `8080`) และพอร์ตจริงของโหนด (การสร้างคลิกเดียวจะเลือกพอร์ตว่างในช่วง `10000–60000` เปิด TCP/UDP ตามโปรโตคอล) หลังเข้าสู่ระบบแนะนำให้ตั้งค่า HTTPS สำหรับแผงควบคุมในการตั้งค่าระบบ

---

## ติดตั้งด่วน

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

การติดตั้งแบบเต็มรองรับ Linux amd64 / arm64 และติดตั้งแผงควบคุม, Mihomo เวอร์ชันที่ตรึงไว้ และบริการระบบโดยอัตโนมัติ การกำหนดค่าเริ่มต้นและรหัสผ่านผู้ดูแลสร้างโดยโปรแกรม ค่าที่มีอยู่เดิมจะถูกเก็บไว้ สถาปัตยกรรมอื่นใช้ `--no-mihomo` พร้อมเคอร์เนลที่เตรียมเองได้ — ดู[เอกสารการติดตั้ง](https://3m-ui.top/en/guide/install) URL ที่พิมพ์ตอนท้ายมีคำนำหน้า `web_path` แบบสุ่มที่สร้างตอนติดตั้งครั้งแรก (เข้าถึงรากโดยตรงจะได้ 404) ใช้ **Access info** ในเมนู `3m-ui` เพื่อดูอีกครั้ง

ผลลัพธ์หลักหลังติดตั้ง:

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <สุ่ม แสดงครั้งเดียว ต้องเปลี่ยนเมื่อเข้าสู่ระบบครั้งแรก>
```

### คำสั่งจัดการ

`3m-ui` เป็นทางเข้าจัดการแบบรวม หากไม่ใส่พารามิเตอร์จะเปิดเมนู SSH แบบโต้ตอบ หากใส่พารามิเตอร์จะรันคำสั่งย่อยที่ตรงกัน:

| คำสั่ง | คำอธิบาย |
|--------|----------|
| `3m-ui` | เปิดเมนู SSH แบบโต้ตอบ (บริการ, อัปเดต, สำรอง, SSL/ACME, BBR, Geo, ไฟร์วอลล์, ภาษา ฯลฯ) |
| `3m-ui status` | แสดงสถานะบริการ การเริ่มอัตโนมัติ และเวอร์ชัน |
| `3m-ui start` / `restart` / `stop` | เริ่ม รีสตาร์ท หรือหยุดบริการ |
| `3m-ui enable` / `disable` | เปิดหรือปิดการเริ่มทำงานอัตโนมัติเมื่อบูต |
| `3m-ui logs [-f]` | ดูบันทึกล่าสุด; `-f` ติดตามต่อเนื่อง |
| `3m-ui version` | แสดงเวอร์ชัน ข้อมูลบิลด์ ช่องทางอัปเดต และ Mihomo ที่มาพร้อม |
| `3m-ui update [เวอร์ชัน\|pre]` | อัปเดตเป็นเสถียรล่าสุด เวอร์ชันที่ระบุ หรือรุ่นก่อนเผยแพร่ |
| `3m-ui channel [stable\|pre] [--update]` | ดูหรือสลับช่องทางอัปเดต และอัปเดตทันทีได้ |
| `3m-ui backup` | หยุดบริการ สร้างสแนปช็อตเต็ม (การกำหนดค่า ข้อมูล ใบรับรอง โปรแกรม และนิยามบริการ) แล้วเริ่มบริการใหม่ |
| `3m-ui restore <snapshot.tar.gz>` | กู้คืนการติดตั้งและข้อมูลจากสแนปช็อต |
| `3m-ui reset-admin` | สร้างรหัสผ่านผู้ดูแลแบบสุ่มใหม่ เซสชันเดิมเป็นโมฆะทันที |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | กู้ภัยผ่าน SSH เมื่อเข้าถึงแผงไม่ได้ รีเซ็ต listen/SSL และค่าที่เกี่ยวข้อง |
| `3m-ui healthcheck` | ตรวจสอบแผง HTTP/HTTPS ที่กำหนดค่าไว้ |
| `3m-ui config show` | แสดง `config.yaml` ปัจจุบัน |
| `3m-ui config port <พอร์ต>` | เปลี่ยนพอร์ตแผงและรีสตาร์ท (เมื่อเปิด SSL ของแผง พอร์ตที่ฟังจริงควบคุมโดยการตั้งค่า SSL) |
| `3m-ui lang [zh\|en\|auto]` | ตั้งภาษาของเมนู SSH |
| `3m-ui uninstall [--purge]` | ถอนการติดตั้ง (`--purge` ลบการกำหนดค่าและข้อมูลด้วย) |
| `3m-ui help` | แสดงความช่วยเหลือคำสั่ง |

อัปเดตและถอนการติดตั้ง:

```bash
# แนะนำ (หลังติดตั้งแล้ว)
sudo 3m-ui update
# ระบุเวอร์ชัน: sudo 3m-ui update v1.0.6
# รุ่นก่อนเผยแพร่: sudo 3m-ui update pre
# เมื่อย้ายจากสคริปต์ติดตั้งรุ่นเก่า ให้รันคำสั่งติดตั้งล่าสุดด้านบนอีกครั้งก่อน — การกำหนดค่าและบัญชีจะถูกเก็บไว้

sudo 3m-ui uninstall
```

### ติดตั้งด้วยพรอมต์ AI

คัดลอกพรอมต์ไปยัง ChatGPT / Claude / Cursor หรือผู้ช่วยอื่น พร้อมระบุระบบของคุณ (เช่น Ubuntu 22.04) และมี SSH root หรือไม่ ผู้ช่วยควรช่วยเพียงรันสคริปต์ทางการ ไม่เขียนใหม่เป็นคำสั่งจากแหล่งที่ไม่รู้จัก ดูพรอมต์เต็มและวิธีใช้ได้ที่[เอกสารพรอมต์ติดตั้ง AI](../ai-install-prompt.md)

หรือโหลดพรอมต์ข้อความล้วนเข้าคลิปบอร์ดด้วย `curl` แล้ววางได้เลย:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

พรอมต์จะแนะนำให้ใช้เพียงคำสั่งทางการบรรทัดเดียวด้านล่าง และทุกการดาวน์โหลดตรวจสอบ `SHA256SUMS`:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

สำหรับช่องทางทดสอบ / ก่อนเผยแพร่ (ไม่บังคับ ไม่ใช่ค่าเริ่มต้น) ดู[เอกสารพรอมต์ติดตั้ง AI](../ai-install-prompt.md)

---

## ติดตั้งด้วย Docker

บน VPS Linux ดาวน์โหลด `docker-compose.yml` จากรีลีสแล้วรันในไดเรกทอรีเดียวกัน:

```bash
docker compose up -d
docker compose logs 3m-ui
```

อิมเมจคือ `ghcr.io/kazeyukiro/3m-ui:latest` ประกอบด้วยแผงควบคุมและ Mihomo เวอร์ชันที่ตรึงไว้; `latest` ติดตามเฉพาะรุ่นเสถียร การกำหนดค่า คีย์ลับสุ่ม และผู้ดูแลจะเริ่มต้นอัตโนมัติ รหัสผ่านแรกพิมพ์เพียงครั้งเดียวเมื่อเริ่มครั้งแรก ใช้เน็ตเวิร์กโฮสต์เป็นค่าเริ่มต้น — หลังจากเพิ่มโหนดให้เปิดพอร์ต TCP/UDP ที่ใช้งานจริง มี `docker-compose.bridge.yml` ด้วย (แมปเพียง `127.0.0.1:8080`; ต้องเตรียม reverse proxy TLS และการแมปพอร์ตโหนดเอง) พร้อมคำแนะนำการตรึงเวอร์ชัน ใบรับรอง และการกู้คืน — ดู[เอกสารการติดตั้ง](https://3m-ui.top/en/guide/install)

---

## สร้างจากซอร์สโค้ด

ต้องใช้ Node.js ≥ 22.23.4 และ Go 1.26 สร้างด้วยตนเอง:

```bash
# ฟรอนต์เอนด์
cd frontend && npm install && npm run build

# ฝังและคอมไพล์แบ็กเอนด์ (ตัวอย่าง amd64)
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

มีเป้าหมายใน `Makefile` ด้วย: `make build` (สร้างทรัพยากรฟรอนต์เอนด์แล้วบิลด์สำหรับโฮสต์), `make build-linux` (บิลด์สแตติกสำหรับสถาปัตยกรรม Linux ทางการทั้งหมด), `make release` (รวมสคริปต์ติดตั้งและอัปเดต)

ขณะรันต้องมีไบนารี **Mihomo** ที่เข้ากันได้ติดตั้งอยู่ในเครื่องและชี้พาธในคอนฟิก

---

## หมายเหตุการกำหนดค่า

ตำแหน่งข้อมูลและการกำหนดค่าเริ่มต้น:

| พาธ | การใช้งาน |
|-----|-----------|
| `/etc/3m-ui/config.yaml` | การกำหนดค่าแผงควบคุม |
| `/var/lib/3m-ui/3m-ui.db` | ฐานข้อมูล SQLite |
| `/var/lib/3m-ui/listener-certs/` | ใบรับรองเซ็นเองของโหนด (**สำรองพร้อมฐานข้อมูล**) |
| `/var/lib/3m-ui/mihomo/` | ไดเรกทอรีทำงานของ Mihomo และ `config.yaml` |
| `/var/lib/3m-ui/backups/` | สแนปช็อตจาก `3m-ui backup` และก่อนอัปเดต |

ตัวแปรสภาพแวดล้อมที่ใช้บ่อย:

| ตัวแปร | คำอธิบาย |
|--------|----------|
| `THREE_M_UI_CONFIG` | พาธไฟล์คอนฟิก ค่าเริ่มต้น `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | ไดเรกทอรีข้อมูล ค่าเริ่มต้น `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | คำนำหน้าพาธแผง ทับ `server.web_path` |
| `PANEL_PORT` / `THREE_M_UI_PORT` | ทับพอร์ตแผง (พอร์ตเริ่มต้นตอนติดตั้ง) |
| `THREE_M_UI_CHANNEL` | ช่องทางติดตั้ง/อัปเดต: `stable` (ค่าเริ่มต้น) หรือ `pre` |
| `THREE_M_UI_REPO` | แหล่งรีลีส `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | ตั้ง `1` เพื่อบังคับตรวจสอบที่มาของรีลีส |
| `THREE_M_UI_MIHOMO_BINARY` | ระบุพาธแกนกลาง Mihomo ภายนอก |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | ขีดจำกัดหน่วยความจำและอัตรา GC ของแผง (ปรับอัตโนมัติบนเครื่อง RAM น้อย) |

คีย์ JWT / ข้อมูลรับรองถูกสร้างสุ่มเมื่อเริ่มต้นครั้งแรก (แต่ละคีย์ 32 ไบต์ hex); หากกำหนดเองให้ใช้ค่าสุ่มอิสระ (≥ 32 ไบต์) อย่าใช้ตัวอย่างในเอกสาร หลังเปลี่ยนคีย์ข้อมูลรับรอง Token คลัสเตอร์ระยะไกลที่เข้ารหัสไว้ต้องเข้าสู่ระบบใหม่

การเริ่มต้นครั้งแรกสร้าง `server.web_path` เป็น hex 32 ตัวอักษร; เข้าถึงรากโดยไม่มีคำนำหน้าจะได้ 404 แก้ในคอนฟิกหรือตั้งเป็นสตริงว่างเพื่อกลับไปใช้รากได้ เปลี่ยนพอร์ตแผงด้วย `3m-ui config port <พอร์ต>`; เมื่อเปิด HTTPS ของแผงแล้ว พอร์ตฟังจริงควบคุมโดยการตั้งค่า SSL ของแผง ปรับได้ที่ การตั้งค่า → SSL โหนดใหม่ได้พอร์ตสุ่ม 10000–60000 เป็นค่าเริ่มต้น (เลี่ยงพอร์ตโหนดที่โหลดไว้แล้ว) แก้มือหรือกดปุ่ม «พอร์ตสุ่ม» ได้

---

## สถาปัตยกรรม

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
     Mihomo (-t ตรวจสอบ → นำไปใช้ / ย้อนกลับ)
```

---

## คำแนะนำการสำรองข้อมูล

`3m-ui backup` (และการอัปเดตทุกครั้ง) จะสร้างสแนปช็อตรูปแบบ `3m-ui-snapshot-v1` ครอบคลุมการกำหนดค่า คีย์เข้ารหัส SQLite/WAL ใบรับรอง ข้อมูลแอป ไฟล์โปรแกรม และนิยามบริการ เก็บไว้ที่ `backups/` ในไดเรกทอรีข้อมูล การสำรองด้วยมืออย่างน้อยควรมี:

1. `3m-ui.db`
2. `listener-certs/`
3. `config.yaml` ของแผงและไดเรกทอรีคอนฟิก Mihomo

เมื่ออัปเดตเฉพาะไบนารี ใบรับรองจะถูก hydrate จากดิสก์เท่าที่ทำได้; หากไดเรกทอรีหายจะเซ็นเองใหม่และไคลเอนต์ต้องดึงการสมัครสมาชิกใหม่

---

## ขอบคุณ

ขอขอบคุณโครงการและชุมชนโอเพนซอร์สต่อไปนี้เป็นพิเศษ:

- [Mihomo](https://github.com/MetaCubeX/mihomo) — เอนจินพร็อกซีหลักและโมเดลคอนฟิก Listener
- [acme.sh](https://github.com/acmesh-official/acme.sh) — ขอ/ติดตั้ง/ต่ออายุใบรับรองในเมนู SSH
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — ตัวอย่างคอนฟิก Listener และอ้างอิงโปรโตคอล
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — อ้างอิงการโต้ตอบและแนวปฏิบัติของแผง
- [Gin](https://github.com/gin-gonic/gin) — เฟรมเวิร์ก HTTP ฝั่งแบ็กเอนด์
- [GORM](https://github.com/go-gorm/gorm) — ORM ฐานข้อมูล
- [React](https://github.com/facebook/react) — พื้นฐานฟรอนต์เอนด์
- [Ant Design](https://github.com/ant-design/ant-design) — คอมโพเนนต์ UI
- [Lucide](https://github.com/lucide-icons/lucide) — ไอคอน (`lucide-react` ปรับผ่าน `frontend/src/icons.tsx`)
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — อ้างอิงการกำหนดเส้นทางและกติกาแบบย่อของ Mihomo
- [echs-top/proxy](https://github.com/echs-top/proxy) — อ้างอิงกติกาและกลุ่มพร็อกซีของ Mihomo
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — อ้างอิงชุดกติกาและเทมเพลตการกำหนดเส้นทาง mihomo
- [Zustand](https://github.com/pmndrs/zustand) — จัดการสถานะฟรอนต์เอนด์
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go, Node.js และชุมชนโอเพนซอร์สทั้งหมด

ผู้มีส่วนร่วม: [Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## สัญญาอนุญาต

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

ตั้งแต่ commit `226c460` โครงการนี้ใช้ **GNU General Public License v3.0** ส่วน commit ก่อนหน้าและรีลีสที่เผยแพร่แล้วยังอยู่ภายใต้ **Eclipse Public License 2.0 (EPL-2.0)** ซึ่งเพิกถอนไม่ได้

[GNU General Public License v3.0](../../LICENSE)

คอมโพเนนต์ของบุคคลที่สาม: [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md)

---

## ภาษา

คำแปลครบถ้วน (18 ภาษา): ดูลิงก์ภาษาที่ด้านบนของหน้า หรือเปิด [README](../../README.md) หลัก
