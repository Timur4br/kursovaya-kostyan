package endpoint

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	ginprometheus "github.com/zsais/go-gin-prometheus"

	"reader_rtsp/endpoint/controllers"
	"reader_rtsp/manager"
)

type Router struct {
	Router *gin.Engine
}

func NewRouter(m *manager.Manager) Router {
	apiController := controllers.NewAPIController(m)

	gin.DefaultWriter = log.Writer()

	router := gin.New()
	p := ginprometheus.NewWithConfig(ginprometheus.Config{
		Subsystem: "gin",
	})

	router.Use(p.HandlerFunc(), LoggingMiddleware(), RecoveryToLogs())
	cameraGroup := router.Group("/camera")
	{
		cameraGroup.POST("", apiController.AddCamera)
		cameraGroup.PUT("", apiController.AddCamera)
		cameraGroup.GET("/count", apiController.GetCount)
		cameraGroup.GET("/:id", apiController.GetCamera)
		cameraGroup.GET("/:id/fps", apiController.GetReaderFPS)
		cameraGroup.GET("/list", apiController.GetCameraList)
		cameraGroup.DELETE("/:id", apiController.DeleteCamera)

		cameraGroup.PUT("/:id/mask", apiController.UpdateMask)
		cameraGroup.DELETE("/:id/mask", apiController.ClearMask)
	}

	healthGroup := router.Group("")
	{
		healthGroup.GET("/health", func(ctx *gin.Context) {
			ctx.Status(http.StatusOK)
		})
	}
	return Router{Router: router}
}

func LoggingMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		log.Printf("%s %s", c.Request.Method, c.Request.URL.RequestURI())
		c.Next()
		log.Printf("Response status code: %d", c.Writer.Status())
	}
}

func RecoveryToLogs() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				log.Printf("Panic was recovered: %v", err)
				c.AbortWithStatus(http.StatusInternalServerError)
			}
		}()
		c.Next()
	}
}
