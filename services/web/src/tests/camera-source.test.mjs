import test from 'node:test';
import assert from 'node:assert/strict';
import { buildCameraPayload, editableSource, cameraAddress, parseNetworkURL } from '../static/camera-source.mjs';

const base = {
  comment: ' Вход ', stream_url: 'rtsp://192.168.1.10:554/live',
  ip: '', port: '', fps: '', is_enabled: 'on', camera_login: '', camera_password: '',
};

test('sends only API camera fields and leaves an empty FPS to the database', () => {
  const camera = buildCameraPayload(base);
  assert.deepEqual(camera, {
    comment: 'Вход', ip: '192.168.1.10', port: 80, stream_url: base.stream_url, is_enabled: true,
  });
  assert.equal(cameraAddress(camera), '192.168.1.10:80');
  assert.equal(buildCameraPayload({ ...base, stream_url: 'http://camera.local:8080/video' }).port, 8080);
  assert.equal(buildCameraPayload({ ...base, stream_url: 'https://camera.local/video' }).port, 443);
  assert.equal(parseNetworkURL('camera.local:554/live').protocol, 'rtsp:');
});

test('sends explicit IP, HTTP port, integer FPS and unchecked status', () => {
  const fields = { ...base, ip: ' camera.lan ', port: '8081', fps: '7' };
  delete fields.is_enabled;
  assert.deepEqual(buildCameraPayload(fields), {
    comment: 'Вход', ip: 'camera.lan', port: 8081, stream_url: base.stream_url, fps: 7, is_enabled: false,
  });
  for (const fps of [1, 32767]) assert.equal(buildCameraPayload({ ...base, fps: String(fps) }).fps, fps);
});

test('credentials round trip inside stream_url without extra API fields', () => {
  const camera = buildCameraPayload({ ...base, camera_login: 'user@camera', camera_password: 'a:b@c /#' });
  assert.equal('camera_login' in camera || 'camera_password' in camera, false);
  const fields = editableSource(camera);
  assert.deepEqual(fields, { url: base.stream_url, login: 'user@camera', password: 'a:b@c /#' });
  assert.equal(buildCameraPayload({
    ...base, stream_url: fields.url, camera_login: fields.login, camera_password: fields.password,
  }).stream_url, camera.stream_url);
});

test('rejects legacy browser sources and unsupported stream addresses', () => {
  for (const stream_url of ['', 'webcam://local', 'file:///etc/passwd', 'exec:command', 'ftp://camera/video', 'https://camera/video#fragment']) {
    assert.throws(() => buildCameraPayload({ ...base, stream_url }));
  }
  assert.equal(editableSource({ stream_url: 'webcam://local' }).url, '');
  assert.throws(() => buildCameraPayload({ ...base, camera_password: 'secret' }));
});

test('rejects invalid HTTP ports and FPS', () => {
  for (const port of ['0', '65536', 'not-a-port', '1.5']) assert.throws(() => buildCameraPayload({ ...base, port }));
  for (const fps of ['0', '-1', '32768', 'abc', '1.5']) assert.throws(() => buildCameraPayload({ ...base, fps }));
});
