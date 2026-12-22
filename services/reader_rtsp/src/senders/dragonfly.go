package senders

import (
	"fmt"
	"time"

	"github.com/gabriel-vasile/mimetype"
	"github.com/go-redis/redis"
	"github.com/vmihailenco/msgpack/v5"
)

type Snapshot struct {
	CameraID int    `json:"camera_id" msgpack:"camera_id"`
	Img      []byte `json:"img" msgpack:"img"`
	DateTime string `json:"date_time" msgpack:"date_time"`
}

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

func (sender *DragonflySender) SendSnapshot(cameraID int, img []byte) (int64, error) {
	err := validateImageFormat(img)
	if err != nil {
		return 0, err
	}
	return sender.putData(&Snapshot{cameraID, img, time.Now().Format(time.RFC3339Nano)})
}

func (sender *DragonflySender) putData(data interface{}) (int64, error) {
	jsonData, err := msgpack.Marshal(&data)
	if err != nil {
		return 0, fmt.Errorf("error marshal snapshot: %w", err)
	}

	queueLength, err := sender.dragonflyClient.RPush(sender.queueName, jsonData).Result()
	if err != nil {
		return 0, fmt.Errorf("error send snapshot: %w", err)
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
