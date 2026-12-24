import test from 'node:test';
import assert from 'node:assert/strict';
import { jpegFrames } from '../static/mjpeg.mjs';

function stream(...chunks) {
  return new ReadableStream({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(chunk);
      controller.close();
    },
  });
}
function part(bytes) {
  return Buffer.concat([
    Buffer.from(`--frame\r\nContent-type: image/jpeg\r\nContent-length: ${bytes.length}\r\n\r\n`),
    bytes, Buffer.from('\r\n'),
  ]);
}
async function decode(...chunks) {
  const images = [];
  for await (const jpeg of jpegFrames(stream(...chunks))) {
    assert.equal(jpeg.type, 'image/jpeg');
    images.push(Buffer.from(await jpeg.arrayBuffer()));
  }
  return images;
}

test('reads FFmpeg frames independently of network chunk boundaries', async () => {
  const images = [Buffer.from([255, 216, 0, 255, 217]), Buffer.from('binary\r\n--frame\r\ndata')];
  const data = Buffer.concat(images.map(part));
  assert.deepEqual(await decode(data), images);
  assert.deepEqual(await decode(...Array.from(data, (n) => Buffer.from([n]))), images);
});

test('a disconnect never displays an incomplete JPEG', async () => {
  const frame = Buffer.from([1, 2, 3, 4]);
  assert.deepEqual(await decode(part(frame), part(frame).subarray(0, -3)), [frame]);
});

test('rejects invalid headers and unbounded frame lengths', async () => {
  for (const length of ['0', 'NaN', '999999999']) {
    const header = `--frame\r\nContent-type: image/jpeg\r\nContent-length: ${length}\r\n\r\n`;
    await assert.rejects(decode(Buffer.from(header)), /Invalid MJPEG/);
  }
  await assert.rejects(decode(Buffer.from('x'.repeat(1025))), /header too large/);
});
