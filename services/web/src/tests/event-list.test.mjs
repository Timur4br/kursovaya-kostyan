import test from 'node:test';
import assert from 'node:assert/strict';
import { journalView, loadJournal, nextSort } from '../static/event-list.mjs';

const newest = { field: 'timestamp', direction: 'desc' };
const all = { excluded: new Set() };
const rows = [
  { object_id: 1, timestamp: 300, confidence: 0.21 },
  { object_id: 2, timestamp: 100, confidence: 0.93 },
  { object_id: 3, timestamp: 200, confidence: 0.93 },
  { object_id: 4, timestamp: 400, confidence: 0.8 },
];

test('orders the complete journal by time or numeric confidence without changing the source', () => {
  const ids = (sort) => journalView(rows, all, sort).map((row) => row.object_id);
  assert.deepEqual(ids(newest), [4, 1, 3, 2]);
  assert.deepEqual(ids(nextSort(newest, 'timestamp')), [2, 3, 1, 4]);
  const highest = nextSort(newest, 'confidence');
  assert.deepEqual(ids(highest), [3, 2, 4, 1]);
  assert.deepEqual(ids(nextSort(highest, 'confidence')), [1, 4, 3, 2]);
  assert.deepEqual(rows.map((row) => row.object_id), [1, 2, 3, 4]);
});

test('combines multiple object exclusions with an inclusive start and exclusive end', () => {
  const filter = { from: 100, to: 400, excluded: new Set([1, 3]) };
  assert.deepEqual(journalView(rows, filter, newest), [rows[1]]);
  filter.excluded.add(2);
  assert.deepEqual(journalView(rows, filter, newest), []);
  assert.equal(journalView(rows, all, newest).length, 4);
});

test('loads unfiltered batches for one camera and deduplicates shifted pages before sorting', async () => {
  const signal = new AbortController().signal;
  const offsets = [];
  const events = await loadJournal(42, async (path, options) => {
    assert.equal(options.signal, signal);
    const url = new URL(path, 'http://web');
    assert.equal(url.pathname, '/api/event/list');
    assert.deepEqual([...url.searchParams.keys()].sort(), ['camera_id', 'limit', 'offset']);
    assert.equal(url.searchParams.get('camera_id'), '42');
    const limit = Number(url.searchParams.get('limit'));
    const offset = Number(url.searchParams.get('offset'));
    offsets.push(offset);
    const entry = (id) => ({
      uuid: String(id), created_at: '2026-01-01T12:00:00+05:00', object_id: 1,
      confidence: id === limit ? 1 : 0.5, embedding: [1, 2, 3],
    });
    if (!offset) return Array.from({ length: limit }, (_, i) => entry(i));
    assert.equal(offset, limit);
    return [entry(limit - 1), entry(limit)];
  }, signal);
  assert.equal(offsets.length, 2);
  assert.equal(events.length, offsets[1] + 1);
  assert.equal(events[0].timestamp, Date.parse('2026-01-01T07:00:00Z'));
  assert.ok(!('embedding' in events[0]));
  const sorted = journalView(events, all, nextSort(newest, 'confidence'));
  assert.equal(sorted[0].uuid, String(offsets[1]));
});

test('switching cameras discards an outstanding response', async () => {
  const controller = new AbortController();
  await assert.rejects(loadJournal(1, async () => {
    controller.abort();
    return [];
  }, controller.signal), { name: 'AbortError' });
});
