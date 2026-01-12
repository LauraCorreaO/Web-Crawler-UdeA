package crawler

import (
	"context"
	"crawler/internal/domain"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/gocolly/colly/v2"
)

// ElColombianoCrawler implementa el crawler para El Colombiano
type ElColombianoCrawler struct {
	maxArticles int

	visited   map[string]bool
	visitedMu sync.Mutex

	extractedCount int
	articleCount   int
	countMu        sync.Mutex

	paginationDone chan struct{}
}

// NewElColombianoCrawler crea una nueva instancia del crawler de El Colombiano
func NewElColombianoCrawler(maxArticles int) *ElColombianoCrawler {
	return &ElColombianoCrawler{
		maxArticles:    maxArticles,
		visited:        make(map[string]bool),
		articleCount:   0,
		extractedCount: 0,
		paginationDone: make(chan struct{}),
	}
}

func (c *ElColombianoCrawler) SourceName() string {
	return "El Colombiano"
}

func (c *ElColombianoCrawler) AllowedDomains() []string {
	return []string{"www.elcolombiano.com", "elcolombiano.com"}
}

func (c *ElColombianoCrawler) BuildSearchURL(keyword string) string {
	encodedQuery := url.QueryEscape(keyword)
	dateStart := "19800101"
	dateEnd := "20300101"

	return fmt.Sprintf(
		"https://www.elcolombiano.com/busquedas/-/search/%s/false/false/%s/%s/date/true/true/0/0/meta/0/0/0/1",
		encodedQuery,
		dateStart,
		dateEnd,
	)
}

// ShouldVisitInitialURL implementa WebsiteCrawlerWithPagination
// Retorna false porque este crawler maneja su propia paginación internamente
func (c *ElColombianoCrawler) ShouldVisitInitialURL() bool {
	return false
}

// WaitForCompletion espera a que la paginación termine
func (c *ElColombianoCrawler) WaitForCompletion() {
	<-c.paginationDone
}

func (c *ElColombianoCrawler) SetupCallbacks(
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

	// =========================
	// BÚSQUEDA
	// =========================
	collyCollector.OnHTML("div.text__container__noticia__metadato", func(e *colly.HTMLElement) {
		select {
		case <-ctx.Done():
			return
		default:
		}

		c.countMu.Lock()
		if c.extractedCount >= c.maxArticles {
			c.countMu.Unlock()
			return
		}
		c.countMu.Unlock()

		link := e.DOM.Find("a").First()
		href, ok := link.Attr("href")
		if !ok {
			return
		}

		if strings.HasPrefix(href, "/") {
			href = "https://www.elcolombiano.com" + href
		}

		// Fecha desde búsqueda
		rawDate := strings.TrimSpace(
			e.DOM.Find("span.hora-noticia-busqueda").Text(),
		)

		// Evitar duplicados
		c.visitedMu.Lock()
		if c.visited[href] {
			c.visitedMu.Unlock()
			return
		}
		c.visited[href] = true
		c.visitedMu.Unlock()

		logger.Debug("Visitando artículo", "url", href, "date", rawDate)

		reqCtx := colly.NewContext()
		reqCtx.Put("searchDate", rawDate)

		err := collyCollector.Request(
			"GET",
			href,
			nil,
			reqCtx,
			nil,
		)
		if err != nil {
			logger.Error("Error visitando artículo", err, "url", href)
		}
	})

	// =========================
	// ARTÍCULO
	// =========================
	collyCollector.OnHTML("body", func(e *colly.HTMLElement) {
		select {
		case <-ctx.Done():
			return
		default:
		}

		c.countMu.Lock()
		if c.extractedCount >= c.maxArticles {
			c.countMu.Unlock()
			return
		}
		c.countMu.Unlock()

		// Título
		title := strings.TrimSpace(e.DOM.Find("h1").First().Text())
		if title == "" {
			return
		}

		date := e.Request.Ctx.Get("searchDate")

		// Texto
		var text strings.Builder
		e.DOM.Find("div.paragraph p").Each(func(_ int, s *goquery.Selection) {
			t := strings.TrimSpace(s.Text())
			if t != "" {
				text.WriteString(t + "\n")
			}
		})

		if text.Len() == 0 {
			return
		}

		// Validar relevancia por keyword
		fullText := strings.ToLower(title + " " + text.String())
		relevant := false
		for _, w := range strings.Fields(strings.ToLower(keyword)) {
			if strings.Contains(fullText, w) {
				relevant = true
				break
			}
		}

		if !relevant {
			logger.Debug("Artículo descartado (no relevante)", "title", title)
			return
		}

		article := &domain.Article{
			Title:  title,
			Text:   text.String(),
			URL:    e.Request.URL.String(),
			Date:   date,
			Source: c.SourceName(),
		}
		article.SetHash()

		// Filtro mustContain
		if len(mustContainWords) > 0 {
			normalized := strings.ReplaceAll(
				strings.ToLower(article.Title+" "+article.Text),
				".",
				"",
			)
			ok := false
			for _, w := range mustContainWords {
				if strings.Contains(normalized, w) {
					ok = true
					break
				}
			}
			if !ok {
				return
			}
		}

		// Incrementar extractedCount ANTES de enviar
		c.countMu.Lock()
		if c.extractedCount >= c.maxArticles {
			c.countMu.Unlock()
			return
		}
		c.extractedCount++
		currentExtracted := c.extractedCount
		c.countMu.Unlock()

		select {
		case <-ctx.Done():
			return
		case articlesChan <- article:
			c.countMu.Lock()
			c.articleCount++
			currentSaved := c.articleCount
			c.countMu.Unlock()

			logger.Info(
				"Artículo extraído",
				"title", title,
				"url", article.URL,
				"count", fmt.Sprintf("%d/%d (extraídos: %d)", currentSaved, c.maxArticles, currentExtracted),
			)
		}
	})

	// =========================
	// LOGS Y ERRORES
	// =========================
	collyCollector.OnRequest(func(r *colly.Request) {
		logger.Debug("Visitando", "url", r.URL.String())
	})

	collyCollector.OnError(func(r *colly.Response, err error) {
		if !strings.Contains(err.Error(), "already visited") {
			logger.Error("Error en request", err, "url", r.Request.URL.String())
		}
	})

	// =========================
	// PAGINACIÓN CON WAIT
	// =========================
	go func() {
		defer close(c.paginationDone)

		encodedQuery := url.QueryEscape(keyword)
		dateStart := "19800101"
		dateEnd := "20300101"

		// Pequeño delay inicial para asegurar que los callbacks estén listos
		time.Sleep(100 * time.Millisecond)

		for pageNum := 1; pageNum <= 270; pageNum++ {
			select {
			case <-ctx.Done():
				logger.Info("Crawling cancelado", "source", c.SourceName())
				return
			default:
			}

			// Verificar si ya tenemos suficientes artículos extraídos
			c.countMu.Lock()
			extracted := c.extractedCount
			c.countMu.Unlock()

			if extracted >= c.maxArticles {
				logger.Info(
					"Límite alcanzado, deteniendo paginación",
					"page", pageNum,
					"extracted", extracted,
				)
				return
			}

			searchURL := fmt.Sprintf(
				"https://www.elcolombiano.com/busquedas/-/search/%s/false/false/%s/%s/date/true/true/0/0/meta/0/0/0/%d",
				encodedQuery,
				dateStart,
				dateEnd,
				pageNum,
			)

			logger.Info(
				"Visitando página de búsqueda",
				"page", pageNum,
				"url", searchURL,
			)

			// Visitar la página
			if err := collyCollector.Visit(searchURL); err != nil {
				if !strings.Contains(err.Error(), "already visited") {
					logger.Error("Error visitando página", err, "page", pageNum)
				}
			}

			// CRÍTICO: Esperar a que Colly termine de procesar esta página
			collyCollector.Wait()

			// Pequeño delay adicional entre páginas
			select {
			case <-time.After(500 * time.Millisecond):
			case <-ctx.Done():
				return
			}
		}

		logger.Info("Paginación completada", "totalPages", 270)
	}()
}
