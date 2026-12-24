"""Exercise web, api_gateway, PostgreSQL and reader_rtsp in the Compose stack.

Only records created by this script are removed. Integration tests in
Docker Compose separately cover schema constraints and real FFmpeg decoding.
"""

import json
import os
import urllib.error
import urllib.request
import uuid

BASE = os.environ.get("CI_WEB_URL", "http://127.0.0.1:18088")
API = os.environ.get("CI_API_URL", "http://127.0.0.1:18080")
READER = os.environ.get("CI_READER_URL", "http://127.0.0.1:18082")


def request(method, path, body=None, expected=200, base=BASE):
    data = json.dumps(body).encode("utf-8") if body is not None else None
    req = urllib.request.Request(base + path, data=data, method=method,
                                 headers={"Content-Type": "application/json"})
    try:
        response = urllib.request.urlopen(req, timeout=20)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        raw = response.read()
        assert response.status == expected, f"{method} {path}: {response.status}, expected {expected}"
        if not raw:
            return None
        if "application/json" in response.headers.get("Content-Type", ""):
            return json.loads(raw)
        return raw


def check():
    camera_id = object_id = event_id = None
    try:
        assert request("GET", "/health")["status"] == "ok"
        assert request("GET", "/health", base=API)["status"] == "ok"
        assert b'camera-form' in request("GET", "/")
        for path in ["/app.js", "/camera-video.js", "/camera-source.mjs", "/style.css"]:
            assert request("GET", path), f"empty asset: {path}"

        source = "rtsp://reader_rtsp:1/live"
        camera_id = request("POST", "/api/camera", {
            "comment": "CI camera", "ip": "192.0.2.10", "port": 80,
            "stream_url": source, "is_enabled": True, "fps": 7,
        }, expected=201)
        camera_path = f"/api/camera/{camera_id}"
        reader_path = f"/camera/{camera_id}"

        def check_stream(url, fps):
            stream = request("GET", reader_path, base=READER)
            assert stream["id"] == camera_id
            assert stream["config"] == {"rtsp_url": url, "fps": fps}

        original = request("GET", camera_path)
        assert original["fps"] == 7
        check_stream(source, 7)
        request("PUT", camera_path, {"fps": 3})
        check_stream(source, 3)
        source = "rtsp://reader_rtsp:1/updated"
        request("PUT", camera_path, {"stream_url": source})
        check_stream(source, 3)
        request("PUT", camera_path, {"comment": "CI updated", "is_enabled": False})
        request("GET", reader_path, expected=404, base=READER)
        camera = request("GET", camera_path)
        assert camera["fps"] == 3 and camera["stream_url"] == source
        assert camera["comment"] == "CI updated" and camera["is_enabled"] is False
        assert camera["ip"] == original["ip"] and camera["port"] == original["port"]
        assert camera["created_at"] == original["created_at"]
        assert request("GET", f"/api/camera/count?camera_id={camera_id}&is_enabled=false") == 1
        assert len(request("GET", f"/api/camera/list?camera_id={camera_id}&limit=1&offset=0")) == 1
        request("GET", f"/live/{camera_id}", expected=409)
        request("PUT", camera_path, {"is_enabled": True})
        assert request("GET", camera_path)["is_enabled"] is True
        check_stream(source, 3)

        object_id = request("POST", "/api/object", {"type": f"ci-{uuid.uuid4()}"}, expected=201)
        embedding = [0.0] * 512
        embedding[0], embedding[-1] = 0.125, -0.25
        track_id = str(uuid.uuid4())
        bbox = [0.1, 0.2, 0.45, 0.7]
        event_id = request("POST", "/api/event", {
            "camera_id": camera_id, "object_id": object_id, "type": "appeared",
            "confidence": 0.9, "embedding": embedding, "photo_uuid": str(uuid.uuid4()),
            "track_id": track_id, "bbox": bbox,
        }, expected=201)
        event = request("GET", f"/api/event/{event_id}")
        assert event["embedding"] == embedding and event["track_id"] == track_id
        assert event["bbox"] == bbox and event["object_id"] == object_id
        filters = f"camera_id={camera_id}&type=appeared&confidence_min=0.8"
        assert request("GET", f"/api/event/count?{filters}") == 1
        assert request("GET", f"/api/event/list?{filters}&limit=15&offset=0") == [event]
        request("DELETE", camera_path, expected=409)
        assert request("GET", camera_path)["id"] == camera_id
        check_stream(source, 3)
    finally:
        if event_id is not None:
            request("DELETE", f"/api/event/{event_id}")
        if object_id is not None:
            request("DELETE", f"/api/object/{object_id}")
        if camera_id is not None:
            path = f"/api/camera/{camera_id}"
            request("DELETE", path)
            request("GET", path, expected=404)
            request("GET", f"/camera/{camera_id}", expected=404, base=READER)
            request("DELETE", path, expected=404)
    print("PASS: web proxy, camera CRUD, reader updates, FPS persistence, filters and pgvector round trip")


if __name__ == "__main__":
    check()
