package controllers

import (
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"reader_rtsp/domain/models"
	"reader_rtsp/manager"
)

type APIController struct {
	manager *manager.Manager
}

func NewAPIController() *APIController {
	return &APIController{
		manager: manager.NewManager(),
	}
}

func (c *APIController) AddCamera(ctx *gin.Context) {
	var cameraInfo models.CameraInfoModel
	err := ctx.ShouldBindJSON(&cameraInfo)
	if err != nil {
		log.Printf("Error shouldBindJSON: %v", err)
		ctx.Status(http.StatusBadRequest)
		return
	}
	log.Printf("[%d] reader add camera", cameraInfo.ID)

	err = c.manager.AddCamera(&cameraInfo)
	if err != nil {
		log.Printf("[%d] reader add camera error=%v", cameraInfo.ID, err)
		ctx.Status(http.StatusInternalServerError)
		return
	}

	ctx.Status(http.StatusCreated)
}

func (controller *APIController) DeleteCamera(c *gin.Context) {
	cameraID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		log.Printf("Error converting camera id to int: %v", err)
		c.Status(http.StatusBadRequest)
		return
	}
	log.Printf("[%d] reader delete camera", cameraID)

	err = controller.manager.DeleteCamera(cameraID)
	if err != nil {
		log.Printf("[%d] reader delete camera error=%v", cameraID, err)
		c.Status(http.StatusInternalServerError)
		return
	}

	c.Status(http.StatusOK)
}

func (controller *APIController) GetCount(c *gin.Context) {
	count := controller.manager.GetLength()
	log.Printf("Response Body: %v", count)
	c.JSON(http.StatusOK, count)
}

func (controller *APIController) GetCameraList(c *gin.Context) {
	cameras := controller.manager.GetCameraList()
	c.JSON(http.StatusOK, cameras)
}

func (controller *APIController) GetCamera(c *gin.Context) {
	cameraID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		log.Printf("Error converting id to int: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID must be a number"})
		return
	}
	camera := controller.manager.GetCamera(cameraID)
	if camera == nil {
		log.Println("Camera not found")
		c.JSON(http.StatusNotFound, nil)
		return
	}
	c.JSON(http.StatusOK, camera)
}

func (controller *APIController) UpdateMask(c *gin.Context) {
	cameraID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		log.Printf("Error converting id to int: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID must be a number"})
		return
	}

	regions := []models.CameraRegionEntity{}
	err = c.ShouldBindJSON(&regions)
	if err != nil {
		log.Printf("Error unmarshal regions: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid regions object"})
		return
	}

	controller.manager.UpdateMask(cameraID, regions)
	c.Status(http.StatusOK)
}

func (controller *APIController) ClearMask(c *gin.Context) {
	cameraID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		log.Printf("Error converting id to int: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID must be a number"})
		return
	}

	controller.manager.ClearMask(cameraID)
	c.Status(http.StatusOK)
}

func (controller *APIController) GetReaderFPS(c *gin.Context) {
	cameraID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		log.Printf("Error converting id to int: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID must be a number"})
		return
	}

	fps := controller.manager.GetReaderFPS(cameraID)
	if fps == -1 {
		c.Status(http.StatusNotFound)
		return
	}
	c.JSON(http.StatusOK, fps)
}
