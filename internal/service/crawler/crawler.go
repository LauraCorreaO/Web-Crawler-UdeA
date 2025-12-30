package crawler

import (
	"context"
	"crawler/internal/config"
	"crawler/internal/domain"
	"crawler/internal/repository"
	"crawler/pkg/browser"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gocolly/colly/v2"
)

// CrawlerService orquesta el proceso de crawling
type CrawlerService struct {
	articleRepo   repository.ArticleRepository
	logger        Logger
	config        CrawlerConfig
	browserConfig config.BrowserConfig
}

// Logger interface para logging
type Logger interface {
	Info(msg string, args ...interface{})
	Error(msg string, err error, args ...interface{})
	Debug(msg string, args ...interface{})
}

// CrawlerConfig contiene la configuración del crawler
type CrawlerConfig struct {
	UserAgent      string
	MaxParallel    int
	Delay          time.Duration
	MaxArticles    int
	Timeout        time.Duration
	AllowedDomains []string
}

// CrawlResult contiene el resultado de un proceso de crawling
type CrawlResult struct {
	Source     string
	TotalFound int
	TotalSaved int
	Errors     []error
	Duration   time.Duration
}

// NewCrawlerService crea una nueva instancia del servicio de crawler
func NewCrawlerService(
	articleRepo repository.ArticleRepository,
	logger Logger,
	config CrawlerConfig,
	browserConfig config.BrowserConfig,
) *CrawlerService {
	return &CrawlerService{
		articleRepo:   articleRepo,
		logger:        logger,
		config:        config,
		browserConfig: browserConfig,
	}
}

// CrawlWebsite es el método genérico que orquesta el crawling
func (s *CrawlerService) CrawlWebsite(
	ctx context.Context,
	keyword string,
	crawlerImpl WebsiteCrawler,
) (*CrawlResult, error) {
	startTime := time.Now()
	result := &CrawlResult{
		Source: crawlerImpl.SourceName(),
		Errors: []error{},
	}

	searchURL := crawlerImpl.BuildSearchURL(keyword)
	s.logger.Info("Iniciando crawling", "url", searchURL, "source", crawlerImpl.SourceName())

	// Verificar si es GenericCrawler y si requiere JS
	genericCrawler, isGeneric := crawlerImpl.(*GenericCrawler)
	requiresJS := false
	waitTime := s.browserConfig.WaitTime

	if isGeneric {
		// Verificar si requiere JS explícitamente o auto-detectar
		if genericCrawler.profile.RequiresJS {
			requiresJS = true
			s.logger.Info("Sitio configurado para usar JavaScript", "source", crawlerImpl.SourceName())
		} else {
			// Auto-detección: intentar con Colly primero
			c := s.createCollector(crawlerImpl.AllowedDomains())
			detected, err := genericCrawler.detectRequiresJS(c, searchURL, s.logger)
			if err != nil {
				s.logger.Error("Error en auto-detección, usando Colly por defecto", err)
			} else {
				requiresJS = detected
				if requiresJS {
					s.logger.Info("Auto-detección: sitio requiere JavaScript, usando Rod", "source", crawlerImpl.SourceName())
				}
			}
		}

		// Usar waitTime del perfil si está configurado
		if genericCrawler.profile.JSWaitTime > 0 {
			waitTime = time.Duration(genericCrawler.profile.JSWaitTime) * time.Second
		}
	}

	// Canal para recibir artículos extraídos
	articlesChan := make(chan *domain.Article, 100)
	// Canal para confirmar que un artículo se guardó exitosamente
	savedChan := make(chan bool, 100)
	var wg sync.WaitGroup
	var mu sync.Mutex

	// Goroutine para guardar artículos
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(savedChan)
		for article := range articlesChan {
			if article == nil {
				continue
			}

			mu.Lock()
			result.TotalFound++
			mu.Unlock()

			// Intentar guardar
			if err := s.articleRepo.SaveOrUpdate(ctx, article); err != nil {
				s.logger.Error("Error guardando artículo", err, "url", article.URL, "title", article.Title)
				mu.Lock()
				result.Errors = append(result.Errors, fmt.Errorf("error guardando %s: %w", article.URL, err))
				mu.Unlock()
				// Enviar false para indicar que no se guardó
				savedChan <- false
				continue
			}

			mu.Lock()
			result.TotalSaved++
			mu.Unlock()

			s.logger.Info("Artículo guardado", "title", article.Title, "source", article.Source)
			// Enviar true para indicar que se guardó exitosamente
			savedChan <- true
		}
	}()

	// Goroutine para escuchar confirmaciones de guardado y actualizar contador del crawler
	// Solo para GenericCrawler que necesita el contador
	if isGeneric {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for saved := range savedChan {
				if saved {
					// Solo incrementar contador si se guardó exitosamente
					genericCrawler.countMu.Lock()
					genericCrawler.articleCount++
					genericCrawler.countMu.Unlock()
				}
			}
		}()
	}

	// Usar Rod si requiere JS, sino usar Colly
	var err error
	if requiresJS && isGeneric {
		err = s.crawlWithRod(ctx, genericCrawler, articlesChan, keyword, waitTime, result, startTime)
	} else {
		// Usar Colly (método tradicional)
		err = s.crawlWithColly(ctx, crawlerImpl, articlesChan, keyword, searchURL, result, startTime)
	}

	// Esperar a que termine la goroutine de guardado
	close(articlesChan)
	wg.Wait()

	if err != nil {
		return result, err
	}

	result.Duration = time.Since(startTime)
	s.logger.Info("Crawling completado",
		"source", result.Source,
		"found", result.TotalFound,
		"saved", result.TotalSaved,
		"duration", result.Duration)

	return result, nil
}

// crawlWithColly realiza crawling usando Colly
func (s *CrawlerService) crawlWithColly(
	ctx context.Context,
	crawlerImpl WebsiteCrawler,
	articlesChan chan<- *domain.Article,
	keyword string,
	searchURL string,
	result *CrawlResult,
	startTime time.Time,
) error {
	// Crear collector de Colly
	c := s.createCollector(crawlerImpl.AllowedDomains())

	// Configurar callbacks del crawler específico
	crawlerImpl.SetupCallbacks(c, articlesChan, keyword, s.logger)

	// Manejar errores de redirección y 404
	c.OnError(func(r *colly.Response, err error) {
		s.logger.Error("Error en request", err,
			"url", r.Request.URL.String(),
			"status", r.StatusCode)
	})

	// Verificar si es GenericCrawler y si tiene paginación configurada
	// Si tiene paginación (max_pages > 1), la paginación se maneja en SetupCallbacks
	// y no necesitamos visitar la URL inicial aquí
	genericCrawler, isGeneric := crawlerImpl.(*GenericCrawler)
	shouldVisitInitial := true
	if isGeneric && genericCrawler.profile.MaxPages > 1 {
		// La paginación se maneja en SetupCallbacks, no visitar URL inicial aquí
		shouldVisitInitial = false
		s.logger.Debug("Paginación configurada, la primera página se visitará desde SetupCallbacks", "max_pages", genericCrawler.profile.MaxPages)
	}

	if shouldVisitInitial {
		if err := c.Visit(searchURL); err != nil {
			// Si es un error de redirección, intentar con la URL sin www o viceversa
			if strings.Contains(err.Error(), "Not Found") || strings.Contains(err.Error(), "404") {
				// Intentar con variante del dominio
				altURL := searchURL
				if strings.Contains(searchURL, "www.") {
					altURL = strings.Replace(searchURL, "www.", "", 1)
				} else {
					// Insertar www después de https://
					altURL = strings.Replace(searchURL, "https://", "https://www.", 1)
				}
				s.logger.Info("Intentando URL alternativa", "original", searchURL, "alternativa", altURL)
				if err2 := c.Visit(altURL); err2 != nil {
					return fmt.Errorf("error visitando URL inicial y alternativa: %w (original: %s, alternativa: %s)", err2, searchURL, altURL)
				}
			} else {
				return fmt.Errorf("error visitando URL inicial: %w", err)
			}
		}
	}

	c.Wait()
	return nil
}

// crawlWithRod realiza crawling usando Rod
func (s *CrawlerService) crawlWithRod(
	ctx context.Context,
	genericCrawler *GenericCrawler,
	articlesChan chan<- *domain.Article,
	keyword string,
	waitTime time.Duration,
	result *CrawlResult,
	startTime time.Time,
) error {
	// Crear cliente Rod
	rodClient, err := browser.NewRodClient(s.browserConfig.Timeout, s.logger)
	if err != nil {
		return fmt.Errorf("error creando cliente Rod: %w", err)
	}
	defer rodClient.Close()

	// Realizar crawling con Rod
	if err := genericCrawler.CrawlWithRod(rodClient, articlesChan, keyword, s.logger, waitTime); err != nil {
		return fmt.Errorf("error en crawling con Rod: %w", err)
	}

	return nil
}

// createCollector crea y configura un collector de Colly
func (s *CrawlerService) createCollector(allowedDomains []string) *colly.Collector {
	// Normalizar dominios: agregar variantes con y sin www
	normalizedDomains := make([]string, 0, len(allowedDomains)*2)
	for _, domain := range allowedDomains {
		domainLower := strings.ToLower(domain)
		normalizedDomains = append(normalizedDomains, domainLower)

		// Agregar variante sin www si tiene www
		if strings.HasPrefix(domainLower, "www.") {
			normalizedDomains = append(normalizedDomains, strings.TrimPrefix(domainLower, "www."))
		} else {
			// Agregar variante con www si no tiene
			normalizedDomains = append(normalizedDomains, "www."+domainLower)
		}
	}

	c := colly.NewCollector(
		colly.AllowedDomains(normalizedDomains...),
		colly.UserAgent(s.config.UserAgent),
	)

	c.Limit(&colly.LimitRule{
		DomainGlob:  "*",
		Parallelism: s.config.MaxParallel,
		RandomDelay: s.config.Delay,
	})

	c.SetRequestTimeout(s.config.Timeout)

	return c
}

// WebsiteCrawler define la interfaz que deben implementar los crawlers específicos
type WebsiteCrawler interface {
	// SourceName retorna el nombre de la fuente
	SourceName() string

	// AllowedDomains retorna los dominios permitidos
	AllowedDomains() []string

	// BuildSearchURL construye la URL de búsqueda
	BuildSearchURL(keyword string) string

	// SetupCallbacks configura los callbacks de Colly para extraer artículos
	SetupCallbacks(c *colly.Collector, articlesChan chan<- *domain.Article, keyword string, logger Logger)
}
