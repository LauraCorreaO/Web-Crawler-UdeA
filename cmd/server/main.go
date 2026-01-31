package main

import (
	"context"
	"crawler/db"
	"crawler/internal/api"
	"crawler/internal/api/handlers"
	"crawler/internal/config"
	"crawler/internal/repository/mongo"
	"crawler/internal/service/cleaner"
	"crawler/internal/service/crawler"
	"crawler/internal/service/impact"
	"crawler/internal/service/semantic"
	"crawler/internal/service/sentiment"
	"crawler/pkg/ai"
	"crawler/pkg/logger"
	"fmt"
	"log"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	// 1. Cargar configuración
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("Error cargando configuración:", err)
	}

	// 2. Inicializar logger
	loggerInstance := logger.New(cfg.LogLevel)

	// 3. Conectar a MongoDB
	dbClient, err := db.Connect(cfg.Database.URI)
	if err != nil {
		log.Fatal("Error conectando a DB:", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := dbClient.Disconnect(ctx); err != nil {
			log.Printf("Error desconectando de DB: %v", err)
		}
	}()

	// 4. Crear repositorios
	articleRepo := mongo.NewArticleRepository(dbClient, cfg.Database.Database)
	cleanedArticleRepo := mongo.NewCleanedArticleRepository(dbClient, cfg.Database.Database)
	semanticArticleRepo := mongo.NewSemanticArticleRepository(dbClient, cfg.Database.Database)

	// Crear nuevos repositorios para sentiment e impact (deben crearse después de semanticArticleRepo)
	sentimentAnalysisRepo := mongo.NewSentimentAnalysisRepository(dbClient, cfg.Database.Database, semanticArticleRepo)
	impactScoreRepo := mongo.NewImpactScoreRepository(dbClient, cfg.Database.Database, semanticArticleRepo)

	// 5. Inicializar clientes AI
	var bartClient *ai.BARTClient
	var semanticAIClient ai.Client // Cliente para el servicio semántico (Gemini)
	var sentimentClient *ai.SentimentClient

	// Inicializar BART para clasificación (CleanerService)
	if cfg.AI.BARTEnabled {
		bartClient = ai.NewBARTClient(cfg.AI.BARTServiceURL, cfg.AI.BARTTimeout)
		// Verificar salud de BART
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err = bartClient.Health(ctx)
		cancel()
		if err == nil {
			loggerInstance.Info("Cliente BART inicializado correctamente", "url", cfg.AI.BARTServiceURL)
		} else {
			loggerInstance.Error("BART habilitado pero no disponible", err)
			bartClient = nil
		}
	}

	// Inicializar Gemini para análisis semántico (SemanticService)
	if cfg.AI.APIKey != "" {
		geminiClient, err := ai.NewGeminiClient(cfg.AI.APIKey, cfg.AI.Model, cfg.AI.Timeout)
		if err != nil {
			loggerInstance.Error("Error inicializando Gemini", err)
		} else {
			semanticAIClient = geminiClient
			loggerInstance.Info("Cliente Gemini inicializado para análisis semántico")
		}
	} else {
		loggerInstance.Info("No se proporcionó API Key de Gemini. El análisis semántico estará limitado.")
	}

	// Inicializar cliente de Sentiment Analysis (Python/RoBERTuito)
	if cfg.AI.SentimentEnabled {
		sentimentClient = ai.NewSentimentClient(cfg.AI.SentimentServiceURL, cfg.AI.SentimentTimeout)
		// Verificar salud del servicio
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err = sentimentClient.Health(ctx)
		cancel()
		if err == nil {
			loggerInstance.Info("Cliente de Sentiment Analysis inicializado correctamente", "url", cfg.AI.SentimentServiceURL)
		} else {
			loggerInstance.Error("Servicio de Sentiment habilitado pero no disponible", err)
			sentimentClient = nil
		}
	}

	// 6. Crear servicios
	crawlerService := crawler.NewCrawlerService(
		articleRepo,
		loggerInstance,
		crawler.CrawlerConfig{
			UserAgent:      cfg.Crawler.UserAgent,
			MaxParallel:    cfg.Crawler.MaxParallel,
			Delay:          cfg.Crawler.Delay,
			MaxArticles:    cfg.Crawler.MaxArticles,
			Timeout:        cfg.Crawler.Timeout,
			AllowedDomains: cfg.Crawler.AllowedDomains,
		},
	)

	cleanerService := cleaner.NewCleanerService(
		articleRepo,
		cleanedArticleRepo,
		bartClient, // Pasar cliente BART para clasificación de temas
		loggerInstance,
	)

	semanticService := semantic.NewSemanticService(
		cleanedArticleRepo,
		semanticArticleRepo,
		semanticAIClient,
		loggerInstance,
	)

	sentimentService := sentiment.NewSentimentService(
		semanticArticleRepo,
		sentimentAnalysisRepo,
		sentimentClient,
		loggerInstance,
	)

	impactService := impact.NewImpactService(
		semanticArticleRepo,
		sentimentAnalysisRepo,
		impactScoreRepo,
		loggerInstance,
	)

	// 7. Crear handlers
	crawlerHandler := handlers.NewCrawlerHandler(crawlerService, loggerInstance)
	cleanHandler := handlers.NewCleanHandler(cleanerService, loggerInstance)
	semanticHandler := handlers.NewSemanticHandler(semanticService, impactService, cleanedArticleRepo, semanticArticleRepo, impactScoreRepo, loggerInstance)
	sentimentHandler := handlers.NewSentimentHandler(sentimentService, sentimentAnalysisRepo, loggerInstance)
	impactHandler := handlers.NewImpactHandler(impactService, impactScoreRepo, loggerInstance)
	healthHandler := handlers.NewHealthHandler()

	// 8. Configurar rutas
	router := gin.Default()
	api.SetupRoutes(
		router,
		crawlerHandler,
		cleanHandler,
		semanticHandler,
		sentimentHandler,
		impactHandler,
		healthHandler,
	)

	// 9. Servir archivos estáticos del frontend
	router.Static("/dashboard", "./frontend")
	router.GET("/dashboard", func(c *gin.Context) {
		c.File("./frontend/index.html")
	})

	// 10. Iniciar servidor
	address := cfg.Server.Address()
	fmt.Printf("Iniciando servidor en http://%s\n", address)
	fmt.Println("Para ver los endpoints disponibles, visita: http://" + address)
	if err := router.Run(address); err != nil {
		log.Fatal("Error iniciando servidor:", err)
	}
}
