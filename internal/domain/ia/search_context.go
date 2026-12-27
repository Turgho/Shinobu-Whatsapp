package ia

import (
	"context"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

type searchKey struct{ chat, sender string }
type recentSearch struct {
	query string
	at    time.Time
}
type searchHistory struct {
	mu   sync.Mutex
	last map[searchKey]recentSearch
}

const followUpTTL = 5 * time.Minute

// Guarda só a última pesquisa por pessoa e conversa, sem enviar o histórico à Tavily.
func (h *searchHistory) remember(key searchKey, query string, now time.Time) {
	if key.chat == "" || key.sender == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.last, key)
	if query == "" {
		return
	}
	if h.last == nil {
		h.last = make(map[searchKey]recentSearch)
	}
	for k, r := range h.last {
		if now.Sub(r.at) >= followUpTTL {
			delete(h.last, k)
		}
	}
	h.last[key] = recentSearch{truncateText(query, 300), now}
}

func (h *searchHistory) query(key searchKey, prompt string, now time.Time) (string, bool) {
	if _, msg, ok := strings.Cut(prompt, "\n\nNova mensagem do usuário:\n"); ok {
		prompt = strings.TrimSpace(msg)
	}
	prompt = strings.TrimLeft(prompt, ",:! ")
	words := strings.Fields(prompt)
	if len(words) < 2 || len(words) > 9 || !strings.EqualFold(words[0], "e") {
		return prompt, false
	}
	h.mu.Lock()
	last, ok := h.last[key]
	h.mu.Unlock()
	if !ok || now.Sub(last.at) >= followUpTTL {
		return prompt, false
	}
	if !strings.Contains(prompt, "?") && !containsCue(strings.ToLower(words[1]), []string{"o", "a", "os", "as", "do", "da", "dos", "das", "em", "no", "na"}) {
		return prompt, false
	}
	subject := strings.Trim(strings.Join(words[1:], " "), " ?!")
	if subject == "" || containsCue(strings.ToLower(subject), []string{"você", "voce", "vc", "obrigado", "obrigada", "se", "eu", "me", "nós", "isso"}) {
		return prompt, false
	}
	if hasWebSearchCue(strings.ToLower(subject)) {
		return prompt, false
	}
	if isPriceQuery(strings.ToLower(last.query)) {
		return "quanto custa " + subject + "?", true
	}
	return last.query + " " + prompt, true
}

// WebResults separa os links originais do texto entregue ao modelo.
type WebResults struct {
	Context string
	links   []string
}

func (r WebResults) Sources() string {
	if len(r.links) == 0 {
		return ""
	}
	return "\n\n🔎 Fontes consultadas\n" + strings.Join(r.links, "\n")
}

func (cfg *Config) Search(ctx context.Context, query string) (WebResults, error) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	result, err := searchWeb(ctx, cfg.HTTPClient, cfg.TavilyKey, query)
	if cfg.Log != nil {
		fields := []zap.Field{zap.Duration("duracao", time.Since(start)), zap.Int("links", len(result.links))}
		if err != nil {
			cfg.Log.Warn("Pesquisa indisponível", append(fields, zap.Error(err))...)
		} else {
			cfg.Log.Debug("Pesquisa concluída", fields...)
		}
	}
	return result, err
}
