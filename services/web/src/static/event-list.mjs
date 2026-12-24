const BATCH_SIZE = 250;

// Keep only the fields needed by the journal. Each raw event also has a 512-value embedding.
export async function loadJournal(cameraID, api, signal, onProgress) {
  const events = new Map();
  for (let offset = 0; ; offset += BATCH_SIZE) {
    const query = new URLSearchParams({ camera_id: cameraID, limit: BATCH_SIZE, offset });
    const batch = await api(`/api/event/list?${query}`, { signal });
    signal.throwIfAborted();
    const before = events.size;
    for (const { uuid, object_id, type, created_at, confidence, photo_uuid, bbox } of batch) {
      // New arrivals can shift the offset between requests.
      if (!events.has(uuid)) {
        events.set(uuid, { uuid, object_id, type, timestamp: Date.parse(created_at), confidence, photo_uuid, bbox });
      }
    }
    if (batch.length < BATCH_SIZE || events.size === before) return [...events.values()];
    onProgress?.(events.size);
  }
}

export function nextSort(sort, field) {
  const ascending = sort.field === field && sort.direction === 'desc';
  return { field, direction: ascending ? 'asc' : 'desc' };
}

export function journalView(events, { from, to, excluded }, sort) {
  const visible = events.filter(({ object_id, timestamp }) =>
    !excluded.has(object_id) &&
    (from == null || timestamp >= from) &&
    (to == null || timestamp < to));
  const sign = sort.direction === 'asc' ? 1 : -1;
  return visible.sort((a, b) => {
    const left = a[sort.field];
    const right = b[sort.field];
    if (!Number.isFinite(left)) return Number.isFinite(right) ? 1 : 0;
    if (!Number.isFinite(right)) return -1;
    return sign * (left - right) || b.timestamp - a.timestamp;
  });
}
