package endpoint

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"api_gateway/entities"
)

func TestEnabledStreamsWithoutPagination(t *testing.T) {
	db := openTestDB(t)
	_, err := db.Exec(`INSERT INTO camera (ip, stream_url, fps, is_enabled)
		SELECT 'cam', 'rtsp://cam/' || i, i, i <> 2 FROM generate_series(1, 13) AS i;
		INSERT INTO camera (ip, stream_url) VALUES ('local', 'webcam'), ('cam', 'http://cam/live')`)
	if err != nil {
		t.Fatal(err)
	}
	resp := request(t, NewRouter(db).Router, http.MethodGet, "/internal/camera/streams", nil)
	expectStatus(t, resp, http.StatusOK)
	streams := decode[[]entities.CameraStream](t, resp)
	if len(streams) != 12 {
		t.Fatalf("got %d enabled streams, want 12", len(streams))
	}
	for _, s := range streams {
		if s.ID == 2 || s.Config.FPS != s.ID || s.Config.RTSPURL != fmt.Sprintf("rtsp://cam/%d", s.ID) {
			t.Fatalf("unexpected stream: %+v", s)
		}
	}
}

func TestCameraChangesNotifyOnlyAffectedReader(t *testing.T) {
	db := openTestDB(t)
	var mu sync.Mutex
	var calls []string
	reader := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		call := r.Method + " " + r.URL.RequestURI()
		if r.Method == http.MethodDelete {
			calls = append(calls, call)
			w.WriteHeader(http.StatusNotFound) // Already absent, including on re-enable.
			return
		}
		var s entities.CameraStream
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			t.Error(err)
		}
		calls = append(calls, fmt.Sprintf("%s %d %s %d", call, s.ID, s.Config.RTSPURL, s.Config.FPS))
		w.WriteHeader(http.StatusCreated)
	}))
	defer reader.Close()
	t.Setenv("READER_RTSP_URL", reader.URL)
	router := NewRouter(db).Router
	check := func(want ...string) {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		if !slices.Equal(calls, want) {
			t.Fatalf("reader requests = %v, want %v", calls, want)
		}
		calls = nil
	}
	const path = "/api/camera"
	create := func(enabled bool) {
		t.Helper()
		expectStatus(t, request(t, router, http.MethodPost, path, map[string]any{
			"ip": "cam", "port": 80, "is_enabled": enabled, "stream_url": "rtsp://cam/live",
		}), http.StatusCreated)
	}
	edit := func(body map[string]any) {
		t.Helper()
		expectStatus(t, request(t, router, http.MethodPut, path+"/2", body), http.StatusOK)
	}
	create(true)
	check("POST /camera 1 rtsp://cam/live 5")
	create(false)
	check()
	edit(map[string]any{"is_enabled": true})
	check("DELETE /camera/2", "POST /camera 2 rtsp://cam/live 5")
	edit(map[string]any{"fps": 7})
	check("DELETE /camera/2", "POST /camera 2 rtsp://cam/live 7")
	edit(map[string]any{"stream_url": "rtsps://cam/updated"})
	check("DELETE /camera/2", "POST /camera 2 rtsps://cam/updated 7")
	edit(map[string]any{"is_enabled": false})
	check("DELETE /camera/2")
	expectStatus(t, request(t, router, http.MethodDelete, path+"/1", nil), http.StatusOK)
	check("DELETE /camera/1")
	expectStatus(t, request(t, router, http.MethodPut, path+"/1", map[string]any{"fps": 4}), http.StatusNotFound)
	expectStatus(t, request(t, router, http.MethodDelete, path+"/1", nil), http.StatusNotFound)
	check()
}
