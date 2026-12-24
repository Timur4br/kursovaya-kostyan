import { cameraAddress, buildCameraPayload, editableSource, networkAddress, parseNetworkURL } from './camera-source.mjs';
import { renderLivePreview } from './camera-video.js';
import { createFramePreviews, setupFrameDialog } from './event-frame.mjs';
import { journalView, loadJournal, nextSort } from './event-list.mjs';
import { setupObjectFilter } from './object-filter.mjs';
const $ = (id) => document.getElementById(id);
const CAMERA_PAGE_SIZE = 8;
const state = {
  cameraPage: 0, cameraCount: 0, cameras: [], selected: null,
  cameraRequest: null, switching: new Set(),
  events: null, visibleEvents: [], eventPage: 0, previews: null,
  filters: { excluded: new Set() }, sort: { field: 'timestamp', direction: 'desc' },
  eventRequest: null, cameraBusy: false, eventBusy: false, saving: false, editingID: null, deletingID: null, deleting: false,
  objectNames: new Map(),
};
const renderObjectFilter = setupObjectFilter(state.filters.excluded, state.objectNames, applyJournalView);
const dateFormat = new Intl.DateTimeFormat('ru-RU', { day: '2-digit', month: 'short', year: 'numeric' });
const timeFormat = new Intl.DateTimeFormat('ru-RU', { hour: '2-digit', minute: '2-digit', second: '2-digit' });
const percentFormat = new Intl.NumberFormat('ru-RU', { style: 'percent', maximumFractionDigits: 1 });
const eventLabels = new Map([
  ['appeared', 'Появление'],
  ['moved', 'Перемещение'],
  ['disappeared', 'Исчезновение'],
]);

function node(tag, className, text) {
  const element = document.createElement(tag);
  if (className) element.className = className;
  if (text !== undefined) element.textContent = text;
  return element;
}
function notice(id, text = '') {
  $(id).textContent = text;
  $(id).hidden = !text;
}
function empty(container, title, description) {
  const wrapper = node('div', 'empty-state');
  wrapper.append(node('h3', '', title));
  if (description) wrapper.append(node('p', '', description));
  container.replaceChildren(wrapper);
}
function cameraName(camera) { return camera.comment?.trim() || `Камера № ${camera.id}`; }
function endpoint(entity, action, params = {}) {
  const query = new URLSearchParams();
  Object.entries(params).forEach(([key, value]) => {
    if (value !== '' && value !== null && value !== undefined) query.set(key, String(value));
  });
  return `/api/${entity}/${action}?${query}`;
}
async function api(path, options = {}) {
  let response;
  try { response = await fetch(path, options); }
  catch (error) {
    if (error.name === 'AbortError') throw error;
    throw new Error('Нет соединения с сервером.');
  }
  if (!response.ok) {
    if (response.status === 400) throw new Error('Проверьте введённые значения.');
    if (response.status === 409) throw new Error('У камеры есть события — удалить её нельзя.');
    if (response.status === 404) throw new Error('Запись не найдена. Обновите список.');
    if (response.status === 502 || response.status === 503 || response.status === 504) {
      throw new Error('Сервер недоступен. Попробуйте позже.');
    }
    throw new Error('Не удалось выполнить запрос. Попробуйте ещё раз.');
  }
  const body = await response.text();
  return body ? JSON.parse(body) : null;
}
function updateCameraPager() {
  const pages = Math.max(1, Math.ceil(state.cameraCount / CAMERA_PAGE_SIZE));
  $('camera-prev').disabled = state.cameraBusy || state.cameraPage === 0;
  $('camera-next').disabled = state.cameraBusy || state.cameraPage + 1 >= pages;
  $('camera-page').textContent = state.cameraCount ? `${state.cameraPage + 1} / ${pages}` : 'Нет камер';
}
function updateEventPager() {
  const size = Number($('event-page-size').value);
  const count = state.visibleEvents.length;
  const start = state.eventPage * size;
  $('refresh-events').disabled = state.eventBusy || !state.selected;
  $('apply-filter').disabled = !state.events;
  $('reset-filter').disabled = !state.events;
  $('exclude-button').disabled = !state.events?.length;
  $('event-count').textContent = !state.events ? '' :
    count === state.events.length ? String(count) : `${count} из ${state.events.length}`;
  $('event-prev').disabled = !state.events || state.eventPage === 0;
  $('event-next').disabled = !state.events || start + size >= count;
  $('event-page').textContent = count
    ? `${start + 1}–${Math.min(start + size, count)} из ${count} · Местное время`
    : 'Местное время';
}
function updateCameraActions() {
  const busy = !state.selected || state.switching.has(state.selected.id);
  $('edit-camera').disabled = busy;
  $('delete-camera').disabled = busy;
}
function updateCameraStatus(card, camera) {
  const status = card.querySelector('.camera-state');
  status.classList.toggle('enabled', camera.is_enabled);
  status.textContent = camera.is_enabled ? 'Включена' : 'Отключена';
  const toggle = card.querySelector('.camera-toggle');
  toggle.setAttribute('aria-checked', String(camera.is_enabled));
  toggle.title = camera.is_enabled ? 'Отключить камеру' : 'Включить камеру';
  toggle.disabled = state.switching.has(camera.id);
}
async function toggleCamera(camera, button) {
  const id = camera.id;
  if (state.switching.has(id)) return;
  const enabled = !camera.is_enabled;
  const hadFocus = document.activeElement === button;
  state.switching.add(id);
  button.disabled = true;
  updateCameraActions();
  notice('camera-error');
  try {
    await api(`/api/camera/${id}`, {
      method: 'PUT', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ is_enabled: enabled }),
    });
    const listed = state.cameras.find((item) => item.id === id);
    if (listed) listed.is_enabled = enabled;
    if (state.selected?.id === id) {
      state.selected.is_enabled = enabled;
      renderLivePreview(state.selected);
    }
    toast(enabled ? 'Камера включена' : 'Камера отключена');
    // The row may no longer fit the selected status or the current page.
    if ($('camera-status').value || state.cameraBusy) await loadCameras();
  } catch (error) {
    notice('camera-error', error.message);
  } finally {
    state.switching.delete(id);
    updateCameraActions();
    const card = $('camera-list').querySelector(`[data-camera-id="${id}"]`);
    const current = state.cameras.find((item) => item.id === id);
    if (card && current) {
      updateCameraStatus(card, current);
      if (hadFocus && document.activeElement === document.body) {
        card.querySelector('.camera-toggle').focus({ preventScroll: true });
      }
    }
  }
}
function renderCameras() {
  const list = $('camera-list');
  list.replaceChildren();
  if (!state.cameras.length) {
    empty(list, 'Камер пока нет', $('camera-status').value ? 'Попробуйте выбрать все камеры.' : 'Добавьте первую камеру.');
    return;
  }
  for (const camera of state.cameras) {
    const selected = state.selected?.id === camera.id;
    const card = node('div', `camera-card${selected ? ' selected' : ''}`);
    card.dataset.cameraId = camera.id;
    const info = node('button', 'camera-info');
    info.type = 'button';
    info.setAttribute('aria-pressed', String(selected));
    info.append(node('span', 'camera-name', cameraName(camera)),
      node('span', 'camera-address', cameraAddress(camera)),
      node('span', 'camera-state'));
    info.addEventListener('click', () => selectCamera(camera));
    const toggle = node('button', 'camera-toggle');
    toggle.type = 'button';
    toggle.setAttribute('role', 'switch');
    toggle.setAttribute('aria-label', cameraName(camera));
    toggle.addEventListener('click', () => toggleCamera(camera, toggle));
    card.append(info, toggle);
    updateCameraStatus(card, camera);
    list.append(card);
  }
}
function selectCamera(camera) {
  state.selected = camera || null;
  renderLivePreview(state.selected);
  renderCameras();
  updateCameraActions();
  if (!camera) {
    state.eventRequest?.abort();
    state.eventBusy = false;
    clearJournal();
    $('events-content').setAttribute('aria-busy', 'false');
    $('events-heading').textContent = 'События';
    $('selected-camera-detail').textContent = 'Выберите камеру';
    notice('event-error');
    empty($('journal-message'), 'Выберите камеру', 'Здесь будут её события.');
    updateEventPager();
    return;
  }
  $('events-heading').textContent = cameraName(camera);
  $('selected-camera-detail').textContent = cameraAddress(camera);
  loadEvents();
}
async function loadCameras({ selectID = null, refreshEvents = false } = {}) {
  state.cameraRequest?.abort();
  const controller = new AbortController();
  state.cameraRequest = controller;
  const options = { signal: controller.signal };
  state.cameraBusy = true;
  notice('camera-error');
  $('camera-list').setAttribute('aria-busy', 'true');
  $('camera-list').replaceChildren(node('p', 'loading', 'Загрузка…'));
  updateCameraPager();
  try {
    const filters = { is_enabled: $('camera-status').value };
    const [count, cameras] = await Promise.all([
      api(endpoint('camera', 'count', filters), options),
      api(endpoint('camera', 'list', { ...filters, limit: CAMERA_PAGE_SIZE, offset: state.cameraPage * CAMERA_PAGE_SIZE }), options),
    ]);
    if (controller.signal.aborted) return;
    const lastPage = Math.max(0, Math.ceil(count / CAMERA_PAGE_SIZE) - 1);
    if (state.cameraPage > lastPage) {
      state.cameraPage = lastPage;
      return loadCameras({ selectID, refreshEvents });
    }
    state.cameraCount = count;
    state.cameras = cameras;
    $('camera-list-caption').textContent = String(count);
    const previousID = state.selected?.id;
    let selected = cameras.find((camera) => camera.id === (selectID ?? previousID));
    if (!selected && selectID !== null) selected = await api(`/api/camera/${selectID}`, options);
    if (controller.signal.aborted) return;
    selected ||= cameras[0];
    if (selected?.id !== previousID || selectID !== null || !selected) selectCamera(selected);
    else {
      state.selected = selected;
      renderCameras();
      if (refreshEvents) selectCamera(selected);
    }
  } catch (error) {
    if (controller.signal.aborted) return;
    notice('camera-error', error.message);
    empty($('camera-list'), 'Не удалось загрузить камеры', 'Попробуйте обновить список.');
  } finally {
    if (state.cameraRequest === controller) {
      state.cameraBusy = false;
      $('camera-list').setAttribute('aria-busy', 'false');
      updateCameraPager();
    }
  }
}
async function loadObjectNames(events, signal) {
  const ids = [...new Set(events.map((event) => event.object_id))].filter((id) => !state.objectNames.has(id));
  const results = await Promise.allSettled(ids.map((id) => api(`/api/object/${id}`, { signal })));
  results.forEach((result, index) => {
    if (result.status === 'fulfilled') state.objectNames.set(ids[index], result.value.type);
  });
}
function clearJournal() {
  state.previews?.abort();
  state.events = null;
  state.visibleEvents = [];
  state.eventPage = 0;
  $('event-table').hidden = true;
  $('event-rows').replaceChildren();
  renderObjectFilter([]);
  $('excluded-tags').hidden = true;
}
function applyJournalView() {
  if (!state.events) return;
  state.visibleEvents = journalView(state.events, state.filters, state.sort);
  showEventPage(0);
}
function showEventPage(page) {
  state.eventPage = page;
  state.previews?.abort();
  updateEventPager();
  const size = Number($('event-page-size').value);
  const events = state.visibleEvents.slice(page * size, (page + 1) * size);
  const message = $('journal-message');
  const body = $('event-rows');
  body.replaceChildren();
  $('event-table').hidden = !events.length;
  if (!events.length) {
    if (state.events.length) empty(message, 'Нет подходящих событий', 'Измените период или список исключений.');
    else empty(message, 'Событий пока нет');
    return;
  }
  message.replaceChildren();
  state.previews = new AbortController();
  const preview = createFramePreviews(state.previews.signal);
  const camera = cameraName(state.selected);
  for (const event of events) {
    const row = node('tr');
    const dateCell = node('td', 'event-when');
    const date = new Date(event.timestamp);
    let timestamp = 'Дата не указана';
    if (Number.isNaN(date.getTime())) dateCell.textContent = timestamp;
    else {
      const time = node('time', 'event-time', timeFormat.format(date));
      time.dateTime = date.toISOString();
      timestamp = date.toLocaleString('ru-RU');
      time.title = timestamp;
      dateCell.append(time, node('span', 'event-date', dateFormat.format(date)));
    }
    const label = eventLabels.get(event.type) ?? event.type;
    const name = state.objectNames.get(event.object_id) || `Объект № ${event.object_id}`;
    const score = Number.isFinite(event.confidence) ? percentFormat.format(event.confidence) : '—';
    const frame = node('td', 'event-image');
    frame.append(preview(event, `${name} · ${label}`, `${camera} · ${timestamp} · Уверенность ${score}`));
    const type = node('td', 'event-kind');
    const badge = node('span', 'event-type', label);
    badge.dataset.kind = event.type;
    type.append(badge);
    const confidence = node('td', 'confidence', score);
    confidence.setAttribute('aria-label', `Уверенность ${score}`);
    row.append(frame, node('td', 'object-name', name), type, dateCell, confidence);
    body.append(row);
  }
}
async function loadEvents() {
  if (!state.selected) return;
  state.eventRequest?.abort();
  const controller = new AbortController();
  state.eventRequest = controller;
  state.eventBusy = true;
  clearJournal();
  notice('event-error');
  $('events-content').setAttribute('aria-busy', 'true');
  const loading = node('p', 'loading', 'Загрузка событий…');
  $('journal-message').replaceChildren(loading);
  updateEventPager();
  try {
    const events = await loadJournal(state.selected.id, api, controller.signal, (count) => {
      loading.textContent = `Загружено событий — ${count}…`;
    });
    await loadObjectNames(events, controller.signal);
    if (controller.signal.aborted) return;
    state.events = events;
    renderObjectFilter(events);
    applyJournalView();
  } catch (error) {
    if (controller.signal.aborted) return;
    notice('event-error', error.message);
    empty($('journal-message'), 'Не удалось загрузить события', 'Попробуйте ещё раз.');
  } finally {
    if (state.eventRequest === controller) {
      state.eventBusy = false;
      $('events-content').setAttribute('aria-busy', 'false');
      updateEventPager();
    }
  }
}
$('refresh').addEventListener('click', () => loadCameras({ refreshEvents: true }));
$('refresh-events').addEventListener('click', loadEvents);
$('camera-status').addEventListener('change', () => { state.cameraPage = 0; loadCameras(); });
$('camera-prev').addEventListener('click', () => { if (state.cameraPage > 0) { state.cameraPage--; loadCameras(); } });
$('camera-next').addEventListener('click', () => { state.cameraPage++; loadCameras(); });
function changeEventPage(delta) {
  showEventPage(state.eventPage + delta);
  $('event-table').scrollIntoView({ block: 'start' });
}
$('event-prev').addEventListener('click', () => changeEventPage(-1));
$('event-next').addEventListener('click', () => changeEventPage(1));
$('event-page-size').addEventListener('change', () => {
  if (state.events) showEventPage(0);
});
const sortButtons = document.querySelectorAll('.sort-button');
for (const button of sortButtons) {
  button.addEventListener('click', () => {
    state.sort = nextSort(state.sort, button.dataset.sort);
    for (const control of sortButtons) {
      const active = control.dataset.sort === state.sort.field;
      const ascending = state.sort.direction === 'asc';
      if (active) control.parentElement.setAttribute('aria-sort', ascending ? 'ascending' : 'descending');
      else control.parentElement.removeAttribute('aria-sort');
      control.querySelector('span').textContent = !active ? '↕' : ascending ? '↑' : '↓';
    }
    applyJournalView();
  });
}
$('event-filter').addEventListener('submit', (event) => {
  event.preventDefault();
  const from = $('created-from').value;
  const to = $('created-to').value;
  if (from && to && new Date(from) > new Date(to)) {
    notice('event-error', 'Начало периода должно быть раньше его окончания.');
    return;
  }
  notice('event-error');
  state.filters.from = from ? Date.parse(from) : null;
  // The date picker has minute precision. Include the whole final minute.
  state.filters.to = to ? Date.parse(to) + 60_000 : null;
  applyJournalView();
});
$('reset-filter').addEventListener('click', () => {
  $('event-filter').reset();
  notice('event-error');
  state.filters.from = state.filters.to = null;
  state.filters.excluded.clear();
  renderObjectFilter(state.events);
  applyJournalView();
});
function toast(message) {
  $('toast').textContent = message;
  $('toast').hidden = false;
  clearTimeout(state.toastTimeout);
  state.toastTimeout = setTimeout(() => { $('toast').hidden = true; }, 4500);
}
function openCameraDialog(camera = null) {
  if (state.saving) return;
  renderLivePreview(state.selected);
  const form = $('camera-form');
  form.reset();
  form.querySelector('.camera-details').open = false;
  state.editingID = camera?.id ?? null;
  const fields = form.elements;
  for (const name of ['ip', 'port']) delete fields.namedItem(name).dataset.derived;
  fields.namedItem('fps').placeholder = camera?.fps ?? 'По умолчанию';
  if (camera) {
    const source = editableSource(camera);
    for (const name of ['comment', 'fps']) fields.namedItem(name).value = camera[name] ?? '';
    fields.namedItem('stream_url').value = source.url;
    fields.namedItem('camera_login').value = source.login;
    fields.namedItem('camera_password').value = source.password;
    fields.namedItem('is_enabled').checked = camera.is_enabled;
    if (source.url) {
      updateCameraAddress();
      fields.namedItem('ip').value = camera.ip;
      fields.namedItem('port').value = camera.port;
    }
  }
  $('dialog-title').textContent = camera ? 'Изменить камеру' : 'Добавить камеру';
  $('save-camera').textContent = camera ? 'Сохранить' : 'Добавить камеру';
  notice('form-error');
  $('camera-dialog').showModal();
}
function updateCameraAddress() {
  const fields = $('camera-form').elements;
  let address;
  try { address = networkAddress(parseNetworkURL(fields.namedItem('stream_url').value)); }
  catch { return; } // Show address errors on submit.
  for (const [name, value] of Object.entries(address)) {
    const field = fields.namedItem(name);
    if (!field.value || field.value === field.dataset.derived) field.value = value;
    field.dataset.derived = value;
  }
}
$('camera-form').elements.namedItem('stream_url').addEventListener('change', updateCameraAddress);
$('camera-dialog').addEventListener('cancel', (event) => { if (state.saving) event.preventDefault(); });
$('open-camera-dialog').addEventListener('click', () => openCameraDialog());
$('edit-camera').addEventListener('click', () => { if (state.selected) openCameraDialog(state.selected); });
for (const id of ['close-dialog', 'cancel-dialog']) $(id).addEventListener('click', () => $('camera-dialog').close());
$('camera-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  if (state.saving) return;
  const form = $('camera-form');
  let camera;
  try {
    camera = buildCameraPayload(Object.fromEntries(new FormData(form)));
  } catch (error) { notice('form-error', error.message); return; }
  const editingID = state.editingID;
  state.saving = true;
  for (const id of ['close-dialog', 'cancel-dialog', 'save-camera']) $(id).disabled = true;
  $('save-camera').textContent = 'Сохраняем…';
  notice('form-error');
  try {
    const result = await api(editingID === null ? '/api/camera' : `/api/camera/${editingID}`, {
      method: editingID === null ? 'POST' : 'PUT',
      headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(camera),
    });
    const id = editingID ?? result;
    $('camera-dialog').close();
    form.reset();
    toast(editingID === null ? 'Камера добавлена' : 'Изменения сохранены');
    $('camera-status').value = '';
    try {
      if (editingID === null) {
        const total = await api('/api/camera/count');
        state.cameraPage = Math.max(0, Math.ceil(total / CAMERA_PAGE_SIZE) - 1);
      }
      await loadCameras({ selectID: id });
    } catch {
      notice('camera-error', 'Изменения сохранены, но список не обновился. Нажмите «Обновить».');
    }
  } catch (error) { notice('form-error', error.message); }
  finally {
    state.saving = false;
    for (const id of ['close-dialog', 'cancel-dialog', 'save-camera']) $(id).disabled = false;
    $('save-camera').textContent = state.editingID === null ? 'Добавить камеру' : 'Сохранить';
  }
});
$('delete-camera').addEventListener('click', () => {
  if (!state.selected || state.deleting) return;
  state.deletingID = state.selected.id;
  $('delete-caption').textContent = `Камера «${cameraName(state.selected)}» будет удалена.`;
  notice('delete-error');
  $('delete-dialog').showModal();
});
$('cancel-delete').addEventListener('click', () => $('delete-dialog').close());
$('delete-dialog').addEventListener('cancel', (event) => { if (state.deleting) event.preventDefault(); });
$('delete-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  if (state.deleting || state.deletingID === null) return;
  const id = state.deletingID;
  state.deleting = true;
  $('confirm-delete').disabled = true;
  $('cancel-delete').disabled = true;
  $('confirm-delete').textContent = 'Удаляем…';
  notice('delete-error');
  try {
    await api(`/api/camera/${id}`, { method: 'DELETE' });
    $('delete-dialog').close();
    if (state.selected?.id === id) selectCamera(null);
    toast('Камера удалена');
    await loadCameras({ refreshEvents: true });
  } catch (error) { notice('delete-error', error.message); }
  finally {
    state.deleting = false;
    $('confirm-delete').disabled = false;
    $('cancel-delete').disabled = false;
    $('confirm-delete').textContent = 'Удалить камеру';
  }
});
setupFrameDialog();
loadCameras();
