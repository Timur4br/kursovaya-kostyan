import logging
import math
from itertools import batched

import cv2
import numpy as np
import torch
from torchvision.models import ResNet18_Weights, resnet18
from ultralytics import YOLO

from .tracking import Detection


class InvalidJPEG(ValueError):
    pass


def decode_jpeg(data: bytes) -> np.ndarray:
    if not data.startswith(b"\xff\xd8"):
        raise InvalidJPEG("Missing JPEG header")
    try:
        image = cv2.imdecode(np.frombuffer(data, np.uint8), cv2.IMREAD_COLOR)
    except cv2.error as exc:
        raise InvalidJPEG("JPEG decoder failed") from exc
    if image is None:
        raise InvalidJPEG("Unreadable JPEG")
    return image


class Detector:
    def __init__(self, model: str, device: str, image_size: int, confidence: float):
        if device == "auto":
            device = "cuda:0" if torch.cuda.is_available() else "cpu"
        if image_size <= 0 or not 0 < confidence <= 1:
            raise ValueError("Invalid YOLO_IMGSZ or YOLO_TRACK_CONFIDENCE")
        self.device = torch.device(device)
        self.image_size = image_size
        self.confidence = confidence
        self.yolo = YOLO(model)
        weights = ResNet18_Weights.DEFAULT
        self.preprocess = weights.transforms(resize_size=224)
        self.encoder = resnet18(weights=weights)
        self.encoder.fc = torch.nn.Identity()
        self.encoder.to(self.device).eval()
        logging.info("Loaded %s and ResNet-18 on %s", model, self.device)

    @torch.inference_mode()
    def detect(self, jpeg: bytes) -> list[Detection]:
        image = decode_jpeg(jpeg)
        height, width = image.shape[:2]
        result = self.yolo.predict(
            image, device=str(self.device), imgsz=self.image_size, conf=self.confidence, verbose=False
        )[0]
        detections = []
        # Bound peak RAM/VRAM usage on crowded frames. Crops only live in memory.
        for batch in batched(result.boxes.data.cpu().tolist(), 16):
            crops, boxes = [], []
            for x1, y1, x2, y2, confidence, cls in batch:
                left, top = max(0, int(x1)), max(0, int(y1))
                right, bottom = min(width, math.ceil(x2)), min(height, math.ceil(y2))
                if left >= right or top >= bottom:
                    continue
                # Resize the entire box before normalization. The default ImageNet
                # center crop would discard the ends of tall or wide objects.
                crop = cv2.resize(image[top:bottom, left:right], (224, 224))
                crops.append(cv2.cvtColor(crop, cv2.COLOR_BGR2RGB))
                bbox = (left / width, top / height, right / width, bottom / height)
                boxes.append((result.names[int(cls)], confidence, bbox))
            if crops:
                pixels = torch.from_numpy(np.stack(crops)).permute(0, 3, 1, 2).to(self.device)
                features = self.encoder(self.preprocess(pixels))
                vectors = torch.nn.functional.normalize(features, dim=1).cpu().tolist()
                detections.extend(Detection(*box, vector) for box, vector in zip(boxes, vectors))
        return detections
