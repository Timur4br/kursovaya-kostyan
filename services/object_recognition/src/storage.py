import io
import json
import logging
import os
from uuid import uuid5

import psycopg
from minio import Minio

from .frame import Frame
from .tracking import Event


def connect_db() -> psycopg.Connection:
    return psycopg.connect(
        host=os.environ["DB_HOST"], port=os.getenv("DB_PORT", "5432"),
        dbname=os.environ["DB_NAME"], user=os.environ["DB_USER"],
        password=os.environ["DB_PASSWORD"], sslmode=os.getenv("DB_SSLMODE", "disable"),
        autocommit=True, connect_timeout=5,
    )


class EventStore:
    def __init__(self, db: psycopg.Connection, bucket: str):
        self.db = db
        self.bucket = bucket
        self.minio = Minio(
            os.environ["MINIO_ENDPOINT"], access_key=os.environ["MINIO_ACCESS_KEY"],
            secret_key=os.environ["MINIO_SECRET_KEY"], secure=False,
        )
        if not self.minio.bucket_exists(bucket):
            self.minio.make_bucket(bucket)

    def save(self, frame: Frame, events: list[Event]) -> bool:
        photo_id = frame.photo_id
        with self.db.transaction(), self.db.cursor() as cur:
            cur.execute("SELECT id FROM camera WHERE id = %s FOR KEY SHARE", (frame.camera_id,))
            if cur.fetchone() is None:
                logging.warning("Ignoring frame for unknown camera_id=%s", frame.camera_id)
                return False

            labels = sorted({event.track.last.label for event in events})
            cur.execute(
                "INSERT INTO objects (type) SELECT unnest(%s::text[]) ON CONFLICT (type) DO NOTHING",
                (labels,),
            )
            rows = []
            for event in events:
                obj = event.track.last
                rows.append((
                    uuid5(photo_id, event.track.id), frame.camera_id, obj.label, event.kind,
                    obj.confidence, json.dumps(obj.embedding), photo_id, event.track.id,
                    list(obj.bbox), frame.captured_at,
                ))
            cur.executemany(
                """INSERT INTO events
                   (uuid, camera_id, object_id, type, confidence, embedding, photo_uuid,
                    track_id, bbox, created_at)
                   VALUES (%s, %s, (SELECT id FROM objects WHERE type = %s), %s, %s,
                           %s::vector, %s, %s, %s, %s)
                   ON CONFLICT (uuid) DO NOTHING""",
                rows,
            )
            # A failed upload rolls back all rows for the frame. A retry overwrites
            # the same JPEG if PostgreSQL was unavailable during COMMIT.
            self.minio.put_object(
                self.bucket, f"{photo_id}.jpg", io.BytesIO(frame.jpeg), len(frame.jpeg),
                content_type="image/jpeg",
            )
        logging.info("camera_id=%d photo_uuid=%s events=%s", frame.camera_id, photo_id,
                     [event.kind for event in events])
        return True
