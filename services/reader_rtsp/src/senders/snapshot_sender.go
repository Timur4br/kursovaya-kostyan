package senders

import "reader_rtsp/domain/models"

type SnapshotSender struct {
	cameraInfo      *models.CameraInfoModel
	dragonflySender *DragonflySender
}

func NewSnapshotSender(camera *models.CameraInfoModel, sender *DragonflySender) *SnapshotSender {
	return &SnapshotSender{
		cameraInfo:      camera,
		dragonflySender: sender,
	}
}

func (s *SnapshotSender) Send(jpegBytes []byte) (int, error) {
	queueLength, err := s.dragonflySender.SendSnapshot(s.cameraInfo.ID, jpegBytes)
	return int(queueLength), err
}
