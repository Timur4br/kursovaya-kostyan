package pg_dao

import (
	"database/sql"
	"fmt"
	"log"

	"api_gateway/entities"
)

type CameraDAO struct {
	tableName string

	db *sql.DB
}

func NewCameraDAO(db *sql.DB) *CameraDAO {
	tableName := "camera"

	return &CameraDAO{
		tableName: tableName,

		db: db,
	}
}

const streamColumns = "id, COALESCE(stream_url, ''), fps, is_enabled"

func scanStream(row interface{ Scan(...any) error }) (entities.CameraStream, error) {
	var stream entities.CameraStream
	err := row.Scan(&stream.ID, &stream.Config.RTSPURL, &stream.Config.FPS, &stream.IsEnabled)
	return stream, err
}

func (d *CameraDAO) GetEnabledStreams() ([]entities.CameraStream, error) {
	rows, err := d.db.Query("SELECT " + streamColumns + " FROM camera WHERE is_enabled ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	streams := make([]entities.CameraStream, 0)
	for rows.Next() {
		stream, err := scanStream(rows)
		if err != nil {
			return nil, err
		}
		streams = append(streams, stream)
	}
	return streams, rows.Err()
}

func (d *CameraDAO) CreateCamera(camera *entities.Camera) (entities.CameraStream, error) {
	args := []any{camera.Comment, camera.StreamURL, camera.IP, camera.Port, camera.IsEnabled}
	fps := "DEFAULT"
	if camera.FPS != nil {
		fps = "$6"
		args = append(args, *camera.FPS)
	}
	query := fmt.Sprintf(`
	INSERT
		INTO %s
		(comment, stream_url, ip, http_port, is_enabled, fps)
	VALUES
		($1, $2, $3, $4, $5, %s)
	RETURNING %s
	`, d.tableName, fps, streamColumns)

	return scanStream(d.db.QueryRow(query, args...))
}

func (d *CameraDAO) GetCameraByID(id int) (*entities.Camera, error) {
	query := fmt.Sprintf(`
	SELECT
		id, COALESCE(comment, ''), COALESCE(stream_url, ''), ip, http_port, fps, is_enabled, created_at, updated_at
	FROM
		%s AS t
	WHERE
		t.id = $1
	`, d.tableName)

	camera := &entities.Camera{}
	err := d.db.QueryRow(query, id).Scan(
		&camera.ID, &camera.Comment, &camera.StreamURL, &camera.IP, &camera.Port, &camera.FPS, &camera.IsEnabled, &camera.CreatedAt, &camera.UpdatedAt,
	)
	if err != nil {
		log.Printf("Error get camera by [id=%d]: %v", id, err)
		return nil, err
	}

	return camera, err
}

func (d *CameraDAO) GetCameraList(limit, offset int, filter *entities.Filter) ([]entities.Camera, error) {
	query := fmt.Sprintf(`
	SELECT
		id, COALESCE(comment, ''), COALESCE(stream_url, ''), ip, http_port, fps, is_enabled, created_at, updated_at
	FROM
		%s AS c
	`, d.tableName)

	var args []interface{}
	query = addFilterByCamera(query, &args, filter)

	query += " ORDER BY id"
	query = addPagination(query, &args, limit, offset)

	rows, err := d.db.Query(query, args...)
	if err != nil {
		log.Printf("Error get camera list: %v", err)
		return nil, err
	}

	defer rows.Close()

	cameras := make([]entities.Camera, 0)

	for rows.Next() {
		camera := entities.Camera{}

		err = rows.Scan(
			&camera.ID, &camera.Comment, &camera.StreamURL, &camera.IP, &camera.Port, &camera.FPS, &camera.IsEnabled, &camera.CreatedAt, &camera.UpdatedAt,
		)
		if err != nil {
			log.Printf("Error scan camera: %v", err)
			return nil, err
		}

		cameras = append(cameras, camera)
	}

	return cameras, rows.Err()
}

func (d *CameraDAO) GetCount(filter *entities.Filter) (int, error) {
	query := fmt.Sprintf(`
	SELECT
		COUNT(*)
	FROM
		%s
	`, d.tableName)

	var args []any
	query = addFilterByCamera(query, &args, filter)

	var count int
	err := d.db.QueryRow(query, args...).Scan(&count)
	if err != nil {
		log.Printf("Error get cameras count: %v", err)
		return 0, err
	}

	return count, err
}

func (d *CameraDAO) UpdateCamera(id int, camera *entities.CameraUpdate) (entities.CameraStream, error) {
	// Merge partial updates in PostgreSQL so concurrent edits preserve omitted fields.
	query := fmt.Sprintf(`
	UPDATE
		%s
	SET
		comment = COALESCE($2, comment),
		stream_url = COALESCE($3, stream_url),
		ip = COALESCE($4, ip),
		http_port = COALESCE($5, http_port),
		is_enabled = COALESCE($6, is_enabled),
		fps = COALESCE($7, fps),
		updated_at = NOW()
	WHERE
		id = $1
	RETURNING %s
	`, d.tableName, streamColumns)

	return scanStream(d.db.QueryRow(query,
		id, camera.Comment, camera.StreamURL, camera.IP, camera.Port, camera.IsEnabled, camera.FPS,
	))
}

func (d *CameraDAO) DeleteCamera(id int) error {
	query := fmt.Sprintf(`
	DELETE
	FROM
		%s AS t
	WHERE
		t.id = $1
	`, d.tableName)

	query += " RETURNING id"
	var deletedID int
	err := d.db.QueryRow(query, id).Scan(&deletedID)
	if err != nil {
		log.Printf("Error delete camera by [id=%d]: %v", id, err)
		return err
	}

	return err
}
