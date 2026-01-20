package crawler

import (
	"context"
	"crawler/internal/domain"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
	"github.com/gocolly/colly/v2"
)

// ElEspectadorCrawler implementa el crawler para El Espectador
// Usa Rod para paginación y Colly para scraping
type ElEspectadorCrawler struct {
	maxArticles     int
	visited         map[string]bool
	visitedMu       sync.Mutex
	articleCount    int
	countMu         sync.Mutex
	maxPages        int
	crawlingDone    chan struct{}
	crawlingStarted bool
	wg              sync.WaitGroup
	articleURLs     []string
	urlsMu          sync.Mutex
}

// NewElEspectadorCrawler crea una nueva instancia del crawler de El Espectador
func NewElEspectadorCrawler(maxArticles int) *ElEspectadorCrawler {
	return &ElEspectadorCrawler{
		maxArticles:  maxArticles,
		visited:      make(map[string]bool),
		articleCount: 0,
		maxPages:     10, // Límite de páginas a visitar (puedes ajustarlo aquí)
		crawlingDone: make(chan struct{}),
		articleURLs:  make([]string, 0),
	}
}

// NewElEspectadorCrawlerWithPages crea un crawler con páginas personalizadas
func NewElEspectadorCrawlerWithPages(maxArticles int, maxPages int) *ElEspectadorCrawler {
	return &ElEspectadorCrawler{
		maxArticles:  maxArticles,
		visited:      make(map[string]bool),
		articleCount: 0,
		maxPages:     maxPages,
		crawlingDone: make(chan struct{}),
		articleURLs:  make([]string, 0),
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

// SetupCallbacks configura los callbacks de Colly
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

	// Iniciar Rod en goroutine para extraer URLs de todas las páginas
	if !c.crawlingStarted {
		c.crawlingStarted = true
		c.wg.Add(1)
		go func() {
			defer c.wg.Done()

			if err := c.extractAllURLsWithRod(ctx, keyword, logger); err != nil {
				logger.Error("Error extrayendo URLs con Rod", err)
				close(c.crawlingDone)
				return
			}

			// Una vez tenemos todas las URLs, visitarlas con Colly
			c.urlsMu.Lock()
			urls := make([]string, len(c.articleURLs))
			copy(urls, c.articleURLs)
			c.urlsMu.Unlock()

			logger.Info("URLs extraídas con Rod, iniciando scraping con Colly", "total", len(urls))

			// Enviar TODAS las URLs a Colly - el callback controlará el límite
			// IMPORTANTE: Marcar como visitadas AQUÍ, no en Rod
			urlsToVisit := 0
			for _, url := range urls {
				c.visitedMu.Lock()
				if c.visited[url] {
					c.visitedMu.Unlock()
					logger.Debug("URL ya procesada, saltando", "url", url)
					continue
				}
				c.visited[url] = true // Marcar AHORA como visitada
				c.visitedMu.Unlock()

				urlsToVisit++
				// Visitar con Colly
				if err := collyCollector.Visit(url); err != nil {
					logger.Debug("Error enviando URL a Colly", "url", url, "error", err)
				}
			}

			logger.Info("Todas las URLs enviadas a Colly", "total", urlsToVisit)

			// Esperar a que Colly termine de procesar
			collyCollector.Wait()

			// Señalar que terminamos
			close(c.crawlingDone)
		}()
	}

	// Callback de Colly para extraer artículos
	collyCollector.OnHTML("body", func(e *colly.HTMLElement) {
		c.countMu.Lock()
		if c.articleCount >= c.maxArticles {
			c.countMu.Unlock()
			return
		}
		c.countMu.Unlock()

		// Extraer título
		title := strings.TrimSpace(e.DOM.Find("h1").First().Text())
		if title == "" {
			logger.Debug("Sin título", "url", e.Request.URL.String())
			return
		}

		// Extraer fecha
		dateSelectors := []string{
			"time[datetime]",
			"span.Date",
			"meta[property='article:published_time']",
		}

		date := ""
		for _, sel := range dateSelectors {
			if sel == "meta[property='article:published_time']" {
				if dt, ok := e.DOM.Find(sel).Attr("content"); ok && dt != "" {
					date = dt
					break
				}
			} else {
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
		}

		// Extraer cuerpo de texto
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
			logger.Debug("Sin contenido", "url", e.Request.URL.String())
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
			logger.Debug("No relevante", "title", title)
			return
		}

		// Crear artículo
		article := &domain.Article{
			Title:  title,
			Text:   text.String(),
			Date:   date,
			URL:    e.Request.URL.String(),
			Source: c.SourceName(),
		}
		article.SetHash()

		// Validar mustContain
		if len(mustContainWords) > 0 {
			normalizedText := strings.ReplaceAll(strings.ToLower(article.Text), ".", "")
			normalizedTitle := strings.ReplaceAll(strings.ToLower(article.Title), ".", "")
			fullText := normalizedTitle + " " + normalizedText

			containsAny := false
			for _, word := range mustContainWords {
				if strings.Contains(fullText, word) {
					containsAny = true
					break
				}
			}

			if !containsAny {
				logger.Debug("No contiene filtro", "mustContain", mustContainWords, "title", title)
				return
			}
		}

		// Verificar límite e incrementar contador
		c.countMu.Lock()
		if c.articleCount >= c.maxArticles {
			c.countMu.Unlock()
			return
		}
		c.articleCount++
		currentCount := c.articleCount
		c.countMu.Unlock()

		logger.Info("Artículo extraído",
			"title", title,
			"url", article.URL,
			"count", fmt.Sprintf("%d/%d", currentCount, c.maxArticles))

		articlesChan <- article
	})

	collyCollector.OnRequest(func(r *colly.Request) {
		logger.Debug("Colly visitando", "url", r.URL.String())
	})

	collyCollector.OnError(func(r *colly.Response, err error) {
		logger.Error("Error en Colly", err, "url", r.Request.URL.String(), "status", r.StatusCode)
	})
}

// extractAllURLsWithRod usa Rod para navegar por todas las páginas y extraer URLs
func (c *ElEspectadorCrawler) extractAllURLsWithRod(
	ctx context.Context,
	keyword string,
	logger Logger,
) error {
	// Inicializar browser sin leakless para evitar bloqueos de antivirus
	path, _ := launcher.LookPath()
	u := launcher.New().
		Bin(path).
		Headless(true).
		Leakless(false).
		NoSandbox(true).
		Set("disable-blink-features", "AutomationControlled").
		MustLaunch()
	browser := rod.New().ControlURL(u).MustConnect()
	defer func() {
		if browser != nil {
			browser.MustClose()
		}
	}()

	searchURL := c.BuildSearchURL(keyword)
	logger.Info("Rod: Extrayendo URLs con paginación", "url", searchURL)

	// Crear página con timeout más largo
	page, err := browser.Timeout(2 * time.Minute).Page(proto.TargetCreateTarget{URL: searchURL})
	if err != nil {
		return fmt.Errorf("error creando página: %w", err)
	}
	defer func() {
		// Cerrar página de forma segura
		if page != nil {
			page.Close()
		}
	}()

	// Esperar a que cargue
	if err := page.Timeout(30 * time.Second).WaitLoad(); err != nil {
		return fmt.Errorf("timeout cargando página inicial: %w", err)
	}
	time.Sleep(3 * time.Second) // Dar tiempo para JS

	currentPage := 1
	totalURLs := 0

	for currentPage <= c.maxPages {
		logger.Info("Rod: Procesando página", "page", currentPage)

		// Dar tiempo para que el contenido se cargue (especialmente después de cambiar de página)
		time.Sleep(2 * time.Second)

		// Extraer URLs de esta página
		urls := c.extractURLsFromCurrentPage(page, logger)

		// Si no encontramos URLs, intentar esperar un poco más y volver a intentar
		if len(urls) == 0 && currentPage > 1 {
			logger.Debug("No se encontraron URLs, esperando más tiempo para recarga de contenido...", "page", currentPage)
			time.Sleep(5 * time.Second)
			urls = c.extractURLsFromCurrentPage(page, logger)
		}

		// Contar URLs únicas antes de agregar
		c.urlsMu.Lock()
		beforeCount := len(c.articleURLs)

		// Agregar solo URLs únicas globalmente
		for _, url := range urls {
			isDuplicate := false
			for _, existing := range c.articleURLs {
				if existing == url {
					isDuplicate = true
					break
				}
			}
			if !isDuplicate {
				c.articleURLs = append(c.articleURLs, url)
			}
		}

		afterCount := len(c.articleURLs)
		totalURLs = afterCount
		newURLs := afterCount - beforeCount
		c.urlsMu.Unlock()

		logger.Info("Rod: URLs extraídas de página",
			"page", currentPage,
			"urlsInPage", len(urls),
			"newUnique", newURLs,
			"totalUnique", totalURLs)

		// Si ya tenemos suficientes URLs, detener
		if totalURLs >= c.maxArticles {
			logger.Info("Rod: Suficientes URLs extraídas", "total", totalURLs)
			break
		}

		// Si no encontramos URLs nuevas, verificar si realmente estamos en la última página
		// Solo romper si no hay URLs Y estamos en la última página según el sitio
		if newURLs == 0 {
			logger.Debug("No se encontraron URLs nuevas, verificando si es la última página...", "page", currentPage)

			// Verificar si estamos en la última página según el atributo max del input
			inputCheck, err := page.Timeout(5 * time.Second).Element(".Pagination-Input")
			if err == nil {
				currentVal, _ := inputCheck.Attribute("value")
				maxVal, _ := inputCheck.Attribute("max")
				if currentVal != nil && maxVal != nil && *currentVal == *maxVal {
					logger.Info("Rod: Última página alcanzada según el sitio", "current", *currentVal, "max", *maxVal)
					break
				}
			}

			// Si no es la última página pero no hay URLs, podría ser un error de carga
			// Intentar continuar de todas formas (el goToNextPage fallará si realmente no hay más)
			logger.Debug("No es la última página, continuando...", "page", currentPage)
		}

		// Intentar ir a siguiente página (solo si no estamos en la última)
		if currentPage >= c.maxPages {
			logger.Info("Rod: Alcanzado límite de páginas configurado", "currentPage", currentPage, "maxPages", c.maxPages)
			break
		}

		hasNext := c.goToNextPage(page, logger)
		if !hasNext {
			logger.Info("Rod: No hay más páginas disponibles", "lastPage", currentPage)
			break
		}

		currentPage++
		logger.Debug("Incrementada página, siguiente iteración será", "nextPage", currentPage)
		time.Sleep(2 * time.Second)
	}

	logger.Info("Rod: Extracción de URLs completada", "totalURLs", totalURLs, "pagesVisited", currentPage)
	return nil
}

// extractURLsFromCurrentPage extrae URLs de la página actual
func (c *ElEspectadorCrawler) extractURLsFromCurrentPage(page *rod.Page, logger Logger) []string {
	urls := []string{}
	seenInPage := make(map[string]bool) // Mapa local para evitar duplicados en esta página

	// Primero intentar extraer del DOM HTML (más confiable para paginación)
	// Buscar enlaces en elementos de artículos
	articleLinks, err := page.Timeout(10 * time.Second).Elements("a[href]")
	if err == nil {
		for _, link := range articleLinks {
			href, err := link.Attribute("href")
			if err != nil || href == nil {
				continue
			}

			urlStr := *href
			// Convertir URLs relativas a absolutas
			if strings.HasPrefix(urlStr, "/") {
				urlStr = "https://www.elespectador.com" + urlStr
			}

			if c.isValidNewsURL(urlStr) {
				if !seenInPage[urlStr] {
					seenInPage[urlStr] = true
					urls = append(urls, urlStr)
				}
			}
		}
	}

	// Si no encontramos URLs en el DOM, intentar del script como fallback
	if len(urls) == 0 {
		scripts, err := page.Timeout(10 * time.Second).Elements("script")
		if err == nil {
			for _, script := range scripts {
				text, err := script.Text()
				if err != nil {
					continue
				}

				if !strings.Contains(text, "Fusion.contentCache") {
					continue
				}

				// Extraer URLs usando regex
				re := regexp.MustCompile(`"canonical_url"\s*:\s*"([^"]+)"`)
				matches := re.FindAllStringSubmatch(text, -1)

				for _, m := range matches {
					if len(m) < 2 {
						continue
					}

					path := m[1]
					fullURL := "https://www.elespectador.com" + path

					if c.isValidNewsURL(fullURL) {
						if !seenInPage[fullURL] {
							seenInPage[fullURL] = true
							urls = append(urls, fullURL)
						}
					}
				}
			}
		}
	}

	return urls
}

// isValidNewsURL valida si una URL es de un artículo válido
func (c *ElEspectadorCrawler) isValidNewsURL(urlStr string) bool {
	rejectedPatterns := []string{
		"/tags/",
		"/buscador/",
		"/autor/",
		"/suscripciones/",
		"/newsletters/",
		"/terminos",
		"/politicas",
	}

	urlLower := strings.ToLower(urlStr)
	for _, pattern := range rejectedPatterns {
		if strings.Contains(urlLower, pattern) {
			return false
		}
	}

	// Debe tener estructura de artículo
	parts := strings.Split(strings.TrimPrefix(urlStr, "https://www.elespectador.com"), "/")
	validParts := 0
	for _, part := range parts {
		if part != "" {
			validParts++
		}
	}

	return validParts >= 2
}

// goToNextPage intenta navegar a la siguiente página
func (c *ElEspectadorCrawler) goToNextPage(page *rod.Page, logger Logger) bool {
	// Obtener el número de página actual ANTES del click
	inputBefore, err := page.Timeout(5 * time.Second).Element(".Pagination-Input")
	if err != nil {
		logger.Debug("No se encontró paginación", "error", err)
		return false
	}

	currentValueBefore, err := inputBefore.Attribute("value")
	if err != nil || currentValueBefore == nil {
		logger.Debug("No se pudo leer página actual")
		return false
	}

	maxValue, err := inputBefore.Attribute("max")
	if err != nil || maxValue == nil {
		logger.Debug("No se pudo leer página máxima", "error", err)
		return false
	}

	logger.Debug("Información de paginación", "currentPage", *currentValueBefore, "maxPages", *maxValue)

	if *currentValueBefore == *maxValue {
		logger.Info("Última página alcanzada", "current", *currentValueBefore, "max", *maxValue)
		return false
	}

	logger.Debug("Antes del click", "pageNumber", *currentValueBefore)

	// Obtener el primer enlace de artículo ANTES del click para comparar después
	firstArticleURL := ""
	articleLinksBefore, err := page.Timeout(5 * time.Second).Elements("a[href]")
	if err == nil && len(articleLinksBefore) > 0 {
		for _, link := range articleLinksBefore {
			href, err := link.Attribute("href")
			if err != nil || href == nil {
				continue
			}
			urlStr := *href
			if strings.HasPrefix(urlStr, "/") {
				urlStr = "https://www.elespectador.com" + urlStr
			}
			if c.isValidNewsURL(urlStr) {
				firstArticleURL = urlStr
				break
			}
		}
	}

	// Buscar botón "siguiente"
	nextButtons, err := page.Timeout(10 * time.Second).Elements(".Pagination-Nav")
	if err != nil || len(nextButtons) < 2 {
		logger.Debug("No se encontraron botones de navegación", "error", err, "buttonsFound", len(nextButtons))
		return false
	}

	// Hacer click en el botón de siguiente
	nextButton := nextButtons[1]

	// Verificar si el botón está visible y habilitado
	// Intentar hacer scroll primero (asegurar que sea visible)
	err = nextButton.ScrollIntoView()
	if err != nil {
		logger.Debug("No se pudo hacer scroll al botón", "error", err)
		// Intentar de todas formas
	}

	time.Sleep(1 * time.Second)

	// Intentar hacer click con timeout más largo
	err = nextButton.Timeout(10*time.Second).Click(proto.InputMouseButtonLeft, 1)
	if err != nil {
		logger.Debug("Error haciendo click en botón siguiente", "error", err)
		// Si el click falla, podría ser que el botón esté deshabilitado o no haya más páginas
		// Verificar el atributo max nuevamente para confirmar
		inputCheck, err2 := page.Timeout(5 * time.Second).Element(".Pagination-Input")
		if err2 == nil {
			currentCheck, _ := inputCheck.Attribute("value")
			maxCheck, _ := inputCheck.Attribute("max")
			if currentCheck != nil && maxCheck != nil {
				logger.Debug("Verificación después de error en click", "current", *currentCheck, "max", *maxCheck)
			}
		}
		return false
	}

	logger.Debug("Click realizado, esperando cambio de página...")

	// Esperar a que el número de página cambie (esto indica que realmente navegó)
	changed := false
	for i := 0; i < 10; i++ { // Intentar hasta 10 veces (10 segundos)
		time.Sleep(1 * time.Second)

		inputAfter, err := page.Timeout(2 * time.Second).Element(".Pagination-Input")
		if err != nil {
			continue
		}

		currentValueAfter, err := inputAfter.Attribute("value")
		if err != nil || currentValueAfter == nil {
			continue
		}

		if *currentValueAfter != *currentValueBefore {
			logger.Debug("Página cambió exitosamente",
				"antes", *currentValueBefore,
				"después", *currentValueAfter)
			changed = true
			break
		}

		logger.Debug("Esperando cambio de página...", "intento", i+1, "currentValue", *currentValueAfter)
	}

	if !changed {
		logger.Debug("La página no cambió después del click")
		return false
	}

	// Hacer scroll hacia arriba para forzar recarga
	page.MustEval(`() => window.scrollTo(0, 0)`)
	time.Sleep(1 * time.Second)

	// Esperar a que el contenido del DOM cambie (esperar a que el primer artículo sea diferente)
	logger.Debug("Esperando actualización del contenido del DOM...")
	contentUpdated := false

	// Esperar hasta que el primer artículo cambie (máximo 15 segundos)
	for i := 0; i < 15; i++ {
		time.Sleep(1 * time.Second)

		articleLinksAfter, err := page.Timeout(5 * time.Second).Elements("a[href]")
		if err == nil {
			for _, link := range articleLinksAfter {
				href, err := link.Attribute("href")
				if err != nil || href == nil {
					continue
				}
				urlStr := *href
				if strings.HasPrefix(urlStr, "/") {
					urlStr = "https://www.elespectador.com" + urlStr
				}
				if c.isValidNewsURL(urlStr) {
					// Si encontramos un artículo válido y es diferente al primero anterior, el contenido cambió
					if urlStr != firstArticleURL && firstArticleURL != "" {
						contentUpdated = true
						logger.Debug("Contenido del DOM actualizado detectado", "intento", i+1, "nuevaURL", urlStr)
						break
					}
					if firstArticleURL == "" {
						// Si no teníamos URL antes, al menos tenemos contenido ahora
						contentUpdated = true
						break
					}
					break
				}
			}
			if contentUpdated {
				break
			}
		}
	}

	if !contentUpdated {
		logger.Debug("No se detectó cambio en el contenido del DOM, esperando tiempo adicional")
		// Dar tiempo adicional por si acaso
		time.Sleep(5 * time.Second)
	} else {
		// Esperar un poco más para asegurar que todo está cargado
		time.Sleep(2 * time.Second)
	}

	logger.Debug("Navegado a siguiente página exitosamente")
	return true
}

// ShouldVisitInitialURL indica que no visitamos la URL inicial con Colly
func (c *ElEspectadorCrawler) ShouldVisitInitialURL() bool {
	return false
}

// WaitForCompletion espera a que termine la extracción de URLs con Rod y el scraping con Colly
func (c *ElEspectadorCrawler) WaitForCompletion() {
	// Esperar a que el goroutine de Rod termine
	c.wg.Wait()
	// Esperar a que la señal de crawlingDone se reciba
	<-c.crawlingDone
}
