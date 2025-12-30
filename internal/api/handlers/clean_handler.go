package handlers

import (
	"context"
	"crawler/internal/service/cleaner"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// CleanHandler maneja las peticiones relacionadas con limpieza
type CleanHandler struct {
	cleanerService *cleaner.CleanerService
	logger         Logger
	mu             sync.Mutex
	isCleaning     bool
}

// NewCleanHandler crea una nueva instancia del handler de limpieza
func NewCleanHandler(
	cleanerService *cleaner.CleanerService,
	logger Logger,
) *CleanHandler {
	return &CleanHandler{
		cleanerService: cleanerService,
		logger:         logger,
	}
}

// CleanAllArticles inicia el proceso de limpieza de todos los artículos
// También acepta el parámetro opcional ?source= para filtrar por periódico
func (h *CleanHandler) CleanAllArticles(c *gin.Context) {
	h.CleanArticlesBySource(c)
}

// CleanArticlesBySource inicia el proceso de limpieza de artículos filtrados por periódico
func (h *CleanHandler) CleanArticlesBySource(c *gin.Context) {
	source := strings.TrimSpace(c.Query("source"))

	h.mu.Lock()
	if h.isCleaning {
		h.mu.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"status":  "error",
			"message": "Ya hay un proceso de limpieza en ejecución",
		})
		return
	}
	h.isCleaning = true
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		h.isCleaning = false
		h.mu.Unlock()
	}()

	message := "Iniciando proceso de limpieza de artículos"
	if source != "" {
		message = fmt.Sprintf("Iniciando proceso de limpieza de artículos de %s", source)
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": message,
		"source":  source,
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()

		result, err := h.cleanerService.CleanBySource(ctx, source)
		if err != nil {
			h.logger.Error("Error durante la limpieza", err, "source", source)
			return
		}

		h.logger.Info("Limpieza completada",
			"source", source,
			"processed", result.TotalProcessed,
			"cleaned", result.TotalCleaned,
			"duplicates", result.Duplicates,
			"errors", len(result.Errors))
	}()
}
