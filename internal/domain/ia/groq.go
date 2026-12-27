package ia

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Turgho/Shinobu-Whatsapp/internal/domain/history"
	"go.uber.org/zap"
)

// RateLimitError indica que a API Groq retornou HTTP 429 (rate limited).
type RateLimitError struct {
	Model string
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("Groq: cota excedida para %s", e.Model)
}

// isReasoningModel retorna true para modelos que geram bloco <think>
// antes da resposta (Qwen3, GPT-OSS, etc.).
func isReasoningModel(model string) bool {
	return strings.Contains(model, "qwen") || strings.Contains(model, "gpt-oss")
}

// callGroq prepara o request IARequest e chama groqChatOnce, retornando só o texto.
func callGroq(ctx context.Context, httpClient *http.Client, groqURL, groqKey, model string, messages []history.IAMessage, temperature float64, maxTokens int) (string, error) {
	req := IARequest{
		Model:       model,
		Messages:    messages,
		Stream:      false,
		Temperature: temperature,
		MaxTokens:   maxTokens,
	}
	if isReasoningModel(model) {
		// Minimiza os tokens gastos "pensando" (maximiza o que sobra
		// para a resposta).
		req.ReasoningEffort = "low"
		if strings.Contains(model, "qwen") {
			// qwen devolve o raciocínio no mesmo campo da resposta
			// quando o formato não é "hidden" — ele contaria como token
			// e poluiria a mensagem enviada ao usuário.
			req.ReasoningFormat = "hidden"
		}
	}

	resp, err := groqChatOnce(ctx, httpClient, groqURL, groqKey, req)
	if err != nil {
		return "", err
	}
	return stripThinkTags(resp.Choices[0].Message.Content), nil
}

// QuickChat tenta um único modelo alternativo em caso de cota esgotada.
// Classificação, fatos e resumos não consomem a cota de reserva.
func (cfg *Config) QuickChat(ctx context.Context, model string, messages []history.IAMessage, temperature float64, maxTokens int) (string, error) {
	start := time.Now()
	ask := func() (string, error) {
		return callGroq(ctx, cfg.HTTPClient, cfg.GroqURL, cfg.GroqKey, model, messages, temperature, maxTokens)
	}
	answer, err := ask()
	var limited *RateLimitError
	if errors.As(err, &limited) && ctx.Err() == nil {
		model = ModelContinuous
		if limited.Model == model {
			model = ModelElaborate
		}
		if cfg.Log != nil {
			cfg.Log.Warn("Cota da Groq esgotada", zap.String("modelo", limited.Model), zap.String("alternativo", model))
		}
		answer, err = ask()
	}
	if err == nil && answer == "" {
		err = fmt.Errorf("groq: resposta vazia")
	}
	if cfg.Log != nil {
		fields := []zap.Field{zap.String("modelo", model), zap.Duration("duracao", time.Since(start))}
		if err != nil {
			cfg.Log.Warn("Falha na resposta da IA", append(fields, zap.Error(err))...)
		} else {
			cfg.Log.Debug("Resposta da IA concluída", fields...)
		}
	}
	return answer, err
}

// groqChatOnce executa uma chamada sem expor o corpo de erro da API nos logs.
func groqChatOnce(ctx context.Context, httpClient *http.Client, groqURL, groqKey string, req IARequest) (IAResponse, error) {
	var zero IAResponse
	if groqURL == "" {
		return zero, fmt.Errorf("GROQ_URL não definido")
	}
	if groqKey == "" {
		return zero, fmt.Errorf("GROQ_API_KEY não definido")
	}

	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}

	body, err := json.Marshal(req)
	if err != nil {
		return zero, fmt.Errorf("groq: serializar request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, groqURL, bytes.NewBuffer(body))
	if err != nil {
		return zero, fmt.Errorf("groq: criar request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+groqKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return zero, fmt.Errorf("groq: http: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusTooManyRequests {
			return zero, &RateLimitError{Model: req.Model}
		}
		return zero, fmt.Errorf("groq: status %d", resp.StatusCode)
	}

	var iaResp IAResponse
	if err := json.NewDecoder(resp.Body).Decode(&iaResp); err != nil {
		return zero, fmt.Errorf("groq: decodificar: %w", err)
	}
	if len(iaResp.Choices) == 0 {
		return zero, fmt.Errorf("groq: resposta sem choices")
	}
	return iaResp, nil
}
