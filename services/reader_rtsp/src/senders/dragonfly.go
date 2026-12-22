package senders

import (
	"fmt"
	"time"

	"github.com/gabriel-vasile/mimetype"
	"github.com/go-redis/redis"
	"github.com/vmihailenco/msgpack/v5"

	"reader_rtsp/entities"
)

type DragonflySender struct {
	dragonflyClient *redis.Client
	queueName       string
}

func NewDragonflySender(dbUrl string, queueName string) *DragonflySender {
	dragonflyClient := redis.NewClient(&redis.Options{
		Addr: dbUrl,
	})
	return &DragonflySender{
		dragonflyClient: dragonflyClient,
		queueName:       queueName,
	}
}

func (s *DragonflySender) SendImage(cameraID int, img []byte) (int64, error) {
	err := validateImageFormat(img)
	if err != nil {
		return 0, err
	}
	return s.putData(&entities.Image{
		CameraID: cameraID,
		Img:      img,
		DateTime: time.Now().Format(time.RFC3339Nano),
	})
}

func (s *DragonflySender) putData(data interface{}) (int64, error) {
	jsonData, err := msgpack.Marshal(&data)
	if err != nil {
		return 0, fmt.Errorf("error marshal image: %w", err)
	}

	queueLength, err := s.dragonflyClient.RPush(s.queueName, jsonData).Result()
	if err != nil {
		return 0, fmt.Errorf("error send image: %w", err)
	}
	return queueLength, err
}

func validateImageFormat(data []byte) error {
	if len(data) == 0 {
		return fmt.Errorf("empty image data")
	}

	// DetectContentType достаточно первых 512 байт
	mtype := mimetype.Detect(data[:min(len(data), 512)])
	detected := mtype.String()

	// Список форматов, поддерживаемых DALI
	supported := map[string]bool{
		"image/jpeg":              true,
		"image/png":               true,
		"image/bmp":               true,
		"image/tiff":              true,
		"image/x-portable-anymap": true, // PNM
		"image/jp2":               true, // JPEG2000
		"image/webp":              true,
	}

	if !supported[detected] {
		return fmt.Errorf("unsupported format: %s (MIME: %s)", detected, mtype)
	}

	return nil
}
