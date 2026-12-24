const $ = (id) => document.getElementById(id);

// Coordinates in the database refer to the full frame. Include partial edge pixels.
export function pixelBox(bbox, width, height) {
  if (!Array.isArray(bbox) || bbox.length !== 4 ||
      !bbox.every((n) => Number.isFinite(n) && n >= 0 && n <= 1)) return null;
  const [left, top, right, bottom] = bbox;
  if (right <= left || bottom <= top) return null;
  const x = Math.floor(left * width);
  const y = Math.floor(top * height);
  return { x, y, width: Math.ceil(right * width) - x, height: Math.ceil(bottom * height) - y };
}

function thumbnail(image, box) {
  const { x, y, width, height } = box ?? { x: 0, y: 0, width: image.naturalWidth, height: image.naturalHeight };
  const canvas = document.createElement('canvas');
  const scale = Math.min(1, 200 / width, 144 / height);
  canvas.width = Math.max(1, Math.round(width * scale));
  canvas.height = Math.max(1, Math.round(height * scale));
  const ctx = canvas.getContext('2d');
  ctx.imageSmoothingQuality = 'high';
  ctx.drawImage(image, x, y, width, height, 0, 0, canvas.width, canvas.height);
  return canvas;
}

function openFrame(image, box, title, detail, disappeared) {
  const canvas = $('frame-canvas');
  canvas.width = image.naturalWidth;
  canvas.height = image.naturalHeight;
  $('frame-title').textContent = title;
  $('frame-detail').textContent = detail;
  const note = $('frame-note');
  note.textContent = '';
  if (!box) note.textContent = 'У этого события нет сохранённой рамки.';
  else if (disappeared) note.textContent = 'Рамка показывает последнее известное положение объекта.';
  note.hidden = !note.textContent;
  $('frame-dialog').showModal();

  const ctx = canvas.getContext('2d');
  ctx.drawImage(image, 0, 0);
  if (box) {
    // Keep the outline visible when a large frame is scaled down for a phone.
    const scale = Math.min(canvas.clientWidth / canvas.width, canvas.clientHeight / canvas.height);
    const line = Math.max(1, Math.min(2.5 / scale, box.width / 4, box.height / 4));
    ctx.strokeStyle = 'rgba(0, 0, 0, .7)';
    ctx.lineWidth = line * 1.7;
    ctx.strokeRect(box.x, box.y, box.width, box.height);
    ctx.strokeStyle = '#baff52';
    ctx.lineWidth = line;
    ctx.strokeRect(box.x, box.y, box.width, box.height);
  }
}

export function setupFrameDialog() {
  const dialog = $('frame-dialog');
  $('close-frame').addEventListener('click', () => dialog.close());
  dialog.addEventListener('click', (event) => {
    if (event.target === dialog) dialog.close();
  });
  dialog.addEventListener('close', () => {
    if (!dialog.open) $('frame-canvas').width = 0;
  });
}

// One page may contain several events from the same JPEG. Load it once, near the viewport.
export function createFramePreviews(signal) {
  const frames = new Map();
  const pending = new WeakMap();
  const observer = new IntersectionObserver((entries) => {
    for (const { target, isIntersecting } of entries) {
      if (!isIntersecting || signal.aborted) continue;
      observer.unobserve(target);
      pending.get(target)();
    }
  }, { rootMargin: '300px' });
  signal.addEventListener('abort', () => {
    observer.disconnect();
    for (const { image } of frames.values()) image.removeAttribute('src');
    frames.clear();
  }, { once: true });

  function loadFrame(event) {
    if (!frames.has(event.photo_uuid)) {
      const image = new Image();
      image.decoding = 'async';
      image.src = `/api/event/${encodeURIComponent(event.uuid)}/frame`;
      frames.set(event.photo_uuid, { image, loaded: image.decode().then(() => image) });
    }
    return frames.get(event.photo_uuid).loaded;
  }

  return function preview(event, title, detail) {
    const button = document.createElement('button');
    button.className = 'event-preview';
    button.type = 'button';
    button.disabled = true;
    button.textContent = 'Нет кадра';
    if (!event.uuid || !event.photo_uuid) return button;
    button.textContent = 'Загрузка…';
    pending.set(button, async () => {
      try {
        const image = await loadFrame(event);
        if (signal.aborted) return;
        const box = pixelBox(event.bbox, image.naturalWidth, image.naturalHeight);
        button.replaceChildren(thumbnail(image, box));
        button.title = 'Открыть полный кадр';
        button.setAttribute('aria-label', `Открыть полный кадр. ${title}. ${detail}`);
        button.setAttribute('aria-haspopup', 'dialog');
        button.addEventListener('click', () => openFrame(image, box, title, detail, event.type === 'disappeared'));
        button.disabled = false;
      } catch {
        if (!signal.aborted) button.textContent = 'Нет кадра';
      }
    });
    observer.observe(button);
    return button;
  };
}
