import { jpegFrames } from './mjpeg.mjs';

const $ = (id) => document.getElementById(id);
const canvas = $('network-video');
const context = canvas.getContext('2d', { alpha: false });
const errors = {
  400: 'Проверьте адрес потока в настройках камеры.',
  404: 'Камера не найдена. Обновите список камер.',
  409: 'Камера отключена. Обновите список камер.',
  429: 'Уже открыто четыре потока. Остановите один из них и повторите попытку.',
  503: 'На сервере недоступен FFmpeg.',
  504: 'Камера не передала первый кадр вовремя.',
};
let selected = null;
let active = null;
let timer;

function canPlay() {
  return selected?.is_enabled && /^(rtsps?|https?):\/\//i.test(selected.stream_url);
}
function display(state, title, detail) {
  const transferFocus = document.activeElement === (active ? $('start-live') : $('stop-live'));
  $('live-panel').dataset.state = state;
  $('live-placeholder').hidden = state === 'playing';
  $('live-placeholder').textContent = title;
  canvas.hidden = state !== 'playing';
  $('live-status').textContent = detail;
  $('start-live').hidden = !!active;
  $('start-live').disabled = !!active || !canPlay();
  $('start-live').textContent = state === 'failed' ? 'Повторить' : 'Смотреть';
  $('stop-live').hidden = !active;
  $('stop-live').disabled = !active;
  $('stop-live').textContent = state === 'connecting' ? 'Отменить' : 'Остановить';
  if (transferFocus) $(active ? 'stop-live' : 'start-live').focus({ preventScroll: true });
}
function releaseStream() {
  clearTimeout(timer);
  active?.abort();
  active = null;
  canvas.width = canvas.height = 0;
}
export function stopLivePreview() {
  if (!active) return;
  releaseStream();
  display('idle', 'Просмотр остановлен', 'Нажмите «Смотреть», чтобы открыть поток снова.');
}
export function renderLivePreview(camera) {
  releaseStream();
  selected = camera;
  $('live-panel').hidden = !camera;
  if (!camera) return;
  if (!camera.is_enabled) display('idle', 'Камера отключена', 'Включите её в списке камер.');
  else if (!canPlay()) display('idle', 'Нет потока', 'Укажите сетевой адрес потока в настройках камеры.');
  else display('idle', 'Нажмите «Смотреть»', 'Просмотр по запросу. Без звука и записи.');
}
async function startLivePreview() {
  if (active || !canPlay()) return;
  active = new AbortController();
  const { signal } = active;
  let playing = false;

  function fail(detail) {
    if (signal.aborted) return;
    releaseStream();
    display('failed', playing ? 'Связь с камерой потеряна' : 'Не удалось открыть поток', detail);
  }
  display('connecting', 'Подключаемся к камере…', 'Ожидаем первый кадр.');
  timer = setTimeout(() => fail(errors[504]), 18000);
  try {
    const response = await fetch(`/live/${selected.id}`, { signal, cache: 'no-store' });
    if (!response.ok) {
      fail(errors[response.status] || 'Проверьте доступность камеры, адрес и данные для входа.');
      return;
    }
    for await (const jpeg of jpegFrames(response.body)) {
      if (signal.aborted) return;
      const frame = await createImageBitmap(jpeg);
      try {
        if (signal.aborted) return;
        if (canvas.width !== frame.width || canvas.height !== frame.height) {
          canvas.width = frame.width;
          canvas.height = frame.height;
        }
        context.drawImage(frame, 0, 0);
      } finally {
        frame.close();
      }
      if (!playing) {
        playing = true;
        display('playing', '', `Видео ${canvas.width} × ${canvas.height} · Без звука и записи.`);
      }
      clearTimeout(timer);
      timer = setTimeout(() => fail('Камера перестала передавать кадры.'), 15000);
    }
    fail('Передача видео завершилась. Подключитесь снова.');
  } catch {
    fail('Проверьте соединение и повторите попытку.');
  }
}
$('start-live').addEventListener('click', startLivePreview);
$('stop-live').addEventListener('click', stopLivePreview);
window.addEventListener('pagehide', stopLivePreview);
document.addEventListener('visibilitychange', () => {
  if (document.hidden) stopLivePreview();
});
