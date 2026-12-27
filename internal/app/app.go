// Package app orquestra a inicialização de todas as dependências do bot:
// config, logger, banco, stores, scheduler e router de comandos.
package app

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os/exec"
	"time"

	"github.com/Turgho/Shinobu-Whatsapp/internal/bot"
	"github.com/Turgho/Shinobu-Whatsapp/internal/commands"
	"github.com/Turgho/Shinobu-Whatsapp/internal/console"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/birthday"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/history"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/ia"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/ignore"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/mikael"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/scheduler"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/sticker"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/weekday"
	"github.com/Turgho/Shinobu-Whatsapp/internal/infra/configs"
	"github.com/Turgho/Shinobu-Whatsapp/internal/infra/database"
	"github.com/Turgho/Shinobu-Whatsapp/internal/infra/uptime"
	"github.com/Turgho/Shinobu-Whatsapp/internal/infra/version"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func Run() error {
	uptime.Start()

	// A config vem primeiro: a checagem de dependências depende dela
	// (os binários de música só são exigidos no modo local).
	cfg, err := configs.Load()
	if err != nil {
		return fmt.Errorf("configuração inválida: %w", err)
	}

	if err := checkDeps(cfg); err != nil {
		return fmt.Errorf("dependências ausentes: %w", err)
	}

	logger, err := buildLogger(cfg)
	if err != nil {
		return fmt.Errorf("erro ao inicializar logger: %w", err)
	}
	defer logger.Sync()

	// Contexto raiz: cancelado no encerramento (scheduler, cleanup e hooks
	// param junto). Antes era context.Background() e nada era cancelado.
	ctx, cancel := context.WithCancel(context.Background())
	// Garante o cancelamento em qualquer caminho de saída (o encerramento
	// orderly também cancela explicitamente, lá embaixo).
	defer cancel()

	db, err := connectDatabase(cfg, logger)
	if err != nil {
		return err
	}
	defer db.Close()

	store, err := history.NewStore("storage/message_history.db", logger.Named("HISTORY"))
	if err != nil {
		logger.Error("erro ao abrir history", zap.Error(err))
		return fmt.Errorf("erro ao abrir history: %w", err)
	}
	defer store.Close()

	store.StartCleanup(ctx, 24*time.Hour)
	// Poda as memórias por usuário (user_memory) — sem isso a tabela cresce
	// sem limite, porque o cleanup de mensagens não a toca.
	store.UserMemory.StartMemoryCleanup(ctx, 30*24*time.Hour)

	mikaelStore, err := mikael.NewStore(store, store.DB(), cfg.Mikael.Groups, cfg.Mikael.LID, logger.Named("MIKAEL"))
	if err != nil {
		return fmt.Errorf("erro ao abrir store do mikael: %w", err)
	}

	client, err := bot.NewClient(ctx, db, logger.Named("CLIENT"))
	if err != nil {
		return fmt.Errorf("erro ao criar client WhatsApp: %w", err)
	}

	ignoreStore := ignore.NewStore()
	stickerStore := sticker.NewStore()
	r := buildRouter(ctx, cfg, client.WAClient, logger, store, ignoreStore)
	r.AddMessageHook(mikaelStore.SaveMessageHook())

	// Uma única config de IA para o router e para os comandos — mesmo
	// HTTP client (pool reaproveitado) e mesmo logger (falhas de resumo
	// e fatos ficavam invisíveis quando o Log vinia vazio).
	aiCfg := &ia.Config{
		GroqURL:    cfg.Groq.URL,
		GroqKey:    cfg.Groq.APIKey,
		TavilyKey:  cfg.Tavily.APIKey,
		HTTPClient: &http.Client{Timeout: 30 * time.Second},
		Log:        logger.Named("AI"),
		// Modelo da conversa principal (vazio = padrão do pacote).
		Model: cfg.IA.Model,
	}
	r.SetAIConfig(aiCfg)
	logger.Info("Inicializando Shinobu", zap.String("versao", version.Version), zap.String("modelo", aiCfg.ConversationModel()), zap.Bool("pesquisa", aiCfg.TavilyKey != ""), zap.Bool("musica_local", cfg.Music.LocalEnabled))

	r.StartRateLimitCleanup(ctx)

	// Inicializa scheduler e store de jobs dinâmicos
	dynLogger := logger.Named("DYNAMIC")
	dynStore := scheduler.NewDynamicStore("storage/dynamic_jobs.json", dynLogger)
	sched := scheduler.NewScheduler(logger.Named("SCHEDULER"))

	registerPublicCommands(r, cfg, aiCfg, logger, store, sched, dynStore, stickerStore, mikaelStore)
	registerAdminCommands(r, cfg, store, logger, ignoreStore, stickerStore, client.WAClient, sched)
	registerAliases(r)

	// Carrega jobs dinâmicos persistidos, ignorando expirados
	now := time.Now()
	for _, data := range dynStore.LoadAll() {
		runAt, err := time.Parse(time.RFC3339, data.RunAt)
		if err != nil || runAt.Before(now) {
			dynLogger.Info("Job expirado ou inválido, removendo",
				zap.String("id", data.ID),
				zap.String("run_at", data.RunAt),
				zap.Error(err),
			)
			dynStore.Delete(data.ID)
			continue
		}

		job := scheduler.NewDynamicJob(data.ID, runAt, data.ChatJID, data.Message, data.MentionAll, client.WAClient, dynLogger)
		sched.Register(job)
		dynLogger.Info("Job dinâmico restaurado",
			zap.String("id", data.ID),
			zap.Time("run_at", runAt),
		)
	}

	loc, errLoc := time.LoadLocation(cfg.Bot.Timezone)
	if errLoc != nil {
		logger.Warn("timezone inválida, usando Local", zap.String("timezone", cfg.Bot.Timezone), zap.Error(errLoc))
		loc = time.Local
	}

	birthdayJob := birthday.NewBirthdayJob(client.WAClient, logger.Named("BIRTHDAY"), loc)
	sched.Register(birthdayJob)

	for _, j := range cfg.ScheduledJobs {
		if job := weekday.NewFromConfig(client.WAClient, logger.Named(j.Name), weekday.Config{
			Name:         j.Name,
			Day:          j.Day,
			Enabled:      j.Enabled,
			Hour:         j.Hour,
			Minute:       j.Minute,
			Message:      j.Message,
			AudioPath:    j.AudioPath,
			StickerName:  j.StickerName,
			TargetGroups: j.TargetGroups,
			Location:     loc,
		}, stickerStore); job != nil {
			sched.Register(job)
		}
	}

	sched.Start(ctx)

	// Sincronização com o Shinobu Console (controle remoto dos comandos).
	// Sem CONSOLE_URL/CONSOLE_TOKEN, o bot funciona só com o estado local.
	consoleClient := console.NewClient(cfg.Console.URL, cfg.Console.Token, logger)
	console.NewSyncer(consoleClient, r, func() bool {
		return client.WAClient.IsConnected() && client.WAClient.IsLoggedIn()
	}, logger).Start(ctx)

	// !shutdown encerra o bot de forma limpa: cancela o contexto raiz, o
	// que faz o Listen() voltar e os defer rodarem (logger.Sync, db.Close).
	r.SetShutdownHook(cancel)

	// O handler é registrado ANTES do connect: entre o Connect e o
	// registro, as mensagens que chegassem seriam descartadas.
	handler := bot.NewHandler(client.WAClient, r, logger.Named("HANDLER"))
	if ownerJID := ownerJIDFromConfig(cfg); ownerJID != nil {
		handler.SetOwnerJID(ownerJID)
	}
	client.RegisterHandlers(handler.EventHandler)

	if err := client.Connect(ctx); err != nil {
		return fmt.Errorf("erro ao conectar no WhatsApp: %w", err)
	}

	// Encerramento em ordem: cancela o contexto → para o scheduler →
	// desconecta o WhatsApp → fecha os bancos (defers registered above).
	defer func() {
		cancel()
		sched.Stop()
		client.WAClient.Disconnect()
		logger.Info("Encerramento concluído")
	}()

	client.Listen(ctx)
	return nil
}

// ownerJIDFromConfig monta o JID do dono a partir da config (para avisar
// quando a sessão cai). nil quando não há JID configurado.
func ownerJIDFromConfig(cfg *configs.Config) *types.JID {
	if cfg.Owner.JID == "" {
		return nil
	}
	jid, err := types.ParseJID(cfg.Owner.JID)
	if err != nil {
		return nil
	}
	return &jid
}

func buildLogger(cfg *configs.Config) (*zap.Logger, error) {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		loc = time.UTC
	}

	logCfg := zap.NewDevelopmentConfig()
	logCfg.DisableStacktrace = true
	logCfg.EncoderConfig.TimeKey = "time"
	logCfg.EncoderConfig.EncodeTime = func(t time.Time, enc zapcore.PrimitiveArrayEncoder) {
		enc.AppendString(t.In(loc).Format("2006-01-02 15:04:05"))
	}

	if cfg.Log.Level != "" {
		lvl := zap.NewAtomicLevel()
		if err := lvl.UnmarshalText([]byte(cfg.Log.Level)); err == nil {
			logCfg.Level = lvl
		}
	}

	logger, err := logCfg.Build()
	if err != nil {
		return nil, err
	}

	// Sampling: em debug o bot gera log demais (cada comando, cada
	// registro do router) e o volume no contêiner é real. As primeiras
	// 100 linhas de cada segundo passam; o resto é agregado.
	return logger.WithOptions(zap.WrapCore(func(core zapcore.Core) zapcore.Core {
		return zapcore.NewSamplerWithOptions(core, time.Second, 100, 100)
	})), nil
}

func connectDatabase(cfg *configs.Config, logger *zap.Logger) (*sql.DB, error) {
	conn := database.NewDatabase(cfg.Database.Driver, cfg.Database.Dsn, logger.Named("DATABASE"))
	db, err := conn.Connect()
	if err != nil {
		return nil, fmt.Errorf("erro ao conectar no banco: %w", err)
	}
	return db, nil
}

func buildRouter(ctx context.Context, cfg *configs.Config, waClient *whatsmeow.Client, logger *zap.Logger, store *history.Store, ignoreStore *ignore.Store) *commands.Router {
	r := commands.NewRouter(cfg.Bot.Prefix, waClient, logger.Named("ROUTER"), store, ignoreStore)

	r.Use(commands.IgnoreSelfMiddleware)
	r.Use(commands.IgnoreOldMessagesMiddleware)
	r.Use(commands.CommandNotFoundMiddleware(r))
	r.Use(commands.PrivateCommandsMiddleware(r, cfg.Owner, cfg.UsersJID.Admins))
	// JID do próprio bot: sem isso o NLU não reconhece menção por @jid
	// nem trata "reply só com o JID" como menção simples.
	if id := waClient.Store.ID; id != nil {
		r.SetBotJID(id.ToNonAD().String())
	}

	// Estado de habilitação dos comandos (JSON em assets/info) — permite
	// tirar um comando de circulação sem derrubar o bot.
	commandState := commands.NewCommandState()
	r.SetCommandState(commandState)

	r.SetRootContext(ctx)
	r.SetNLPGroupTrigger(cfg.Bot.NLPGroupTrigger)
	r.SetIntentEnabled(cfg.Bot.IntentEnabled)

	return r
}

func checkDeps(cfg *configs.Config) error {
	// As ferramentas de figurinha são empacotadas com o bot. O yt-dlp
	// pode usar outros caminhos, definidos na seção music.
	paths := []string{"./bin/ffmpeg", "./bin/webpmux"}
	if cfg.Music.LocalEnabled {
		paths = append(paths, cfg.Music.YtdlpPath)
		if cfg.Music.FfmpegPath != "./bin/ffmpeg" {
			paths = append(paths, cfg.Music.FfmpegPath)
		}
		deno := cfg.Music.DenoPath
		if deno == "" {
			deno = "deno"
		}
		paths = append(paths, deno)
	}
	for _, path := range paths {
		if _, err := exec.LookPath(path); err != nil {
			return fmt.Errorf("dependência %q indisponível: %w", path, err)
		}
	}
	return nil
}
