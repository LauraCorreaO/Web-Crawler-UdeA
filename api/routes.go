package api

import "github.com/gin-gonic/gin"

// SetupRoutes configura todas las rutas de la API
func SetupRoutes(router *gin.Engine) {
	// Health checks
	router.GET("/health", HealthHandler)
	router.GET("/status", StatusHandler)

	// Endpoints para crawlers
	router.POST("/crawl/eltiempo", CrawlElTiempoHandler)
	router.POST("/crawl/elcolombiano", CrawlElColombanoHandler)
	router.POST("/crawl/elespectador", CrawlElEspectadorHandler)
	router.POST("/crawl/both", CrawlBothHandler)

	// Endpoints para limpieza
	router.POST("/clean/articles", CleanArticlesHandler)

	// Endpoints para extracción semántica
	router.POST("/extract/semantic", ExtractSemanticHandler)
	router.POST("/extract/semantic-only", ExtractSemanticOnlyHandler)

	// Endpoints para pruebas Gemini
	router.POST("/extract/semantic/single", ExtractSemanticSingleHandler)
	router.GET("/articles/random", GetRandomArticleHandler)

	// Rutas de análisis de sentimiento
	router.GET("/sentiment/articles", GetArticlesBySentimentHandler) // ?sentiment=positive o ?sentiment=negative
	router.GET("/sentiment/stats", GetSentimentStatsHandler)

	// Rutas de Impact Score
	router.GET("/impact/top", GetTopImpactArticlesHandler) // ?limit=10&score_type=total
	router.GET("/impact/stats", GetImpactStatsHandler)
	router.POST("/impact/calculate", CalculateImpactHandler)

	// Información de la API
	router.GET("/", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"api":     "Web Crawler API",
			"version": "1.0.0",
			"endpoints": gin.H{
				"health":             "GET /health",
				"status":             "GET /status",
				"crawl_eltiempo":     "POST /crawl/eltiempo",
				"crawl_elcolombiano": "POST /crawl/elcolombiano",
				"crawl_both":         "POST /crawl/both",
				"clean_articles":     "POST /clean/articles",
				"extract_semantic":   "POST /extract/semantic",
			},
			"description": "Envía un JSON con { \"keyword\": \"tu búsqueda\" }",
		})
	})
}
