# Сервис управления задачами

Базовый каркас REST API на Go для командного управления задачами.

## Запуск

```sh
go run ./cmd/api -config configs/config.yaml
```

API доступен с префиксом `/api/v1`. Для проверки состояния сервиса используется маршрут `GET /api/v1/health`.

Сначала конфигурация загружается из YAML-файла. Значения переменных окружения имеют приоритет над значениями из YAML:

- `APP_SERVER_ADDRESS`
- `APP_SERVER_READ_TIMEOUT`
- `APP_SERVER_WRITE_TIMEOUT`
- `APP_SERVER_IDLE_TIMEOUT`
- `APP_SERVER_SHUTDOWN_TIMEOUT`
- `APP_LOG_LEVEL`

Интервалы времени задаются в формате Go, например `5s` или `1m`. При запуске приложение проверяет все параметры HTTP-сервера и уровень логирования. Если обязательный параметр отсутствует или содержит некорректное значение, приложение завершается с понятным сообщением об ошибке.

## Формат ответов

Успешные ответы имеют следующий формат:

```json
{"data":{"status":"ok"},"meta":{"request_id":"..."}}
```

Ошибки возвращаются в едином формате:

```json
{"error":{"code":"not_found","message":"resource not found"},"meta":{"request_id":"..."}}
```

Каждый ответ содержит заголовок `X-Request-ID`. Клиент может передать идентификатор самостоятельно; если заголовок отсутствует, сервис создаёт новый идентификатор. Он также включается в тело ответа и журнал запроса.

Журналы доступа записываются в структурированном формате JSON. Заголовки и тела запросов, пароли, токены и другие секретные данные в журнал не выводятся. Необработанные паники преобразуются в HTTP 500 без передачи клиенту текста паники или трассировки стека.

## Проверка

```sh
go test ./...
go build ./...
```

## Docker Compose and health probes

Copy `.env.example` to `.env` if you want to override local development ports
or credentials, then start the complete stack:

```sh
docker compose up --build
```

MySQL data is stored in the named `mysql_data` volume. The API exposes separate
process and dependency checks:

- `GET /livez` or `GET /api/v1/health/live` checks only the API process.
- `GET /readyz` or `GET /api/v1/health/ready` checks MySQL and Redis.

Storage settings can be overridden with `APP_MYSQL_*` and `APP_REDIS_*`
variables. See `configs/config.yaml` and `.env.example` for pool and timeout
settings, addresses, databases, and credentials.
