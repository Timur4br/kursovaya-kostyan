import unittest
from uuid import uuid4

from src.tracking import Detection, Tracker


def item(x, color=0, label="cup", confidence=0.9):
    vector = [0.0] * 512
    vector[color] = 1.0
    return Detection(label, confidence, (x, 0.0, x + 0.1, 0.2), vector)


class TrackingTest(unittest.TestCase):
    def setUp(self):
        self.tracker = Tracker(move_threshold=0.1, missing_frames=2)
        self.tracks = []

    def step(self, *items):
        self.tracks, events = self.tracker.update(self.tracks, list(items), uuid4())
        return [(e.kind, e.track.id) for e in events]

    def test_confidence_limits(self):
        for low, high in [(0, 0.4), (0.5, 0.4), (0.2, 1.1)]:
            with self.subTest(low=low, high=high), self.assertRaisesRegex(ValueError, "YOLO_TRACK_CONFIDENCE"):
                Tracker(track_confidence=low, new_confidence=high)

    def test_weak_detection_only_confirms_a_known_object(self):
        self.tracker = Tracker()
        self.assertEqual(self.step(item(0.1, confidence=0.399)), [])
        self.assertEqual(self.tracks, [])
        self.assertEqual(self.step(item(0.1, confidence=0.4))[0][0], "appeared")
        original = self.tracks[0]
        for _ in range(5):
            self.assertEqual(self.step(), [])
        self.assertEqual(self.step(item(0.12, confidence=0.2)), [])
        self.assertEqual(self.tracks, [original])
        for _ in range(5):
            self.assertEqual(self.step(), [])
        self.assertEqual(self.step(), [("disappeared", original.id)])
        self.assertEqual(self.step(item(0.1, confidence=0.3)), [])

    def test_weak_confirmation_requires_confidence_class_similarity_and_position(self):
        self.tracker = Tracker(missing_frames=1, new_confidence=0.7, track_confidence=0.3)
        for wrong in [
            item(0.1, confidence=0.29),
            item(0.1, label="bottle", confidence=0.5),
            item(0.1, color=1, confidence=0.5),
            item(0.7, confidence=0.5),
        ]:
            with self.subTest(detection=wrong.bbox, label=wrong.label, confidence=wrong.confidence):
                self.step(item(0.1))
                self.assertEqual(self.step(item(0.1, confidence=0.5)), [])
                track_id = self.tracks[0].id
                self.assertEqual(self.step(wrong), [("disappeared", track_id)])
                self.assertEqual(self.tracks, [])

    def test_strong_detection_has_priority_over_closer_weak_one(self):
        self.step(item(0.1))
        track_id = self.tracks[0].id
        self.assertEqual(self.step(item(0.1, confidence=0.3), item(0.7)), [("moved", track_id)])
        self.assertEqual(len(self.tracks), 1)

    def test_weak_detection_confirms_only_one_remaining_track(self):
        self.step(item(0.1), item(0.15), item(0.18))
        first, second, third = self.tracks
        pair = item(0.1), item(0.11, confidence=0.3)
        self.assertEqual(self.step(*pair), [])
        self.assertEqual(self.step(*pair), [("disappeared", third.id)])
        self.assertEqual(self.tracks, [first, second])

    def test_jitter_and_gradual_motion(self):
        self.assertEqual(self.step(), [])
        self.step(item(0.1))
        track_id = self.tracks[0].id
        self.assertEqual(self.step(item(0.14)), [])
        self.assertEqual(self.step(item(0.19)), [])
        self.assertEqual(self.step(item(0.22)), [("moved", track_id)])
        self.assertEqual(self.step(item(0.21)), [])
        self.assertEqual(self.step(), [])
        self.assertEqual(self.step(item(0.21)), [])
        self.assertEqual(self.step(), [])
        self.assertEqual(self.step(), [("disappeared", track_id)])
        self.assertEqual(self.step(), [])
        self.assertEqual(self.step(item(0.21))[0][0], "appeared")
        self.assertNotEqual(self.tracks[0].id, track_id)

    def test_two_objects_can_swap_positions(self):
        self.step(item(0.1), item(0.7, 1))
        first, second = self.tracks
        self.assertNotEqual(first.id, second.id)
        self.assertEqual(self.step(item(0.7, 1), item(0.1)), [])
        self.assertEqual(self.step(item(0.1, 1), item(0.7)),
                         [("moved", first.id), ("moved", second.id)])
        self.assertEqual(self.tracks[0].last.bbox, item(0.7).bbox)

    def test_nearest_match_is_used_only_once(self):
        self.step(item(0.1), item(0.7))
        first, second = self.tracks
        self.assertEqual(self.step(item(0.71)), [])
        self.assertEqual(self.step(item(0.72)), [("disappeared", first.id)])
        self.assertEqual(self.tracks[0].id, second.id)

    def test_replacement_by_appearance_or_class(self):
        self.tracker = Tracker(missing_frames=1)
        self.step(item(0.1))
        for replacement in [item(0.1, 1), item(0.1, 1, "bottle")]:
            old_id = self.tracks[0].id
            events = self.step(replacement)
            self.assertEqual(events, [("disappeared", old_id), ("appeared", self.tracks[0].id)])
            self.assertNotEqual(self.tracks[0].id, old_id)
