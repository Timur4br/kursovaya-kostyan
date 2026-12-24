package entities

import "time"

type Camera struct {
	ID        int       `json:"id"`
	Comment   string    `json:"comment"`
	IP        string    `json:"ip"`
	Port      int       `json:"port"`
	StreamURL string    `json:"stream_url"`
	FPS       *int      `json:"fps,omitempty" binding:"omitempty,gte=1,lte=32767"`
	IsEnabled bool      `json:"is_enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CameraUpdate distinguishes omitted fields from explicit empty strings or false.
type CameraUpdate struct {
	Comment   *string `json:"comment"`
	IP        *string `json:"ip" binding:"omitempty,min=1"`
	Port      *int    `json:"port" binding:"omitempty,gte=1,lte=65535"`
	StreamURL *string `json:"stream_url"`
	FPS       *int    `json:"fps" binding:"omitempty,gte=1,lte=32767"`
	IsEnabled *bool   `json:"is_enabled"`
}

// CameraStream is the subset of a saved camera needed by reader_rtsp.
type CameraStream struct {
	ID        int  `json:"id"`
	IsEnabled bool `json:"-"`
	Config    struct {
		RTSPURL string `json:"rtsp_url"`
		FPS     int    `json:"fps"`
	} `json:"config"`
}
