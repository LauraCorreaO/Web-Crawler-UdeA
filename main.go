package main

import (
	"crawler/ai"
	"crawler/api"
	"crawler/db"
	"fmt"
	"log"

	"github.com/gin-gonic/gin"
)

func main() {

	apiKey := "AIzaSyAuKwBhQ5xJ1CuTFjv6gFA2a9Pgcz5GElA"
	err := ai.InitGemini(apiKey)
	if err != nil {
		log.Fatal("Error inicializando Gemini:", err)
	}
	defer ai.CloseGemini()
	fmt.Println("Gemini inicializado correctamente\n")

	err = db.Connect()
	if err != nil {
		log.Fatal("Error conectando a MongoDB:", err)
	}
	fmt.Println("MongoDB conectado correctamente\n")

	router := gin.Default()

	api.SetupRoutes(router)

	// Serve dashboard static files
	// - Visit http://localhost:8080/dashboard to open the dashboard
	router.Static("/dashboard", "./frontend")
	router.GET("/dashboard", func(c *gin.Context) {
		c.File("./frontend/index.html")
	})

	fmt.Println("Iniciando servidor en http://localhost:8080")
	fmt.Println("Para ver los endpoints disponibles, visita: http://localhost:8080")
	if err := router.Run(":8080"); err != nil {
		log.Fatal("Error iniciando servidor:", err)
	}
}
