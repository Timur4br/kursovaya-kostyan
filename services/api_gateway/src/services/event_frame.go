package services

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

var (
	ErrFrameNotFound    = errors.New("event frame not found")
	ErrFrameUnavailable = errors.New("event storage unavailable")
)

type frameStore struct {
	client *minio.Core
	bucket string
}

func newFrameStore() *frameStore {
	endpoint, bucket := os.Getenv("MINIO_ENDPOINT"), os.Getenv("MINIO_BUCKET")
	key, secret := os.Getenv("MINIO_ACCESS_KEY"), os.Getenv("MINIO_SECRET_KEY")
	if endpoint == "" || key == "" || secret == "" || bucket == "" {
		return nil
	}
	client, err := minio.NewCore(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(key, secret, ""),
		Region: "us-east-1",
		Secure: false, // MinIO is on the internal Compose network.
	})
	if err != nil {
		log.Print("Cannot initialize event storage. Check MINIO_ENDPOINT")
		return nil
	}
	return &frameStore{client: client, bucket: bucket}
}

// GetFrame resolves the storage key from the event, never from a client-supplied path.
func (s *EventService) GetFrame(ctx context.Context, eventUUID string) (io.ReadCloser, int64, error) {
	photoUUID, err := s.dao.GetPhotoUUID(ctx, eventUUID)
	if err != nil {
		return nil, 0, err
	}
	if s.frames == nil {
		return nil, 0, ErrFrameUnavailable
	}
	return s.frames.open(ctx, photoUUID)
}

func (s *frameStore) open(ctx context.Context, photoUUID string) (io.ReadCloser, int64, error) {
	body, info, _, err := s.client.GetObject(ctx, s.bucket, photoUUID+".jpg", minio.GetObjectOptions{})
	if err != nil {
		if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
			return nil, 0, ErrFrameNotFound
		}
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		log.Printf("Cannot read event frame %s: %v", photoUUID, err)
		return nil, 0, ErrFrameUnavailable
	}
	if info.ContentType != "image/jpeg" || info.Size == 0 {
		body.Close()
		return nil, 0, ErrFrameUnavailable
	}
	return body, info.Size, nil
}
