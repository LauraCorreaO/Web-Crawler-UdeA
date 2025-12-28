package crawler

import (
	"context"
	"crawler/internal/domain"
	"crawler/internal/repository"
	"fmt"
	"sync"
	"time"

	"github.com/gocolly/colly/v2"
)

// CrawlerService orquesta el proceso de crawling
type CrawlerService struct {
	articleRepo repository.ArticleRepository
	logger      Logger
	config      CrawlerConfig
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
) *CrawlerService {
	return &CrawlerService{
		articleRepo: articleRepo,
		logger:      logger,
		config:      config,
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
		Errors:  []error{},
	}

	// Crear collector de Colly
	c := s.createCollector(crawlerImpl.AllowedDomains())
	
	// Canal para recibir artículos extraídos
	articlesChan := make(chan *domain.Article, 100)
	var wg sync.WaitGroup
	var mu sync.Mutex
	
	// Goroutine para guardar artículos
	wg.Add(1)
	go func() {
		defer wg.Done()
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
				continue
			}
			
			mu.Lock()
			result.TotalSaved++
			mu.Unlock()
			
			s.logger.Info("Artículo guardado", "title", article.Title, "source", article.Source)
		}
	}()
	
	// Configurar callbacks del crawler específico
	crawlerImpl.SetupCallbacks(c, articlesChan, keyword, s.logger)
	
	// Iniciar crawling
	searchURL := crawlerImpl.BuildSearchURL(keyword)
	s.logger.Info("Iniciando crawling", "url", searchURL, "source", crawlerImpl.SourceName())
	
	if err := c.Visit(searchURL); err != nil {
		return result, fmt.Errorf("error visitando URL inicial: %w", err)
	}
	
	c.Wait()
	close(articlesChan)
	wg.Wait()
	
	result.Duration = time.Since(startTime)
	s.logger.Info("Crawling completado",
		"source", result.Source,
		"found", result.TotalFound,
		"saved", result.TotalSaved,
		"duration", result.Duration)
	
	return result, nil
}

// createCollector crea y configura un collector de Colly
func (s *CrawlerService) createCollector(allowedDomains []string) *colly.Collector {
	c := colly.NewCollector(
		colly.AllowedDomains(allowedDomains...),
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

