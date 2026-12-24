import os
import unittest
from datetime import UTC, datetime
from unittest.mock import Mock, patch
from uuid import uuid4

import cv2
import msgpack
import numpy as np
import psycopg
from redis import Redis
from ultralytics.utils import ASSETS

from src.frame import Frame
from src.storage import EventStore, connect_db
from src.tracking import Detection, Tracker
from src.vision import Detector
from src.worker import Worker


def message(camera, second, jpeg):
    return msgpack.packb({
        "camera_id": camera, "img": jpeg,
        "date_time": f"2026-01-02T08:30:{second:02d}.123456789+05:00",
    })


class FrameTest(unittest.TestCase):
    def test_reader_format(self):
        frame = Frame.unpack(message(42, 0, b"\xff\xd8"))
        self.assertEqual(frame.camera_id, 42)
        self.assertEqual(frame.jpeg, b"\xff\xd8")
        self.assertEqual(frame.captured_at, datetime(2026, 1, 2, 3, 30, 0, 123456, UTC))

    def test_invalid_messages(self):
        for bad in [b"invalid", b"", msgpack.packb([]), message(0, 1, b"x"),
                    message(True, 1, b"x"), message(1, 99, b"x"), message(1, 1, "x")]:
            with self.assertRaises(ValueError):
                Frame.unpack(bad)


@unittest.skipUnless(os.getenv("TEST_INTEGRATION") == "1", "requires isolated Compose services")
class PipelineTest(unittest.TestCase):
    def setUp(self):
        self.db = connect_db()
        self.addCleanup(self.db.close)
        self.redis = Redis.from_url("redis://" + os.environ["DRAGONFLY_URL"])
        self.addCleanup(self.redis.close)
        self.queue = f"test-{uuid4()}"
        self.store = EventStore(self.db, self.queue)
        self.camera = self.create_camera()

    def create_camera(self):
        return self.db.execute("INSERT INTO camera(ip) VALUES ('192.0.2.1') RETURNING id").fetchone()[0]

    def rows(self, camera):
        return self.db.execute(
            """SELECT e.type, o.type, track_id, photo_uuid, bbox, e.created_at, vector_norm(embedding)
               FROM events e JOIN objects o ON o.id = e.object_id
               WHERE camera_id = %s ORDER BY e.created_at, track_id""", (camera,)
        ).fetchall()

    def test_models_queue_and_storage(self):
        tracker = Tracker(missing_frames=1)
        detector = Detector(os.environ["YOLO_MODEL"], "auto", 640, tracker.track_confidence)
        worker = Worker(self.redis, self.queue, detector, tracker, self.store)
        camera2 = self.create_camera()
        jpeg = (ASSETS / "bus.jpg").read_bytes()
        blank = cv2.imencode(".jpg", np.zeros((300, 400, 3), dtype=np.uint8))[1].tobytes()
        first = message(self.camera, 1, jpeg)
        frames = [
            first, message(camera2, 1, jpeg), b"invalid", message(self.camera, 2, b"\xff\xd8"),
            message(self.camera, 3, jpeg), message(self.camera, 0, blank),
            message(self.camera, 3, blank),  # duplicate timestamp
            message(self.camera, 4, blank), message(self.camera, 5, blank),
        ]
        self.redis.rpush(self.queue, *frames)
        for _ in frames:
            worker.process_one()
        self.assertEqual(self.redis.llen(self.queue), 0)
        self.assertEqual(self.redis.llen(worker.pending), 0)

        rows = self.rows(self.camera)
        appearances = [row for row in rows if row[0] == "appeared"]
        missing = [row for row in rows if row[0] == "disappeared"]
        self.assertEqual(len(rows), len(appearances) * 2)
        self.assertIn("bus", {r[1] for r in appearances})
        self.assertGreaterEqual(sum(r[1] == "person" for r in appearances), 2)
        self.assertEqual(len({r[2] for r in appearances}), len(appearances))
        self.assertEqual(len({r[3] for r in appearances}), 1)
        self.assertEqual([(r[2], r[4]) for r in appearances], [(r[2], r[4]) for r in missing])
        self.assertEqual(appearances[0][5], Frame.unpack(first).captured_at)
        self.assertEqual(missing[0][5].second, 4)
        for row in appearances:
            self.assertAlmostEqual(row[6], 1, places=5)
        other = self.rows(camera2)
        self.assertEqual(len(other), len(appearances))
        self.assertTrue({r[2] for r in other}.isdisjoint(r[2] for r in rows))
        self.assertEqual(len(list(self.store.minio.list_objects(self.queue))), 3)
        for event, expected in [(appearances[0], jpeg), (missing[0], blank)]:
            response = self.store.minio.get_object(self.queue, f"{event[3]}.jpg")
            with response:
                self.assertEqual(response.read(), expected)

    def test_weak_confirmation_resets_misses_without_saving_a_new_event(self):
        strong = Detection("cup", 0.43, (0.8, 0.3, 1.0, 0.6), [1.0] + [0.0] * 511)
        weak = Detection("cup", 0.27, (0.81, 0.3, 1.0, 0.6), strong.embedding)
        detector = Mock()
        detector.detect.side_effect = [[weak], [strong], [], [weak], [], []]
        tracker = Tracker(missing_frames=2)
        for second in range(1, 7):
            self.redis.rpush(self.queue, message(self.camera, second, b"frame"))
            Worker(self.redis, self.queue, detector, tracker, self.store).process_one()

        rows = self.rows(self.camera)
        self.assertEqual([(r[0], r[5].second) for r in rows], [("appeared", 2), ("disappeared", 6)])
        self.assertEqual(rows[0][2], rows[1][2])
        self.assertEqual(rows[1][4], list(strong.bbox))
        self.assertEqual(len(list(self.store.minio.list_objects(self.queue))), 2)

    def test_unknown_camera_does_not_block_queue(self):
        detector = Mock()
        detector.detect.return_value = [Detection("cup", 0.9, (0, 0, 1, 1), [1.0] + [0.0] * 511)]
        worker = Worker(self.redis, self.queue, detector, Tracker(), self.store)
        unknown_id = 2**31 - 1
        self.redis.rpush(self.queue, message(unknown_id, 1, b"x"), message(self.camera, 1, b"x"))
        with self.assertLogs(level="WARNING"):
            worker.process_one()
        self.assertIsNone(self.redis.get(f"{self.queue}:tracks:{unknown_id}"))
        self.assertEqual(self.redis.llen(worker.pending), 0)
        worker.process_one()
        self.assertEqual(self.rows(unknown_id), [])
        self.assertEqual(len(self.rows(self.camera)), 1)
        self.assertEqual(len(list(self.store.minio.list_objects(self.queue))), 1)

    def test_retry_and_movement(self):
        detector = Mock()
        worker = Worker(self.redis, self.queue, detector, Tracker(), self.store)
        vector = [1.0] + [0.0] * 511
        detector.detect.return_value = [Detection("cup", 0.95, (0.0, 0.0, 0.2, 0.2), vector)]
        self.redis.rpush(self.queue, message(self.camera, 1, b"frame"))
        with patch.object(self.store.minio, "put_object", side_effect=OSError("offline")):
            with self.assertRaises(OSError):
                worker.process_one()
        self.assertEqual(self.redis.llen(worker.pending), 1)
        self.assertEqual(self.rows(self.camera), [])
        # Simulate a second interruption after SQL commit but before acknowledgement.
        with patch.object(self.redis, "pipeline", side_effect=ConnectionError):
            with self.assertRaises(ConnectionError):
                worker.process_one()
        self.assertEqual(len(self.rows(self.camera)), 1)
        worker.process_one()
        self.assertEqual(self.redis.llen(worker.pending), 0)
        bbox = (0.5, 0.5, 0.7, 0.8)
        detector.detect.return_value = [Detection("cup", 0.91, bbox, vector)]
        self.redis.rpush(self.queue, message(self.camera, 2, b"moved"))
        Worker(self.redis, self.queue, detector, Tracker(), self.store).process_one()
        rows = self.rows(self.camera)
        self.assertEqual([r[0] for r in rows], ["appeared", "moved"])
        self.assertEqual(rows[0][2], rows[1][2])
        self.assertEqual(rows[1][4], list(bbox))
        self.assertEqual(len(list(self.store.minio.list_objects(self.queue))), 2)

    def test_invalid_bbox_constraint(self):
        frame = Frame.unpack(message(self.camera, 1, b"frame"))
        cup = Detection("cup", 0.9, (0.1, 0.2, 0.3, 0.4), [1.0] + [0.0] * 511)
        _, events = Tracker().update([], [cup], frame.photo_id)
        self.store.save(frame, events)
        for bbox in ["{}", "{0,0,2,1}", "{0,0,1}", "{0,0,1,NULL}", "{0.5,0,0.1,1}"]:
            with self.assertRaises(psycopg.errors.CheckViolation):
                self.db.execute("UPDATE events SET bbox = %s::float8[] WHERE camera_id = %s", (bbox, self.camera))
