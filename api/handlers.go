package api

import (
	"context"
	"crawler/ai"
	"crawler/db"
	"crawler/sites"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var crawlerMutex sync.Mutex
var isCrawling bool

type CrawlRequest struct {
	Keyword string `json:"keyword" binding:"required"`
}

type CrawlResponse struct {
	Status    string `json:"status"`
	Message   string `json:"message"`
	Articles  int    `json:"articles_found"`
	Saved     int    `json:"articles_saved"`
	Source    string `json:"source"`
	Timestamp string `json:"timestamp"`
}

type ExtractSemanticRequest struct {
	Text string `json:"text" binding:"required"`
}

type ExtractSemanticByIDRequest struct {
	ContentHash string `json:"content_hash" binding:"required"`
}

func CrawlElTiempoHandler(c *gin.Context) {
	var req CrawlRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "falta el campo 'keyword'"})
		return
	}

	crawlerMutex.Lock()
	if isCrawling {
		crawlerMutex.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un crawler en ejecución. Espera a que termine.",
		})
		return
	}
	isCrawling = true
	crawlerMutex.Unlock()

	defer func() {
		crawlerMutex.Lock()
		isCrawling = false
		crawlerMutex.Unlock()
	}()

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": fmt.Sprintf("Iniciando crawler de El Tiempo con keyword: %s", req.Keyword),
		"source":  "El Tiempo",
	})

	go func() {
		fmt.Println("Iniciando crawler de El Tiempo...")
		articles := sites.CrawlElTiempo(req.Keyword)
		fmt.Printf("El Tiempo: %d artículos encontrados\n", len(articles))

		saved := sites.SaveArticles(articles)
		fmt.Printf("El Tiempo: %d artículos guardados en MongoDB\n", saved)
	}()
}

func CrawlElColombanoHandler(c *gin.Context) {
	var req CrawlRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Falta el campo 'keyword'"})
		return
	}

	crawlerMutex.Lock()
	if isCrawling {
		crawlerMutex.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un crawler en ejecución. Espera a que termine.",
		})
		return
	}
	isCrawling = true
	crawlerMutex.Unlock()

	defer func() {
		crawlerMutex.Lock()
		isCrawling = false
		crawlerMutex.Unlock()
	}()

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": fmt.Sprintf("Iniciando crawler de El Colombiano con keyword: %s", req.Keyword),
		"source":  "El Colombiano",
	})

	go func() {
		fmt.Println("Iniciando crawler de El Colombiano...")
		articles := sites.CrawlElColombiano(req.Keyword)
		fmt.Printf("El Colombiano: %d artículos encontrados\n", len(articles))
	}()
}

func CrawlElEspectadorHandler(c *gin.Context) {
	var req CrawlRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Falta el campo 'keyword'"})
		return
	}

	crawlerMutex.Lock()
	if isCrawling {
		crawlerMutex.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un crawler en ejecución. Espera a que termine.",
		})
		return
	}
	isCrawling = true
	crawlerMutex.Unlock()

	defer func() {
		crawlerMutex.Lock()
		isCrawling = false
		crawlerMutex.Unlock()
	}()

	// Respuesta inmediata
	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": fmt.Sprintf("Iniciando crawler de El Espectador con keyword: %s", req.Keyword),
		"source":  "El Espectador",
	})

	// Ejecutar en segundo plano
	go func() {
		fmt.Println("Iniciando crawler de El Espectador...")
		articles := sites.CrawlElEspectador(req.Keyword)

		fmt.Printf("El Espectador: %d artículos extraídos\n", len(articles))
		saved := sites.SaveArticles(articles)
		fmt.Printf("El Espectador: %d artículos guardados en MongoDB\n", saved)
	}()
}

func CrawlBothHandler(c *gin.Context) {
	var req CrawlRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Falta el campo 'keyword'"})
		return
	}

	crawlerMutex.Lock()
	if isCrawling {
		crawlerMutex.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un crawler en ejecución. Espera a que termine.",
		})
		return
	}
	isCrawling = true
	crawlerMutex.Unlock()

	defer func() {
		crawlerMutex.Lock()
		isCrawling = false
		crawlerMutex.Unlock()
	}()

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": fmt.Sprintf("Iniciando crawlers de ambos medios con keyword: %s", req.Keyword),
	})

	go func() {
		var wg sync.WaitGroup

		wg.Add(1)
		go func() {
			defer wg.Done()
			fmt.Println("Iniciando crawler de El Tiempo...")
			articles := sites.CrawlElTiempo(req.Keyword)
			fmt.Printf("El Tiempo: %d artículos encontrados\n", len(articles))
			saved := sites.SaveArticles(articles)
			fmt.Printf("El Tiempo: %d artículos guardados\n", saved)
		}()

		wg.Add(1)
		go func() {
			defer wg.Done()
			fmt.Println("Iniciando crawler de El Colombiano...")
			articles := sites.CrawlElColombiano(req.Keyword)
			fmt.Printf("El Colombiano: %d artículos encontrados\n", len(articles))
		}()

		wg.Wait()
		fmt.Println("Todos los crawlers finalizaron")
	}()
}

func HealthHandler(c *gin.Context) {
	crawlerMutex.Lock()
	status := "idle"
	if isCrawling {
		status = "crawling"
	}
	crawlerMutex.Unlock()

	c.JSON(http.StatusOK, gin.H{
		"status":  "ok",
		"message": "API funcionando correctamente",
		"crawler": status,
	})
}

func StatusHandler(c *gin.Context) {
	err := db.Connect()
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"status":   "error",
			"database": "desconectado",
			"message":  err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "ok",
		"database": "conectado",
		"message":  "MongoDB está accesible",
	})
}

func CleanArticlesHandler(c *gin.Context) {
	crawlerMutex.Lock()
	if isCrawling {
		crawlerMutex.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un proceso en ejecución. Espera a que termine.",
		})
		return
	}
	isCrawling = true
	crawlerMutex.Unlock()

	defer func() {
		crawlerMutex.Lock()
		isCrawling = false
		crawlerMutex.Unlock()
	}()

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": "Iniciando proceso de limpieza de artículos...",
	})

	go func() {
		fmt.Println("Iniciando limpieza de artículos...")
		cleaned, duplicates, err := sites.CleanAllArticles()

		if err != nil {
			fmt.Printf("Error durante la limpieza: %v\n", err)
			return
		}

		fmt.Printf("Limpieza completada:\n")
		fmt.Printf("  - Artículos limpiados y guardados: %d\n", cleaned)
		fmt.Printf("  - Duplicados omitidos: %d\n", duplicates)
	}()
}

func ExtractSemanticHandler(c *gin.Context) {
	crawlerMutex.Lock()
	if isCrawling {
		crawlerMutex.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un proceso en ejecución. Espera a que termine.",
		})
		return
	}
	isCrawling = true
	crawlerMutex.Unlock()

	defer func() {
		crawlerMutex.Lock()
		isCrawling = false
		crawlerMutex.Unlock()
	}()

	var req struct {
		APIKey string `json:"api_key"`
	}
	if err := c.ShouldBindJSON(&req); err == nil && req.APIKey != "" {
		if err := ai.InitGemini(req.APIKey); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": fmt.Sprintf("Error inicializando Gemini: %v", err),
			})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": "Iniciando extracción semántica de artículos...",
	})

	go func() {
		fmt.Println("Iniciando extracción semántica...")
		processed, errors, err := sites.ExtractAllSemanticInfo()

		if err != nil {
			fmt.Printf("Error durante la extracción semántica: %v\n", err)
			return
		}

		fmt.Printf("Extracción semántica completada:\n")
		fmt.Printf("  - Artículos procesados: %d\n", processed)
		fmt.Printf("  - Errores: %d\n", errors)

		// === START: calcular y guardar ImpactScore para todos los artículos ===
		fmt.Println("Iniciando cálculo de Impact Scores...")
		collection := db.GetCollection("semantic_articles")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		// Obtener todos los artículos semánticos
		cursor, err := collection.Find(ctx, bson.M{})
		if err != nil {
			fmt.Printf("Error obteniendo artículos: %v\n", err)
			return
		}
		defer cursor.Close(ctx)

		impactCalculated := 0
		impactErrors := 0

		for cursor.Next(ctx) {
			var semantic sites.SemanticArticle
			if err := cursor.Decode(&semantic); err != nil {
				fmt.Printf("Error decodificando artículo: %v\n", err)
				impactErrors++
				continue
			}

			// Calcular ImpactScore
			impact := sites.CalculateImpactScore(semantic)

			// Actualizar documento con el ImpactScore
			update := bson.M{
				"$set": bson.M{
					"impact_score": impact,
					"ImpactScore":  impact,
					"updated_at":   time.Now(),
				},
			}

			_, err = collection.UpdateOne(ctx, bson.M{"content_hash": semantic.ContentHash}, update)
			if err != nil {
				fmt.Printf("Error guardando impact_score para %s: %v\n", semantic.ContentHash, err)
				impactErrors++
				continue
			}

			impactCalculated++
		}

		fmt.Printf("Cálculo de Impact Scores completado:\n")
		fmt.Printf("  - Scores calculados: %d\n", impactCalculated)
		fmt.Printf("  - Errores: %d\n", impactErrors)
		// === END: calcular y guardar ImpactScore ===
	}()
}

// ExtractSemanticOnlyHandler ejecuta solamente la extracción semántica (no calcula ImpactScore)
func ExtractSemanticOnlyHandler(c *gin.Context) {
	crawlerMutex.Lock()
	if isCrawling {
		crawlerMutex.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un proceso en ejecución. Espera a que termine.",
		})
		return
	}
	isCrawling = true
	crawlerMutex.Unlock()

	defer func() {
		crawlerMutex.Lock()
		isCrawling = false
		crawlerMutex.Unlock()
	}()

	var req struct {
		APIKey string `json:"api_key"`
	}
	if err := c.ShouldBindJSON(&req); err == nil && req.APIKey != "" {
		if err := ai.InitGemini(req.APIKey); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": fmt.Sprintf("Error inicializando Gemini: %v", err),
			})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": "Iniciando extracción semántica de artículos (solo semantic)...",
	})

	go func() {
		fmt.Println("Iniciando extracción semántica (solo semantic)...")
		processed, errors, err := sites.ExtractAllSemanticInfo()

		if err != nil {
			fmt.Printf("Error durante la extracción semántica: %v\n", err)
			return
		}

		fmt.Printf("Extracción semántica completada:\n")
		fmt.Printf("  - Artículos procesados: %d\n", processed)
		fmt.Printf("  - Errores: %d\n", errors)
	}()
}

// CalculateImpactHandler calcula el ImpactScore para un artículo (por content_hash) o para todos
func CalculateImpactHandler(c *gin.Context) {
	crawlerMutex.Lock()
	if isCrawling {
		crawlerMutex.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un proceso en ejecución. Espera a que termine.",
		})
		return
	}
	isCrawling = true
	crawlerMutex.Unlock()

	defer func() {
		crawlerMutex.Lock()
		isCrawling = false
		crawlerMutex.Unlock()
	}()

	var req struct {
		ContentHash string `json:"content_hash"`
	}
	// Bind but ignore error (allow empty body)
	_ = c.ShouldBindJSON(&req)

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": "Iniciando cálculo de ImpactScore...",
	})

	go func(contentHash string) {
		fmt.Println("Iniciando cálculo de Impact Scores...")
		collection := db.GetCollection("semantic_articles")
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		if contentHash != "" {
			// Calcular para un artículo específico
			var semantic sites.SemanticArticle
			err := collection.FindOne(ctx, bson.M{"content_hash": contentHash}).Decode(&semantic)
			if err != nil {
				fmt.Printf("No se encontró artículo semantic para %s: %v\n", contentHash, err)
				return
			}

			impact := sites.CalculateImpactScore(semantic)

			update := bson.M{"$set": bson.M{"impact_score": impact, "ImpactScore": impact, "updated_at": time.Now()}}
			_, err = collection.UpdateOne(ctx, bson.M{"content_hash": contentHash}, update, options.Update().SetUpsert(true))
			if err != nil {
				fmt.Printf("Error guardando impact_score para %s: %v\n", contentHash, err)
				return
			}

			fmt.Printf("ImpactScore calculado y guardado para %s: %v\n", contentHash, impact.TotalScore)
			return
		}

		// Calcular para todos los artículos
		cursor, err := collection.Find(ctx, bson.M{})
		if err != nil {
			fmt.Printf("Error obteniendo artículos: %v\n", err)
			return
		}
		defer cursor.Close(ctx)

		impactCalculated := 0
		impactErrors := 0

		for cursor.Next(ctx) {
			var semantic sites.SemanticArticle
			if err := cursor.Decode(&semantic); err != nil {
				fmt.Printf("Error decodificando artículo: %v\n", err)
				impactErrors++
				continue
			}

			impact := sites.CalculateImpactScore(semantic)

			update := bson.M{"$set": bson.M{"impact_score": impact, "ImpactScore": impact, "updated_at": time.Now()}}
			_, err = collection.UpdateOne(ctx, bson.M{"content_hash": semantic.ContentHash}, update)
			if err != nil {
				fmt.Printf("Error guardando impact_score para %s: %v\n", semantic.ContentHash, err)
				impactErrors++
				continue
			}

			impactCalculated++
		}

		fmt.Printf("Cálculo de Impact Scores completado:\n")
		fmt.Printf("  - Scores calculados: %d\n", impactCalculated)
		fmt.Printf("  - Errores: %d\n", impactErrors)
	}(req.ContentHash)
}

func ExtractSemanticSingleHandler(c *gin.Context) {
	var req ExtractSemanticByIDRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Falta el campo 'content_hash'",
		})
		return
	}

	fmt.Printf("Buscando artículo con hash: %s\n", req.ContentHash)

	article, err := sites.GetArticleByHash(req.ContentHash)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Artículo no encontrado: %v", err),
		})
		return
	}

	fmt.Println("Extrayendo información semántica...")

	semantic, err := sites.ExtractSemanticInfo(article)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Error extrayendo información: %v", err),
		})
		return
	}

	err = sites.SaveSemanticArticle(semantic)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Error guardando artículo: %v", err),
		})
		return
	}

	// === START: calcular y guardar ImpactScore ===
	fmt.Println("Calculando Impact Score...")
	impact := sites.CalculateImpactScore(semantic)
	semantic.ImpactScore = impact

	collection := db.GetCollection("semantic_articles")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	update := bson.M{
		"$set": bson.M{
			"impact_score": impact,
			"ImpactScore":  impact,
			"updated_at":   time.Now(),
		},
	}

	_, err = collection.UpdateOne(ctx, bson.M{"content_hash": semantic.ContentHash}, update, options.Update().SetUpsert(true))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "no se pudo guardar impact_score: " + err.Error()})
		return
	}
	// === END: calcular y guardar ImpactScore ===

	fmt.Println("Artículo procesado exitosamente")

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Artículo procesado exitosamente",
		"data":    semantic,
	})
}

func GetRandomArticleHandler(c *gin.Context) {
	article, err := sites.GetRandomArticle()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Error obteniendo artículo: %v", err),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data": gin.H{
			"content_hash": article.ContentHash,
			"title":        article.Title,
			"url":          article.URL,
			"source":       article.Source,
			"date":         article.Date,
			"text_preview": article.Text[:min(200, len(article.Text))] + "...",
		},
	})
}

// GetArticlesBySentimentHandler endpoint para filtrar por sentimiento
func GetArticlesBySentimentHandler(c *gin.Context) {
	sentiment := c.Query("sentiment") // positive, negative, neutral

	if sentiment == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Parámetro 'sentiment' requerido (positive/negative/neutral)",
		})
		return
	}

	articles, err := sites.GetArticlesBySentiment(sentiment)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Error obteniendo artículos: %v", err),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"sentiment": sentiment,
		"count":     len(articles),
		"data":      articles,
	})
}

// GetSentimentStatsHandler endpoint para estadísticas de sentimiento
func GetSentimentStatsHandler(c *gin.Context) {
	stats, err := sites.GetSentimentStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Error obteniendo estadísticas: %v", err),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   stats,
	})
}

// GetTopImpactArticlesHandler obtiene artículos con mayor impacto
func GetTopImpactArticlesHandler(c *gin.Context) {
	limit := 10
	if limitParam := c.Query("limit"); limitParam != "" {
		fmt.Sscanf(limitParam, "%d", &limit)
	}

	scoreType := c.Query("score_type") // "total" o "iis"
	if scoreType == "" {
		scoreType = "total"
	}

	articles, err := sites.GetTopImpactArticles(limit, scoreType)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Error obteniendo artículos: %v", err),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     "success",
		"score_type": scoreType,
		"count":      len(articles),
		"data":       articles,
	})
}

// GetImpactStatsHandler obtiene estadísticas de impacto
func GetImpactStatsHandler(c *gin.Context) {
	stats, err := sites.GetImpactStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Error obteniendo estadísticas: %v", err),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   stats,
	})
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
