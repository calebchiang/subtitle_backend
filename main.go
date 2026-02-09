package main

import (
	"log"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"subtitle_backend/routes"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found (using system env)")
	}

	r := gin.Default()

	routes.AudioRoutes(r)

	r.Run(":8080")
}
