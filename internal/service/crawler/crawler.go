package crawler

import (
	"context"
	"crawler/internal/config"
	"crawler/internal/domain"
	"crawler/internal/repository"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gocolly/colly/v2"
)

// Define la clave para el contexto de mustContain
type CtxKey string

const MustContainContextKey CtxKey = "mustContain"

// ParseMustContainValue convierte el valor de mustContain (puede ser string con comas o sin) en un slice de palabras
// Si contiene comas, las divide por comas; si no, divide por espacios
// Retorna un slice de palabras en minúsculas y trimmed, normalizadas (sin puntos extras)
func ParseMustContainValue(v interface{}) []string {
	if v == nil {
		return []string{}
	}

	str, ok := v.(string)
	if !ok {
		return []string{}
	}

	str = strings.TrimSpace(str)
	if str == "" {
		return []string{}
	}

	var words []string

	// Si contiene comas, dividir por comas
	if strings.Contains(str, ",") {
		parts := strings.Split(str, ",")
		for _, part := range parts {
			word := normalizeWord(part)
			if word != "" {
				words = append(words, word)
			}
		}
	} else {
		// Si no, dividir por espacios
		parts := strings.Fields(str)
		for _, part := range parts {
			word := normalizeWord(part)
			if word != "" && len(word) > 1 { // Evitar palabras de 1 carácter
				words = append(words, word)
			}
		}
	}

	return words
}

// normalizeWord normaliza una palabra removiendo puntos extras y convirtiendo a minúsculas
func normalizeWord(word string) string {
	word = strings.TrimSpace(word)
	// Convertir a minúsculas
	word = strings.ToLower(word)
	// Remover puntos múltiples (pero mantener espacios para frases)
	word = strings.ReplaceAll(word, ".", "")
	// Remover espacios múltiples
	word = strings.Join(strings.Fields(word), " ")
	return word
}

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

	// Canal para recibir artículos extraídos, más grande para evitar backpressure
	articlesChan := make(chan *domain.Article, 1000)

	var wg sync.WaitGroup
	var mu sync.Mutex

	// Workers de guardado (pool)
	saveWorkers := 4
	wg.Add(saveWorkers)

	for i := 0; i < saveWorkers; i++ {
		go func(workerID int) {
			defer wg.Done()

			for article := range articlesChan {
				if article == nil {
					continue
				}

				mu.Lock()
				result.TotalFound++
				mu.Unlock()

				if err := s.articleRepo.SaveOrUpdate(ctx, article); err != nil {
					s.logger.Error(
						"Error guardando artículo",
						err,
						"url", article.URL,
						"title", article.Title,
						"worker", workerID,
					)

					mu.Lock()
					result.Errors = append(
						result.Errors,
						fmt.Errorf("error guardando %s: %w", article.URL, err),
					)
					mu.Unlock()
					continue
				}

				mu.Lock()
				result.TotalSaved++
				mu.Unlock()

				s.logger.Info(
					"Artículo guardado",
					"title", article.Title,
					"source", article.Source,
					"worker", workerID,
				)
			}
		}(i)
	}

	// 🔹 Crawling
	err := s.crawlWithColly(
		ctx,
		crawlerImpl,
		articlesChan,
		keyword,
		searchURL,
		result,
		startTime,
	)

	// 🔹 Cerrar canal y esperar workers
	close(articlesChan)
	wg.Wait()

	if err != nil {
		return result, err
	}

	result.Duration = time.Since(startTime)
	s.logger.Info(
		"Crawling completado",
		"source", result.Source,
		"found", result.TotalFound,
		"saved", result.TotalSaved,
		"duration", result.Duration,
	)

	return result, nil
}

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
	crawlerImpl.SetupCallbacks(ctx, c, articlesChan, keyword, s.logger)

	// Manejar errores de redirección y 404
	c.OnError(func(r *colly.Response, err error) {
		s.logger.Error("Error en request", err,
			"url", r.Request.URL.String(),
			"status", r.StatusCode)
	})

	// Verificar si el crawler maneja su propia paginación
	shouldVisit := true
	if paginationCrawler, ok := crawlerImpl.(WebsiteCrawlerWithPagination); ok {
		shouldVisit = paginationCrawler.ShouldVisitInitialURL()
	}

	// Solo visitar la URL inicial si el crawler lo requiere
	if shouldVisit {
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
	} else {
		s.logger.Info("Crawler maneja su propia paginación, omitiendo visita inicial")
	}

	// Si el crawler maneja su propia paginación, esperar a que termine
	if paginationCrawler, ok := crawlerImpl.(WebsiteCrawlerWithPagination); ok {
		if !paginationCrawler.ShouldVisitInitialURL() {
			// Esperar a que la paginación termine
			paginationCrawler.WaitForCompletion()
		}
	}

	c.Wait()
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
	SetupCallbacks(ctx context.Context, c *colly.Collector, articlesChan chan<- *domain.Article, keyword string, logger Logger)
}

// WebsiteCrawlerWithPagination es una interfaz opcional para crawlers que manejan su propia paginación
type WebsiteCrawlerWithPagination interface {
	WebsiteCrawler
	// ShouldVisitInitialURL indica si el servicio debe visitar la URL inicial
	// Retorna false si el crawler maneja su propia paginación internamente
	ShouldVisitInitialURL() bool
	// WaitForCompletion espera a que el crawler termine su trabajo
	WaitForCompletion()
}
