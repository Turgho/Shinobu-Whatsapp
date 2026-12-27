# Shinobu — AGENTS.md

Contexto global do projeto para o OpenCode. Leia este arquivo antes de qualquer tarefa.

## Visão geral

Bot de WhatsApp em Go (`github.com/Turgho/Shinobu-Whatsapp`) construído sobre
**whatsmeow**. Personalidade baseada em Oshino Shinobu (Monogatari Series).
Deploy no Square Cloud. Arquitetura Clean Architecture em todas as camadas.

---

## Convenções obrigatórias

- **Comentários:** português do Brasil
- **Commits:** inglês, conventional commits (`feat:`, `fix:`, `refactor:`, etc.)
- **Imports:** caminho do módulo sempre `github.com/Turgho/Shinobu-Whatsapp/...`
- **Logger:** `*zap.Logger` injetado via construtor — nunca global
- **Estado global:** proibido — toda dependência via construtor ou parâmetro
- **Goroutines:** sempre via `gosafe.Go(logger, fn)` — nunca `go func()` direto
- **Timeouts:** todo `http.Client` deve ter `Timeout` definido — nunca `http.DefaultClient`
- **Erros:** sempre com `%w` para wrap — nunca descartar com `_` sem justificativa
- **JSON NLU:** extrair bloco JSON via json.Unmarshal direto — não existe função extractJSON
- **max_tokens:** obrigatório em toda chamada de API — nunca deixar em aberto

---

## Arquitetura

```
cmd/bot/main.go              → entry point
internal/app/                → inicialização de todas as deps
  app.go                       → lifecycle: Run, buildLogger, connectDatabase, buildRouter, checkDeps
  app_commands.go              → registro de comandos públicos e admin
  app_aliases.go               → mapeamento de aliases e erros comuns
internal/bot/                → sessão whatsmeow + dispatcher de eventos
internal/commands/           → router, middlewares, handlers
  router.go                    → Router struct, registro, pipeline de mensagens
  album.go                     → AlbumCoordinator para buffering de albums
  nlu.go                       → triggers NLU, detecção de menção, dispatch via NLU
  ratelimit.go                 → rate limiting por sender
  middleware.go                → middlewares (self, old, not found, private)
  types.go                     → tipos públicos (HandlerFunc, BatchHandlerFunc, Middleware, CommandMeta)
internal/commands/public/    → handlers de comandos públicos
internal/commands/admin/     → handlers de comandos de admin/owner
internal/domain/             → regras de negócio (sem dependência de whatsmeow)
  ia/                          → IA: prompts, NLU, busca web, resumo, fatos
    ia.go                        → orquestração: AskIA, QuickChat, SearchWeb
    intent.go                    → DetectIntent (classificação de intenção)
    context.go                   → baseSystemMessages, appendPersistentAndRecent
    prompts.go                   → personalidade, modos de resposta
    search.go                    → shouldSearchWeb, classifyNeedsWebSearch
    keywords.go                  → palavras-chave para busca web
    summary.go                   → refreshChatSummary, generateConversationSummary
    summary_format.go            → formatMessagesForSummary
    facts.go                     → extractAndStoreFacts (fatos atômicos)
    tavily.go                    → integração Tavily
    tavily_query.go              → helpers de query Tavily
    groq.go                      → groqChat + callGroq (chamadas à API Groq)
    models.go                    → constantes de modelo, config, IARequest, IAResponse
    utils.go                     → helpers (cleanPrompt, sanitizePrompt, truncateText)
internal/infra/              → infraestrutura transversal (config, db, ffmpeg, gosafe)
internal/integration/        → adaptadores WhatsApp (send, download, presence)
```

Handlers em `internal/commands/` nunca devem conter lógica de negócio —
delegam para `internal/domain/`.

### Regra de tamanho: 150 linhas

Nenhum arquivo em `internal/commands/public/` ou `internal/domain/ia/`
deve exceder 150 linhas. Dividir por responsabilidade — uma preocupação
por arquivo. Exceção aceitável: system prompts extensos em `intent.go`.

---

## Decisões técnicas consolidadas

### Geocoding
- **Primário:** Nominatim (`https://nominatim.openstreetmap.org/search`)
  - params: `countrycodes=BR`, `addressdetails=1`, `format=json`
  - `User-Agent: Shinobu-Whatsapp/1.0` obrigatório
  - `DisplayName` NUNCA usar `display_name` cru do Nominatim
  - Montar sempre a partir de `address.city` > `address.town` > `address.village` + `address.state`
- **Fallback:** Open-Meteo Geocoding (`https://geocoding-api.open-meteo.com/v1/search`)
  - `DisplayName` montado como `"Cidade, Estado"` via campos `name` + `admin1`
- `GeoResult.Country` sempre separado do `DisplayName` — nunca concatenar

### Weather
- Endpoint: `https://api.open-meteo.com/v1/forecast`
- Usar parâmetro `current` (não `current_weather` — deprecated)
- Campos atuais: `temperature_2m`, `relative_humidity_2m`, `apparent_temperature`,
  `precipitation`, `weather_code`, `wind_speed_10m`, `wind_direction_10m`
- `precipitation_probability` só existe em `hourly` — alinhar via `findHourIndex`
- `GetForecastForDate` usa `forecast_days=16` para previsão futura
- **Daily forecast:** `GetDailyForecast` usa `daily` param (weather_code, temp max/min,
  precip prob max) — retorna `[]DailyForecast`, sem depender do hourly
- Fallback: wttr.in via `fetchWttr` — deve usar `w.httpClient`, nunca `http.DefaultClient`
- **Empty-location guard:** geocoding `Lookup` valida `strings.TrimSpace(query) == ""` no topo;
  `WeatherCommand` valida `utf8.RuneCountInString < 2` antes de chamar `Lookup`;
  DetectIntent prompt tem regra explícita "NUNCA invente cidade"
- **Location bug fix:** rastreado e confirmado que não há shadowing ou stale value em
  `WeatherCommand` — o `loc.DisplayName` passado para `GenerateForecastCard` é sempre o
  valor literal de `results[0]` do `geo.Lookup`. O "São Paulo" em queries não relacionadas
  era causado pelo Nominatim retornar state name como fallback quando city/town/village estão
  vazios. Guardas de query vazia + log de debug (`"clima: cidade resolvida"`) previnem e
  rastreiam o problema.
- **Card visual 5 dias (PNG):** `GenerateForecastCard` em `card.go` + `card_icons.go`
  - Biblioteca: `github.com/fogleman/gg` — puro Go, sem cgo, sem binário externo
  - Layout: hero section (220px) + daily list (4 rows de 90px cada) + padding
  - **Hero:** gradiente baseado no clima (sol/nuvem/chuva/etc), nome da cidade + país
    (bold 26px), temperatura grande (bold 72px), descrição textual do WMO code (22px),
    "Sensação X° · Máx Y° / Mín Z°" (18px, semi-transparente), ícone grande (100px)
    alinhado à direita. O gradiente cobre apenas a área do hero (0-220px), não o card
    inteiro.
  - **Daily list:** fundo sólido escuro (`#292e45`), 4 rows com label do dia
    (Amanhã/Sáb/Dom/Seg — bold 22px), ícone vetorial (50px), descrição (20px),
    temperatura máx bold + "/" + mín normal (alinhados à direita ~600px),
    indicador de precipitação (bolinha azul + %) se >30% (~720px).
  - Ícones escalam proporcionalmente: line widths ajustados via `size * factor`
  - Fundo alternado entre rows (semi-transparente) + divisores finos
  - Fallback para texto sempre que o card ou upload falhar
  - `!clima <cidade>` (sem data) → card 5 dias; `!clima <cidade> YYYY-MM-DD` → texto (legado)
  - `WeekdayPT` exportado em `weather` pkg para reúso por outros pacotes
  - Fonte: `gofont` (goregular + gobold) — NÃO usar Inter (está em assets/fonts/ mas não é
    referenciado em código)
  - `GenerateForecastCard` signature: `(forecasts []DailyForecast, current *WeatherResult, location, country string) ([]byte, error)`
    — `current` é opcional (nil = usa forecasts[0] como hero); se não-nil, prefere
    `current.Temperature` e `current.ApparentTemperature` no hero.

### NLU em grupo
- `bot.nlpGroupTrigger` em `config.yaml` (default: `false`)
- `false`: NLU em grupo SÓ dispara quando "shinobu" ou bot JID é mencionado
- `true`: heurísticas adicionais ativas (pergunta, verbos de intenção, endereçamento direto)
- DMs sempre disparam NLU independente do flag
- `isMentioned` usa match de palavra isolada (`wordMatch`) — "shinobuzinho" não dispara
- **Intent kill-switch:** `bot.intentEnabled` em `config.yaml` (default: `false`)
  - `false`: DetectIntent desativado — mensagens com menção vão direto para conversa IA
  - `true`: NLU ativa com detecção de intento via Groq
  - Código do Intent permanece intacto no codebase, pronto para reativar
- **Reply-to-bot:** toda resposta (reply) a uma mensagem do bot dispara NLU mesmo sem menção
  - `isReplyToBot` em `nlu_detect.go` checa se `ContextInfo.Participant` contém o JID do bot
  - O texto da mensagem citada é extraído via `ExtractQuotedText` em `message_text.go`
  - Passado como `quotedContext` para `DetectIntent` e para o fallback `handleShinobuMention`
  - No `DetectIntent`, o contexto é incluído no user content com label "Contexto da conversa"
  - No fallback IA, o contexto é prependido ao prompt para continuidade natural

### IA / Groq
Modelos em uso (novembro/2026) — todos com 1K requisições/dia:
- **Uso contínuo:** `openai/gpt-oss-20b` (~1000 tokens/s) — conversa, resumo,
  facts, NLU, classificador, comandos rápidos (piada, fato, filme, traduz)
- **Personalidade (teste):** `qwen/qwen3.8-27b` (~450 tokens/s) — selecionável
  por `ia.model` (env `IA_MODEL`) sem recompilar
- **Elaborado:** `openai/gpt-oss-120b` (~500 tokens/s) — resposta com busca web,
  `!noticia` e `!receita`
- Constantes: `ia.ModelContinuous`, `ia.ModelPersonality`, `ia.ModelElaborate`
  (`internal/domain/ia/models.go`)
- Todos os três são modelos de raciocínio: `reasoning_effort: low` é aplicado
  automaticamente e, na família qwen, também `reasoning_format: hidden` (sem
  isso o raciocínio vem junto da resposta e consome `max_tokens`)
- `MaxTokens` do NLU continua reduzido (50 para DetectIntent, 100–150 para outros)
- System prompts: nunca repetir regras no user content — cada turno só no system
- `buildUserContent` deve conter apenas o conteúdo, sem regras duplicadas
- `classifyPromptMode` retorna `ModeBrief` por padrão (mais econômico)
- Busca web: `keywords.go` roda primeiro (grátis); Groq só como fallback se ambíguo
- `shouldSearchWeb` via Groq: `max_tokens: 10`, retorna só "yes"/"no"

### NLU / DetectIntent — regras de desambiguação
A lista de comandos reconhecidos fica em `internal/domain/ia/commands.go` (única
fonte de verdade). O prompt do `DetectIntent` em `internal/domain/ia/intent.go`
usa `{commandList}` placeholder inserido via `strings.ReplaceAll` — nunca
hardcode a lista no texto do prompt. Ao adicionar comando novo, edite
`nluCommands` + `nluCommandDesc`.

**Formato do prompt (compressão):** O prompt está comprimido para minimizar
tokens de entrada (~1715 chars estáticos). Ao adicionar comandos novos, siga
o formato denso: 1 linha por comando com variações separadas por `/`, sem
linhas extras. JSON example explícito só para comandos com args complexos
(agenda, contagem, feriado). Regras de desambiguação em notação compacta
`gatilho→comando` na seção DESAMBIGUAÇÃO, não em frases longas. Não adicione
exemplos repetitivos que demonstrem o mesmo padrão com wordings diferentes —
o modelo generaliza com poucos exemplos densos.

As regras abaixo estão codificadas no system prompt de `DetectIntent` em
`internal/domain/ia/intent.go`. Ao alterar o prompt, mantenha esta documentação
sincronizada.

| Gatilho | Contexto → Comando | Contexto → Outro comando |
|---|---|---|
| `coloca` | música/som/banda → **play** | efeito (echo, reverb, robot) → **efeito** |
| `manda` | música/som → **play** | lembrete/aviso/recado → **agenda** |
| `conta` | piada/me faz rir → **piada** | fato/curiosidade → **fato**; dias/tempo → **contagem** |
| `transforma` | foto/imagem → figurinha → **sticker** | figurinha/sticker → foto → **unsticker** |
| `quantos dias` / `faltam` | contagem regressiva → **contagem** | aviso/lembrete → **agenda** |
| `cotação` de | dólar/euro/moeda → **cotacao** | produto/serviço → vazio |
| pergunta climática curta | `chove?` `faz frio?` `vai ter temporal?` → **clima** | — |

Fallback para ambíguos: `coloca` → play, `manda` → agenda, `conta` sozinho → piada.

### Tavily
- `Country: "brazil"` em toda busca
- `IncludeDomains` só em buscas de preço/produto (não em buscas gerais)
- `enrichQueryBR`: adiciona "preço brasil reais" automaticamente em `isPriceQuery`
- `Days`: 3 para news, 7 para preço, 0 para geral
- `IncludeRawContent: true`, `IncludeAnswer: true`
- Score mínimo: `0.3` para filtrar resultados

### Memória da IA
- Duas camadas coexistem: `chat_summaries` (resumo textual) + `user_facts` (fatos atômicos)
- `user_facts`: fatos discretos por `(chat, user_jid)` com campo `confidence`
- `NeedsSummary`: checa count de mensagens E `updated_at` do resumo (cooldown 2h)
- `refreshChatSummary`: assíncrono, dedup por chat, `max_tokens: 350`
- `extractAndStoreFacts`: assíncrono, dedup por `chat+user`, `max_tokens: 200`
- Fatos expirados (30 dias sem update) removidos pelo `StartCleanup`
- `formatMessagesForSummary`: incluir sender no label para grupos

### Scheduler
- Ticker: **15 segundos** (não 1 minuto)
- Interface `Job`: `Name() string`, `Next(time.Time) time.Time`, `Run(ctx) error`
- Jobs one-shot: `Next()` retorna `time.Time{}` após execução → removidos automaticamente
- `DynamicJob`: persistido em `storage/dynamic_jobs.json` via `DynamicStore`
- Jobs expirados (`RunAt.Before(now)`) são ignorados na carga inicial
- Log obrigatório: início, sucesso, erro e remoção de cada job

### Agenda
- `parseAgendaTime`: suporta ISO8601, `DD/MM HH:MM`, `DD/MM/YYYY HH:MM`,
  `D de mês HH:MM`, `D de mês de YYYY HH:MM`, tempo relativo ("daqui 5 minutos")
- `normalizePtMonths`: lowercase + substituição antes do `time.Parse`
- Datas sem hora: assume 08:00 local
- Datas sem ano: assume ano atual; se já passou, avança para o próximo ano
- Limite: máximo 30 dias à frente
- Subcomandos: `lista` (jobs futuros ordenados por RunAt) e `remover <número>`
- `message := strings.Join(args[1:], " ")` — nunca `args[1]`

### Audio / Play
- PTT (`AudioMessage` + `PTT: true`): usado em mambo, dio, cafe, efeito, scheduler jobs
- Música (`!play`): `DocumentMessage` com `FileName`, `Mimetype`, `JpegThumbnail`
  - Upload via `whatsmeow.MediaDocument`
  - `extractCoverArt`: ffmpeg `-an -vcodec mjpeg -vframes 1`, retorna nil se falhar
  - `FileName`: `"Artista - Título.ogg"`, fallback `"audio.ogg"` se ambos vazios
- OGG para WhatsApp: `-c:a libopus -b:a 64k -ar 48000 -ac 1`

### PO Token (HTTP 403 do YouTube) — bgutil
- Provedor oficial `Brainicism/bgutil-ytdlp-pot-provider` — plugin e servidor
  **na mesma versão** (pinada em `BGUTIL_VERSION` do `scripts/setup.sh`, hoje 2.0.2)
- **Plugin:** `bin/yt-dlp-plugins/bgutil-ytdlp-pot-provider.zip` — o yt-dlp
  carrega zip como pacote via `--plugin-dirs`
- **Servidor:** `bin/bgutil-pot-server/` (dir `server/` do repo oficial) com
  deps via `npm ci --omit=dev`. **Nunca usar `deno install` aqui**: o layout de
  symlinks que ele gera (827 links, 227MB com dev deps) não sobrevive a ZIP de
  deploy — o `npm ci` gera `node_modules` clássico (93MB, dirs reais) e o
  Deno resolve normalmente (testado: boot + `/ping` + geração de token)
- **Boot:** campo `START` do dashboard = `bash scripts/start.sh` (cria
  `scripts/start.sh`, `chmod +x`). O script: loop de auto-restart de 5s do
  servidor → healthcheck `/dev/tcp/127.0.0.1:4416` (máx. 30s) → `exec ./Shinobu`.
  Servidor caindo não derruba o bot; sem servidor o !play fica 403
- **Comando do servidor:** de dentro de `bin/bgutil-pot-server/`:
  `../deno run --allow-env --allow-net --allow-ffi=node_modules --allow-read=node_modules src/main.ts --port 4416`
  (bind só em `127.0.0.1`/`::1` — nunca expor a porta; advisory de RCE da 2.0.0)
- **Healthcheck:** `GET http://127.0.0.1:4416/ping` → `{"server_uptime":…,"version":"2.0.2"}`
- **Log:** `storage/bgutil-pot-server.log` (truncado a cada boot do start.sh)
- **`buildArgs()`:** `--plugin-dirs` só entra se o diretório **existir** — o
  yt-dlp aborta com `ValueError: Invalid plugin directory` (exit 1) se o path
  não existir. `--proxy` só entra com `music.proxy`/env `YTDLP_PROXY` preenchido
- **`--cookies` (bot check):** o erro `Sign in to confirm you're not a bot` é
  do estágio de **extração** — o PO token **não** cobre ele; quem resolve são
  cookies de conta. `buildArgs` passa `--cookies <path>` só se o arquivo
  existir (default `cookies.txt` na raiz, env `MUSIC_COOKIES_PATH`; "" desativa).
  O `cookies.txt` do container veio do notebook, é ignorado por commit
  (`squarecloud.ignore`) e precisa de upload manual se o app for recriado.
- Config: `music.pluginDirs` (default `./bin/yt-dlp-plugins`, env
  `YTDLP_PLUGIN_DIRS`), `music.cookiesPath` (default `cookies.txt`, env
  `MUSIC_COOKIES_PATH`) e `music.proxy` (env `YTDLP_PROXY`) em `config.yaml`/`.env`
- PO token **não garante** bypass em IP de data center (aviso do README
  oficial) — se o 403 persistir, `YTDLP_PROXY` no `.env` (proxy residencial)
- canvas (geração do token) usa binário pré-compilado com libs embarcadas em
  `node_modules/canvas/build/Release/` — não exige libs de sistema no container
- **Atualizar:** trocar `BGUTIL_VERSION` no setup.sh e rodá-lo; nunca misturar
  versão de plugin e servidor

### WhatsApp / whatsmeow
- JID: sempre usar `ToNonAD()` para comparações e logs
- Grupos: JID termina em `@g.us`; usuários em `@s.whatsapp.net`
- `@all` nativo: `ExtendedTextMessage` com texto `"@all"` e `ContextInfo.NonJIDMentions = 1`
- Fingerprint SSL: confirmar na primeira conexão cliente→servidor
- Status updates: `evt.Info.Chat` = `status@broadcast` (Server: "broadcast")
  - Filtro em `HandleMessage`: `chat.Server == "broadcast"` descarta status e broadcast lists
  - Respostas a status são visíveis publicamente — nunca responder
  - Broadcast lists também usam Server `"broadcast"` mas com User diferente de `"status"`

### Texto enviado ao WhatsApp
- Limite do WhatsApp: ~4096 caracteres. `whatsapp.SendText` **trunca em 3500** e
  acrescenta "… (continua)" (corta por runes, nunca no meio de um caractere UTF-8).
- Todo envio de texto passa por `truncateText` — nenhum caminho envia texto cru.

### Erros de comando (vocês da Shinobu)
- `commands.ErrNotACommand`: o handler não reconheceu a entrada (ex.: moeda
  inválida). No caminho NLU cai na conversa da IA; **no caminho com prefixo
  responde o usuário** (antes ficava em silêncio).
- `commands.NotACommand(msg)`: erro com mensagem amigável para o usuário
  (`NotACommandError` + `Unwrap` → `errors.Is` continua funcionando).
- `noteapi.OK(code)`: classifica o status HTTP do notebook. `code == 0` =
  conexão morta antes da resposta — para operação destrutiva (reboot/túnel)
  significa "provavelmente executou"; para as demais, é falha.

### Temporários
- Nome **único por requisição** (`os.CreateTemp`). Nunca `fmt.Sprintf("...-%d",
  os.Getpid())` — duas requisições simultâneas colidiam no mesmo arquivo.

### Album (múltiplas mídias)
- WhatsApp entrega cada item do album como `*events.Message` separado
- Primeiro item: `AlbumMessage` protobuf com `ExpectedImageCount` + `ExpectedVideoCount`
- Itens subsequentes: `MessageAssociation` (type `MEDIA_ALBUM`) com `ParentMessageKey` apontando pro pai
- `whatsmeow` **não** reagrupa albums — cada item é evento independente
- `AlbumCoordinator` em `internal/commands/album.go`:
  - Bufferiza itens até todos chegarem (ou timeout 10s)
  - `pendingAlbum`: map[parentMsgID] → items, expected, timer
  - Itens filho sem texto são capturados antes do guard `msg == ""` no router
- `BatchHandlerFunc` em `types.go`: assinatura para handlers de album
- `RegisterBatchCommand` no Router: registra handler normal + batch
- Comando `!sticker` registrado via `RegisterBatchCommand` com `StickerAlbumCommand`
- Quando `handlePrefixedCommand` detecta `AlbumMessage` + `BatchHandler != nil`:
  - Chama `albumCoordinator.Bufferize(parentID, evt, cmdName, args, expected)`
  - Se todos chegaram, `Dispatch` → `dispatchBatch` → `BatchHandler`
  - Senão, timer de 10s dispara dispatch parcial
- Limite: `albumMaxItems = 30` itens por album

### Sticker / figurinha (inclui audio sticker)
- `!sticker` (`internal/commands/public/sticker.go`): imagem/vídeo →
  `sticker.ConvertToWebP` (512×512; animado até 10s, 10 fps com redução para 5 ou 2 fps se necessário) →
  `client.Upload(ctx, webp, whatsmeow.MediaImage)` → `whatsapp.SendSticker`
- `!ss` / `!stickersom` (`sticker_audio.go`): vídeo/GIF → **separa a trilha**
  (`ffmpeg.ExtractOpus`: OGG Opus 64k/48k/mono, cortado em 10s) + gera a
  figurinha → upload da imagem (`MediaImage`) e do som (`MediaAudio`) →
  `whatsapp.SendAudioSticker`
  - Entrada: vídeo (ou GIF) **com legenda `!ss`**, ou `!ss` citando o vídeo
  - Arquivo **sem trilha de áudio** (`ffmpeg.ErrNoAudioTrack`): envia a
    figurinha comum + aviso (`msgAudioStickerNoAudio`) — fallback, não erro
  - O WhatsApp valida o som: OGG/Opus, 1–10s, ≤256 KiB. WebP de 512×512 com até 100 KiB estático ou 500 KiB animado, incluindo EXIF
- **Formato do audio sticker** (`whatsapp/sticker.go` → `SendAudioSticker`):
  ```
  Message.AudioStickerMessage (campo 134) = FutureProofMessage{Message:
      StickerMessage { URL/mediaKey/... da IMAGEM,
                       oneof audio { AudioMessage = 26 } com URL/mediaKey/próprio do SOM } }
  MessageContextInfo (MessageSecret 32 bytes) fica FORA do embrulho
  ```
  - Upload: imagem `MediaImage`, som `MediaAudio` — a lib não expõe
    `UploadSticker` (whatsmeow PR #1366 segue aberto)
  - `IsAnimated` acompanha o webp; `Width/Height = 512`
- **Recebimento**: whatsmeow ≥ `2026-11-25` desembrulha `audioStickerMessage`
  em `events.UnwrapRaw` e seta `IsAudioSticker` — `msg.StickerMessage` chega
  pronto no handler (sem isso, `media.DownloadFromEvent` não acha a figurinha)
- `!unsticker` (`commands/public/unsticker.go`):
  - Estático → `ffmpeg.ConvertWebPToPNG` (ok)
  - Animado → `sticker.ConvertAnimatedWebPToMP4` (webp→png→mp4)
- **WebP animado NÃO decodifica no ffmpeg empacotado** (7.0.2 johnvansickle):
  - Log: `skipping unsupported chunk: ANIM/ANMF` → `image data not found` →
    `Conversion failed!` (isso derrubava o `!unsticker` animado)
  - O demuxer animado (`libavformat/webp_anim_dec.c`) só entrou em 2026-05 e
    **não existe** nas branches de release 7.x/8.x — trocar o ffmpeg por uma
    release nova não resolve (a URL `ffmpeg-release-amd64-static.tar.xz`
    ainda serve 7.0.2)
  - Caminho viável e testado: `webpmux -get frame N` → webp **estático** →
    composição em Go (`domain/sticker/animated.go`) → PNG sequencial →
    `ffmpeg.ConvertPNGSequenceToMP4`
  - `webpmux -info` devolve canvas, nº de frames e
    `width/height/x_offset/y_offset/duration/dispose/blend` por frame.
    **Frames podem ser parciais** (offset no canvas) — a composição é
    obrigatória: `blend=no` substitui a área, `dispose=background` limpa a
    área do frame anterior. Fundo com alfa baixo vira preto opaco (MP4 não
    tem alfa)
  - Limite de segurança: canvas ≤1024, ≤300 frames (evita estourar RAM/disco
    em webp que não é sticker)
  - `webpmux -frame` (montagem de animação em teste): 3 args separados —
    `webpmux -frame <arquivo> "+d+x+y+dispose±b" ... -bgcolor A,R,G,B -o out`
- Temporários sempre via `os.CreateTemp` (nunca derivado de PID)

---

## Padrões de código

### Handler público
```go
func XyzCommand(ctx context.Context, client *whatsmeow.Client,
    evt *events.Message, args []string) error {
    // validação de args
    // delegação para domain
    // whatsapp.Reply(...)
}
```

### Handler com dependências (closure)
```go
func XyzHandler(dep *domain.Dep, logger *zap.Logger) commands.HandlerFunc {
    return func(ctx context.Context, client *whatsmeow.Client,
        evt *events.Message, args []string) error {
        return XyzCommand(ctx, client, evt, args, dep, logger)
    }
}
```

### Registro em app.go
```go
r.RegisterCommand(commands.CommandMeta{
    Name:        "xyz",
    Description: "Descrição do comando",
    Type:        commands.CommandTypeUtility,
    Private:     false,
}, public.XyzHandler(dep, logger))
```

### Job do scheduler
```go
type XyzJob struct { ... }
func (j *XyzJob) Name() string            { return "xyz" }
func (j *XyzJob) Next(now time.Time) time.Time { ... }
func (j *XyzJob) Run(ctx context.Context) error { ... }
```

---

## O que NÃO fazer

- Não usar `http.DefaultClient` — sempre criar `&http.Client{Timeout: ...}`
- Não usar `go func()` direto — sempre `gosafe.Go`
- Não usar `display_name` cru do Nominatim no `DisplayName`
- Não repetir regras de comportamento no user content se já estão no system prompt
- Não deixar `max_tokens` em aberto em chamadas de API
- Não deixar `<think>` de modelos de raciocínio vazar — `callGroq` já aplica
  `ReasoningFormat: "hidden"` + `stripThinkTags`; se montar `IARequest`
  manualmente (ex: `DetectIntent`), aplicar `stripThinkTags` no response
- Não adicionar abstrações desnecessárias — só remover as que atrapalham
- Não modificar handlers existentes para adicionar nova feature — criar novo ou extender
- Não commitar a pasta `storage/` nem binários de `bin/`

---

## Melhorias pendentes (tracking)

### Feito nesta sessão (2026-06-30)
- `handler.go`, `client.go`, `stats.go`: 3 raw `go` convertidas para `gosafe.Go` com logger injetado
- `nlu.go:163` e `router.go:254`: erros silenciosos de handler/reply agora logados com `r.log.Warn`
- `nlu.go` (230 linhas) dividido em `nlu.go` (dispatch) + `nlu_detect.go` (heurísticas e detecção)
- `tavily.go` (169 linhas) dividido em `tavily.go` (core search) + `tavily_query.go` (helpers de query)
- Doc comments adicionados em toda a API pública do `Router`, `Scheduler`, `Job`, `Config`, `Handler`

### Feito nesta sessão (2026-07-01)
- `dispatchableCommand` duplicado removido: exportado `ia.DispatchableCommand()`, commands/nlu.go
  usa a centralizada em vez de manter cópia própria em nlu_detect.go
- `tavily.go`: criava `http.Client{Timeout: 10s}` local — agora recebe `*http.Client` via parâmetro
- `router.go`: hooks recebiam `context.Background()` — agora passam contexto com 30s de timeout
- `jid.go`: `ResolveContactName` e `ResolvePNFromLID` usavam `context.Background()` —
  agora aceitam `ctx context.Context` como primeiro parâmetro
- `ia/ia.go` (169L → 83L): tipos movidos para `models.go`, `callGroq` para `groq.go`,
  `baseSystemMessages` e `appendPersistentAndRecent` para novo `context.go`
- `ia/summary.go` (175L → 145L): `formatMessagesForSummary` extraído para `summary_format.go`
- `weekday/job.go Run()`: IIFEs anônimas removidas — `cancel()` explícito após cada operação
- `weatherHandler` local em `app_commands.go` substituído por `public.WeatherHandler()` exportado
- `configs/config.go`: adicionadas `mapstructure` tags em GroqConfig, TavilyConfig, MusicConfig, OwnerConfig
- `config.example.yaml`: seção de variáveis de ambiente documentada
- `admin/debug.go` (235L → 126L): `resolveTargetJID`, `pushNameFromEvent`, `WhoisHandler`
  extraídos para `whois.go`

### Feito nesta sessão (2026-07-02)
- `commands.go` criado: fonte única de verdade para NLU commands (`nluCommands` + `nluCommandDesc`);
  `DispatchableCommand` migrado de switch para `map[string]struct{}` com `sync.Once`;
  `buildNLUPromptSection()` gera lista de comandos para o prompt
- `intent.go` reescrito: template compacto (~500 tokens, down from ~1700), MaxTokens 150→50,
  placeholders via `{today}`/`{tomorrow}`/`{commandList}`, extração JSON limpa sem `extractJSON`
- Weather bug fix: `WeatherCommand` (guard utf8.RuneCountInString < 2), `Lookup` (guard
  strings.TrimSpace vazio), prompt de DetectIntent (regra "NUNCA invente cidade")
- Prompt compression: exemplos de detectIntent convertidos de JSON-por-linha para formato denso
  `input→args`, redundâncias removidas, ~1200→~500 tokens
- **Part 3.1 — strings.Builder simplificados** em 9 arquivos: whois.go, debug.go, birthday/job.go,
  birthday/handler.go, ia/commands.go, ia/prompts.go, ia/tavily.go, feriado.go, agenda.go,
  cotacao.go, admin/memoria.go, domain/history/memory.go (FormatFacts + FormatAtomicFacts)
- Mantidos como strings.Builder: menu.go (nested loop complexo), message_history.go (loop-based),
  summary_format.go (loop), normalize.go (char filtering), ia/prompts.go (já é retorno direto)
- **Part 3.2 — Go idioms**: código já usa `slices.Contains` e `max()` nativamente; nenhum
  novo candidato encontrado para `slices.Contains`, `min`/`max` ou `maps.Copy`
- AGENTS.md atualizado com convenção weather empty-location guard e sistema commands.go

### Feito nesta sessão (2026-07-02, reply-context)
- `message_text.go`: adicionados `ExtractContextInfo` e `ExtractQuotedText` públicos
- `nlu_detect.go`: adicionado `isReplyToBot` — checa `ContextInfo.Participant` vs bot JID
- `isNLApplicable`: nova heurística (2) para reply-to-bot, antes do `nlpGroupTrigger`
- `intent.go`: `DetectIntent` aceita `quotedContext`, injeta como "Contexto da conversa"
  no user content quando presente; regra 7 adicionada ao prompt
- `nlu.go`: `handleNaturalLanguage` extrai quoted text e passa para `DetectIntent` e
  `handleShinobuMention`; `handleShinobuMention` anexa contexto ao prompt no fallback
- AGENTS.md atualizado com seção reply-to-bot

### Feito nesta sessão (2026-07-02, weather card — single-day)
- `card.go` + `card_icons.go`: gerador de card PNG via `fogleman/gg` — gradiente,
  ícones vetoriais (sol/nuvem/chuva/neve/tempestade/nevoeiro), temperatura,
  localização, sensação/umidade/vento
- `fonts/Inter-{Regular,Bold}.ttf` baixadas em `assets/fonts/` e cacheadas via `sync.Once`
- `whatsapp/image.go`: `SendImageBytes` conveniência upload+send
- `weather.go`: `WeatherCommand` tenta card visual, fallback para texto se falhar
- `app_commands.go`: `WeatherHandler` agora recebe logger
- AGENTS.md: seção Weather atualizada com card visual e gg

### Feito nesta sessão (2026-07-02, 5-day vertical card)
- **Location bug diagnosed:** sem shadowing/stale value em WeatherCommand — `loc.DisplayName`
  vem sempre de `results[0]` do `geo.Lookup`. "São Paulo" em queries não relacionadas era
  Nominatim retornando state como fallback quando city/town/village vazios. Adicionado log
  de debug `"clima: cidade resolvida"` para traceabilidade.
- **`card.go` reescrito:** `GenerateCard` → `GenerateForecastCard(forecasts, location, country)`
  — layout vertical 5 dias: header (130px) + rows (100px cada), fundo gradiente neutro,
  fundo alternado entre rows, divisores, indicador de precipitação
- **`card_icons.go`:** line widths now proportional to size (`size * factor`) — icons scale
  cleanly at 50px for day rows
- **`weather/weather.go`:** `DailyForecast` struct + `dailyResponse` + `GetDailyForecast`
  (`daily` param, independente de hourly) + `fetchDaily` (mesmo padrão de fetchHourly)
- **`weather.WeekdayPT`:** exportado em `card.go` — reusável por outros pacotes (ex: texto
  fallback em weather.go)
- **`commands/public/weather.go`:**
  - Sem data → `GetDailyForecast` + `GenerateForecastCard` + `buildForecastText` fallback
  - Com data (`-YYYY-MM-DD`) → `GetForecastForDate` + texto (legado)
  - `buildForecastText`: fallback textual de 5 dias com labels, emoji, temp, precip
  - `logger.Debug("clima: cidade resolvida", ...)` para rastrear location vs query
- AGENTS.md: seção Weather atualizada com 5-day card, location bug fix, WeekdayPT

### Feito nesta sessão (2026-07-02, weather card — hero+list)
- **Location bug re-verified:** flow traceado — `loc := results[0]` é a única atribuição, sem
  shadowing, sem stale value, sem variável intermediária. Root cause confirmado como Nominatim
  retornando state name quando city/town/village vazios. Guards já existentes são suficientes.
- `apparent_temperature_max` adicionado aos params daily da Open-Meteo: `DailyForecast.ApparentTempMax`,
  `dailyResponse.Daily.ApparentTemperatureMax`, `GetDailyForecast` popula o campo, `fetchDaily` URL
  atualizada — permite hero mostrar "Sensação X°" sem segunda chamada de API.
- **`card.go` reescrito com hero + list:** layout vertical: hero (220px, gradiente por WMO code)
  + daily list (4 rows de 90px, fundo sólido escuro). `drawHeroBackground`, `drawHeroSection`,
  `drawBigIcon`, `drawDailyList`, funções auxiliares de row. "Hoje" só no hero, nunca repetido na lista.
- **`GenerateForecastCard` signature:** `(forecasts, current *WeatherResult, location, country)`
  — `current` é opcional (nil = usa forecasts[0] como hero). Handler passa nil (single-call approach).
- **Hero icon:** 100px (vs 50px nas rows), desenhado à direita (~620px).
- **`WeatherCommand`:** chamada única `GetDailyForecast(ctx, lat, lon, 5)`, passa `nil` para `current`.
- AGENTS.md: seção Weather atualizada com hero+list, fonte gofont, signature.
- `go build ./...` e `go vet ./...` passam sem erros.

### Feito nesta sessão (2026-07-04, NLU bare-mention fix)
- **Root cause confirmada:** dupla — (1) sinal fraco: `DetectIntent("Shinobu", "")` sem conteúdo
  faz o modelo "chutar" um comando qualquer; (2) vazamento de contexto: reply a mensagem do bot
  com apenas "Shinobu" injetava o texto anterior (ex: piada) no `DetectIntent`, fazendo o modelo
  re-despachar o mesmo comando.
- **`isBareMention`** adicionado em `nlu_detect.go`: roda ANTES de qualquer classificação ou
  extração de contexto. Remove "shinobu" e o JID do bot, verifica se sobrou <3 runas —
  mensagens só com o nome do bot vão direto pra conversa, sem passar pelo `DetectIntent`.
- **`hasActionableContent`** adicionado em `nlu_detect.go`: só injeta `quotedContext` no
  `DetectIntent` se a mensagem atual tiver ≥2 palavras. Impede que saudações ("tudo bem?")
  recebam contexto que contaminaria a classificação.
- **Prompt hardening** em `intent.go`: regra 8 adicionada — "se for apenas saudação/nome do
  bot/sem pedido claro, retorne SEMPRE `{"command":"","args":[]}`" com exemplos explícitos.
- `go build ./...` e `go vet ./...` passam.

### Feito nesta sessão (2026-07-04, multi-intent + Groq 429 + card text measurement)
- **Multi-intent precedence (Part 1):** regra 9 adicionada ao prompt de `DetectIntent` em `intent.go` —
  "se múltiplos pedidos, retorne APENAS o primeiro comando na ordem de leitura". Exemplos concretos
  adicionados no bloco de exemplos do prompt.
- **Groq 429 retry with backoff (Part 2):**
  - `RateLimitError` type em `groq.go` com error message Shinobu-toned
  - `groqChatRaw` (HTTP real, sem retry) + `groqChat` wrapper com retry (2 tentativas, backoff
    exponencial 2s→4s→10s max, ctx cancel respect)
  - 429 detection no status check de `groqChatRaw` — retorna `RateLimitError` em vez de generic error
  - Todos os 7 call sites (`callGroq` via `AskIA`/`QuickChat`, `DetectIntent`, `classifyNeedsWebSearch`,
    `extractAndStoreFacts`, `generateConversationSummary`) passam por `groqChat` e herdam o retry
- **Weather card text measurement (Part 3):**
  - `card_text.go` criado com `truncateToWidth` (binary-search truncation) e `measureWidth`
  - `faceBold20` + `faceReg16` adicionados em `card.go` para fallback de tamanho
  - `drawHeroSection`: label cidade+país medido em `faceBold26`, fallback para `faceBold22` → `faceReg20`
    com truncamento se exceder 725px
  - `drawDayLabel`: truncamento via `truncateToWidth` se exceder `rowLabelW` (120px)
  - `drawDayDescription`: truncamento via `truncateToWidth` se exceder `rowDescMaxW` (260px)
- **AGENTS.md limpo:** referência stale a `extractJSON(s)` substituída pela convenção real de
  `json.Unmarshal` direto
- `go build ./...` e `go vet ./...` passam.

### Feito nesta sessão (2026-07-04, prompt compression)
- `intent.go` promptTmpl comprimido: 2860→1715 chars estáticos (-40%), 46→38 linhas
  - Exemplos: formato denso 1 linha/comando com `/` para variações
  - JSON examples mantidos só para comandos com args complexos (agenda, contagem, feriado)
  - Regras de desambiguação (9 preservadas) consolidadas em notação `gatilho→comando`
  - Seção DATAS enxugada — commandList já descreve formato de args
  - Segurança e regras de bugfix (bare mention, multi-intent, context) preservadas
- AGENTS.md: nota de convenção de formato comprimido adicionada para futuros comandos

### Feito nesta sessão (2026-07-04, Qwen3 think tags fix)
- `models.go`: adicionado campo `ReasoningFormat` ao `IARequest` (`json:"reasoning_format,omitempty"`)
- `groq.go`: `isReasoningModel()` detecta qwen/gpt-oss; `callGroq` define `ReasoningFormat: "hidden"`
  para modelos de raciocínio e aplica `stripThinkTags` no response — fix central, todos os
  callers herdam automaticamente
- `utils.go`: `stripThinkTags` — regex `(?s)<think>.*?</think>` como safety net
  contra vazamento residual de blocos de raciocínio
- `intent.go`: `DetectIntent` aplica `stripThinkTags` no content antes do parse JSON (safety net)
- `groq.go` e `models.go`: gofmt aplicado (alinhamento de campos do struct)

### Feito nesta sessão (2026-07-04, intent kill-switch + model revert)
- **Model revert:** `ModelScoutFast` de `qwen/qwen3.6-27b` → `openai/gpt-oss-120b` —
  Qwen thinking mode consumia todo max_tokens com `reasoning_format: hidden`, resultando
  em respostas vazias. GPT-OSS-120b é estável e já provado como `ModelWebStrong`.
- **ReasoningEffort:** `IARequest.ReasoningFormat` renomeado para `ReasoningEffort` com valor
  `"low"` — minimiza tokens de raciocínio, maximiza tokens de resposta. `stripThinkTags`
  mantido como safety net.
- **Intent kill-switch:** `bot.intentEnabled` (default: `false`) adicionado a `BotConfig`,
  `Router` e `buildRouter`. `handleNaturalLanguage` pula `DetectIntent` quando `false` —
  mensagens com menção vão direto para `handleShinobuMention` (conversa IA).
  Todo o código de Intent permanece intacto, pronto para reativar.
- Arquivos alterados: `models.go`, `groq.go`, `config.go`, `config.example.yaml`,
  `router.go`, `nlu.go`, `app.go`

### Feito nesta sessão (2026-07-17, album sticker support)
- **Album Coordinator** (`internal/commands/album.go`): buffering de itens de album
  - Detecta `AlbumMessage` (primeiro item) e `MessageAssociation` (itens filhos)
  - Bufferiza até todos chegarem ou timeout 10s, limite 30 itens
  - Thread-safe com `sync.Mutex`, `dispatched` flag evita double-dispatch
- **BatchHandlerFunc** (`internal/commands/types.go`): novo tipo para handlers de album
- **RegisterBatchCommand** (`internal/commands/router.go`): regista handler + batch
- **Router album detection** (`internal/commands/router.go`):
  - Itens filho (`HasMediaAlbumAssociation`) são capturados antes do guard `msg == ""`
  - `handlePrefixedCommand` detecta `AlbumMessage` + `BatchHandler` → redireciona pro coordinator
  - `dispatchBatch` despacha com timeout de 120s
- **StickerAlbumCommand** (`internal/commands/public/sticker_batch.go`):
  - Processa múltiplos itens em lote, envia status único
  - Continua processando mesmo se itens individuais falharem
  - Reporta ok/fail ao final
- **Comando sticker**: registrado via `RegisterBatchCommand` com `StickerAlbumCommand`
- Arquivos criados: `album.go`, `sticker_batch.go`
- Arquivos alterados: `types.go`, `router.go`, `app_commands.go`, `AGENTS.md`
- `go build ./...` e `go vet ./...` passam sem erros

### Feito nesta sessão (2026-11-09, refactor + tests + make release)
- **SQLite unificado:** `internal/infra/database/database.go` troca mattn/go-sqlite3 por
  modernc.org/sqlite (puro, sem cgo); nome `sqlite3` no config é normalizado para `sqlite`.
  `CGO_ENABLED=0` agora é seguro no build inteiro.
- **Binary slim:** build com `-trimpath -ldflags "-s -w"` + `CGO_ENABLED=0` —
  37.4MB → 24.9MB (~33% menor). UPX rejeitado (RAM 512MB do contêiner).
- **Dedupe:** `noteapi.StatusRef` estendido (Goroutines/Version); `admin/stats.go` usa
  `noteapi.Client` em vez de HTTP próprio; `music.Config` removido (migra pra noteapi).
- **Split:** `internal/app/app_commands.go` (395L → 236L) + novo `app_commands_admin.go` (169L)
  — registro de admin commands separado do público.
- **Geocoding:** helpers extraídos em `geocode_helpers.go` (`resolveGeoJSON`,
  `combineDisplayName` — fix de vírgula pendente no Open-Meteo DisplayName).
- **Music temp files:** `writeTempFile(pattern, ext, data)` em `cover.go` centraliza
  os `os.CreateTemp` (cover, efeitos de áudio).
- **history.StartCleanup:** erros de delete agora logados (antes silenciosos).
- **Tests novos:** `ia/utils_test.go`, `geocoding/geocode_helpers_test.go`,
  `weather/weather_helpers_test.go`, `commands/album_test.go` (coordinator + helpers),
  `commands/ratelimit_test.go`, `ia/commands_test.go` (DispatchableCommand),
  `commands/public/agenda_parse_test.go` — **bug fix real:** ISO-8601
  (`2026-12-25T09:30`) não parseava no `parseAgendaTime` porque `normalizePtMonths`
  lowercasa a string inteira; ISO é tentado antes da normalização.
- **Integration tests** (tag `integration`, gate `INTEG=1`): geocoding (Nominatim+Open-Meteo),
  weather (Open-Meteo), cotacao (AwesomeAPI) — todos passaram contra as APIs reais.
  Feriado fica de fora (precisa FERIADOS_API_KEY).
- **Makefile reescrito:** `make release` único (test → build otimizado → add/commit/tag
  semver com bump de patch automático → push). Overrides: `VER=`, `MSG=`, `DRY=1`.
- **README:** seção "Build e release (make release)" adicionada.
- `go build ./...`, `go vet ./...`, `gofmt -l` limpos; 9 pacotes de teste ok.

### Feito nesta sessão (2026-11-10, auditoria de arquitetura — Etapa 1)
- **Auditoria completa** documentada em `docs/architecture/` (CURRENT_ARCHITECTURE,
  ARCHITECTURE_AUDIT, TARGET_ARCHITECTURE, IMPLEMENTATION_PLAN). Medido ao vivo
  na SquareCloud: RAM mediana 18 MB / pico 66 MB (limite 512 MB), CPU máx 0,6%.
- **Pânico corrigido**: `weather.go` indexava arrays da Open-Meteo sem guarda
  (panic em resposta parcial) → helper `dailyForecastAt` com guarda por campo;
  `card.go` acessava `forecasts[0]` sem validar → erro (fallback textual).
- **Sucesso falso corrigido**: `noteapi` devolvia `err == nil` em qualquer status
  HTTP → o owner recebia "✅ API reiniciando" em falha. Agora `noteapi.OK(code)`
  classifica; reboot/túnel mantêm a semântica "conexão morta = provavelmente
  executou".
- **Colisão de temporários corrigida**: `audio-out-<pid>.mp3` e
  `sticker-out-<pid>.webp` → `os.CreateTemp` (nome único por requisição).
- **`webpmux` com `CommandContext`** (antes ficava órfão) e `%w` no erro.
- **`moveFile`**: destino já existente (outro download ganhou) deixa de ser
  erro — antes caía no fallback remoto e devolvia mp3 no lugar de m4a.
- **`StartMemoryCleanup` ligado no boot** — `user_memory` não cresce mais.
- **`ErrNotACommand` tratado no caminho com prefixo** — `!cotacao usd` inválido
  responde em vez de ficar mudo.
- **Texto truncado em 3500 chars** no envio (WhatsApp recusa acima de ~4096).
- **`noteapi.NewClient` com logger nil** não entra mais em panic.
- Testes novos: `weather_daily_test.go`, `card_test.go`, `noteapi_test.go`,
  `text_test.go`, `move_file_test.go`, `not_a_command_test.go`.
- **Etapa 2 — identidade do owner**: novo pacote `internal/identity` com a
  regra única `Owner.Matches(user, jid)` (aceita número **ou** JID, com
  normalização de `@lid`/`@s.whatsapp.net` e sufixo de dispositivo). As 4
  comparações divergentes (middleware de comandos privados, `!fig`, `!aniversário`
  e o modo "mestre" da IA) passam a usar essa regra. `cfg.Owner` unifica
  `usersJID.owner` + `owner.number` (envs `OWNER_JID`/`OWNER_NUMBER` seguem
  valendo). `SetBotJID` agora é chamado no boot (antes `botJID` ficava vazio e
  a menção por @jid nunca era detectada). A lista de ignorados passa a usar a
  chave normalizada (número) — o `!ignorar` gravava o número e a checagem
  procurava o JID, então **ninguém era bloqueado**.

- **Etapa 3 — ciclo de vida e reconexão**: contexto raiz cancelável
  (`context.WithCancel` + `defer cancel()`), cadeia de encerramento explícita
  (cancel → `sched.Stop()` → `Disconnect()` → fechar bancos), `bot.Listen(ctx)`
  (sinal **ou** contexto), **handlers registrados antes do `Connect`** (as
  mensagens do início do processo e o backlog do offline-sync eram
  descartados). Eventos de conexão agora são tratados e registrados:
  `Connected`, `Disconnected`, `LoggedOut`, `StreamReplaced`, `ConnectFailure`,
  `TemporaryBan` — os graves avisam o dono (JID do dono vem de `cfg.Owner.JID`).
  `!shutdown` sinaliza o encerramento (hook do router → cancela o contexto) em
  vez de `os.Exit(0)`, que pulava `logger.Sync()` e `db.Close()`. Scheduler:
  cada job roda em goroutine própria (um job lento não atrasa os outros), usa o
  contexto do scheduler e fica marcado como "running" (ticker, `ForceRun` e
  `RunCheck` não disparam o mesmo job em paralelo). `yt-dlp` com `Pdeathsig`
  (não deixa filho órfão no container).

- **Etapa 4 — configuração previsível**: `configs.Load()` agora devolve
  `(*Config, error)` e **valida** prefixo, DSN, timezone e owner — o bot não
  sobe com config inválida (falha no boot, não no primeiro comando). Path
  canônico para as APIs (`groq.apiKey`, `tavily.apiKey`, `feriados.apiKey`,
  `owner.number`) **e** o legado `apicalls.*` como fallback (compatibilidade).
  `config.example.yaml` corrigido: o DSN usava `?_foreign_keys=on` (sintaxe do
  driver mattn, ignorada pelo modernc) — com foreign_keys desligado o
  `container.Upgrade` do whatsmeow falha e **o bot não sobe** em deploy novo.
  `NormalStickerChance` aceita 0 (default só quando não configurado, via
  sentinel -1). `DenoPath` com default. `checkDeps` ficou condicional a
  `music.localEnabled` (yt-dlp/deno só são exigidos no modo local). Viper
  deixou de ser global (instância por chamada). Testes: `config_test.go`.

- **Etapa 5 — persistência e integrações**: política única de SQLite em
  `infra/database.Open` (PRAGMA `foreign_keys` + `busy_timeout(5000)` + 1
  conexão) — o histórico usava `sql.Open` sem pragma e com pool ilimitado
  (risco de `SQLITE_BUSY`); o diretório `storage/` agora é criado no boot.
  Índice em `messages(sent_at)` (a limpeza horária varria a tabela toda).
  Novo `infra/cache` (map + TTL): geocoding 10min, clima 10min, cotação
  30min, feriado 6h, **música 24h** (era 7 dias). `io.LimitReader` em todos
  os bodies externos; wttr.in com User-Agent; erro de `ParseFloat` no
  geocoding deixa de virar (0,0); cotação com valor inválido mostra
  "indisponível" em vez de R$ 0,00 (NaN). Mídia: tamanho checado **antes**
  do download (FileLength do protobuf) — antes o arquivo inteiro ia para a
  RAM. `ia.Config` única (router + comandos de IA): mesmo HTTP client e
  **logger presente** (falhas de resumo/fatos não eram logadas). Retry de 429
  do Groq só na resposta principal (o resto virou 1 tentativa — até 12
  requisições por mensagem viraram no máximo 4). `mikael.NewStore` propaga
  erro de schema. `Cache.Hit` (morto) removido.

- **Etapa 6 — taxonomia de erro e resposta ao usuário**: novo
  `internal/domain/failure` (Category + `Classify` + `UserMessage`) —
  generaliza a taxonomia que já existia no `domain/music` (que agora
  implementa `FailureCategory`). O router **responde ao usuário** quando o
  handler falha (antes: silêncio) com a mensagem da categoria
  ("Não consegui falar com o serviço agora…"), e o erro técnico fica no log.
  Erro interno que vazava para o chat (`!ignorar`, `!jobs`, `!chatinfo`,
  `!fig`) deixou de vazar — mensagem amigável + log. Timeout da menção na IA
  30 s → 90 s (o pipeline encadeia até 4 chamadas). Descoberta: `!ajuda`/`!help`
  como alias de `!menu`, atalhos listados no menu e comandos privados
  visíveis para owner/admin (as categorias de administração ficavam vazias).

- **Etapa 7 — concorrência e recursos**: semáforo de **5 comandos
  simultâneos** no router (acima disso o usuário recebe um aviso em vez de o
  bot engasgar — antes havia uma goroutine por mensagem, cada uma capaz de
  baixar mídia e spawnar ffmpeg num host de 512MB). Rate limit por
  **(sender, chat)** — 11 mensagens num grupo não bloqueavam mais o mesmo
  usuário em todos os chats — e limite próprio para comandos de IA
  (5/min por remetente, mais apertado que o geral). `gosafe.Group` (WaitGroup
  + recover) para esperar tarefas no shutdown. O dispatch do album por
  `time.AfterFunc` agora passa por `gosafe.Go` — era o **único caminho sem
  recover**: um panic ali derrubava o processo inteiro. `ffmpeg.RunLowPriority`
  não sobrescreve mais o `SysProcAttr` do caller (preserva o `Setpgid`).
  `DynamicJob` marca o lembrete como concluído **também na falha** — antes
  reexecutava a cada tick de 15s enquanto o WhatsApp estivesse fora.

- **Etapa 8 — observabilidade e testes**: `make test` roda com **`-race`** (o
  detector de corrida faz parte do fluxo; duas races nos testes foram
  corrigidas). `gosafe` registra **stack trace** do panic e há um
  `gosafe.Group` (WaitGroup) para esperar tarefas no shutdown. Zap com
  **sampling** (100 linhas/s passam; o resto é agregado) — em debug o volume
  era real no contêiner. Logs sem PII: o texto do usuário não é mais
  logado (só o comando e a quantidade de argumentos) e o truncamento é por
  **runes** (nada de cortar UTF-8 no meio). `dupCache` (cache de respostas
  duplicadas) agora **poda** as entradas vencidas — antes crescia sem
  limite. `!stats` mostra contadores internos (mensagens, comandos, erros
  desde o boot). `scripts/setup.sh` fixa as versões do yt-dlp e do deno (com
  "latest" cada setup podia trazer um binário diferente do testado).
  README ganhou o **mapa de responsabilidades** por pacote.

- **Comandos ligáveis/desligáveis (controle remoto)**: novo
  `internal/commands/state.go` — estado de habilitação persistido em
  `assets/info/disabled_commands.json` (mesmo diretório da lista de
  ignorados). Comando desabilitado **não executa** (prefixo e NLU) e o
  usuário recebe um aviso — o resto do bot continua vivo. Comando admin
  `!comandos` (owner): lista os comandos com estado, `!comandos
  desabilitar <nome>` e `!comandos habilitar <nome>`. Como o app do bot na
  SquareCloud **não tem domínio público**, o canal com o Console é o
  inverso: o bot **consulta** o Console a cada 15s (`GET /api/v1/commands/state`)
  e **reporta** catálogo + estado aplicado a cada 60s
  (`POST /api/v1/commands/state`), ambos com o token `CONSOLE_TOKEN`
  (env). Sem `CONSOLE_URL`/`CONSOLE_TOKEN`, o bot funciona só com o
  estado local.

- **Contagem do Mikael ajustável**: `!mikael somar <n>` / `!mikael ajustar <n>`
  (só o dono) para corrigir a contagem de "pix" sem mexer no arquivo do
  banco — a tabela `messages` é limpa periodicamente, então recalcular por
  ela perderia o histórico. `!mikael` continua público (mostra a contagem).

- **whatsmeow / versão do client do WhatsApp**: o WhatsApp rejeita clients
  antigos com `Client outdated (405) connect failure (client version:
  2.3000.XXXXXXX)`. A versão do client web vive **dentro da lib**
  (`store/clientpayload.go` → `waVersion`), não no repo — então a correção é
  atualizar a lib: `go get go.mau.fi/whatsmeow@latest && go mod tidy`.
  Sinais: o processo fica **running** na SquareCloud, mas o bot não recebe
  nada (o `Connect()` retorna nil — o websocket abre — e o **handshake**
  falha depois). O `events.ConnectFailure` agora **avisa o dono** (uma vez
  por episode) e o `events.Connected` avisa a recuperação.

### Feito nesta sessão (2026-11-26, audio sticker + unsticker animado)
- **whatsmeow** `2026-11-16` → `2026-11-26` (`c2ce5c339ae0`): ganha unwrap de
  `audioStickerMessage` (`events.IsAudioSticker`) e type detection no send —
  sem isso, `media.DownloadFromEvent` não achava figurinha com som
- **`!ss` / `!stickersom`** (novo): vídeo/GIF → `ffmpeg.ExtractOpus` (OGG Opus,
  7s) + figurinha → `whatsapp.SendAudioSticker` monta `StickerMessage` com o
  `AudioMessage` no oneof `audio` dentro do envelope `AudioStickerMessage`.
  Registro em `app_commands.go`, aliases (`ss`, `stickercomsom`,
  `figurinhacomsom`, `audiosticker`), NLU (`commands.go`) e mensagens
- **`!unsticker` animado corrigido**: o ffmpeg 7.0.2 não decodifica webp
  animado (chunks ANIM/ANMF pulados → `Conversion failed!`). Novo caminho:
  `webpmux -get frame` → composição em Go (`domain/sticker/animated.go`,
  respeitando offset/blend/dispose) → PNG sequencial →
  `ffmpeg.ConvertPNGSequenceToMP4`. `ConvertWebPToMP4` (quebrado) removido
- Pacotes novos: `internal/infra/webpmux` (info + extract), `ffmpeg/audio.go`
  (`ExtractOpus`, `ErrNoAudioTrack`), `sticker/animated.go`, `sticker_audio.go`
- Testes: parser do `webpmux -info`, pipeline webp animado→mp4, composição
  validada por pixel (offset + blend), `ExtractOpus` (com/som, sem som) e
  `parseDurationSeconds` (progresso do output > Duration do input)
- `go build`, `go vet` e `go test -race ./...` limpos

### Ainda pendente
- **Plano de arquitetura em `docs/architecture/IMPLEMENTATION_PLAN.md`** — Etapas 2 a 8
  aprovadas e a executar: identidade do owner, ciclo de vida/reconexão, config,
  persistência/cache, taxonomia de erro + UX, concorrência, observabilidade/testes.
- `ia/search.go`: auditar se `shouldSearchWeb` e `keywords.go` coexistem no hot path
- Memória em grupos: separar resumo por usuário dentro do mesmo chat de grupo
- `config.example.yaml`: DSN com `?_foreign_keys=on` (sintaxe mattn) — o
  `modernc` ignora e o `container.Upgrade` do whatsmeow falha ("foreign keys are
  not enabled") → corrigir para `?_pragma=foreign_keys(1)` na Etapa 4
- `storage/` não é criado pelo código (`MkdirAll` faltando) — deploy limpo falha
  no `Ping`; corrigir na Etapa 5