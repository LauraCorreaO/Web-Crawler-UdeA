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

		// Usar constructor con páginas personalizadas
		// maxArticles: 400, maxPages: 20
		crawlerImpl := crawler.NewElEspectadorCrawlerWithPages(400, 40)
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

func (h *CrawlerHandler) CrawlUdeA(c *gin.Context) {
	// Para UdeA, el keyword es opcional ya que no se usa
	type UdeACrawlRequest struct {
		Keyword     string `json:"keyword,omitempty"` // Opcional para UdeA
		MustContain string `json:"mustContain,omitempty"`
	}

	var req UdeACrawlRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "error al procesar la petición"})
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
		"message": "Iniciando crawler de la Universidad de Antioquia",
		"source":  "Universidad de Antioquia",
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Hour)
		defer cancel()

		// Añadir filtro mustContain al contexto
		ctxWithFilter := context.WithValue(ctx, crawler.MustContainContextKey, req.MustContain)

		// Crear crawler UdeA
		crawlerImpl := crawler.NewUdeACrawler(4000)

		result, err := h.crawlerService.CrawlWebsite(ctxWithFilter, req.Keyword, crawlerImpl)
		if err != nil {
			h.logger.Error("Error en crawling UdeA", err)
			return
		}

		h.logger.Info("Crawling UdeA completado",
			"source", result.Source,
			"found", result.TotalFound,
			"saved", result.TotalSaved)
	}()
}

// CrawlSemana inicia el crawling de Semana
func (h *CrawlerHandler) CrawlSemana(c *gin.Context) {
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
		"message": "Iniciando crawler de Semana",
		"source":  "Semana",
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()

		// añadir el filtro en el contexto para que el crawler (o el servicio) lo use
		ctxWithFilter := context.WithValue(ctx, crawler.MustContainContextKey, req.MustContain)

		crawlerImpl := crawler.NewSemanaCrawler(1300, 67)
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

// CrawlInfobae inicia el crawling de Infobae
func (h *CrawlerHandler) CrawlInfobae(c *gin.Context) {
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
		"message": "Iniciando crawler de Infobae",
		"source":  "Infobae",
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()

		// añadir el filtro en el contexto para que el crawler (o el servicio) lo use
		ctxWithFilter := context.WithValue(ctx, crawler.MustContainContextKey, req.MustContain)

		crawlerImpl := crawler.NewInfobaeCrawler(2500, 67)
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

// CrawlTeleantioquia inicia el crawling de Teleantioquia
func (h *CrawlerHandler) CrawlTeleantioquia(c *gin.Context) {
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
		"message": "Iniciando crawler de Teleantioquia",
		"source":  "Infobae",
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()

		// añadir el filtro en el contexto para que el crawler (o el servicio) lo use
		ctxWithFilter := context.WithValue(ctx, crawler.MustContainContextKey, req.MustContain)

		crawlerImpl := crawler.NewTeleantioquiaCrawler(2500, 1000)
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

func (h *CrawlerHandler) CrawlLaRepublica(c *gin.Context) {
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
		"message": "Iniciando crawler de La Republica",
		"source":  "La Republica",
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()

		// añadir el filtro en el contexto para que el crawler (o el servicio) lo use
		ctxWithFilter := context.WithValue(ctx, crawler.MustContainContextKey, req.MustContain)

		crawlerImpl := crawler.NewLaRepublicaCrawler(2500, 1000)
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

func (h *CrawlerHandler) CrawlCaracol(c *gin.Context) {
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
		"message": "Iniciando crawler de Caracol",
		"source":  "Caracol",
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()

		// añadir el filtro en el contexto para que el crawler (o el servicio) lo use
		ctxWithFilter := context.WithValue(ctx, crawler.MustContainContextKey, req.MustContain)

		crawlerImpl := crawler.NewCaracolCrawler(2500, 1000)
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

func (h *CrawlerHandler) CrawlBluRadio(c *gin.Context) {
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
		"message": "Iniciando crawler de BlueRadio",
		"source":  "BlueRadio",
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()

		// añadir el filtro en el contexto para que el crawler (o el servicio) lo use
		ctxWithFilter := context.WithValue(ctx, crawler.MustContainContextKey, req.MustContain)

		crawlerImpl := crawler.NewBluRadioCrawler(2500, 1000)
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
