package controllers

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"reader_rtsp/entities"
	"reader_rtsp/manager"
)

type APIController struct {
	manager *manager.Manager
}

func NewAPIController(m *manager.Manager) *APIController {
	return &APIController{
		manager: m,
	}
}

func (c *APIController) AddCamera(ctx *gin.Context) {
	var camera entities.Camera
	err := ctx.ShouldBindJSON(&camera)
	if err != nil {
		log.Printf("Error shouldBindJSON: %v", err)
		ctx.Status(http.StatusBadRequest)
		return
	}
	log.Printf("[%d] reader add camera", camera.ID)

	err = c.manager.AddCamera(&camera)
	if err != nil {
		log.Printf("[%d] reader could not add camera", camera.ID)
		ctx.Status(http.StatusInternalServerError)
		return
	}

	ctx.Status(http.StatusCreated)
}

func (c *APIController) DeleteCamera(ctx *gin.Context) {
	cameraID, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		log.Printf("Error converting camera id to int: %v", err)
		ctx.Status(http.StatusBadRequest)
		return
	}
	log.Printf("[%d] reader delete camera", cameraID)

	err = c.manager.DeleteCamera(cameraID)
	if errors.Is(err, manager.ErrCameraNotFound) {
		ctx.Status(http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("[%d] reader delete camera error=%v", cameraID, err)
		ctx.Status(http.StatusInternalServerError)
		return
	}

	ctx.Status(http.StatusOK)
}

func (c *APIController) GetCount(ctx *gin.Context) {
	count := c.manager.GetLength()
	log.Printf("Response Body: %v", count)
	ctx.JSON(http.StatusOK, count)
}

func (c *APIController) GetCameraList(ctx *gin.Context) {
	cameras := c.manager.GetCameraList()
	ctx.JSON(http.StatusOK, cameras)
}

func (c *APIController) GetCamera(ctx *gin.Context) {
	cameraID, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		log.Printf("Error converting id to int: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "ID must be a number"})
		return
	}
	camera := c.manager.GetCamera(cameraID)
	if camera == nil {
		log.Println("Camera not found")
		ctx.JSON(http.StatusNotFound, nil)
		return
	}
	ctx.JSON(http.StatusOK, camera)
}

func (c *APIController) UpdateMask(ctx *gin.Context) {
	cameraID, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		log.Printf("Error converting id to int: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "ID must be a number"})
		return
	}

	masks := []entities.Mask{}
	err = ctx.ShouldBindJSON(&masks)
	if err != nil {
		log.Printf("Error unmarshal masks: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid masks object"})
		return
	}

	c.manager.UpdateMask(cameraID, masks)
	ctx.Status(http.StatusOK)
}

func (c *APIController) ClearMask(ctx *gin.Context) {
	cameraID, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		log.Printf("Error converting id to int: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "ID must be a number"})
		return
	}

	c.manager.ClearMask(cameraID)
	ctx.Status(http.StatusOK)
}

func (c *APIController) GetReaderFPS(ctx *gin.Context) {
	cameraID, err := strconv.Atoi(ctx.Param("id"))
	if err != nil {
		log.Printf("Error converting id to int: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "ID must be a number"})
		return
	}

	fps := c.manager.GetReaderFPS(cameraID)
	if fps == -1 {
		ctx.Status(http.StatusNotFound)
		return
	}
	ctx.JSON(http.StatusOK, fps)
}
