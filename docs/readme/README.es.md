# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · [日本語](./README.ja.md) · [한국어](./README.ko.md) · **Español** · [Français](./README.fr.md) · [Deutsch](./README.de.md) · [Русский](./README.ru.md) · [Português (Brasil)](./README.pt-BR.md) · [Tiếng Việt](./README.vi.md) · [Bahasa Indonesia](./README.id.md) · [ไทย](./README.th.md) · [Türkçe](./README.tr.md) · [العربية](./README.ar.md) · [हिन्दी](./README.hi.md) · [Polski](./README.pl.md) · [Українська](./README.uk.md)

**Panel web de administración para servidores Mihomo**

> **Primero la estable:** la instalación y las actualizaciones usan solo versiones Release formales por defecto. Las pre-releases requieren una elección explícita. Los paquetes completos y las imágenes Docker incluyen una versión fijada de Mihomo; consulta [Instalación, actualización y recuperación](https://3m-ui.top/en/guide/install).

3m-ui es un panel web autoalojado para gestionar listeners, usuarios, suscripciones y el estado de ejecución de [Mihomo](https://github.com/MetaCubeX/mihomo) en Linux. El panel, los recursos del frontend y el controlador de SQLite se compilan en un único binario Go, sin necesidad de un servicio de base de datos externo.

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> Documentación: [https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · Sitio web: [https://3m-ui.top/](https://3m-ui.top/)

---

## Características

| Área | Capacidades |
|------|-------------|
| **Nodos** | Listeners basados en registro de protocolos: VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC (v4 / v5) / AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS y más; Reality (con escaneo de destino), TLS autofirmado, certificados de cliente mTLS, certificados en lote con un clic, **multiplicador de tráfico**, validación de exclusividad de campos de transporte |
| **Usuarios y tráfico** | **Creación con un clic** (usuario/contraseña/UUID aleatorios, opción de vincular todos los nodos), vínculo de nodos, cuota de tráfico, **medición por nodo** (facturación = real × multiplicador del nodo), vencimiento, límites de IP/solicitudes de suscripción, conteo desde el primer uso, renovación/restablecimiento periódico, etiquetas de grupo, fusión de suscripciones externas, acciones en lote, token de suscripción; **gráficas de historial de tráfico**, velocidades de subida/bajada en tiempo real, limpieza de historial por usuario o global, días de retención configurables |
| **Suscripciones** | Detección automática por UA de Clash/Mihomo YAML, v2ray Base64 (`?target=v2ray` siempre Base64), sing-box JSON; `?target=` opcional; página HTML de suscripción (con tarjeta de tendencia de tráfico); enlaces TUIC/HY2 con SNI/`allow_insecure` y otros parámetros de cliente |
| **Configuración** | Generar → validar → aplicar, separados; revierte al `config.yaml` anterior si falla |
| **Telegram** | Alertas y comandos de administración (requiere Token + Chat ID) |
| **Clúster** | Registrar paneles remotos, comprobación de salud, sincronizar espejos de nodos, fusionar suscripciones; **seleccionar nodos locales por nombre y empujarlos** al remoto (creados deshabilitados por defecto, nombre/puerto editables); los tokens API remotos se almacenan cifrados con la clave de credenciales |
| **Seguridad** | Las sesiones web usan cookies `HttpOnly` y `SameSite=Lax` (`Secure` sobre HTTPS), y las escrituras exigen una cabecera personalizada para evitar CSRF; los clientes API pueden usar Bearer JWT; cambio obligatorio de contraseña en el primer inicio, verificación en dos pasos TOTP (rota la sesión al activar/desactivar), **GitHub OAuth** opcional, prefijo `web_path` aleatorio, cifrado de credenciales, CORS |
| **Operación** | Inicio/parada/actualización del núcleo, Geo, SSL/ACME del panel (incluye wildcard DNS-01), copia de seguridad y restauración por instantáneas, menú SSH, BBR, apertura de firewall, registro **Cloudflare WARP** con un clic (YAML WireGuard/MASQUE) |

### Documentación

- [Inicio rápido (principiantes)](https://3m-ui.top/en/guide/quick-start)
- [Instalación, actualización y recuperación](https://3m-ui.top/en/guide/install)
- [Historial de tráfico y velocidades en tiempo real](https://3m-ui.top/en/guide/traffic-history)
- [Usuarios y tráfico](https://3m-ui.top/en/guide/users-traffic) · [Límites de usuario](https://3m-ui.top/en/guide/users-limits) · [Tráfico por nodo y multiplicador](https://3m-ui.top/en/guide/node-traffic)
- [SSL / ACME del panel](https://3m-ui.top/en/guide/ssl-cert) · [Certificados de nodo en lote](https://3m-ui.top/en/guide/batch-certificate)
- [Formatos de suscripción y target](https://3m-ui.top/en/guide/subscription-formats) · [Clúster / push](https://3m-ui.top/en/guide/cluster) · [Enrutamiento](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [Menú SSH](https://3m-ui.top/en/guide/ssh-menu) · [Copia de seguridad y restauración](https://3m-ui.top/en/guide/backup-restore) · [Seguridad](https://3m-ui.top/en/guide/security)

Frontend: **React + Ant Design + Lucide Icons** (`frontend/`), incrustado en un único binario Go tras compilar.

Artefactos de release: **enlazado totalmente estático** (`CGO_ENABLED=0` + modernc SQLite), sin necesidad de `libsqlite3` del sistema, compatible con glibc / musl.

Paquetes completos / Docker: `linux/amd64` · `arm64`. El binario independiente avanzado también admite `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x`, y requiere que prepares un núcleo compatible.

## Inicio rápido

Para empezar bastan cinco pasos; la guía completa está en [Guía de inicio rápido](https://3m-ui.top/en/guide/quick-start).

1. **Instalar**: conéctese por SSH al servidor Linux (amd64 / arm64, root) y ejecute el comando de instalación en un solo paso que aparece abajo.
2. **Abrir el panel**: al terminar se imprimen `Panel URL`, `Initial administrator` y `Initial password`. Abra `Panel URL` en el navegador; la dirección incluye un prefijo de ruta aleatorio y la raíz devuelve 404, lo que es normal. Si la pierde, ejecute `sudo 3m-ui` y elija **Access info** en el menú.
3. **Iniciar sesión y cambiar la contraseña**: inicie sesión con `admin` y la contraseña inicial, y establezca una nueva cuando se le solicite.
4. **Crear un nodo con un clic**: en la tarjeta de creación con un clic situada en la parte superior del panel, elija un tipo (se recomienda VLESS + REALITY, sin dominio ni certificado), deje el nombre vacío si lo desea y haga clic en **Create and get link**. El panel crea automáticamente la entrada, un usuario dedicado y los enlaces de suscripción.
5. **Importar en el cliente**: en el diálogo de resultado elija su cliente (Mihomo / Clash, sing-box, v2rayN / v2rayNG, etc.), copie el enlace de suscripción o escanee el código QR, seleccione el nodo y pruebe la conexión.

### Usar un asistente de IA (opcional)

Si tiene un asistente de IA como ChatGPT, Claude o Cursor, pegue en él el [prompt de instalación con IA](https://3m-ui.top/en/guide/ai-install-prompt) completo: primero hará las comprobaciones de solo lectura, esperará su confirmación antes de ejecutar el script oficial y le guiará para crear un nodo e importarlo en el cliente.

> Si la página no abre o el cliente no conecta, compruebe que el grupo de seguridad del proveedor y el cortafuegos del sistema permitan el puerto del panel (TCP `8080` por defecto) y el puerto real del nodo (la creación con un clic asigna un puerto libre entre `10000` y `60000`; permita TCP/UDP según el protocolo). Tras iniciar sesión, configure HTTPS para el panel en los ajustes del sistema.

---

## Instalación rápida

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

La instalación completa admite Linux amd64 / arm64 e instala el panel, Mihomo en versión fijada y el servicio del sistema. La configuración inicial y la contraseña de administrador se generan automáticamente; si la configuración ya existe se conserva. Otras arquitecturas pueden usar `--no-mihomo` con un núcleo propio; consulta las [notas de instalación](https://3m-ui.top/en/guide/install). La URL impresa al final incluye un prefijo `web_path` aleatorio creado en la primera instalación (acceder a la raíz devuelve 404); usa **Access info** en el menú de `3m-ui` para volver a verla.

Salida principal tras la instalación:

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <aleatoria, mostrada una sola vez; debe cambiarse al iniciar sesión>
```

### Comandos de administración

`3m-ui` es el punto de entrada unificado. Sin argumentos abre el menú SSH interactivo; con argumentos ejecuta el subcomando correspondiente:

| Comando | Descripción |
|---------|-------------|
| `3m-ui` | Abrir el menú SSH interactivo (servicios, actualizaciones, copias, SSL/ACME, BBR, Geo, firewall, idioma, …) |
| `3m-ui status` | Ver estado del servicio, inicio automático y versión |
| `3m-ui start` / `restart` / `stop` | Iniciar, reiniciar o detener el servicio |
| `3m-ui enable` / `disable` | Activar o desactivar el inicio automático |
| `3m-ui logs [-f]` | Ver registros recientes; `-f` los sigue en tiempo real |
| `3m-ui version` | Mostrar versión, información de compilación, canal de actualización y Mihomo incluido |
| `3m-ui update [versión\|pre]` | Actualizar a la última estable, una versión concreta o pre-release |
| `3m-ui channel [stable\|pre] [--update]` | Ver o cambiar el canal de actualización, con actualización inmediata opcional |
| `3m-ui backup` | Detener el servicio, crear una instantánea completa (configuración, datos, certificados, programa y definición del servicio) y reanudarlo |
| `3m-ui restore <snapshot.tar.gz>` | Restaurar instalación y datos desde una instantánea |
| `3m-ui reset-admin` | Generar una nueva contraseña aleatoria de administrador; las sesiones existentes se invalidan |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | Rescate por SSH si el panel no responde; restablece escucha/SSL y ajustes relacionados |
| `3m-ui healthcheck` | Comprobar el panel HTTP/HTTPS configurado |
| `3m-ui config show` | Mostrar el `config.yaml` actual |
| `3m-ui config port <puerto>` | Cambiar el puerto del panel y reiniciar (con SSL del panel activo, la escucha real la controla la configuración SSL) |
| `3m-ui lang [zh\|en\|auto]` | Configurar el idioma del menú SSH |
| `3m-ui uninstall [--purge]` | Desinstalar (`--purge` también elimina configuración y datos) |
| `3m-ui help` | Mostrar la ayuda de comandos |

Actualizar y desinstalar:

```bash
# Recomendado (una vez instalado)
sudo 3m-ui update
# Fijar versión: sudo 3m-ui update v1.0.6
# Pre-release: sudo 3m-ui update pre
# Al migrar desde un script de instalación antiguo, vuelve a ejecutar primero el comando de instalación anterior; la configuración y las cuentas se conservan.

sudo 3m-ui uninstall
```

### Instalación mediante prompt de IA

Copia el prompt en ChatGPT / Claude / Cursor u otro asistente e indica tu sistema (p. ej. Ubuntu 22.04) y si ya tienes SSH root. El asistente solo debe ayudar a ejecutar el script oficial y no reescribirlo con comandos de fuentes desconocidas. El prompt completo y las instrucciones están en la [documentación del prompt de IA](../ai-install-prompt.md).

También puedes cargar el prompt en texto plano directamente en el portapapeles con `curl` y pegarlo:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

El prompt solo guía hacia el comando oficial de una línea siguiente; todas las descargas verifican `SHA256SUMS`:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Para el canal opcional de pruebas / pre-release (no predeterminado), consulta la [documentación del prompt de IA](../ai-install-prompt.md).

---

## Instalación con Docker

En un VPS Linux, descarga `docker-compose.yml` del release y ejecuta en el mismo directorio:

```bash
docker compose up -d
docker compose logs 3m-ui
```

La imagen es `ghcr.io/kazeyukiro/3m-ui:latest`, incluye el panel y Mihomo en versión fijada; `latest` solo sigue versiones estables. La configuración, los secretos aleatorios y el administrador se inicializan automáticamente, y la primera contraseña se imprime una sola vez al primer arranque. Se usa red host por defecto: abre los puertos TCP/UDP que realmente uses tras añadir nodos. También se ofrece `docker-compose.bridge.yml` (solo mapea `127.0.0.1:8080`; aporta tu propio proxy inverso TLS y mapeos de puertos de nodos), junto con notas de fijación de versión, certificados y restauración; consulta la [documentación de instalación](https://3m-ui.top/en/guide/install).

---

## Compilar desde el código fuente

Requiere Node.js ≥ 22.23.4 y Go 1.26. Compilación manual:

```bash
# Frontend
cd frontend && npm install && npm run build

# Incrustar y compilar el backend (ejemplo amd64)
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

También hay objetivos de `Makefile`: `make build` (genera los recursos del frontend y compila para el host), `make build-linux` (compilación estática para todas las arquitecturas oficiales de Linux) y `make release` (añade scripts de instalación y actualización).

En tiempo de ejecución se necesita un binario **Mihomo** compatible instalado en la máquina y apuntado en la configuración.

---

## Notas de configuración

Rutas predeterminadas de datos y configuración:

| Ruta | Uso |
|------|-----|
| `/etc/3m-ui/config.yaml` | Configuración del panel |
| `/var/lib/3m-ui/3m-ui.db` | Base de datos SQLite |
| `/var/lib/3m-ui/listener-certs/` | Certificados autofirmados de nodos (**cópialos junto con la base de datos**) |
| `/var/lib/3m-ui/mihomo/` | Directorio de trabajo de Mihomo y `config.yaml` |
| `/var/lib/3m-ui/backups/` | Instantáneas de `3m-ui backup` y previas a actualizaciones |

Variables de entorno frecuentes:

| Variable | Descripción |
|----------|-------------|
| `THREE_M_UI_CONFIG` | Ruta del archivo de configuración, por defecto `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | Directorio de datos, por defecto `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | Prefijo de ruta del panel; sobrescribe `server.web_path` |
| `PANEL_PORT` / `THREE_M_UI_PORT` | Sobrescriben el puerto del panel (puerto inicial en la instalación) |
| `THREE_M_UI_CHANNEL` | Canal de instalación/actualización: `stable` (por defecto) o `pre` |
| `THREE_M_UI_REPO` | Origen del release `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | `1` exige verificación de procedencia del release |
| `THREE_M_UI_MIHOMO_BINARY` | Ruta explícita a un núcleo Mihomo externo |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | Límite de memoria del panel y ratio de GC (ajuste automático en equipos con poca RAM) |

Las claves JWT y de credenciales se generan aleatoriamente en la primera inicialización (32 bytes en hexadecimal cada una); si las defines manualmente, usa valores aleatorios independientes (≥ 32 bytes) y no los ejemplos de la documentación. Si cambias la clave de credenciales, los tokens de clúster remotos cifrados deberán iniciar sesión de nuevo.

La primera inicialización genera un `server.web_path` hexadecimal de 32 caracteres; acceder a la raíz sin el prefijo devuelve 404. Puedes cambiarlo en la configuración o dejarlo vacío para restaurar la raíz. El puerto del panel se cambia con `3m-ui config port <puerto>`; con HTTPS del panel activado, los puertos de escucha reales los controla la configuración SSL del panel y deben ajustarse en Configuración → SSL. Los nodos nuevos reciben por defecto un puerto aleatorio entre 10000 y 60000 (evitando puertos de nodos ya cargados), editable a mano o con el botón «puerto aleatorio».

---

## Arquitectura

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
     Mihomo (-t validar → aplicar / revertir)
```

---

## Recomendaciones de copia de seguridad

`3m-ui backup` (y cada actualización) crea una instantánea en formato `3m-ui-snapshot-v1` que incluye configuración, claves de cifrado, SQLite/WAL, certificados, datos de la aplicación, archivos del programa y definición del servicio, guardada en `backups/` dentro del directorio de datos. Una copia manual debería incluir al menos:

1. `3m-ui.db`
2. `listener-certs/`
3. El `config.yaml` del panel y el directorio de configuración de Mihomo

Al actualizar solo el binario, los certificados se hidratan desde disco cuando es posible; si el directorio se pierde se vuelven a autofirmar y los clientes deben volver a obtener la suscripción.

---

## Agradecimientos

Gracias especiales a estos proyectos y comunidades de código abierto:

- [Mihomo](https://github.com/MetaCubeX/mihomo) — motor proxy principal y modelo de configuración de listeners
- [acme.sh](https://github.com/acmesh-official/acme.sh) — emisión/despliegue/renovación de certificados en el menú SSH
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — ejemplos de listeners y referencia de protocolos
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — referencia de interacción y operación del panel
- [Gin](https://github.com/gin-gonic/gin) — framework HTTP del backend
- [GORM](https://github.com/go-gorm/gorm) — ORM de base de datos
- [React](https://github.com/facebook/react) — base del frontend
- [Ant Design](https://github.com/ant-design/ant-design) — componentes de UI
- [Lucide](https://github.com/lucide-icons/lucide) — iconos (`lucide-react`, adaptados en `frontend/src/icons.tsx`)
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — referencia de enrutamiento y reglas simplificadas de Mihomo
- [echs-top/proxy](https://github.com/echs-top/proxy) — referencia de reglas y grupos de proxies de Mihomo
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — referencia de conjuntos de reglas y plantillas de enrutamiento de mihomo
- [Zustand](https://github.com/pmndrs/zustand) — gestión de estado del frontend
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go, Node.js y toda la comunidad de código abierto

Colaboradores: [Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## Licencia

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

Desde el commit `226c460`, este proyecto se distribuye bajo **GNU General Public License v3.0**. Los commits anteriores y las versiones ya publicadas siguen bajo **Eclipse Public License 2.0 (EPL-2.0)**, que no puede revocarse.

[GNU General Public License v3.0](../../LICENSE)

Componentes de terceros: [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md).

---

## Idiomas

Traducciones completas (18 idiomas): consulta los enlaces de idioma al inicio o abre el [README](../../README.md) principal.
