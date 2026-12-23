import logging
from datetime import datetime

import msgpack
from redis import Redis

from .frame import Frame
from .storage import EventStore
from .tracking import Detection, Track, Tracker
from .vision import Detector, InvalidJPEG


class Worker:
    """Single consumer. Keep the current frame pending until its events are durable."""

    def __init__(self, redis: Redis, queue: str, detector: Detector, tracker: Tracker, store: EventStore):
        self.redis = redis
        self.queue = queue
        self.pending = f"{queue}:processing"
        self.detector = detector
        self.tracker = tracker
        self.store = store

    def process_one(self):
        data = self.redis.lindex(self.pending, 0)
        if data is None:
            # reader_rtsp appends with RPUSH, so take from the left (FIFO).
            data = self.redis.blmove(self.queue, self.pending, timeout=2, src="LEFT", dest="RIGHT")
        if data is None:
            return
        try:
            frame = Frame.unpack(data)
        except ValueError as exc:
            logging.warning("Skipping frame: %s", exc)
            self.redis.lpop(self.pending)
            return

        key = f"{self.queue}:tracks:{frame.camera_id}"
        state = self.redis.get(key)
        previous = []
        if state:
            saved = msgpack.unpackb(state, raw=False)
            if frame.captured_at <= datetime.fromisoformat(saved["timestamp"]):
                self.redis.lpop(self.pending)
                return
            for track in saved["tracks"]:
                track["last"] = Detection(**track["last"])
                previous.append(Track(**track))

        try:
            detections = self.detector.detect(frame.jpeg)
        except InvalidJPEG as exc:
            logging.warning("Skipping camera_id=%s: %s", frame.camera_id, exc)
            self.redis.lpop(self.pending)
            return

        current, events = self.tracker.update(previous, detections, frame.photo_id)
        if events and not self.store.save(frame, events):
            self.redis.lpop(self.pending)
            return

        # Commit the per-camera snapshot and acknowledgement together in Dragonfly.
        snapshot = msgpack.packb(
            {"timestamp": frame.captured_at.isoformat(), "tracks": current}, default=vars
        )
        with self.redis.pipeline() as pipe:
            pipe.set(key, snapshot, ex=86400)
            pipe.ltrim(self.pending, 1, -1)
            pipe.execute()
