package endpoint

import (
	"bytes"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api_gateway/entities"
)

func TestFrameRequiresEventUUID(t *testing.T) {
	router := NewRouter(nil).Router
	expectStatus(t, request(t, router, http.MethodGet, "/api/event/invalid/frame", nil), http.StatusBadRequest)
}

func TestEventFrame(t *testing.T) {
	db := openTestDB(t)
	const photo = "59cf974a-e113-5e62-a217-34235f590660"
	const missing = "c9cf974a-e113-5e62-a217-34235f590661"
	var jpegData bytes.Buffer
	if err := jpeg.Encode(&jpegData, image.NewRGBA(image.Rect(0, 0, 32, 24)), nil); err != nil {
		t.Fatal(err)
	}
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Authorization") == "" {
			t.Errorf("expected a signed GET request, got %s", r.Method)
		}
		switch r.URL.Path {
		case "/test-frames/" + photo + ".jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("Last-Modified", "Tue, 01 Jan 2019 00:00:00 GMT")
			w.Write(jpegData.Bytes())
		case "/test-frames/" + missing + ".jpg":
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte("<Error><Code>NoSuchKey</Code></Error>"))
		default:
			t.Errorf("unexpected storage key %q", r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer storage.Close()
	t.Setenv("MINIO_ENDPOINT", strings.TrimPrefix(storage.URL, "http://"))
	t.Setenv("MINIO_ACCESS_KEY", "test-user")
	t.Setenv("MINIO_SECRET_KEY", "test-secret")
	t.Setenv("MINIO_BUCKET", "test-frames")
	router := NewRouter(db).Router
	if _, err := db.Exec("INSERT INTO camera (ip) VALUES ('cam'); INSERT INTO objects (type) VALUES ('cup')"); err != nil {
		t.Fatal(err)
	}
	add := func(photoUUID string) string {
		t.Helper()
		event := entities.Event{
			CameraID: 1, ObjectID: 1, Type: "appeared", Confidence: 0.9,
			PhotoUUID: photoUUID, Embedding: make([]float32, 512), BBox: []float64{0.1, 0.2, 0.5, 0.75},
		}
		resp := request(t, router, http.MethodPost, "/api/event", event)
		expectStatus(t, resp, http.StatusCreated)
		return "/api/event/" + decode[string](t, resp) + "/frame"
	}
	path := add(photo)
	resp := request(t, router, http.MethodGet, path+"?photo_uuid="+missing, nil)
	expectStatus(t, resp, http.StatusOK)
	if !bytes.Equal(resp.Body.Bytes(), jpegData.Bytes()) || resp.Header().Get("Content-Type") != "image/jpeg" ||
		resp.Header().Get("Location") != "" || !strings.Contains(resp.Header().Get("Cache-Control"), "private") {
		t.Fatal("expected the original JPEG, without a redirect")
	}
	expectStatus(t, request(t, router, http.MethodGet, add(missing), nil), http.StatusNotFound)
	expectStatus(t, request(t, router, http.MethodGet, "/api/event/"+photo+"/frame", nil), http.StatusNotFound)

	t.Setenv("MINIO_ENDPOINT", "")
	router = NewRouter(db).Router
	expectStatus(t, request(t, router, http.MethodGet, path, nil), http.StatusServiceUnavailable)
	expectStatus(t, request(t, router, http.MethodGet, "/api/event/list", nil), http.StatusOK)
}
