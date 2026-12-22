package decoders

/*
#cgo pkg-config: libavcodec libavutil libswscale
#cgo LDFLAGS: -ljpeg
#include <libavcodec/avcodec.h>
#include <libavutil/imgutils.h>
#include <jpeglib.h>
#include <stdlib.h>
#include <string.h>
#include <stdbool.h>

typedef struct {
    unsigned char *data;
    unsigned long size;
} jpeg_buffer_t;

static jpeg_buffer_t* encode_yuv_to_jpeg(
    uint8_t *y_data, int y_linesize,
    uint8_t *u_data, int u_linesize,
    uint8_t *v_data, int v_linesize,
    int width, int height, int quality,
    uint8_t *rgb_buffer,
    uint8_t *mask_bitmap,
    bool mask_enabled
) {
    for (int y = 0; y < height; y++) {
        for (int x = 0; x < width; x++) {
            int rgb_idx = (y * width + x) * 3;

            if (mask_enabled && mask_bitmap && mask_bitmap[y * width + x] == 0) {
                rgb_buffer[rgb_idx + 0] = 0;
                rgb_buffer[rgb_idx + 1] = 0;
                rgb_buffer[rgb_idx + 2] = 0;
                continue;
            }

            // Обычная YUV → RGB конвертация
            int y_idx = y * y_linesize + x;
            int u_idx = (y / 2) * u_linesize + (x / 2);
            int v_idx = (y / 2) * v_linesize + (x / 2);

            int Y = y_data[y_idx];
            int U = u_data[u_idx] - 128;
            int V = v_data[v_idx] - 128;

            int R = Y + (int)(1.402f * V);
            int G = Y - (int)(0.344136f * U) - (int)(0.714136f * V);
            int B = Y + (int)(1.772f * U);

            if (R < 0) R = 0; if (R > 255) R = 255;
            if (G < 0) G = 0; if (G > 255) G = 255;
            if (B < 0) B = 0; if (B > 255) B = 255;

            rgb_buffer[rgb_idx + 0] = (uint8_t)R;
            rgb_buffer[rgb_idx + 1] = (uint8_t)G;
            rgb_buffer[rgb_idx + 2] = (uint8_t)B;
        }
    }

    // Кодируем RGB → JPEG
    struct jpeg_compress_struct cinfo;
    struct jpeg_error_mgr jerr;

    cinfo.err = jpeg_std_error(&jerr);
    jpeg_create_compress(&cinfo);

    jpeg_buffer_t *buf = (jpeg_buffer_t *)malloc(sizeof(jpeg_buffer_t));
    if (!buf) return NULL;
    buf->data = NULL;
    buf->size = 0;

    jpeg_mem_dest(&cinfo, &buf->data, &buf->size);

    cinfo.image_width = width;
    cinfo.image_height = height;
    cinfo.input_components = 3;
    cinfo.in_color_space = JCS_RGB;

    jpeg_set_defaults(&cinfo);
    jpeg_set_quality(&cinfo, quality, TRUE);

    jpeg_start_compress(&cinfo, TRUE);

    JSAMPROW row_pointer[1];
    while (cinfo.next_scanline < cinfo.image_height) {
        row_pointer[0] = &rgb_buffer[cinfo.next_scanline * width * 3];
        jpeg_write_scanlines(&cinfo, row_pointer, 1);
    }

    jpeg_finish_compress(&cinfo);
    jpeg_destroy_compress(&cinfo);

    return buf;
}

static void free_jpeg_buffer(jpeg_buffer_t *buf) {
    if (buf) {
        if (buf->data) free(buf->data);
        free(buf);
    }
}
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"unsafe"

	"reader_rtsp/domain/models"
)

type H264Decoder struct {
	codecCtx *C.AVCodecContext
	width    int
	height   int
	quality  int // 1-100, bigger -> better

	rgbBuffer *C.uint8_t
	rgbSize   int

	polygons    [][]models.Point
	maskBitmap  *C.uint8_t
	maskWidth   int
	maskHeight  int
	maskEnabled bool

	mu          sync.Mutex
	initialized bool
	closeOnce   sync.Once
}

func NewH264Decoder(quality int) *H264Decoder {
	if quality < 1 {
		quality = 1
	}
	if quality > 100 {
		quality = 100
	}
	return &H264Decoder{quality: quality}
}

func (d *H264Decoder) SetPolygonsMask(polygons [][]models.Point) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.polygons = polygons
	d.maskEnabled = len(polygons) > 0

	if d.width > 0 && d.height > 0 {
		d.rasterizeMaskLocked(d.width, d.height)
	}
}

func (d *H264Decoder) ClearMask() {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.maskEnabled = false
	d.polygons = nil
	if d.maskBitmap != nil {
		C.free(unsafe.Pointer(d.maskBitmap))
		d.maskBitmap = nil
	}
}

func (d *H264Decoder) rasterizeMaskLocked(width, height int) {
	// Освобождаем старый bitmap если размер изменился
	if d.maskBitmap != nil && (d.maskWidth != width || d.maskHeight != height) {
		C.free(unsafe.Pointer(d.maskBitmap))
		d.maskBitmap = nil
	}

	if !d.maskEnabled || len(d.polygons) == 0 {
		return
	}

	// Если размер не изменился и bitmap уже есть — не пересоздаём
	if d.maskBitmap != nil && d.maskWidth == width && d.maskHeight == height {
		return
	}

	// Выделяем bitmap в C-памяти
	bitmapSize := width * height
	d.maskBitmap = (*C.uint8_t)(C.malloc(C.size_t(bitmapSize)))
	if d.maskBitmap == nil {
		return
	}
	// Инициализируем нулями
	C.memset(unsafe.Pointer(d.maskBitmap), 0, C.size_t(bitmapSize))

	// Преобразуем полигоны в пиксельные координаты
	pixelPolygons := make([][]image.Point, len(d.polygons))
	for i, poly := range d.polygons {
		pixelPolygons[i] = make([]image.Point, len(poly))
		for j, p := range poly {
			px := int(p.X * float64(width))
			py := int(p.Y * float64(height))
			// Клиппинг
			if px < 0 {
				px = 0
			}
			if py < 0 {
				py = 0
			}
			if px >= width {
				px = width - 1
			}
			if py >= height {
				py = height - 1
			}
			pixelPolygons[i][j] = image.Pt(px, py)
		}
	}

	// Растеризуем: для каждого пикселя проверяем, попадает ли он в любой полигон
	// Используем Go-слайс как буфер, потом копируем в C-память
	goBitmap := make([]byte, bitmapSize)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if pointInAnyPolygon(x, y, pixelPolygons) {
				goBitmap[y*width+x] = 1
			}
		}
	}

	// Копируем в C-память
	C.memcpy(unsafe.Pointer(d.maskBitmap), unsafe.Pointer(&goBitmap[0]), C.size_t(bitmapSize))

	d.maskWidth = width
	d.maskHeight = height
}

// Проверка точки в полигоне (ray casting)
func pointInAnyPolygon(x, y int, polygons [][]image.Point) bool {
	for _, polygon := range polygons {
		if pointInPolygon(x, y, polygon) {
			return true
		}
	}
	return false
}

func pointInPolygon(x, y int, polygon []image.Point) bool {
	inside := false
	n := len(polygon)
	if n < 3 {
		return false
	}

	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		xi, yi := polygon[i].X, polygon[i].Y
		xj, yj := polygon[j].X, polygon[j].Y

		if yi == yj {
			continue
		}

		if (yi > y) != (yj > y) {
			crossX := float64(xj-xi)*float64(y-yi)/float64(yj-yi) + float64(xi)
			if float64(x) < crossX {
				inside = !inside
			}
		}
	}
	return inside
}

func (d *H264Decoder) Initialize() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.initialized {
		return nil
	}

	codec := C.avcodec_find_decoder(C.AV_CODEC_ID_H264)
	if codec == nil {
		return errors.New("H264 decoder not found")
	}

	d.codecCtx = C.avcodec_alloc_context3(codec)
	if d.codecCtx == nil {
		return errors.New("failed to alloc codec context")
	}

	if C.avcodec_open2(d.codecCtx, codec, nil) < 0 {
		return errors.New("failed to open codec")
	}

	d.initialized = true
	return nil
}

func (d *H264Decoder) ensureRGBBuffer(width, height int) {
	requiredSize := width * height * 3
	if d.rgbSize < requiredSize {
		if d.rgbBuffer != nil {
			C.free(unsafe.Pointer(d.rgbBuffer))
		}
		d.rgbSize = requiredSize + (requiredSize / 5)
		d.rgbBuffer = (*C.uint8_t)(C.malloc(C.size_t(d.rgbSize)))
	}
}

func (d *H264Decoder) Decode(nalus [][]byte) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if !d.initialized {
		return nil, errors.New("decoder not initialized")
	}

	totalSize := 0
	for _, nalu := range nalus {
		totalSize += len(nalu) + 4
	}
	data := make([]byte, 0, totalSize)
	startCode := []byte{0, 0, 0, 1}
	for _, nalu := range nalus {
		data = append(data, startCode...)
		data = append(data, nalu...)
	}

	avPacket := C.av_packet_alloc()
	if avPacket == nil {
		return nil, errors.New("failed to allocate AVPacket")
	}
	defer C.av_packet_free(&avPacket)

	if len(data) == 0 {
		return nil, nil
	}

	ret := C.av_new_packet(avPacket, C.int(len(data)))
	if ret < 0 {
		return nil, fmt.Errorf("av_new_packet failed: %d", ret)
	}

	C.memcpy(
		unsafe.Pointer(avPacket.data),
		unsafe.Pointer(&data[0]),
		C.size_t(len(data)),
	)

	frame := C.av_frame_alloc()
	if frame == nil {
		return nil, errors.New("failed to allocate AVFrame")
	}
	defer C.av_frame_free(&frame)

	ret = C.avcodec_send_packet(d.codecCtx, avPacket)

	// Если декодер пока не готов принимать пакет,
	// сначала забираем доступные декодированные кадры.
	var jpegBytes []byte

	if ret == -C.EAGAIN {
		drainedJPEG, received, err := d.receiveFramesLocked(frame)
		if err != nil {
			return nil, err
		}

		if !received {
			return nil, errors.New(
				"decoder returned EAGAIN without available frames",
			)
		}

		jpegBytes = drainedJPEG

		// Повторяем отправку того же пакета.
		ret = C.avcodec_send_packet(d.codecCtx, avPacket)
	}

	if ret < 0 {
		return nil, fmt.Errorf("avcodec_send_packet failed: %d", ret)
	}

	// Забираем ВСЕ доступные кадры до EAGAIN.
	decodedJPEG, _, err := d.receiveFramesLocked(frame)
	if err != nil {
		return nil, err
	}

	if decodedJPEG != nil {
		jpegBytes = decodedJPEG
	}

	return jpegBytes, nil
}

func (d *H264Decoder) Close() {
	d.closeOnce.Do(func() {
		d.mu.Lock()
		defer d.mu.Unlock()

		if d.codecCtx != nil {
			C.avcodec_close(d.codecCtx)
			C.avcodec_free_context(&d.codecCtx)
			d.codecCtx = nil
		}
		// Освобождаем RGB буфер
		if d.rgbBuffer != nil {
			C.free(unsafe.Pointer(d.rgbBuffer))
			d.rgbBuffer = nil
			d.rgbSize = 0
		}
		if d.maskBitmap != nil {
			C.free(unsafe.Pointer(d.maskBitmap))
			d.maskBitmap = nil
		}
		d.initialized = false
	})
}

func (d *H264Decoder) Reset() {
	d.Close()
	d.closeOnce = sync.Once{}
}

func (d *H264Decoder) receiveFramesLocked(
	frame *C.AVFrame,
) ([]byte, bool, error) {
	var lastJPEG []byte
	received := false

	for {
		ret := C.avcodec_receive_frame(d.codecCtx, frame)

		if ret == -C.EAGAIN || ret == C.AVERROR_EOF {
			return lastJPEG, received, nil
		}

		if ret < 0 {
			return nil, received, fmt.Errorf(
				"avcodec_receive_frame failed: %d",
				ret,
			)
		}

		jpegBytes, err := d.encodeFrameLocked(frame)
		C.av_frame_unref(frame)

		if err != nil {
			return nil, received, err
		}

		lastJPEG = jpegBytes
		received = true
	}
}

func (d *H264Decoder) encodeFrameLocked(frame *C.AVFrame) ([]byte, error) {
	width := int(frame.width)
	height := int(frame.height)

	d.ensureRGBBuffer(width, height)

	if d.maskEnabled &&
		(d.maskBitmap == nil ||
			d.maskWidth != width ||
			d.maskHeight != height) {
		d.rasterizeMaskLocked(width, height)
	}

	yData := (*C.uint8_t)(unsafe.Pointer(frame.data[0]))
	uData := (*C.uint8_t)(unsafe.Pointer(frame.data[1]))
	vData := (*C.uint8_t)(unsafe.Pointer(frame.data[2]))

	jpegBuf := C.encode_yuv_to_jpeg(
		yData, frame.linesize[0],
		uData, frame.linesize[1],
		vData, frame.linesize[2],
		C.int(width), C.int(height),
		C.int(d.quality),
		d.rgbBuffer,
		d.maskBitmap,
		C.bool(d.maskEnabled),
	)

	if jpegBuf == nil {
		return nil, errors.New("failed to encode JPEG")
	}

	defer C.free_jpeg_buffer(jpegBuf)

	jpegBytes := C.GoBytes(
		unsafe.Pointer(jpegBuf.data),
		C.int(jpegBuf.size),
	)

	return jpegBytes, nil
}
