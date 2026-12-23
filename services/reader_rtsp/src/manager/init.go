package manager

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"reader_rtsp/entities"
)

func (m *Manager) init() error {
	gateway := strings.TrimRight(os.Getenv("API_GATEWAY_URL"), "/")
	if gateway == "" {
		return fmt.Errorf("API_GATEWAY_URL is required")
	}
	client := http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(gateway + "/internal/camera/streams")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("api_gateway returned %s", resp.Status)
	}
	var cameras []entities.Camera
	if err := json.NewDecoder(resp.Body).Decode(&cameras); err != nil {
		return err
	}
	for i := range cameras {
		if err := m.AddCamera(&cameras[i]); err != nil {
			// A saved URL can contain credentials. Do not log the parser error.
			log.Printf("[%d] reader skipped invalid camera configuration", cameras[i].ID)
		}
	}
	return nil
}

// In Compose a loopback URL points to the host running the camera, as in web.
func cameraURL(raw, localHost string) string {
	if localHost == "" {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || (!strings.EqualFold(u.Hostname(), "localhost") && !net.ParseIP(u.Hostname()).IsLoopback()) {
		return raw
	}
	if port := u.Port(); port != "" {
		u.Host = net.JoinHostPort(localHost, port)
	} else {
		u.Host = localHost
	}
	return u.String()
}
