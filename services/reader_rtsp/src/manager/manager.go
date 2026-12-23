package manager

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"reader_rtsp/decoders"
	"reader_rtsp/entities"
	"reader_rtsp/readers"
	"reader_rtsp/senders"
)

type Manager struct {
	mapLength int32

	mappingIDToInfo   map[int]*entities.Camera
	mappingIDToReader map[int]*readers.RTSPReader
	mappingIDToSender map[int]*senders.ImageSender

	dragonflySender *senders.DragonflySender

	defaultFPS int

	wg *sync.WaitGroup
	mu sync.RWMutex
}

func NewManager() *Manager {
	manager := &Manager{
		mappingIDToInfo:   make(map[int]*entities.Camera),
		mappingIDToReader: make(map[int]*readers.RTSPReader),
		mappingIDToSender: make(map[int]*senders.ImageSender),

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

func (m *Manager) AddCamera(camera *entities.Camera) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, exists := m.mappingIDToReader[camera.ID]
	if exists {
		return fmt.Errorf("duplicate camera with id=%d", camera.ID)
	}
	if camera.Config.RTSPURL == "" {
		return fmt.Errorf("empty rtsp url")
	}
	if camera.Config.FPS == nil {
		camera.Config.FPS = &m.defaultFPS
	}

	imageSender := senders.NewImageSender(camera, m.dragonflySender)
	cameraReader, err := readers.NewRTSPReader(camera, *camera.Config.FPS, decoders.NewH264Decoder(75), imageSender.Send)
	if err != nil {
		return fmt.Errorf("error create reader: %w", err)
	}

	m.mappingIDToInfo[camera.ID] = camera
	m.mappingIDToReader[camera.ID] = cameraReader
	m.mappingIDToSender[camera.ID] = imageSender
	atomic.AddInt32(&m.mapLength, 1)
	m.wg.Add(1)

	go cameraReader.StartWithReconnect(0, 5*time.Second)

	return nil
}

func (m *Manager) GetLength() int32 {
	return atomic.LoadInt32(&m.mapLength)
}

func (m *Manager) GetCamera(cameraID int) *entities.Camera {
	m.mu.RLock()
	defer m.mu.RUnlock()

	camera, exists := m.mappingIDToInfo[cameraID]
	if !exists {
		return nil
	}

	return &entities.Camera{
		ID:          camera.ID,
		NetworkData: camera.NetworkData,
		Config:      camera.Config,
		Regions:     camera.Regions,
		Status:      m.mappingIDToReader[camera.ID].GetStatus(),
	}
}

func (m *Manager) GetCameraList() []entities.Camera {
	m.mu.RLock()
	defer m.mu.RUnlock()
	camerasInfo := make([]entities.Camera, 0)
	for _, camera := range m.mappingIDToInfo {
		camerasInfo = append(camerasInfo, entities.Camera{
			ID:          camera.ID,
			NetworkData: camera.NetworkData,
			Config:      camera.Config,
			Regions:     camera.Regions,
			Status:      m.mappingIDToReader[camera.ID].GetStatus(),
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
	} else {
		// TODO: replace with custom error type
		return fmt.Errorf("camera with id %d doesn't exists", cameraID)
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

func (m *Manager) UpdateMask(cameraID int, regions []entities.Mask) {
	// Ридер пропускает обновление, если нет ни одного полигона.
	if !slices.ContainsFunc(regions, func(mask entities.Mask) bool { return len(mask.Points) >= 3 }) {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if reader, exists := m.mappingIDToReader[cameraID]; exists {
		reader.UpdateMask(regions)
		m.mappingIDToInfo[cameraID].Regions = regions
	}
}

func (m *Manager) ClearMask(cameraID int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if reader, exists := m.mappingIDToReader[cameraID]; exists {
		reader.ClearMask()
		m.mappingIDToInfo[cameraID].Regions = nil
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
