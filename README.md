# Voice AI Platform

Монорепозиторий для Go-сервисов, PostgreSQL и Vue 3. Контракты описаны в Protobuf. Сервисы общаются по gRPC, а API Gateway публикует REST/JSON API и спецификацию OpenAPI.

## Полный локальный запуск

Все команды выполняйте из корня репозитория. [Основной Compose](docker-compose.yml) поднимает шесть сервисов — Vue, API Gateway, Platform, PostgreSQL, Mailpit и Swagger UI. Для регистрации и работы в кабинете этого достаточно. [Голосовые сервисы](#голосовые-сервисы) запускайте отдельно, если хотите проверить диалог, распознавание речи или SIP.

### 1. Подготовьте окружение

Нужны [mise](https://mise.jdx.dev/), работающий Docker с Compose и curl. При первом запуске потребуется сеть для загрузки инструментов, образов и npm-пакетов. Используйте доверенную машину и синтетические данные. Значения в [примере окружения](.env.example) предназначены для разработки.

```sh
docker compose version
docker info >/dev/null
test -f .env || cp .env.example .env
mise install
mise run install
docker compose config --quiet
```

Если mise запрашивает доверие, сначала изучите [mise.toml](mise.toml), затем выполните `mise trust` и повторите установку. Версии Go и Node.js закреплены в этом файле. Команда `mise run install` устанавливает зависимости на хосте для сборки, генерации и тестов. Контейнер `web` выполняет свой `npm ci` при запуске. Для запуска только через Docker достаточно файла `.env` и команды Compose из следующего шага.

По умолчанию нужны свободные порты 5173, 8080, 8081, 5432, 8025 и 1025. Если на компьютере уже работает PostgreSQL на 5432, задайте в `.env` значение `POSTGRES_PORT=15432`. Platform продолжит подключаться к `postgres:5432` внутри Docker.

Сохраните `WEB_ORIGIN=http://localhost:5173` и `SMTP_ADDR=mailpit:1025`. Для локальной почты оставьте `SMTP_STARTTLS=false` и пустые SMTP-учётные данные.

### 2. Запустите сервисы

Для прослушивания русских голосов в кабинете [подготовьте образцы Silero](services/platform/README.md#модели-и-образцы) до запуска Platform. Для синтеза собственного текста запустите также `docker compose --profile voice-preview up -d --build preview-speech`. Стандартные образцы для синтеза не нужны.

На новом томе PostgreSQL [скрипт инициализации](services/platform/init-local.sql) применит все миграции и задаст пароль роли приложения `voice_app`. Переходите сразу к запуску всего стенда.

**Если том уже содержит базу**, пересборка контейнеров не обновит схему. Сделайте резервную копию и сверьте схему с [порядком обновления Platform](services/platform/README.md#обновление-действующего-стенда). Для перехода с текстовых ключей на UUID нужна таблица сопоставления владельцев.

Укажите номер **первой недостающей** миграции. Например, для базы после 020 выполните из корня проекта

```sh
docker compose stop platform
docker compose up -d --wait postgres
mise run migrate 021
```

Команда применит файлы из [migrations](migrations/) с 021 до последнего по порядку и остановится при первой ошибке. Уже выполненные миграции она не пропускает. Если применена 024, используйте `mise run migrate 025`. На актуальной базе пропустите этот шаг.

Запустите весь стенд

```sh
docker compose up -d --build
docker compose ps -a
```

Для запуска с выводом журналов в текущий терминал вместо фоновой команды используйте `mise run dev`. Дождитесь готовности PostgreSQL и сообщения Vite `ready` в `docker compose logs -f web`. Выйдите из просмотра журналов через Ctrl+C. Во время первого `npm ci` контейнер уже работает, но страница ещё может быть недоступна.

### 3. Проверьте готовность

```sh
curl -fsS -o /dev/null -w 'Gateway: %{http_code}\n' http://localhost:8080/health/ready
curl -fsS http://localhost:5173/api/v1/system/ping
curl -fsS http://127.0.0.1:8025/api/v1/messages -o /dev/null
```

Ожидайте `Gateway: 204`, затем JSON с `"status":"ok"` и `"service":"platform"`. Вторая команда проходит через прокси Vue, API Gateway и Platform до PostgreSQL. Последняя проверяет доступность Mailpit без вывода писем.

### 4. Создайте первую организацию

1. Откройте [регистрацию](http://localhost:5173/register) в Chromium. Укажите имя, тестовый адрес, например `anna@example.invalid`, и дважды введите пароль длиной 15–128 символов.
2. В [Mailpit](http://127.0.0.1:8025) откройте письмо, перейдите по полной ссылке вместе с фрагментом `#token=…` и нажмите **Подтвердить email**. Ссылка действует 24 часа. После повторной отправки используйте последнее письмо.
3. [Войдите](http://localhost:5173/login), введите название и нажмите **Создать организацию**. В [кабинете](http://localhost:5173/app) вы станете её владельцем.
4. Чтобы проверить приглашения, зарегистрируйте второго пользователя в отдельном профиле браузера. Пригласите его из раздела сотрудников и примите приглашение под вторым пользователем. Две обычные вкладки одного профиля используют общую сессию.

[Главная](http://localhost:5173/) и кабинет работают через один origin. Используйте именно `localhost` для кабинета. API Gateway проверяет `Origin` изменяющих запросов, а браузер передаёт сессию в cookie. [Swagger UI](http://localhost:8081) и [OpenAPI JSON](http://localhost:8080/openapi/openapi.swagger.json) служат для просмотра контракта. Правила ручных запросов описаны в [инструкции Platform](services/platform/README.md#вход-и-пользовательские-сессии).

### Диагностика и остановка

```sh
docker compose ps -a
docker compose logs --tail=100 postgres platform api-gateway web mailpit
```

| Симптом | Что проверить |
| --- | --- |
| Порт занят | Измените соответствующий порт хоста в `.env` и повторите запуск. Порт 5173 закреплён в Compose. Внутренние адреса контейнеров оставьте прежними. |
| Gateway возвращает 503 | Проверьте журналы Platform, миграции и пароль `voice_app`. Явный `DATABASE_URL` переопределяет адрес из Compose. Изменение `.env` само по себе не меняет пароль в существующей БД. |
| При входе или регистрации приходит 403 | Сверьте адрес в браузере и `WEB_ORIGIN`, включая схему и порт. После изменения `.env` выполните `docker compose up -d`. |
| Письма нет | Проверьте `SMTP_ADDR`, журнал Platform и адрес получателя в Mailpit. Для зарегистрированного, но ещё не подтверждённого адреса используйте [повторную отправку](http://localhost:5173/resend-verification). По умолчанию интервал составляет минуту. |

Остановите основной стенд командой `mise run down` или `docker compose down`. Данные PostgreSQL останутся в томе `postgres-data`. Письма Mailpit при удалении контейнера пропадут.

## Приёмка Identity

Для автоматической проверки с двумя пользователями на Linux нужны также серверные утилиты PostgreSQL 16+, Bash и Chromium. После установки зависимостей на хосте выполните

```sh
mise exec -- web/node_modules/.bin/playwright install chromium
mise run identity-acceptance
```

[Сценарий приёмки](docs/identity-acceptance.md) сам поднимает временный PostgreSQL, отдельный Mailpit, Platform, API Gateway и Vue. Освободите порты 5195, 18015 и 19015. Команда проверяет в том числе миграцию с историей, права в двух вкладках и отзыв сессии, затем останавливает тестовый стенд.

## Голосовые сервисы

**Текстовый диалог.** В одном терминале выполните `mise run voice`, в другом отправьте запрос

```sh
curl -fsS http://127.0.0.1:18090/simulate \
  -H 'Content-Type: application/json' \
  -d '{"answers":["не знаю","да"]}'
```

[Симулятор](services/voice-gateway/README.md) вернёт `"intent":"yes"`. Он работает без моделей и БД. Перед запуском `voice-local` остановите его через Ctrl+C, чтобы освободить порт 18090.

**Речь и локальная модель.** Нужны Python 3, место для весов и сеть при первом запуске. Один файл RusMind занимает около 5,3 ГБ. Запустите модели и дождитесь успешного ответа обоих сервисов. Пока загружаются веса, повторяйте проверки готовности.

```sh
mise run models-up
curl -fsS http://127.0.0.1:18089/health
curl -fsS http://127.0.0.1:18091/health
```

Запустите `mise run voice-local` и оставьте его работать. В другом терминале выполните

```sh
curl -fsS http://127.0.0.1:18090/health/ready
mise run models-check
```

[Проверка моделей](local-models/README.md) передаёт WAV между синтезом и распознаванием, классифицирует текст и сохраняет ответ в `local-models/.cache/reply.wav`.

**Потоковое аудио.** Для разговора с микрофона оставьте модели запущенными. На Linux выполните `mise run sip-up 192.168.3.95`, заменив пример на частный IPv4 хоста Docker. Настройте софтфон по [инструкции SIP-стенда](local-models/dialer/README.md) и наберите 700. Для автоматической проверки с программным абонентом и записью истории в отдельную PostgreSQL используйте [локальный пилот](local-models/pilot/README.md). Оба сценария работают без внешнего телефонного оператора.

По окончании остановите используемый SIP-стенд через `mise run sip-down` или пилот через `local-models/pilot/compose.sh down`. Завершите `voice-local` через Ctrl+C и выполните `mise run models-down`. Веса сохранятся.

## Структура

[Как добавить модуль Platform](docs/platform-modules.md) — пример операции, границы слоёв и проверка импортов.

```text
api/openapi/             Сгенерированная OpenAPI-спецификация
proto/platform/v1/       Protobuf-источник контрактов
proto/gen/go/            Сгенерированный Go/gRPC/gateway-код
services/api-gateway/    Внешний HTTP/JSON gateway
services/platform/       Identity, почтовая очередь и VoiceService
services/voice-gateway/  Симулятор, аудиосессии и адаптеры речи
vendor/                  Go-зависимости, необходимые для сборки
web/                     Vue 3 + TypeScript frontend
```

REST-маршруты задаются `google.api.http`-аннотациями в `.proto`. Методы без таких аннотаций доступны только по gRPC. Не редактируйте сгенерированный код вручную.

## Команды разработки

Запускайте команды через `mise run` из корня репозитория.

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

Go-команды используют `vendor/`. Версии npm-пакетов закреплены в [web/package-lock.json](web/package-lock.json), модули Buf — в [buf.lock](buf.lock). После изменения Go-зависимостей запустите `mise run vendor` и добавьте обновлённый каталог в коммит. После изменения frontend-зависимостей обновите lockfile и `node_modules` командой `mise run install`.

Buf-конфигурация закрепляет версии генераторов. OpenAPI 2.0 генерируется из тех же protobuf-контрактов и отображается Swagger UI. Для записи голосовых сессий в PostgreSQL проверьте [настройки Platform](services/platform/README.md).
