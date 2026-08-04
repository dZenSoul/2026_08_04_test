# Сервис управления задачами

REST API на Go для командного управления задачами: JWT-аутентификация, роли,
история изменений, комментарии, аналитические SQL-отчёты и отказоустойчивый кеш
списков задач в Redis. MySQL является источником истины. Полное описание
контрактов находится в [OpenAPI 3.1](docs/openapi.yaml).

## Требования и быстрый запуск

Для запуска нужны Go 1.23+, Docker с Compose plugin и `golang-migrate` с
драйвером MySQL. Скопируйте безопасный пример локальных настроек, поднимите
зависимости, примените миграции и только затем запустите API:

```sh
cp .env.example .env
docker compose up -d mysql redis email-mock
migrate -path migrations -database "mysql://taskservice:change-me@tcp(localhost:3306)/taskservice" up
docker compose up -d --build api
curl http://localhost:8080/livez
curl http://localhost:8080/readyz
```

Оба последних запроса должны вернуть HTTP 200. Значения в URL миграций должны
совпадать с `MYSQL_*` в `.env`; пароль из примера предназначен только для
локальной разработки. Логи доступны через `docker compose logs -f api`,
остановка — `docker compose down`. Именованный том `mysql_data` сохраняет данные;
`docker compose down -v` дополнительно и необратимо удаляет локальную БД.

Для запуска API непосредственно на машине после запуска зависимостей и миграций:

```sh
go run ./cmd/api -config configs/config.yaml
```

## Кеширование списков задач

Результаты `GET /api/v1/tasks` кешируются в Redis только после успешной проверки
членства пользователя в команде. Ключ версии `v1` учитывает `team_id`, `status`,
`assignee_id`, фиксированную сортировку, номер страницы и её размер. По умолчанию
TTL равен пяти минутам и задаётся параметром `redis.cache_ttl` либо переменной
`APP_REDIS_CACHE_TTL`.

Создание и изменение задачи атомарно увеличивает версию кеша команды, поэтому все
варианты фильтров и страниц становятся недействительными без выполнения `KEYS`.
Таймаут отдельной операции задаётся через `redis.operation_timeout` или
`APP_REDIS_OPERATION_TIMEOUT`. Ошибка Redis и повреждённые данные не влияют на
доступность API: сервис читает актуальный результат из MySQL и фиксирует событие
кеша в структурированном журнале и счётчиках метрик процесса.
Проверка готовности считает обязательной зависимостью только MySQL; недоступный
Redis не мешает запуску API и обработке запросов.

API доступен с префиксом `/api/v1`. Для проверки состояния сервиса используется маршрут `GET /api/v1/health`.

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

## Аутентификация

Для создания учётной записи используется `POST /api/v1/register`, для получения
Bearer-токена — `POST /api/v1/login`. Полученный токен позволяет обращаться к
защищённым маршрутам, например `GET /api/v1/me`. При регистрации передаются поля
`email`, `password` и `name`, а при входе — `email` и `password`.

Во всех окружениях, кроме локального окружения разработки, значение
`APP_AUTH_JWT_SECRET` должно быть случайной строкой длиной не менее 32 символов.
Срок действия токена настраивается с помощью `APP_AUTH_TOKEN_TTL`. Ограничение
частоты запросов к анонимным маршрутам применяется по IP-адресу клиента, а к
защищённым маршрутам — по идентификатору аутентифицированного пользователя.

## Docker Compose и проверки состояния

Для обновления схемы уже работающего локального стенда остановите API, примените
новые миграции и запустите сервис снова:

```sh
docker compose stop api
migrate -path migrations -database "mysql://taskservice:change-me@tcp(localhost:3306)/taskservice" up
docker compose up -d api
```

При изменённых `MYSQL_*` замените учётные данные и имя БД в URL.

Данные MySQL хранятся в именованном томе `mysql_data`. API предоставляет
отдельные проверки процесса и зависимостей:

- `GET /livez` или `GET /api/v1/health/live` проверяет только процесс API.
- `GET /readyz` или `GET /api/v1/health/ready` проверяет флаг готовности процесса и MySQL; Redis остаётся необязательным кешем.

Параметры хранилищ можно переопределить переменными `APP_MYSQL_*` и
`APP_REDIS_*`. Настройки пулов и тайм-аутов, адреса, имена баз данных и учётные
данные приведены в `configs/config.yaml` и `.env.example`.

## Конфигурация

Сначала читается YAML из аргумента `-config`, затем значения `APP_*` заменяют
соответствующие поля. Duration задаются в формате Go (`500ms`, `5s`, `30m`).
Пустые обязательные значения, некорректные диапазоны и JWT secret короче 32
символов приводят к остановке при старте.

| YAML | ENV | Назначение / безопасный пример |
| --- | --- | --- |
| `server.address` | `APP_SERVER_ADDRESS` | Адрес listener, `:8080` |
| `server.read_timeout` | `APP_SERVER_READ_TIMEOUT` | Чтение HTTP, `5s` |
| `server.write_timeout` | `APP_SERVER_WRITE_TIMEOUT` | Запись HTTP, `10s` |
| `server.idle_timeout` | `APP_SERVER_IDLE_TIMEOUT` | Keep-alive, `60s` |
| `server.shutdown_timeout` | `APP_SERVER_SHUTDOWN_TIMEOUT` | Graceful shutdown, `10s` |
| `server.max_request_body_bytes` | `APP_SERVER_MAX_REQUEST_BODY_BYTES` | Общий лимит тела, `1048576` |
| `mysql.dsn` | `APP_MYSQL_DSN` | DSN без production-секрета, `user:password@tcp(localhost:3306)/db?parseTime=true` |
| `mysql.max_open_conns` | `APP_MYSQL_MAX_OPEN_CONNS` | Максимум соединений, `25` |
| `mysql.max_idle_conns` | `APP_MYSQL_MAX_IDLE_CONNS` | Idle-соединения, `10` |
| `mysql.conn_max_lifetime` | `APP_MYSQL_CONN_MAX_LIFETIME` | Жизнь соединения, `30m` |
| `mysql.conn_max_idle_time` | `APP_MYSQL_CONN_MAX_IDLE_TIME` | Idle timeout, `5m` |
| `mysql.ping_timeout` | `APP_MYSQL_PING_TIMEOUT` | Startup/readiness ping, `3s` |
| `redis.address` | `APP_REDIS_ADDRESS` | Адрес Redis, `localhost:6379` |
| `redis.password` | `APP_REDIS_PASSWORD` | Пароль; пусто только без Redis auth |
| `redis.database` | `APP_REDIS_DATABASE` | Номер БД, `0` |
| `redis.dial_timeout` | `APP_REDIS_DIAL_TIMEOUT` | Подключение, `5s` |
| `redis.read_timeout` | `APP_REDIS_READ_TIMEOUT` | Чтение, `3s` |
| `redis.write_timeout` | `APP_REDIS_WRITE_TIMEOUT` | Запись, `3s` |
| `redis.ping_timeout` | `APP_REDIS_PING_TIMEOUT` | Проверка соединения, `3s` |
| `redis.cache_ttl` | `APP_REDIS_CACHE_TTL` | TTL списка задач, `5m` |
| `redis.operation_timeout` | `APP_REDIS_OPERATION_TIMEOUT` | Одна cache-операция, `500ms` |
| `auth.jwt_secret` | `APP_AUTH_JWT_SECRET` | Случайный secret ≥32 символов; не коммитить |
| `auth.token_ttl` | `APP_AUTH_TOKEN_TTL` | Жизнь JWT, `15m` |
| `auth.anonymous_rate_limit` | `APP_AUTH_ANONYMOUS_RATE_LIMIT` | Запросов на IP за окно, `100` |
| `auth.private_rate_limit` | `APP_AUTH_PRIVATE_RATE_LIMIT` | Запросов на user ID за окно, `100` |
| `auth.rate_limit_window` | `APP_AUTH_RATE_LIMIT_WINDOW` | Окно лимитера, `1m` |
| `auth.trusted_proxies` | `APP_AUTH_TRUSTED_PROXIES` | YAML-массив / ENV CIDR через запятую; локально пусто |
| `email.url` | `APP_EMAIL_URL` | Endpoint отправки, `http://localhost:8090/send` |
| `email.timeout` | `APP_EMAIL_TIMEOUT` | Тайм-аут вызова, `2s` |
| `email.failure_threshold` | `APP_EMAIL_FAILURE_THRESHOLD` | Ошибок до открытия circuit breaker, `3` |
| `email.reset_timeout` | `APP_EMAIL_RESET_TIMEOUT` | Пауза circuit breaker, `30s` |
| `log.level` | `APP_LOG_LEVEL` | `debug`, `info`, `warn` или `error` |

Переменные Compose (`API_PORT`, `MYSQL_*`, `REDIS_PORT`, `JWT_SECRET` и другие)
перечислены в `.env.example`; Compose преобразует их в `APP_*` контейнера API.
Реальные пароли и токены не должны попадать в YAML, `.env.example` или README.

## Команды и роли

Защищённые Bearer-токеном маршруты управления командами:

- `POST /api/v1/teams` создаёт команду; автор атомарно добавляется в неё с ролью `owner`.
- `GET /api/v1/teams` возвращает только команды текущего пользователя и его роль в каждой из них.
- `POST /api/v1/teams/{id}/invite` принимает `{"email":"user@example.com"}` и добавляет существующего пользователя с ролью `member`.

Роли образуют иерархию `owner > admin > member`. Приглашать могут `owner` и
`admin`; `member` и пользователь вне команды получают HTTP 403. Повторное
членство возвращает HTTP 409, неизвестный email — HTTP 404.

| Действие | owner | admin | member | Не участник |
| --- | :---: | :---: | :---: | :---: |
| Просмотр команды и её задач | ✓ | ✓ | ✓ | — |
| Приглашение участника | ✓ | ✓ | — | — |
| Создание задачи и комментария | ✓ | ✓ | ✓ | — |
| Изменение любой задачи | ✓ | ✓ | — | — |
| Изменение своей/назначенной задачи | ✓ | ✓ | ✓ | — |
| История и комментарии | ✓ | ✓ | ✓ | — |
| Общие отчёты по команде | ✓ | ✓ | ✓ | — |
| Диагностика исполнителей | ✓ | ✓ | — | — |

Для строки «изменение своей/назначенной задачи» у `member` требуется быть
автором задачи или текущим исполнителем. Отдельных API для смены ролей, удаления
участников и передачи владения в текущей версии нет.

Добавление участника фиксируется до отправки уведомления. Email является
вспомогательным каналом: если сервис уведомлений недоступен, членство сохраняется,
а API отвечает HTTP 202 с `notification_sent: false`; при успешной отправке —
HTTP 201 и `notification_sent: true`. Внешний вызов ограничен параметром
`APP_EMAIL_TIMEOUT` и защищён circuit breaker с настройками
`APP_EMAIL_FAILURE_THRESHOLD` и `APP_EMAIL_RESET_TIMEOUT`. URL задаётся через
`APP_EMAIL_URL`. В Docker Compose запускается минимальный `email-mock`; локально
его можно запустить командой `go run ./cmd/emailmock`.

## Задачи и история изменений

Маршруты задач защищены Bearer-токеном:

- `POST /api/v1/tasks` создаёт задачу в команде текущего пользователя.
- `GET /api/v1/tasks?team_id=1&status=todo&assignee_id=5&page=1&page_size=20`
  возвращает отфильтрованную страницу задач.
- `PUT /api/v1/tasks/{id}` частично изменяет переданные поля задачи.
- `GET /api/v1/tasks/{id}/history?page=1&page_size=20` возвращает аудит в
  хронологическом порядке.
- `POST /api/v1/tasks/{id}/comments` добавляет комментарий к задаче.
- `GET /api/v1/tasks/{id}/comments?page=1&page_size=20` возвращает комментарии
  в хронологическом порядке.

Обязательное поле списка `team_id`, а фильтры `status` и `assignee_id` можно
комбинировать. Максимальное значение `page_size` равно 100. Фильтрация,
ограничение по членству и пагинация выполняются в MySQL; стабильный порядок
задаётся полями времени и `id`.

Изменять задачу могут `owner`, `admin`, её автор и назначенный исполнитель.
При передаче `null` в `description` или `assignee_id` поле очищается. Переход в
`done` устанавливает `completed_at`, а повторное открытие задачи очищает его.
Обновление и запись `task_history` выполняются в одной транзакции. В аудит
попадают только поля, значения которых действительно изменились.

Читать и создавать комментарии могут все участники команды задачи. Текст
очищается от пробелов по краям, не может быть пустым и ограничен 65 535 байтами.
Список формируется в MySQL с пагинацией и стабильной сортировкой по
`created_at`, затем по `id`. Для отсутствующей задачи API возвращает HTTP 404,
а для пользователя вне команды — HTTP 403.

## Аналитические отчёты

Все маршруты отчётов требуют Bearer-токен:

- `GET /api/v1/reports/teams?as_of=2026-08-04T12:00:00Z&timezone=Europe/Moscow`
  возвращает для каждой доступной пользователю команды число участников и число
  задач, завершённых за семь локальных календарных дней до `as_of`. Параметр
  `as_of` необязателен и по умолчанию равен текущему времени.
- `GET /api/v1/reports/top-creators?month=2026-07&timezone=Europe/Moscow`
  возвращает не более трёх текущих участников каждой доступной команды по числу
  созданных за месяц задач. Участники с нулевым результатом учитываются; равенство
  разрешается по возрастанию `user_id`.
- `GET /api/v1/reports/assignee-integrity?team_id=1` находит задачи, исполнитель
  которых не состоит в команде задачи. Диагностика доступна только ролям `owner`
  и `admin` запрошенной команды.

`timezone` — имя зоны из IANA Time Zone Database, по умолчанию `UTC`. API
возвращает фактические границы `from` и `to` в UTC. Во всех SQL-запросах период
передаётся параметрами как полуоткрытый интервал `[from, to)`, поэтому задачи на
нижней границе включаются, а на верхней — нет. Отчёт по командам использует два
независимых предварительных агрегата и не перемножает строки участников и задач.
Top-3 формируется через `ROW_NUMBER()`, а диагностика — через `NOT EXISTS`.

Интеграционный набор сам запускает изолированный MySQL 8 через testcontainers и
применяет все `*.up.sql` из каталога `migrations` общим migration runner:

```sh
make test-integration
```

Для запуска нужен только работающий Docker; локальная MySQL и предварительная
подготовка данных не требуются. Integration-тесты отделены build tag
`integration`, поэтому обычный `go test ./...` не обращается к Docker или сети.

Тест проверяет нулевые значения, равные результаты, обе границы периода,
изоляцию чужой команды и запрет диагностического отчёта для обычного участника.
Планы всех трёх запросов добавлены в `migrations/explain_indexes.sql`, а
зафиксированные выводы описаны в `migrations/INDEXES.md`.

## Тестирование

Основные команды:

```sh
make test              # unit- и HTTP handler-тесты без внешних сервисов
make test-race         # тот же набор с Go race detector
make test-integration  # MySQL testcontainer, миграции, SQL и транзакции
make coverage          # общий HTML-отчёт coverage.html
make coverage-check    # обязательные 85% для критического service-слоя
```

Integration-набор проверяет все три аналитических SQL-запроса на граничных
данных, матрицу разрешённых и запрещённых ролей, запрет назначения исполнителя
вне команды, rollback изменения задачи при ошибке записи `task_history` и
сериализацию конкурентных обновлений. Каждый запуск создаёт новый контейнер и
уникальные тестовые данные.

## Эксплуатация, метрики и завершение работы

Все учитываемые запросы ограничиваются единым process-local rate limiter. Для
защищённых маршрутов ключом служит ID аутентифицированного пользователя, для
`POST /api/v1/register` и `POST /api/v1/login` — IP клиента. Значение по
умолчанию — 100 запросов за `1m`; при превышении API возвращает HTTP 429 с
кодом `rate_limit_exceeded` и заголовком `Retry-After`. Параметры задаются через
`auth.private_rate_limit`, `auth.anonymous_rate_limit`, `auth.rate_limit_window`
или соответствующие переменные `APP_AUTH_*`; настроить значение выше 100 нельзя.

Заголовки `X-Forwarded-For` и `X-Real-IP` учитываются только тогда, когда
непосредственный адрес соединения входит в `auth.trusted_proxies`. Список
содержит CIDR-сети и переопределяется переменной `APP_AUTH_TRUSTED_PROXIES`
через запятую. При прямом доступе к API список должен быть пустым. Для цепочки
proxy адрес выбирается справа налево: доверенные промежуточные узлы
пропускаются, первым клиентским считается ближайший недоверенный адрес.

`GET /metrics` возвращает Prometheus exposition format. Доступны счётчики
`http_requests_total`, `http_request_errors_total`, histogram
`http_request_duration_seconds`, статистика пулов MySQL/Redis и счётчики
событий task cache. HTTP labels ограничены значениями `method`, `status` и
фиксированным шаблоном `route`: ID пользователей и задач, email, query string и
фактический URL в них не записываются.

Размер тела любого HTTP-запроса ограничен параметром
`server.max_request_body_bytes` (`APP_SERVER_MAX_REQUEST_BODY_BYTES`), по
умолчанию 1 MiB. Также явно настроены `read_timeout`, `write_timeout` и
`idle_timeout`.

После SIGINT или SIGTERM readiness немедленно отвечает HTTP 503, HTTP listener
закрывается для новых соединений, а активным запросам даётся время до
`server.shutdown_timeout`. Главный поток дожидается результата `Shutdown` даже
после закрытия listener; затем штатно закрываются Redis и MySQL. Истечение
тайм-аута не приводит к бесконечному ожиданию процесса.

## Архитектурные решения и ограничения

- Слои разделены на HTTP handlers, service-правила, repository и storage;
  зависимости передаются явно. MySQL хранит состояние, Redis только ускоряет
  чтение списков, а email не участвует в атомарности членства.
- JWT подписывается симметричным secret и не имеет серверного отзыва. Выход со
  всех устройств требует ротации secret; индивидуальный blacklist не реализован.
- Миграции намеренно не выполняются API при старте. Их применяет оператор до
  развертывания; `*.down.sql` предназначены для контролируемого отката. Подробные
  команды и правила внешних ключей приведены в [migrations/README.md](migrations/README.md).
- Rate limiter и метрики находятся в памяти процесса. При горизонтальном
  масштабировании лимит действует отдельно на каждый экземпляр, а метрики нужно
  агрегировать системой мониторинга.
- Инвалидация кеша использует поколение команды, а не удаление ключей. Старые
  записи исчезают по TTL и до этого занимают память Redis.
- Пагинация основана на `page/page_size`, не на cursor; при конкурентных вставках
  содержимое соседних страниц может смещаться, хотя сортировка детерминирована.
- Email отправляется синхронно после commit членства. Ответ 202 означает только
  ошибку уведомления, а не незавершённое приглашение; повтор запроса даст 409.
- Три аналитических запроса и реальные выводы `EXPLAIN ANALYZE` документированы
  в [migrations/INDEXES.md](migrations/INDEXES.md), воспроизводимый набор данных —
  в [migrations/explain_indexes.sql](migrations/explain_indexes.sql).
