// FFmpeg's mpjpeg muxer includes a Content-Length for every JPEG. A network
// chunk can split a header or contain the end of one frame and the next one.
export async function* jpegFrames(stream) {
  const reader = stream.getReader();
  let header = '';
  let remaining = 0;
  let parts = [];
  try {
    while (true) {
      const { value, done } = await reader.read();
      if (done) return;
      let offset = 0;
      while (offset < value.length) {
        if (remaining === 0) {
          header += String.fromCharCode(value[offset++]);
          if (header.length > 1024) throw new Error('MJPEG header too large');
          if (!header.endsWith('\r\n\r\n')) continue;
          remaining = Number(/^Content-Length: *(\d+)\r$/im.exec(header)?.[1]);
          if (!/^Content-Type: *image\/jpeg\r$/im.test(header) ||
              !Number.isInteger(remaining) || remaining < 1 || remaining > 4 * 1024 * 1024) {
            throw new Error('Invalid MJPEG frame');
          }
          header = '';
          continue;
        }
        const length = Math.min(remaining, value.length - offset);
        parts.push(value.subarray(offset, offset + length));
        offset += length;
        remaining -= length;
        if (remaining === 0) {
          yield new Blob(parts, { type: 'image/jpeg' });
          parts = [];
        }
      }
    }
  } finally {
    reader.releaseLock();
  }
}
