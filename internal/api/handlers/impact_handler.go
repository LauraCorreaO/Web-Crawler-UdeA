package handlers

import (
	"context"
	"crawler/internal/repository"
	"crawler/internal/service/impact"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// ImpactHandler maneja las peticiones relacionadas con impact scores
type ImpactHandler struct {
	impactService *impact.ImpactService
	semanticRepo  repository.SemanticArticleRepository
	logger        Logger
	mu            sync.Mutex
	isCalculating bool
}

// NewImpactHandler crea una nueva instancia del handler de impact
func NewImpactHandler(
	impactService *impact.ImpactService,
	semanticRepo repository.SemanticArticleRepository,
	logger Logger,
) *ImpactHandler {
	return &ImpactHandler{
		impactService: impactService,
		semanticRepo:  semanticRepo,
		logger:        logger,
	}
}

// CalculateAllImpactScores calcula los impact scores de todos los artículos
func (h *ImpactHandler) CalculateAllImpactScores(c *gin.Context) {
	h.mu.Lock()
	if h.isCalculating {
		h.mu.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un proceso de cálculo en ejecución",
		})
		return
	}
	h.isCalculating = true
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		h.isCalculating = false
		h.mu.Unlock()
	}()

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": "Iniciando cálculo de impact scores",
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()

		// Obtener artículos sin impact score calculado
		// Usamos FindTopByImpact con un límite alto para obtener todos
		articles, err := h.semanticRepo.FindTopByImpact(ctx, 10000, "total")
		if err != nil {
			h.logger.Error("Error obteniendo artículos para calcular impact score", err)
			return
		}

		calculated := 0
		errors := 0

		for _, article := range articles {
			// Solo calcular si no tiene impact score o está desactualizado
			if article.ImpactScore.CalculatedAt.IsZero() {
				impactScore, err := h.impactService.CalculateImpactScore(ctx, article)
				if err != nil {
					h.logger.Error("Error calculando impact score", err, "hash", article.ContentHash)
					errors++
					continue
				}

				// Actualizar el artículo con el impact score
				if err := h.semanticRepo.UpdateImpactScore(ctx, article.ContentHash, *impactScore); err != nil {
					h.logger.Error("Error actualizando impact score", err, "hash", article.ContentHash)
					errors++
					continue
				}

				calculated++
				if calculated%10 == 0 {
					h.logger.Info("Progreso de cálculo de impact scores",
						"calculated", calculated,
						"errors", errors)
				}
			}
		}

		h.logger.Info("Cálculo de impact scores completado",
			"calculated", calculated,
			"errors", errors,
			"total", len(articles))
	}()
}

// GetTopImpactArticles obtiene artículos con mayor impacto
func (h *ImpactHandler) GetTopImpactArticles(c *gin.Context) {
	limit := 10
	if limitParam := c.Query("limit"); limitParam != "" {
		if parsed, err := strconv.Atoi(limitParam); err == nil {
			limit = parsed
		}
	}

	scoreType := c.Query("score_type")
	if scoreType == "" {
		scoreType = "total"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	articles, err := h.semanticRepo.FindTopByImpact(ctx, limit, scoreType)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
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

// GetImpactStats obtiene estadísticas de impacto
func (h *ImpactHandler) GetImpactStats(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stats, err := h.semanticRepo.GetImpactStats(ctx)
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
