package entities

type Camera struct {
	ID          int    `json:"id"`
	NetworkData string `json:"network_data"`
	Config      Config `json:"config"`
	Regions     []Mask `json:"masks"`
	Status      string `json:"status"`
}

type Config struct {
	RTSPURL string `json:"rtsp_url"`
	FPS     *int   `json:"fps"`
}

type Mask struct {
	ID          int     `json:"id"`
	Points      []Point `json:"points"`
	Description string  `json:"description"`
}

type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}
