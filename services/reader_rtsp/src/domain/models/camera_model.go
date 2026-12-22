package models

type CameraInfoModel struct {
	ID          int                  `json:"id"`
	NetworkData string               `json:"network_data"`
	Config      Config               `json:"config"`
	Regions     []CameraRegionEntity `json:"zones"`
}

type CameraInfoWebModel struct {
	ID          int                  `json:"id"`
	NetworkData string               `json:"network_data"`
	Config      Config               `json:"config"`
	Regions     []CameraRegionEntity `json:"zones"`
	Status      string               `json:"status"`
}

type Config struct {
	RTSPURL string `json:"rtsp_url"`
	FPS     *int   `json:"fps"`
}

type CameraRegionEntity struct {
	ID          int           `json:"id"`
	CameraID    int           `json:"camera_id"`
	Points      []RegionPoint `json:"points"`
	Description string        `json:"description"`
}

type RegionPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}
