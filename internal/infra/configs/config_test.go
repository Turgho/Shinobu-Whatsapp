package configs

import (
	"os"
	"path/filepath"
	"testing"
)

// writeConfig grava um config.yaml temporário e posiciona o processo nele.
func writeConfig(t *testing.T, content string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}

const minimalConfig = `
bot:
  name: Shinobu
  prefix: "!"
  timezone: "America/Sao_Paulo"
database:
  driver: sqlite3
  dsn: "file:storage/storage.db?_pragma=foreign_keys(1)"
usersJID:
  owner: "5511999999999@lid"
`

func TestLoadConfigMinima(t *testing.T) {
	writeConfig(t, minimalConfig)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("config mínima deveria carregar: %v", err)
	}
	if cfg.Bot.Prefix != "!" {
		t.Errorf("prefixo errado: %q", cfg.Bot.Prefix)
	}
	if cfg.Owner.JID != "5511999999999@lid" {
		t.Errorf("owner (JID) não carregou: %q", cfg.Owner.JID)
	}
}

// Sem owner o bot não sobe: falha no boot, não no primeiro comando.
func TestLoadConfigSemOwner(t *testing.T) {
	writeConfig(t, `
bot:
  prefix: "!"
  timezone: "America/Sao_Paulo"
database:
  dsn: "file:storage/storage.db"
`)

	if _, err := Load(); err == nil {
		t.Fatal("config sem owner deveria falhar")
	}
}

func TestLoadConfigSemPrefix(t *testing.T) {
	writeConfig(t, `
bot:
  timezone: "America/Sao_Paulo"
database:
  dsn: "file:storage/storage.db"
usersJID:
  owner: "5511999999999@lid"
`)

	if _, err := Load(); err == nil {
		t.Fatal("config sem prefixo deveria falhar")
	}
}

// O path canônico (YAML) e o legado (env) precisam funcionar.
func TestLoadConfigOwnerPorEnv(t *testing.T) {
	writeConfig(t, `
bot:
  prefix: "!"
  timezone: "America/Sao_Paulo"
database:
  dsn: "file:storage/storage.db"
`)

	t.Setenv("OWNER_NUMBER", "5511999999999")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("owner por env deveria carregar: %v", err)
	}
	if cfg.Owner.Number != "5511999999999" {
		t.Errorf("owner (número) não carregou: %q", cfg.Owner.Number)
	}
}

// O path legado "apicalls.groq.apiKey" continua valendo (compatibilidade).
func TestLoadConfigGroqPorPathLegado(t *testing.T) {
	writeConfig(t, minimalConfig)

	t.Setenv("GROQ_API_KEY", "gsk-legado")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("config mínima deveria carregar: %v", err)
	}
	if cfg.Groq.APIKey != "gsk-legado" {
		t.Errorf("Groq por env não carregou: %q", cfg.Groq.APIKey)
	}
}

// A chance de sticker configurada em 0 precisa ser respeitada (desligar).
func TestLoadConfigStickerChanceZero(t *testing.T) {
	writeConfig(t, `
bot:
  prefix: "!"
  timezone: "America/Sao_Paulo"
  normalStickerChance: 0
database:
  dsn: "file:storage/storage.db"
usersJID:
  owner: "5511999999999@lid"
`)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("config mínima deveria carregar: %v", err)
	}
	if cfg.Bot.NormalStickerChance != 0 {
		t.Errorf("chance de sticker deveria ficar 0, veio %v", cfg.Bot.NormalStickerChance)
	}
}

// Sem a chave, a chance assume o default (0.2).
func TestLoadConfigStickerChanceDefault(t *testing.T) {
	writeConfig(t, minimalConfig)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("config mínima deveria carregar: %v", err)
	}
	if cfg.Bot.NormalStickerChance != 0.2 {
		t.Errorf("default da chance de sticker deveria ser 0.2, veio %v", cfg.Bot.NormalStickerChance)
	}
}

// O bloco music precisa ser lido da instância de viper local (v). Num refactor
// anterior estas chaves eram lidas do viper global, que nunca via o YAML nem
// os defaults — LocalEnabled ficava sempre false e o !play caía no túnel
// legado do notebook.
func TestLoadConfigMusicDoYAML(t *testing.T) {
	writeConfig(t, minimalConfig+`
music:
  localEnabled: false
  maxFileMB: 30
  maxDownloads: 2
  timeoutSec: 120
`)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("config com bloco music deveria carregar: %v", err)
	}
	if cfg.Music.LocalEnabled {
		t.Error("localEnabled: false no YAML deveria ser respeitado")
	}
	if cfg.Music.MaxFileMB != 30 || cfg.Music.MaxDownloads != 2 || cfg.Music.TimeoutSec != 120 {
		t.Errorf("valores do YAML não leram: %+v", cfg.Music)
	}
}

// Sem a chave no YAML, localEnabled assume true (processamento local é o padrão).
func TestLoadConfigMusicLocalEnabledDefault(t *testing.T) {
	writeConfig(t, minimalConfig)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("config mínima deveria carregar: %v", err)
	}
	if !cfg.Music.LocalEnabled {
		t.Error("default de localEnabled deveria ser true")
	}
	if cfg.Music.MaxFileMB == 0 || cfg.Music.MaxDownloads == 0 || cfg.Music.TimeoutSec == 0 {
		t.Errorf("defaults de música deveriam ser > 0: %+v", cfg.Music)
	}
	if cfg.Music.CookiesPath != "cookies.txt" {
		t.Errorf("default de cookiesPath deveria ser cookies.txt, veio %q", cfg.Music.CookiesPath)
	}
}

// A env var MUSIC_LOCAL_ENABLED continua sobrepondo o YAML.
func TestLoadConfigMusicLocalEnabledPorEnv(t *testing.T) {
	writeConfig(t, minimalConfig)

	t.Setenv("MUSIC_LOCAL_ENABLED", "false")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("config mínima deveria carregar: %v", err)
	}
	if cfg.Music.LocalEnabled {
		t.Error("MUSIC_LOCAL_ENABLED=false deveria desligar o processamento local")
	}
}

func TestLoadPrecedence(t *testing.T) {
	writeConfig(t, minimalConfig+"\nlog:\n  level: warn\nia:\n  model: arquivo\n")
	t.Setenv("API_AUTH_TOKEN", "")
	t.Setenv("MUSIC_API_TOKEN", "externo")
	t.Setenv("IA_MODEL", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("BOT_INTENT_ENABLED", "true")
	if err := os.WriteFile(".env", []byte("API_AUTH_TOKEN=interno\nIA_MODEL=dotenv\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.IA.Model != "dotenv" || cfg.Log.Level != "warn" || cfg.Music.APIToken != "externo" || !cfg.Bot.IntentEnabled {
		t.Fatal("precedência incorreta")
	}
	if os.Getenv("IA_MODEL") != "" {
		t.Fatal("o .env alterou o ambiente global")
	}
}

func TestLoadInvalidConfig(t *testing.T) {
	for _, invalid := range []string{"bot: [", "log:\n  level: nope", "music:\n  maxDownloads: -1"} {
		t.Run(invalid, func(t *testing.T) {
			writeConfig(t, minimalConfig+"\n"+invalid+"\n")
			t.Setenv("COMMAND_PREFIX", "!")
			t.Setenv("DB_DSN", "file:test")
			t.Setenv("OWNER_NUMBER", "123")
			if _, err := Load(); err == nil {
				t.Fatal("configuração inválida aceita")
			}
		})
	}
}

func TestLoadEnvOnly(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("COMMAND_PREFIX", "!")
	t.Setenv("DB_DSN", "file:test")
	t.Setenv("OWNER_NUMBER", "123")
	t.Setenv("BOT_NORMAL_STICKER_CHANCE", "0")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.Driver != "sqlite" || cfg.Bot.NormalStickerChance != 0 || cfg.Log.Level != "info" {
		t.Fatal("padrões incorretos")
	}
}
