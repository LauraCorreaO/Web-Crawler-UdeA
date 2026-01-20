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

// BluRadioCrawler implementa el crawler para BluRadio
type BluRadioCrawler struct {
	maxArticles int
	maxPages    int

	visited   map[string]bool
	visitedMu sync.Mutex
}

// NewBluRadioCrawler crea una nueva instancia del crawler de BluRadio
func NewBluRadioCrawler(maxArticles int, maxPages int) *BluRadioCrawler {
	return &BluRadioCrawler{
		maxArticles: maxArticles,
		maxPages:    maxPages,
		visited:     make(map[string]bool),
	}
}

func (c *BluRadioCrawler) reset() {
	c.visitedMu.Lock()
	defer c.visitedMu.Unlock()
	c.visited = make(map[string]bool)
}

func (c *BluRadioCrawler) SourceName() string {
	return "BluRadio"
}

func (c *BluRadioCrawler) AllowedDomains() []string {
	return []string{"www.bluradio.com", "bluradio.com"}
}

func (c *BluRadioCrawler) BuildSearchURL(keyword string) string {
	return "https://www.bluradio.com/busqueda?q=" + strings.ReplaceAll(keyword, " ", "+")
}

// tryClickButton intenta hacer clic en un botón con múltiples estrategias
func (c *BluRadioCrawler) tryClickButton(page *rod.Page, selector string, logger Logger) bool {
	elements, err := page.Timeout(2 * time.Second).Elements(selector)
	if err != nil || len(elements) == 0 {
		return false
	}

	for _, button := range elements {
		// Verificar si el botón existe en el DOM y está visible
		visible, err := button.Visible()
		if err != nil || !visible {
			continue
		}

		// Verificar si el botón está deshabilitado
		disabled, _ := button.Attribute("disabled")
		if disabled != nil {
			continue
		}

		// Scroll al botón
		err = button.ScrollIntoView()
		if err != nil {
			continue
		}
		time.Sleep(500 * time.Millisecond)

		// Estrategia 1: Click usando JavaScript (más confiable)
		clicked, err := button.Eval(`(el) => {
			if (el && typeof el.click === 'function' && !el.disabled) {
				el.click();
				return true;
			}
			return false;
		}`)
		if err == nil && clicked.Value.Bool() {
			logger.Info("✓ Clic en botón 'Ver más' (JS)", "selector", selector)
			return true
		}

		// Estrategia 2: Click usando Rod
		err = button.Click(proto.InputMouseButtonLeft, 1)
		if err == nil {
			logger.Info("✓ Clic en botón 'Ver más' (Rod)", "selector", selector)
			return true
		}

		// Estrategia 3: Simular evento de click
		_, err = button.Eval(`(el) => {
			if (el) {
				const event = new MouseEvent('click', {
					view: window,
					bubbles: true,
					cancelable: true
				});
				el.dispatchEvent(event);
			}
		}`)
		if err == nil {
			logger.Info("✓ Clic en botón 'Ver más' (Event)", "selector", selector)
			return true
		}
	}

	return false
}

// GetArticleURLsWithRod obtiene las URLs de artículos usando Rod con scroll infinito
func (c *BluRadioCrawler) GetArticleURLsWithRod(keyword string, logger Logger) ([]string, error) {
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
	logger.Info("Iniciando navegador Rod para scroll infinito", "url", searchURL)

	// Crear página
	page := browser.MustPage(searchURL)
	defer page.MustClose()

	// Esperar a que cargue la página inicial
	page.MustWaitLoad()
	time.Sleep(2 * time.Second)

	clickCount := 0
	maxClicks := c.maxPages
	consecutiveNoNewArticles := 0
	maxConsecutiveNoNew := 3

	for clickCount < maxClicks && len(allArticleURLs) < c.maxArticles {
		logger.Info("Iteración de scroll", "clic", clickCount+1, "artículos_actuales", len(allArticleURLs))

		// Extraer artículos actuales de la página
		html := page.MustHTML()
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
		if err != nil {
			logger.Error("Error parseando HTML", err)
			break
		}

		previousCount := len(allArticleURLs)

		// Extraer URLs de artículos
		doc.Find("ul.SearchResultsModule-results a").Each(func(i int, s *goquery.Selection) {
			href, exists := s.Attr("href")
			if !exists {
				return
			}

			if strings.HasPrefix(href, "/") {
				href = "https://www.bluradio.com" + href
			}

			if !strings.Contains(href, "bluradio.com") {
				return
			}

			c.visitedMu.Lock()
			if !c.visited[href] {
				c.visited[href] = true
				allArticleURLs = append(allArticleURLs, href)
			}
			c.visitedMu.Unlock()
		})

		newArticlesFound := len(allArticleURLs) - previousCount
		logger.Info("Artículos nuevos encontrados", "nuevos", newArticlesFound, "total", len(allArticleURLs))

		// Si no se encontraron nuevos artículos, incrementar contador
		if newArticlesFound == 0 {
			consecutiveNoNewArticles++
			if consecutiveNoNewArticles >= maxConsecutiveNoNew {
				logger.Info("No se encontraron más artículos nuevos, finalizando")
				break
			}
		} else {
			consecutiveNoNewArticles = 0
		}

		// Si ya tenemos suficientes artículos, parar
		if len(allArticleURLs) >= c.maxArticles {
			logger.Info("Se alcanzó el máximo de artículos", "total", len(allArticleURLs))
			break
		}

		// Scroll progresivo hacia abajo
		for i := 0; i < 3; i++ {
			_, err = page.Eval(`() => {
				window.scrollTo({
					top: document.body.scrollHeight,
					behavior: 'smooth'
				});
			}`)
			if err != nil {
				page.Mouse.Scroll(0, 2000, 5)
			}
			time.Sleep(500 * time.Millisecond)
		}

		time.Sleep(1 * time.Second)

		// Buscar y hacer clic en el botón "Ver más"
		verMasSelectors := []string{
			"div.SearchResultsModule-nextPage a",
			"a.load-more",
			".ver-mas",
			".cargar-mas",
			"a.analisisSect:not(.disabled)",
			"button[type='button']:has-text('Ver más')",
			"a:has-text('Ver más')",
			"button:has-text('Cargar más')",
		}

		buttonClicked := false
		for _, selector := range verMasSelectors {
			if c.tryClickButton(page, selector, logger) {
				buttonClicked = true
				clickCount++
				time.Sleep(3 * time.Second)
				break
			}
		}

		// Si no se pudo hacer clic, verificar si hay más contenido
		if !buttonClicked {
			logger.Info("No se encontró botón 'Ver más' clickeable")

			// Verificar si el botón existe pero está deshabilitado o no disponible
			hasButton := false
			for _, selector := range verMasSelectors {
				elements, err := page.Timeout(1 * time.Second).Elements(selector)
				if err == nil && len(elements) > 0 {
					hasButton = true
					break
				}
			}

			if !hasButton {
				logger.Info("No hay más botones de carga, se alcanzó el final del contenido")
				break
			}

			// Si el botón existe pero no se puede hacer clic, hacer scroll adicional
			logger.Info("Botón encontrado pero no clickeable, intentando scroll adicional")
			for i := 0; i < 5; i++ {
				_, err := page.Eval(`() => {
					window.scrollTo({
						top: document.body.scrollHeight,
						behavior: 'smooth'
					});
				}`)
				if err != nil {
					page.Mouse.Scroll(0, 3000, 5)
				}
				time.Sleep(800 * time.Millisecond)
			}

			time.Sleep(2 * time.Second)

			// Intentar una vez más después del scroll
			for _, selector := range verMasSelectors {
				if c.tryClickButton(page, selector, logger) {
					buttonClicked = true
					clickCount++
					time.Sleep(3 * time.Second)
					break
				}
			}

			// Si aún no se pudo hacer clic, probablemente llegamos al final
			if !buttonClicked {
				logger.Info("No se pudo cargar más contenido después del scroll, finalizando")
				break
			}
		}
	}

	logger.Info("Recolección de URLs completada",
		"total_urls", len(allArticleURLs),
		"clics_realizados", clickCount)

	return allArticleURLs, nil
}

func (c *BluRadioCrawler) SetupCallbacks(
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
	logger.Info("Iniciando recolección de URLs con Rod (scroll infinito)")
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
			"h1.ArticlePage-headline",
			"h1.article-title",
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
			"div.ArticlePage-dateModified",
			"time",
			".publish-date",
			".article-date",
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
			"div.RichTextArticleBody p",
			"article p",
			".article-body p",
			".article-content p",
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
			logger.Debug("Artículo descartado (sin título o contenido)", "url", e.Request.URL.String())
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
			normalizedText := strings.ReplaceAll(lowerText, ".", "")
			normalizedTitle := strings.ReplaceAll(lowerTitle, ".", "")
			fullText := normalizedTitle + " " + normalizedText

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
