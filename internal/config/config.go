package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

// Config contiene toda la configuración de la aplicación
type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	AI       AIConfig
	Crawler  CrawlerConfig
	Browser  BrowserConfig
	LogLevel string
}

// ServerConfig configuración del servidor HTTP
type ServerConfig struct {
	Host string
	Port string
}

// Address retorna la dirección completa del servidor
func (s ServerConfig) Address() string {
	return fmt.Sprintf("%s:%s", s.Host, s.Port)
}

// DatabaseConfig configuración de la base de datos
type DatabaseConfig struct {
	URI      string
	Database string
}

// AIConfig configuración del cliente AI
type AIConfig struct {
	APIKey  string
	Model   string
	Timeout time.Duration
}

// CrawlerConfig configuración del crawler
type CrawlerConfig struct {
	UserAgent      string
	MaxParallel    int
	Delay          time.Duration
	MaxArticles    int
	Timeout        time.Duration
	AllowedDomains []string
}

// BrowserConfig contiene la configuración del headless browser
type BrowserConfig struct {
	Timeout  time.Duration // Timeout para operaciones del browser
	Headless bool          // Modo headless (siempre true para Rod)
	WaitTime time.Duration // Tiempo de espera para que JS cargue
}

// Load carga la configuración desde variables de entorno
func Load() (*Config, error) {
	// Intentar cargar archivo .env (si existe, no es error si no existe)
	if err := godotenv.Load(); err != nil {
		// No es crítico si el archivo .env no existe
		log.Printf("No se encontró archivo .env, usando variables de entorno del sistema")
	}

	cfg := &Config{
		Server: ServerConfig{
			Host: getEnv("SERVER_HOST", "localhost"),
			Port: getEnv("SERVER_PORT", "8080"),
		},
		Database: DatabaseConfig{
			URI:      getEnv("MONGODB_URI", "mongodb://localhost:27017"),
			Database: getEnv("MONGODB_DATABASE", "crawler_db"),
		},
		AI: AIConfig{
			APIKey:  getEnv("GEMINI_API_KEY", ""),
			Model:   getEnv("GEMINI_MODEL", "gemini-2.0-flash-lite"),
			Timeout: getDurationEnv("GEMINI_TIMEOUT", 30*time.Second),
		},
		Crawler: CrawlerConfig{
			UserAgent:      getEnv("CRAWLER_USER_AGENT", "Mozilla/5.0 (compatible; Googlebot/2.1)"),
			MaxParallel:    getIntEnv("CRAWLER_MAX_PARALLEL", 3),
			Delay:          getDurationEnv("CRAWLER_DELAY", 2*time.Second),
			MaxArticles:    getIntEnv("CRAWLER_MAX_ARTICLES", 300),
			Timeout:        getDurationEnv("CRAWLER_TIMEOUT", 30*time.Second),
			AllowedDomains: []string{}, // Se configura por crawler específico
		},
		Browser: BrowserConfig{
			Timeout:  getDurationEnv("BROWSER_TIMEOUT", 60*time.Second),
			Headless: true, // Rod siempre usa headless
			WaitTime: getDurationEnv("BROWSER_WAIT_TIME", 3*time.Second),
		},
		LogLevel: getEnv("LOG_LEVEL", "info"),
	}

	// Nota: La API key puede estar vacía si no se usa AI
	// Se validará cuando se intente usar el cliente AI

	return cfg, nil
}

// getEnv obtiene una variable de entorno o retorna un valor por defecto
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getIntEnv obtiene una variable de entorno como entero o retorna un valor por defecto
func getIntEnv(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

// getDurationEnv obtiene una variable de entorno como duración o retorna un valor por defecto
func getDurationEnv(key string, defaultValue time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if duration, err := time.ParseDuration(value); err == nil {
			return duration
		}
	}
	return defaultValue
}
