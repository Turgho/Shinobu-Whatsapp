package ia

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	tavilyURL       = "https://api.tavily.com/search"
	maxContentChars = 400
	maxResults      = 6
)

type tavilyRequest struct {
	Query             string   `json:"query"`
	APIKey            string   `json:"api_key"`
	SearchDepth       string   `json:"search_depth"`
	Topic             string   `json:"topic"`
	MaxResults        int      `json:"max_results"`
	Days              int      `json:"days,omitempty"`
	IncludeAnswer     bool     `json:"include_answer"`
	IncludeRawContent bool     `json:"include_raw_content"`
	Country           string   `json:"country"`
	IncludeDomains    []string `json:"include_domains,omitempty"`
}

type tavilyResponse struct {
	Answer  string `json:"answer"`
	Results []struct {
		Title   string  `json:"title"`
		Content string  `json:"content"`
		URL     string  `json:"url"`
		Score   float64 `json:"score"`
	} `json:"results"`
}

func searchWeb(ctx context.Context, httpClient *http.Client, apiKey, query string) (WebResults, error) {
	if apiKey == "" {
		return WebResults{}, fmt.Errorf("TAVILY_API_KEY não configurada")
	}

	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	lowerQuery := strings.ToLower(query)

	req := tavilyRequest{
		Query:             enrichQueryBR(query, lowerQuery),
		APIKey:            apiKey,
		SearchDepth:       "advanced",
		Topic:             tavilyTopicFromQuery(query),
		MaxResults:        maxResults,
		Days:              tavilyDaysFromQuery(query),
		IncludeAnswer:     true,
		IncludeRawContent: true,
		Country:           "brazil",
	}

	if isPriceQuery(lowerQuery) {
		req.IncludeDomains = []string{
			"mercadolivre.com.br",
			"amazon.com.br",
			"buscape.com.br",
			"zoom.com.br",
			"kabum.com.br",
		}
	}

	body, err := json.Marshal(req)
	if err != nil {
		return WebResults{}, fmt.Errorf("tavily: marshal: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, tavilyURL, bytes.NewBuffer(body))
	if err != nil {
		return WebResults{}, fmt.Errorf("tavily: request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return WebResults{}, fmt.Errorf("tavily: http: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return WebResults{}, fmt.Errorf("tavily: status %d", resp.StatusCode)
	}

	var result tavilyResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return WebResults{}, fmt.Errorf("tavily: decode: %w", err)
	}

	return formatResults(result), nil
}

// Só considera a pesquisa útil quando há fontes acima do corte.
// Limita o resumo para reservar espaço às fontes no contexto da conversa.
func formatResults(result tavilyResponse) WebResults {
	var results WebResults
	var sb strings.Builder
	n := 0
	for _, r := range result.Results {
		content := strings.TrimSpace(r.Content)
		if r.Score < 0.3 || content == "" || strings.TrimSpace(r.URL) == "" {
			continue
		}
		link, err := url.Parse(r.URL)
		if err != nil || link.Hostname() == "" || link.User != nil || (link.Scheme != "http" && link.Scheme != "https") {
			continue
		}
		if n == 0 {
			if answer := strings.TrimSpace(result.Answer); answer != "" {
				fmt.Fprintf(&sb, "Resumo: %s\n\n", truncateText(answer, 280))
			}
			sb.WriteString("Fontes:\n")
		}
		if len(results.links) < 2 && len(r.URL) <= 300 && (len(results.links) == 0 || results.links[0] != r.URL) {
			results.links = append(results.links, r.URL)
		}
		n++
		fmt.Fprintf(&sb, "[%d] %s\n(%s)\n%s\n\n", n, truncateText(r.Title, 100), link.Hostname(), truncateText(content, maxContentChars))
	}
	results.Context = strings.TrimSpace(sb.String())
	return results
}
