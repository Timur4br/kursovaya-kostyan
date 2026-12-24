from dataclasses import dataclass
from datetime import UTC, datetime
from uuid import NAMESPACE_URL, UUID, uuid5

import msgpack


@dataclass(frozen=True)
class Frame:
    camera_id: int
    captured_at: datetime
    jpeg: bytes

    @property
    def photo_id(self) -> UUID:
        # A retry after a successful database commit must reuse the same keys.
        return uuid5(NAMESPACE_URL, f"kostyan/{self.camera_id}/{self.captured_at.isoformat()}")

    @classmethod
    def unpack(cls, data: bytes) -> "Frame":
        try:
            message = msgpack.unpackb(data, raw=False)
            camera_id = message["camera_id"]
            jpeg = message["img"]
            timestamp = datetime.fromisoformat(message["date_time"])
            if type(camera_id) is not int or not 0 < camera_id <= 2**31 - 1:
                raise ValueError("Invalid camera_id")
            if timestamp.tzinfo is None or not isinstance(jpeg, bytes):
                raise ValueError("Invalid timestamp or image")
            return cls(camera_id, timestamp.astimezone(UTC), jpeg)
        except (msgpack.UnpackException, KeyError, TypeError, ValueError, OverflowError) as exc:
            raise ValueError("Invalid reader_rtsp Image") from exc
