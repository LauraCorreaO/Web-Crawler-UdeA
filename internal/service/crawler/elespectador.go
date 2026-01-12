package crawler

import (
	"context"
	"crawler/internal/domain"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
	"github.com/gocolly/colly/v2"
)

// ElEspectadorCrawler implementa el crawler para El Espectador
type ElEspectadorCrawler struct {
	maxArticles  int
	visited      map[string]bool
	visitedMu    sync.Mutex
	articleCount int
	countMu      sync.Mutex
}

// NewElEspectadorCrawler crea una nueva instancia del crawler de El Espectador
func NewElEspectadorCrawler(maxArticles int) *ElEspectadorCrawler {
	return &ElEspectadorCrawler{
		maxArticles:  maxArticles,
		visited:      make(map[string]bool),
		articleCount: 0,
	}
}

func (c *ElEspectadorCrawler) SourceName() string {
	return "El Espectador"
}

func (c *ElEspectadorCrawler) AllowedDomains() []string {
	return []string{"www.elespectador.com", "elespectador.com"}
}

func (c *ElEspectadorCrawler) BuildSearchURL(keyword string) string {
	return "https://www.elespectador.com/buscador/" + strings.ReplaceAll(keyword, " ", "%20")
}

func (c *ElEspectadorCrawler) SetupCallbacks(
	ctx context.Context,
	collyCollector *colly.Collector,
	articlesChan chan<- *domain.Article,
	keyword string,
	logger Logger,
) {
	// Obtener filtro desde contexto
	var mustContainWords []string
	if v := ctx.Value(MustContainContextKey); v != nil {
		mustContainWords = ParseMustContainValue(v)
	}

	// Secciones válidas para noticias
	validSections := []string{
		"/colombia/", "/mundo/", "/economia/", "/salud/",
		"/medio-ambiente/", "/opinion/", "/bogota/",
		"/nacional/", "/internacional/", "/tecnologia/", "/deportes/",
	}

	// Función helper para validar si una URL es una noticia válida
	isValidNewsURL := func(urlStr string) bool {
		// Evitar home y tags
		if urlStr == "https://www.elespectador.com/" || strings.Contains(urlStr, "/tags/") {
			return false
		}

		// Validar por secciones
		for _, sec := range validSections {
			if strings.Contains(urlStr, sec) {
				return true
			}
		}
		return false
	}

	// Función helper para verificar si ya fue visitado
	markAsVisited := func(urlStr string) bool {
		c.visitedMu.Lock()
		defer c.visitedMu.Unlock()

		if c.visited[urlStr] {
			return false
		}
		c.visited[urlStr] = true
		return true
	}

	// Callback 1: Contenedores específicos de resultados de búsqueda
	collyCollector.OnHTML("section.results a, div.search-results a, div.result a, div.list a, ul.search-results a, .search-list a, .search-results-list a, .buscador a, .searchCard a, .card a", func(e *colly.HTMLElement) {
		href := e.Attr("href")
		if href == "" || strings.HasPrefix(href, "#") {
			return
		}

		abs := e.Request.AbsoluteURL(href)
		if abs == "" {
			return
		}

		if !isValidNewsURL(abs) {
			logger.Debug("URL ignorada (tag/home o no sección válida)", "url", abs)
			return
		}

		if !markAsVisited(abs) {
			return
		}

		logger.Debug("Visitando artículo desde buscador", "url", abs)
		e.Request.Visit(abs)
	})

	// Callback 2: Extraer enlaces desde scripts de Fusion (renderizado JS)
	collyCollector.OnHTML("script", func(e *colly.HTMLElement) {
		c.countMu.Lock()
		shouldStop := c.articleCount >= c.maxArticles
		c.countMu.Unlock()

		if shouldStop {
			return
		}

		text := e.Text
		if !strings.Contains(text, "Fusion.contentCache") {
			return
		}

		// Buscar todas las ocurrencias de "canonical_url":"/ruta/..."
		re := regexp.MustCompile(`"canonical_url"\s*:\s*"([^"]+)"`)
		matches := re.FindAllStringSubmatch(text, -1)

		for _, m := range matches {
			c.countMu.Lock()
			shouldStop = c.articleCount >= c.maxArticles
			c.countMu.Unlock()

			if shouldStop {
				break
			}

			if len(m) < 2 {
				continue
			}

			path := m[1]
			abs := e.Request.AbsoluteURL(path)
			if abs == "" {
				continue
			}

			if !isValidNewsURL(abs) {
				continue
			}

			if !markAsVisited(abs) {
				continue
			}

			logger.Debug("Visitando desde script Fusion", "url", abs)
			e.Request.Visit(abs)
		}
	})

	// Callback 3: Capturar enlaces desde la página de búsqueda
	collyCollector.OnHTML("a", func(e *colly.HTMLElement) {
		c.countMu.Lock()
		shouldStop := c.articleCount >= c.maxArticles
		c.countMu.Unlock()

		if shouldStop {
			return
		}

		// Solo procesar enlaces cuando estamos en la página de buscador
		if !strings.Contains(e.Request.URL.String(), "/buscador") {
			return
		}

		href := e.Attr("href")
		if href == "" || strings.HasPrefix(href, "#") {
			return
		}

		// Evitar recursos y enlaces no deseados
		lower := strings.ToLower(href)
		if strings.HasPrefix(lower, "mailto:") ||
			strings.HasPrefix(lower, "javascript:") ||
			strings.Contains(lower, "buscador") ||
			strings.Contains(lower, "amp") {
			return
		}

		// Evitar archivos
		if strings.HasSuffix(lower, ".jpg") ||
			strings.HasSuffix(lower, ".png") ||
			strings.HasSuffix(lower, ".pdf") {
			return
		}

		abs := e.Request.AbsoluteURL(href)
		if abs == "" {
			return
		}

		// Asegurar que sea del dominio correcto
		if !strings.Contains(abs, "elespectador.com") {
			return
		}

		if !isValidNewsURL(abs) {
			return
		}

		if !markAsVisited(abs) {
			return
		}

		logger.Debug("Visitando artículo", "url", abs)
		e.Request.Visit(abs)
	})

	// Callback 4: Extraer datos del artículo
	collyCollector.OnHTML("body", func(e *colly.HTMLElement) {
		c.countMu.Lock()
		shouldStop := c.articleCount >= c.maxArticles
		c.countMu.Unlock()

		if shouldStop {
			return
		}

		// Extraer título
		title := strings.TrimSpace(e.DOM.Find("h1").First().Text())
		if title == "" {
			return
		}

		// Extraer fecha
		dateSelectors := []string{
			"time[datetime]",
			"span.Date",
		}

		date := ""
		for _, sel := range dateSelectors {
			node := e.DOM.Find(sel).First()
			if dt, ok := node.Attr("datetime"); ok && dt != "" {
				date = dt
				break
			}
			if t := strings.TrimSpace(node.Text()); t != "" {
				date = t
				break
			}
		}

		// Extraer cuerpo de texto con múltiples selectores
		var text strings.Builder
		bodySelectors := []string{
			".Article-Body p",
			".article__body p",
			".content__body p",
			".contenido p",
			"article p",
			"div[itemprop='articleBody'] p",
		}

		for _, sel := range bodySelectors {
			e.DOM.Find(sel).Each(func(_ int, s *goquery.Selection) {
				t := strings.TrimSpace(s.Text())
				if t != "" {
					text.WriteString(t + "\n")
				}
			})
			if text.Len() > 0 {
				break
			}
		}

		if text.Len() == 0 {
			return
		}

		// Validar relevancia por keyword
		fullText := strings.ToLower(title + " " + text.String())
		keywordWords := strings.Fields(strings.ToLower(keyword))

		relevant := false
		for _, w := range keywordWords {
			if strings.Contains(fullText, w) {
				relevant = true
				break
			}
		}

		if !relevant {
			logger.Debug("Artículo descartado (no relevante)", "title", title)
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

		// Validar mustContain antes de enviar
		if len(mustContainWords) > 0 {
			lowerText := strings.ToLower(article.Text)
			lowerTitle := strings.ToLower(article.Title)
			// Remover puntos para búsquedas más flexibles
			normalizedText := strings.ReplaceAll(lowerText, ".", "")
			normalizedTitle := strings.ReplaceAll(lowerTitle, ".", "")
			fullText := normalizedTitle + " " + normalizedText

			// Lógica OR: al menos una palabra debe estar presente
			containsAny := false
			for _, word := range mustContainWords {
				if strings.Contains(fullText, word) {
					containsAny = true
					break
				}
			}

			if !containsAny {
				logger.Info("Artículo descartado (no contiene ninguna palabra del filtro)",
					"mustContain", mustContainWords, "url", article.URL)
				return
			}
		}

		c.countMu.Lock()
		c.articleCount++
		currentCount := c.articleCount
		c.countMu.Unlock()

		logger.Info("Artículo extraído",
			"title", title,
			"url", article.URL,
			"count", fmt.Sprintf("%d/%d", currentCount, c.maxArticles))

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
