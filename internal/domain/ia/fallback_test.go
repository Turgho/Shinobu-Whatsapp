package ia

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestQuickChatFallback(t *testing.T) {
	for _, tc := range []struct {
		first, second string
		status        int
	}{
		{ModelContinuous, ModelElaborate, 429}, {ModelElaborate, ModelContinuous, 429}, {ModelPersonality, ModelContinuous, 429}, {ModelContinuous, "", 401},
	} {
		calls := 0
		cfg := Config{GroqKey: "g", GroqURL: "https://groq.test"}
		cfg.HTTPClient = &http.Client{Timeout: time.Second, Transport: searchTransport(func(r *http.Request) *http.Response {
			calls++
			var req IARequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			if req.MaxTokens != 111 || req.ReasoningEffort != "low" {
				t.Fatalf("parâmetros: %+v", req)
			}
			if calls == 1 {
				if req.Model != tc.first {
					t.Fatal(req.Model)
				}
				return searchResponse(tc.status, "dado privado")
			}
			if calls > 2 || req.Model != tc.second || req.ReasoningFormat != "" {
				t.Fatalf("modelo alternativo: %+v", req)
			}
			return searchResponse(200, `{"choices":[{"message":{"content":"<think>privado</think>ok"}}]}`)
		})}
		answer, err := cfg.QuickChat(context.Background(), tc.first, nil, 0, 111)
		if tc.second == "" {
			if calls != 1 || err == nil || strings.Contains(err.Error(), "dado privado") {
				t.Fatalf("erro indevido: %v", err)
			}
		} else if err != nil || answer != "ok" || calls != 2 {
			t.Fatalf("resposta=%q erro=%v chamadas=%d", answer, err, calls)
		}
	}
}

func TestSearchContinuation(t *testing.T) {
	var h searchHistory
	now := time.Now()
	k := searchKey{"grupo", "ana"}
	h.remember(k, "quanto custa o iPhone?", now)
	query, ok := h.query(k, ", e o Samsung?", now)
	if !ok || query != "quanto custa o Samsung?" {
		t.Fatal(query)
	}
	for _, other := range []searchKey{{"grupo", "bia"}, {"outro", "ana"}} {
		if _, ok := h.query(other, "e o Samsung?", now); ok {
			t.Fatal("contexto compartilhado")
		}
	}
	for _, prompt := range []string{"e você?", "e o clima?", "me explique física"} {
		if _, ok := h.query(k, prompt, now); ok {
			t.Fatal(prompt)
		}
	}
	if _, ok := h.query(k, "e o Samsung?", now.Add(5*time.Minute)); ok {
		t.Fatal("contexto expirado")
	}
	h.remember(k, "", now)
	if _, ok := h.query(k, "e o Samsung?", now); ok {
		t.Fatal("mudança de assunto ignorada")
	}
}

func TestSources(t *testing.T) {
	var result tavilyResponse
	raw := `{"results":[{"url":"javascript:invalid","score":1,"content":"x"},{"url":"https://a.test","score":0.5,"content":"a"},{"url":"https://a.test","score":0.6,"content":"a"},{"url":"https://b.test","score":0.7,"content":"b"},{"url":"https://c.test","score":0.8,"content":"c"}]}`
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatal(err)
	}
	if got := formatResults(result).Sources(); got != "\n\n🔎 Fontes consultadas\nhttps://a.test\nhttps://b.test" {
		t.Fatal(got)
	}
}
