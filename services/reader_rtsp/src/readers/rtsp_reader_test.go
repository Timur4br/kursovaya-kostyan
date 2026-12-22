package readers

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bluenviron/gortsplib/v5/pkg/base"
	"github.com/bluenviron/gortsplib/v5/pkg/conn"
	"github.com/bluenviron/gortsplib/v5/pkg/liberrors"
	"github.com/pion/rtp"

	"reader_rtsp/domain/models"
)

type testDecoder struct{}

func (testDecoder) Initialize() error                { return nil }
func (testDecoder) Close()                           {}
func (testDecoder) SetPolygonsMask([][]models.Point) {}
func (testDecoder) ClearMask()                       {}
func (testDecoder) Decode([][]byte) ([]byte, error)  { return []byte{1}, nil }

type stageDecoder struct{ testDecoder }

func (stageDecoder) Decode(au [][]byte) ([]byte, error) {
	switch au[0][0] {
	case 0:
		return nil, errors.New("bad H264")
	case 1:
		return nil, nil
	default:
		return au[0], nil
	}
}

func TestFrameStageCounters(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		camera := &models.CameraInfoModel{ID: 8, Config: models.Config{RTSPURL: "rtsp://localhost/test"}}
		r, err := NewRTSPReader(camera, 5, stageDecoder{}, func(jpeg []byte) (int, error) {
			if jpeg[0] == 3 {
				return 0, errors.New("send timeout")
			}
			return 1, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		defer r.StopProcess()
		go r.processFrame(r.ctx)
		synctest.Wait()
		for i := byte(0); i <= 4; i++ {
			if i >= 3 {
				time.Sleep(200 * time.Millisecond)
			}
			r.auChan <- [][]byte{{i}}
			synctest.Wait()
		}
		s := &r.stats
		if s.decodeErrors.Load() != 1 || s.noFrame.Load() != 1 ||
			s.jpeg.Load() != 3 || s.fpsSkipped.Load() != 1 ||
			s.sendErrors.Load() != 1 || s.sent.Load() != 1 {
			t.Fatal("wrong decode, rate limit or delivery counters")
		}
		r.logStats()
		if s.decodeErrors.Load() != 0 || s.sent.Load() != 0 {
			t.Fatal("counters not reset after report")
		}
	})
}

// Use the real gortsplib client and a loopback camera up to SETUP.
func serveRTSP(listener net.Listener, setup func(*conn.Conn) error) error {
	socket, err := listener.Accept()
	if err != nil {
		return err
	}
	defer socket.Close()
	socket.SetDeadline(time.Now().Add(5 * time.Second))
	c := conn.NewConn(bufio.NewReader(socket), socket)
	for {
		req, err := c.ReadRequest()
		if err != nil {
			return err
		}
		res := &base.Response{StatusCode: base.StatusOK, Header: base.Header{}}
		switch req.Method {
		case base.Options:
			res.Header["Public"] = base.HeaderValue{"DESCRIBE, SETUP, PLAY"}
		case base.Describe:
			res.Header["Content-Type"] = base.HeaderValue{"application/sdp"}
			res.Body = []byte("v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=test\r\nt=0 0\r\n" +
				"m=video 0 RTP/AVP 96\r\na=rtpmap:96 H264/90000\r\na=control:trackID=1\r\n")
		case base.Setup:
			return setup(c)
		default:
			return fmt.Errorf("unexpected RTSP method %s", req.Method)
		}
		if err := c.WriteResponse(res); err != nil {
			return err
		}
	}
}

func newTestReader(t *testing.T) (*RTSPReader, net.Listener) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	camera := &models.CameraInfoModel{ID: 8, Config: models.Config{RTSPURL: "rtsp://" + listener.Addr().String() + "/test"}}
	r, err := NewRTSPReader(camera, 20, testDecoder{}, func([]byte) (int, error) { return 1, nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.StopProcess)
	return r, listener
}

func TestSetupDisconnectThenBadStatus(t *testing.T) {
	r, listener := newTestReader(t)
	server := make(chan error, 1)
	go func() {
		// First connection closes without a SETUP response. The second explicitly rejects it.
		if err := serveRTSP(listener, func(*conn.Conn) error { return nil }); err != nil {
			server <- err
			return
		}
		server <- serveRTSP(listener, func(c *conn.Conn) error {
			return c.WriteResponse(&base.Response{StatusCode: base.StatusServiceUnavailable})
		})
	}()
	err := r.StartWithReconnect(2, 0)
	var status liberrors.ErrClientBadStatusCode
	if !errors.As(err, &status) || status.Code != 503 || !strings.Contains(err.Error(), "SETUP") {
		t.Fatalf("expected wrapped SETUP 503 after reconnect, got %v", err)
	}
	if err := <-server; err != nil {
		t.Fatal(err)
	}
}

func TestPT50DoesNotBlockVideo(t *testing.T) {
	r, listener := newTestReader(t)
	server := make(chan error, 1)
	go func() {
		server <- serveRTSP(listener, func(c *conn.Conn) error {
			if err := c.WriteResponse(&base.Response{StatusCode: base.StatusOK, Header: base.Header{
				"Transport": {"RTP/AVP/TCP;unicast;interleaved=0-1"},
			}}); err != nil {
				return err
			}
			if _, err := c.ReadRequest(); err != nil {
				return err
			}
			if err := c.WriteResponse(&base.Response{StatusCode: base.StatusOK}); err != nil {
				return err
			}
			for i, pt := range []uint8{50, 96} {
				p := rtp.Packet{
					Header:  rtp.Header{Version: 2, PayloadType: pt, SequenceNumber: uint16(i), Marker: true, SSRC: 1},
					Payload: []byte{0x65, 1},
				}
				buf, err := p.Marshal()
				if err != nil {
					return err
				}
				if err := c.WriteInterleavedFrame(&base.InterleavedFrame{Payload: buf}, make([]byte, 128)); err != nil {
					return err
				}
			}
			_, err := c.ReadRequest() // TEARDOWN
			return err
		})
	}()
	if err := r.StartOnce(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for r.stats.jpeg.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	r.StopProcess()
	if err := <-server; err != nil {
		t.Fatal(err)
	}
	if r.stats.pt50.Load() != 1 || r.stats.au.Load() != 1 || r.stats.jpeg.Load() != 1 {
		t.Fatalf("pt50=%d au=%d jpeg=%d", r.stats.pt50.Load(), r.stats.au.Load(), r.stats.jpeg.Load())
	}
}
