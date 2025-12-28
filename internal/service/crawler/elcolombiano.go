package crawler

import (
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
	visited     map[string]bool
	visitedMu   sync.Mutex
	articleCount int
	countMu     sync.Mutex
}

// NewElColombianoCrawler crea una nueva instancia del crawler de El Colombiano
func NewElColombianoCrawler(maxArticles int) *ElColombianoCrawler {
	return &ElColombianoCrawler{
		maxArticles:  maxArticles,
		visited:      make(map[string]bool),
		articleCount: 0,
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

func (c *ElColombianoCrawler) SetupCallbacks(
	collyCollector *colly.Collector,
	articlesChan chan<- *domain.Article,
	keyword string,
	logger Logger,
) {
	// Secciones válidas para noticias
	validSections := []string{
		"/antioquia", "/colombia", "/nacional",
		"/internacional", "/cultura", "/tecnologia",
		"/medio-ambiente", "/economia", "/deportes",
	}
	
	// Enlaces a evitar
	skipPatterns := []string{
		"facebook", "twitter", "instagram", "youtube",
		"/tag/", "opinion", "podcast", "columnistas",
	}
	
	// Callback para capturar enlaces desde la página de búsqueda
	collyCollector.OnHTML("a[target=\"_blank\"]", func(e *colly.HTMLElement) {
		c.countMu.Lock()
		shouldStop := c.articleCount >= c.maxArticles
		c.countMu.Unlock()
		
		if shouldStop {
			return
		}
		
		// Solo procesar desde páginas de búsqueda
		if !strings.Contains(e.Request.URL.String(), "busquedas") {
			return
		}
		
		urlStr := e.Attr("href")
		if urlStr == "" || urlStr == "#" {
			return
		}
		
		// Construir URL absoluta
		if strings.HasPrefix(urlStr, "/") {
			urlStr = "https://www.elcolombiano.com" + urlStr
		}
		
		// Filtrar enlaces no deseados
		shouldSkip := false
		for _, pattern := range skipPatterns {
			if strings.Contains(urlStr, pattern) {
				shouldSkip = true
				break
			}
		}
		if shouldSkip {
			return
		}
		
		// Validar que sea una sección de noticias válida
		isNews := false
		for _, sec := range validSections {
			if strings.Contains(urlStr, sec) {
				isNews = true
				break
			}
		}
		if !isNews {
			return
		}
		
		// Verificar si ya fue visitado
		c.visitedMu.Lock()
		if c.visited[urlStr] {
			c.visitedMu.Unlock()
			return
		}
		c.visited[urlStr] = true
		c.visitedMu.Unlock()
		
		logger.Debug("Visitando artículo", "url", urlStr)
		e.Request.Visit(urlStr)
	})
	
	// Callback para extraer contenido del artículo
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
		
		// Extraer fecha con múltiples selectores
		dateSelectors := []string{
			"span.hora-noticia-busqueda",
			"time",
			"span[data-date]",
			".fecha",
			".published-date",
			".c-article__fecha",
			"span.fecha-publicacion",
		}
		
		date := ""
		for _, sel := range dateSelectors {
			elem := e.DOM.Find(sel).First()
			// Intentar obtener del atributo datetime primero
			if dt, exists := elem.Attr("datetime"); exists && dt != "" {
				date = dt
				break
			}
			// Si no, usar el texto del elemento
			if text := strings.TrimSpace(elem.Text()); text != "" {
				date = text
				break
			}
		}
		
		if date == "" {
			logger.Debug("No se encontró fecha", "title", title)
		}
		
		// Extraer texto del cuerpo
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
	
	// Visitar múltiples páginas de búsqueda
	go func() {
		encodedQuery := url.QueryEscape(keyword)
		dateStart := "19800101"
		dateEnd := "20300101"
		
		for pageNum := 1; pageNum <= 50; pageNum++ {
			c.countMu.Lock()
			shouldStop := c.articleCount >= c.maxArticles
			c.countMu.Unlock()
			
			if shouldStop {
				break
			}
			
			searchURL := fmt.Sprintf(
				"https://www.elcolombiano.com/busquedas/-/search/%s/false/false/%s/%s/date/true/true/0/0/meta/0/0/0/%d",
				encodedQuery,
				dateStart,
				dateEnd,
				pageNum,
			)
			
			logger.Info("Visitando página de búsqueda", "page", pageNum, "url", searchURL)
			collyCollector.Visit(searchURL)
			
			// Pequeña pausa entre páginas
			time.Sleep(1 * time.Second)
		}
	}()
}

