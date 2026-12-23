package senders

import "reader_rtsp/entities"

type ImageSender struct {
	cameraInfo      *entities.Camera
	dragonflySender *DragonflySender
}

func NewImageSender(camera *entities.Camera, sender *DragonflySender) *ImageSender {
	return &ImageSender{
		cameraInfo:      camera,
		dragonflySender: sender,
	}
}

func (s *ImageSender) Send(jpegBytes []byte) (int, error) {
	queueLength, err := s.dragonflySender.SendImage(s.cameraInfo.ID, jpegBytes)
	return int(queueLength), err
}
