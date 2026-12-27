package app

import (
	"os"
	"os/exec"
	"time"

	"github.com/Turgho/Shinobu-Whatsapp/internal/commands"
	"github.com/Turgho/Shinobu-Whatsapp/internal/commands/public"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/cotacao"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/feriado"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/geocoding"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/history"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/ia"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/mikael"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/music"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/scheduler"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/sticker"
	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/weather"
	"github.com/Turgho/Shinobu-Whatsapp/internal/infra/configs"
	"go.uber.org/zap"
)

func registerPublicCommands(r *commands.Router, cfg *configs.Config, aiCfg *ia.Config, logger *zap.Logger, store *history.Store, sched *scheduler.Scheduler, dynStore *scheduler.DynamicStore, stickerStore *sticker.Store, mikaelStore *mikael.Store) {
	geoClient := geocoding.NewGeoCoding(cfg.ApiURLs.Geocoding, cfg.ApiURLs.OpenMeteoGeo, logger.Named("GEOCODING"))
	weatherClient := weather.NewWeatherClient(cfg.ApiURLs.Weather, logger.Named("WEATHER"))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "menu",
		Description: "Lista todos os comandos disponíveis",
		Type:        commands.CommandTypeUtility,
	}, public.MenuCommand(r, cfg.Owner, cfg.UsersJID.Admins))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "ping",
		Description: "Verifica se o bot está online",
		Type:        commands.CommandTypeUtility,
	}, public.PingCommand)

	r.RegisterCommand(commands.CommandMeta{
		Name:        "clima",
		Description: "Mostra o clima atual de uma cidade",
		Type:        commands.CommandTypeUtility,
		Args:        []commands.ArgMeta{{Name: "cidade", Required: true}},
	}, public.WeatherHandler(geoClient, weatherClient, logger))

	stickers := public.NewStickerHandlers(logger.Named("STICKER"))
	r.RegisterBatchCommand(commands.CommandMeta{
		Name:        "sticker",
		Description: "Gera uma figurinha com base em uma imagem ou vídeo (suporta albums)",
		Type:        commands.CommandTypeUtility,
	}, stickers.StickerCommand, stickers.StickerAlbumCommand)

	r.RegisterCommand(commands.CommandMeta{
		Name:        "stickersom",
		Description: "Figurinha com som: manda um vídeo com a legenda !ss",
		Type:        commands.CommandTypeMedia,
		Private:     false,
	}, stickers.AudioStickerCommand)

	// Service de mídia: executor local (yt-dlp) + cache + fallback túnel.
	execCfg := &music.YtdlpExecConfig{
		LocalEnabled: cfg.Music.LocalEnabled,
		YtdlpPath:    cfg.Music.YtdlpPath,
		FfmpegPath:   cfg.Music.FfmpegPath,
		DenoPath:     cfg.Music.DenoPath,
		PluginDirs:   cfg.Music.PluginDirs,
		CookiesPath:  cfg.Music.CookiesPath,
		Proxy:        cfg.Music.Proxy,
		TmpDir:       cfg.Music.TmpDir,
		CacheDir:     cfg.Music.CacheDir,
		MaxFileMB:    cfg.Music.MaxFileMB,
		MaxDownloads: cfg.Music.MaxDownloads,
		TimeoutSec:   cfg.Music.TimeoutSec,
	}
	var musicService *music.Service
	var musicExec *music.Executor
	if cfg.Music.LocalEnabled {
		if _, err := exec.LookPath(execCfg.YtdlpPath); err == nil {
			musicExec = music.NewExecutor(execCfg, logger.Named("YTDLP"))
		} else {
			logger.Warn("música: yt-dlp local ausente, usando fallback remoto",
				zap.String("path", execCfg.YtdlpPath), zap.Error(err))
		}
		// Plugin PO Token (bgutil): sem ele o YouTube responde 403 no !play.
		// O buildArgs tolera a ausência (não passa --plugin-dirs), mas o boot
		// avisa pra não descobrir só na hora do download.
		if execCfg.PluginDirs != "" {
			if _, err := os.Stat(execCfg.PluginDirs); err != nil {
				logger.Warn("música: plugin PO Token ausente — !play pode falhar com HTTP 403",
					zap.String("path", execCfg.PluginDirs), zap.Error(err))
			}
		}
		// Cookies do YouTube: sem eles o IP de data center cai no bot check
		// "Sign in to confirm" — o PO token não cobre esse estágio.
		if execCfg.CookiesPath != "" {
			if _, err := os.Stat(execCfg.CookiesPath); err != nil {
				logger.Warn("música: cookies.txt ausente — !play pode cair em bot check do YouTube",
					zap.String("path", execCfg.CookiesPath), zap.Error(err))
			}
		}
	}
	musicService = music.NewService(musicExec,
		music.NewCache(execCfg.CacheDir, logger.Named("MUSIC_CACHE")),
		cfg.Music.ServerURL, cfg.Music.APIToken)

	r.RegisterCommand(commands.CommandMeta{
		Name: "play",
		// Reserva tempo para a conversão Opus e o envio após o download.
		Timeout:     max(180*time.Second, execCfg.LocalTimeout()+time.Minute),
		Description: "Busca por uma música via nome ou URL",
		Type:        commands.CommandTypeDownload,
		Args:        []commands.ArgMeta{{Name: "nome da música ou URL", Required: true}},
	}, public.PlayCommand(musicService, logger))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "mambo",
		Description: "M A M B O 🏇",
		Type:        commands.CommandTypeFun,
	}, public.FixedBundledAudioCommand("assets/audios/mambo.ogg", "", stickerStore))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "dio",
		Description: "Talvez o tempo pare...",
		Type:        commands.CommandTypeFun,
	}, public.FixedBundledAudioCommand("assets/audios/zawarudo.ogg", "zawarudo", stickerStore))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "cafe",
		Description: "Não importa a hora!",
		Type:        commands.CommandTypeFun,
	}, public.FixedBundledAudioCommand("assets/audios/hora_cafe.ogg", "hora_cafe", stickerStore))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "shinobu",
		Description: "converse com shinobu",
		Type:        commands.CommandTypeAI,
		Args:        []commands.ArgMeta{{Name: "escreva algo", Required: false}},
	}, public.ShinobuCommand(store, cfg, aiCfg, stickerStore))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "aniversário",
		Description: "Gerencia aniversário de grupos",
		Type:        commands.CommandTypeGroup,
	}, public.BirthdayCommand(cfg.Owner, cfg.UsersJID.Admins))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "efeito",
		Description: "Aplica efeitos em um áudio. Use !efeito para ver os disponíveis.",
		Type:        commands.CommandTypeMedia,
		Args: []commands.ArgMeta{
			{Name: "efeito", Required: false},
			{Name: "intensidade", Required: false},
		},
	}, public.AudioEffectsCommand(logger.Named("EFEITO")))

	cotacaoClient := cotacao.NewCotacaoClient(cfg.ApiURLs.Cotacao, logger.Named("COTACAO"))

	feriadoClient := feriado.NewFeriadosClient(cfg.ApiURLs.Feriado, cfg.Feriados.APIKey, logger.Named("FERIADO"))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "cotacao",
		Description: "Cotação do dólar e euro em reais",
		Type:        commands.CommandTypeUtility,
		Private:     false,
	}, public.CotacaoHandler(cotacaoClient))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "feriado",
		Description: "Próximos feriados nacionais ou estaduais (!feriado SP)",
		Type:        commands.CommandTypeUtility,
		Private:     false,
	}, public.FeriadoHandler(feriadoClient))

	loc, errLoc := time.LoadLocation(cfg.Bot.Timezone)
	if errLoc != nil {
		logger.Warn("timezone inválida, usando Local", zap.String("timezone", cfg.Bot.Timezone), zap.Error(errLoc))
		loc = time.Local
	}

	r.RegisterCommand(commands.CommandMeta{
		Name:        "noticia",
		Description: "Notícias do dia ou de um tema específico",
		Type:        commands.CommandTypeUtility,
		Private:     false,
	}, public.NoticiaHandler(aiCfg, loc))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "receita",
		Description: "Busca uma receita",
		Type:        commands.CommandTypeUtility,
		Args:        []commands.ArgMeta{{Name: "prato", Required: true}},
		Private:     false,
	}, public.ReceitaHandler(aiCfg))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "piada",
		Description: "Conta uma piada",
		Type:        commands.CommandTypeFun,
		Private:     false,
	}, public.PiadaHandler(aiCfg))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "fato",
		Description: "Compartilha um fato curioso",
		Type:        commands.CommandTypeFun,
		Private:     false,
	}, public.FatoHandler(aiCfg))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "filme",
		Description: "Recomenda um filme",
		Type:        commands.CommandTypeFun,
		Args:        []commands.ArgMeta{{Name: "gênero", Required: false}},
		Private:     false,
	}, public.FilmeHandler(aiCfg))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "contagem",
		Description: "Conta os dias para uma data",
		Type:        commands.CommandTypeUtility,
		Args: []commands.ArgMeta{
			{Name: "evento", Required: true},
			{Name: "data", Required: true},
		},
		Private: false,
	}, public.ContagemHandler(loc))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "unsticker",
		Description: "Converte figurinha de volta em imagem",
		Type:        commands.CommandTypeMedia,
		Private:     false,
	}, stickers.UnstickerCommand)

	r.RegisterCommand(commands.CommandMeta{
		Name:        "traduz",
		Description: "Traduz texto para português",
		Type:        commands.CommandTypeUtility,
		Args:        []commands.ArgMeta{{Name: "texto", Required: false}},
		Private:     false,
	}, public.TraduzHandler(aiCfg))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "agenda",
		Description: "Agenda um lembrete. Ex: agenda 2026-06-28T09:00 tomar remédio",
		Type:        commands.CommandTypeUtility,
		Args: []commands.ArgMeta{
			{Name: "DD/MM", Required: true},
			{Name: "mensagem", Required: true},
		},
	}, public.AgendaHandler(sched, dynStore, logger, loc))

	r.RegisterCommand(commands.CommandMeta{
		Name:        "mikael",
		Description: "Conta quantas vezes o Mikael escreveu 'pix' no grupo",
		Type:        commands.CommandTypeFun,
	}, public.MikaelHandler(mikaelStore, cfg.Owner, logger))
}
