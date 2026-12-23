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
    missing_frames: int = 3

    def __post_init__(self):
        if not 0 < self.similarity <= 1 or not 0 < self.move_threshold <= 1 or self.missing_frames < 1:
            raise ValueError("Invalid MATCH_SIMILARITY, MOVE_THRESHOLD or MISSING_FRAMES")

    def _matches(self, tracks: list[Track], detections: list[Detection]) -> dict[int, int]:
        """One-to-one assignment, even when several objects share a label."""
        if not tracks or not detections:
            return {}

        old = np.asarray([t.last.embedding for t in tracks], dtype=np.float32)
        new = np.asarray([d.embedding for d in detections], dtype=np.float32)
        scores = old @ new.T
        for i, track in enumerate(tracks):
            for j, detection in enumerate(detections):
                if track.last.label != detection.label or scores[i, j] < self.similarity:
                    scores[i, j] = 0
                else:
                    # Prefer the nearest of visually similar candidates. Allow large jumps.
                    scores[i, j] += 0.2 * (1 - min(1, dist(track.last.center, detection.center)))
        rows, cols = linear_sum_assignment(scores, maximize=True)
        return {i: j for i, j in zip(rows, cols) if scores[i, j] > 0}

    def update(
        self, tracks: list[Track], detections: list[Detection], photo_id: UUID
    ) -> tuple[list[Track], list[Event]]:
        matches = self._matches(tracks, detections)
        matched = set(matches.values())
        current, events = [], []
        for i, track in enumerate(tracks):
            if i not in matches:
                if track.missed + 1 >= self.missing_frames:
                    events.append(Event("disappeared", track))
                else:
                    current.append(replace(track, missed=track.missed + 1))
                continue

            detection = detections[matches[i]]
            updated = replace(track, last=detection, missed=0)
            if dist(track.anchor, detection.center) >= self.move_threshold:
                updated = replace(updated, anchor=detection.center)
                events.append(Event("moved", updated))
            current.append(updated)

        for j, detection in enumerate(detections):
            if j not in matched:
                track = Track(str(uuid5(photo_id, str(j))), detection, detection.center)
                current.append(track)
                events.append(Event("appeared", track))
        return current, events
