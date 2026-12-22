package endpoint

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	ginprometheus "github.com/zsais/go-gin-prometheus"

	"slab.k-telecom.org/ml_group/common/kt_toolkit_go.git/gin/middlewares"

	"reader_rtsp/endpoint/controllers"
)

type Router struct {
	Router *gin.Engine
}

func NewRouter() Router {
	apiController := controllers.NewAPIController()

	gin.DefaultWriter = log.Writer()

	router := gin.New()
	p := ginprometheus.NewWithConfig(ginprometheus.Config{
		Subsystem: "gin",
	})

	router.Use(p.HandlerFunc(), middlewares.LoggingMiddleware(), middlewares.RecoveryToLogs())
	cameraGroup := router.Group("/camera")
	{
		cameraGroup.POST("", apiController.AddCamera)
		cameraGroup.GET("/count", apiController.GetCount)
		cameraGroup.GET("/:id", apiController.GetCamera)
		cameraGroup.GET("/:id/fps", apiController.GetReaderFPS)
		cameraGroup.GET("/list", apiController.GetCameraList)
		cameraGroup.DELETE(":id", apiController.DeleteCamera)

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
