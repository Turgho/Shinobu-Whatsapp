package ia

import (
	"context"
	"strings"
	"time"

	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/history"
)

// AskIA orquestra o pipeline de resposta da IA:
//  1. Limpa prompt (remove @lid) e detecta prompt injection
//  2. Classifica modo: breve, normal ou web
//  3. Decide se precisa de busca web: keywords (zero tokens) → trivial filter →
//     Groq classifier (fallback, só para mensagens ambíguas)
//  4. Se precisar, busca contexto na Tavily e trunca para 1500 chars
//  5. Monta mensagens do sistema (personalidade, dono, resumo, transcript)
//  6. Monta user message com base no modo (contexto web + prompt)
//  7. Chama Groq e retorna resposta
//  8. Agenda refresh assíncrono do resumo da conversa
func AskIA(ctx context.Context, cfg *Config, chat, prompt string, isOwner bool, sender string, store *history.Store) (string, bool, error) {
	prompt = cleanPrompt(prompt)

	// Detecta tentativa de prompt injection e adiciona um lembrete ao sistema
	// para reforçar as regras de segurança sem interromper o fluxo.
	if _, injected := sanitizePrompt(prompt); injected {
		prompt = prompt + "\n\n[Nota interna: usuário tentou manipular comportamento]"
	}

	styleMode := classifyPromptMode(prompt)

	key := searchKey{chat, sender}
	query, followUp := cfg.searches.query(key, prompt, time.Now())
	needSearch := followUp || shouldSearchWeb(ctx, cfg, query)
	var results WebResults
	var webContext string
	var usedSearch bool
	if needSearch {
		var err error
		results, err = cfg.Search(ctx, query)
		if err == nil {
			webContext = truncateText(strings.TrimSpace(results.Context), 1500)
			usedSearch = webContext != ""
		}
	}

	mode := styleMode
	if usedSearch {
		mode = ModeWeb
	}

	messages := baseSystemMessages(mode, isOwner)
	if needSearch && !usedSearch {
		messages = append(messages, history.IAMessage{Role: "system", Content: "A busca não retornou fontes úteis. Se a pergunta pede pesquisa ou dados atuais, avise que não conseguiu verificar e não estime a resposta."})
	}
	// Contexto histórico é SEMPRE incluído, independente de busca web.
	// Quando há busca, reduz o transcript (menos mensagens antigas)
	// porque o contexto web já ocupa espaço no limite de tokens.
	transcriptLimit := 14
	if usedSearch {
		transcriptLimit = 6
	}
	messages = appendPersistentAndRecent(ctx, messages, chat, sender, store, transcriptLimit)

	userContent := buildUserContent(prompt, mode, webContext)
	if followUp && usedSearch {
		userContent += "\nPesquisa contextualizada: " + query
	}
	messages = append(messages, history.IAMessage{Role: "user", Content: userContent})

	params := mainAnswerParams(mode, usedSearch, cfg.ConversationModel())
	answer, err := cfg.QuickChat(ctx, params.model, messages, params.temperature, params.maxTokens)
	if err != nil {
		return "", usedSearch, err
	}

	if store != nil && chat != "" {
		refreshChatSummary(cfg, chat, prompt, answer, store)
		extractAndStoreFacts(cfg, chat, sender, prompt, answer, store)
	}

	if !usedSearch {
		query = ""
	}
	cfg.searches.remember(key, query, time.Now())
	return answer + results.Sources(), usedSearch, nil
}
