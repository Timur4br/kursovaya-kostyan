package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProxyForwardsGatewayRequests(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/event/list":
			if r.Method != http.MethodGet || r.URL.Query().Get("camera_id") != "7" || r.URL.Query().Get("offset") != "15" || r.URL.Query().Get("created_from") != "2026-11-01T00:00:00+03:00" {
				t.Error("filter or pagination was lost by proxy")
			}
			_, _ = w.Write([]byte(`[{"camera_id":7,"type":"found"}]`))
		case "/api/camera":
			if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
				t.Error("incorrect create request")
			}
			var camera struct {
				Comment   string
				IP        string
				Port      int
				StreamURL string `json:"stream_url"`
				FPS       int
				IsEnabled bool `json:"is_enabled"`
			}
			if err := json.NewDecoder(r.Body).Decode(&camera); err != nil {
				t.Error(err)
			}
			if camera.Comment != "Entrance" || camera.IP != "192.168.1.10" || camera.Port != 80 ||
				camera.StreamURL != "rtsp://192.168.1.10:554/live" || camera.FPS != 7 || camera.IsEnabled {
				t.Error("camera body changed")
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`42`))
		case "/api/camera/42":
			if r.Method == http.MethodPut {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body["comment"] != "Edited" || body["is_enabled"] != false || body["fps"] != float64(3) {
					t.Error("update body changed")
				}
			} else if r.Method == http.MethodDelete {
				w.WriteHeader(http.StatusNoContent)
			} else {
				t.Error("unexpected camera method")
			}
		case "/api/camera/43":
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"camera_has_events"}`))
		case "/api/object/1":
			w.WriteHeader(http.StatusNotFound)
		default:
			t.Errorf("unexpected upstream request: %s", r.URL.Path)
		}
	}))
	defer upstream.Close()
	handler, err := newHandler(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path, body string
		status             int
		response           string
	}{
		{http.MethodGet, "/api/event/list?camera_id=7&offset=15&created_from=2026-11-01T00%3A00%3A00%2B03%3A00", "", http.StatusOK, `[{"camera_id":7,"type":"found"}]`},
		{http.MethodPost, "/api/camera", `{"comment":"Entrance","ip":"192.168.1.10","port":80,"stream_url":"rtsp://192.168.1.10:554/live","fps":7,"is_enabled":false}`, http.StatusCreated, "42"},
		{http.MethodPut, "/api/camera/42", `{"comment":"Edited","is_enabled":false,"fps":3}`, http.StatusOK, ""},
		{http.MethodDelete, "/api/camera/42", "", http.StatusNoContent, ""},
		{http.MethodDelete, "/api/camera/43", "", http.StatusConflict, `{"error":"camera_has_events"}`},
		{http.MethodGet, "/api/object/1", "", http.StatusNotFound, ""},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != tc.status || response.Body.String() != tc.response {
				t.Fatalf("response = %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestWebAssetsAndHealth(t *testing.T) {
	handler, err := newHandler("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/app.js", "/camera-source.mjs", "/camera-video.js", "/mjpeg.mjs", "/event-frame.mjs", "/event-list.mjs", "/object-filter.mjs", "/style.css", "/favicon.svg", "/health"} {
		t.Run(path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
			if response.Code != http.StatusOK {
				t.Fatalf("status = %d", response.Code)
			}
			if response.Header().Get("Content-Security-Policy") == "" {
				t.Fatal("missing content policy")
			}
			if response.Header().Get("Permissions-Policy") != "camera=(), microphone=()" {
				t.Fatal("browser camera and microphone access must be disabled")
			}
		})
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/missing.js", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("missing file: %d", response.Code)
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/camera/list", nil))
	if response.Code != http.StatusBadGateway {
		t.Fatalf("unavailable gateway: %d", response.Code)
	}
	body, _ := io.ReadAll(response.Result().Body)
	if !json.Valid(body) {
		t.Fatal("gateway failure must return JSON")
	}
}

func TestFrameUsesGatewayProxy(t *testing.T) {
	const path = "/api/event/4f860838-8d35-4bee-84af-aa5ce8dafa93/frame"
	const data = "\xff\xd8\xff\xe0frame\xff\xd9"
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != path {
			t.Errorf("unexpected gateway request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "image/jpeg")
		io.WriteString(w, data)
	}))
	defer gateway.Close()
	handler, err := newHandler(gateway.URL)
	if err != nil {
		t.Fatal(err)
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
	if res.Code != http.StatusOK || res.Header().Get("Content-Type") != "image/jpeg" || res.Body.String() != data {
		t.Fatal("gateway JPEG did not reach the browser intact")
	}
}

func TestInvalidGatewayURL(t *testing.T) {
	for _, target := range []string{"", "api_gateway:8080", "file:///tmp/db", "http://user:password@host", "http://host/api", "http://host?x=y", "http://host#fragment"} {
		if _, err := newHandler(target); err == nil {
			t.Errorf("accepted invalid target %q", target)
		}
	}
}
