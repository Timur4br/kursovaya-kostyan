package services

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"api_gateway/entities"
)

type readerClient struct {
	baseURL string
	client  http.Client
}

func newReaderClient() *readerClient {
	return &readerClient{
		baseURL: strings.TrimRight(os.Getenv("READER_RTSP_URL"), "/"),
		client:  http.Client{Timeout: 5 * time.Second},
	}
}

func isRTSP(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "rtsp" || u.Scheme == "rtsps") && u.Hostname() != ""
}

// The database write has already committed. Keep its result even if the reader is offline.
func (r *readerClient) add(method string, stream entities.CameraStream) {
	if !stream.IsEnabled || !isRTSP(stream.Config.RTSPURL) {
		return
	}
	data, err := json.Marshal(stream)
	if err == nil {
		err = r.send(method, "/camera", bytes.NewReader(data))
	}
	if err != nil {
		log.Printf("[%d] reader %s failed: %v", stream.ID, method, err)
	}
}

func (r *readerClient) remove(id int) bool {
	if err := r.send(http.MethodDelete, "/camera/"+strconv.Itoa(id), nil); err != nil {
		log.Printf("[%d] reader DELETE failed: %v", id, err)
		return false
	}
	return true
}

func (r *readerClient) send(method, path string, body io.Reader) error {
	if r.baseURL == "" {
		return nil
	}
	req, err := http.NewRequest(method, r.baseURL+path, body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	// Enabling a previously disabled camera starts with a DELETE of a missing ID.
	if method == http.MethodDelete && resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %s", resp.Status)
	}
	return nil
}
