package handlers

import (
	"context"
	"crawler/internal/service/crawler"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// CrawlerHandler maneja las peticiones relacionadas con crawling
type CrawlerHandler struct {
	crawlerService *crawler.CrawlerService
	profileLoader  *crawler.ProfileLoader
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

// NewCrawlerHandler crea una nueva instancia del handler de crawler
func NewCrawlerHandler(
	crawlerService *crawler.CrawlerService,
	logger Logger,
) *CrawlerHandler {
	return &CrawlerHandler{
		crawlerService: crawlerService,
		profileLoader:  crawler.NewProfileLoader(),
		logger:         logger,
	}
}

// CrawlRequest representa la petición de crawling
type CrawlRequest struct {
	Keyword string `json:"keyword" binding:"required"`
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
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()

		crawlerImpl := crawler.NewElTiempoCrawler(300)
		result, err := h.crawlerService.CrawlWebsite(ctx, req.Keyword, crawlerImpl)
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
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()

		crawlerImpl := crawler.NewElColombianoCrawler(300)
		result, err := h.crawlerService.CrawlWebsite(ctx, req.Keyword, crawlerImpl)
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

		crawlerImpl := crawler.NewElEspectadorCrawler(300)
		result, err := h.crawlerService.CrawlWebsite(ctx, req.Keyword, crawlerImpl)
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

		var wg sync.WaitGroup

		crawlers := []struct {
			name string
			impl crawler.WebsiteCrawler
		}{
			{"El Tiempo", crawler.NewElTiempoCrawler(300)},
			{"El Colombiano", crawler.NewElColombianoCrawler(300)},
			{"El Espectador", crawler.NewElEspectadorCrawler(300)},
		}

		for _, cr := range crawlers {
			wg.Add(1)
			go func(cr crawler.WebsiteCrawler) {
				defer wg.Done()
				result, err := h.crawlerService.CrawlWebsite(ctx, req.Keyword, cr)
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

// CrawlGenericRequest representa la petición para crawler genérico
type CrawlGenericRequest struct {
	Keyword     string                 `json:"keyword" binding:"required"`
	Profile     map[string]interface{} `json:"profile" binding:"required"`
	MaxArticles int                    `json:"max_articles,omitempty"`
}

// CrawlGeneric inicia el crawling usando un perfil genérico
func (h *CrawlerHandler) CrawlGeneric(c *gin.Context) {
	var req CrawlGenericRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Faltan campos requeridos: 'keyword' y 'profile'",
		})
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

	// Cargar perfil desde el mapa
	profile, err := h.profileLoader.LoadProfileFromMap(req.Profile)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Error cargando perfil: %v", err),
		})
		return
	}

	maxArticles := req.MaxArticles
	if maxArticles <= 0 {
		maxArticles = profile.MaxArticles
		if maxArticles <= 0 {
			maxArticles = 300
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": "Iniciando crawler genérico",
		"source":  profile.Name,
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()

		genericCrawler := crawler.NewGenericCrawler(profile, maxArticles)
		result, err := h.crawlerService.CrawlWebsite(ctx, req.Keyword, genericCrawler)
		if err != nil {
			h.logger.Error("Error en crawling genérico", err, "source", profile.Name)
			return
		}

		h.logger.Info("Crawling genérico completado",
			"source", result.Source,
			"found", result.TotalFound,
			"saved", result.TotalSaved)
	}()
}
