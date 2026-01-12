package handlers

import (
	"context"
	"crawler/internal/repository"
	"crawler/internal/service/sentiment"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// SentimentHandler maneja las peticiones relacionadas con análisis de sentimiento
type SentimentHandler struct {
	sentimentService *sentiment.SentimentService
	sentimentRepo    repository.SentimentAnalysisRepository
	logger           Logger
	mu               sync.Mutex
	isAnalyzing      bool
}

// NewSentimentHandler crea una nueva instancia del handler de sentimiento
func NewSentimentHandler(
	sentimentService *sentiment.SentimentService,
	sentimentRepo repository.SentimentAnalysisRepository,
	logger Logger,
) *SentimentHandler {
	return &SentimentHandler{
		sentimentService: sentimentService,
		sentimentRepo:    sentimentRepo,
		logger:           logger,
	}
}

// AnalyzeRequest representa la petición de análisis de sentimiento
type AnalyzeRequest struct {
	Source string `json:"source"`
}

// AnalyzeAllSentiments inicia el análisis de sentimiento de todos los artículos
func (h *SentimentHandler) AnalyzeAllSentiments(c *gin.Context) {
	h.AnalyzeSentimentsBySource(c)
}

// AnalyzeSentimentsBySource inicia el análisis de sentimiento de artículos filtrados por periódico
// Acepta source desde body o query parameter (prioridad: body > query)
func (h *SentimentHandler) AnalyzeSentimentsBySource(c *gin.Context) {
	var req AnalyzeRequest
	source := ""
	
	// Intentar leer desde body
	if err := c.ShouldBindJSON(&req); err == nil {
		source = strings.TrimSpace(req.Source)
	}
	
	// Si no hay source en body, intentar desde query parameter
	if source == "" {
		source = strings.TrimSpace(c.Query("source"))
	}

	h.mu.Lock()
	if h.isAnalyzing {
		h.mu.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un proceso de análisis en ejecución",
		})
		return
	}
	h.isAnalyzing = true
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		h.isAnalyzing = false
		h.mu.Unlock()
	}()

	message := "Iniciando análisis de sentimiento de artículos"
	if source != "" {
		message = fmt.Sprintf("Iniciando análisis de sentimiento de artículos de %s", source)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": message,
		"source":  source,
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()

		result, err := h.sentimentService.AnalyzeBySource(ctx, source)
		if err != nil {
			h.logger.Error("Error durante el análisis de sentimiento", err, "source", source)
			return
		}

		h.logger.Info("Análisis de sentimiento completado",
			"source", source,
			"processed", result.TotalProcessed,
			"analyzed", result.TotalAnalyzed,
			"errors", len(result.Errors))
	}()
}

// GetSentimentStats obtiene estadísticas de sentimiento
func (h *SentimentHandler) GetSentimentStats(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stats, err := h.sentimentRepo.GetSentimentStats(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   stats,
	})
}

// GetArticlesBySentiment obtiene análisis de sentimiento filtrados por sentimiento
func (h *SentimentHandler) GetArticlesBySentiment(c *gin.Context) {
	sentiment := c.Query("sentiment")
	if sentiment == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Parámetro 'sentiment' requerido (positive/negative/neutral)",
		})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	analyses, err := h.sentimentRepo.FindBySentiment(ctx, sentiment, 100)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":    "success",
		"sentiment": sentiment,
		"count":     len(analyses),
		"data":      analyses,
	})
}
