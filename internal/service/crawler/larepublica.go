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

// LaRepublicaCrawler implementa el crawler para La Republica
type LaRepublicaCrawler struct {
	maxArticles int
	maxPages    int

	visited   map[string]bool
	visitedMu sync.Mutex
}

// NewLaRepublicaCrawler crea una nueva instancia del crawler de La Republica
func NewLaRepublicaCrawler(maxArticles int, maxPages int) *LaRepublicaCrawler {
	return &LaRepublicaCrawler{
		maxArticles: maxArticles,
		maxPages:    maxPages,
		visited:     make(map[string]bool),
	}
}

func (c *LaRepublicaCrawler) reset() {
	c.visitedMu.Lock()
	defer c.visitedMu.Unlock()
	c.visited = make(map[string]bool)
}

func (c *LaRepublicaCrawler) SourceName() string {
	return "La Republica"
}

func (c *LaRepublicaCrawler) AllowedDomains() []string {
	return []string{"www.larepublica.co", "larepublica.co"}
}

func (c *LaRepublicaCrawler) BuildSearchURL(keyword string) string {
	return "https://www.larepublica.co/buscar?term=" + strings.ReplaceAll(keyword, " ", "+")
}

// GetArticleURLsWithRod obtiene las URLs de artículos usando Rod con scroll infinito
func (c *LaRepublicaCrawler) GetArticleURLsWithRod(keyword string, logger Logger) ([]string, error) {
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
	maxClicks := c.maxPages // Usar maxPages como número máximo de clics en "Ver más"
	consecutiveNoNewArticles := 0
	maxConsecutiveNoNew := 3 // Si 3 veces seguidas no hay nuevos artículos, parar

	for clickCount < maxClicks && len(allArticleURLs) < c.maxArticles {
		logger.Info("Iteración de scroll", "clic", clickCount+1, "artículos_actuales", len(allArticleURLs))

		// Extraer artículos actuales de la página
		html := page.MustHTML()
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
		if err != nil {
			logger.Error("Error parseando HTML", err)
			break
		}

		// Contar artículos antes de extraer
		previousCount := len(allArticleURLs)

		// Extraer URLs de artículos
		// Ajusta este selector según la estructura real de La República
		doc.Find("div.result-list a, article a, .search-result a").Each(func(i int, s *goquery.Selection) {
			href, exists := s.Attr("href")
			if !exists {
				return
			}

			// Convertir a URL absoluta si es necesario
			if strings.HasPrefix(href, "/") {
				href = "https://www.larepublica.co" + href
			}

			// Filtrar solo URLs de artículos válidos
			if !strings.Contains(href, "larepublica.co") {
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

		// Hacer scroll hacia abajo para cargar más contenido
		// Método alternativo: obtener altura y hacer scroll
		_, err = page.Eval(`() => {
			window.scrollTo({
				top: document.body.scrollHeight,
				behavior: 'smooth'
			});
		}`)
		if err != nil {
			// Si falla, intentar con método directo
			page.Mouse.Scroll(0, 5000, 10)
		}
		time.Sleep(1 * time.Second)

		// Buscar y hacer clic en el botón "Ver más" / "Cargar más"
		// Ajusta estos selectores según el botón real de La República
		verMasSelectors := []string{
			"button.load-more",
			"a.load-more",
			".ver-mas",
			".cargar-mas",
			"a.analisisSect:not(.disabled)",
			"button:has-text('Ver más')",
			"a:has-text('Ver más')",
			"button:has-text('Cargar más')",
		}

		buttonClicked := false
		for _, selector := range verMasSelectors {
			elements, err := page.Timeout(3 * time.Second).Elements(selector)
			if err != nil || len(elements) == 0 {
				continue
			}

			// Intentar con cada elemento encontrado
			for _, button := range elements {
				// Verificar si el botón está visible
				visible, err := button.Visible()
				if err != nil || !visible {
					continue
				}

				// Hacer scroll hasta el botón de forma más agresiva
				err = button.ScrollIntoView()
				if err != nil {
					continue
				}
				time.Sleep(1 * time.Second)

				// Verificar de nuevo si está visible después del scroll
				visible, err = button.Visible()
				if err != nil || !visible {
					continue
				}

				// Intentar hacer clic usando diferentes métodos
				// Método 1: Click estándar
				err = button.Click(proto.InputMouseButtonLeft, 1)
				if err == nil {
					logger.Info("✓ Clic en botón 'Ver más'", "selector", selector)
					buttonClicked = true
					clickCount++
					time.Sleep(3 * time.Second)
					break
				}

				// Método 2: Click usando JavaScript si el método 1 falla
				_, err = button.Eval(`(el) => el.click()`)
				if err == nil {
					logger.Info("✓ Clic en botón 'Ver más' (JS)", "selector", selector)
					buttonClicked = true
					clickCount++
					time.Sleep(3 * time.Second)
					break
				}

				logger.Error("Error haciendo clic en botón", err, "selector", selector)
			}

			if buttonClicked {
				break
			}
		}

		// Si no se pudo hacer clic en ningún botón, intentar solo con scroll
		if !buttonClicked {
			logger.Info("No se encontró botón 'Ver más' clickeable, intentando scroll adicional")

			// Hacer múltiples scrolls progresivos
			for i := 0; i < 5; i++ {
				_, err := page.Eval(`() => {
					window.scrollTo({
						top: document.body.scrollHeight,
						behavior: 'smooth'
					});
				}`)
				if err != nil {
					// Fallback: usar mouse scroll
					page.Mouse.Scroll(0, 3000, 5)
				}
				time.Sleep(800 * time.Millisecond)
			}

			// Esperar a que potencialmente cargue contenido
			time.Sleep(2 * time.Second)

			// Verificar si ahora aparece el botón después del scroll
			hasMoreContent := false
			for _, selector := range verMasSelectors {
				elements, err := page.Timeout(2 * time.Second).Elements(selector)
				if err == nil && len(elements) > 0 {
					for _, elem := range elements {
						visible, err := elem.Visible()
						if err == nil && visible {
							hasMoreContent = true
							break
						}
					}
					if hasMoreContent {
						break
					}
				}
			}

			if !hasMoreContent {
				logger.Info("No se encontró más contenido para cargar después del scroll")
				break
			}
		}
	}

	logger.Info("Recolección de URLs completada",
		"total_urls", len(allArticleURLs),
		"clics_realizados", clickCount)

	return allArticleURLs, nil
}

func (c *LaRepublicaCrawler) SetupCallbacks(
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
			"h2 span",
			"h1.title",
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
			"span.date",
			"time",
			".publish-date",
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
			"div.html-content p",
			"article p",
			".article-body p",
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
