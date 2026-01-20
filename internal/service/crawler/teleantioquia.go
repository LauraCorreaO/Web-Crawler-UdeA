package crawler

import (
	"context"
	"crawler/internal/domain"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
	"github.com/gocolly/colly/v2"
)

// TeleantioquiaCrawler implementa el crawler para Teleantioquia
type TeleantioquiaCrawler struct {
	maxArticles int
	maxPages    int

	visited   map[string]bool
	visitedMu sync.Mutex
}

// TeleantioquiaCrawler crea una nueva instancia del crawler de Teleantioquia
func NewTeleantioquiaCrawler(maxArticles int, maxPages int) *TeleantioquiaCrawler {
	return &TeleantioquiaCrawler{
		maxArticles: maxArticles,
		maxPages:    maxPages,
		visited:     make(map[string]bool),
	}
}

func (c *TeleantioquiaCrawler) reset() {
	c.visitedMu.Lock()
	defer c.visitedMu.Unlock()
	c.visited = make(map[string]bool)
}

func (c *TeleantioquiaCrawler) SourceName() string {
	return "Teleantioquia"
}

func (c *TeleantioquiaCrawler) AllowedDomains() []string {
	// return []string{"www.teleantioquia.com", "teleantioquia.com"}
	return []string{"teleantioquia.com", "teleantioquia.co"}
}

func (c *TeleantioquiaCrawler) BuildSearchURL(keyword string) string {
	// return "https://www.teleantioquia.co/buscar?q=" + strings.ReplaceAll(keyword, " ", "+")
	return "https://www.teleantioquia.co/noticias"
}

// GetArticleURLsWithRod obtiene las URLs de artículos usando Rod (navegador real)
func (c *TeleantioquiaCrawler) GetArticleURLsWithRod(keyword string, logger Logger) ([]string, error) {
	var allArticleURLs []string

	c.reset()

	// Configurar el navegador sin leakless para evitar bloqueos de antivirus
	path, _ := launcher.LookPath()
	u := launcher.New().
		Bin(path).
		Headless(true).
		Leakless(false).
		NoSandbox(true).
		Set("disable-blink-features", "AutomationControlled").
		MustLaunch()
	browser := rod.New().ControlURL(u).MustConnect()
	defer browser.MustClose()

	searchURL := c.BuildSearchURL(keyword)
	logger.Info("Iniciando navegador Rod para paginación", "url", searchURL)

	// Crear página
	page := browser.MustPage(searchURL)
	defer page.MustClose()

	// Esperar a que cargue la página
	page.MustWaitLoad()
	time.Sleep(2 * time.Second) // Esperar a que se renderice JavaScript

	for pageNum := 1; pageNum <= c.maxPages; pageNum++ {
		logger.Info("Procesando página con Rod", "número", pageNum)

		// Esperar a que aparezcan los artículos
		page.MustWaitLoad()
		time.Sleep(1 * time.Second)

		// Obtener el HTML renderizado
		html := page.MustHTML()

		// Parsear con goquery
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
		if err != nil {
			logger.Error("Error parseando HTML", err)
			continue
		}

		// Extraer URLs de artículos
		articlesFound := 0
		doc.Find("article.article-result a").Each(func(i int, s *goquery.Selection) {
			href, exists := s.Attr("href")
			if !exists {
				return
			}

			// Convertir a URL absoluta si es necesario
			if strings.HasPrefix(href, "/") {
				href = "https://www.teleantioquia.co" + href
			}

			c.visitedMu.Lock()
			if !c.visited[href] {
				c.visited[href] = true
				allArticleURLs = append(allArticleURLs, href)
				articlesFound++
			}
			c.visitedMu.Unlock()
		})

		logger.Info("Artículos encontrados en página", "página", pageNum, "artículos", articlesFound)

		// Si no hay artículos, detener
		if articlesFound == 0 || len(allArticleURLs) >= c.maxArticles {
			break
		}

		// Intentar hacer clic en "Siguiente" (solo si no es la última página que queremos)
		if pageNum < c.maxPages {
			next, err := page.Timeout(5 * time.Second).
				Element("button.pagination__next:not(.disabled)")
			if err != nil || next == nil {
				break
			}

			next.MustScrollIntoView()
			time.Sleep(500 * time.Millisecond)
			_ = next.Click(proto.InputMouseButtonLeft, 1)
			time.Sleep(3 * time.Second)
		}
	}

	logger.Info("Recolección de URLs completada con Rod", "total_urls", len(allArticleURLs))
	return allArticleURLs, nil
}

func (c *TeleantioquiaCrawler) SetupCallbacks(
	ctx context.Context,
	collyCollector *colly.Collector,
	articlesChan chan<- *domain.Article,
	keyword string,
	logger Logger,
) {
	articleCount := 0
	var countMu sync.Mutex

	// Obtener filtro desde contexto
	var mustContainWords []string
	if v := ctx.Value(MustContainContextKey); v != nil {
		mustContainWords = ParseMustContainValue(v)
	}

	// FASE 1: Usar Rod para obtener todas las URLs de artículos
	logger.Info("Iniciando recolección de URLs con Rod")
	articleURLs, err := c.GetArticleURLsWithRod(keyword, logger)
	if err != nil {
		logger.Error("Error obteniendo URLs con Rod", err)
		return
	}

	// Limitar al máximo de artículos
	if len(articleURLs) > c.maxArticles {
		articleURLs = articleURLs[:c.maxArticles]
	}

	logger.Info("URLs de artículos obtenidas con Rod", "total", len(articleURLs))

	// FASE 2: Usar Colly para extraer el contenido de cada artículo
	collyCollector.OnHTML("body", func(e *colly.HTMLElement) {
		countMu.Lock()
		if articleCount >= c.maxArticles {
			countMu.Unlock()
			return
		}
		countMu.Unlock()

		// Extraer título
		titleSelectors := []string{
			"h1.title-note",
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
			"span.note-published",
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
			"div.information-note p",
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
				logger.Info("❌ Artículo descartado (no contiene ninguna palabra del filtro)",
					"mustContain", mustContainWords, "url", article.URL)
				return
			}
		}

		select {
		case articlesChan <- article:
			countMu.Lock()
			articleCount++
			countMu.Unlock()

			logger.Info("✅ Artículo extraído", "url", article.URL)
		case <-time.After(5 * time.Second):
			logger.Error("Timeout enviando artículo al canal", nil, "url", article.URL)
		}
	})

	// Log de requests
	collyCollector.OnRequest(func(r *colly.Request) {
		logger.Debug("Visitando artículo con Colly", "url", r.URL.String())
	})

	collyCollector.OnError(func(r *colly.Response, err error) {
		logger.Error("Error en request de Colly", err, "url", r.Request.URL.String())
	})

	// Visitar todas las URLs recolectadas con Rod usando Colly
	logger.Info("Iniciando extracción de contenido con Colly", "artículos", len(articleURLs))
	for _, url := range articleURLs {
		if err := collyCollector.Visit(url); err != nil {
			logger.Error("Error visitando artículo con Colly", err, "url", url)
		}
	}
}
