package services

import (
	"log"
	"net/http"
	"slices"
	"sync"

	pgDAO "api_gateway/daos/postgres"
	"api_gateway/entities"
)

type CameraService struct {
	dao    *pgDAO.CameraDAO
	reader *readerClient

	// Serialize edits of the same ID through both the SQL write and DELETE/POST.
	edits [64]sync.Mutex
}

func NewCameraService(dao *pgDAO.CameraDAO) *CameraService {
	return &CameraService{
		dao:    dao,
		reader: newReaderClient(),
	}
}

func (s *CameraService) GetEnabledStreams() ([]entities.CameraStream, error) {
	streams, err := s.dao.GetEnabledStreams()
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(streams, func(stream entities.CameraStream) bool {
		return !isRTSP(stream.Config.RTSPURL)
	}), nil
}

func (s *CameraService) CreateCamera(camera *entities.Camera) (int, error) {
	stream, err := s.dao.CreateCamera(camera)
	if err != nil {
		log.Printf("Error create camera: %v", err)
		return 0, err
	}

	s.reader.add(http.MethodPost, stream)
	return stream.ID, nil
}

func (s *CameraService) GetCameraByID(id int) (*entities.Camera, error) {
	camera, err := s.dao.GetCameraByID(id)
	if err != nil {
		log.Printf("Error get camera: %v", err)
		return nil, err
	}

	return camera, err
}

func (s *CameraService) GetCameraList(limit, offset int, filter *entities.Filter) ([]entities.Camera, error) {
	cameras, err := s.dao.GetCameraList(limit, offset, filter)
	if err != nil {
		log.Printf("Error get camera list: %v", err)
		return nil, err
	}

	return cameras, err
}

func (s *CameraService) GetCameraCount(filter *entities.Filter) (int, error) {
	count, err := s.dao.GetCount(filter)
	if err != nil {
		log.Printf("Error get camera count: %v", err)
		return 0, err
	}

	return count, err
}

func (s *CameraService) UpdateCamera(id int, camera *entities.CameraUpdate) error {
	lock := &s.edits[uint(id)%uint(len(s.edits))]
	lock.Lock()
	defer lock.Unlock()

	stream, err := s.dao.UpdateCamera(id, camera)
	if err != nil {
		log.Printf("Error update camera: %v", err)
		return err
	}

	if s.reader.remove(id) {
		s.reader.add(http.MethodPost, stream)
	}
	return nil
}

func (s *CameraService) DeleteCamera(id int) error {
	lock := &s.edits[uint(id)%uint(len(s.edits))]
	lock.Lock()
	defer lock.Unlock()

	err := s.dao.DeleteCamera(id)
	if err != nil {
		log.Printf("Error delete camera: %v", err)
		return err
	}

	s.reader.remove(id)
	return nil
}
