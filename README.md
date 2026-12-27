# Shinobu

[![Status](https://img.shields.io/badge/status-em%20desenvolvimento-orange?style=flat-square)](https://github.com/Turgho/Shinobu-Whatsapp)
[![Go](https://img.shields.io/badge/Go-1.25+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![License: MIT](https://img.shields.io/badge/License-MIT-green?style=flat-square)](./LICENSE)
[![Último commit](https://img.shields.io/github/last-commit/Turgho/Shinobu-Whatsapp?style=flat-square)](https://github.com/Turgho/Shinobu-Whatsapp/commits/main)

Bot de WhatsApp escrito em Go, construído sobre **whatsmeow**. Possui router de comandos com middlewares, IA com personalidade via **Groq**, memória atômica por usuário, histórico de conversa em SQLite, busca web via **Tavily** com priorização de resultados brasileiros, gerenciamento de aniversários com scheduler diário, lembretes dinâmicos agendados por linguagem natural, scheduler genérico para jobs semanais/configuráveis (áudio + @all + sticker), efeitos de áudio com **ffmpeg**, reprodução de música com **yt-dlp** local (processo filho, cache em disco e fallback remoto opcional) e sistema de figurinhas salvas.

> **Módulo Go:** `github.com/Turgho/Shinobu-Whatsapp`
> O repositório pode ser clonado como `Shinobu-Whatsapp` — use sempre o caminho do módulo nos imports.

---

## Sumário

- [Requisitos](#requisitos)
- [Instalação](#instalação)
- [Configuração](#configuração)
- [Execução](#execução)
- [Comandos](#comandos)
- [IA — Oshino Shinobu](#ia--oshino-shinobu)
- [Scheduler de Jobs](#scheduler-de-jobs)
- [Estrutura do projeto](#estrutura-do-projeto)
- [Criando um novo comando](#criando-um-novo-comando)
- [Melhorias previstas](#melhorias-previstas)

---

## Requisitos

| Dependência | Detalhe |
|-------------|---------|
| **Go 1.26+** | Ver `go.mod` |
| **ffmpeg** | Necessário para `!sticker`, `!efeito` e extração de capa de áudio. Binário em `./bin/ffmpeg` |
| **webpmux** | Necessário para injetar metadados nos stickers. Binário em `./bin/webpmux` |
| **Servidor de música** | LEGADO — `!stats`/`!note` dependem de `MUSIC_SERVER_URL` (notebook). O `!play` roda local |
| **Groq** | Obrigatório para `!shinobu`, NLU e memória da IA |
| **Tavily** | Opcional — habilita busca web na IA |

### Instalando dependências (Linux x86-64)

```bash
./scripts/setup.sh
```

O script baixa automaticamente as versões mais recentes de **ffmpeg**, **webpmux**, **yt-dlp** e **deno** para `./bin/`. O webpmux resolve a versão atual via GitHub API.

---

## Instalação

```bash
git clone https://github.com/Turgho/Shinobu-Whatsapp.git
cd Shinobu-Whatsapp
go mod tidy
```

---

## Configuração

### config.yaml

```bash
cp config.example.yaml config.yaml
```

O arquivo cobre `bot`, `database`, `log`, `usersJID`, `apiUrls` e `scheduledJobs`. Os campos podem ser sobrescritos por variáveis de ambiente via **Viper**.

#### Configurações do bot

| Chave | Tipo | Default | Descrição |
|-------|------|---------|-----------|
| `bot.name` | string | `Shinobu` | Nome do bot |
| `bot.prefix` | string | `!` | Prefixo dos comandos |
| `bot.environment` | string | `development` | Ambiente de execução |
| `bot.timezone` | string | `America/Sao_Paulo` | Fuso horário |
| `bot.nlpGroupTrigger` | bool | `false` | Se `true`, NLU dispara em grupo sem mencionar Shinobu |

### .env

```env
# Groq — obrigatório para a IA
GROQ_URL=https://api.groq.com/openai/v1/chat/completions
GROQ_API_KEY=gsk_sua_chave_aqui

# Tavily — opcional, habilita busca web
TAVILY_API_KEY=tvly-sua-chave-aqui

# Número do dono (somente dígitos)
OWNER_NUMBER=5511999999999

# Fallback LEGADO de música (notebook via Cloudflare Tunnel) — opcional.
# Com o processamento LOCAL ativado (padrão), o yt-dlp roda dentro do
# próprio bot como processo filho; sem MUSIC_SERVER_URL nenhuma dependência externa.
# MUSIC_SERVER_URL=http://seu-servidor:porta

# Proxy residencial p/ yt-dlp — opcional. Só se o IP de data center da
# Square Cloud continuar tomando HTTP 403 mesmo com PO Token válido.
# YTDLP_PROXY=http://usuario:senha@host:porta
```

> **JID do dono:** inicie o bot, envie uma mensagem e copie o JID que aparece nos logs. Cole em `usersJID.owner` no `config.yaml`.
>
> **Geocoding:** Nominatim (OpenStreetMap) como primário com `countrycodes=BR`. Open-Meteo Geocoding como fallback.
>
> **Groq:** API key gratuita em [console.groq.com](https://console.groq.com).
>
> **Tavily:** plano free em [tavily.com](https://tavily.com).

### Música local (!play)

O `!play` executa o `yt-dlp` como processo filho do Go (`internal/domain/music`):

- Cache em disco (`storage/music-cache/`, TTL 7 dias) evita baixar a mesma busca duas vezes.
- Concorrência limitada (padrão 1 download simultâneo) e timeout por tarefa (240s).
- Limite de tamanho (25 MB) e classificação de erro: 403, 429, exigência de sign-in, runtime JS ausente, arquivo grande, timeout — cada uma com mensagem clara no WhatsApp.
- Runtime JS (**Deno ≥ 2.3**) em `bin/deno` é obrigatório: os desafios EJS do YouTube são resolvidos via `yt-dlp-ejs` (embutido no binário oficial).
- Parâmetros centralizados em `config.example.yaml` (seção `music:`) e envs `MUSIC_*`.

#### PO Token (corrige HTTP 403 do YouTube)

O YouTube bloqueia IPs de data center com `HTTP 403 Forbidden`. O projeto usa o
provedor oficial [`bgutil-ytdlp-pot-provider`](https://github.com/Brainicism/bgutil-ytdlp-pot-provider)
(plugin + servidor local na **mesma versão**, hoje `2.0.2`):

- **Plugin:** `bin/yt-dlp-plugins/bgutil-ytdlp-pot-provider.zip` — carregado
  pelo yt-dlp via `--plugin-dirs` (só entra no argv se o diretório existir).
- **Servidor:** `bin/bgutil-pot-server/` (fonte `server/` do repo oficial) com
  dependências instaladas via `npm ci --omit=dev`, rodando com o `./bin/deno`
  do projeto em `127.0.0.1:4416` (só localhost). O plugin detecta sozinho.
- **Boot:** o campo `START` do dashboard da Square Cloud deve ser:

  ```text
  bash scripts/start.sh
  ```

  O script sobe o servidor em background (loop de auto-restart de 5s), espera
  o healthcheck na porta 4416 (máx. 30s) e então `exec ./Shinobu` — os sinais
  do container chegam direto ao bot. Log do servidor em
  `storage/bgutil-pot-server.log` (truncado a cada boot). Healthcheck manual:
  `curl http://127.0.0.1:4416/ping`.
- **Memória:** `MEMORY=512` costuma bastar (1 download por vez). Se o
  container estourar a RAM no pico (bot + yt-dlp + ffmpeg + servidor Deno),
  suba para `768` no dashboard.
- **403 persistindo?** PO token não garante bypass em IP de data center.
  Configure um proxy residencial no `.env`:

  ```env
  YTDLP_PROXY=http://usuario:senha@host:porta
  ```

  (equivale a `music.proxy` no `config.yaml`; vazio = sem proxy)
- **Atualizar o provider:** altere `BGUTIL_VERSION` em `scripts/setup.sh`
  (plugin e servidor devem ficar na mesma versão) e rode `./scripts/setup.sh`
  — ele rebaixa o zip do plugin, o `server/` e reinstala as dependências.

#### Cookies (corrige "Sign in to confirm you're not a bot")

O bot check `Sign in to confirm you're not a bot` acontece na **extração**,
não no streaming — o PO token não cobre esse estágio. Quem resolve são cookies
de conta YouTube em formato Netscape:

- O `!play` passa `--cookies <path>` automaticamente se o arquivo existir
  (`music.cookiesPath`, default `cookies.txt` na raiz; env `MUSIC_COOKIES_PATH`;
  `""` desativa). Se faltar, o boot avisa.
- O container já tem um `cookies.txt` (gerado pelo yt-dlp) — ele é ignorado
  por commit (`.gitignore` + `squarecloud.ignore`), então **nunca vai junto
  num deploy**: se o app for recriado, suba de novo (`app file write`).
- Cookies expiram: se o erro voltar, regenere o arquivo com
  `yt-dlp --cookies-from-browser <browser>` num PC com a conta logada.

---

## Execução

```bash
go run cmd/bot/main.go
```

Na primeira execução, escaneie o QR Code exibido no terminal. A sessão WhatsApp é persistida em SQLite conforme `database.dsn` (padrão: `storage/storage.db`). O histórico da IA usa `storage/message_history.db`.

### Build e release (`make release`)

O binário é compilado no PC e versionado no git (o plano da SquareCloud não
compila em-container). Um único comando faz tudo:

```bash
make release                          # bump de patch: v2.22.0 → v2.22.1
make release BUMP=minor               # feature nova: v2.22.0 → v2.23.0
make release BUMP=major               # breaking change: v2.22.0 → v3.0.0
make release VER=v2.23.0 MSG="feat: música local"   # versão e mensagem custom
make release DRY=1                    # só mostra o que faria
```

Fluxo internamente: `go test` → build estático (`CGO_ENABLED=0`,
`-trimpath -ldflags "-s -w"`, ~25 MB) com a versão cravada no binário →
`git add -A` + commit → tag semver → push do branch e da tag.

### Deploy incremental do bot

Para uma alteração só em Go, com o contêiner já configurado, use a CLI
autenticada e confira o ID do bot no `squarecloud.app` local.

```bash
make deploy-bot DRY=1  # compila Linux/amd64 e lista o ZIP sem publicar
make deploy-bot        # envia só Shinobu e reinicia o bot
```

O alvo usa `zip`, `unzip` e `npx`. Ele compila a árvore de trabalho atual em um
diretório temporário, sem alterar o executável versionado ou criar tag.
Rode `make test` antes de publicar. Para mudanças no script de inicialização,
nas ferramentas de mídia ou nos dois projetos, publique esses componentes
separadamente. O próximo deploy por Git volta a usar o binário versionado.

O Console recebe o estado da sessão por `X-WhatsApp-Status` na consulta
autenticada de comandos a cada 15 segundos. O indicador expira em 45 segundos.
É preciso configurar `CONSOLE_URL` e `CONSOLE_TOKEN` para ativar a sincronização.

### Deploy na Square Cloud (CLI)

O deploy padrão continua sendo o **Git deploy** (push em `main` → deploy
automático). A CLI é o caminho alternativo para updates rápidos sem esperar o
merge, e é ela que subiu os binários de `bin/` no container:

```bash
npx --yes @squarecloud/cli@latest auth login   # uma vez (SQUARECLOUD_API_KEY)

npx @squarecloud/cli@latest zip                # só monta o zip local (confira o tamanho)
npx @squarecloud/cli@latest commit -r          # commita a raiz + reinicia
npx @squarecloud/cli@latest app status <ID>    # ID em squarecloud.app
npx @squarecloud/cli@latest app logs <ID>
```

Duas regras importam mais que tudo:

- **`squarecloud.ignore`** (sintaxe `.gitignore`) define o que **nunca** sobe.
  O `.gitignore` **não** é lido pela CLI. No bot ele protege `storage/`,
  `assets/info/`, `config.yaml` (o de produção diverge do local), `.env` e os
  binários de ferramenta já presentes no container.
- **Commit substitui só os arquivos de mesmo nome** — o resto que já está no
  container é preservado. Por isso dá pra ignorar `bin/deno`, `bin/ffmpeg`,
  `bin/yt-dlp` e `bin/webpmux` sem perdê-los.

Limites e atalhos:

- Zip máximo de **100 MB** — o zip do bot fica em ~9 MB; `node_modules` é
  sempre excluído pela CLI.
- `node_modules` não vai no zip da CLI: suba um zip próprio com
  `commit --file <zip> --path <destino>` (é assim que o `bin/bgutil-pot-server`
  vai pro container, ~23 MB com dependências) e reinicie com `app restart`.
- `squarecloud.app` replica os settings vivos do dashboard (`MEMORY`,
  `START`, etc.) e carrega o `ID=` do app — mudanças de settings continuam no
  dashboard.

### Painel de controle (`cmd/shinobu`)

CLI interativa no terminal — empacota status, testes, build e release:

```bash
make cli                     # compila pra bin/shinobu
go run ./cmd/shinobu         # ou direto, sem compilar — abre o menu

shinobu status               # branch, tag, pendências, tamanho do binário
shinobu test | integ         # unitários / integração (APIs reais)
shinobu build                # build otimizado
shinobu release minor "feat: x"   # wizard: bump + msg + confirmação
shinobu clean-cache          # remove storage/music-cache
```

No menu: números navegam, `0`/`q` sai; o release sempre força o fluxo do
Makefile (mesma validação de bump antes de tocar em git).

---

## Comandos

### Públicos

| Comando | Descrição |
|---------|-----------|
| `!menu` (atalho: `!m`) | Lista todos os comandos registrados |
| `!ping` | Verifica latência e disponibilidade |
| `!clima <cidade> [data]` (atalho: `!c`, `!tempo`) | Clima atual ou previsão para data futura. Data aceita: "amanhã", "sexta", "28/06", "5 de janeiro" |
| `!sticker` (atalho: `!s`, `!figurinha`) | Converte imagem ou vídeo em figurinha |
| `!ss <vídeo>` (atalho: `!stickersom`) | Figurinha com som: manda um vídeo (ou GIF) com a legenda `!ss` e ele separa a trilha de áudio |
| `!play <nome ou URL>` (atalho: `!p`) | Baixa e envia música como documento OGG com nome e miniatura quando disponível |
| `!efeito [nome] [intensidade]` (atalho: `!e`) | Aplica efeito em áudio citado. Sem args lista os disponíveis |
| `!shinobu <texto>` | Conversa com a IA — também ativada mencionando "shinobu" |
| `!aniversário` (atalho: `!a`, `!aniver`) | Gerencia aniversários do grupo |
| `!agenda <data> <mensagem>` | Agenda lembretes. Aceita linguagem natural: "daqui 5 minutos", "amanhã às 9h", "28/06 14:00", "5 de janeiro" |
| `!agenda lista` | Lista lembretes agendados |
| `!agenda remover <número>` | Remove um lembrete pelo número da lista |
| `!mambo`, `!dio`, `!cafe` | Reproduz áudios OGG estáticos |
| `!cotacao` (atalho: `!cot`, `!dolar`, `!euro`) | Cotação do dólar e euro em reais |
| `!feriado` (atalho: `!feriados`) | Próximos feriados nacionais |
| `!noticia [tema]` (atalho: `!news`) | Notícias do Brasil ou de um tema, como `!noticia tecnologia` |
| `!receita <prato>` | Busca uma receita culinária |
| `!piada` | Conta uma piada |
| `!fato` (atalho: `!curiosidade`) | Compartilha um fato curioso |
| `!filme [gênero]` (atalho: `!movie`) | Recomenda um filme |
| `!contagem <evento> <data>` (atalho: `!dias`) | Conta os dias para uma data |
| `!unsticker` (atalho: `!us`) | Converte figurinha de volta em imagem (animada vira vídeo) |
| `!traduz [idioma]` (atalho: `!translate`) | Traduz texto para português ou outro idioma |

> A IA também entende comandos sem prefixo quando mencionada: *"Shinobu, toca uma música do Metallica"*, *"Shinobu, qual o clima em Campinas?"*, *"Shinobu, me lembra daqui 10 minutos de ligar pro médico"*.

### `!agenda` — formatos de data aceitos

| Usuário digita | Interpretado como |
|----------------|-------------------|
| `daqui 5 minutos` | agora + 5 min |
| `em 2 horas` | agora + 2h |
| `amanhã às 9h` | amanhã 09:00 |
| `28/06 14:00` | 28 jun, 14:00 |
| `5 de janeiro` | 5 jan 08:00 (próximo) |
| `2026-06-28T09:00` | ISO8601 direto |

### `!aniversário` — detalhamento

| Uso | Quem pode |
|-----|-----------|
| `!aniversário DD/MM` | Qualquer membro — salva o próprio |
| `!aniversário lista` | Qualquer membro |
| `!aniversário remover` | Qualquer membro — remove o próprio |
| `!aniversário salvar @pessoa DD/MM` | Dono / admin |
| `!aniversário remover @pessoa` | Dono / admin |

### Administrativos

| Comando | Descrição |
|---------|-----------|
| `!stats` | Métricas de runtime do bot + servidor remoto |
| `!shutdown` | Encerra o processo |
| `!restart` | Reinicia o processo (mesmo PID via `syscall.Exec`) |
| `!ignorar <número>` | Ignorar/designorar mensagens de um número |
| `!ignorar lista` | Lista números ignorados |
| `!fig <nome>` | Envia figurinha salva |
| `!fig salvar <nome>` | Salva figurinha (enviar ou citar) |
| `!fig remover <nome>` | Remove figurinha salva |
| `!fig lista` | Lista figurinhas salvas |
| `!memoria` | Mostra resumo e fatos da IA para o chat atual |
| `!memoria limpar` | Apaga toda a memória da IA para o chat |
| `!memoria limpar @usuário` | Apaga fatos de um usuário específico |
| `!testjob [audioPath] [stickerName]` | Testa envio de áudio+@all+sticker no chat atual |
| `!manutencao` | Ativa/desativa modo manutenção |

### Efeitos de áudio disponíveis

| Efeito | Descrição |
|--------|-----------|
| `reverb` | Slowed + reverb |
| `deep` | Mais lento e grave |
| `echo` | Eco pronunciado |
| `nightcore` | Mais rápido e agudo |
| `bass` | Boost de graves |
| `lofi` | Lofi com filtro e reverb leve |

---

### Limites de mídia

- `!sticker` gera WebP de 512 × 512, com limite de 100 KiB para imagens estáticas e 500 KiB para animações de até 10 segundos. A compressão reduz primeiro a qualidade e depois a taxa de 10 para 5 ou 2 fps, se necessário.
- `!ss` usa áudio Opus mono de 1 a 10 segundos, limitado a 256 KiB. Sem trilha, envia a figurinha comum.
- `!unsticker` decodifica imagens estáticas em Go. Animações usam WebPMux e FFmpeg, até 300 quadros, 1024 × 1024 e 30 segundos. A saída é MP4 a 30 fps.
- `!efeito` envia mensagem de voz. O áudio de saída usa Opus mono a 48 kHz e 64 kb/s.

## IA — Oshino Shinobu

- Personalidade definida via system prompt (sarcástica, direta, natural).
- Histórico por usuário armazenado em SQLite com limpeza periódica.
- **Memória em duas camadas:**
  - Resumo textual por chat (`chat_summaries`) — regenerado a cada 2h com 30+ mensagens
  - Fatos atômicos por usuário (`user_facts`) — extraídos a cada mensagem, expiram em 30 dias
- Busca web via Tavily com priorização de fontes brasileiras e enriquecimento de queries de preço.
- Perguntas curtas iniciadas por “e” podem retomar a última busca da mesma pessoa no mesmo chat por até cinco minutos. Exemplo: “quanto custa o iPhone?” seguido de “e o Samsung?”.
- Conversa com busca, `!noticia` e `!receita` podem anexar até duas fontes retornadas pela Tavily.
- Em HTTP 429 da Groq, respostas e comandos tentam outro modelo uma vez. Classificação, resumo e fatos fazem uma única tentativa.
- Tom diferenciado para o owner.
- **NLU (linguagem natural):** com `bot.intentEnabled` ativo, detecta intenção e despacha comandos internamente sem prefixo.
  Resolve datas relativas ("amanhã", "sexta", "daqui 10 minutos") para ISO8601 antes de despachar.
  - **DMs:** sempre ativa — qualquer mensagem sem prefixo passa pela NLU
  - **Grupos (default):** dispara por menção ou resposta direta ao bot
  - **Grupos (`nlpGroupTrigger: true`):** heurísticas adicionais ativas (pergunta com `?`, verbos de intenção, endereçamento direto)
  - `isMentioned` usa match de palavra isolada — "shinobuzinho" não dispara

### Modelos

| Uso | Modelo |
|-----|--------|
| Conversa padrão e resumo | `openai/gpt-oss-20b` |
| Resposta com contexto web | `openai/gpt-oss-120b` |
| NLU / classificação | `openai/gpt-oss-20b` com `MaxTokens` reduzido |

---

## Scheduler de Jobs

Interface `Job` em `internal/domain/scheduler/`:

```go
type Job interface {
    Name() string
    Next(now time.Time) time.Time
    Run(ctx context.Context) error
}
```

Ticker de **15 segundos**. Jobs one-shot retornam `time.Time{}` em `Next()` após execução e são removidos automaticamente. Cada job tem contexto com timeout de 5 minutos e recuperação individual de panics.

### Aniversários

`BirthdayJob` roda diariamente às **08:00** (horário de Brasília), notificando grupos com aniversariantes via `@all` nativo.

### Lembretes Dinâmicos

`DynamicJob` criado via `!agenda` ou linguagem natural. Persistido em `storage/dynamic_jobs.json` e restaurado na inicialização — jobs expirados são ignorados automaticamente.

### Jobs de Dia da Semana

Configurável via `config.yaml`:

```yaml
scheduledJobs:
  - name: "sextou"
    day: "friday"
    enabled: true
    hour: 10
    minute: 0
    audioPath: "assets/audios/play_tv.ogg"
    stickerName: "play_tv"
    targetGroups:
      - "grupo_jid@g.us"
```

Envia sequencialmente: áudio PTT → mensagem com `@all` → sticker salvo.

---

## Mapa de responsabilidades

| Pacote | Responsabilidade |
|---|---|
| `cmd/bot` | entry point do bot · `cmd/shinobu`: CLI de release |
| `internal/app` | **composição**: config → logger → bancos → stores → client → router → scheduler → shutdown |
| `internal/bot` | ciclo de vida do whatsmeow (conexão, QR, eventos de conexão) |
| `internal/commands` | router, middlewares, rate limit, NLU, dispatch dos handlers |
| `internal/commands/public` | interação com o usuário (43 comandos) |
| `internal/commands/admin` | comandos de owner/admin |
| `internal/domain/*` | regras de negócio por subsistema (ia, music, weather, geocoding, scheduler, history…) |
| `internal/domain/failure` | taxonomia de falha → mensagem amigável (usada pelo router) |
| `internal/identity` | regra única de "quem é o dono" (número **ou** JID) |
| `internal/integration/whatsapp` | envio de mensagens/mídia (fronteira do whatsmeow) |
| `internal/integration/media` | download de mídia do WhatsApp |
| `internal/infra/*` | config, database (SQLite), cache, ffmpeg, gosafe, logger, phone, store, uptime, version |

Regras que o código segue (detalhes em `AGENTS.md`):
- handlers só interagem com o usuário; regra de negócio mora em `internal/domain`;
- nada de `http.DefaultClient`, nada de goroutine crua (sempre `gosafe.Go`);
- `max_tokens` sempre definido nas chamadas de IA;
- o `go:embed` do `web/dist` exige o build do Angular presente no repo;
- `make test` roda com `-race` (o detector de corrida faz parte do fluxo).

## Estrutura do projeto

```text
.
├── cmd/bot/main.go                          # Entry point
├── AGENTS.md                                # Contexto do projeto para o OpenCode
├── config.example.yaml                      # Modelo de configuração
├── scripts/setup.sh                         # Instala ffmpeg, webpmux, yt-dlp, deno e bgutil em ./bin/
├── scripts/start.sh                         # START do dashboard: servidor PO Token + bot
├── go.mod                                   # Módulo: github.com/Turgho/Shinobu-Whatsapp
│
├── assets/
│   ├── audios/                              # OGGs estáticos
│   ├── images/                              # Banner do !menu
│   ├── stickers/                            # JSON do store de figurinhas
│   └── videos/                              # Vídeos estáticos (uso futuro)
│
├── storage/                                 # Gerado em runtime — não commitar
│   ├── storage.db                           # Sessão whatsmeow
│   ├── message_history.db                   # Histórico e memória da IA
│   └── dynamic_jobs.json                    # Lembretes agendados
│
└── internal/
    ├── app/                                 # Inicialização de todas as deps
    │   ├── app.go                             # lifecycle: Run, buildLogger, connectDatabase, buildRouter
    │   ├── app_commands.go                    # Registro de comandos públicos e admin
    │   └── app_aliases.go                     # Mapeamento de aliases e erros comuns
    ├── bot/                                 # Sessão whatsmeow + dispatcher de eventos
    ├── commands/
    │   ├── router.go                        # Router struct, registro, pipeline de mensagens
    │   ├── nlu.go                           # Triggers NLU, detecção de menção, dispatch via NLU
    │   ├── ratelimit.go                     # Rate limiting por sender
    │   ├── middleware.go                     # IgnoreOld, NotFound, PrivateCommands
    │   ├── types.go                         # CommandMeta, HandlerFunc, ArgMeta
    │   ├── admin/                           # stats, shutdown, restart, fig, ignorar, memoria, testjob
    │   └── public/                          # clima, play, sticker, efeito, shinobu, agenda, aniversário
    ├── domain/
    │   ├── birthday/                        # BirthdayJob + store JSON
    │   ├── geocoding/                       # Nominatim (primário) + Open-Meteo (fallback)
    │   ├── history/                         # Histórico SQLite + user_facts + resumo
    │   ├── ia/                              # Groq, Tavily, NLU, prompts, memória
    │   │   ├── ia.go                          # Orquestração da conversa
    │   │   ├── intent.go                      # DetectIntent (classificação de intenção)
    │   │   ├── prompts.go                     # Personalidade, modos de resposta
    │   │   ├── search.go                      # shouldSearchWeb, classifyNeedsWebSearch
    │   │   ├── keywords.go                    # Palavras-chave para busca web
    │   │   ├── summary.go                     # refreshChatSummary, generateConversationSummary
    │   │   ├── facts.go                       # extractAndStoreFacts (fatos atômicos)
    │   │   ├── tavily.go                      # Integração Tavily
    │   │   ├── groq.go                        # Chamadas à API Groq
    │   │   ├── models.go                      # Constantes de modelo e config
    │   │   └── utils.go                       # Helpers (cleanPrompt, sanitizePrompt, truncateText)
    │   ├── ignore/                          # Store JSON de números ignorados
    │   ├── music/                           # Executor yt-dlp (exec/timeout/classificação), cache, efeitos ffmpeg, MIME
    │   ├── scheduler/                       # Scheduler genérico + DynamicJob + DynamicStore
    │   ├── sticker/                         # Conversão WebP, store, envio
    │   ├── weekday/                         # WeekdayJob
    │   └── weather/                         # Open-Meteo forecast + mapa de códigos WMO
    ├── infra/
    │   ├── configs/                         # Viper + .env
    │   ├── database/                        # SQLite para whatsmeow
    │   ├── ffmpeg/                          # exec.Cmd + prioridade de processo
    │   ├── gosafe/                          # goroutine com recover
    │   ├── logger/                          # Logger whatsmeow
    │   ├── phone/                           # Normalização de números
    │   └── uptime/                          # Timestamp de início
    └── integration/
        ├── media/                           # Download de mídia de eventos
        └── whatsapp/                        # Send (audio, doc, image, sticker, text, video)
```

---

## Criando um novo comando

**1.** Crie o handler em `internal/commands/public/` ou `internal/commands/admin/`:

```go
package public

import (
    "context"
    "github.com/Turgho/Shinobu-Whatsapp/internal/integration/whatsapp"
    "go.mau.fi/whatsmeow"
    "go.mau.fi/whatsmeow/types/events"
)

func HelloCommand(ctx context.Context, client *whatsmeow.Client, evt *events.Message, args []string) error {
    return whatsapp.Reply(ctx, client, evt, "Olá!")
}
```

**2.** Registre em `internal/app/app_commands.go`:

```go
r.RegisterCommand(commands.CommandMeta{
    Name:        "hello",
    Description: "Responde com uma saudação",
    Type:        commands.CommandTypeUtility,
}, public.HelloCommand)
```

Para restringir a owner/admins: `Private: true` no `CommandMeta`.
Para comandos com dependências: use o padrão closure `XyzHandler(dep) HandlerFunc`.

---

## Melhorias previstas

- **Memória por usuário em grupos:** separar contexto por remetente dentro de um mesmo grupo
- **Refactor `weather.go` (~322 linhas):** extrair helper `fetchHourly` para eliminar duplicação entre `fetchOpenMeteo` e `GetForecastForDate`
- **Padronizar `mapstructure`** em `configs/config.go`
- **`StartCleanup`** em `history` migrar para `gosafe.Go`
- **`weekday/job.go Run()`:** remover IIFEs anônimas `func() { ... }()` no loop — usar `defer cancel()` direto

---

## Contato

- Autor: **Turgho** — [github.com/Turgho](https://github.com/Turgho)
- Issues: [github.com/Turgho/Shinobu-Whatsapp/issues](https://github.com/Turgho/Shinobu-Whatsapp/issues)