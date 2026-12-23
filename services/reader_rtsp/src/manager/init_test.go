package manager

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestInitLoadsStreamsOnce(t *testing.T) {
	var calls atomic.Int32
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodGet || r.URL.RequestURI() != "/internal/camera/streams" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		io.WriteString(w, `[
			{"id":7,"config":{"rtsp_url":"rtsp://127.0.0.1:1/a","fps":3}},
			{"id":9,"config":{"rtsp_url":""}},
			{"id":12,"config":{"rtsp_url":"rtsp://127.0.0.1:1/b","fps":6}}
		]`)
	}))
	defer gateway.Close()
	t.Setenv("API_GATEWAY_URL", gateway.URL)
	t.Setenv("CAMERA_LOCAL_HOST", "")
	m, err := NewManager()
	if err != nil {
		t.Fatal(err)
	}
	defer m.DeleteCamera(12)
	if m.GetLength() != 2 || m.GetCamera(9) != nil {
		t.Fatalf("unexpected camera list: %+v", m.GetCameraList())
	}
	for id, fps := range map[int]int{7: 3, 12: 6} {
		camera := m.GetCamera(id)
		if camera == nil || camera.Config.FPS == nil || *camera.Config.FPS != fps {
			t.Fatalf("invalid settings for %d: %+v", id, camera)
		}
	}
	if err := m.DeleteCamera(7); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(m.DeleteCamera(7), ErrCameraNotFound) || m.GetLength() != 1 {
		t.Fatal("removing a missing camera affected another stream")
	}
	if calls.Load() != 1 {
		t.Fatalf("gateway requests: %d", calls.Load())
	}
}

func TestInitDoesNotRetryUnavailableGateway(t *testing.T) {
	var calls atomic.Int32
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer gateway.Close()
	t.Setenv("API_GATEWAY_URL", gateway.URL)
	if _, err := NewManager(); err == nil || calls.Load() != 1 {
		t.Fatalf("init error = %v, requests = %d", err, calls.Load())
	}
}

func TestCameraURL(t *testing.T) {
	for raw, want := range map[string]string{
		"rtsp://user:p%40ss@localhost:8554/live?x=y": "rtsp://user:p%40ss@host.docker.internal:8554/live?x=y",
		"rtsps://[::1]/cam":                          "rtsps://host.docker.internal/cam",
		"rtsp://192.0.2.1:554/live":                  "rtsp://192.0.2.1:554/live",
	} {
		if got := cameraURL(raw, "host.docker.internal"); got != want {
			t.Errorf("cameraURL(%q) = %q, want %q", raw, got, want)
		}
	}
}
