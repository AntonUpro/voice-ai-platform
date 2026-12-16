Техническая архитектура универсальной Voice AI Platform на Go
С учётом твоих ответов я бы проектировал продукт как мультитенантную SaaS-платформу для малого и среднего бизнеса, в которой пользователь самостоятельно создаёт голосовых AI-агентов, настраивает сценарии, подключает телефонию и запускает входящие или исходящие звонки.

И сразу мой главный совет: начинай с Monorepo и модульного монолита, а не с набора микросервисов.

Ты разрабатываешь проект самостоятельно. Если сразу разделить систему на 10–15 микросервисов, большую часть времени придётся тратить на инфраструктуру, коммуникации между сервисами, деплой и отладку.

При этом архитектуру нужно построить так, чтобы в дальнейшем отдельные компоненты можно было относительно безболезненно вынести в самостоятельные сервисы.

Я предлагаю следующую стратегию:
- Один Git-репозиторий.
- Один основной Go Backend.
- Несколько независимо запускаемых Go-процессов из общей кодовой базы.
- PostgreSQL как основная база данных.
- RabbitMQ для фоновых задач и событий.
- Redis для временного состояния и координации.
- Отдельный realtime-компонент для обработки аудио.
- Сменные адаптеры телефонии, ASR, TTS и LLM.
- Отдельный Web-интерфейс для управления платформой.
  Важное различие: один репозиторий не означает один процесс. В Monorepo можно иметь несколько приложений, которые собираются независимо, но используют общие библиотеки и доменную логику.
1. Общая архитектура продукта
   Я бы разделил систему на пять логических подсистем.
1. SaaS Platform

Личный кабинет пользователя:
- Компании и сотрудники.
- Голосовые агенты.
- Конструктор сценариев.
- Кампании обзвона.
- Интеграции.
- Статистика и биллинг.

REST API / WebSocket
2. Core Backend (Go)

- Authentication / Tenants.
- Agent Management.
- Scenario Engine.
- Campaign Manager.
- Call Manager.
- Integration Manager.
- Billing.

Внутренние события / RabbitMQ
3. Voice Runtime

- Управление сессиями звонков.
- Audio Processing.
- VAD.
- Streaming ASR.
- Dialogue Engine.
- Streaming TTS.
- Barge-in.

Provider Adapters
4. Telephony
   Внешние провайдеры, SIP, Asterisk, FreeSWITCH

5. AI Providers
   ASR, TTS, LLM, локальные модели


Общая инфраструктура

PostgreSQL · Redis · RabbitMQ · S3 · Prometheus · Grafana

При этом есть два разных потока работы.

Управляющий поток (Control Plane): создание агентов, настройка сценариев, запуск кампаний, пользователи, настройки интеграций.

Поток выполнения (Data Plane): реальные телефонные звонки, аудио, распознавание речи, генерация ответов.

Я бы разделил их логически с самого начала. Это важное решение: впоследствии можно будет масштабировать обработку звонков независимо от личного кабинета.
2. Как организовать Git-репозитории
   Это один из самых важных вопросов, особенно когда работаешь один.

Есть три основных варианта.
Подход	Преимущества	Недостатки
Monorepo	Единая кодовая база, простые изменения, общие типы	Репозиторий растёт
Multirepo	Независимые сервисы и релизы	Сложнее разработка и интеграция
Гибридный	Гибкость при масштабировании	Больше организационной сложности
Мой выбор — Monorepo
Почему:
1. Пока ты один разработчик, тебе не нужно координировать изменения между разными репозиториями.
2. Общие структуры данных, интерфейсы и контракты будут находиться рядом.
3. Можно менять API между внутренними компонентами без публикации отдельных Go-модулей.
4. Единая CI/CD-система.
5. Один набор инструментов разработки.
6. Проще рефакторить архитектуру на раннем этапе.
   Рекомендуемая структура репозитория
   Я бы назвал репозиторий, например, voice-platform.
   voice-platform/
   │
   ├── cmd/
   │   ├── api/
   │   │   └── main.go
   │   │
   │   ├── worker/
   │   │   └── main.go
   │   │
   │   ├── voice-gateway/
   │   │   └── main.go
   │   │
   │   ├── scheduler/
   │   │   └── main.go
   │   │
   │   └── migrate/
   │       └── main.go
   │
   ├── internal/
   │   │
   │   ├── modules/
   │   │   ├── auth/
   │   │   ├── tenant/
   │   │   ├── agent/
   │   │   ├── scenario/
   │   │   ├── campaign/
   │   │   ├── call/
   │   │   ├── dialogue/
   │   │   ├── integration/
   │   │   ├── billing/
   │   │   └── analytics/
   │   │
   │   ├── voice/
   │   │   ├── session/
   │   │   ├── media/
   │   │   ├── vad/
   │   │   └── pipeline/
   │   │
   │   ├── providers/
   │   │   ├── telephony/
   │   │   │   ├── voximplant/
   │   │   │   ├── exolve/
   │   │   │   ├── sip/
   │   │   │   ├── asterisk/
   │   │   │   └── freeswitch/
   │   │   │
   │   │   ├── asr/
   │   │   │   ├── yandex/
   │   │   │   └── salute/
   │   │   │
   │   │   ├── tts/
   │   │   │   ├── yandex/
   │   │   │   └── salute/
   │   │   │
   │   │   └── llm/
   │   │       ├── gigachat/
   │   │       ├── yandex/
   │   │       └── openai_compatible/
   │   │
   │   ├── infrastructure/
   │   │   ├── postgres/
   │   │   ├── rabbitmq/
   │   │   ├── redis/
   │   │   ├── s3/
   │   │   └── logger/
   │   │
   │   └── platform/
   │       ├── config/
   │       ├── http/
   │       ├── grpc/
   │       ├── middleware/
   │       └── observability/
   │
   ├── pkg/
   │   ├── contracts/
   │   ├── errors/
   │   └── types/
   │
   ├── api/
   │   ├── openapi/
   │   └── proto/
   │
   ├── migrations/
   │
   ├── web/
   │   └── admin/
   │
   ├── deployments/
   │   ├── docker/
   │   ├── compose/
   │   └── monitoring/
   │
   ├── configs/
   │
   ├── scripts/
   │
   ├── tests/
   │   ├── integration/
   │   ├── e2e/
   │   └── fixtures/
   │
   ├── docs/
   │
   ├── Makefile
   ├── Dockerfile
   ├── docker-compose.yml
   └── go.mod


Это целевая структура, но не нужно создавать все каталоги сразу.
Что важно в этой структуре
cmd/ — только точки входа приложений.

Например, cmd/api/main.go запускает HTTP API, а cmd/worker/main.go запускает обработчики фоновых задач.

internal/modules/ — бизнес-модули.

Например, модуль campaign не должен напрямую обращаться к внутренним структурам модуля agent или менять его таблицы. Взаимодействие должно происходить через публичные интерфейсы модуля.

internal/providers/ — интеграции с внешними системами.

Здесь находятся реализации интерфейсов ASR, TTS, LLM и телефонии.

internal/infrastructure/ — технические реализации PostgreSQL, Redis, RabbitMQ и S3.

pkg/ — только код, который действительно должен быть доступен другим Go-модулям. Не нужно превращать его в свалку общих функций.
Как собирать приложения
Все приложения используют один go.mod.
go build -o bin/api ./cmd/api
go build -o bin/worker ./cmd/worker
go build -o bin/voice-gateway ./cmd/voice-gateway
go build -o bin/scheduler ./cmd/scheduler


В Docker можно собирать отдельные образы из одного репозитория.

То есть у тебя будет единая кодовая база, но четыре независимо запускаемых приложения.

Не рекомендую создавать отдельные Go-модули для каждого сервиса на старте. Это добавит сложности с зависимостями и версионированием, но практически не даст преимуществ.
3. Какие приложения нужно запускать
   Я бы начал с четырёх основных процессов.
   Приложение	Назначение	Нагрузка
   API	Личный кабинет и REST API	HTTP-запросы
   Worker	Фоновые задачи, события	RabbitMQ
   Voice Gateway	Обработка аудио и звонков	Realtime
   Scheduler	Запуск кампаний и планирование звонков	Периодические задачи
   Отдельный процесс миграций будет запускаться при деплое, но постоянно работать ему не нужно.
   3.1 API
   Основной HTTP-сервер.

Отвечает за:
- Регистрацию и авторизацию.
- Создание компаний.
- Управление агентами.
- Настройку сценариев.
- Управление провайдерами.
- Создание кампаний.
- Получение истории звонков.
- Статистику.
- Webhooks.
  Я бы использовал chi или gin. Для этого проекта мне больше нравится chi: он лёгкий, хорошо сочетается с обычными Go HTTP handlers и не навязывает архитектуру.
  3.2 Worker
  Обработчик фоновых событий.

Например:
campaign.created
↓
Campaign Worker
↓
Получение списка контактов
↓
Создание заданий звонков
↓
call.scheduled
↓
Call Worker


Другие задачи:
- Обработка результатов звонков.
- Генерация отчётов.
- Повторная обработка неудачных задач.
- Обработка вебхуков.
- Подсчёт расходов.
- Удаление устаревших временных данных.
  3.3 Voice Gateway
  Самый технически интересный компонент.

Он отвечает за активные голосовые сессии.

Пример:
Telephony Provider
|
| Audio Stream
|
Voice Gateway
|
+-- Session Manager
|
+-- Audio Processor
|
+-- VAD
|
+-- ASR Adapter
|
+-- Dialogue Engine
|
+-- TTS Adapter
|
+-- Audio Output


Здесь я бы особенно внимательно отнёсся к управлению жизненным циклом звонка.

Каждый звонок — это отдельная сессия с собственным состоянием, контекстом, аудиобуферами и таймаутами.

Не нужно хранить всё это в PostgreSQL при каждом изменении аудиопакета. Оперативное состояние находится в памяти Voice Gateway, а в БД сохраняются значимые переходы и результаты.
3.4 Scheduler
Его задача — запускать кампании и планировать звонки.

Например:
- Кампания запущена.
- Проверено расписание.
- Проверены ограничения по времени звонка.
- Выбраны доступные контакты.
- Проверен лимит одновременных звонков.
- Созданы задания.
- Задания отправлены в очередь.
  Scheduler не должен самостоятельно совершать звонки.
4. Главная бизнес-модель: как устроены сущности платформы
   Перед проектированием таблиц важно определить иерархию сущностей.

Я бы использовал следующую модель:
Organization (Компания)
Клиент твоей SaaS-платформы
Users
Сотрудники компании

Integrations
CRM, API, телефония


Agents
Голосовые сотрудники компанииScenarios
Правила ведения диалогаTools
Действия, доступные агенту
Campaigns
Конкретные кампании обзвонаContacts
Клиенты, которым нужно позвонить
Calls / Sessions
Отдельные телефонные разговорыMessages / Tool Executions
История диалога и выполненные действияCall Results
Итог разговора и извлечённые данные

Обрати внимание на разделение Agent и Scenario.

Например, компания создаёт агента «Анна», выбирает женский голос и подключает его к двум сценариям:
- Подтверждение заказа.
- Уведомление о доставке.
  То есть агент — это персонаж и его настройки, сценарий — алгоритм общения.

А кампания — конкретный запуск этого алгоритма на определённой базе контактов.

Такую структуру будет удобно масштабировать.
5. Модель данных PostgreSQL
   Я бы сразу использовал PostgreSQL с разделением данных по организациям через organization_id.

Это мультитенантная архитектура: одна база данных обслуживает множество компаний, но данные каждой компании изолированы.

Для MVP не нужно создавать отдельную базу для каждого клиента.
5.1 Основные таблицы
Ниже предлагаю структуру таблиц, которую можно использовать как основу первой версии.

Пользователи и организации
Таблица	Назначение
organizations	Компании
users	Пользователи
organization_members	Связь пользователей с компаниями
api_keys	API-ключи
subscriptions	Тарифные планы и подписки
Голосовые агенты
Таблица	Назначение
agents	Голосовые агенты
agent_versions	Версии настроек агентов
scenarios	Сценарии общения
scenario_versions	Версии сценариев
tools	Инструменты и API-функции
agent_tools	Связь агентов с инструментами
knowledge_bases	Базы знаний
Телефония и интеграции
Таблица	Назначение
telephony_providers	Настройки телефонных провайдеров
phone_numbers	Телефонные номера
integrations	Подключения внешних систем
provider_credentials	Зашифрованные учётные данные
Обзвон и звонки
Таблица	Назначение
campaigns	Кампании
contacts	Контакты
campaign_contacts	Контакты конкретной кампании
calls	Телефонные звонки
call_events	События звонка
conversations	Диалоговые сессии
messages	Сообщения диалога
tool_executions	Вызовы внешних инструментов
call_results	Результаты звонков
Экономика и контроль
Таблица	Назначение
usage_records	Расходы на ресурсы
billing_transactions	Финансовые операции
webhook_endpoints	Webhook-подписки
webhook_deliveries	Доставка вебхуков
consent_records	Согласия на звонки
suppression_list	Отказы от звонков
Необязательно создавать все эти таблицы в первой миграции. Но модель данных стоит проектировать с учётом их будущего появления.
5.2 Ключевые таблицы подробнее
organizations
CREATE TABLE organizations (
id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name VARCHAR(255) NOT NULL,
    slug VARCHAR(100) NOT NULL UNIQUE,

    status VARCHAR(30) NOT NULL DEFAULT 'active',

    timezone VARCHAR(50) NOT NULL DEFAULT 'Europe/Moscow',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


users
CREATE TABLE users (
id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    email VARCHAR(255) NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,

    name VARCHAR(255),

    status VARCHAR(30) NOT NULL DEFAULT 'active',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


organization_members
CREATE TABLE organization_members (
organization_id UUID NOT NULL
REFERENCES organizations(id),

    user_id UUID NOT NULL
        REFERENCES users(id),

    role VARCHAR(30) NOT NULL DEFAULT 'member',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (organization_id, user_id)
);


Роли на первом этапе:
- owner;
- admin;
- operator;
- viewer.
  agents
  CREATE TABLE agents (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

  organization_id UUID NOT NULL
  REFERENCES organizations(id),

  name VARCHAR(255) NOT NULL,
  description TEXT,

  voice_provider VARCHAR(100),
  voice_id VARCHAR(255),

  language VARCHAR(20) NOT NULL DEFAULT 'ru-RU',

  system_prompt TEXT,

  settings JSONB NOT NULL DEFAULT '{}',

  status VARCHAR(30) NOT NULL DEFAULT 'draft',

  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

  UNIQUE (organization_id, id)
  );


scenarios
CREATE TABLE scenarios (
id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    organization_id UUID NOT NULL
        REFERENCES organizations(id),

    name VARCHAR(255) NOT NULL,

    mode VARCHAR(30) NOT NULL,

    definition JSONB NOT NULL,

    version INTEGER NOT NULL DEFAULT 1,

    status VARCHAR(30) NOT NULL DEFAULT 'draft',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (organization_id, id)
);


Здесь mode может принимать значения:
- scripted
- hybrid
- ai
  А definition содержит граф сценария, переходы, условия, шаблоны сообщений и прочие настройки.

Я бы всё-таки впоследствии вынес версии сценариев в отдельную таблицу scenario_versions, чтобы опубликованные сценарии оставались неизменными.
agent_scenarios
CREATE TABLE agent_scenarios (
agent_id UUID NOT NULL REFERENCES agents(id),
scenario_id UUID NOT NULL REFERENCES scenarios(id),

    is_default BOOLEAN NOT NULL DEFAULT FALSE,

    PRIMARY KEY (agent_id, scenario_id)
);


В реальной реализации здесь также нужно контролировать принадлежность обеих сущностей одной организации.
campaigns
CREATE TABLE campaigns (
id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    organization_id UUID NOT NULL
        REFERENCES organizations(id),

    agent_id UUID NOT NULL,
    scenario_id UUID NOT NULL,

    name VARCHAR(255) NOT NULL,

    direction VARCHAR(20) NOT NULL DEFAULT 'outbound',

    status VARCHAR(30) NOT NULL DEFAULT 'draft',

    scheduled_at TIMESTAMPTZ,

    max_concurrent_calls INTEGER NOT NULL DEFAULT 1,

    retry_policy JSONB NOT NULL DEFAULT '{}',

    settings JSONB NOT NULL DEFAULT '{}',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    FOREIGN KEY (organization_id, agent_id)
        REFERENCES agents(organization_id, id),

    FOREIGN KEY (organization_id, scenario_id)
        REFERENCES scenarios(organization_id, id)
);


contacts
CREATE TABLE contacts (
id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    organization_id UUID NOT NULL
        REFERENCES organizations(id),

    name VARCHAR(255),

    phone VARCHAR(30) NOT NULL,

    external_id VARCHAR(255),

    metadata JSONB NOT NULL DEFAULT '{}',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (organization_id, id)
);

CREATE INDEX idx_contacts_phone
ON contacts(organization_id, phone);


campaign_contacts
CREATE TABLE campaign_contacts (
id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    campaign_id UUID NOT NULL
        REFERENCES campaigns(id),

    contact_id UUID NOT NULL
        REFERENCES contacts(id),

    status VARCHAR(30) NOT NULL DEFAULT 'pending',

    attempts INTEGER NOT NULL DEFAULT 0,

    next_attempt_at TIMESTAMPTZ,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (campaign_id, contact_id)
);


calls
CREATE TABLE calls (
id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    organization_id UUID NOT NULL
        REFERENCES organizations(id),

    campaign_id UUID,
    contact_id UUID,

    agent_id UUID NOT NULL,
    scenario_id UUID NOT NULL,

    direction VARCHAR(20) NOT NULL,

    provider VARCHAR(100),
    provider_call_id VARCHAR(255),

    phone_from VARCHAR(30),
    phone_to VARCHAR(30),

    status VARCHAR(30) NOT NULL,

    started_at TIMESTAMPTZ,
    answered_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,

    duration_seconds INTEGER,

    recording_url TEXT,

    metadata JSONB NOT NULL DEFAULT '{}',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (organization_id, id)
);


В промышленной реализации я бы добавил составные внешние ключи для campaign_id, contact_id, agent_id, scenario_id, чтобы исключить случайную связь звонка с сущностями другой организации.
conversations и messages
CREATE TABLE conversations (
id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    organization_id UUID NOT NULL
        REFERENCES organizations(id),

    call_id UUID NOT NULL UNIQUE
        REFERENCES calls(id),

    status VARCHAR(30) NOT NULL DEFAULT 'active',

    current_node VARCHAR(255),

    context JSONB NOT NULL DEFAULT '{}',

    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ
);


CREATE TABLE messages (
id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    conversation_id UUID NOT NULL
        REFERENCES conversations(id),

    role VARCHAR(30) NOT NULL,

    content TEXT NOT NULL,

    metadata JSONB NOT NULL DEFAULT '{}',

    sequence_number INTEGER NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (conversation_id, sequence_number)
);


Роли:
- assistant
- user
- system
- tool
  tool_executions
  CREATE TABLE tool_executions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

  organization_id UUID NOT NULL
  REFERENCES organizations(id),

  conversation_id UUID NOT NULL
  REFERENCES conversations(id),

  tool_name VARCHAR(255) NOT NULL,

  arguments JSONB NOT NULL DEFAULT '{}',

  result JSONB,

  status VARCHAR(30) NOT NULL,

  error TEXT,

  started_at TIMESTAMPTZ,
  finished_at TIMESTAMPTZ,

  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
  );


call_results
CREATE TABLE call_results (
id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    call_id UUID NOT NULL UNIQUE
        REFERENCES calls(id),

    outcome VARCHAR(100) NOT NULL,

    extracted_data JSONB NOT NULL DEFAULT '{}',

    summary TEXT,

    confidence NUMERIC(5,4),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


Например, результат автоколлектора:
{
"outcome": "payment_promise",
"extracted_data": {
"amount": 15000,
"payment_date": "2026-12-18",
"confirmed": true
}
}


Здесь важно хранить не только извлечённый результат, но и подтверждающие реплики клиента, чтобы впоследствии можно было проверить корректность интерпретации.
5.3 Несколько важных правил PostgreSQL
Первое. Почти каждая бизнес-таблица должна иметь organization_id.

Второе. Настрой Row Level Security (RLS) как дополнительный уровень защиты мультитенантных данных. Но не полагайся только на RLS: проверка принадлежности сущностей организации должна быть и в бизнес-логике.

Третье. Для JSONB используй только изменяемые настройки и динамические структуры. Телефонные номера, статусы, связи и основные атрибуты лучше хранить в обычных столбцах.

Четвёртое. Транскрипции и результаты звонков лучше индексировать отдельно от основной бизнес-информации по мере роста нагрузки.

Пятое. Записи разговоров храни в S3, а не в PostgreSQL.

Шестое. Внешние секреты и API-ключи необходимо шифровать на уровне приложения. Не хранить их открытым текстом в JSONB.
6. Dialogue Engine — самое важное ядро продукта
   Теперь переходим к архитектуре, от которой будет зависеть универсальность платформы.

Я бы сделал Dialogue Engine независимым от телефонии, LLM и конкретных сценариев.

Его задача:
1. Получить входную реплику.
2. Определить текущее состояние диалога.
3. Определить допустимые действия.
4. Обработать ответ.
5. Сформировать следующую реплику.
6. Вернуть инструкции для выполнения.
   6.1 Три режима работы
   Scripted
   Без LLM

Строгая машина состояний.

Пример: «Ваш заказ готов к выдаче. Подтверждаете получение?»

Ответы: да / нет / повторить.

Подходит для простых сценариев, где важна предсказуемость.

Hybrid
LLM + State Machine

Сценарий определяет структуру разговора, LLM понимает свободную речь.

Например, клиент говорит: «Я бы хотел получить заказ завтра, потому что сегодня меня не будет».

LLM извлекает намерение и параметры, State Machine проверяет разрешённые переходы.

AI
LLM-driven

LLM ведёт более свободный диалог, но использует строго определённые инструменты и ограничения.

Подходит для консультаций, сложных обращений и квалификации клиентов.


Я бы сделал Hybrid основным режимом продукта.
6.2 Контракт Dialogue Engine
Пример интерфейса:
type DialogueEngine interface {
Start(
ctx context.Context,
input StartInput,
) (*DialogueResponse, error)

    Process(
        ctx context.Context,
        input ProcessInput,
    ) (*DialogueResponse, error)

    Finish(
        ctx context.Context,
        input FinishInput,
    ) (*DialogueResult, error)
}


Входные данные:
type ProcessInput struct {
SessionID string

    Text string

    IsFinal bool

    Metadata map[string]any
}


Результат:
type DialogueResponse struct {
Text string

    Actions []DialogueAction

    State string

    Finished bool

    Metadata map[string]any
}


Например, Dialogue Engine может вернуть:
{
"text": "Подтверждаете заказ на завтра?",
"actions": [],
"state": "confirm_order",
"finished": false
}


Или:
{
"text": "Спасибо, ваш заказ подтверждён.",
"actions": [
{
"type": "tool",
"name": "confirm_order",
"arguments": {
"order_id": "12345"
}
}
],
"state": "finished",
"finished": true
}


Важный принцип: Dialogue Engine формирует намерение выполнить действие, но фактическое выполнение происходит через отдельный Tool Executor.

Не стоит разрешать LLM напрямую исполнять HTTP-запросы.
6.3 Как реализовать State Machine
Для первой версии я бы использовал граф состояний в JSONB.

Каждый узел имеет:
- ID.
- Тип.
- Сообщение.
- Условия перехода.
- Действия.
- Ограничения.
  Типы узлов:
  Тип	Назначение
  message	Произнести текст
  question	Задать вопрос
  condition	Проверить условие
  tool	Вызвать внешний API
  llm	Обработать свободный ответ
  transfer	Перевести на оператора
  finish	Завершить разговор
  Для каждого узла задаются разрешённые переходы.

Пример:
{
"start_node": "greeting",
"nodes": {
"greeting": {
"type": "message",
"text": "Здравствуйте, {{name}}",
"next": "question"
},
"question": {
"type": "question",
"text": "Подтверждаете заказ?",
"expected_intents": [
"yes",
"no",
"unknown"
],
"transitions": {
"yes": "confirm",
"no": "cancel",
"unknown": "clarify"
}
},
"confirm": {
"type": "tool",
"tool": "confirm_order",
"next": "finish"
},
"cancel": {
"type": "tool",
"tool": "cancel_order",
"next": "finish"
},
"clarify": {
"type": "message",
"text": "Пожалуйста, уточните ваш ответ.",
"next": "question"
},
"finish": {
"type": "finish",
"text": "Спасибо за ответ!"
}
}
}


Это уже позволит создавать достаточно гибкие сценарии.

Обязательно введи валидацию сценариев до публикации: существование узлов, корректность переходов, доступность инструментов, отсутствие бесконечных циклов без ограничений.
7. Provider Adapter — независимость от внешних сервисов
   Ещё одно фундаментальное решение.

Я бы создавал интерфейсы для каждой категории провайдеров.
7.1 Telephony
type TelephonyProvider interface {
CreateCall(
ctx context.Context,
req CreateCallRequest,
) (*CallResponse, error)

    Hangup(
        ctx context.Context,
        callID string,
    ) error

    Transfer(
        ctx context.Context,
        req TransferRequest,
    ) error
}


Но здесь есть нюанс.

У разных телефонных провайдеров могут отличаться способы передачи аудио. Один предоставляет WebSocket с аудиофреймами, другой — SIP/RTP, третий — собственный SDK.

Поэтому я бы разделил два интерфейса:
type TelephonyProvider interface {
CreateCall(ctx context.Context, req CreateCallRequest) (*CallResponse, error)
Hangup(ctx context.Context, callID string) error
}


И:
type MediaTransport interface {
ReadAudio(ctx context.Context) ([]byte, error)
WriteAudio(ctx context.Context, audio []byte) error
Close() error
}


Так можно менять способ доставки аудио, не меняя бизнес-логику звонков.
7.2 ASR
type ASRProvider interface {
StartStream(
ctx context.Context,
req ASRRequest,
) (ASRStream, error)
}

type ASRStream interface {
SendAudio(ctx context.Context, data []byte) error

    Receive() <-chan ASREvent

    Close() error
}


7.3 TTS
type TTSProvider interface {
SynthesizeStream(
ctx context.Context,
req TTSRequest,
) (TTSStream, error)
}

type TTSStream interface {
Receive() <-chan AudioChunk

    Close() error
}


7.4 LLM
type LLMProvider interface {
GenerateStream(
ctx context.Context,
req LLMRequest,
) (LLMStream, error)
}

type LLMStream interface {
Receive() <-chan LLMEvent

    Close() error
}


Для LLM желательно предусмотреть единый формат tool calling и структурированных ответов. Не все провайдеры одинаково поддерживают эти функции, поэтому часть нормализации будет находиться в адаптере.
Где должна находиться конфигурация провайдеров?
В личном кабинете компании пользователь сможет выбрать:
- Провайдера телефонии.
- Номер телефона.
- ASR.
- TTS.
- Голос.
- LLM.
- Параметры модели.
  Но не нужно позволять произвольно менять всех провайдеров на уровне каждого звонка. Лучше иметь настройки организации и возможность переопределения на уровне агента.
8. Как организовать сам процесс звонка
   Теперь рассмотрим наиболее сложную часть — от момента набора номера до завершения разговора.
   TTSTool ExecutorLLMDialogue EngineASRVoice GatewayTelephonyWorkerRabbitMQSchedulerTTSTool ExecutorLLMDialogue EngineASRVoice GatewayTelephonyWorkerRabbitMQScheduler#chatgpt-mermaid-_r_15s_{font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";font-size:16px;fill:rgb(13, 13, 13);}@keyframes edge-animation-frame{from{stroke-dashoffset:0;}}@keyframes dash{to{stroke-dashoffset:0;}}#chatgpt-mermaid-_r_15s_ .edge-animation-slow{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 50s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-_r_15s_ .edge-animation-fast{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 20s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-_r_15s_ .error-icon{fill:rgb(243, 243, 243);}#chatgpt-mermaid-_r_15s_ .error-text{fill:rgb(13, 13, 13);stroke:rgb(13, 13, 13);}#chatgpt-mermaid-_r_15s_ .edge-thickness-normal{stroke-width:1px;}#chatgpt-mermaid-_r_15s_ .edge-thickness-thick{stroke-width:3.5px;}#chatgpt-mermaid-_r_15s_ .edge-pattern-solid{stroke-dasharray:0;}#chatgpt-mermaid-_r_15s_ .edge-thickness-invisible{stroke-width:0;fill:none;}#chatgpt-mermaid-_r_15s_ .edge-pattern-dashed{stroke-dasharray:3;}#chatgpt-mermaid-_r_15s_ .edge-pattern-dotted{stroke-dasharray:2;}#chatgpt-mermaid-_r_15s_ .marker{fill:rgb(143, 143, 143);stroke:rgb(143, 143, 143);}#chatgpt-mermaid-_r_15s_ .marker.cross{stroke:rgb(143, 143, 143);}#chatgpt-mermaid-_r_15s_ svg{font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";font-size:16px;}#chatgpt-mermaid-_r_15s_ p{margin:0;}#chatgpt-mermaid-_r_15s_ .actor{stroke:rgb(83, 154, 248);fill:rgb(222, 234, 251);stroke-width:1;}#chatgpt-mermaid-_r_15s_ rect.actor.outer-path[data-look="neo"]{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-_r_15s_ rect.note[data-look="neo"]{stroke:rgb(107, 198, 127);fill:rgb(243, 243, 243);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-_r_15s_ text.actor>tspan{fill:rgb(13, 13, 13);stroke:none;}#chatgpt-mermaid-_r_15s_ .actor-line{stroke:rgb(143, 143, 143);}#chatgpt-mermaid-_r_15s_ .innerArc{stroke-width:1.5;stroke-dasharray:none;}#chatgpt-mermaid-_r_15s_ .messageLine0{stroke-width:1.5;stroke-dasharray:none;stroke:rgb(97, 97, 97);}#chatgpt-mermaid-_r_15s_ .messageLine1{stroke-width:1.5;stroke-dasharray:2,2;stroke:rgb(97, 97, 97);}#chatgpt-mermaid-_r_15s_ [id$="-arrowhead"] path{fill:rgb(97, 97, 97);stroke:rgb(97, 97, 97);}#chatgpt-mermaid-_r_15s_ .sequenceNumber{fill:rgb(252, 252, 252);}#chatgpt-mermaid-_r_15s_ [id$="-sequencenumber"]{fill:rgb(97, 97, 97);}#chatgpt-mermaid-_r_15s_ [id$="-crosshead"] path{fill:rgb(97, 97, 97);stroke:rgb(97, 97, 97);}#chatgpt-mermaid-_r_15s_ .messageText{fill:rgb(13, 13, 13);stroke:none;}#chatgpt-mermaid-_r_15s_ .labelBox{stroke:rgba(0, 0, 0, 0.1);fill:rgb(252, 252, 252);filter:none;}#chatgpt-mermaid-_r_15s_ .labelText,#chatgpt-mermaid-_r_15s_ .labelText>tspan{fill:rgb(13, 13, 13);stroke:none;}#chatgpt-mermaid-_r_15s_ .loopText,#chatgpt-mermaid-_r_15s_ .loopText>tspan{fill:rgb(13, 13, 13);stroke:none;}#chatgpt-mermaid-_r_15s_ .sectionTitle,#chatgpt-mermaid-_r_15s_ .sectionTitle>tspan{fill:rgb(13, 13, 13);stroke:none;}#chatgpt-mermaid-_r_15s_ .loopLine{stroke-width:2px;stroke-dasharray:2,2;stroke:rgba(0, 0, 0, 0.1);fill:rgba(0, 0, 0, 0.1);}#chatgpt-mermaid-_r_15s_ .note{stroke:rgb(107, 198, 127);fill:rgb(243, 243, 243);}#chatgpt-mermaid-_r_15s_ .noteText,#chatgpt-mermaid-_r_15s_ .noteText>tspan{fill:rgb(13, 13, 13);stroke:none;font-weight:normal;}#chatgpt-mermaid-_r_15s_ .activation0{fill:rgb(243, 243, 243);stroke:hsl(0, 0%, 85.2941176471%);}#chatgpt-mermaid-_r_15s_ .activation1{fill:rgb(243, 243, 243);stroke:hsl(0, 0%, 85.2941176471%);}#chatgpt-mermaid-_r_15s_ .activation2{fill:rgb(243, 243, 243);stroke:hsl(0, 0%, 85.2941176471%);}#chatgpt-mermaid-_r_15s_ .actorPopupMenu{position:absolute;}#chatgpt-mermaid-_r_15s_ .actorPopupMenuPanel{position:absolute;fill:rgb(222, 234, 251);box-shadow:0px 8px 16px 0px rgba(0,0,0,0.2);filter:drop-shadow(3px 5px 2px rgb(0 0 0 / 0.4));}#chatgpt-mermaid-_r_15s_ .actor-man circle,#chatgpt-mermaid-_r_15s_ line{fill:rgb(222, 234, 251);stroke-width:2px;}#chatgpt-mermaid-_r_15s_ g rect.rect{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));stroke:rgb(83, 154, 248);}#chatgpt-mermaid-_r_15s_ .node .neo-node{stroke:rgb(83, 154, 248);}#chatgpt-mermaid-_r_15s_ [data-look="neo"].node rect,#chatgpt-mermaid-_r_15s_ [data-look="neo"].cluster rect,#chatgpt-mermaid-_r_15s_ [data-look="neo"].node polygon{stroke:url(#chatgpt-mermaid-_r_15s_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-_r_15s_ [data-look="neo"].swimlane.cluster rect{filter:none;}#chatgpt-mermaid-_r_15s_ [data-look="neo"].node path{stroke:url(#chatgpt-mermaid-_r_15s_-gradient);stroke-width:1px;}#chatgpt-mermaid-_r_15s_ [data-look="neo"].node .outer-path{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-_r_15s_ [data-look="neo"].node .neo-line path{stroke:rgb(83, 154, 248);filter:none;}#chatgpt-mermaid-_r_15s_ [data-look="neo"].node circle{stroke:url(#chatgpt-mermaid-_r_15s_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-_r_15s_ [data-look="neo"].node circle .state-start{fill:#000000;}#chatgpt-mermaid-_r_15s_ [data-look="neo"].icon-shape .icon{fill:url(#chatgpt-mermaid-_r_15s_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-_r_15s_ [data-look="neo"].icon-shape .icon-neo path{stroke:url(#chatgpt-mermaid-_r_15s_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-_r_15s_ :root{--mermaid-font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";}call.requestedПолучить заданиеCreateCall()Call Connected + AudioAudio StreamRecognized TextProcess(text)Generate / UnderstandResponse + Tool CallExecute ToolTool ResultDialogue ResponseSynthesizeStream()Audio ChunksAudio OutputCall Endedcall.finishedProcess ResultSave Result + Billing





Это концептуальная схема. В реальной реализации ASR, Dialogue Engine и TTS должны работать асинхронно, а не блокировать один поток обработки на каждом этапе.
8.1 Жизненный цикл звонка
Я бы завёл конечный набор статусов:
created
|
queued
|
initiating
|
ringing
|
answered
|
in_progress
|
completed


Возможные альтернативные состояния:
failed
busy
no_answer
cancelled
rejected
transferred


У звонка также должен быть отдельный технический статус обработки, чтобы не смешивать состояние телефонного соединения и состояние бизнес-диалога.

Например, звонок может быть завершён, но транскрипция и аналитика ещё обрабатываются.
8.2 Что делать с аудиопотоком
Для каждого звонка создаётся CallSession.

В памяти Voice Gateway хранится:
type CallSession struct {
ID string

    CallID string

    OrganizationID string

    AgentID string

    ScenarioID string

    Context context.Context

    Cancel context.CancelFunc

    State SessionState
}


Далее запускаются независимые компоненты обработки:
Incoming Audio
|
v
Audio Buffer
|
v
VAD
|
v
ASR Stream
|
v
Dialogue Engine
|
v
LLM Stream
|
v
TTS Stream
|
v
Outgoing Audio


Нужно учитывать:
- Клиент может перебить робота.
- ASR может выдавать промежуточные результаты.
- LLM может генерировать ответ частями.
- TTS может синтезировать речь частями.
- Звонок может оборваться в любой момент.
- Один из провайдеров может перестать отвечать.
  Поэтому для каждой сессии нужно управлять контекстами, отменой операций, таймаутами и закрытием всех потоков.

Особенно важно реализовать barge-in. Когда человек начинает говорить, текущая генерация речи робота должна прекращаться, а очередь ещё не воспроизведённых аудиоданных — очищаться.

Для естественного разговора это критично.
9. Телефония: как поддержать провайдеров и собственную инфраструктуру
   Ты выбрал оба варианта, и я считаю это разумным долгосрочным решением.

Но не нужно реализовывать оба одновременно.

Я бы разделил телефонию на два направления.
Вариант A. Внешние провайдеры
Первый этап
twilio.com


Твоя платформа использует готовую инфраструктуру:
- Подключение телефонного номера.
- Исходящий звонок через API.
- Входящий звонок через webhook.
- Передача аудио через WebSocket или поддерживаемый провайдером механизм.
  Преимущества:
- Не нужно самостоятельно решать вопросы маршрутизации и операторских подключений.
- Быстрее выход на рынок.
- Меньше эксплуатационных задач.
  Недостатки:
- Зависимость от провайдера.
- Стоимость минут.
- Ограничения по функциям и потоковому аудио.

  Вариант B. Собственная телефония
  Второй этап
  habr.com


Используешь:
- SIP-транки операторов.
- Asterisk или FreeSWITCH.
- Собственный Media Gateway.
- Управление звонками через ESL/ARI или соответствующие механизмы выбранной PBX.
  Преимущества:
- Больше контроля над аудиопотоками.
- Возможность выбирать операторов.
- Гибкая маршрутизация.
- Независимость от конкретной облачной платформы.
  Недостатки:
- Сложнее эксплуатация.
- Необходимо контролировать SIP/RTP, NAT, кодеки, отказоустойчивость.
- Потребуются дополнительные знания телефонии.

Моя рекомендация: в MVP интегрировать одного облачного провайдера, который предоставляет полноценный двусторонний аудиостриминг, и параллельно проектировать абстракцию для SIP.

Не выбирай провайдера только по наличию API для создания звонка. Критически важны двусторонний поток аудио, поддерживаемые кодеки, управление прерыванием речи, DTMF, перевод на оператора и доступность нужных функций для российских номеров.

Для собственной телефонии я бы сначала изучил FreeSWITCH с External Media / ESL либо Asterisk с ARI. Выбирать между ними стоит после проверки реального аудиопотока на прототипе.
10. RabbitMQ: какие события использовать
    Я бы с самого начала построил событийную модель, но не превращал всё взаимодействие в асинхронное.

Есть операции, которые должны выполняться непосредственно во время разговора:
- Передача аудио.
- Распознавание речи.
- Получение ответа Dialogue Engine.
- Генерация речи.
- Вызов синхронного API клиента, если агент ожидает результат.
  А есть операции, которые вполне можно выполнять через RabbitMQ:
- Запуск кампании.
- Создание заданий звонков.
- Изменение статуса кампании.
- Сохранение результатов.
- Формирование отчётов.
- Расчёт стоимости.
- Отправка вебхуков.
  Рекомендуемые события
  Событие	Кто публикует	Кто обрабатывает
  campaign.created	API	Scheduler
  campaign.started	API	Scheduler
  call.requested	Scheduler	Worker
  call.initiated	Worker	Result Processor
  call.answered	Telephony Adapter	Voice Gateway
  call.finished	Voice Gateway	Worker
  conversation.finished	Dialogue Engine	Result Processor
  call.result.ready	Result Processor	Webhook Worker
  billing.usage.created	Result Processor	Billing
  Я бы использовал единый формат событий:
  type Event struct {
  ID             string
  Type           string
  OrganizationID string
  AggregateID    string

  OccurredAt time.Time

  Version int

  Payload json.RawMessage
  }


Обязательно добавь:
- event_id для дедупликации.
- correlation_id для отслеживания всей цепочки звонка.
- causation_id для связи событий.
- organization_id для изоляции клиентов.
  Важный момент — Outbox Pattern
  Предположим, API создал кампанию и сохранил её в PostgreSQL, но RabbitMQ оказался недоступен.

Если сначала сохранить кампанию, а потом отдельно опубликовать событие, можно получить ситуацию, когда кампания существует, но Scheduler о ней ничего не знает.

Я бы использовал Transactional Outbox.

В одной транзакции:
BEGIN;

INSERT INTO campaigns (...);

INSERT INTO outbox_events (
event_type,
aggregate_id,
payload
) VALUES (
'campaign.created',
'...',
'{}'
);

COMMIT;


Отдельный publisher читает outbox_events и публикует сообщения в RabbitMQ.

Это надёжнее, чем пытаться синхронизировать две независимые операции.

Также нужно учитывать, что RabbitMQ обеспечивает доставку сообщений, но не гарантирует, что бизнес-операция не будет выполнена повторно. Поэтому обработчики должны быть идемпотентными.
11. Интеграции с API заказчика
    Это одна из ключевых функций платформы.

Предположим, клиент хочет подключить собственную CRM или интернет-магазин.

Я бы реализовал универсальный Integration Manager.

В личном кабинете пользователь сможет:
1. Создать интеграцию.
2. Указать URL API.
3. Выбрать HTTP-метод.
4. Настроить авторизацию.
5. Описать входные параметры.
6. Описать формат ответа.
7. Проверить соединение.
8. Зарегистрировать инструменты для AI-агента.
   Пример инструмента:
   {
   "name": "get_order_status",
   "description": "Получить статус заказа клиента",
   "method": "GET",
   "url": "https://shop.example.ru/api/orders/{order_id}",
   "auth": {
   "type": "bearer",
   "credential_id": "secret_123"
   },
   "parameters": {
   "order_id": {
   "type": "string",
   "required": true
   }
   },
   "response_mapping": {
   "status": "$.order.status",
   "delivery_date": "$.order.delivery_date"
   }
   }


В дальнейшем можно добавить готовые коннекторы:
- Bitrix24.
- amoCRM.
- 1С.
- МойСклад.
- Другие популярные CRM и ERP.
  Важная безопасность
  Универсальный HTTP Tool Executor создаёт риск SSRF и утечки секретов.

Поэтому:
- Запрещай обращения к localhost и внутренним IP.
- Используй allowlist доменов или контролируемые правила разрешения адресов.
- Проверяй DNS и IP при соединении, защищаясь от DNS rebinding.
- Ограничивай HTTP-методы, таймауты и размер ответов.
- Не передавай API-ключи в LLM.
- Не разрешай модели самостоятельно формировать произвольные URL.
- Валидируй все аргументы инструментов.
  Я бы даже разделил инструменты на два типа:

Native Tools — заранее написанные интеграции на Go.

HTTP Tools — универсальные HTTP-запросы, настраиваемые клиентом.

Это позволит начать с простого, а затем развивать экосистему интеграций.
12. Как обеспечить надёжность и безопасность SaaS
    Есть несколько вещей, которые лучше не откладывать до появления первых крупных клиентов.
    Мультитенантность
    Каждый запрос должен иметь контекст организации.

Например:
type TenantContext struct {
OrganizationID uuid.UUID
UserID         uuid.UUID
Role           string
}


Не принимай organization_id как доверенное значение от пользователя без проверки его членства в организации.

Все операции с данными должны выполняться с учётом текущего tenant context.
Защита звонков
Нужны:
- Ограничения количества одновременных звонков.
- Ограничения количества звонков в сутки.
- Проверка разрешённости контакта для обзвона.
- Защита от повторного запуска одной кампании.
- Идемпотентность создания звонков.
- Ограничение расходов организации.
  Защита от непредсказуемого поведения LLM
  Я бы ввёл три уровня контроля:
1. LLM может только предлагать действие.
2. Dialogue Engine проверяет, разрешено ли оно в текущем состоянии.
3. Tool Executor проверяет параметры и права доступа перед выполнением.
   Например, LLM не должна иметь возможности самостоятельно изменить сумму задолженности, отменить заказ без подтверждения или выполнить не предусмотренный сценарием запрос.

Для финансовых и юридически значимых действий потребуется дополнительная валидация и аудит.
Логи и мониторинг
Минимальный набор метрик:
Метрика	Зачем нужна
Active Calls	Количество активных звонков
Call Success Rate	Успешность соединения
ASR Latency	Задержка распознавания
LLM First Token Latency	Время до первого токена
TTS First Audio Latency	Время до первого аудиофрагмента
Dialogue Latency	Задержка ответа
Call Duration	Продолжительность разговоров
Cost Per Call	Стоимость одного звонка
Barge-in Count	Количество перебиваний
Provider Errors	Ошибки внешних систем
Я бы обязательно добавил сквозной call_id во все логи и трейсы.

Это позволит открыть конкретный звонок и увидеть, сколько времени потратили ASR, LLM, TTS и внешние API.
13. Какой MVP я предлагаю сделать
    Теперь самое важное — ограничить первую версию.

Я бы не пытался реализовать всю описанную платформу сразу.

Первая версия должна позволять человеку без навыков программирования создать простого голосового агента и запустить его на реальных звонках.
MVP 1.0
Функциональность MVP
Функция	В MVP
Регистрация пользователей
Организации
Создание голосового агента
Настройка голоса
Настройка системного промпта
Scripted / Hybrid
AI-режим	Позже
Визуальный конструктор сценариев	Позже, сначала JSON-редактор
Входящие звонки
Исходящие звонки
Массовые кампании
Один телефонный провайдер
Собственная SIP-телефония	Позже
Один ASR и один TTS
Два LLM-провайдера	Позже
HTTP Tools
История разговоров
Транскрипции
Результаты звонков
Биллинг	Упрощённый учёт расходов
Сложная аналитика	Позже
Для проверки MVP я бы взял два сценария:

Сценарий №1. Подтверждение заказа
- Агент получает данные заказа.
- Звонит клиенту.
- Спрашивает, подтверждает ли он заказ.
- Обрабатывает положительный или отрицательный ответ.
- Через Tool вызывает API магазина.
- Сохраняет результат.
  Сценарий №2. Входящая линия поддержки
- Клиент звонит по номеру.
- Агент определяет намерение.
- Через API получает информацию.
- Отвечает на вопрос.
- При необходимости переводит на оператора.
  Эти два сценария проверят и исходящие, и входящие звонки, а также основные архитектурные компоненты.
14. План разработки по этапам
    Я бы ориентировался на самостоятельную разработку, без попытки сделать полноценную платформу за несколько недель.

Примерная оценка сроков при работе одного разработчика. Она зависит от опыта с телефонией и доступности качественных API.
1. Недели 1–2. Фундамент проекта
    - Создание Monorepo.
    - Docker Compose.
    - PostgreSQL.
    - RabbitMQ.
    - Redis.
    - Миграции.
    - Конфигурация.
    - Логирование.
    - Auth и Organizations.
      Результат: основа платформы
2. Недели 3–4. Agent и Scenario
    - CRUD агентов.
    - CRUD сценариев.
    - JSON-описание сценария.
    - State Machine.
    - Система переменных.
    - Простая валидация сценариев.
      Результат: агент может пройти сценарий без телефонии
3. Недели 5–7. Voice Engine
    - Выбор телефонного провайдера.
    - Исходящий звонок.
    - Входящий звонок.
    - Audio Streaming.
    - ASR.
    - TTS.
    - Dialogue Engine.
    - Обработка завершения звонка.
      Результат: полноценный голосовой диалог
4. Недели 8–9. LLM и Tools
    - LLM Adapter.
    - Streaming generation.
    - Function calling.
    - Tool Executor.
    - HTTP-интеграции.
    - Ограничение доступных действий.
      Результат: AI-агент работает с внешними системами
5. Недели 10–11. Кампании
    - Создание кампаний.
    - Импорт контактов из CSV.
    - Scheduler.
    - RabbitMQ workers.
    - Лимиты звонков.
    - Повторные попытки.
    - Результаты звонков.
      Результат: массовый автоматический обзвон
6. Недели 12–13. SaaS-интерфейс
    - Личный кабинет.
    - Настройка агентов.
    - Настройка провайдеров.
    - Управление кампаниями.
    - История звонков.
    - Транскрипции.
    - Статистика.
      Результат: MVP для первых клиентов
7. Недели 14–16. Стабилизация
    - Тестирование нагрузки.
    - Barge-in.
    - Обработка сбоев.
    - Мониторинг.
    - Учёт расходов.
    - Проверка безопасности.
    - Тестирование на реальных сценариях.
      Результат: пилотная коммерческая версия

Это ориентир примерно на 3–4 месяца при полной занятости. Если разработка будет в свободное время, сроки увеличатся.
15. Несколько решений, которые я бы принял до начала разработки
    Есть несколько моментов, которые я считаю принципиальными.
1. Не делай собственный ASR и TTS
   Используй готовые сервисы. Собственная разработка этих компонентов не даст конкурентного преимущества на начальном этапе.

Твоя задача — создать качественную инфраструктуру вокруг них.
2. Не начинай с визуального конструктора
   Сначала реализуй JSON-описание сценариев и API управления ими.

Когда станет понятно, какие типы узлов реально нужны пользователям, можно сделать визуальный редактор на React Flow.




11






Так ты не потратишь время на красивый редактор, который не соответствует реальному движку.
3. Не используй RabbitMQ для передачи аудио
   Аудио должно передаваться напрямую между Media Gateway и компонентами обработки.

RabbitMQ оставь для событий, заданий и фоновых процессов.
4. Не храни состояние диалога только в Redis
   Для активной сессии используй оперативное состояние Voice Gateway, для восстановления и аудита — PostgreSQL. Redis можно применять для координации, блокировок и временных данных.
5. Не делай полноценную собственную телефонию в первой версии
   Сначала проверь весь цикл звонка через готового провайдера. Собственную SIP-инфраструктуру добавляй после того, как появятся первые клиенты и станет понятно, какие ограничения провайдера действительно мешают.
6. Заложи юридические ограничения в продукт
   Для российского рынка нужно предусмотреть получение и хранение согласий на массовые вызовы, обработку отказов, ограничения по времени и частоте звонков, защиту персональных данных и правила записи разговоров. Для отдельных отраслей, особенно взыскания задолженности, понадобятся специальные правила. Не рассматривай юридическую проверку как задачу перед запуском — она должна влиять на модель данных и бизнес-логику с самого начала.
16. Что бы я сделал в первую очередь — конкретные технические задачи
    Я бы не начинал с реализации всех Go-модулей одновременно.

Первое, что нужно доказать, — что выбранные компоненты способны обеспечить нормальный разговор.

Мой приоритет:
Приоритет разработки
1. Проверить телефонию

   Сделать исходящий звонок и получить двусторонний аудиопоток.
2. Проверить ASR + TTS

   Произнести фразу, распознать её и ответить голосом.
3. Проверить задержки

   Измерить время от окончания реплики пользователя до начала воспроизведения ответа.
4. Реализовать Dialogue Engine

   Сначала простой сценарий без LLM, затем Hybrid.
5. Добавить Tools

   Подключить тестовый API заказа и научить агента выполнять действие.
6. Оборачивать всё в SaaS

   Только после проверки голосового контура создавать полноценный личный кабинет и кампании.

Мой рекомендуемый первоначальный стек
Область	Выбор
Backend	Go
Архитектура	Modular Monolith
Репозитории	Monorepo
HTTP	Chi
SQL	PostgreSQL
Работа с БД	pgx + sqlc
Миграции	golang-migrate
Очереди	RabbitMQ
Кэш	Redis
Frontend	React + TypeScript
UI	Tailwind CSS
Сценарии	JSONB + собственная State Machine
Телефония	Один внешний провайдер
Аудио	Streaming
Хранилище	S3
Контейнеризация	Docker Compose
PHP я бы в этом проекте вообще не использовал: при самостоятельной разработке на Go дополнительный backend на PHP увеличит количество технологий, которые придётся поддерживать. Go вполне достаточно для API, фоновых процессов и голосового движка.
17. Давай определим следующий практический шаг
    Я предлагаю не пытаться сразу написать весь проект, а последовательно спроектировать его как настоящий продукт.

Следующим этапом я бы сделал техническое проектирование репозитория и Go-модулей до уровня готового каркаса проекта.

В частности:
1. Создать окончательную структуру Monorepo.
2. Определить границы Go-пакетов и ответственность каждого.
3. Спроектировать интерфейсы Telephony, ASR, TTS, LLM.
4. Определить контракты RabbitMQ.
5. Подготовить начальные SQL-миграции PostgreSQL.
6. Создать Docker Compose с PostgreSQL, RabbitMQ, Redis и S3.
7. Подготовить Makefile и конфигурацию приложений.
8. Определить последовательность реализации MVP.
   Мой совет: первым самостоятельным техническим результатом должен стать не личный кабинет и не конструктор сценариев, а работающий прототип одного звонка: человек отвечает, робот распознаёт речь, понимает ответ и произносит следующую реплику.

Когда этот контур заработает стабильно, всё остальное будет уже развитием платформы, а не исследованием неизвестной технологии.