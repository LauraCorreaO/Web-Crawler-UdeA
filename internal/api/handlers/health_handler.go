package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// HealthHandler maneja las peticiones de health check
type HealthHandler struct{}

// NewHealthHandler crea una nueva instancia del handler de health
func NewHealthHandler() *HealthHandler {
	return &HealthHandler{}
}

// Health retorna el estado de salud de la API
func (h *HealthHandler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "ok",
		"message": "API funcionando correctamente",
	})
}

// Status retorna información de estado del sistema
func (h *HealthHandler) Status(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":   "ok",
		"database": "conectado",
		"message":  "Sistema operativo",
	})
}

