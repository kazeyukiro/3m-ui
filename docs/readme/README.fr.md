# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · [日本語](./README.ja.md) · [한국어](./README.ko.md) · [Español](./README.es.md) · **Français** · [Deutsch](./README.de.md) · [Русский](./README.ru.md) · [Português (Brasil)](./README.pt-BR.md) · [Tiếng Việt](./README.vi.md) · [Bahasa Indonesia](./README.id.md) · [ไทย](./README.th.md) · [Türkçe](./README.tr.md) · [العربية](./README.ar.md) · [हिन्दी](./README.hi.md) · [Polski](./README.pl.md) · [Українська](./README.uk.md)

**Panneau web d'administration pour serveur Mihomo**

> **Version stable d'abord :** l'installation et les mises à jour utilisent uniquement les Release officielles par défaut. Les pré-versions doivent être choisies explicitement. Les paquets complets et les images Docker incluent une version figée de Mihomo ; voir [Installation, mise à niveau et restauration](https://3m-ui.top/en/guide/install).

3m-ui est un panneau web auto-hébergé permettant de gérer les listeners, utilisateurs, abonnements et l'état d'exécution de [Mihomo](https://github.com/MetaCubeX/mihomo) sous Linux. Le panneau, les ressources frontend et le pilote SQLite sont compilés en un seul binaire Go, sans service de base de données externe.

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> Documentation : [https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · Site : [https://3m-ui.top/](https://3m-ui.top/)

---

## Fonctionnalités

| Domaine | Capacités |
|---------|-----------|
| **Nœuds** | Listeners pilotés par registre de protocoles : VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC (v4 / v5) / AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS, etc. ; Reality (avec analyse de cible), TLS auto-signé, certificats clients mTLS, certificats par lot en un clic, **multiplicateur de trafic**, validation d'exclusivité des champs de transport |
| **Utilisateurs et trafic** | **Création en un clic** (nom d'utilisateur/mot de passe/UUID aléatoires, liaison facultative à tous les nœuds), liaison de nœuds, quota de trafic, **comptabilisation par nœud** (facturé = réel × multiplicateur du nœud), expiration, limites d'IP/requêtes d'abonnement, comptage à partir de la première utilisation, renouvellement/réinitialisation périodique, étiquettes de groupe, fusion d'abonnements externes, actions par lot, token d'abonnement ; **graphiques d'historique du trafic**, vitesses montantes/descendantes en temps réel, purge de l'historique par utilisateur ou globale, jours de rétention configurables |
| **Abonnements** | Détection automatique par UA : Clash/Mihomo YAML, v2ray Base64 (`?target=v2ray` toujours en Base64), sing-box JSON ; `?target=` optionnel ; page HTML d'abonnement (avec carte de tendance du trafic) ; liens TUIC/HY2 avec SNI/`allow_insecure` et autres paramètres client |
| **Configuration** | Générer → valider → appliquer, séparés ; retour au `config.yaml` précédent en cas d'échec |
| **Telegram** | Alertes et commandes d'administration (Token + Chat ID requis) |
| **Cluster** | Enregistrer des panneaux distants, health checks, synchroniser les miroirs de nœuds, fusionner les abonnements ; **sélectionner les nœuds locaux par nom et les pousser** vers le distant (créés désactivés par défaut, nom/port modifiables) ; les tokens API distants sont stockés chiffrés avec la clé d'identifiants |
| **Sécurité** | Sessions web via cookies `HttpOnly` et `SameSite=Lax` (`Secure` en HTTPS), écritures protégées par un en-tête personnalisé contre le CSRF ; les clients API peuvent utiliser un Bearer JWT ; changement de mot de passe forcé à la première connexion, 2FA TOTP (rotation de session à l'activation/désactivation), **GitHub OAuth** optionnel, préfixe `web_path` aléatoire, chiffrement des identifiants, CORS |
| **Exploitation** | Démarrage/arrêt/mise à jour du cœur, Geo, SSL/ACME du panneau (wildcard DNS-01 inclus), sauvegarde/restauration par instantané, menu SSH, BBR, ouverture du pare-feu, enregistrement **Cloudflare WARP** en un clic (YAML WireGuard/MASQUE) |

### Documentation

- [Démarrage rapide (débutants)](https://3m-ui.top/en/guide/quick-start)
- [Installation, mise à niveau et restauration](https://3m-ui.top/en/guide/install)
- [Historique du trafic et vitesses en temps réel](https://3m-ui.top/en/guide/traffic-history)
- [Utilisateurs et trafic](https://3m-ui.top/en/guide/users-traffic) · [Limites utilisateur](https://3m-ui.top/en/guide/users-limits) · [Trafic par nœud et multiplicateur](https://3m-ui.top/en/guide/node-traffic)
- [SSL / ACME du panneau](https://3m-ui.top/en/guide/ssl-cert) · [Certificats de nœuds par lot](https://3m-ui.top/en/guide/batch-certificate)
- [Formats d'abonnement et target](https://3m-ui.top/en/guide/subscription-formats) · [Cluster / push](https://3m-ui.top/en/guide/cluster) · [Routage](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [Menu SSH](https://3m-ui.top/en/guide/ssh-menu) · [Sauvegarde et restauration](https://3m-ui.top/en/guide/backup-restore) · [Sécurité](https://3m-ui.top/en/guide/security)

Frontend : **React + Ant Design + Lucide Icons** (`frontend/`), intégré dans un unique binaire Go après compilation.

Artefacts de release : **édition entièrement statique** (`CGO_ENABLED=0` + modernc SQLite), sans `libsqlite3` système, compatible glibc / musl.

Paquets complets / Docker : `linux/amd64` · `arm64`. Le binaire autonome avancé prend aussi en charge `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x`, avec un noyau compatible à préparer vous-même.

## Démarrage rapide

Cinq étapes suffisent pour une première utilisation ; le guide complet se trouve dans [Guide de démarrage rapide](https://3m-ui.top/en/guide/quick-start).

1. **Installer** : connectez-vous en SSH au serveur Linux (amd64 / arm64, root) et exécutez la commande d'installation en une étape ci-dessous.
2. **Ouvrir le panneau** : à la fin de l'installation sont affichés `Panel URL`, `Initial administrator` et `Initial password`. Ouvrez `Panel URL` dans le navigateur ; l'adresse comporte un préfixe de chemin aléatoire et la racine renvoie 404, ce qui est normal. En cas d'oubli, exécutez `sudo 3m-ui` et choisissez **Access info** dans le menu.
3. **Se connecter et changer le mot de passe** : connectez-vous avec `admin` et le mot de passe initial, puis définissez un nouveau mot de passe lorsque demandé.
4. **Créer un nœud en un clic** : dans la carte de création en un clic en haut du tableau de bord, choisissez un type (VLESS + REALITY est recommandé, sans domaine ni certificat), laissez le nom vide si vous le souhaitez, puis cliquez sur **Create and get link**. Le panneau crée automatiquement l'entrée, un utilisateur dédié et les liens d'abonnement.
5. **Importer dans un client** : dans la fenêtre de résultat, choisissez votre client (Mihomo / Clash, sing-box, v2rayN / v2rayNG, etc.), copiez le lien d'abonnement ou scannez le QR code, puis sélectionnez le nœud et testez la connexion.

### Utiliser un assistant IA (facultatif)

Si vous disposez d'un assistant IA comme ChatGPT, Claude ou Cursor, collez-lui l'[invite d'installation IA](https://3m-ui.top/en/guide/ai-install-prompt) complète : il effectue d'abord les vérifications en lecture seule, attend votre confirmation avant d'exécuter le script officiel, puis vous guide pour créer un nœud et l'importer dans un client.

> Si la page ne s'ouvre pas ou si le client ne se connecte pas, vérifiez que le groupe de sécurité cloud et le pare-feu système autorisent le port du panneau (TCP `8080` par défaut) et le port réel du nœud (la création en un clic attribue un port libre entre `10000` et `60000` ; autorisez TCP/UDP selon le protocole). Après connexion, configurez HTTPS pour le panneau dans les paramètres système.

---

## Installation rapide

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

L'installation complète prend en charge Linux amd64 / arm64 et installe automatiquement le panneau, Mihomo en version figée et le service système. La configuration initiale et le mot de passe administrateur sont générés par le programme ; une configuration existante est conservée. Pour d'autres architectures, utilisez `--no-mihomo` avec un noyau préparé par vos soins ; voir les [notes d'installation](https://3m-ui.top/en/guide/install). L'URL imprimée à la fin contient un préfixe `web_path` aléatoire généré à la première installation (accéder à la racine renvoie 404) ; **Access info** dans le menu `3m-ui` permet de la retrouver.

Sortie principale après installation :

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <aléatoire, affiché une seule fois ; modification obligatoire à la première connexion>
```

### Commandes d'administration

`3m-ui` est le point d'entrée unique. Sans argument, il ouvre le menu SSH interactif ; avec argument, il exécute la sous-commande correspondante :

| Commande | Description |
|----------|-------------|
| `3m-ui` | Ouvrir le menu SSH interactif (services, mises à jour, sauvegardes, SSL/ACME, BBR, Geo, pare-feu, langue, …) |
| `3m-ui status` | Afficher l'état du service, le démarrage automatique et la version |
| `3m-ui start` / `restart` / `stop` | Démarrer, redémarrer ou arrêter le service |
| `3m-ui enable` / `disable` | Activer ou désactiver le démarrage automatique |
| `3m-ui logs [-f]` | Afficher les journaux récents ; `-f` les suit en continu |
| `3m-ui version` | Afficher version, informations de build, canal de mise à jour et Mihomo inclus |
| `3m-ui update [version\|pre]` | Mettre à jour vers la dernière stable, une version précise ou une pré-version |
| `3m-ui channel [stable\|pre] [--update]` | Voir ou changer le canal de mise à jour, avec mise à jour immédiate optionnelle |
| `3m-ui backup` | Arrêter le service, créer un instantané complet (configuration, données, certificats, programme et définition du service), puis le redémarrer |
| `3m-ui restore <snapshot.tar.gz>` | Restaurer l'installation et les données depuis un instantané |
| `3m-ui reset-admin` | Générer un nouveau mot de passe administrateur aléatoire ; les sessions existantes deviennent invalides |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | Secours SSH si le panneau est injoignable ; réinitialise l'écoute/SSL et réglages associés |
| `3m-ui healthcheck` | Sonder le panneau HTTP/HTTPS configuré |
| `3m-ui config show` | Afficher le `config.yaml` actuel |
| `3m-ui config port <port>` | Changer le port du panneau et redémarrer (avec SSL du panneau activé, l'écoute réelle dépend des réglages SSL) |
| `3m-ui lang [zh\|en\|auto]` | Définir la langue du menu SSH |
| `3m-ui uninstall [--purge]` | Désinstaller (`--purge` supprime aussi configuration et données) |
| `3m-ui help` | Afficher l'aide des commandes |

Mise à jour et désinstallation :

```bash
# Recommandé (une fois installé)
sudo 3m-ui update
# Version précise : sudo 3m-ui update v1.0.6
# Pré-version : sudo 3m-ui update pre
# Pour migrer depuis un ancien script d'installation, relancez d'abord la commande d'installation ci-dessus ; configuration et comptes sont conservés.

sudo 3m-ui uninstall
```

### Installation via une invite IA

Copiez l'invite dans ChatGPT / Claude / Cursor ou un autre assistant, et indiquez votre système (ex. Ubuntu 22.04) ainsi que la présence d'un accès SSH root. L'assistant doit seulement vous aider à exécuter le script officiel, sans le réécrire en commandes de sources inconnues. L'invite complète et les consignes sont dans la [documentation de l'invite IA](../ai-install-prompt.md).

Vous pouvez aussi charger l'invite en texte brut directement dans le presse-papiers avec `curl` :

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

L'invite ne fait que guider vers la commande officielle ci-dessous ; chaque téléchargement vérifie `SHA256SUMS` :

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Pour le canal optionnel test / pré-version (non par défaut), voir la [documentation de l'invite IA](../ai-install-prompt.md).

---

## Installation Docker

Sur un VPS Linux, téléchargez `docker-compose.yml` depuis la release et exécutez dans le même dossier :

```bash
docker compose up -d
docker compose logs 3m-ui
```

L'image est `ghcr.io/kazeyukiro/3m-ui:latest`, avec le panneau et Mihomo en version figée ; `latest` ne suit que les versions stables. La configuration, les secrets aléatoires et le compte administrateur sont initialisés automatiquement, et le premier mot de passe n'est imprimé qu'au premier démarrage. Le réseau host est utilisé par défaut : ouvrez les ports TCP/UDP réellement utilisés après avoir ajouté des nœuds. Un `docker-compose.bridge.yml` est aussi fourni (ne mappe que `127.0.0.1:8080` ; prévoyez votre propre reverse proxy TLS et les mappages de ports des nœuds), avec les notes de version figée, certificats et restauration ; voir la [documentation d'installation](https://3m-ui.top/en/guide/install).

---

## Compiler depuis les sources

Nécessite Node.js ≥ 22.23.4 et Go 1.26. Compilation manuelle :

```bash
# Frontend
cd frontend && npm install && npm run build

# Intégrer et compiler le backend (exemple amd64)
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

Des cibles `Makefile` sont disponibles : `make build` (génère les ressources frontend puis compile pour l'hôte), `make build-linux` (compilation statique pour toutes les architectures Linux officielles) et `make release` (ajoute les scripts d'installation/mise à jour).

Un binaire **Mihomo** compatible doit être installé sur la machine et indiqué dans la configuration.

---

## Points de configuration

Chemins par défaut des données et de la configuration :

| Chemin | Usage |
|--------|-------|
| `/etc/3m-ui/config.yaml` | Configuration du panneau |
| `/var/lib/3m-ui/3m-ui.db` | Base SQLite |
| `/var/lib/3m-ui/listener-certs/` | Certificats auto-signés des nœuds (**à sauvegarder avec la base de données**) |
| `/var/lib/3m-ui/mihomo/` | Répertoire de travail de Mihomo et `config.yaml` |
| `/var/lib/3m-ui/backups/` | Instantanés de `3m-ui backup` et d'avant mise à jour |

Variables d'environnement courantes :

| Variable | Description |
|----------|-------------|
| `THREE_M_UI_CONFIG` | Chemin du fichier de configuration, par défaut `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | Répertoire de données, par défaut `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | Préfixe de chemin du panneau, remplace `server.web_path` |
| `PANEL_PORT` / `THREE_M_UI_PORT` | Remplacent le port du panneau (port initial à l'installation) |
| `THREE_M_UI_CHANNEL` | Canal d'installation/mise à jour : `stable` (par défaut) ou `pre` |
| `THREE_M_UI_REPO` | Source de release `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | `1` exige la vérification de provenance de la release |
| `THREE_M_UI_MIHOMO_BINARY` | Chemin explicite d'un cœur Mihomo externe |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | Plafond mémoire du panneau et ratio GC (ajustés automatiquement sur machines à faible RAM) |

Les clés JWT et d'identifiants sont générées aléatoirement à la première initialisation (32 octets hexadécimaux chacune) ; si vous les définissez vous-même, utilisez des valeurs aléatoires indépendantes (≥ 32 octets), pas les exemples de la documentation. Après changement de la clé d'identifiants, les tokens de cluster distants chiffrés doivent se reconnecter.

La première initialisation génère un `server.web_path` hexadécimal de 32 caractères ; accéder à la racine sans préfixe renvoie 404. Modifiez-le dans la configuration ou videz-le pour restaurer la racine. Le port du panneau se change avec `3m-ui config port <port>` ; une fois HTTPS activé sur le panneau, les ports d'écoute réels sont contrôlés par les réglages SSL et se modifient dans Paramètres → SSL. Les nouveaux nœuds reçoivent par défaut un port aléatoire entre 10000 et 60000 (évitant les ports des nœuds déjà chargés), modifiable manuellement ou via le bouton « port aléatoire ».

---

## Architecture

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
     Mihomo (-t valider → appliquer / revenir en arrière)
```

---

## Recommandations de sauvegarde

`3m-ui backup` (et chaque mise à jour) crée un instantané au format `3m-ui-snapshot-v1` couvrant configuration, clés de chiffrement, SQLite/WAL, certificats, données applicatives, fichiers programme et définition du service, stocké dans `backups/` du répertoire de données. Une sauvegarde manuelle doit au minimum inclure :

1. `3m-ui.db`
2. `listener-certs/`
3. Le `config.yaml` du panneau et le répertoire de configuration de Mihomo

Lors d'une mise à jour du binaire seul, les certificats sont hydratés depuis le disque dans la mesure du possible ; si le répertoire est perdu, ils sont ré-auto-signés et les clients doivent récupérer l'abonnement à nouveau.

---

## Remerciements

Merci tout particulièrement aux projets et communautés open source suivants :

- [Mihomo](https://github.com/MetaCubeX/mihomo) — moteur proxy principal et modèle de configuration des listeners
- [acme.sh](https://github.com/acmesh-official/acme.sh) — émission/déploiement/renouvellement des certificats dans le menu SSH
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — exemples de listeners et référence de protocoles
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — référence d'interaction et d'exploitation du panneau
- [Gin](https://github.com/gin-gonic/gin) — framework HTTP du backend
- [GORM](https://github.com/go-gorm/gorm) — ORM de base de données
- [React](https://github.com/facebook/react) — base du frontend
- [Ant Design](https://github.com/ant-design/ant-design) — composants d'interface
- [Lucide](https://github.com/lucide-icons/lucide) — icônes (`lucide-react`, adaptées via `frontend/src/icons.tsx`)
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — référence de routage et de règles simplifiées Mihomo
- [echs-top/proxy](https://github.com/echs-top/proxy) — référence de règles et groupes de proxies Mihomo
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — référence de jeux de règles et modèles de routage mihomo
- [Zustand](https://github.com/pmndrs/zustand) — gestion d'état frontend
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go, Node.js et toute la communauté open source

Contributeurs : [Contributors](https://github.com/kazeyukiro/3m-ui/graphs/contributors)

---

## Star History

<a href="https://www.star-history.com/?repos=kazeyukiro%2F3m-ui&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&theme=dark&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=kazeyukiro/3m-ui&type=date&legend=top-left" />
 </picture>
</a>

## Licence

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

À partir du commit `226c460`, ce projet est distribué sous **GNU General Public License v3.0**. Les commits antérieurs et les versions déjà publiées restent sous **Eclipse Public License 2.0 (EPL-2.0)**, qui ne peut être révoquée.

[GNU General Public License v3.0](../../LICENSE)

Composants tiers : [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md).

---

## Langues

Traductions complètes (18 langues) : voir les liens de langue en haut de cette page ou ouvrir le [README](../../README.md) principal.
