package crawler

import (
	"crawler/internal/domain"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
	"github.com/gocolly/colly/v2"
)

// ElTiempoCrawler implementa el crawler para El Tiempo
type ElTiempoCrawler struct {
	maxArticles int
	visited     map[string]bool
	visitedMu   sync.Mutex
}

// NewElTiempoCrawler crea una nueva instancia del crawler de El Tiempo
func NewElTiempoCrawler(maxArticles int) *ElTiempoCrawler {
	return &ElTiempoCrawler{
		maxArticles: maxArticles,
		visited:     make(map[string]bool),
	}
}

func (c *ElTiempoCrawler) SourceName() string {
	return "El Tiempo"
}

func (c *ElTiempoCrawler) AllowedDomains() []string {
	return []string{"www.eltiempo.com", "eltiempo.com"}
}

func (c *ElTiempoCrawler) BuildSearchURL(keyword string) string {
	return "https://www.eltiempo.com/buscar?q=" + strings.ReplaceAll(keyword, " ", "+")
}

func (c *ElTiempoCrawler) SetupCallbacks(
	collyCollector *colly.Collector,
	articlesChan chan<- *domain.Article,
	keyword string,
	logger Logger,
) {
	articleCount := 0
	var countMu sync.Mutex

	// Callback para capturar enlaces de artículos desde la página de búsqueda
	collyCollector.OnHTML("h3.c-article__title a, a.page-link", func(e *colly.HTMLElement) {
		url := e.Attr("href")

		if strings.HasPrefix(url, "/") {
			url = "https://www.eltiempo.com" + url
		}

		c.visitedMu.Lock()
		if c.visited[url] {
			c.visitedMu.Unlock()
			return
		}
		c.visited[url] = true
		c.visitedMu.Unlock()

		logger.Debug("Encontrado artículo", "url", url)
		e.Request.Visit(url)
	})

	// Callback para extraer el contenido del artículo
	collyCollector.OnHTML("article", func(e *colly.HTMLElement) {
		countMu.Lock()
		if articleCount >= c.maxArticles {
			countMu.Unlock()
			return
		}
		countMu.Unlock()

		// Extraer título
		titleSelectors := []string{
			"h1.c-article_title",
			"h1.titulo",
			"h1",
		}

		title := ""
		for _, sel := range titleSelectors {
			title = strings.TrimSpace(e.DOM.Find(sel).First().Text())
			if title != "" {
				break
			}
		}

		// Extraer fecha
		dateSelectors := []string{
			"time",
			".c-article__fecha",
			"span.published-at",
			".fecha-publicacion",
		}

		date := ""
		for _, sel := range dateSelectors {
			date = strings.TrimSpace(e.DOM.Find(sel).First().Text())
			if date != "" {
				break
			}
		}

		// Extraer texto
		var text strings.Builder
		bodySelectors := []string{
			"section.u-estructura__cuerpo",
			"div.c-cuerpo",
		}

		for _, sel := range bodySelectors {
			e.DOM.Find(sel).Each(func(_ int, s *goquery.Selection) {
				paragraph := strings.TrimSpace(s.Text())
				if paragraph != "" {
					text.WriteString(paragraph + "\n")
				}
			})
			if text.Len() > 0 {
				break
			}
		}

		// Validar que el artículo tenga contenido mínimo
		if title == "" || text.Len() == 0 {
			return
		}

		// Crear artículo del dominio
		article := &domain.Article{
			Title:  title,
			Text:   text.String(),
			Date:   date,
			URL:    e.Request.URL.String(),
			Source: c.SourceName(),
		}
		article.SetHash()

		countMu.Lock()
		articleCount++
		countMu.Unlock()

		logger.Info("Artículo extraído", "title", title, "url", article.URL)
		articlesChan <- article
	})

	// Log de requests
	collyCollector.OnRequest(func(r *colly.Request) {
		logger.Debug("Visitando", "url", r.URL.String())
	})

	collyCollector.OnError(func(r *colly.Response, err error) {
		logger.Error("Error en request", err, "url", r.Request.URL.String())
	})
}
