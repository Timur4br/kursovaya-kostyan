# Курсовая Костян

## Веб-панель камер

В `services/web` находится отдельный веб-сервис: список, добавление,
редактирование и удаление камер, живое видео с веб-камеры или сетевого
потока, журнал событий с фильтром времени.
Он получает данные только через `api_gateway`.

При запуске `docker compose up --build -d` веб-панель доступна по
`http://localhost:8088`. Порт можно изменить через `WEB_PORT` в `.env`.
Настройка панели описана в [services/web/README.md](services/web/README.md).

## Распознавание объектов

`reader_rtsp` передаёт JPEG через очередь `images` в Dragonfly. Python-сервис
`object_recognition` распознаёт предметы, записывает появление, перемещение и
исчезновение в PostgreSQL и сохраняет полные кадры в MinIO.

Добавьте камеру в веб-панели или через API. Для распознавания отдельно
зарегистрируйте H.264-поток в [ридере](services/reader_rtsp/README.md)
с тем же ID. После перезапуска ридера потоки нужно зарегистрировать заново.
Шлюз сохраняет `camera.fps` в PostgreSQL. Лимит отправки JPEG задаётся
отдельно при регистрации потока в ридере.

## Требования

Docker Desktop с запущенным Linux Engine и Docker Compose v2. Для первой
сборки нужен интернет, чтобы получить зависимости и веса моделей.

## Запуск

1. Скопировать `.env.sample` в `.env` в корне репозитория.
2. Заполнить настройки:

   | Ключ | Значение |
   |---|---|
   | `POSTGRES_DB` | Имя базы, например `coursework` |
   | `POSTGRES_USER` | Имя пользователя БД, например `coursework` |
   | `POSTGRES_PASSWORD` | Свой непустой пароль |
   | `POSTGRES_DATA_FOLDER` | Каталог данных PostgreSQL |
   | `HOST_LOGS_PATH` | Абсолютный путь к существующему каталогу логов |
   | `MINIO_ROOT_PASSWORD` | Свой пароль для MinIO от 8 символов |
   | `API_PORT` | Свободный HTTP-порт, например `8080` |

3. В терминале из корня проекта выполнить:

   ```sh
   docker compose up --build -d --wait --wait-timeout 120
   ```

4. Открыть `http://127.0.0.1:8080/health`, подставив выбранный `API_PORT`.
   API возвращает `{"status":"ok"}`. Контракт доступен по `/swagger/index.html`.

## API

Журнал камеры с ID 1 можно получить через API.

```http
GET /api/event/list?camera_id=1&limit=20&offset=0
GET /api/event/count?camera_id=1&type=moved
GET /api/event/:uuid
GET /api/object/:id
```

Маршруты камер, объектов и событий описаны в
[проверках API](services/api_gateway/TESTING.md). Таблицы создаются
из [scripts/init-db.sql](scripts/init-db.sql).

## Устройство проекта

```text
Gin handler → controller сущности → service сущности → dbDAO → PostgreSQL
```

Handler разбирает HTTP-запрос. Controller вызывает сервис. Service проверяет правила данных. dbDAO выполняет параметризованные SQL-запросы. Для каждой сущности предусмотрены отдельные handler, controller и service с методами Create, Get, Update и Delete.

```text
services/reader_rtsp/                Чтение H.264, JPEG и отправка в Dragonfly
services/object_recognition/         Детекция, сопоставление и запись событий
services/api_gateway/                HTTP API камер, объектов и событий
services/web/                        Веб-панель и просмотр потоков
docker-compose.yaml                  Основные сервисы и хранилища
docker-compose.gpu.yaml              Дополнительная конфигурация NVIDIA
docker-compose.test.yaml             Изолированные проверки
```

## Контейнеры и данные

- `db` — PostgreSQL 17 с pgvector в каталоге `POSTGRES_DATA_FOLDER`.
- `minio` хранит JPEG в именованном томе `minio_data`.
- `api_gateway` — Go-сервис, запускающийся после готовности базы и успешных миграций.

`.env` не загружается в Git и не включается в образ. Пароль в уже созданной базе не меняется автоматически при редактировании `.env`.

В `events.embedding` хранятся 512 признаков ResNet-18. Векторного поиска через API пока нет.

## Проверки и управление

```sh
docker compose -f docker-compose.test.yaml run --build --rm tests
docker compose -f docker-compose.test.yaml --profile recognition run --build --rm recognition_tests
docker compose -f docker-compose.test.yaml --profile recognition down
docker compose logs -f api_gateway
docker compose ps -a
docker compose down
```

`docker compose down` сохраняет данные PostgreSQL и том MinIO. При обновлении
кода повторите запуск с `--build`. Для резервной копии истории нужны и база,
и снимки из MinIO.
