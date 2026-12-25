# Запуск и проверка

Запускайте команды из корня проекта. Для первой установки скопируйте [.env.sample](../.env.sample) в `.env`. В PowerShell это можно сделать командой `Copy-Item .env.sample .env`, если своего файла ещё нет.

## Пример для локального запуска

Создайте каталоги данных и журналов. В `HOST_LOGS_PATH` и `MINIO_DATA_FOLDER` укажите существующие абсолютные пути на вашем компьютере, доступные Docker. Для Windows используйте прямые косые черты. В примере ниже замените пути и обе строки с паролями. Добавьте `REDIS_COMMANDER_INTERNAL_PORT` вручную — этот параметр нужен Compose и отсутствует в текущем шаблоне.

```dotenv
HOST_LOGS_PATH=C:/kostyan/logs
POSTGRES_PORT=5432
POSTGRES_DB=kostyan
POSTGRES_USER=kostyan
POSTGRES_PASSWORD=CHANGE_ME_POSTGRES
POSTGRES_DATA_FOLDER=./.local/postgres
LOGS_FILE_PATH_API_GATEWAY=/api_gateway/logs/api.log
API_PORT=18080
WEB_PORT=8088
DRAGONFLY_EXTERNAL_PORT=16379
DRAGONFLY_INTERNAL_PORT=6379
MAXMEMORY=512mb
MAXMEMORY_POLICY=allkeys-lru
DRAGONFLY_QUEUE_IMAGES=images
REDIS_COMMANDER_EXTERNAL_PORT=18081
REDIS_COMMANDER_INTERNAL_PORT=8081
READER_RTSP_EXTERNAL_PORT=18082
READER_RTSP_INTERNAL_PORT=8082
LOGS_FILE_PATH_READER_RTSP=/reader_rtsp/logs/reader.log
RTSP_FPS=5
MODEL_DEVICE=auto
YOLO_IMGSZ=640
YOLO_CONFIDENCE=0.4
YOLO_TRACK_CONFIDENCE=0.2
MATCH_SIMILARITY=0.75
MOVE_THRESHOLD=0.08
MISSING_FRAMES=6
MINIO_DATA_FOLDER=C:/kostyan/minio
MINIO_ROOT_USER=kostyan
MINIO_ROOT_PASSWORD=CHANGE_ME_MINIO
MINIO_BUCKET=frames
MINIO_PORT=9000
MINIO_CONSOLE_PORT=9001
```

Запуск на процессоре

```sh
docker compose config --quiet
docker compose up --build -d
docker compose ps
```

Для NVIDIA с поддержкой CUDA и настроенным доступом Docker к видеокарте используйте вместо обычной команды запуска

```sh
docker compose -f docker-compose.yaml -f docker-compose.gpu.yaml up --build -d
```

[Панель камер](http://localhost:8088/) · [Состояние API](http://localhost:18080/health) · [Swagger](http://localhost:18080/swagger/index.html)

При первом старте на пустой базе PostgreSQL выполняет [init-db.sql](../scripts/init-db.sql). Для существующей базы проверьте наличие полей `track_id` и `bbox` в `events`. Обновление контейнера повторно этот файл не выполняет.

## Проверка

1. Добавьте включённую камеру с RTSP или RTSPS и H.264. Убедитесь, что «Смотреть» открывает эфир. Остановите просмотр.
2. Поставьте чашку перед камерой, передвиньте её и уберите из кадра. Подождите, пока обработаются ещё шесть кадров. Нажмите «Обновить события».
3. Проверьте время, тип и рамку у каждой записи. В событии исчезновения кадр уже может быть пустым, рамка показывает последнюю известную позицию.
4. Исключите класс `cup` и сбросьте фильтр. События должны вернуться. Обновите страницу и повторно откройте фотографию.

Если есть видео, но нет событий, проверьте формат потока, состояние камеры и журналы `docker compose logs --tail=80 reader_rtsp object_recognition`. Просмотр HTTP(S) через FFmpeg сам по себе не запускает распознавание.

Если порт 5432 занят, поменяйте только левую часть публикации порта у сервиса `db` в локальной конфигурации, например на `127.0.0.1:55432:5432`. Внутри сети Compose оставьте `POSTGRES_PORT=5432`.

Для остановки используйте `docker compose down`. Файл `.env`, фотографии и каталоги данных держите вне Git. У панели нет отдельной формы входа. Для демонстрации используйте доверенную сеть.

## Основные запросы

Для `/api/camera`, `/api/object` и `/api/event` доступны создание (POST), чтение (GET), изменение (PUT) и удаление (DELETE). Для чтения, изменения и удаления добавьте к пути числовой ID камеры или класса либо UUID события. У каждой группы есть `/list` и `/count`.

- `GET /api/camera/list?is_enabled=true&limit=10&offset=0` возвращает включённые камеры.
- `GET /api/event/list?camera_id=1&limit=15&offset=0` запрашивает события одной камеры.
- `GET /api/event/{uuid}/frame` возвращает полный JPEG для выбранного события.

[Маршруты API](../services/api_gateway/src/endpoint/router.go) · [Проверки в GitHub Actions](../.github/workflows)
