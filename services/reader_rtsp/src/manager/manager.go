package manager

import (
	"fmt"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"reader_rtsp/decoders"
	"reader_rtsp/domain/models"
	"reader_rtsp/readers"
	"reader_rtsp/senders"
)

type Manager struct {
	mapLength int32

	mappingIDToInfo   map[int]*models.CameraInfoModel
	mappingIDToReader map[int]*readers.RTSPReader
	mappingIDToSender map[int]*senders.SnapshotSender

	dragonflySender *senders.DragonflySender

	defaultFPS int

	wg *sync.WaitGroup
	mu sync.RWMutex
}

func NewManager() *Manager {
	manager := &Manager{
		mappingIDToInfo:   make(map[int]*models.CameraInfoModel),
		mappingIDToReader: make(map[int]*readers.RTSPReader),
		mappingIDToSender: make(map[int]*senders.SnapshotSender),

		defaultFPS: 5,

		dragonflySender: senders.NewDragonflySender(os.Getenv("DRAGONFLY_URL"), os.Getenv("DRAGONFLY_QUEUE")),
	}

	if fps, err := strconv.Atoi(os.Getenv("RTSP_FPS")); err == nil {
		manager.defaultFPS = fps
	}

	wg := &sync.WaitGroup{}
	manager.wg = wg
	manager.wg.Add(1)

	return manager
}

func (m *Manager) AddCamera(cameraInfo *models.CameraInfoModel) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, exists := m.mappingIDToReader[cameraInfo.ID]
	if exists {
		return fmt.Errorf("duplicate camera with id=%d", cameraInfo.ID)
	}
	if cameraInfo.Config.RTSPURL == "" {
		return fmt.Errorf("empty rtsp url")
	}
	if cameraInfo.Config.FPS == nil {
		cameraInfo.Config.FPS = &m.defaultFPS
	}

	snapshotSender := senders.NewSnapshotSender(cameraInfo, m.dragonflySender)
	cameraReader, err := readers.NewRTSPReader(cameraInfo, *cameraInfo.Config.FPS, decoders.NewH264Decoder(75), snapshotSender.Send)
	if err != nil {
		return fmt.Errorf("error create reader: %w", err)
	}

	m.mappingIDToInfo[cameraInfo.ID] = cameraInfo
	m.mappingIDToReader[cameraInfo.ID] = cameraReader
	m.mappingIDToSender[cameraInfo.ID] = snapshotSender
	atomic.AddInt32(&m.mapLength, 1)
	m.wg.Add(1)

	go cameraReader.StartWithReconnect(0, 5*time.Second)

	return nil
}

func (m *Manager) GetLength() int32 {
	return atomic.LoadInt32(&m.mapLength)
}

func (m *Manager) GetCamera(cameraID int) *models.CameraInfoWebModel {
	m.mu.RLock()
	defer m.mu.RUnlock()

	cameraInfo, exists := m.mappingIDToInfo[cameraID]
	if !exists {
		return nil
	}

	return &models.CameraInfoWebModel{
		ID:          cameraInfo.ID,
		NetworkData: cameraInfo.NetworkData,
		Config:      cameraInfo.Config,
		Regions:     cameraInfo.Regions,
		Status:      m.mappingIDToReader[cameraInfo.ID].GetStatus(),
	}
}

func (m *Manager) GetCameraList() []models.CameraInfoWebModel {
	m.mu.RLock()
	defer m.mu.RUnlock()
	camerasInfo := make([]models.CameraInfoWebModel, 0)
	for _, cameraInfo := range m.mappingIDToInfo {
		camerasInfo = append(camerasInfo, models.CameraInfoWebModel{
			ID:          cameraInfo.ID,
			NetworkData: cameraInfo.NetworkData,
			Config:      cameraInfo.Config,
			Regions:     cameraInfo.Regions,
			Status:      m.mappingIDToReader[cameraInfo.ID].GetStatus(),
		})
	}
	return camerasInfo
}

func (m *Manager) DeleteCamera(cameraID int) error {
	cameraExists := false

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.mappingIDToReader[cameraID] != nil {
		cameraExists = true
		m.mappingIDToReader[cameraID].StopProcess()
		delete(m.mappingIDToReader, cameraID)
	}
	if m.mappingIDToSender[cameraID] != nil {
		delete(m.mappingIDToSender, cameraID)
	}
	if m.mappingIDToInfo[cameraID] != nil {
		delete(m.mappingIDToInfo, cameraID)
	}

	if cameraExists {
		atomic.AddInt32(&m.mapLength, -1)
		return nil
	} else {
		return fmt.Errorf("camera with id %d doesn't exists", cameraID)
	}
}

func (m *Manager) UpdateMask(cameraID int, regions []models.CameraRegionEntity) {
	m.mu.RLock()
	reader, exists := m.mappingIDToReader[cameraID]
	m.mu.RUnlock()

	if exists {
		reader.UpdateMask(regions)
	}
}

func (m *Manager) ClearMask(cameraID int) {
	m.mu.RLock()
	reader, exists := m.mappingIDToReader[cameraID]
	m.mu.RUnlock()

	if exists {
		reader.ClearMask()
	}
}

func (m *Manager) GetReaderFPS(cameraID int) int {
	m.mu.RLock()
	reader, exists := m.mappingIDToReader[cameraID]
	m.mu.RUnlock()

	if exists {
		return reader.GetFPS()
	}

	return -1
}
