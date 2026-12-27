package ia

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type searchTransport func(*http.Request) *http.Response

func (f searchTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r), nil
}

func searchResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
}

func TestSearchCues(t *testing.T) {
	for _, q := range []string{"o que é copacabana?", "hoje foi um dia difícil", "quanto tempo demora?", "eu valorizo isso"} {
		if hasWebSearchCue(q) {
			t.Errorf("busca forçada para %q", q)
		}
	}
	for _, q := range []string{"pesquise: go", "quanto custa um celular?", "notícias!", "cotação do dólar"} {
		if !hasWebSearchCue(q) {
			t.Errorf("gatilho ausente para %q", q)
		}
	}
	if q := NewsQuery("  preços de celulares "); q != "notícias de hoje sobre preços de celulares" ||
		tavilyTopicFromQuery(q) != "news" || tavilyDaysFromQuery(q) != 3 || isPriceQuery(q) {
		t.Errorf("notícia tratada como compra: %q", q)
	}
	if NewsQuery("") != "principais notícias do Brasil hoje" {
		t.Error("boletim nacional alterado")
	}
	if q := "preço do celular hoje"; tavilyTopicFromQuery(q) != "general" || tavilyDaysFromQuery(q) != 7 {
		t.Error("preço tratado como notícia")
	}
}

func TestSearchClassifier(t *testing.T) {
	calls := 0
	client := &http.Client{Timeout: time.Second, Transport: searchTransport(func(r *http.Request) *http.Response {
		calls++
		var req IARequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.MaxTokens != 10 || req.ReasoningEffort != "low" {
			t.Fatalf("parâmetros inesperados: %+v", req)
		}
		switch calls {
		case 1:
			return searchResponse(200, `{"choices":[{"message":{"content":"no"}}]}`)
		case 2:
			return searchResponse(200, `{"choices":[{"message":{"content":"<think>...</think>yes"}}]}`)
		default:
			return searchResponse(429, "{}")
		}
	})}
	cfg := &Config{GroqURL: "https://groq.test", GroqKey: "g", TavilyKey: "t", HTTPClient: client}
	for _, tc := range []struct {
		prompt string
		want   bool
	}{
		{"oi", false}, {"pesquise golang", true}, {"como funciona um motor?", false},
		{"quem lidera a liga?", true}, {"qual o próximo feriado?", false},
	} {
		if got := shouldSearchWeb(context.Background(), cfg, tc.prompt); got != tc.want {
			t.Errorf("%q: busca = %v", tc.prompt, got)
		}
	}
	if calls != 3 {
		t.Errorf("esperava 3 chamadas, recebeu %d", calls)
	}
}

func TestAskIAUsesOnlyRelevantResults(t *testing.T) {
	for _, tc := range []struct {
		results string
		want    bool
	}{
		{`[]`, false},
		{`[{"score":0.2,"content":"irrelevante","url":"https://a.test"}]`, false},
		{`[{"score":0.1},{"score":0.3,"content":"útil","url":"https://b.test"}]`, true},
	} {
		client := &http.Client{Timeout: time.Second, Transport: searchTransport(func(r *http.Request) *http.Response {
			if r.URL.String() == tavilyURL {
				return searchResponse(200, `{"answer":"resumo","results":`+tc.results+`}`)
			}
			var req IARequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			if tc.want {
				if req.Model != ModelElaborate || !strings.Contains(req.Messages[len(req.Messages)-1].Content, "[1]") {
					t.Error("fonte útil ausente")
				}
			} else if req.Model != ModelContinuous || !strings.Contains(req.Messages[1].Content, "não conseguiu verificar") {
				t.Error("faltou sinalizar pesquisa sem fontes")
			}
			return searchResponse(200, `{"choices":[{"message":{"content":"ok"}}]}`)
		})}
		cfg := &Config{GroqURL: "https://groq.test", GroqKey: "g", TavilyKey: "t", HTTPClient: client}
		answer, used, err := AskIA(context.Background(), cfg, "grupo", "pesquise go", false, "ana", nil)
		if err != nil || used != tc.want || !strings.HasPrefix(answer, "ok") || strings.Contains(answer, "https://b.test") != tc.want {
			t.Fatalf("resposta=%q busca=%v erro=%v", answer, used, err)
		}
	}
}
