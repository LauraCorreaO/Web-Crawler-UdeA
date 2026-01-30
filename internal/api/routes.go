package api

import (
	"crawler/internal/api/handlers"

	"github.com/gin-gonic/gin"
)

// SetupRoutes configura todas las rutas de la API
func SetupRoutes(
	router *gin.Engine,
	crawlerHandler *handlers.CrawlerHandler,
	cleanHandler *handlers.CleanHandler,
	semanticHandler *handlers.SemanticHandler,
	sentimentHandler *handlers.SentimentHandler,
	impactHandler *handlers.ImpactHandler,
	healthHandler *handlers.HealthHandler,
) {
	// Health checks
	router.GET("/health", healthHandler.Health)
	router.GET("/status", healthHandler.Status)

	// Endpoints para crawlers
	router.POST("/crawl/eltiempo", crawlerHandler.CrawlElTiempo)
	router.POST("/crawl/elcolombiano", crawlerHandler.CrawlElColombiano)
	router.POST("/crawl/elespectador", crawlerHandler.CrawlElEspectador)
	router.POST("/crawl/both", crawlerHandler.CrawlAll)
	router.POST("/crawl/udea", crawlerHandler.CrawlUdeA)
	router.POST("/crawl/semana", crawlerHandler.CrawlSemana)
	router.POST("/crawl/infobae", crawlerHandler.CrawlInfobae)
	router.POST("/crawl/teleantioquia", crawlerHandler.CrawlTeleantioquia)
	router.POST("/crawl/larepublica", crawlerHandler.CrawlLaRepublica)
	router.POST("/crawl/caracol", crawlerHandler.CrawlCaracol)
	router.POST("/crawl/bluradio", crawlerHandler.CrawlBluRadio)
	// Endpoints para limpieza
	router.POST("/clean/articles", cleanHandler.CleanAllArticles)

	// Endpoints para extracción semántica
	router.POST("/extract/semantic", semanticHandler.ExtractAllSemanticInfo)
	router.POST("/extract/semantic/source", semanticHandler.ExtractBySource)
	router.POST("/extract/semantic/theme", semanticHandler.ExtractByTheme)
	router.POST("/extract/semantic/single", semanticHandler.ExtractSemanticSingle)
	router.GET("/articles/random", semanticHandler.GetRandomArticle)

	// Rutas de análisis de sentimiento
	router.GET("/sentiment/articles", sentimentHandler.GetArticlesBySentiment)
	router.GET("/sentiment/stats", sentimentHandler.GetSentimentStats)
	router.POST("/sentiment/analyze", sentimentHandler.AnalyzeAllSentiments)

	// Rutas de Impact Score
	router.GET("/impact/top", impactHandler.GetTopImpactArticles)
	router.GET("/impact/stats", impactHandler.GetImpactStats)
	router.POST("/impact/calculate", impactHandler.CalculateAllImpactScores)

	// Información de la API
	router.GET("/", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"api":     "Web Crawler API",
			"version": "2.0.0",
			"endpoints": gin.H{
				"health":             "GET /health",
				"status":             "GET /status",
				"crawl_eltiempo":     "POST /crawl/eltiempo",
				"crawl_elcolombiano": "POST /crawl/elcolombiano",
				"crawl_elespectador": "POST /crawl/elespectador",
				"crawl_all":          "POST /crawl/both",
				"clean_articles":     "POST /clean/articles",
				"extract_semantic":   "POST /extract/semantic",
				"analyze_sentiment":  "POST /sentiment/analyze",
				"calculate_impact":   "POST /impact/calculate",
			},
			"description": "Envía un JSON con { \"keyword\": \"tu búsqueda\" }",
		})
	})
}
