import logging
import os
import time

import psycopg
from minio.error import MinioException
from redis import Redis, RedisError
from redis.backoff import NoBackoff
from redis.retry import Retry
from urllib3.exceptions import HTTPError

from .storage import EventStore, connect_db
from .tracking import Tracker
from .vision import Detector
from .worker import Worker


def main():
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    queue = os.getenv("DRAGONFLY_QUEUE", "images")
    tracker = Tracker(
        similarity=float(os.getenv("MATCH_SIMILARITY", "0.75")),
        move_threshold=float(os.getenv("MOVE_THRESHOLD", "0.08")),
        missing_frames=int(os.getenv("MISSING_FRAMES", "6")),
        new_confidence=float(os.getenv("YOLO_CONFIDENCE", "0.4")),
        track_confidence=float(os.getenv("YOLO_TRACK_CONFIDENCE", "0.2")),
    )
    detector = Detector(
        os.getenv("YOLO_MODEL", "yolo11n.pt"), os.getenv("MODEL_DEVICE", "auto"),
        int(os.getenv("YOLO_IMGSZ", "640")), tracker.track_confidence,
    )
    redis = Redis.from_url(
        "redis://" + os.environ["DRAGONFLY_URL"], socket_timeout=5,
        socket_connect_timeout=5, retry=Retry(NoBackoff(), 0),
    )
    while True:
        try:
            with connect_db() as db:
                store = EventStore(db, os.getenv("MINIO_BUCKET", "frames"))
                worker = Worker(redis, queue, detector, tracker, store)
                logging.info("Listening on %s", queue)
                while True:
                    worker.process_one()
        except (RedisError, psycopg.OperationalError, MinioException, HTTPError):
            logging.exception("Storage unavailable, retrying in 3 seconds")
            time.sleep(3)


if __name__ == "__main__":
    main()
