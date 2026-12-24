export function cameraAddress(camera) {
  return `${camera.ip}:${camera.port}`;
}

export function parseNetworkURL(value) {
  const raw = value.trim();
  if (!raw) throw new Error('Укажите адрес потока.');
  let source;
  try { source = new URL(/^[a-z][a-z0-9+.-]*:\/\//i.test(raw) ? raw : `rtsp://${raw}`); }
  catch { throw new Error('Не удалось разобрать адрес потока.'); }
  if (!['rtsp:', 'rtsps:', 'http:', 'https:'].includes(source.protocol) || !source.hostname || source.hash) {
    throw new Error('Нужен адрес RTSP, RTSPS, HTTP или HTTPS.');
  }
  return source;
}

export function networkAddress(source) {
  const http = source.protocol === 'http:' || source.protocol === 'https:';
  const port = http && source.port ? Number(source.port) : (source.protocol === 'https:' ? 443 : 80);
  return { ip: source.hostname, port };
}

export function buildCameraPayload(fields) {
  const source = parseNetworkURL(fields.stream_url);
  if (fields.camera_login || fields.camera_password) {
    if (!fields.camera_login) throw new Error('Укажите логин камеры.');
    source.username = fields.camera_login;
    source.password = fields.camera_password || '';
  }
  const address = networkAddress(source);
  const port = Number(fields.port || address.port);
  if (!Number.isInteger(port) || port < 1 || port > 65535) throw new Error('HTTP-порт должен быть от 1 до 65535.');
  const camera = {
    comment: fields.comment.trim(),
    ip: fields.ip.trim() || address.ip,
    port,
    stream_url: source.toString(),
    is_enabled: Boolean(fields.is_enabled),
  };
  if (fields.fps != null && fields.fps !== '') {
    const fps = Number(fields.fps);
    if (!Number.isInteger(fps) || fps < 1 || fps > 32767) throw new Error('FPS должен быть целым числом от 1 до 32767.');
    camera.fps = fps;
  }
  return camera;
}

export function editableSource(camera) {
  try {
    const source = parseNetworkURL(camera.stream_url || '');
    const login = decodeURIComponent(source.username);
    const password = decodeURIComponent(source.password);
    source.username = '';
    source.password = '';
    return { url: source.toString(), login, password };
  } catch {
    // Unsupported saved sources can be replaced with a network address.
    return { url: '', login: '', password: '' };
  }
}
