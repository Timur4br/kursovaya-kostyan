from dataclasses import dataclass, replace
from math import dist
from uuid import UUID, uuid5

import numpy as np
from scipy.optimize import linear_sum_assignment


@dataclass(frozen=True)
class Detection:
    label: str
    confidence: float
    bbox: tuple[float, float, float, float]  # normalized xyxy
    embedding: list[float]  # unit vector

    @property
    def center(self) -> tuple[float, float]:
        left, top, right, bottom = self.bbox
        return (left + right) / 2, (top + bottom) / 2


@dataclass(frozen=True)
class Track:
    id: str
    last: Detection
    anchor: tuple[float, float]  # center at the last appeared/moved event
    missed: int = 0


@dataclass(frozen=True)
class Event:
    kind: str
    track: Track


@dataclass(frozen=True)
class Tracker:
    similarity: float = 0.75
    move_threshold: float = 0.08
    missing_frames: int = 6
    new_confidence: float = 0.4
    track_confidence: float = 0.2

    def __post_init__(self):
        if not 0 < self.similarity <= 1 or not 0 < self.move_threshold <= 1 or self.missing_frames < 1:
            raise ValueError("Invalid MATCH_SIMILARITY, MOVE_THRESHOLD or MISSING_FRAMES")
        if not 0 < self.track_confidence <= self.new_confidence <= 1:
            raise ValueError("Expected 0 < YOLO_TRACK_CONFIDENCE <= YOLO_CONFIDENCE <= 1")

    def _matches(
        self, tracks: list[Track], detections: list[Detection], *, nearby_only: bool = False
    ) -> dict[str, int]:
        """Assign each track ID at most one detection, without reusing detections."""
        if not tracks or not detections:
            return {}

        old = np.asarray([t.last.embedding for t in tracks], dtype=np.float32)
        new = np.asarray([d.embedding for d in detections], dtype=np.float32)
        scores = old @ new.T
        for i, track in enumerate(tracks):
            for j, detection in enumerate(detections):
                if track.last.label != detection.label or scores[i, j] < self.similarity:
                    scores[i, j] = 0
                    continue
                distance = dist(track.last.center, detection.center)
                if nearby_only and distance >= self.move_threshold:
                    scores[i, j] = 0
                    continue
                scores[i, j] += 0.2 * (1 - min(1, distance))
        rows, cols = linear_sum_assignment(scores, maximize=True)
        return {tracks[i].id: j for i, j in zip(rows, cols) if scores[i, j] > 0}

    def update(
        self, tracks: list[Track], detections: list[Detection], photo_id: UUID
    ) -> tuple[list[Track], list[Event]]:
        strong = [d for d in detections if d.confidence >= self.new_confidence]
        weak = [d for d in detections if self.track_confidence <= d.confidence < self.new_confidence]
        matches = self._matches(tracks, strong)
        remaining = [track for track in tracks if track.id not in matches]
        confirmed = self._matches(remaining, weak, nearby_only=True)
        matched = set(matches.values())
        current, events = [], []
        for track in tracks:
            if track.id in confirmed:
                # Keep the reliable box and embedding so weak matches cannot drift.
                current.append(replace(track, missed=0))
                continue
            if track.id not in matches:
                if track.missed + 1 >= self.missing_frames:
                    events.append(Event("disappeared", track))
                else:
                    current.append(replace(track, missed=track.missed + 1))
                continue

            detection = strong[matches[track.id]]
            updated = replace(track, last=detection, missed=0)
            if dist(track.anchor, detection.center) >= self.move_threshold:
                updated = replace(updated, anchor=detection.center)
                events.append(Event("moved", updated))
            current.append(updated)

        for j, detection in enumerate(strong):
            if j not in matched:
                track = Track(str(uuid5(photo_id, str(j))), detection, detection.center)
                current.append(track)
                events.append(Event("appeared", track))
        return current, events
