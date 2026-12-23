package entities

type Image struct {
	CameraID int    `json:"camera_id" msgpack:"camera_id"`
	Img      []byte `json:"img" msgpack:"img"`
	DateTime string `json:"date_time" msgpack:"date_time"`
}
