package crawler

import (
	"crawler/internal/domain"
	"crawler/pkg/browser"
	"fmt"
	"strings"
	"time"

	"github.com/gocolly/colly/v2"
)

// CrawlWithRod realiza crawling usando Rod (headless browser) para sitios que requieren JavaScript
func (c *GenericCrawler) CrawlWithRod(
	rodClient *browser.RodClient,
	articlesChan chan<- *domain.Article,
	keyword string,
	logger Logger,
	waitTime time.Duration,
) error {
	searchURL := c.BuildSearchURL(keyword)
	logger.Info("Iniciando crawling con Rod", "url", searchURL, "source", c.SourceName())

	// Determinar máximo de páginas a visitar
	maxPages := c.profile.MaxPages
	if maxPages <= 0 {
		maxPages = 1 // Por defecto solo la primera página
	}

	// Visitar cada página de resultados
	for pageNum := 1; pageNum <= maxPages; pageNum++ {
		// Verificar si ya tenemos suficientes artículos
		c.countMu.Lock()
		currentCount := c.articleCount
		c.countMu.Unlock()

		if currentCount >= c.maxArticles {
			logger.Info("Límite de artículos alcanzado antes de visitar más páginas", "count", currentCount, "page", pageNum)
			break
		}

		// Construir URL de la página actual (para fallback si no hay selector de paginación)
		currentURL := searchURL
		if pageNum > 1 {
			// Intentar diferentes formatos de parámetro de página
			if strings.Contains(currentURL, "?") {
				// Ya tiene parámetros, agregar page
				currentURL = fmt.Sprintf("%s&page=%d", currentURL, pageNum)
			} else {
				// No tiene parámetros, agregar page como primer parámetro
				currentURL = fmt.Sprintf("%s?page=%d", currentURL, pageNum)
			}
		}

		// Navegar a la página (o hacer clic en paginación si es página 2+ y hay selector)
		if pageNum == 1 {
			// Primera página: navegar normalmente
			if err := rodClient.Navigate(currentURL); err != nil {
				return fmt.Errorf("error navegando a %s: %w", currentURL, err)
			}
		} else {
			// Páginas siguientes: usar selector de paginación o navegar directamente
			if c.profile.PaginationSelector != "" {
				// Buscar elementos de paginación (tanto enlaces como botones)
				logger.Debug("Buscando elementos de paginación", "selector", c.profile.PaginationSelector, "page", pageNum)

				paginationElements, err := rodClient.ExtractPaginationElements(c.profile.PaginationSelector)
				if err != nil || len(paginationElements) == 0 {
					logger.Debug("No se encontraron elementos de paginación, intentando navegar directamente", "page", pageNum)
					// Intentar navegar directamente con URL modificada
					if err := rodClient.Navigate(currentURL); err != nil {
						logger.Debug("No se pudo navegar a página siguiente, finalizando paginación", "page", pageNum, "error", err)
						break
					}
				} else {
					// Encontrar el elemento correcto (que contenga el número de página siguiente o sea "siguiente")
					var nextPageElement *browser.PaginationInfo
					nextPageNumber := pageNum + 1

					for i := range paginationElements {
						elementText := strings.ToLower(paginationElements[i].Text)
						elementText = strings.TrimSpace(elementText)

						// Priorizar "siguiente"/"next" sobre números específicos
						isNextButton := strings.Contains(elementText, "siguiente") ||
							strings.Contains(elementText, "next") ||
							elementText == ">" ||
							strings.Contains(elementText, "&gt;")

						// Buscar el número de la página siguiente
						isNextPageNumber := strings.Contains(elementText, fmt.Sprintf("%d", nextPageNumber))

						if isNextButton {
							// Si es botón "siguiente", usarlo directamente
							nextPageElement = &paginationElements[i]
							break
						} else if isNextPageNumber {
							// Si contiene el número de la página siguiente, usarlo
							nextPageElement = &paginationElements[i]
							// No hacer break aquí, continuar buscando por si hay un botón "siguiente" más específico
						}
					}

					if nextPageElement != nil {
						if nextPageElement.IsButton {
							// Es un botón, hacer clic directamente usando el método especializado
							logger.Debug("Haciendo clic en botón de paginación", "text", nextPageElement.Text, "container", c.profile.PaginationSelector, "page", pageNum)

							clicked, err := rodClient.ClickPaginationButtonByText(c.profile.PaginationSelector, nextPageElement.Text)
							if err != nil || !clicked {
								logger.Debug("No se pudo hacer clic en botón de paginación, intentando navegar directamente", "page", pageNum, "error", err)
								// Fallback: intentar navegar directamente con URL modificada
								if err := rodClient.Navigate(currentURL); err != nil {
									logger.Debug("No se pudo navegar a página siguiente, finalizando paginación", "page", pageNum, "error", err)
									break
								}
							} else {
								logger.Debug("Clic en botón de paginación exitoso", "text", nextPageElement.Text)
								// Esperar a que la página se cargue después del clic
								time.Sleep(2 * time.Second)
							}
						} else {
							// Es un enlace
							if nextPageElement.OnClick != nil && *nextPageElement.OnClick != "" {
								// Enlace con onclick (como Semana), hacer clic directamente
								logger.Debug("Haciendo clic en enlace de paginación con onclick", "text", nextPageElement.Text, "onclick", *nextPageElement.OnClick, "page", pageNum)

								clicked, err := rodClient.ClickPaginationLinkByText(c.profile.PaginationSelector, nextPageElement.Text)
								if err != nil || !clicked {
									logger.Debug("No se pudo hacer clic en enlace con onclick, intentando navegar directamente", "page", pageNum, "error", err)
									// Fallback: intentar navegar directamente con URL modificada
									if err := rodClient.Navigate(currentURL); err != nil {
										logger.Debug("No se pudo navegar a página siguiente, finalizando paginación", "page", pageNum, "error", err)
										break
									}
								} else {
									logger.Debug("Clic en enlace de paginación exitoso", "text", nextPageElement.Text)
									// Esperar a que la página se cargue después del clic
									time.Sleep(2 * time.Second)
								}
							} else {
								// Enlace normal, navegar a la URL
								nextURL := nextPageElement.URL
								if !strings.HasPrefix(nextURL, "http") {
									if strings.HasPrefix(nextURL, "/") {
										nextURL = c.profile.BaseURL + nextURL
									} else {
										nextURL = c.profile.BaseURL + "/" + nextURL
									}
								}

								logger.Debug("Navegando a página siguiente", "url", nextURL, "page", pageNum)
								if err := rodClient.Navigate(nextURL); err != nil {
									logger.Debug("Error navegando a página siguiente, finalizando paginación", "page", pageNum, "error", err)
									break
								}
							}
						}
					} else {
						logger.Debug("No se encontró elemento de página siguiente, intentando navegar directamente", "page", pageNum)
						// Intentar navegar directamente con URL modificada como fallback
						if err := rodClient.Navigate(currentURL); err != nil {
							logger.Debug("No se pudo navegar a página siguiente, finalizando paginación", "page", pageNum, "error", err)
							break
						}
					}
				}
			} else {
				// Sin selector de paginación, intentar navegar directamente
				if err := rodClient.Navigate(currentURL); err != nil {
					logger.Debug("No se pudo navegar a página siguiente, finalizando paginación", "page", pageNum, "error", err)
					break
				}
			}
		}

		// Esperar a que se cargue el contenido dinámico
		if waitTime > 0 {
			logger.Debug("Esperando a que JavaScript cargue contenido", "wait_time", waitTime, "page", pageNum)
			if err := rodClient.WaitForStable(waitTime); err != nil {
				logger.Debug("Página no se estabilizó, continuando de todas formas", "error", err)
			}
			// Esperar adicional para asegurar que el contenido esté cargado
			time.Sleep(waitTime)
		}

		// Intentar esperar por el selector principal si está disponible
		if len(c.profile.ArticleLinkSelectors) > 0 {
			firstSelector := c.profile.ArticleLinkSelectors[0]
			if err := rodClient.WaitForSelector(firstSelector, 5*time.Second); err != nil {
				logger.Debug("Selector principal no encontrado después de esperar", "selector", firstSelector, "page", pageNum)
			}
		}

		// Hacer scroll para cargar más resultados (lazy loading)
		logger.Debug("Haciendo scroll para cargar más resultados", "page", pageNum)
		if err := rodClient.ScrollPage(3, 1*time.Second); err != nil {
			logger.Debug("Error haciendo scroll, continuando de todas formas", "error", err)
		}

		// Esperar un poco más después del scroll para que se carguen los resultados
		time.Sleep(2 * time.Second)

		// Extraer enlaces de artículos de esta página
		links, err := rodClient.ExtractLinks(c.profile.ArticleLinkSelectors)
		if err != nil {
			logger.Debug("Error extrayendo enlaces de página", "page", pageNum, "error", err)
			continue
		}

		logger.Info("Enlaces encontrados en página", "count", len(links), "page", pageNum)

		// Procesar cada enlace encontrado en esta página
		for _, link := range links {
			// Verificar contador periódicamente
			c.countMu.Lock()
			currentCount := c.articleCount
			c.countMu.Unlock()

			// Si ya tenemos suficientes artículos guardados, detener
			if currentCount >= c.maxArticles {
				logger.Info("Límite de artículos alcanzado", "count", currentCount)
				return nil // Salir completamente
			}

			// Construir URL absoluta
			absURL := link.URL
			if !strings.HasPrefix(absURL, "http") {
				if strings.HasPrefix(absURL, "/") {
					absURL = c.profile.BaseURL + absURL
				} else {
					absURL = c.profile.BaseURL + "/" + absURL
				}
			}

			// Validar URL
			if !c.isValidURL(absURL) {
				logger.Debug("URL ignorada (no válida)", "url", absURL)
				continue
			}

			// Verificar si debe ser ignorada
			if c.shouldSkipURL(absURL) {
				logger.Debug("URL ignorada (patrón skip)", "url", absURL)
				continue
			}

			// Verificar si ya fue visitada
			c.visitedMu.Lock()
			if c.visited[absURL] {
				c.visitedMu.Unlock()
				logger.Debug("URL ya visitada", "url", absURL)
				continue
			}
			c.visited[absURL] = true
			c.visitedMu.Unlock()

			// Navegar al artículo y extraer contenido
			if err := c.extractArticleWithRod(rodClient, absURL, articlesChan, keyword, logger); err != nil {
				logger.Error("Error extrayendo artículo", err, "url", absURL)
				continue
			}
		}

		logger.Info("Página procesada", "page", pageNum, "max_pages", maxPages)
	}

	return nil
}

// extractArticleWithRod extrae el contenido de un artículo usando Rod
func (c *GenericCrawler) extractArticleWithRod(
	rodClient *browser.RodClient,
	articleURL string,
	articlesChan chan<- *domain.Article,
	keyword string,
	logger Logger,
) error {
	logger.Debug("Extrayendo artículo con Rod", "url", articleURL)

	// Navegar al artículo
	if err := rodClient.Navigate(articleURL); err != nil {
		return fmt.Errorf("error navegando a artículo: %w", err)
	}

	// Esperar a que se cargue completamente (páginas con JS pueden tardar más)
	time.Sleep(3 * time.Second)
	logger.Debug("Esperando estabilidad después de navegar", "url", articleURL)
	if err := rodClient.WaitForStable(2 * time.Second); err != nil {
		logger.Debug("Página no se estabilizó completamente, continuando", "error", err)
	}

	// Extraer título
	title := ""
	for _, sel := range c.profile.TitleSelectors {
		logger.Debug("Intentando extraer título", "selector", sel, "url", articleURL)
		text, err := rodClient.ExtractText(sel)
		if err == nil && text != "" {
			title = text
			logger.Debug("Título extraído exitosamente", "title", title, "selector", sel)
			break
		} else {
			logger.Debug("No se pudo extraer título con selector", "selector", sel, "error", err)
		}
	}

	if title == "" {
		logger.Debug("Artículo sin título válido", "url", articleURL)
		return fmt.Errorf("no se pudo extraer título")
	}

	// Extraer fecha
	date := ""
	for _, sel := range c.profile.DateSelectors {
		logger.Debug("Intentando extraer fecha", "selector", sel)
		text, err := rodClient.ExtractText(sel)
		if err == nil && text != "" {
			date = text
			logger.Debug("Fecha extraída", "date", date)
			break
		}
	}

	// Extraer cuerpo
	body := ""
	for _, sel := range c.profile.BodySelectors {
		logger.Debug("Intentando extraer cuerpo", "selector", sel)
		texts, err := rodClient.ExtractTexts(sel)
		if err == nil && len(texts) > 0 {
			// Eliminar duplicados manteniendo el orden
			uniqueTexts := removeDuplicateParagraphs(texts)
			body = strings.Join(uniqueTexts, "\n")
			logger.Debug("Cuerpo extraído", "paragraphs_original", len(texts), "paragraphs_unique", len(uniqueTexts), "body_length", len(body))
			break
		} else {
			logger.Debug("No se pudo extraer cuerpo con selector", "selector", sel, "error", err)
		}
	}

	if body == "" {
		logger.Debug("Artículo sin cuerpo válido", "url", articleURL)
		return fmt.Errorf("no se pudo extraer cuerpo")
	}

	// Validar contenido mínimo
	if len(strings.TrimSpace(title)) == 0 || len(strings.TrimSpace(body)) < 50 {
		logger.Debug("Artículo descartado (contenido insuficiente)", "title", title, "body_length", len(body))
		return fmt.Errorf("contenido insuficiente")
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
			logger.Debug("Artículo descartado (página de búsqueda sin resultados)", "title", title, "indicator", indicator)
			return fmt.Errorf("página de búsqueda sin resultados")
		}
	}

	// Validar keyword match si está habilitado
	if c.profile.RequireKeywordMatch && keyword != "" {
		fullText := strings.ToLower(title + " " + body)
		kw := strings.ToLower(keyword)
		if !strings.Contains(fullText, kw) {
			logger.Debug("Artículo descartado (no contiene keyword completa)", "keyword", keyword, "title", title)
			return fmt.Errorf("no contiene keyword")
		}
	}

	// Crear artículo
	article := &domain.Article{
		Title:  strings.TrimSpace(title),
		Text:   body,
		Date:   strings.TrimSpace(date),
		URL:    articleURL,
		Source: c.SourceName(),
	}
	article.SetHash()

	// No incrementar contador aquí, se incrementará cuando se confirme el guardado
	c.countMu.Lock()
	currentCount := c.articleCount
	c.countMu.Unlock()

	logger.Info("Artículo extraído exitosamente con Rod",
		"title", title,
		"url", article.URL,
		"count", fmt.Sprintf("%d/%d", currentCount, c.maxArticles))

	articlesChan <- article
	return nil
}

// detectRequiresJS detecta si un sitio requiere JavaScript intentando con Colly primero
func (c *GenericCrawler) detectRequiresJS(
	collyCollector *colly.Collector,
	searchURL string,
	logger Logger,
) (bool, error) {
	// Si está explícitamente configurado, usar ese valor
	if c.profile.RequiresJS {
		return true, nil
	}

	logger.Debug("Auto-detectando si requiere JavaScript", "url", searchURL)

	// Intentar cargar la página con Colly
	var htmlContent string
	var foundElements bool

	collyCollector.OnResponse(func(r *colly.Response) {
		htmlContent = string(r.Body)
	})

	collyCollector.OnHTML("body", func(e *colly.HTMLElement) {
		// Verificar si los selectores encuentran elementos
		for _, sel := range c.profile.ArticleLinkSelectors {
			count := e.DOM.Find(sel).Length()
			if count > 0 {
				foundElements = true
				logger.Debug("Elementos encontrados con Colly, no requiere JS", "selector", sel, "count", count)
				return
			}
		}
	})

	if err := collyCollector.Visit(searchURL); err != nil {
		return false, fmt.Errorf("error visitando URL para detección: %w", err)
	}

	collyCollector.Wait()

	// Si no encontramos elementos y el HTML es pequeño o no contiene los selectores esperados
	if !foundElements {
		// Verificar si el HTML contiene indicadores de que el contenido se carga con JS
		htmlLower := strings.ToLower(htmlContent)
		jsIndicators := []string{
			"#resultdata",
			"queryly",
			"react-root",
			"vue-app",
			"ng-app",
			"data-react",
			"__next",
		}

		for _, indicator := range jsIndicators {
			if strings.Contains(htmlLower, indicator) {
				logger.Info("Auto-detección: sitio requiere JavaScript", "indicator", indicator)
				return true, nil
			}
		}

		// Si el HTML es muy pequeño, probablemente requiere JS
		if len(htmlContent) < 10000 {
			logger.Info("Auto-detección: HTML pequeño, probablemente requiere JS", "size", len(htmlContent))
			return true, nil
		}
	}

	return false, nil
}
