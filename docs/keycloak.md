# Keycloak для ЛР №5

## Локальный запуск

Из корня проекта запустите `scripts/start-local.sh --build`. Скрипт запускает
Keycloak в Compose, ждёт импорта realm `lab5`, загружает ключи и запускает
PostgreSQL, Redis и четыре сервиса. Keycloak доступен только на
`127.0.0.1:8081`, Gateway — на `127.0.0.1:8080`.

В учебном realm клиент `lab5-postman` использует **Direct Access Grants**
и аутентификацию по client secret. Realm добавляет
`https://hotels-booking.lab5/api` в `aud` токена. Запрос выдачи JWT
отправляет `grant_type=password`, `client_id`, `client_secret`, `username`,
`password` и scope `openid profile email`.

Настройки по умолчанию предназначены для локальной проверки. Пользователь
`lab5-test`, пароль `lab5-local-password`, секрет клиента
`lab5-local-client`. Для нового локального realm значения пароля и
секрета можно передать как `OAUTH_PASSWORD` и `OAUTH_CLIENT_SECRET`.
Keycloak хранит данные realm в отдельном volume и импортирует настройки при
первом запуске. Для существующего realm меняйте учётные данные в Keycloak.

Проверка выдачи токена и полная приёмка `v2` через Newman.

```sh
node scripts/check-oidc.mjs
environment=$(mktemp)
trap 'rm -f "$environment"' EXIT
node scripts/prepare-postman.mjs > "$environment"
newman run -e "$environment" v2/postman/collection.json
```

Этот же файл окружения можно импортировать в Postman вместе с коллекцией
`v2/postman/collection.json`.

## Discovery и проверка JWT

Скрипт подготовки читает `issuer`, `jwks_uri` и `token_endpoint` из
`/.well-known/openid-configuration` полного URL realm. JWK Set и метаданные
сохраняются в `.auth`. Сервисы используют `go-jose/v4` для проверки
подписи RS256, `kid`, `iss`, `aud` и
обязательный `exp` по локальному JWKS. Пользователь определяется по `sub`.
Во время обработки API-запросов сервисы не обращаются к Keycloak.

Gateway передаёт исходный Bearer JWT в downstream. Для фоновых повторов
после завершения HTTP-запроса Gateway подписывает отдельный Ed25519 JWT
на одну минуту. Он содержит владельца операции и привязан к HTTP-методу и пути.
Downstream проверяют его по `recovery-jwks.json`. В Redis пользовательские
JWT не хранятся. Приватный `recovery-key.json` монтируется только в Gateway.

## CI и облачный деплой

GitHub Actions запускает локальный Keycloak и весь стек Compose, затем
прогоняет полную коллекцию `v2` через GitHub Education Autograding.
Для этого отдельный облачный IdP и его секреты в GitHub не требуются.

Для необязательного деплоя в Kubernetes передайте в `IDENTITY_PROVIDER_URL`
полный HTTPS-адрес внешнего realm Keycloak, например
`https://id.example.org/realms/lab5`. На внешнем сервере настройте
Direct Access Grants и тот же audience. Передайте устойчивый приватный JWK
Gateway как `GATEWAY_RECOVERY_KEY`. Workflow получает JWKS внешнего realm
и загружает ключи в Kubernetes Secret каждого сервиса.
