package manager

type CameraNotFoundError struct {
	ErrorMessage string
	HTTPStatus   int
}
