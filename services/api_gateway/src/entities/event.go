package entities

import "time"

type Event struct {
	UUID       string    `json:"uuid"`
	CameraID   int       `json:"camera_id" binding:"required,gt=0"`
	ObjectID   int       `json:"object_id" binding:"required,gt=0"`
	Type       string    `json:"type" binding:"required"`
	Confidence float64   `json:"confidence"`
	Embedding  []float32 `json:"embedding" binding:"required,len=512"`
	PhotoUUID  string    `json:"photo_uuid" binding:"required,uuid"`
	TrackID    *string   `json:"track_id,omitempty" binding:"omitempty,uuid"`
	// Normalized [left, top, right, bottom] coordinates in the full frame.
	BBox      []float64 `json:"bbox,omitempty" binding:"omitempty,len=4,dive,gte=0,lte=1"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (e Event) ValidBBox() bool {
	return e.BBox == nil || (len(e.BBox) == 4 && e.BBox[0] < e.BBox[2] && e.BBox[1] < e.BBox[3])
}
