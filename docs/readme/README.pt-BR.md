# 3m-ui

<p align="center">
  <img src="../../frontend/public/logo.png" alt="3m-ui logo" width="160" />
</p>

> Languages / 语言: [README](../../README.md) · [English](./README.en.md) · [简体中文](./README.zh-CN.md) · [繁體中文](./README.zh-TW.md) · [日本語](./README.ja.md) · [한국어](./README.ko.md) · [Español](./README.es.md) · [Français](./README.fr.md) · [Deutsch](./README.de.md) · [Русский](./README.ru.md) · **Português (Brasil)** · [Tiếng Việt](./README.vi.md) · [Bahasa Indonesia](./README.id.md) · [ไทย](./README.th.md) · [Türkçe](./README.tr.md) · [العربية](./README.ar.md) · [हिन्दी](./README.hi.md) · [Polski](./README.pl.md) · [Українська](./README.uk.md)

**Painel web de administração para servidor Mihomo**

> **Estável primeiro:** a instalação e as atualizações usam apenas Releases formais por padrão. Pré-releases exigem escolha explícita. Pacotes completos e imagens Docker incluem uma versão fixada do Mihomo; veja [Instalação, atualização e recuperação](https://3m-ui.top/en/guide/install).

3m-ui é um painel web auto-hospedado para gerenciar listeners, usuários, assinaturas e o estado de execução do [Mihomo](https://github.com/MetaCubeX/mihomo) no Linux. O painel, os recursos do frontend e o driver SQLite são compilados em um único binário Go, sem necessidade de serviço de banco de dados externo.

[![Go](https://img.shields.io/github/go-mod/go-version/kazeyukiro/3m-ui?filename=backend%2Fgo.mod)](../../backend/go.mod)
> Documentação: [https://3m-ui.top/en/docs/](https://3m-ui.top/en/docs/) · Site: [https://3m-ui.top/](https://3m-ui.top/)

---

## Recursos

| Área | Capacidades |
|------|-------------|
| **Nós** | Listeners orientados por registro de protocolos: VLESS / VMess / Trojan / Shadowsocks / Hysteria2 / TUIC (v4 / v5) / AnyTLS / Snell / ShadowQUIC / Mieru / Sudoku / TrustTunnel / Naive / HTTP / SOCKS e outros; Reality (com varredura de destino), TLS autoassinado, certificados de cliente mTLS, certificados em lote com um clique, **multiplicador de tráfego**, validação de exclusividade de campos de transporte |
| **Usuários e tráfego** | **Criação com um clique** (usuário/senha/UUID aleatórios, opção de vincular todos os nós), vínculo de nós, cota de tráfego, **medição por nó** (cobrança = real × multiplicador do nó), expiração, limites de IP/solicitações de assinatura, contagem a partir do primeiro uso, renovação/reset periódicos, tags de grupo, fusão de assinaturas externas, ações em lote, token de assinatura; **gráficos de histórico de tráfego**, velocidades de upload/download em tempo real, limpeza de histórico por usuário ou global, dias de retenção configuráveis |
| **Assinaturas** | Detecção automática por UA de Clash/Mihomo YAML, v2ray Base64 (`?target=v2ray` sempre Base64), sing-box JSON; `?target=` opcional; página HTML de assinatura (com cartão de tendência de tráfego); links TUIC/HY2 com SNI/`allow_insecure` e outros parâmetros de cliente |
| **Configuração** | Gerar → validar → aplicar separadamente; reverte para o `config.yaml` anterior em caso de falha |
| **Telegram** | Alertas e comandos de administração (requer Token + Chat ID) |
| **Cluster** | Registrar painéis remotos, verificação de saúde, sincronizar espelhos de nós, fundir assinaturas; **selecionar nós locais por nome e enviá-los** ao remoto (criados desativados por padrão, nome/porta editáveis); tokens de API remotos são armazenados criptografados com a chave de credenciais |
| **Segurança** | Sessões web usam cookies `HttpOnly` e `SameSite=Lax` (`Secure` em HTTPS), gravações exigem cabeçalho personalizado contra CSRF; clientes de API podem usar Bearer JWT; troca obrigatória de senha no primeiro login, verificação em duas etapas TOTP (rotaciona a sessão ao ativar/desativar), **GitHub OAuth** opcional, prefixo `web_path` aleatório, criptografia de credenciais, CORS |
| **Operação** | Iniciar/parar/atualizar núcleo, Geo, SSL/ACME do painel (incluindo wildcard DNS-01), backup e restauração por snapshot, menu SSH, BBR, liberação de firewall, registro **Cloudflare WARP** com um clique (YAML WireGuard/MASQUE) |

### Documentação

- [Início rápido (iniciantes)](https://3m-ui.top/en/guide/quick-start)
- [Instalação, atualização e recuperação](https://3m-ui.top/en/guide/install)
- [Histórico de tráfego e velocidades em tempo real](https://3m-ui.top/en/guide/traffic-history)
- [Usuários e tráfego](https://3m-ui.top/en/guide/users-traffic) · [Limites de usuário](https://3m-ui.top/en/guide/users-limits) · [Tráfego por nó e multiplicador](https://3m-ui.top/en/guide/node-traffic)
- [SSL / ACME do painel](https://3m-ui.top/en/guide/ssl-cert) · [Certificados de nó em lote](https://3m-ui.top/en/guide/batch-certificate)
- [Formatos de assinatura e target](https://3m-ui.top/en/guide/subscription-formats) · [Cluster / push](https://3m-ui.top/en/guide/cluster) · [Roteamento](https://3m-ui.top/en/guide/routing)
- [Cloudflare WARP](https://3m-ui.top/en/guide/warp) · [Menu SSH](https://3m-ui.top/en/guide/ssh-menu) · [Backup e restauração](https://3m-ui.top/en/guide/backup-restore) · [Segurança](https://3m-ui.top/en/guide/security)

Frontend: **React + Ant Design + Lucide Icons** (`frontend/`), embutido em um único binário Go após a compilação.

Artefatos de release: **totalmente estático** (`CGO_ENABLED=0` + modernc SQLite), sem `libsqlite3` do sistema, compatível com glibc / musl.

Pacotes completos / Docker: `linux/amd64` · `arm64`. O binário autônomo avançado também suporta `armv7` · `armv6` · `386` · `riscv64` · `loong64` · `ppc64le` · `s390x`, exigindo um núcleo compatível preparado por você.

## Início rápido

Cinco passos bastam para começar; o guia completo está em [Guia de início rápido](https://3m-ui.top/en/guide/quick-start).

1. **Instalar**: conecte-se via SSH ao servidor Linux (amd64 / arm64, root) e execute o comando de instalação em um passo abaixo.
2. **Abrir o painel**: ao final são impressos `Panel URL`, `Initial administrator` e `Initial password`. Abra `Panel URL` no navegador; o endereço contém um prefixo de caminho aleatório e a raiz retorna 404, o que é normal. Se esquecer, execute `sudo 3m-ui` e escolha **Access info** no menu.
3. **Entrar e alterar a senha**: faça login com `admin` e a senha inicial e defina uma nova senha quando solicitado.
4. **Criar um nó com um clique**: no cartão de criação com um clique no topo do painel, escolha o tipo (VLESS + REALITY é recomendado, sem domínio nem certificado), deixe o nome vazio se quiser e clique em **Create and get link**. O painel cria automaticamente a entrada, um usuário dedicado e os links de assinatura.
5. **Importar no cliente**: na janela de resultado escolha seu cliente (Mihomo / Clash, sing-box, v2rayN / v2rayNG etc.), copie o link de assinatura ou leia o QR code, selecione o nó e teste a conexão.

### Usar um assistente de IA (opcional)

Se você tiver um assistente de IA como ChatGPT, Claude ou Cursor, cole nele o [prompt de instalação com IA](https://3m-ui.top/en/guide/ai-install-prompt) completo: ele faz as verificações somente leitura primeiro, aguarda sua confirmação antes de executar o script oficial e orienta você a criar um nó e importá-lo no cliente.

> Se a página não abrir ou o cliente não conectar, verifique se o grupo de segurança da nuvem e o firewall do sistema liberam a porta do painel (TCP `8080` por padrão) e a porta real do nó (a criação com um clique aloca uma porta livre entre `10000` e `60000`; libere TCP/UDP conforme o protocolo). Após entrar, configure HTTPS para o painel nas configurações do sistema.

---

## Instalação rápida

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

A instalação completa suporta Linux amd64 / arm64 e instala o painel, o Mihomo em versão fixada e o serviço do sistema automaticamente. A configuração inicial e a senha de administrador são geradas pelo programa; configurações existentes são preservadas. Outras arquiteturas podem usar `--no-mihomo` com um núcleo próprio — veja as [notas de instalação](https://3m-ui.top/en/guide/install). A URL impressa ao final inclui um prefixo `web_path` aleatório gerado na primeira instalação (acessar a raiz retorna 404); use **Access info** no menu do `3m-ui` para vê-la novamente.

Saída principal após a instalação:

```text
Panel URL: http://SERVER_IP:8080/<web_path>/
Initial administrator: admin
Initial password: <aleatória, exibida uma única vez; troca obrigatória no primeiro login>
```

### Comandos de administração

`3m-ui` é a entrada unificada. Sem argumentos abre o menu SSH interativo; com argumentos executa o subcomando correspondente:

| Comando | Descrição |
|---------|-----------|
| `3m-ui` | Abrir o menu SSH interativo (serviços, atualizações, backup, SSL/ACME, BBR, Geo, firewall, idioma, …) |
| `3m-ui status` | Mostrar status do serviço, inicialização automática e versão |
| `3m-ui start` / `restart` / `stop` | Iniciar, reiniciar ou parar o serviço |
| `3m-ui enable` / `disable` | Ativar ou desativar a inicialização automática |
| `3m-ui logs [-f]` | Ver logs recentes; `-f` acompanha em tempo real |
| `3m-ui version` | Mostrar versão, informações de build, canal de atualização e Mihomo incluído |
| `3m-ui update [versão\|pre]` | Atualizar para a última estável, versão específica ou pré-release |
| `3m-ui channel [stable\|pre] [--update]` | Ver ou trocar o canal de atualização, com atualização imediata opcional |
| `3m-ui backup` | Parar o serviço, criar um snapshot completo (configuração, dados, certificados, programa e definição do serviço) e retomá-lo |
| `3m-ui restore <snapshot.tar.gz>` | Restaurar instalação e dados a partir de um snapshot |
| `3m-ui reset-admin` | Gerar nova senha aleatória de administrador; sessões antigas ficam inválidas |
| `3m-ui reset-config [--panel\|--access\|--public\|--all] [--yes]` | Resgate via SSH quando o painel está inacessível; redefine listen/SSL e afins |
| `3m-ui healthcheck` | Testar o painel HTTP/HTTPS configurado |
| `3m-ui config show` | Mostrar o `config.yaml` atual |
| `3m-ui config port <porta>` | Alterar a porta do painel e reiniciar (com SSL do painel ativo, as portas reais seguem as configurações SSL) |
| `3m-ui lang [zh\|en\|auto]` | Definir o idioma do menu SSH |
| `3m-ui uninstall [--purge]` | Desinstalar (`--purge` também remove configuração e dados) |
| `3m-ui help` | Mostrar ajuda dos comandos |

Atualizar e desinstalar:

```bash
# Recomendado (após instalado)
sudo 3m-ui update
# Fixar versão: sudo 3m-ui update v1.0.6
# Pré-release: sudo 3m-ui update pre
# Ao migrar de um script de instalação antigo, execute novamente o comando de instalação acima primeiro; configuração e contas são preservadas.

sudo 3m-ui uninstall
```

### Instalação com prompt de IA

Copie o prompt para ChatGPT / Claude / Cursor ou outro assistente e informe seu sistema (ex.: Ubuntu 22.04) e se já possui SSH root. O assistente deve apenas ajudar a executar o script oficial, sem reescrevê-lo com comandos de fontes desconhecidas. O prompt completo e as instruções estão na [documentação do prompt de IA](../ai-install-prompt.md).

Também é possível carregar o prompt em texto puro direto na área de transferência com `curl` e colar:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | pbcopy        # macOS
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | xclip -sel clip # Linux X11
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/docs/ai-install-prompt.en.txt | wl-copy       # Linux Wayland
```

O prompt apenas orienta para o comando oficial abaixo; todos os downloads verificam `SHA256SUMS`:

```bash
curl -fsSL https://raw.githubusercontent.com/kazeyukiro/3m-ui/main/scripts/install.sh | sudo sh
```

Para o canal opcional de testes / pré-release (não padrão), veja a [documentação do prompt de IA](../ai-install-prompt.md).

---

## Instalação com Docker

Em um VPS Linux, baixe o `docker-compose.yml` do release e execute no mesmo diretório:

```bash
docker compose up -d
docker compose logs 3m-ui
```

A imagem é `ghcr.io/kazeyukiro/3m-ui:latest`, contendo o painel e o Mihomo em versão fixada; `latest` acompanha apenas versões estáveis. Configuração, segredos aleatórios e administrador são inicializados automaticamente, e a primeira senha é impressa apenas na primeira inicialização. A rede host é usada por padrão — libere as portas TCP/UDP realmente usadas após adicionar nós. Também há o `docker-compose.bridge.yml` (mapeia apenas `127.0.0.1:8080`; traga seu próprio proxy reverso TLS e mapeamento de portas dos nós), além de notas de fixação de versão, certificados e restauração — veja a [documentação de instalação](https://3m-ui.top/en/guide/install).

---

## Compilar do código-fonte

Requer Node.js ≥ 22.23.4 e Go 1.26. Compilação manual:

```bash
# Frontend
cd frontend && npm install && npm run build

# Embutir e compilar o backend (exemplo amd64)
rm -rf backend/cmd/server/web/dist
cp -r frontend/dist backend/cmd/server/web/dist
cd backend
CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```

Também há alvos no `Makefile`: `make build` (gera os recursos do frontend e compila para o host), `make build-linux` (compilação estática para todas as arquiteturas Linux oficiais) e `make release` (inclui scripts de instalação e atualização).

Em tempo de execução é necessário um binário **Mihomo** compatível instalado na máquina e apontado na configuração.

---

## Notas de configuração

Caminhos padrão de dados e configuração:

| Caminho | Finalidade |
|---------|------------|
| `/etc/3m-ui/config.yaml` | Configuração do painel |
| `/var/lib/3m-ui/3m-ui.db` | Banco SQLite |
| `/var/lib/3m-ui/listener-certs/` | Certificados autoassinados dos nós (**faça backup junto com o banco**) |
| `/var/lib/3m-ui/mihomo/` | Diretório de trabalho do Mihomo e `config.yaml` |
| `/var/lib/3m-ui/backups/` | Snapshots do `3m-ui backup` e anteriores a atualizações |

Variáveis de ambiente comuns:

| Variável | Descrição |
|----------|-----------|
| `THREE_M_UI_CONFIG` | Caminho do arquivo de configuração, padrão `/etc/3m-ui/config.yaml` |
| `THREE_M_UI_DATA_DIR` | Diretório de dados, padrão `/var/lib/3m-ui` |
| `THREE_M_UI_WEB_PATH` | Prefixo de caminho do painel, substitui `server.web_path` |
| `PANEL_PORT` / `THREE_M_UI_PORT` | Substituem a porta do painel (porta inicial na instalação) |
| `THREE_M_UI_CHANNEL` | Canal de instalação/atualização: `stable` (padrão) ou `pre` |
| `THREE_M_UI_REPO` | Origem do release `owner/repo` |
| `THREE_M_UI_VERIFY_COSIGN` | `1` exige verificação de proveniência do release |
| `THREE_M_UI_MIHOMO_BINARY` | Caminho explícito de um núcleo Mihomo externo |
| `THREE_M_UI_GOMEMLIMIT` / `THREE_M_UI_GOGC` | Limite de memória do painel e taxa de GC (ajuste automático em máquinas com pouca RAM) |

As chaves JWT e de credenciais são geradas aleatoriamente na primeira inicialização (32 bytes hexadecimais cada); se definidas manualmente, use valores aleatórios independentes (≥ 32 bytes), nunca os exemplos da documentação. Ao trocar a chave de credenciais, tokens de cluster remotos criptografados precisam fazer login novamente.

A primeira inicialização gera um `server.web_path` hexadecimal de 32 caracteres; acessar a raiz sem o prefixo retorna 404. Altere-o na configuração ou esvazie-o para restaurar a raiz. A porta do painel muda com `3m-ui config port <porta>`; com HTTPS do painel ativado, as portas de escuta reais são controladas pelas configurações SSL e devem ser ajustadas em Configurações → SSL. Novos nós recebem por padrão uma porta aleatória entre 10000 e 60000 (evitando portas de nós já carregados), editável manualmente ou pelo botão «porta aleatória».

---

## Arquitetura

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
     Mihomo (-t validar → aplicar / reverter)
```

---

## Recomendações de backup

`3m-ui backup` (e cada atualização) cria um snapshot no formato `3m-ui-snapshot-v1` cobrindo configuração, chaves de criptografia, SQLite/WAL, certificados, dados do aplicativo, arquivos do programa e definição do serviço, salvo em `backups/` no diretório de dados. Um backup manual deve incluir no mínimo:

1. `3m-ui.db`
2. `listener-certs/`
3. O `config.yaml` do painel e o diretório de configuração do Mihomo

Ao atualizar apenas o binário, os certificados são hidratados do disco sempre que possível; se o diretório for perdido, são reassinados automaticamente e os clientes precisam buscar a assinatura novamente.

---

## Agradecimentos

Agradecimento especial aos seguintes projetos e comunidades de código aberto:

- [Mihomo](https://github.com/MetaCubeX/mihomo) — mecanismo de proxy e modelo de configuração de listeners
- [acme.sh](https://github.com/acmesh-official/acme.sh) — emissão/implantação/renovação de certificados no menu SSH
- [clashmeta-inbound](https://github.com/Tychristine/clashmeta-inbound/) — exemplos de configuração de listeners e referência de protocolos
- [3x-ui](https://github.com/MHSanaei/3x-ui) / [s-ui](https://github.com/alireza0/s-ui) — referência de interação e operação do painel
- [Gin](https://github.com/gin-gonic/gin) — framework HTTP do backend
- [GORM](https://github.com/go-gorm/gorm) — ORM de banco de dados
- [React](https://github.com/facebook/react) — base do frontend
- [Ant Design](https://github.com/ant-design/ant-design) — componentes de UI
- [Lucide](https://github.com/lucide-icons/lucide) — ícones (`lucide-react`, adaptados em `frontend/src/icons.tsx`)
- [AIsouler/MyClash](https://github.com/AIsouler/MyClash) — referência de roteamento e regras simplificadas do Mihomo
- [echs-top/proxy](https://github.com/echs-top/proxy) — referência de regras e grupos de proxy do Mihomo
- [YiXuanZX/rules](https://github.com/YiXuanZX/rules) — referência de conjuntos de regras e templates de roteamento do mihomo
- [Zustand](https://github.com/pmndrs/zustand) — gerenciamento de estado do frontend
- [golang-jwt/jwt](https://github.com/golang-jwt/jwt) — JWT
- Go, Node.js e toda a comunidade de código aberto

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

## Licença

[![License: GPL v3](https://www.gnu.org/graphics/gplv3-rounded-red-180x60.jpg)](../../LICENSE)

A partir do commit `226c460`, este projeto é licenciado sob a **GNU General Public License v3.0**. Commits anteriores e versões já publicadas permanecem sob a **Eclipse Public License 2.0 (EPL-2.0)**, que não pode ser revogada.

[GNU General Public License v3.0](../../LICENSE)

Componentes de terceiros: [THIRD-PARTY-NOTICES.md](../../THIRD-PARTY-NOTICES.md).

---

## Idiomas

Traduções completas (18 idiomas): veja os links de idioma no topo desta página ou abra o [README](../../README.md) principal.
