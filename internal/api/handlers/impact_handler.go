package handlers

import (
	"context"
	"crawler/internal/repository"
	"crawler/internal/service/impact"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// ImpactHandler maneja las peticiones relacionadas con impact scores
type ImpactHandler struct {
	impactService *impact.ImpactService
	impactRepo    repository.ImpactScoreRepository
	logger        Logger
	mu            sync.Mutex
	isCalculating bool
}

// NewImpactHandler crea una nueva instancia del handler de impact
func NewImpactHandler(
	impactService *impact.ImpactService,
	impactRepo repository.ImpactScoreRepository,
	logger Logger,
) *ImpactHandler {
	return &ImpactHandler{
		impactService: impactService,
		impactRepo:    impactRepo,
		logger:        logger,
	}
}

// CalculateRequest representa la petición de cálculo de impact scores
type CalculateRequest struct {
	Source string `json:"source"`
}

// CalculateAllImpactScores calcula los impact scores de todos los artículos
func (h *ImpactHandler) CalculateAllImpactScores(c *gin.Context) {
	h.CalculateImpactScoresBySource(c)
}

// CalculateImpactScoresBySource calcula los impact scores de artículos filtrados por periódico
// Acepta source desde body o query parameter (prioridad: body > query)
func (h *ImpactHandler) CalculateImpactScoresBySource(c *gin.Context) {
	var req CalculateRequest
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

	message := "Iniciando cálculo de impact scores"
	if source != "" {
		message = fmt.Sprintf("Iniciando cálculo de impact scores de artículos de %s", source)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": message,
		"source":  source,
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()

		result, err := h.impactService.CalculateBySource(ctx, source)
		if err != nil {
			h.logger.Error("Error durante el cálculo de impact scores", err, "source", source)
			return
		}

		h.logger.Info("Cálculo de impact scores completado",
			"source", source,
			"processed", result.TotalProcessed,
			"calculated", result.TotalCalculated,
			"errors", len(result.Errors))
	}()
}

// GetTopImpactArticles obtiene impact scores con mayor impacto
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

	scores, err := h.impactRepo.FindTopByImpact(ctx, limit, scoreType)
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
		"count":      len(scores),
		"data":       scores,
	})
}

// GetImpactStats obtiene estadísticas de impacto
func (h *ImpactHandler) GetImpactStats(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stats, err := h.impactRepo.GetImpactStats(ctx)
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
