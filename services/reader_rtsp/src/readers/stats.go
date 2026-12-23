package readers

import (
	"errors"
	"log"
	"sync/atomic"
	"time"

	"github.com/bluenviron/gortsplib/v5/pkg/liberrors"
)

type readerStats struct {
	rtp          atomic.Uint64
	rtpLost      atomic.Uint64
	pt50         atomic.Uint64
	rtpErrors    atomic.Uint64
	unpackErrors atomic.Uint64
	waitIDR      atomic.Uint64
	au           atomic.Uint64
	queueFull    atomic.Uint64
	discarded    atomic.Uint64
	decodeErrors atomic.Uint64
	noFrame      atomic.Uint64
	jpeg         atomic.Uint64
	fpsSkipped   atomic.Uint64
	sent         atomic.Uint64
	sendErrors   atomic.Uint64
}

func (r *RTSPReader) onDecodeError(err error) {
	var unknown liberrors.ErrClientRTPPacketUnknownPayloadType
	if errors.As(err, &unknown) && unknown.PayloadType == 50 {
		r.stats.pt50.Add(1)
		return
	}
	if r.stats.rtpErrors.Add(1) == 1 {
		log.Printf("[%d] reader stage=rtp error=%v", r.cameraID, err)
	}
}

func (r *RTSPReader) countFPS() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	report := time.NewTicker(10 * time.Second)
	defer report.Stop()
	for {
		select {
		case <-ticker.C:
			r.lastFPS.Store(r.framesProcessed.Swap(0))
		case <-report.C:
			r.logStats()
		case <-r.ctx.Done():
			return
		}
	}
}

func (r *RTSPReader) logStats() {
	s := &r.stats
	log.Printf("[%d] reader window=10s connected=%t rtp=%d rtp_lost=%d pt50=%d rtp_err=%d unpack_err=%d wait_idr=%d au=%d queue=%d/%d queue_full=%d discarded=%d decode_err=%d no_frame=%d jpeg=%d fps_skip=%d sent=%d send_err=%d",
		r.cameraID, r.connected.Load(), s.rtp.Swap(0), s.rtpLost.Swap(0), s.pt50.Swap(0),
		s.rtpErrors.Swap(0), s.unpackErrors.Swap(0), s.waitIDR.Swap(0), s.au.Swap(0),
		len(r.auChan), cap(r.auChan), s.queueFull.Swap(0), s.discarded.Swap(0),
		s.decodeErrors.Swap(0), s.noFrame.Swap(0), s.jpeg.Swap(0), s.fpsSkipped.Swap(0),
		s.sent.Swap(0), s.sendErrors.Swap(0))
}
