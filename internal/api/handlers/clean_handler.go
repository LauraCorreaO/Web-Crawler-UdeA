package handlers

import (
	"context"
	"crawler/internal/service/cleaner"
	"net/http"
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
func (h *CleanHandler) CleanAllArticles(c *gin.Context) {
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

	c.JSON(http.StatusOK, gin.H{
		"status":  "iniciado",
		"message": "Iniciando proceso de limpieza de artículos",
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()

		result, err := h.cleanerService.CleanAllArticles(ctx)
		if err != nil {
			h.logger.Error("Error durante la limpieza", err)
			return
		}

		h.logger.Info("Limpieza completada",
			"processed", result.TotalProcessed,
			"cleaned", result.TotalCleaned,
			"duplicates", result.Duplicates,
			"errors", len(result.Errors))
	}()
}

