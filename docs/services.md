# Hotels Booking System

Gateway (`8080`) предоставляет внешний `/api/v1` API варианта v2.
Reservation (`8070`) хранит отели и бронирования; Payment (`8060`) — оплаты;
Loyalty (`8050`) — счётчик, уровень и скидку. Все межсервисные вызовы выполняет
Gateway по HTTP. Незавершённые операции Gateway хранит в Redis Streams.

Каждый сервис — отдельный Go-модуль. Компоненты получают зависимости через
конструкторы; общая инфраструктура находится в `modules/platform`.

## Запуск и готовность

```sh
scripts/start-local.sh --build
```

PostgreSQL 13 создаёт БД `reservations`, `payments`, `loyalties` на новом volume.
Проверка готовности использует TCP: временный сервер init-скриптов принимает
соединения только через Unix-сокет, поэтому приложения запускаются после
завершения инициализации и старта основного PostgreSQL.
Учебные credentials: `program` / `test`. Если volume уже существует, проверьте
список БД; init-скрипты PostgreSQL повторно не выполняются. Недостающие БД
создаются отдельно, без удаления volume:

```sh
docker compose exec reservation-db psql -U program -d postgres -c 'CREATE DATABASE payments OWNER program'
docker compose exec reservation-db psql -U program -d postgres -c 'CREATE DATABASE loyalties OWNER program'
```

Все приложения читают выбранный YAML через `--config`. Адреса и таймауты
HTTP-клиентов Gateway находятся в секции `clients`. Настройки серверов,
документации, логирования и метрик также задаются YAML. Нет настройки через
переменные окружения. `config.docker.yaml` применяется в Docker.

Для Payment/Loyalty Docker entrypoint запускает внешний Atlas runner, который
читает URL БД из YAML через yq. Схема создаётся native SQL-миграциями с `atlas.sum`;
приложения не выполняют миграции. Generated Ent-клиенты хранятся в репозитории.
При обновлении с ЛР №4 миграция Payment создаёт уникальный индекс по
`payment_uid`. Если БД заполнялась вручную, проверьте дубликаты перед деплоем:

```sql
SELECT payment_uid, count(*) FROM payment GROUP BY payment_uid HAVING count(*) > 1;
```

```sh
make -C services/payment generate
make -C services/loyalty generate
make -C services/gateway generate
make -C services/payment migrate
make -C services/loyalty migrate
make -C services/gateway run CONFIG=config.yaml
```

Каждый сервис предоставляет `/manage/health`, `/metrics`, `/api/v1/docs` и
`/api/v1/openapi.json`. Проверка готовности сервисов с БД проверяет подключение;
Gateway проверяет собственную доступность. Его Chi-маршруты и типы запросов
генерируются из OpenAPI-файла варианта `v2`. RED использует шаблоны маршрутов;
метки не содержат пользователей и UUID. Platform сериализует короткий участок
подготовки и записи autometrics v1.1.0, использующий общий небезопасный PRNG
и карту вызовов. Сами операции выполняются параллельно.

Swagger UI во всех сервисах формирует Huma. Gateway публикует исходную схему
oapi-codegen, подготовленную один раз при запуске; пути документации выбираются YAML.

## Внутренние HTTP-контракты

Reservation сохраняет контракт, описанный в `reservation.md`.

Payment:

- `POST /api/v1/payments`, `{ "price": 27000 }` → `201`,
  `{ "paymentUid": "UUID", "status": "PAID", "price": 27000 }`.
- `GET /api/v1/payments/{paymentUid}` → `200`, тот же объект.
- `DELETE /api/v1/payments/{paymentUid}` → `204`, статус `CANCELED`.
  Повторная отмена сохраняет статус; неизвестная оплата возвращает `404`.

Loyalty определяет пользователя по `sub` JWT.

- `GET /api/v1/loyalty` → `200`,
  `{ "status": "BRONZE", "discount": 5, "reservationCount": 0 }`.
- `POST /api/v1/loyalty/reservations` увеличивает счётчик.
- `DELETE /api/v1/loyalty/reservations` уменьшает его, минимум — ноль.
- Оба изменения возвращают `200` с актуальным объектом Loyalty.

Первое обращение создаёт пользователя `BRONZE/0/5`. Изменения счётчика и уровня
выполняются транзакцией с блокировкой строки. При 10 бронированиях уровень
`SILVER` и скидка 7%, при 20 — `GOLD` и 10%; отмена пересчитывает уровень.

## Внешнее поведение

Контракт Gateway соответствует материалам `v2`, внутренний `paymentUid`
не выдаётся. Чтение бронирований включает объект отеля и состояние оплаты;
`/me` дополнительно включает Loyalty. Внешний POST возвращает `200`,
внутренний POST Reservation — `201`.

Дата передаётся в формате `YYYY-MM-DD`; конечная дата должна быть позже
начальной. Стоимость считается целыми числами: ночи × цена × (100 − скидка) / 100,
дробная часть отбрасывается. Переполнение и результат вне диапазона PostgreSQL
INT отклоняются до создания оплаты. Применяется скидка до увеличения счётчика.
Пагинация Reservation начинается с 1; Gateway допускает page=0 из OpenAPI как
первую страницу и сохраняет 0 в ответе. Размер внешней страницы — от 1 до 100.

Создание выполняет Payment → Reservation → увеличение Loyalty после чтения
отеля и скидки. Отмена выполняет Payment → Reservation → уменьшение Loyalty
после проверки владельца. Чужое бронирование возвращает `404`.
Уже отменённое бронирование возвращает `204` без повторных изменений.

Gateway использует независимый Circuit Breaker для чтений Reservation, Payment
и Loyalty. Пять последовательных ошибок доступности открывают breaker.
Спустя секунду допускается одна проба. Таймауты downstream, ошибки соединения,
5xx и некорректные ответы учитываются. Отмена запроса и бизнес-ошибки 4xx
сохраняют доступность breaker.

При недоступности Payment список бронирований и `/me` отдают `payment={}`.
При недоступности Loyalty `/me` отдаёт `loyalty={}`, а чтение Loyalty и создание
бронирования возвращают 503. Ошибка критичного чтения Reservation даёт 500.

Gateway резервирует место для операции до изменения состояния. В Redis
сохраняются ключи и незавершённые шаги. Воркеры повторяют их после временных
отказов и перезапуска, используя параметры `opstream` из YAML. При неудачном
создании процессор определяет, успело ли завершиться увеличение Loyalty,
и при необходимости компенсирует Payment и Reservation. При отмене сбой
Payment оставляет Reservation в `PAID`, а временный сбой уменьшения Loyalty
после отмены Reservation обрабатывается в фоне. Сервисы применяют
`Idempotency-Key` вместе с локальным изменением данных.

## Проверки

```sh
make -C modules/platform check
make -C services/reservation check
make -C services/payment check
make -C services/loyalty check
make -C services/gateway check
make -C services/gateway e2e-test
```

Общие цели Make находятся в `scripts/go.mk`; локальные Makefile задают особенности
сервисов. `check` выполняется последовательно, включая вызов с `-j`; цель по
умолчанию — `build`. Для проверки файлов с тегами используйте, например,
`make -C services/gateway fmt-check lint TAGS=integration`.

Все Go-тесты запускаются через gotestsum. E2E строит четыре образа и запускает
изолированную сеть с PostgreSQL, Redis и случайными портами хоста.
Внешние сценарии выполняются через Gateway. Конкурентные изменения Loyalty
проверяются интеграционными тестами репозитория владельца данных.

Для ручной проверки отказов нужны Newman, работающий Compose и Bearer JWT
в переменной окружения `AUTH_TOKEN`. Скрипт использует временную копию
коллекции ЛР №4 с Bearer-авторизацией.

```sh
scripts/prepare-classroom.sh
scripts/test-failover.sh
```

Подготовка явно загружает отель и пользователя `Test Max` с `GOLD/25/10`,
не перезаписывая существующие записи. Fixtures не входят в миграции.
Postman-коллекцию и environment можно импортировать в Postman вручную.
Workflow собирает четыре образа, запускает unit-тесты и Gateway E2E.
[Keycloak в Compose](keycloak.md) выдаёт токены для полной приёмки ЛР №5.
При облачном деплое workflow публикует проверенные образы.

## Refactoring and concurrency limits

Loyalty, Payment and Gateway use domain status types; Ent enums remain inside
storage. Gateway injects separate Reservation, Payment and Loyalty interfaces.
External JSON fields and enum values are unchanged.

Each Gateway YAML config defines a separate URL, timeout and connection pool
for Reservation, Payment and Loyalty. `enrichment_concurrency` controls the
workers per list request. They preserve response order and honor cancellation.
Connections are reused and idle connections close on Gateway shutdown.

Nonunique indexes accelerate lookup by Payment UUID and Reservation username.
New Atlas migrations add them without changing existing migration files.
Loyalty counter updates retain PostgreSQL row locks and a transaction, so
independent connection pools cannot lose increments or split tier fields.

## Verification and diagnostics

```sh
make -C services/payment integration-test
make -C services/loyalty integration-test
make -C services/reservation integration-test
make -C services/gateway e2e-test
```

Payment and Loyalty integration targets create isolated PostgreSQL 13 containers
and apply SQL through the external `atlas` executable on PATH. Docker and Atlas
are required. Reservation integration tests retain their documented test database
and YAML configuration. All integration targets use gotestsum and `-race`.
Unit, integration and e2e targets write JUnit reports into each module's `bin/`.
Failed container tests print logs. `scripts/check-generated.sh` checks that the
Ent clients, OpenAPI outputs and service mocks match their generators.
The Docker entrypoints use Atlas pinned to an immutable image.

Gateway E2E covers stopped upstreams, dropped responses, compensation, and
recovery of pending operations after Gateway restart.

The list benchmark uses a fixed 1 ms hotel lookup delay with immediate payment
responses. A local run on linux/amd64 with Intel Core Ultra 5 125H measured:

| Reservations | Workers | Time per list | Bytes per list | Allocations | Peak hotel calls |
| --- | --- | --- | --- | --- | --- |
| 1 | 1 | 1.11 ms | 1030 | 17 | 1 |
| 1 | 4 | 1.10 ms | 1027 | 17 | 1 |
| 10 | 1 | 10.78 ms | 5659 | 71 | 1 |
| 10 | 4 | 3.30 ms | 6379 | 78 | 4 |
| 50 | 1 | 54.25 ms | 26496 | 312 | 1 |
| 50 | 4 | 14.33 ms | 27042 | 319 | 4 |

This synthetic comparison isolates enrichment scheduling; it is not a production
latency guarantee. There is no timing threshold in CI. Run the benchmark through
`gotestsum -- -run '^$' -bench BenchmarkList -benchtime=100ms ./internal/core/usecases/bookings`
from the Gateway module. Gotestsum v1.12.3 may list benchmark events as incomplete
cases with Go 1.27; the benchmark output and underlying Go process exit status
remain the source of the measurements.

## Организация тестов

Unit-тесты используют `testing` и сгенерированные gomock зависимости.
`make generate` каждого сервиса обновляет его моки; версия mockgen закреплена
директивой `tool` в Go-модуле. Каждый сценарий имеет имя, собственный controller
и явные ожидания аргументов. Порядок вызовов проверяется там, где он задаёт
бизнес-последовательность создания или отмены бронирования.

Конкурентные unit-тесты Gateway используют `testing/synctest` и управляемые
каналы: они проверяют достижение лимита работников, сохранение порядка
результатов, отмену и завершение всех работников после ошибки. Задержка в
benchmark остаётся частью синтетической нагрузки. Зависимости benchmark возвращают
фиксированные ответы без gomock; накладные расходы обработки ожиданий в измерения не входят.

Интеграционные тесты Payment и Loyalty запускаются через `make integration-test`.
`scripts/integration-test.sh` создаёт изолированный PostgreSQL 13 на случайном
локальном порту, ждёт готовности и применяет Atlas-миграции до запуска gotestsum.
Параметры пула берутся из `TEST_CONFIG`, параметры Atlas — из `MIGRATION_CONFIG`.
Скрипт передаёт тестам временный YAML через `TEST_DATABASE_CONFIG`; Go только
открывает соединения. При ошибке выводятся логи БД, контейнер и временные файлы
удаляются при завершении. Reservation использует выбранный YAML и внешний
runner через Makefile.

Gateway E2E запускает один стек на родительский тест и выполняет именованные
сценарии последовательно. Каждый сценарий создаёт своего пользователя и свои
бронирования; сценарии отказов восстанавливают остановленные сервисы через
`Cleanup`. HTTP-проверки декодируют независимые структуры JSON и явно проверяют
коды ответов, поля и отсутствие внутренних идентификаторов.
