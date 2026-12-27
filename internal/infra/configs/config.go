package configs

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Turgho/Shinobu-Whatsapp/internal/identity"
	"github.com/joho/godotenv"
	"github.com/spf13/viper"
	"go.uber.org/zap/zapcore"
)

type Config struct {
	Bot           BotConfig          `mapstructure:"bot"`
	Database      DatabaseConfig     `mapstructure:"database"`
	Log           LogConfig          `mapstructure:"log"`
	UsersJID      UsersJID           `mapstructure:"usersJID"`
	ApiURLs       ApiURLs            `mapstructure:"apiUrls"`
	ScheduledJobs []WeekdayJobConfig `mapstructure:"scheduledJobs"`
	Mikael        MikaelConfig       `mapstructure:"mikael"`

	Groq     GroqConfig
	Tavily   TavilyConfig
	IA       IAConfig
	Console  ConsoleConfig
	Music    MusicConfig
	Feriados FeriadosConfig

	// Owner é a identidade do dono — número e/ou JID. Substitui as duas
	// configurações antigas (usersJID.owner e owner.number), que seguem
	// sendo lidas para compatibilidade.
	Owner identity.Owner
}

type WeekdayJobConfig struct {
	Name         string   `mapstructure:"name"`
	Day          string   `mapstructure:"day"`
	Enabled      bool     `mapstructure:"enabled"`
	Hour         int      `mapstructure:"hour"`
	Minute       int      `mapstructure:"minute"`
	Message      string   `mapstructure:"message"`
	AudioPath    string   `mapstructure:"audioPath"`
	StickerName  string   `mapstructure:"stickerName"`
	TargetGroups []string `mapstructure:"targetGroups"`
}

type BotConfig struct {
	Name                   string   `mapstructure:"name"`
	Prefix                 string   `mapstructure:"prefix"`
	Environment            string   `mapstructure:"environment"`
	Timezone               string   `mapstructure:"timezone"`
	NLPGroupTrigger        bool     `mapstructure:"nlpGroupTrigger"`
	IntentEnabled          bool     `mapstructure:"intentEnabled"`
	NormalStickerChance    float64  `mapstructure:"normalStickerChance"`
	NormalStickerBlacklist []string `mapstructure:"normalStickerBlacklist"`
}

type DatabaseConfig struct {
	Driver string `mapstructure:"driver"`
	Dsn    string `mapstructure:"dsn"`
}

type LogConfig struct {
	Level string `mapstructure:"level"`
}

type UsersJID struct {
	Owner  string   `mapstructure:"owner"`
	Admins []string `mapstructure:"admins"`
}

type ApiURLs struct {
	Geocoding    string `mapstructure:"geocoding"`
	OpenMeteoGeo string `mapstructure:"openMeteoGeo"`
	Weather      string `mapstructure:"weather"`
	Cotacao      string `mapstructure:"cotacao"`
	Feriado      string `mapstructure:"feriado"`
}

// Load carrega a configuração (YAML + env) e valida os campos obrigatórios.
// Retorna erro quando algo essencial falta — o bot não sobe em configuração
// inválida (falha no boot, não no meio do uso).
func Load() (*Config, error) {
	env, err := godotenv.Read(".env")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("config: ler .env: %w", err)
	}

	// Instância própria: o viper global acumula paths e defaults entre
	// chamadas (e entre testes), o que torna o carregamento imprevisível.
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(".")

	v.SetDefault("bot.normalStickerChance", 0.2)
	v.SetDefault("bot.timezone", "America/Sao_Paulo")
	v.SetDefault("database.driver", "sqlite")
	v.SetDefault("log.level", "info")

	// Defaults do subsistema de mídia.
	v.SetDefault("music.localEnabled", true)
	v.SetDefault("music.tmpDir", os.TempDir())
	v.SetDefault("music.cacheDir", "storage/music-cache")
	v.SetDefault("music.maxFileMB", 25)
	v.SetDefault("music.maxDownloads", 1)
	v.SetDefault("music.timeoutSec", 240)

	// Caminhos padrão dos binários locais.
	v.SetDefault("music.ytdlpPath", "./bin/yt-dlp")
	v.SetDefault("music.ffmpegPath", "./bin/ffmpeg")
	v.SetDefault("music.denoPath", "./bin/deno")

	// Diretório do plugin PO Token (bgutil) — "" desativa a flag --plugin-dirs.
	v.SetDefault("music.pluginDirs", "./bin/yt-dlp-plugins")

	// Cookies do YouTube (anti bot-check "Sign in to confirm") — o flag só
	// entra se o arquivo existir; "" desativa.
	v.SetDefault("music.cookiesPath", "cookies.txt")

	// Ambiente do processo > .env > YAML > padrões. Nunca exporta chaves
	// do .env para os processos filhos do bot.
	for key, name := range map[string]string{
		"bot.prefix":              "COMMAND_PREFIX",
		"bot.environment":         "ENVIRONMENT",
		"log.level":               "LOG_LEVEL",
		"database.dsn":            "DB_DSN",
		"usersjid.owner":          "OWNER_JID",
		"music.serverUrl":         "MUSIC_SERVER_URL",
		"music.apiToken":          "API_AUTH_TOKEN",
		"music.localEnabled":      "MUSIC_LOCAL_ENABLED",
		"music.ytdlpPath":         "YTDLP_PATH",
		"music.ffmpegPath":        "FFMPEG_PATH",
		"music.denoPath":          "DENO_PATH",
		"music.pluginDirs":        "YTDLP_PLUGIN_DIRS",
		"music.cookiesPath":       "MUSIC_COOKIES_PATH",
		"music.proxy":             "YTDLP_PROXY",
		"music.tmpDir":            "MUSIC_TMP_DIR",
		"music.cacheDir":          "MUSIC_CACHE_DIR",
		"music.maxFileMB":         "MUSIC_MAX_FILE_MB",
		"music.maxDownloads":      "MUSIC_MAX_CONCURRENT",
		"music.timeoutSec":        "MUSIC_TIMEOUT_SEC",
		"owner.number":            "OWNER_NUMBER",
		"feriados.apiKey":         "FERIADOS_API_KEY",
		"groq.url":                "GROQ_URL",
		"groq.apiKey":             "GROQ_API_KEY",
		"tavily.apiKey":           "TAVILY_API_KEY",
		"ia.model":                "IA_MODEL",
		"console.url":             "CONSOLE_URL",
		"console.token":           "CONSOLE_TOKEN",
		"bot.timezone":            "BOT_TIMEZONE",
		"bot.nlpGroupTrigger":     "BOT_NLP_GROUP_TRIGGER",
		"bot.intentEnabled":       "BOT_INTENT_ENABLED",
		"bot.normalStickerChance": "BOT_NORMAL_STICKER_CHANCE",
	} {
		value := firstNonEmpty(os.Getenv(name), env[name])
		if name == "API_AUTH_TOKEN" {
			value = firstNonEmpty(os.Getenv(name), os.Getenv("MUSIC_API_TOKEN"), env[name], env["MUSIC_API_TOKEN"])
		}
		if value != "" {
			v.Set(key, value)
		}
	}

	if err := v.ReadInConfig(); err != nil {
		var missing viper.ConfigFileNotFoundError
		if !errors.As(err, &missing) {
			return nil, fmt.Errorf("config: ler config.yaml: %w", err)
		}
	}

	cfg := &Config{}
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("erro ao carregar config: %w", err)
	}

	// Aceita os caminhos legados quando a chave canônica está ausente.
	cfg.Groq.URL = firstNonEmpty(cfg.Groq.URL, v.GetString("apicalls.groq.url"))
	cfg.Groq.APIKey = firstNonEmpty(cfg.Groq.APIKey, v.GetString("apicalls.groq.apiKey"))
	cfg.Tavily.APIKey = firstNonEmpty(cfg.Tavily.APIKey, v.GetString("apicalls.tavily.apiKey"))
	cfg.Feriados.APIKey = firstNonEmpty(cfg.Feriados.APIKey, v.GetString("apicalls.feriados.apiKey"))
	// Identidade do dono: número vem de OWNER_NUMBER (path legado
	// "apicalls.owner.number"), JID vem de usersJID.owner (YAML ou
	// OWNER_JID). As duas formas são aceitas na comparação.
	cfg.Owner = identity.Owner{
		Number: firstNonEmpty(v.GetString("owner.number"), v.GetString("apicalls.owner.number")),
		JID:    v.GetString("usersjid.owner"),
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// firstNonEmpty devolve o primeiro valor não vazio.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// validate confere os campos essenciais da configuração. Falha no boot é
// melhor do que o bot subir "saudável" e falhar no primeiro comando.
func (c *Config) validate() error {
	if c.Bot.NormalStickerChance < 0 || c.Bot.NormalStickerChance > 1 {
		return fmt.Errorf("config: bot.normalStickerChance deve ficar entre 0 e 1")
	}
	if c.Music.LocalEnabled && (c.Music.MaxDownloads <= 0 || c.Music.MaxFileMB <= 0 || c.Music.TimeoutSec <= 0) {
		return fmt.Errorf("config: music.maxDownloads, maxFileMB e timeoutSec devem ser positivos")
	}
	var level zapcore.Level
	if err := level.UnmarshalText([]byte(c.Log.Level)); err != nil {
		return fmt.Errorf("config: log.level inválido: %w", err)
	}
	if strings.TrimSpace(c.Bot.Prefix) == "" {
		return fmt.Errorf("config: bot.prefix é obrigatório (ex.: !)")
	}
	if strings.TrimSpace(c.Database.Dsn) == "" {
		return fmt.Errorf("config: database.dsn é obrigatório")
	}
	if c.Bot.Timezone == "" {
		return fmt.Errorf("config: bot.timezone é obrigatório (ex.: America/Sao_Paulo)")
	}
	if c.Owner.Number == "" && c.Owner.JID == "" {
		return fmt.Errorf("config: owner é obrigatório (env OWNER_JID ou OWNER_NUMBER)")
	}
	if _, err := time.LoadLocation(c.Bot.Timezone); err != nil {
		return fmt.Errorf("config: bot.timezone inválido (%q): %w", c.Bot.Timezone, err)
	}
	return nil
}

// Configurações de serviços externos.
type GroqConfig struct {
	URL    string `mapstructure:"url"`
	APIKey string `mapstructure:"apiKey"`
}

type TavilyConfig struct {
	APIKey string `mapstructure:"apiKey"`
}

// ConsoleConfig liga o bot ao Shinobu Console (controle remoto dos
// comandos). Sem URL/token, a sincronização fica desligada.
type ConsoleConfig struct {
	URL   string `mapstructure:"url"`
	Token string `mapstructure:"token"`
}

// IAConfig ajusta o comportamento dos modelos de IA.
type IAConfig struct {
	// Model sobrescreve o modelo da conversa principal. Vazio = padrão do
	// pacote (openai/gpt-oss-20b). Útil para testar personalidade
	// (qwen/qwen3.8-27b) sem recompilar.
	Model string `mapstructure:"model"`
}

type MusicConfig struct {
	ServerURL string `mapstructure:"serverUrl"`
	APIToken  string `mapstructure:"apiToken"`

	// Processamento local do yt-dlp (SquareCloud, processo filho).
	LocalEnabled bool   `mapstructure:"localEnabled"`
	YtdlpPath    string `mapstructure:"ytdlpPath"`
	FfmpegPath   string `mapstructure:"ffmpegPath"`
	DenoPath     string `mapstructure:"denoPath"`
	PluginDirs   string `mapstructure:"pluginDirs"`
	CookiesPath  string `mapstructure:"cookiesPath"`
	Proxy        string `mapstructure:"proxy"`
	TmpDir       string `mapstructure:"tmpDir"`
	CacheDir     string `mapstructure:"cacheDir"`
	MaxFileMB    int    `mapstructure:"maxFileMB"`
	MaxDownloads int    `mapstructure:"maxDownloads"`
	TimeoutSec   int    `mapstructure:"timeoutSec"`
}

type FeriadosConfig struct {
	APIKey string `mapstructure:"apiKey"`
}

type MikaelConfig struct {
	LID    string   `mapstructure:"lid"`
	Groups []string `mapstructure:"groups"`
}
