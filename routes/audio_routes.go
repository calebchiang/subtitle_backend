package routes

import (
	"subtitle_backend/controllers"

	"github.com/gin-gonic/gin"
)

func AudioRoutes(r *gin.Engine) {
	audio := r.Group("/audio")
	{
		audio.POST("/extract", controllers.ExtractAudio)
		audio.POST("/transcribe", controllers.TranscribeAudio)
	}
}
