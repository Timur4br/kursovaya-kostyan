FROM python:3.12-slim

ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 \
    YOLO_CONFIG_DIR=/tmp/ultralytics TORCH_HOME=/models/torch \
    OMP_NUM_THREADS=2 OPENBLAS_NUM_THREADS=1
WORKDIR /models

ARG TORCH_VARIANT=cpu
RUN --mount=type=cache,target=/root/.cache/pip \
    pip install --retries 5 --timeout 120 torch==2.9.1 torchvision==0.24.1 \
    --index-url https://download.pytorch.org/whl/${TORCH_VARIANT}
COPY requirements.txt .
RUN --mount=type=cache,target=/root/.cache/pip pip install -r requirements.txt

# Cache both pretrained models in the image so restarts work offline.
RUN python -c "from torchvision.models import resnet18, ResNet18_Weights; resnet18(weights=ResNet18_Weights.DEFAULT)" \
    && python -c "from ultralytics import YOLO; YOLO('yolo11n.pt')"

WORKDIR /app
ENV YOLO_MODEL=/models/yolo11n.pt
COPY src/ ./src/
CMD ["python", "-m", "src.main"]
