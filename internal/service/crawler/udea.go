package crawler

import (
	"context"
	"crawler/internal/domain"
	"fmt"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
	"github.com/gocolly/colly/v2"
)

type UdeACrawler struct {
	maxArticles  int
	visited      map[string]bool
	visitedMu    sync.Mutex
	articleCount int
	countMu      sync.Mutex
}

func NewUdeACrawler(maxArticles int) *UdeACrawler {
	return &UdeACrawler{
		maxArticles:  maxArticles,
		visited:      make(map[string]bool),
		articleCount: 0,
	}
}

func (c *UdeACrawler) SourceName() string {
	return "Universidad de Antioquia"
}

func (c *UdeACrawler) AllowedDomains() []string {
	return []string{"www.udea.edu.co", "udea.edu.co"}
}

func (c *UdeACrawler) BuildSearchURL(keyword string) string {
	return "https://www.udea.edu.co/wps/portal/udea/web/inicio/udea-noticias/"
}

// Secciones principales de noticias a visitar
func (c *UdeACrawler) getNewsSections() []string {
	base := "https://www.udea.edu.co/wps/portal/udea/web/inicio/udea-noticias"
	return []string{
		base + "/",
		base + "/noticias-academia",
		base + "/noticias-ciencia",
		base + "/noticias-sociedad",
		base + "/noticias-gente",
		base + "/noticias-cultura",
		base + "/noticias-opinion",
		base + "/noticias-deporte",
		base + "/noticias-vida",
		base + "/noticias-regiones",
		base + "/noticias-especiales",
		base + "/periodico-alma-mater",
		base + "/noticias-audio",
		base + "/noticias-television",
		base + "/noticias-popular",
		base + "/historial-noticias",
		"https://www.udea.edu.co/wps/portal/udea/web/inicio/investigacion", // Noticias de investigación
	}
}

func (c *UdeACrawler) isArticleURL(url string) bool {
	return strings.Contains(url, "/udea-noticia/")
}

func (c *UdeACrawler) shouldExclude(url string) bool {
	exclude := []string{
		".pdf", ".jpg", ".png", ".zip", ".doc", ".docx", ".txt",
		"javascript:", "DummyDownload", "MOD=AJPERES", "attachment=true",
		"/wcm/connect/", "CACHEID=", "/institucional/", "/atencion-ciudadano/",
		"/ventanilla-virtual", "/terminos-condiciones", "/politicas", "/contacto",
		"/directorio", "/estudios-pregrado/", "/estudios-posgrado/",
		"/admisiones/", "/bienestar/", "/convocatorias/", "/eventos/",
	}

	for _, pattern := range exclude {
		if strings.Contains(url, pattern) {
			return true
		}
	}
	return false
}

func (c *UdeACrawler) SetupCallbacks(
	ctx context.Context,
	collyCollector *colly.Collector,
	articlesChan chan<- *domain.Article,
	keyword string,
	logger Logger,
) {
	var mustContainWords []string
	if v := ctx.Value(MustContainContextKey); v != nil {
		mustContainWords = ParseMustContainValue(v)
	}

	// Extraer artículos
	collyCollector.OnHTML("body", func(e *colly.HTMLElement) {
		c.countMu.Lock()
		if c.articleCount >= c.maxArticles {
			c.countMu.Unlock()
			return
		}
		c.countMu.Unlock()

		url := e.Request.URL.String()
		if !c.isArticleURL(url) || c.shouldExclude(url) {
			return
		}

		// Extraer título
		title := ""
		for _, sel := range []string{"h2.itemTitle", "h1", ".article-title", "header h1"} {
			if t := strings.TrimSpace(e.DOM.Find(sel).First().Text()); len(t) > 15 {
				title = t
				break
			}
		}
		if title == "" {
			return
		}

		// Extraer fecha
		date := ""
		for _, sel := range []string{"time[datetime]", ".itemDate", "div.itemDate"} {
			if node := e.DOM.Find(sel).First(); node.Length() > 0 {
				if dt, ok := node.Attr("datetime"); ok {
					date = dt
				} else {
					date = strings.TrimSpace(node.Text())
				}
				if date != "" {
					break
				}
			}
		}

		// Remover secciones no deseadas
		e.DOM.Find(".contentIndex, .listadoHome2, .mostPopular, .related-articles").Remove()

		// Extraer texto
		var text strings.Builder
		e.DOM.Find(".body p").Each(func(_ int, s *goquery.Selection) {
			if t := strings.TrimSpace(s.Text()); len(t) > 30 {
				text.WriteString(t + "\n")
			}
		})

		if text.Len() < 200 {
			return
		}

		// Validar filtro mustContain
		if len(mustContainWords) > 0 {
			fullText := strings.ToLower(title + " " + text.String())
			containsAny := false
			for _, word := range mustContainWords {
				if strings.Contains(fullText, word) {
					containsAny = true
					break
				}
			}
			if !containsAny {
				return
			}
		}

		// Incrementar contador y enviar artículo
		c.countMu.Lock()
		if c.articleCount >= c.maxArticles {
			c.countMu.Unlock()
			return
		}
		c.articleCount++
		currentCount := c.articleCount
		c.countMu.Unlock()

		article := &domain.Article{
			Title:  title,
			Text:   text.String(),
			Date:   date,
			URL:    url,
			Source: c.SourceName(),
		}
		article.SetHash()

		logger.Info("✅ Artículo extraído", "title", title, "count", fmt.Sprintf("%d/%d", currentCount, c.maxArticles))
		articlesChan <- article
	})

	// Seguir enlaces de paginación del historial
	collyCollector.OnHTML("div.pagingLinks a[href]", func(e *colly.HTMLElement) {
		c.countMu.Lock()
		if c.articleCount >= c.maxArticles {
			c.countMu.Unlock()
			return
		}
		c.countMu.Unlock()

		link := e.Attr("href")
		absoluteURL := e.Request.AbsoluteURL(link)

		c.visitedMu.Lock()
		if !c.visited[absoluteURL] {
			c.visited[absoluteURL] = true
			c.visitedMu.Unlock()
			logger.Debug("📄 Visitando página de historial", "url", absoluteURL)
			e.Request.Visit(absoluteURL)
		} else {
			c.visitedMu.Unlock()
		}
	})

	// Seguir enlaces generales
	collyCollector.OnHTML("a[href]", func(e *colly.HTMLElement) {
		c.countMu.Lock()
		if c.articleCount >= c.maxArticles {
			c.countMu.Unlock()
			return
		}
		c.countMu.Unlock()

		link := e.Attr("href")
		if link == "" {
			return
		}

		absoluteURL := e.Request.AbsoluteURL(link)
		if !strings.Contains(absoluteURL, "udea.edu.co") || c.shouldExclude(absoluteURL) {
			return
		}

		// Seguir si es artículo o sección de noticias/investigación
		isArticle := c.isArticleURL(absoluteURL)
		isNewsSection := strings.Contains(absoluteURL, "/udea-noticias/") ||
			strings.Contains(absoluteURL, "/investigacion")

		if isArticle || isNewsSection {
			c.visitedMu.Lock()
			if !c.visited[absoluteURL] {
				c.visited[absoluteURL] = true
				c.visitedMu.Unlock()
				e.Request.Visit(absoluteURL)
			} else {
				c.visitedMu.Unlock()
			}
		}
	})

	// Visitar todas las secciones de noticias al inicio
	collyCollector.OnRequest(func(r *colly.Request) {
		r.Headers.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
		r.Headers.Set("Accept-Language", "es-CO,es;q=0.9")

		// En la primera request, visitar todas las secciones
		if r.URL.String() == c.BuildSearchURL("") {
			for _, section := range c.getNewsSections() {
				c.visitedMu.Lock()
				if !c.visited[section] {
					c.visited[section] = true
					c.visitedMu.Unlock()
					r.Visit(section)
				} else {
					c.visitedMu.Unlock()
				}
			}
		}
	})

	collyCollector.OnError(func(r *colly.Response, err error) {
		if !strings.Contains(err.Error(), "already visited") {
			logger.Error("Error", err, "url", r.Request.URL.String())
		}
	})
}
