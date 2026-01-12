package handlers

import (
	"context"
	"crawler/internal/service/crawler"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// CrawlerHandler maneja las peticiones relacionadas con crawling
type CrawlerHandler struct {
	crawlerService *crawler.CrawlerService
	logger         Logger
	mu             sync.Mutex
	isCrawling     bool
}

// Logger interface para logging
type Logger interface {
	Info(msg string, args ...interface{})
	Error(msg string, err error, args ...interface{})
	Debug(msg string, args ...interface{})
}

// CrawlRequest representa la petición de crawling
type CrawlRequest struct {
	Keyword     string `json:"keyword" binding:"required"`
	MustContain string `json:"mustContain,omitempty"` // palabra que debe contener el artículo (opcional)
}

// NewCrawlerHandler crea una nueva instancia del handler de crawler
func NewCrawlerHandler(
	crawlerService *crawler.CrawlerService,
	logger Logger,
) *CrawlerHandler {
	return &CrawlerHandler{
		crawlerService: crawlerService,
		logger:         logger,
	}
}

// CrawlElTiempo inicia el crawling de El Tiempo
func (h *CrawlerHandler) CrawlElTiempo(c *gin.Context) {
	var req CrawlRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "falta el campo 'keyword'"})
		return
	}

	h.mu.Lock()
	if h.isCrawling {
		h.mu.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un crawler en ejecución",
		})
		return
	}
	h.isCrawling = true
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		h.isCrawling = false
		h.mu.Unlock()
	}()

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": "Iniciando crawler de El Tiempo",
		"source":  "El Tiempo",
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()

		// añadir el filtro en el contexto para que el crawler (o el servicio) lo use
		ctxWithFilter := context.WithValue(ctx, crawler.MustContainContextKey, req.MustContain)

		crawlerImpl := crawler.NewElTiempoCrawler(1300, 67)
		result, err := h.crawlerService.CrawlWebsite(ctxWithFilter, req.Keyword, crawlerImpl)
		if err != nil {
			h.logger.Error("Error en crawling", err)
			return
		}

		h.logger.Info("Crawling completado",
			"source", result.Source,
			"found", result.TotalFound,
			"saved", result.TotalSaved)
	}()
}

// CrawlElColombiano inicia el crawling de El Colombiano
func (h *CrawlerHandler) CrawlElColombiano(c *gin.Context) {
	var req CrawlRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "falta el campo 'keyword'"})
		return
	}

	h.mu.Lock()
	if h.isCrawling {
		h.mu.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un crawler en ejecución",
		})
		return
	}
	h.isCrawling = true
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		h.isCrawling = false
		h.mu.Unlock()
	}()

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": "Iniciando crawler de El Colombiano",
		"source":  "El Colombiano",
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Hour)
		defer cancel()

		// Añadir el filtro en el contexto para que el crawler lo use
		ctxWithFilter := context.WithValue(ctx, crawler.MustContainContextKey, req.MustContain)

		crawlerImpl := crawler.NewElColombianoCrawler(4000)
		result, err := h.crawlerService.CrawlWebsite(ctxWithFilter, req.Keyword, crawlerImpl)
		if err != nil {
			h.logger.Error("Error en crawling", err)
			return
		}

		h.logger.Info("Crawling completado",
			"source", result.Source,
			"found", result.TotalFound,
			"saved", result.TotalSaved)
	}()
}

// CrawlElEspectador inicia el crawling de El Espectador
func (h *CrawlerHandler) CrawlElEspectador(c *gin.Context) {
	var req CrawlRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "falta el campo 'keyword'"})
		return
	}

	h.mu.Lock()
	if h.isCrawling {
		h.mu.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un crawler en ejecución",
		})
		return
	}
	h.isCrawling = true
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		h.isCrawling = false
		h.mu.Unlock()
	}()

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": "Iniciando crawler de El Espectador",
		"source":  "El Espectador",
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()

		// Añadir el filtro en el contexto para que el crawler lo use
		ctxWithFilter := context.WithValue(ctx, crawler.MustContainContextKey, req.MustContain)

		crawlerImpl := crawler.NewElEspectadorCrawler(300)
		result, err := h.crawlerService.CrawlWebsite(ctxWithFilter, req.Keyword, crawlerImpl)
		if err != nil {
			h.logger.Error("Error en crawling", err)
			return
		}

		h.logger.Info("Crawling completado",
			"source", result.Source,
			"found", result.TotalFound,
			"saved", result.TotalSaved)
	}()
}

// CrawlAll inicia el crawling de todos los sitios
func (h *CrawlerHandler) CrawlAll(c *gin.Context) {
	var req CrawlRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "falta el campo 'keyword'"})
		return
	}

	h.mu.Lock()
	if h.isCrawling {
		h.mu.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un crawler en ejecución",
		})
		return
	}
	h.isCrawling = true
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		h.isCrawling = false
		h.mu.Unlock()
	}()

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": "Iniciando crawlers de todos los sitios",
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()

		// Añadir el filtro en el contexto para que los crawlers lo usen
		ctxWithFilter := context.WithValue(ctx, crawler.MustContainContextKey, req.MustContain)

		var wg sync.WaitGroup

		crawlers := []struct {
			name string
			impl crawler.WebsiteCrawler
		}{
			{"El Tiempo", crawler.NewElTiempoCrawler(300, 10)},
			{"El Colombiano", crawler.NewElColombianoCrawler(300)},
			{"El Espectador", crawler.NewElEspectadorCrawler(300)},
		}

		for _, cr := range crawlers {
			wg.Add(1)
			go func(cr crawler.WebsiteCrawler) {
				defer wg.Done()
				result, err := h.crawlerService.CrawlWebsite(ctxWithFilter, req.Keyword, cr)
				if err != nil {
					h.logger.Error("Error en crawling", err, "source", cr.SourceName())
					return
				}
				h.logger.Info("Crawling completado",
					"source", result.Source,
					"found", result.TotalFound,
					"saved", result.TotalSaved)
			}(cr.impl)
		}

		wg.Wait()
		h.logger.Info("Todos los crawlers finalizaron")
	}()
}
