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

// GenericCrawler implementa un crawler configurable usando un SiteProfile
type GenericCrawler struct {
	profile      *domain.SiteProfile
	maxArticles  int
	visited      map[string]bool
	visitedMu    sync.Mutex
	articleCount int
	countMu      sync.Mutex
}

// NewGenericCrawler crea una nueva instancia del crawler genérico
func NewGenericCrawler(profile *domain.SiteProfile, maxArticles int) *GenericCrawler {
	if maxArticles <= 0 {
		maxArticles = profile.MaxArticles
		if maxArticles <= 0 {
			maxArticles = 300 // Valor por defecto
		}
	}

	return &GenericCrawler{
		profile:     profile,
		maxArticles: maxArticles,
		visited:     make(map[string]bool),
	}
}

func (c *GenericCrawler) SourceName() string {
	return c.profile.Name
}

func (c *GenericCrawler) AllowedDomains() []string {
	return c.profile.AllowedDomains
}

func (c *GenericCrawler) BuildSearchURL(keyword string) string {
	// Reemplazar {keyword} en el template
	searchURL := strings.ReplaceAll(c.profile.SearchURLTemplate, "{keyword}", url.QueryEscape(keyword))
	return searchURL
}

func (c *GenericCrawler) SetupCallbacks(
	collyCollector *colly.Collector,
	articlesChan chan<- *domain.Article,
	keyword string,
	logger Logger,
) {
	// Log inicial
	logger.Info("Configurando callbacks genéricos",
		"selectors", strings.Join(c.profile.ArticleLinkSelectors, ", "),
		"container", c.profile.ArticleContainer)
	// Callback para encontrar enlaces de artículos
	if len(c.profile.ArticleLinkSelectors) > 0 {
		selectors := strings.Join(c.profile.ArticleLinkSelectors, ", ")
		logger.Debug("Registrando callback para selectores de enlaces", "selectors", selectors)

		// Callback para diagnosticar si los selectores encuentran elementos
		// Esto ayuda a identificar si el problema es JavaScript o selectores incorrectos
		collyCollector.OnHTML("body", func(e *colly.HTMLElement) {
			currentURL := e.Request.URL.String()
			// Solo verificar en la página de búsqueda
			if strings.Contains(currentURL, "buscador") || strings.Contains(currentURL, "search") || strings.Contains(currentURL, "buscar") {
				logger.Info("Analizando página de búsqueda para diagnosticar selectores", "url", currentURL)
				for _, sel := range c.profile.ArticleLinkSelectors {
					count := e.DOM.Find(sel).Length()
					if count > 0 {
						logger.Info("✓ Selector encontró elementos", "selector", sel, "count", count, "url", currentURL)
						// Mostrar algunos hrefs encontrados para debug
						e.DOM.Find(sel).Each(func(i int, s *goquery.Selection) {
							if i < 3 { // Solo mostrar los primeros 3
								href, _ := s.Attr("href")
								if href != "" {
									logger.Debug("Ejemplo de enlace encontrado", "href", href, "selector", sel, "index", i)
								}
							}
						})
					} else {
						logger.Info("✗ Selector NO encontró elementos", "selector", sel, "url", currentURL,
							"diagnostico", "El contenido puede cargarse con JavaScript o el selector es incorrecto")
					}
				}
			}
		})

		collyCollector.OnHTML(selectors, func(e *colly.HTMLElement) {
			c.countMu.Lock()
			shouldStop := c.articleCount >= c.maxArticles
			c.countMu.Unlock()

			if shouldStop {
				return
			}

			href := e.Attr("href")
			logger.Debug("Enlace encontrado", "href", href, "selector", selectors)

			if href == "" || href == "#" {
				logger.Debug("Enlace vacío o inválido", "href", href)
				return
			}
			// Construir URL absoluta
			absURL := e.Request.AbsoluteURL(href)
			if absURL == "" {
				// Si no se puede construir absoluta, intentar con base URL
				if strings.HasPrefix(href, "/") {
					absURL = c.profile.BaseURL + href
				} else {
					absURL = c.profile.BaseURL + "/" + href
				}
				logger.Debug("URL construida manualmente", "absURL", absURL, "href", href)
			}

			// Validar URL
			if !c.isValidURL(absURL) {
				logger.Debug("URL ignorada (no válida)", "url", absURL)
				return
			}

			// Verificar si debe ser ignorada
			if c.shouldSkipURL(absURL) {
				logger.Debug("URL ignorada (patrón skip)", "url", absURL)
				return
			}

			// Verificar si ya fue visitada
			c.visitedMu.Lock()
			if c.visited[absURL] {
				c.visitedMu.Unlock()
				logger.Debug("URL ya visitada", "url", absURL)
				return
			}
			c.visited[absURL] = true
			c.visitedMu.Unlock()

			logger.Info("Visitando artículo encontrado", "url", absURL, "total_encontrados", len(c.visited))
			e.Request.Visit(absURL)
		})
	} else {
		logger.Error("No hay selectores de enlaces configurados", nil)
	}

	// Callback para extraer contenido del artículo
	// Usar article_container si está definido, sino usar "body"
	containerSelector := "body"
	if c.profile.ArticleContainer != "" {
		containerSelector = c.profile.ArticleContainer
	}
	logger.Debug("Registrando callback para extraer contenido", "container", containerSelector)

	collyCollector.OnHTML(containerSelector, func(e *colly.HTMLElement) {
		currentURL := e.Request.URL.String()
		logger.Debug("Procesando página", "url", currentURL)

		c.countMu.Lock()
		shouldStop := c.articleCount >= c.maxArticles
		c.countMu.Unlock()

		if shouldStop {
			logger.Debug("Límite de artículos alcanzado", "count", c.articleCount)
			return
		}

		// Extraer título
		title := c.extractWithSelectors(e.DOM, c.profile.TitleSelectors)
		logger.Debug("Título extraído", "title", title, "selectors", c.profile.TitleSelectors)

		if title == "" {
			logger.Debug("Página sin título válido, saltando", "url", currentURL)
			return
		}

		// Extraer fecha
		date := c.extractWithSelectors(e.DOM, c.profile.DateSelectors)
		logger.Debug("Fecha extraída", "date", date)

		// Extraer cuerpo
		body := c.extractBodyWithSelectors(e.DOM, c.profile.BodySelectors)
		logger.Debug("Cuerpo extraído", "length", len(body), "selectors", c.profile.BodySelectors)

		if body == "" {
			logger.Debug("Página sin cuerpo válido, saltando", "url", currentURL)

			return
		}

		// Validar que el artículo tenga contenido mínimo
		if len(strings.TrimSpace(title)) == 0 || len(strings.TrimSpace(body)) < 50 {
			logger.Debug("Artículo descartado (contenido insuficiente)",
				"title", title, "body_length", len(body))
			return
		}

		// Rechazar páginas de búsqueda sin resultados
		titleLower := strings.ToLower(title)
		bodyLower := strings.ToLower(body)
		searchPageIndicators := []string{
			"resultados de la búsqueda",
			"nada coincide con sus términos",
			"nada encontrado",
			"no se encontraron resultados",
			"lo sentimos, pero nada coincide",
		}
		for _, indicator := range searchPageIndicators {
			if strings.Contains(titleLower, indicator) || strings.Contains(bodyLower, indicator) {
				logger.Debug("Artículo descartado (página de búsqueda sin resultados)",
					"title", title, "indicator", indicator)
				return
			}
		}

		// Validar keyword match si está habilitado
		/*if c.profile.RequireKeywordMatch && keyword != "" {
			fullText := strings.ToLower(title + " " + body)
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
		}*/

		//Solo guarda si aparece la keyword/frase exacta, si es necesario volver a descomentar el if anterior
		if c.profile.RequireKeywordMatch && keyword != "" {
			fullText := strings.ToLower(title + " " + body)
			kw := strings.ToLower(keyword)

			if !strings.Contains(fullText, kw) {
				logger.Debug("Artículo descartado (no contiene keyword completa)",
					"keyword", keyword,
					"title", title,
				)
				return
			}
		}

		// Crear artículo del dominio
		article := &domain.Article{
			Title:  strings.TrimSpace(title),
			Text:   body,
			Date:   strings.TrimSpace(date),
			URL:    e.Request.URL.String(),
			Source: c.SourceName(),
		}
		article.SetHash()

		// No incrementar contador aquí, se incrementará cuando se confirme el guardado
		c.countMu.Lock()
		currentCount := c.articleCount
		c.countMu.Unlock()

		logger.Info("Artículo extraído exitosamente",
			"title", title,
			"url", article.URL,
			"count", fmt.Sprintf("%d/%d", currentCount, c.maxArticles))

		articlesChan <- article
	})

	// Log de requests
	collyCollector.OnRequest(func(r *colly.Request) {
		logger.Debug("Visitando URL", "url", r.URL.String(), "method", r.Method)

	})

	collyCollector.OnResponse(func(r *colly.Response) {
		logger.Debug("Respuesta recibida",
			"url", r.Request.URL.String(),
			"status", r.StatusCode,
			"size", len(r.Body),
			"content_type", r.Headers.Get("Content-Type"))

		// Log del HTML recibido (primeros 500 caracteres para debug)
		if len(r.Body) > 0 {
			htmlPreview := string(r.Body)
			if len(htmlPreview) > 500 {
				htmlPreview = htmlPreview[:500] + "..."
			}
			logger.Debug("HTML recibido (preview)", "html", htmlPreview)
		}
	})

	collyCollector.OnError(func(r *colly.Response, err error) {
		logger.Debug("Respuesta recibida",
			"url", r.Request.URL.String(),
			"status", r.StatusCode,
			"size", len(r.Body),
			"content_type", r.Headers.Get("Content-Type"))
	})

	// Agregar lógica de paginación si está configurada
	if c.profile.MaxPages > 1 {
		// Visitar múltiples páginas de búsqueda
		go func() {
			searchURL := c.BuildSearchURL(keyword)

			for pageNum := 1; pageNum <= c.profile.MaxPages; pageNum++ {
				c.countMu.Lock()
				shouldStop := c.articleCount >= c.maxArticles
				c.countMu.Unlock()

				if shouldStop {
					logger.Info("Límite de artículos alcanzado, deteniendo paginación", "count", c.articleCount, "page", pageNum)
					break
				}

				// Construir URL de la página
				currentURL := searchURL
				if pageNum > 1 {
					if strings.Contains(currentURL, "?") {
						currentURL = fmt.Sprintf("%s&page=%d", currentURL, pageNum)
					} else {
						currentURL = fmt.Sprintf("%s?page=%d", currentURL, pageNum)
					}
				}

				logger.Info("Visitando página de búsqueda", "page", pageNum, "url", currentURL, "max_pages", c.profile.MaxPages)
				collyCollector.Visit(currentURL)

				// Pequeña pausa entre páginas para evitar sobrecarga
				time.Sleep(1 * time.Second)
			}
		}()
	}
}

// extractWithSelectors intenta extraer texto usando múltiples selectores
func (c *GenericCrawler) extractWithSelectors(dom *goquery.Selection, selectors []string) string {
	for _, sel := range selectors {
		text := strings.TrimSpace(dom.Find(sel).First().Text())
		if text != "" {
			return text
		}
	}
	return ""
}

// extractBodyWithSelectors extrae el cuerpo del artículo concatenando párrafos
func (c *GenericCrawler) extractBodyWithSelectors(dom *goquery.Selection, selectors []string) string {
	var paragraphs []string
	for _, sel := range selectors {
		dom.Find(sel).Each(func(_ int, s *goquery.Selection) {
			paragraph := strings.TrimSpace(s.Text())
			if paragraph != "" {
				paragraphs = append(paragraphs, paragraph)
			}
		})
		if len(paragraphs) > 0 {
			break
		}
	}

	// Eliminar duplicados manteniendo el orden
	uniqueParagraphs := removeDuplicateParagraphs(paragraphs)
	return strings.Join(uniqueParagraphs, "\n")
}

// removeDuplicateParagraphs elimina párrafos duplicados manteniendo el orden
func removeDuplicateParagraphs(paragraphs []string) []string {
	seen := make(map[string]bool)
	var unique []string

	for _, p := range paragraphs {
		// Normalizar: convertir a minúsculas y eliminar espacios extra para comparación
		normalized := strings.ToLower(strings.TrimSpace(p))
		// Ignorar párrafos muy cortos (probablemente no son contenido real)
		if len(normalized) < 10 {
			continue
		}
		if !seen[normalized] {
			seen[normalized] = true
			unique = append(unique, p) // Mantener el texto original
		}
	}

	return unique
}

// isValidURL valida si una URL es válida según el perfil
func (c *GenericCrawler) isValidURL(urlStr string) bool {
	// Verificar que sea del dominio permitido
	parsedURL, err := url.Parse(urlStr)
	if err != nil {
		return false
	}

	domainMatch := false
	host := strings.ToLower(parsedURL.Host)

	// Normalizar host (remover www. para comparación)
	hostWithoutWWW := strings.TrimPrefix(host, "www.")

	for _, allowedDomain := range c.profile.AllowedDomains {
		allowedDomainLower := strings.ToLower(allowedDomain)
		allowedDomainWithoutWWW := strings.TrimPrefix(allowedDomainLower, "www.")

		// Comparar con y sin www
		if host == allowedDomainLower ||
			hostWithoutWWW == allowedDomainWithoutWWW ||
			strings.HasSuffix(host, "."+allowedDomainLower) ||
			strings.HasSuffix(hostWithoutWWW, "."+allowedDomainWithoutWWW) {
			domainMatch = true
			break
		}
	}

	if !domainMatch {
		return false
	}

	// Si hay secciones válidas definidas, validar que la URL contenga alguna
	if len(c.profile.ValidSections) > 0 {
		hasValidSection := false
		for _, section := range c.profile.ValidSections {
			if strings.Contains(parsedURL.Path, section) {
				hasValidSection = true
				break
			}
		}
		if !hasValidSection {
			return false
		}
	}

	return true
}

// shouldSkipURL verifica si una URL debe ser ignorada según los patrones skip
func (c *GenericCrawler) shouldSkipURL(urlStr string) bool {
	lowerURL := strings.ToLower(urlStr)
	parsedURL, err := url.Parse(urlStr)
	if err != nil {
		// Si no se puede parsear, usar método simple
		for _, pattern := range c.profile.SkipPatterns {
			if strings.Contains(lowerURL, strings.ToLower(pattern)) {
				return true
			}
		}
		return false
	}

	// Para patrones que terminan con /, solo coincidir si la URL es exactamente esa página de categoría
	// (no artículos dentro de esa sección)
	for _, pattern := range c.profile.SkipPatterns {
		patternLower := strings.ToLower(pattern)
		if strings.HasSuffix(patternLower, "/") {
			// Si el patrón termina con /, verificar si la URL es exactamente esa página de categoría
			// o si termina con ese patrón (sin nada después)
			if parsedURL.Path == patternLower || parsedURL.Path == strings.TrimSuffix(patternLower, "/") {
				return true
			}
			// También verificar si la URL contiene el patrón pero es una página de categoría (sin slug después)
			if strings.HasPrefix(parsedURL.Path, patternLower) {
				// Si después del patrón solo hay / o nada, es una página de categoría
				remaining := strings.TrimPrefix(parsedURL.Path, patternLower)
				if remaining == "" || remaining == "/" {
					return true
				}
			}
		} else {
			// Para otros patrones, usar contains como antes
			if strings.Contains(lowerURL, patternLower) {
				return true
			}
		}
	}

	// Ignorar archivos comunes
	if strings.HasSuffix(lowerURL, ".jpg") ||
		strings.HasSuffix(lowerURL, ".png") ||
		strings.HasSuffix(lowerURL, ".gif") ||
		strings.HasSuffix(lowerURL, ".pdf") ||
		strings.HasSuffix(lowerURL, ".zip") {
		return true
	}

	// Ignorar enlaces comunes no deseados
	if strings.HasPrefix(lowerURL, "mailto:") ||
		strings.HasPrefix(lowerURL, "javascript:") ||
		strings.HasPrefix(lowerURL, "#") {
		return true
	}

	return false
}
