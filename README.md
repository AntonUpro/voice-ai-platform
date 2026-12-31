# Voice AI Platform

Монорепозиторий для Go-сервисов, PostgreSQL и Vue 3. Межсервисные контракты описываются в Protobuf: gRPC используется внутри, `grpc-gateway` публикует REST/JSON API и спецификацию OpenAPI.

[Voice Gateway](services/voice-gateway/README.md) — локальный симулятор разговора и подключение локальной модели. Запускается отдельно через `mise run voice`.

[Локальные модели](local-models/README.md) — RusMind, Faster Whisper, Silero VAD и TTS.

## Требования

- [mise](https://mise.jdx.dev/) для версий Go и Node.js и команд разработки
- Docker Compose для запуска платформы и инфраструктуры
- доступ к сети при первой установке инструментов и frontend-пакетов

Версии Go и Node.js закреплены в `mise.toml`. Go-зависимости находятся в `vendor/`, npm-зависимости закреплены в `web/package-lock.json`, а Buf-модули — в `buf.lock`.

## Первый запуск

```sh
cp .env.example .env
mise install
mise run install
mise run dev
```

`mise run dev` запускает сервисы через Docker Compose и собирает образы. Frontend-контейнер устанавливает npm-пакеты из lockfile при запуске.

- Frontend: http://localhost:5173
- REST API: http://localhost:8080/api/v1/system/ping
- API readiness: http://localhost:8080/health/ready
- OpenAPI JSON: http://localhost:8080/openapi/openapi.swagger.json
- Swagger UI: http://localhost:8081
- [Почта Mailpit](http://127.0.0.1:8025) и [настройки SMTP](services/platform/README.md#системные-письма)

`mise run down` останавливает контейнеры. Данные PostgreSQL сохраняются в Docker volume `postgres-data`. На пустом томе Compose применяет миграции автоматически. Для существующего тома перед запуском [обновите схему и подключение Platform](services/platform/README.md#подключение-приложения).

## Структура

[Как добавить модуль Platform](docs/platform-modules.md) — пример операции, границы слоёв и проверка импортов.

```text
api/openapi/             Сгенерированная OpenAPI-спецификация
proto/platform/v1/       Protobuf-источник контрактов
proto/gen/go/            Сгенерированный Go/gRPC/gateway-код
services/api-gateway/    Внешний HTTP/JSON gateway
services/platform/       Первый Go gRPC-сервис
vendor/                  Go-зависимости, необходимые для сборки
web/                     Vue 3 + TypeScript frontend
```

REST-маршруты задаются `google.api.http`-аннотациями в `.proto`. Методы без таких аннотаций доступны только по gRPC. Не редактируйте сгенерированный код вручную.

## Команды разработки

Запускайте команды через `mise run` из корня репозитория:

| Команда | Назначение |
| --- | --- |
| `mise run install` | Установить frontend-зависимости по lockfile |
| `mise run dev` | Собрать образы и запустить Docker Compose |
| `mise run down` | Остановить Docker Compose |
| `mise run generate` | Сгенерировать protobuf-код, OpenAPI и TypeScript API |
| `mise run proto-lint` | Проверить protobuf-контракты |
| `mise run proto-breaking` | Проверить совместимость с веткой `main` |
| `mise run format` | Отформатировать Go и frontend-код |
| `mise run architecture` | Проверить зависимости Go-пакетов |
| `mise run identity-acceptance` | [Проверить Identity с PostgreSQL, Mailpit и Chromium](docs/identity-acceptance.md) |
| `mise run lint` | Проверить архитектуру, запустить `go vet` и проверку типов frontend |
| `mise run vendor` | Обновить закоммиченные Go-зависимости в `vendor/` |

Go-команды используют `vendor/`. После изменения Go-зависимостей запустите `mise run vendor` и добавьте обновлённый каталог в коммит. После изменения frontend-зависимостей обновите lockfile и `node_modules` командой `mise run install`.

Buf-конфигурация закрепляет версии генераторов. OpenAPI 2.0 генерируется из тех же protobuf-контрактов и отображается Swagger UI. Для записи голосовых сессий в PostgreSQL проверьте [настройки Platform](services/platform/README.md).
