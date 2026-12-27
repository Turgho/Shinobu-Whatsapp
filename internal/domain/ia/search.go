package ia

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/history"
	"go.uber.org/zap"
)

const maxRunesSearchClassifier = 400

// Cada pergunta é avaliada separadamente, inclusive em grupos.
func shouldSearchWeb(ctx context.Context, cfg *Config, prompt string) bool {
	lower := strings.ToLower(prompt)
	if hasWebSearchCue(lower) {
		return true
	}
	if cfg.TavilyKey == "" || trivialWithoutSearch(lower) {
		return false
	}
	return classifyNeedsWebSearch(ctx, cfg, prompt)
}

// trivialWithoutSearch retorna true para saudações, acenos, confirmações curtas
// que não fazem sentido buscar na internet. Evita chamada desnecessária à Groq.
func trivialWithoutSearch(lower string) bool {
	s := strings.TrimSpace(lower)
	if s == "" {
		return true
	}
	acks := []string{
		"oi", "olá", "ola", "eae", "eai", "hey", "hi", "hello",
		"kkk", "kkkk", "rsrs", "haha", "blz", "beleza", "vlw", "valeu",
		"obrigado", "obrigada", "obg", "brigado", "brigada",
		"sim", "não", "nao", "ok", "okay", "certo",
		"tá", "ta", "bom dia", "boa tarde", "boa noite",
	}
	if slices.Contains(acks, s) {
		return true
	}
	if !strings.Contains(s, "?") && utf8.RuneCountInString(s) <= 20 && len(strings.Fields(s)) <= 2 {
		return true
	}
	return false
}

// classifyNeedsWebSearch usa um modelo Groq rápido com temperature 0
// para classificar se o prompt precisa de dados atualizados da internet.
// Trunca o prompt para 400 runes para evitar gastar tokens desnecessariamente.
// Só é chamada quando hasWebSearchCue retornou false e a mensagem não é trivial.
func classifyNeedsWebSearch(ctx context.Context, cfg *Config, prompt string) bool {
	if cfg.GroqURL == "" || cfg.GroqKey == "" {
		return false
	}

	promptCut := truncateText(strings.TrimSpace(prompt), maxRunesSearchClassifier)

	req := IARequest{
		Model: modelFastClass,
		Messages: []history.IAMessage{
			{
				Role: "system",
				Content: "Responda só yes ou no. yes = precisa de dados atuais da internet (preço, notícia, clima, esporte, lançamento, fatos que mudam). " +
					"no = conversa geral, opinião, conhecimento estável.",
			},
			{Role: "user", Content: promptCut},
		},
		Stream:          false,
		Temperature:     0,
		MaxTokens:       10,
		ReasoningEffort: "low",
	}

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	resp, err := groqChatOnce(ctx, cfg.HTTPClient, cfg.GroqURL, cfg.GroqKey, req)
	if err != nil {
		if cfg.Log != nil {
			cfg.Log.Warn("Classificador de busca web falhou, assumindo false", zap.Error(err))
		}
		return false
	}
	answer := strings.ToLower(stripThinkTags(resp.Choices[0].Message.Content))
	return strings.HasPrefix(answer, "yes") || strings.HasPrefix(answer, "sim")
}
