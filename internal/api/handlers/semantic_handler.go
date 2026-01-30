package handlers

import (
	"context"
	"crawler/internal/repository"
	"crawler/internal/service/impact"
	"crawler/internal/service/semantic"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// SemanticHandler maneja las peticiones relacionadas con extracción semántica
type SemanticHandler struct {
	semanticService *semantic.SemanticService
	impactService   *impact.ImpactService
	cleanedRepo     repository.CleanedArticleRepository
	semanticRepo    repository.SemanticArticleRepository
	impactRepo      repository.ImpactScoreRepository
	logger          Logger
	mu              sync.Mutex
	isExtracting    bool
}

// NewSemanticHandler crea una nueva instancia del handler semántico
func NewSemanticHandler(
	semanticService *semantic.SemanticService,
	impactService *impact.ImpactService,
	cleanedRepo repository.CleanedArticleRepository,
	semanticRepo repository.SemanticArticleRepository,
	impactRepo repository.ImpactScoreRepository,
	logger Logger,
) *SemanticHandler {
	return &SemanticHandler{
		semanticService: semanticService,
		impactService:   impactService,
		cleanedRepo:     cleanedRepo,
		semanticRepo:    semanticRepo,
		impactRepo:      impactRepo,
		logger:          logger,
	}
}

// ExtractRequest representa la petición de extracción semántica
type ExtractRequest struct {
	Source string `json:"source"`
	Theme  string `json:"theme"`
}

// ExtractAllSemanticInfo inicia la extracción semántica de todos los artículos
// Acepta source y theme desde body o query parameter (prioridad: body > query)
// Si theme está vacío o no se especifica, filtra por "Investigación" por defecto
// Para procesar todos los temas, usar theme="all"
func (h *SemanticHandler) ExtractAllSemanticInfo(c *gin.Context) {
	var req ExtractRequest
	source := ""
	theme := ""

	// Intentar leer desde body
	if err := c.ShouldBindJSON(&req); err == nil {
		source = strings.TrimSpace(req.Source)
		theme = strings.TrimSpace(req.Theme)
	}

	// Si no hay source en body, intentar desde query parameter
	if source == "" {
		source = strings.TrimSpace(c.Query("source"))
	}
	// Si no hay theme en body, intentar desde query parameter
	if theme == "" {
		theme = strings.TrimSpace(c.Query("theme"))
	}

	h.mu.Lock()
	if h.isExtracting {
		h.mu.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un proceso de extracción en ejecución",
		})
		return
	}
	h.isExtracting = true
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		h.isExtracting = false
		h.mu.Unlock()
	}()

	message := "Iniciando extracción semántica de artículos"
	if source != "" && theme != "" && theme != "all" {
		message = fmt.Sprintf("Iniciando extracción semántica de artículos de %s con tema %s", source, theme)
	} else if source != "" {
		message = fmt.Sprintf("Iniciando extracción semántica de artículos de %s", source)
	} else if theme != "" && theme != "all" {
		message = fmt.Sprintf("Iniciando extracción semántica de artículos con tema %s", theme)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": message,
		"source":  source,
		"theme":   theme,
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Minute)
		defer cancel()

		result, err := h.semanticService.ExtractBySource(ctx, source, theme)
		if err != nil {
			h.logger.Error("Error durante la extracción semántica", err, "source", source, "theme", theme)
			return
		}

		h.logger.Info("Extracción semántica completada",
			"source", source,
			"theme", theme,
			"processed", result.TotalProcessed,
			"extracted", result.TotalExtracted,
			"errors", len(result.Errors))
	}()
}

// ExtractSemanticSingle procesa un artículo individual por content_hash
func (h *SemanticHandler) ExtractSemanticSingle(c *gin.Context) {
	var req struct {
		ContentHash string `json:"content_hash" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Falta el campo 'content_hash'",
		})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Buscar artículo limpiado por hash
	cleanedArticle, err := h.cleanedRepo.FindByHash(ctx, req.ContentHash)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Artículo no encontrado: %v", err),
		})
		return
	}

	if cleanedArticle == nil {
		c.JSON(http.StatusNotFound, gin.H{
			"status":  "error",
			"message": "Artículo no encontrado con el hash proporcionado",
		})
		return
	}

	h.logger.Info("Extrayendo información semántica", "hash", req.ContentHash)

	// Extraer información semántica
	semanticArticle, err := h.semanticService.ExtractSemanticInfo(ctx, cleanedArticle)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Error extrayendo información: %v", err),
		})
		return
	}

	// Guardar artículo semántico
	if err := h.semanticRepo.Save(ctx, semanticArticle); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Error guardando artículo: %v", err),
		})
		return
	}

	h.logger.Info("Artículo procesado exitosamente (solo semántico)", "hash", req.ContentHash)

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "Artículo procesado exitosamente",
		"data":    semanticArticle,
	})
}

// GetRandomArticle obtiene un artículo aleatorio limpiado
func (h *SemanticHandler) GetRandomArticle(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	article, err := h.cleanedRepo.GetRandom(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": fmt.Sprintf("Error obteniendo artículo: %v", err),
		})
		return
	}

	// Limitar preview del texto
	textPreview := article.Text
	if len(textPreview) > 200 {
		textPreview = textPreview[:200] + "..."
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data": gin.H{
			"content_hash": article.ContentHash,
			"title":        article.Title,
			"url":          article.URL,
			"source":       article.Source,
			"date":         article.Date,
			"text_preview": textPreview,
		},
	})
}

// ExtractBySource procesa artículos de una fuente específica
func (h *SemanticHandler) ExtractBySource(c *gin.Context) {
	var req struct {
		Source string `json:"source" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Falta el campo 'source'",
		})
		return
	}

	h.extractBackground(c, req.Source, "")
}

// ExtractByTheme procesa artículos de un tema específico
func (h *SemanticHandler) ExtractByTheme(c *gin.Context) {
	var req struct {
		Theme string `json:"theme" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"status":  "error",
			"message": "Falta el campo 'theme'",
		})
		return
	}

	h.extractBackground(c, "", req.Theme)
}

// extractBackground inicia el proceso en background
func (h *SemanticHandler) extractBackground(c *gin.Context, source, theme string) {
	h.mu.Lock()
	if h.isExtracting {
		h.mu.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un proceso de extracción en ejecución",
		})
		return
	}
	h.isExtracting = true
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		h.isExtracting = false
		h.mu.Unlock()
	}()

	message := fmt.Sprintf("Iniciando extracción: Source='%s', Theme='%s'", source, theme)
	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": message,
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Minute)
		defer cancel()

		result, err := h.semanticService.ExtractBySource(ctx, source, theme)
		if err != nil {
			h.logger.Error("Error durante la extracción", err, "source", source, "theme", theme)
			return
		}

		h.logger.Info("Extracción completada",
			"source", source,
			"expanded_stats", result)
	}()
}
