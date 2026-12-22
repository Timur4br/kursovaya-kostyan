package readers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/bluenviron/gortsplib/v5"
	"github.com/bluenviron/gortsplib/v5/pkg/base"
	"github.com/bluenviron/gortsplib/v5/pkg/format"
	"github.com/bluenviron/gortsplib/v5/pkg/format/rtph264"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/pion/rtp"

	"reader_rtsp/domain/models"
)

type frameDecoder interface {
	Initialize() error
	Decode([][]byte) ([]byte, error)
	SetPolygonsMask([][]models.Point)
	ClearMask()
	Close()
}

type RTSPReader struct {
	cameraID int
	outFPS   int
	u        *base.URL

	framesProcessed atomic.Int32
	lastFPS         atomic.Int32
	stats           readerStats

	processFn   func([]byte) (int, error)
	auChan      chan [][]byte
	h264Decoder frameDecoder

	ctx       context.Context
	cancel    context.CancelFunc
	started   atomic.Bool
	connected atomic.Bool
	done      chan struct{}
}

func NewRTSPReader(cameraInfo *models.CameraInfoModel, maxFPS int, decoder frameDecoder, processFn func([]byte) (int, error)) (*RTSPReader, error) {
	u, err := base.ParseURL(cameraInfo.Config.RTSPURL)
	if err != nil {
		return nil, fmt.Errorf("parse RTSP URL: %w", err)
	}
	if maxFPS <= 0 || time.Second/time.Duration(maxFPS) == 0 {
		return nil, fmt.Errorf("invalid output FPS: %d", maxFPS)
	}
	ctx, cancel := context.WithCancel(context.Background())
	reader := &RTSPReader{
		cameraID:    cameraInfo.ID,
		outFPS:      maxFPS,
		processFn:   processFn,
		u:           u,
		auChan:      make(chan [][]byte, 100),
		h264Decoder: decoder,
		ctx:         ctx,
		cancel:      cancel,
		done:        make(chan struct{}),
	}
	reader.applyMask(cameraInfo.Regions)
	return reader, nil
}

// Set maxRetries = 0 for infinite retries.
func (r *RTSPReader) StartWithReconnect(maxRetries uint32, retryInterval time.Duration) error {
	return r.run(maxRetries, retryInterval, nil)
}

func (r *RTSPReader) StartOnce() error {
	ready := make(chan error, 1)
	go r.run(1, 0, ready)
	return <-ready
}

func (r *RTSPReader) run(maxRetries uint32, retryInterval time.Duration, ready chan<- error) (err error) {
	defer func() {
		if ready != nil {
			ready <- err
		}
	}()
	if !r.started.CompareAndSwap(false, true) {
		return errors.New("reader already started")
	}
	defer close(r.done)
	defer r.cancel()
	defer r.h264Decoder.Close()
	defer log.Printf("[%d] reader Exit from retrying", r.cameraID)

	if r.ctx.Err() != nil {
		return r.ctx.Err()
	}
	if err := r.h264Decoder.Initialize(); err != nil {
		log.Printf("[%d] reader stage=decoder_init error=%v", r.cameraID, err)
		return fmt.Errorf("initialize H264 decoder: %w", err)
	}
	go r.countFPS()

	for attempt := uint32(1); r.ctx.Err() == nil; attempt++ {
		log.Printf("[%d] reader connecting attempt=%d out_fps=%d", r.cameraID, attempt, r.outFPS)
		err = r.session(func() {
			if ready != nil {
				ready <- nil
				ready = nil
			}
		})
		if r.ctx.Err() != nil {
			return nil
		}
		log.Printf("[%d] reader stage=rtsp attempt=%d error=%v", r.cameraID, attempt, err)
		if maxRetries > 0 && attempt >= maxRetries {
			return err
		}
		select {
		case <-time.After(retryInterval):
		case <-r.ctx.Done():
			return nil
		}
	}
	return nil
}

// Each attempt owns its client and frame processor. Finish both before reconnecting.
func (r *RTSPReader) session(ready func()) error {
	protocol := gortsplib.ProtocolTCP
	client := &gortsplib.Client{
		Scheme: r.u.Scheme, Host: r.u.Host, Protocol: &protocol,
		OnDecodeError: r.onDecodeError,
		OnPacketsLost: func(n uint64) { r.stats.rtpLost.Add(n) },
	}
	if err := client.Start(); err != nil {
		return fmt.Errorf("start RTSP: %w", err)
	}
	ctx, cancel := context.WithCancel(r.ctx)
	stopClose := context.AfterFunc(r.ctx, client.Close)
	processed := make(chan struct{})
	go func() {
		defer close(processed)
		r.processFrame(ctx)
	}()
	defer func() {
		r.connected.Store(false)
		cancel()
		stopClose()
		client.Close()
		<-processed
		for len(r.auChan) > 0 {
			<-r.auChan
			r.stats.discarded.Add(1)
		}
	}()

	if err := r.captureRTSP(ctx, client); err != nil {
		return err
	}
	r.connected.Store(true)
	ready()
	return fmt.Errorf("lost connection: %w", client.Wait())
}

func (r *RTSPReader) GetStatus() string {
	if r.connected.Load() {
		return "alive"
	}
	return "doesn't work"
}

func (r *RTSPReader) StopProcess() {
	r.cancel()
	if r.started.Load() {
		<-r.done
	}
}

func (r *RTSPReader) GetFPS() int {
	return int(r.lastFPS.Load())
}

func (r *RTSPReader) captureRTSP(ctx context.Context, client *gortsplib.Client) error {
	desc, _, err := client.Describe(r.u)
	if err != nil {
		return fmt.Errorf("DESCRIBE: %w", err)
	}
	var forma *format.H264
	medi := desc.FindFormat(&forma)
	if medi == nil {
		return errors.New("H264 media not found")
	}
	rtpDec, err := forma.CreateDecoder()
	if err != nil {
		return fmt.Errorf("create RTP decoder: %w", err)
	}

	// Setup may return (nil, err), including for a non-200 RTSP response.
	if _, err := client.Setup(desc.BaseURL, medi, 0, 0); err != nil {
		return fmt.Errorf("SETUP: %w", err)
	}

	if forma.SPS != nil {
		r.h264Decoder.Decode([][]byte{forma.SPS})
	}
	if forma.PPS != nil {
		r.h264Decoder.Decode([][]byte{forma.PPS})
	}

	firstRandomAccess := false
	client.OnPacketRTP(medi, forma, func(pkt *rtp.Packet) {
		r.stats.rtp.Add(1)
		au, err := rtpDec.Decode(pkt)
		if err != nil {
			if err != rtph264.ErrNonStartingPacketAndNoPrevious && err != rtph264.ErrMorePacketsNeeded {
				if r.stats.unpackErrors.Add(1) == 1 {
					log.Printf("[%d] reader stage=rtp_h264 seq=%d timestamp=%d error=%v", r.cameraID, pkt.SequenceNumber, pkt.Timestamp, err)
				}
			}
			return
		}
		if !firstRandomAccess && !h264.IsRandomAccess(au) {
			r.stats.waitIDR.Add(1)
			return
		}
		firstRandomAccess = true
		r.framesProcessed.Add(1)
		r.stats.au.Add(1)
		select {
		case r.auChan <- au:
		default:
			r.stats.queueFull.Add(1)
			select {
			case r.auChan <- au:
			case <-ctx.Done():
				r.stats.discarded.Add(1)
			}
		}
	})

	if _, err := client.Play(nil); err != nil {
		return fmt.Errorf("PLAY: %w", err)
	}
	log.Printf("[%d] reader playing codec=H264 pt=%d transport=tcp", r.cameraID, forma.PayloadType())
	return nil
}

func (r *RTSPReader) processFrame(ctx context.Context) {
	ticker := time.NewTicker(time.Second / time.Duration(r.outFPS))
	defer ticker.Stop()
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case au := <-r.auChan:
			jpegBytes, err := r.h264Decoder.Decode(au)
			if err != nil {
				if r.stats.decodeErrors.Add(1) == 1 {
					log.Printf("[%d] reader stage=h264_jpeg queue=%d/%d error=%v", r.cameraID, len(r.auChan), cap(r.auChan), err)
				}
				continue
			}
			if jpegBytes == nil {
				r.stats.noFrame.Add(1)
				continue
			}
			r.stats.jpeg.Add(1)
			select {
			case <-ticker.C:
				start := time.Now()
				_, err := r.processFn(jpegBytes)
				if err != nil {
					if r.stats.sendErrors.Add(1) == 1 {
						log.Printf("[%d] reader stage=dragonfly_out duration=%s error=%v", r.cameraID, time.Since(start), err)
					}
					continue
				}
				r.stats.sent.Add(1)
			default:
				r.stats.fpsSkipped.Add(1)
			}
		}
	}
}

func (r *RTSPReader) applyMask(regions []models.CameraRegionEntity) {
	if regions == nil || len(regions) <= 0 {
		return
	}

	allPoints := [][]models.Point{}
	for _, region := range regions {
		if len(region.Points) < 3 {
			continue
		}

		regionPoint := []models.Point{}

		for _, point := range region.Points {
			regionPoint = append(regionPoint, models.Point{
				X: point.X,
				Y: point.Y,
			})
		}

		allPoints = append(allPoints, regionPoint)
	}

	if len(allPoints) > 0 {
		r.h264Decoder.SetPolygonsMask(allPoints)
	}
}

func (r *RTSPReader) UpdateMask(regions []models.CameraRegionEntity) {
	r.applyMask(regions)
}

func (r *RTSPReader) ClearMask() {
	r.h264Decoder.ClearMask()
}
