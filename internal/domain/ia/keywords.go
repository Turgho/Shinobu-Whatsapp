package ia

import (
	"strings"
	"unicode"
)

// Palavras-chave para decidir busca web **sem** segunda chamada ao Groq (economia de tokens).
// Mantidas em um único lugar: também orientam o tópico "news" no Tavily quando aplicável.
var webSearchCueKeywords = []string{
	// Tempo / atualidade
	"essa semana", "esse mês", "esse ano",
	"atual", "atualmente", "recente", "recentemente", "últimas horas", "ultimas horas",

	// Notícias e eventos
	"notícia", "noticia", "notícias", "noticias", "novidade", "aconteceu", "acontecendo",
	"anunciou", "anunciaram", "confirmou", "cancelou", "adiou",

	// Preços e mercado
	"preço", "preco", "preços", "precos", "quanto custa", "cotação", "cotacao", "dólar", "dolar", "euro", "bitcoin",
	"criptomoeda", "bolsa", "inflação", "inflacao",

	// Clima
	"clima", "previsão do tempo", "chuva", "chove", "temperatura", "previsão", "previsao",

	// Esportes
	"placar", "resultado", "ganhou", "perdeu", "classificação", "classificacao",
	"campeonato", "copa", "jogo de hoje", "rodada",

	// Entretenimento / lançamentos
	"lançou", "lancou", "lançamento", "lancamento", "estreou", "estreia",
	"temporada", "episódio", "episodio", "album", "álbum", "música nova", "musica nova",

	// Busca explícita
	"pesquisa", "pesquisar", "pesquise", "busca", "buscar", "busque", "procura", "procure",
}

// newsTavilyKeywords é subconjunto orientado a fatos que envelhecem rápido (Tavily topic=news).
var newsTavilyKeywords = []string{
	"notícia", "noticia", "notícias", "noticias", "news", "aconteceu",
	"atualidade", "breaking",
}

// Compara palavras e expressões inteiras para evitar, por exemplo, "copa" em "Copacabana".
func containsCue(lower string, cues []string) bool {
	words := strings.FieldsFunc(lower, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	text := " " + strings.Join(words, " ") + " "
	for _, cue := range cues {
		if strings.Contains(text, " "+cue+" ") {
			return true
		}
	}
	return false
}

func hasWebSearchCue(lower string) bool {
	return containsCue(lower, webSearchCueKeywords)
}

func prefersNewsTavilyTopic(lower string) bool {
	return containsCue(lower, newsTavilyKeywords)
}
