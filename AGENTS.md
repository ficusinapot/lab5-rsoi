# Инструкции для работы с Hotels Booking System

## Назначение проекта

Система поиска и бронирования отелей на выбранные даты. Сервис лояльности
предоставляет скидку в зависимости от количества бронирований пользователя.
При изменениях сохраняй описанные в `v2/README.md` API и бизнес-правила.
Не добавляй требования, которых нет в спецификации.

## Требования лабораторной

В репозитории используется только вариант `v2`.

Требования ЛР №5 описаны в корневом `README.md`. Контракт OAuth2 и
приёмочная коллекция взяты из [шаблона ЛР №5](https://github.com/bmstu-rsoi/lab5-template).
Сервисы проверяют Bearer JWT по локальным JWKS и получают пользователя из `sub`.
Порядок настройки Keycloak и ключей описан в `docs/keycloak.md`.
Спецификация для генерации gateway находится
в `services/gateway/internal/rest/bookings/api/openapi.yaml`.

Источник: [lab2-template](https://github.com/bmstu-rsoi/lab2-template).
Проект соответствует варианту `v2` (Hotels Booking System).

- Gateway Service работает на `8080`: принимает внешние запросы и
  координирует обращения к сервисам. Прямые вызовы между остальными
  сервисами запрещены; сценарии бронирования и отмены выполняй через Gateway.
- Используй HTTP и RESTful. Другие протоколы, включая gRPC, требуют
  согласования с преподавателем.
- Каждый сервис владеет отдельной логической БД. Общий экземпляр СУБД
  разрешен, запросы между базами запрещены.
- Каждый сервис, включая Gateway, предоставляет `GET /manage/health`
  с ответом `200 OK`. Для локальной проверки готовности используй
  `scripts/start-local.sh`.
- Упакуй каждый сервис в Docker; настрой сборку и запуск контейнеров
  в `docker-compose.yml` через `build`.
- Храни код на GitHub. В `.github/workflows/classroom.yml` добавь
  сборку и unit-тесты. Приёмочную Postman-коллекцию `v2` запускай через
  штатный `education/autograding@v1` и `autograding.json`.

## Окружение и проверка

- Шаблон запускает PostgreSQL 13 командой `docker compose up -d`.
  Учебные учетные данные: `program` / `test`.
- Укажи вариант `v2` в `postgres/20-create-schemas.sh`;
  инициализация использует соответствующий `schema-$VARIANT`.
- Для приёмки ЛР №5 импортируй в Postman `v2/postman/collection.json`
  и `v2/postman/environment.json`. Для проверки перенесённой реализации
  ЛР №4 используй Postman-файлы из `v2/lab4/postman`.
- GitHub Actions запускает unit-тесты, Gateway E2E и приёмку `v2`
  через локальный Keycloak в Compose.
- Gateway использует отдельный Circuit Breaker для чтений каждого downstream.
  Повторы и компенсации выполняются через Redis Streams. Обработчики записи
  Reservation, Payment и Loyalty учитывают `Idempotency-Key`.
- Пути выше относятся к шаблону: перед использованием проверь наличие
  соответствующих файлов в текущем репозитории.

## Сервисы и данные

Реализация Reservation Service находится в отдельном Go-модуле
`services/reservation`. Общие компоненты других сервисов размещай в
отдельном модуле `modules/platform`: YAML-конфигурация (Cobra/Viper),
REST-сервер (Huma на Chi), подключение к PostgreSQL, логирование
и `observability/metrics`.

Соблюдай границы пакетов `internal/models/entities`, `internal/models/coreifc`,
`internal/models/dbifc`, `internal/core/usecases`, `internal/postgres/repos`,
`internal/postgres/converters` и `internal/rest`. Для Reservation разделяй
сценарии, репозитории и обработчики по `hotels` и `bookings`. Сущности не
содержат HTTP DTO и структур Ent; интерфейсы используют сущности и стандартную
библиотеку. Зависимости передавай через конструкторы и собирай вручную в
`cmd/<service>`, без DI-контейнера.
Работай с БД через Ent. Схемы Ent находятся в `ent/schema`,
сгенерированный клиент хранится в репозитории и обновляется через
`go generate ./services/reservation/ent`.
Изменения БД оформляй native Atlas SQL-миграциями `YYYYMMDDHHMM_description.sql`
с `atlas.sum` в `services/reservation/migrations`, без `down` файлов и seed.
Не заменяй их автоматическим
`client.Schema.Create`.

Все параметры выполнения задавай в YAML сервиса; путь выбирается
через `--config`. Не добавляй скрытые настройки через переменные
окружения или значения по умолчанию в Go-коде.
Команды запуска и проверки описаны в `docs/reservation.md`.

Ошибки приложения оформляй через `samber/oops`: статичное сообщение,
переменные данные в атрибутах, причина сохраняется через wrapping.
Метрики Prometheus: HTTP RED с шаблонами маршрутов, Go/process collectors,
состояние пула БД и autometrics операций; не добавляй метки пользователя,
UUID или отдельные счетчики, дублирующие RED. Swagger UI и OpenAPI генерирует
Huma, пути документации и метрик задаются YAML.
Правила форматирования и линтирования взяты из lab1 и хранятся в
`.golangci.yml` каждого Go-модуля: gofumpt, golangci-lint, nolintlint,
lll (120 символов), исключение generated Ent. Makefile находится внутри
соответствующего сервиса или общего модуля; корневого Makefile нет.
Все тесты запускай через gotestsum. Перед завершением выполняй
`make -C modules/platform check` и `make -C services/reservation check`.
Миграции выполняет внешний Atlas runner, приложение не знает о миграциях.
Параметры runner в `scripts/migrations.yaml`, URL БД читается
из выбранного YAML приложения через yq. Docker entrypoint применяет SQL
перед запуском приложения; SQL не встраивается в Go-бинарный файл.

- Gateway Service: порт `8080`, внешнее API и координация сервисов.
- Reservation Service: порт `8070`, таблицы `reservation` и `hotels`.
- Payment Service: порт `8060`, таблица `payment`.
- Loyalty Service: порт `8050`, таблица `loyalty`.

Структура данных из README:

- `reservation`: `id` (SERIAL, первичный ключ), `reservation_uid` (UUID,
  уникальный, обязательный), `username` (VARCHAR(80), обязательный),
  `payment_uid` (UUID, обязательный), `hotel_id` (INT, ссылка на `hotels.id`),
  `status` (VARCHAR(20), обязательный, `PAID` или `CANCELED`),
  `start_date` и `end_data` (TIMESTAMP WITH TIME ZONE).
- `hotels`: `id` (SERIAL, первичный ключ), `hotel_uid` (UUID, уникальный,
  обязательный), `name` (VARCHAR(255)), `country` и `city` (VARCHAR(80)),
  `address` (VARCHAR(255)), `stars` (INT), `price` (INT).
  Все поля, кроме `stars`, обязательные.
- `payment`: `id` (SERIAL, первичный ключ), `payment_uid` (UUID, обязательный),
  `status` (VARCHAR(20), обязательный, `PAID` или `CANCELED`),
  `price` (INT, обязательный).
- `loyalty`: `id` (SERIAL, первичный ключ), `username` (VARCHAR(80),
  уникальный, обязательный), `reservation_count` (INT, обязательный,
  по умолчанию `0`), `status` (VARCHAR(80), обязательный,
  по умолчанию `BRONZE`, допустимы `BRONZE`, `SILVER`, `GOLD`),
  `discount` (INT, обязательный).

## API

Базовый префикс: `/api/v1`. Пользователь определяется по полю `sub` проверенного JWT.

| Метод | Путь | Назначение |
| --- | --- | --- |
| GET | `/api/v1/hotels` | Список отелей с параметрами пагинации `page` и `size` |
| GET | `/api/v1/me` | Бронирования пользователя и статус лояльности |
| GET | `/api/v1/reservations` | Все бронирования пользователя |
| GET | `/api/v1/reservations/{reservationUid}` | Конкретное бронирование с проверкой принадлежности пользователю |
| POST | `/api/v1/reservations` | Создание бронирования |
| DELETE | `/api/v1/reservations/{reservationUid}` | Отмена бронирования |
| GET | `/api/v1/loyalty` | Информация о статусе лояльности |

Создание бронирования принимает `Content-Type: application/json` и тело:

```json
{
  "hotelUid": "049161bb-badd-4fa8-9d90-87c9a82b0668",
  "startDate": "2021-10-08",
  "endDate": "2021-10-11"
}
```

README ссылается на OpenAPI-файл `[inst][v2] Hotels Booking System.yml`.
Если файл доступен, сверяй с ним детали контрактов, не описанные в README.

## Создание бронирования

1. Проверь существование отеля по `hotelUid`. Количество мест считается
   бесконечным; ограничение доступности номеров не требуется.
2. Рассчитай количество ночей как разницу `endDate` и `startDate` и общую
   стоимость по цене отеля.
3. Получи текущую скидку пользователя из Loyalty Service и примени ее
   к стоимости.
4. Создай запись об оплате в Payment Service.
5. Увеличь счетчик бронирований в Loyalty Service.

Скидка для нового бронирования определяется до увеличения счетчика.

| Статус | Количество бронирований | Скидка |
| --- | --- | --- |
| BRONZE | Менее 10 | 5% |
| SILVER | От 10 до 19 | 7% |
| GOLD | От 20 | 10% |

Новый пользователь по умолчанию имеет статус `BRONZE`.

## Отмена бронирования

- Установи статус бронирования `CANCELED`.
- Установи статус связанной оплаты в Payment Service `CANCELED`.
- Уменьши счетчик бронирований в Loyalty Service.
- Пересчитай статус лояльности: при переходе ниже границы уровня
  пользователь может потерять статус `SILVER` или `GOLD`.

## Тестовые данные

Отель:

- `id`: `1`.
- `hotelUid`: `049161bb-badd-4fa8-9d90-87c9a82b0668`.
- `name`: `Ararat Park Hyatt Moscow`.
- `country`: `Россия`.
- `city`: `Москва`.
- `address`: `Неглинная ул., 4`.
- `stars`: `5`.
- `price`: `10000`.

Пользователь программы лояльности:

- `id`: `1`.
- `username`: `Test Max`.
- `reservation_count`: `25`.
- `status`: `GOLD`.
- `discount`: `10`.

## Неоднозначности спецификации

- В SQL из README конечная дата названа `end_data`, а в API используется
  `endDate`. Перед изменением схемы проверь существующую реализацию.
- Пример URL списка отелей в README записан как
  `/api/v1/hotels&page=...&size=...`, без `?`. Проверь контракт по OpenAPI
  и реализации перед изменением обработки пагинации.
- Локальный README не задает команды сборки и тестирования,
  правила округления стоимости и поведение при отказах сервисов.
  Уточняй эти детали по файлам проекта; не выдавай предположения
  за требования README.
