# Platform

[Контракт VoiceService](../../proto/platform/v1/voice.proto) доступен только по gRPC. Текстовый симулятор и изолированный SIP-стенд с фиксированным UUID работают отдельно.

## Подготовка

На новой базе PostgreSQL 16 или новее выполните миграции по порядку из корня проекта до включения голосовых RPC. В `MIGRATION_DATABASE_URL` укажите подключение владельца таблиц. Для 005 нужны права создания роли или заранее созданная администратором роль `voice_app` с правом входа без привилегий и членства в других ролях. Роль общая для кластера.

```sh
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/001_voice.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/002_voice_scenarios.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/003_voice_outcomes.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/004_identity.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/005_isolation.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/006_mail.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/007_registration.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/008_sessions.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/009_passwords.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/010_organizations.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/011_invitations.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/012_ownership.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/013_audit.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/014_restorable_organizations.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/015_agents.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/016_agent_speech.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/017_agent_behavior.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/018_voice_preview.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/019_scenarios.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/020_scenario_variables.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/021_call_results.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/022_scenario_source.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/023_agent_versions.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/024_scenario_versions.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/025_archive.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/026_scenario_links.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/027_simulations.sql
psql "$MIGRATION_DATABASE_URL" -c '\password voice_app'
```

[Первая миграция](../../migrations/001_voice.sql) создаёт таблицы `voice_calls` и `voice_turns`. [Вторая](../../migrations/002_voice_scenarios.sql) добавляет неизменяемые версии сценариев и параметры звонка. [Третья](../../migrations/003_voice_outcomes.sql) добавляет исход диалога и конечный узел. [Четвёртая](../../migrations/004_identity.sql) создаёт пользователей, организации и членства и переводит ключи организаций на UUID. На пустой базе она не создаёт учётных записей. [Пятая](../../migrations/005_isolation.sql) включает RLS и выдаёт права роли приложения. При первом создании роли администратор задаёт пароль через `\password`. Для существующей роли согласуйте смену пароля со всеми её потребителями.

### Подключение приложения

В `DATABASE_URL` процесса Platform укажите подключение от `voice_app` с отдельным паролем. При запуске Platform проверяет роль и действие RLS на всех шести таблицах. Platform не меняет схему при старте.

На пустом томе оба Compose-стенда выполняют [инициализацию](init-local.sql) от имени владельца БД. В корневом Compose пароль приложения задаёт `VOICE_APP_PASSWORD`, а пароль владельца — `POSTGRES_PASSWORD`. Используйте для пароля приложения символы, безопасные в URL, например hex. Параметр `DATABASE_URL` переопределяет автоматически собранный адрес. Удалите старое значение с владельцем БД из локального `.env`. Для существующего тома миграции и смену пароля выполняйте вручную.

После авторизации вызова VoiceService [dbscope.Organization](internal/dbscope/scope.go) задаёт `app.organization_id` до конца транзакции. Фоновая операция передаёт UUID из доверенного задания и выполняет все запросы через полученную транзакцию. Без контекста строки скрыты.

До выбора организации [операция Self](internal/identity/application/self.go) принимает проверенный UUID пользователя. [Репозиторий профилей](internal/identity/repository/postgres/profile.go) задаёт `app.user_id` в транзакции чтения и возвращает профиль со списком членств. У пользователя без организаций список пуст. Если пользователя нет, операция возвращает `ErrProfileNotFound`. Хеш пароля роли недоступен. Эти параметры устанавливает сама Platform, поэтому доступ к её подключению допускается только для доверенного кода.

### Обновление действующего стенда

Для [локального стенда Compose](../../README.md#2-запустите-сервисы) используйте `mise run migrate 021`, если последней применили 020. Замените `021` номером первой недостающей миграции. Команда выполняет все файлы с указанного номера в контейнере `postgres` от имени `POSTGRES_USER`. Для внешней базы используйте команды `psql` с `MIGRATION_DATABASE_URL` из раздела [«Подготовка»](#подготовка).

1. Если установлена 002, примените 003 перед 004. Если установлена 001, последовательно примените 002 и 003. Перед миграцией 002 проверьте `SELECT DISTINCT scenario_version FROM voice_calls;`. Миграция 002 рассчитана на имеющиеся звонки с `order-v1`. При других версиях сначала подготовьте соответствующие графы для переноса в той же транзакции до добавления внешнего ключа. Запланируйте окно для блокировки таблицы при изменении схемы.
2. Перед 004 остановите выдачу допусков, дождитесь завершения звонков и остановите dialer и Platform. Сделайте резервную копию. Миграция блокирует и переписывает три голосовые таблицы. Предусмотрите время и свободное место для их копий и индексов.
3. Получите исходные ключи и сохраните число строк для сверки. Включите организации, у которых пока есть только версии сценариев.

```sql
SELECT organization_id FROM voice_calls UNION SELECT organization_id FROM voice_scenario_versions;
SELECT (SELECT count(*) FROM voice_calls) AS calls,
       (SELECT count(*) FROM voice_turns) AS turns,
       (SELECT count(*) FROM voice_scenario_versions) AS versions;
```

4. Подготовьте вне репозитория защищённый CSV без заголовка. Каждая строка содержит старый ключ, новый уникальный UUID (можно получить через `SELECT gen_random_uuid();`), email и имя назначенного владельца. Сохраните соответствие для настройки сервисов. Для общего владельца повторяйте один email и имя. Регистр email не учитывается. Старый ключ станет начальным названием организации, поэтому он не должен быть пустым или состоять из пробелов. Поле `voice_calls.owner_id` принадлежит соединению и остаётся без изменений.
5. Примените 004 в том же соединении, в котором загрузили CSV. Подставьте путь к своему файлу.

```sh
psql "$MIGRATION_DATABASE_URL" -X -v ON_ERROR_STOP=1 <<'SQL'
CREATE TEMP TABLE identity_owners (legacy_id text, organization_id uuid, owner_email text, owner_name text);
\copy identity_owners FROM '/secure/owners.csv' WITH (FORMAT csv)
\i migrations/004_identity.sql
SQL
```

При пропущенном, повторном или лишнем ключе миграция откатится. Исправьте файл и повторите шаг 5. У перенесённых пользователей нет пароля и подтверждения email. Вход потребует отдельной настройки учётных записей. Владелец определяется членством. Создавайте организацию и членство `owner` в одной транзакции. При передаче сначала снимите роль с прежнего владельца, затем назначьте нового до фиксации.

6. Повторите подсчёт строк и сверьте результат следующего запроса с CSV. На каждую исходную организацию должна приходиться одна строка.

```sql
SELECT o.name, o.id, u.email, u.name
FROM organizations o JOIN memberships m ON m.organization_id = o.id
JOIN users u ON u.id = m.user_id WHERE m.role = 'owner' ORDER BY o.name;
```

7. На базе после 004 остановите Platform, примените 005–027 и настройте подключение приложения по разделу выше. Для существующего тома без таблиц выполните весь блок подготовки. Проверьте через `psql "$DATABASE_URL"` на хосте с доступом к БД, что `SELECT current_user, row_security_active('voice_calls'), count(*) FROM voice_calls;` возвращает `voice_app`, `t` и ноль.
8. Обновите инициатора звонков, Platform и dialer. Укажите соответствующий UUID в обоих процессах, запустите Platform, затем dialer и возобновите выдачу допусков. При необходимости возврата к текстовым ключам восстановите резервную копию и прежнюю конфигурацию до возобновления записи.

## Вход и пользовательские сессии

Задайте одинаковый `WEB_ORIGIN` для Platform и API Gateway. Кабинет обращается к API через тот же origin. Для всех изменяющих запросов, включая регистрацию и вход, Gateway требует один заголовок `Origin`, совпадающий с `WEB_ORIGIN`. При ручной проверке локального стенда укажите `-H 'Origin: http://localhost:5173'` в curl. Без заголовка или при несовпадении шлюз отвечает 403.

| Метод и путь относительно `/api/v1/identity/` | Действие |
| --- | --- |
| `POST login` | Принимает `email` и `password`. После подтверждения email устанавливает cookie `__Host-session` с атрибутами `Path=/`, `HttpOnly`, `Secure` и `SameSite=Lax` |
| `GET profile` | Возвращает имя и email |
| `PATCH profile` | Изменяет только `name` |
| `GET sessions` | Возвращает активные устройства, браузеры, время активности и признак текущей сессии |
| `DELETE sessions/{id}` | Отзывает свою сессию по ID из списка. Для чужого ID возвращает 404 |
| `POST logout` и `POST logout-all` | Завершает текущую сессию или все сессии пользователя |

Вне localhost используйте HTTPS. Platform хранит SHA-256 от случайного секрета cookie. Список устройств содержит отдельный UUID. При завершении текущей сессии Gateway удаляет cookie. После 24 часов бездействия, 30 суток с момента входа или отзыва следующий защищённый запрос получает 401.

По умолчанию после 10 неудачных входов на одну учётную запись за 15 минут следующие попытки получают 429, пока самая ранняя ошибка не выйдет из скользящего окна. В Platform это настраивают `LOGIN_FAILURE_LIMIT` и `LOGIN_FAILURE_WINDOW`.

## Восстановление и смена пароля

Все три операции принимают JSON через POST на том же origin. Передавайте пароли и токен только в теле запроса. Новый пароль проходит ту же проверку, что и при регистрации.

| Путь относительно `/api/v1/identity/` | Поля | Результат |
| --- | --- | --- |
| `request-password-reset` | `email` | Для известного и неизвестного адреса ответ одинаковый, `200 {}`. Только пользователь с паролем получает письмо |
| `reset-password` | `token`, `newPassword` | Меняет пароль и завершает все сессии. Для входа нужен отдельный запрос `login`. Недействительная ссылка даёт 400 |
| `change-password` | `currentPassword`, `newPassword` | Требует действующую сессию и текущий пароль. Сохраняет сессии и отменяет ссылку восстановления |

Ссылка `WEB_ORIGIN/reset-password#token=…` действует однократно в течение 30 минут. Новый принятый запрос отменяет предыдущую ссылку. Для каждого адреса без учёта регистра действует скользящий лимит `PASSWORD_RESET_HOURLY_LIMIT` (по умолчанию 5 за час) и интервал `MAIL_RESEND_INTERVAL` (по умолчанию минута). Оба ограничения возвращают 429 и сохраняют последнюю принятую ссылку.

## Регистрация

[IdentityService](../../proto/platform/v1/identity.proto) принимает POST с JSON через API Gateway. Успешный ответ — `200 {}`. Регистрация не создаёт организацию или сессию. До подтверждения адреса профиль новой учётной записи закрыт.

| Путь | Поля | Результат |
| --- | --- | --- |
| `/api/v1/identity/register` | `name`, `email`, `password` | Новая учётная запись и письмо в одной транзакции. При совпадении email без учёта регистра ответ тот же, данные не меняются |
| `/api/v1/identity/resend-verification` | `email` | Для неподтверждённой записи с паролем заменяет ссылку. Интервал задаёт `MAIL_RESEND_INTERVAL` |
| `/api/v1/identity/verify-email` | `token` | Однократное подтверждение в течение 24 часов. Просроченная или использованная ссылка даёт 400 |

Ссылка в письме имеет вид `WEB_ORIGIN/verify-email#token=…`. По умолчанию `WEB_ORIGIN=http://localhost:5173`. Экран подтверждения удаляет фрагмент из адресной строки и передаёт токен в теле POST после нажатия кнопки. Не записывайте содержимое запросов в журнал.

`REGISTRATION_HOURLY_LIMIT` задаёт число попыток с IP за скользящий час, по умолчанию 10. Превышение этого лимита или интервала повторного письма даёт 429. Platform использует IP непосредственного соединения с Gateway, который grpc-gateway добавляет последним в `X-Forwarded-For`. За обратным прокси клиенты разделяют лимит его адреса. Оставляйте gRPC Platform доступным только внутри доверенной сети.

Пароль содержит 15–128 символов Unicode и хешируется целиком с помощью Argon2id. Проверка работает локально. Помимо распространённых шаблонов, [встроенный список](internal/identity/domain/compromised.sha256) содержит 41 SHA-256 для строк допустимой длины из `@zxcvbn-ts/language-common` 4.2.0 в нижнем регистре ([источник](internal/identity/domain/NOTICE.md)). Для расширения списка задайте процессу Platform `PASSWORD_BLOCKLIST_FILE` с путём к файлу, содержащему по одному SHA-256 в hex на строку. Файл читается при запуске. В Compose подключите его через том и передайте путь внутри контейнера.

Для проверки [регистрации](internal/identity/postgres_test.go), [сессий](internal/identity/sessions_test.go), [восстановления пароля](internal/identity/passwords_test.go), [организаций](internal/identity/organizations_test.go), [приглашений](internal/identity/invitations_test.go), [владения](internal/identity/ownership_test.go) и [аудита и удаления учётной записи](internal/identity/audit_test.go) с PostgreSQL используйте одноразовую БД после миграций 001–027 с локальной аутентификацией trust через закрытый Unix-сокет. В `IDENTITY_TEST_DATABASE_URL` укажите подключение владельца. Тест открывает второе подключение под ролью `voice_app`. [Скрипт замеров](testdata/baseline.sh) создаёт такой стенд автоматически.

## Организации

Для всех операций нужна пользовательская сессия. Для POST и PATCH передавайте также Origin кабинета.

| Метод и путь | Результат |
| --- | --- |
| `POST /api/v1/organizations` | Создаёт организацию с названием `name`. Часовой пояс `timezone` по умолчанию равен `Europe/Moscow`. Создатель становится владельцем. |
| `GET /api/v1/organizations` | Возвращает действующие организации и роли пользователя. Владелец также видит организации в состоянии `pending_deletion`. |
| `GET /api/v1/organizations/{organizationId}` | Возвращает настройки и роль участника в выбранной организации. |
| `PATCH /api/v1/organizations/{organizationId}` | Владелец или администратор меняет `name`, `timezone` или оба поля. Укажите часовой пояс из базы IANA. |

Platform определяет участника по сессии при каждом запросе. Отсутствие действующей сессии даёт 401, недостаточные права участника дают 403, отсутствие организации или членства даёт 404. События создания, назначения владельца и изменения настроек записываются в `organization_events` в транзакции операции.

### Журнал аудита и удаление учётной записи

`GET /api/v1/organizations/{organizationId}/audit` доступен владельцу и администраторам действующей организации. События идут от новых к старым, при совпадении времени — по UUID. Параметр `pageSize` задаёт размер страницы от 1 до 100, по умолчанию 50. Для продолжения передайте `nextPageToken` из ответа в параметре `pageToken`. Пустой токен в ответе означает конец журнала. У системных событий и действий удалённых пользователей поле `actorId` пустое.

`POST /api/v1/identity/delete-account` требует Origin кабинета и текущий `password` в теле JSON. Пока пользователь владеет хотя бы одной организацией, запрос вернёт 400. Для прекращения владения нужна принятая передача или постановка организации в очередь на очистку. Успешный запрос завершает все сессии и членства, включая членства в организациях, ожидающих удаления. Регистрация с тем же адресом создаёт новую учётную запись.

### Приглашения и сотрудники

Для запросов POST, PATCH и DELETE передавайте Origin кабинета. В таблице пути указаны относительно `/api/v1/organizations/{organizationId}`.

| Метод и путь | Действие |
| --- | --- |
| `GET /members` | Получить список сотрудников с именами, адресами и ролями. |
| `GET /invitations` | Получить действующие приглашения организации. |
| `POST /invitations` | Пригласить по полям `email` и `role`. Повторное приглашение участника или адреса с действующим приглашением возвращает 409. |
| `POST /invitations/{invitationId}/resend` | Заменить приглашение и отправить новую ссылку от имени текущего участника. |
| `DELETE /invitations/{invitationId}` | Отозвать приглашение. |
| `POST /invitations/accept` | Принять приглашение, передав одно поле в JSON — `token` из письма или `invitationId` из входящих. |
| `PATCH /members/{userId}` | Изменить `role` участника. |
| `DELETE /members/{userId}` | Исключить участника. |
| `POST /leave` | Выйти из организации. Владелец сначала передаёт владение. |

Владелец и администратор видят оба списка и управляют ролями `operator` и `viewer`. Управлять ролью `admin` может только владелец. При утрате полномочий отправителя Platform аннулирует соответствующие открытые приглашения и записывает события в `organization_events`.

Входящие доступны через `GET /api/v1/identity/invitations` до выбора организации. Ссылка `WEB_ORIGIN/invitations/accept#organization_id=…&token=…` действует 7 дней. Для принятия войдите с подтверждённым адресом приглашения. Открытие ссылки само по себе не создаёт членство.

Лимит `INVITATION_DAILY_LIMIT` по умолчанию равен 50 отправкам на организацию за последние 24 часа, включая повторные. Для одного адреса действует также `MAIL_RESEND_INTERVAL`. При ответе 429 прежнее приглашение остаётся в силе.

### Владение и удаление организации

Пути указаны относительно `/api/v1/organizations/{organizationId}`. Для POST передавайте Origin кабинета.

| Метод и путь | Действие |
| --- | --- |
| `POST /ownership-transfers` | Владелец передаёт `recipientId` действующего администратора и свой `password`. Новое предложение заменяет предыдущее. |
| `GET /ownership-transfers/current` | Владелец и выбранный администратор видят предложение с полями `id`, `recipientId`, `expiresAt`. |
| `POST /ownership-transfers/{transferId}/accept` | Получатель принимает владение. Прежний владелец становится администратором. |
| `POST /ownership-transfers/{transferId}/decline` | Получатель отклоняет предложение. |
| `POST /ownership-transfers/{transferId}/revoke` | Владелец отзывает предложение. |
| `POST /request-deletion` | Владелец подтверждает удаление точным названием `name` и своим `password`. |
| `POST /restore` | Владелец восстанавливает организацию до истечения 30 суток. |

Предложение действует 24 часа. Platform сохраняет предложение и письмо в одной транзакции. При ответе 429 предыдущее предложение остаётся в силе. Потеря роли администратора аннулирует предложение.

В состоянии `pending_deletion` закрыты доступ к данным, выдача допусков и открытие голосовой сессии. Уже открытые сессии могут завершиться. Восстановление возвращает доступ сотрудникам по действующим пользовательским сессиям. Закрытые приглашения и предложения передачи остаются недействительными.

Через 30 суток после `deletion_requested_at` восстановление закрывается независимо от работы фонового обработчика. [Обработчик Platform](internal/identity/application/cleanup.go) проверяет очередь при запуске и раз в минуту после исчерпания готовых записей. Под блокировкой организации он завершает членство владельца, переводит организацию в `cleanup_queued`, создаёт задание в `organization_cleanup_jobs` и записывает системное событие `queue_cleanup` в одной транзакции. Данные организации сохраняются.

## Совместная правка черновиков

Кабинет сохраняет существующий черновик агента или сценария вручную и через 1,2 секунды после последней правки. Оба способа передают `expectedRevision`. В ответах на чтение и сохранение объекта поле `updatedAt` содержит время записи, а `updatedBy` — имя автора. При чтении имя пустое, если автор выбыл из организации или у читателя нет доступа к справочнику сотрудников.

После HTTP 409 кабинет запрашивает актуальную редакцию через GET и останавливает автосохранение. Можно сравнить варианты, создать самостоятельную копию со своими правками или заменить локальные поля свежими данными. Для копии агента кабинет отправляет свои настройки через POST на список агентов. При сбое сети ввод остаётся в открытой вкладке до повторного сохранения. Сохранение не публикует черновик. В журнал аудита попадает создание копии.

## Черновики сценариев

После [миграции 019](../../migrations/019_scenarios.sql) список сценариев и доступные шаблоны возвращает GET `/api/v1/organizations/{organization_id}/scenarios`. Для создания отправьте POST по тому же адресу с `templateId` равным `order-confirmation` и названием `title` до 256 символов. Platform сохраняет самостоятельный граф Scripted и событие `create_scenario` в одной транзакции. Агент для этого не нужен.

Для чтения и сохранения добавьте `/{scenario_id}` к адресу. PUT принимает название, `expectedRevision` и все шесть реплик в `texts` по [контракту ScenarioService](../../proto/platform/v1/scenario.proto). Пустые реплики допустимы. Устаревшая редакция возвращает HTTP 409. Создавать и изменять черновики могут владелец и администратор, читать также оператор. Наблюдатель и участник другой организации не видят черновик.

В поле `results` передавайте код и название по идентификатору конечного шага, например `{"refusal":{"code":"order_declined","name":"Отказ от заказа"}}`. Для шаблона заказа доступны `agreement`, `refusal` и `undecided`. Пропущенные шаги сохраняют свои результаты. Незавершённую пару можно сохранить в черновике. При проверке сценария укажите оба значения.

После [миграции 020](../../migrations/020_scenario_variables.sql) передавайте определения в `variables.items`. Пропуск `variables` сохраняет прежние определения, пустой список удаляет их. Допускается до 100 переменных. Используйте `{{order_id}}` для текста с ведущими нулями, `{{agent_name}}` и `{{organization_name}}` для системных значений. Для `number` и `rubles` допустимы точка и запятая, для рублей до двух дробных знаков. Форматы `date` и `time` — ГГГГ-ММ-ДД и ЧЧ:ММ.

Для проверки сохранённого черновика отправьте POST на `/{scenario_id}/preview` относительно списка сценариев. Передайте `expectedRevision` и объект `values` со строковыми значениями. Platform берёт название организации из её настроек. Для подстановки имени из черновика агента этой организации передайте его `agentId`. Без агента используется имя «Алиса». Ответ содержит подготовленные реплики в `replies` либо описание ошибки `problem` с полями `step` и `field` для ошибок входных данных. Тестовые значения из запроса не сохраняются.

### JSON-редактор

После [миграции 022](../../migrations/022_scenario_source.sql) сценарий можно создать с нуля или импортировать. Отправьте POST на список сценариев с `templateId` равным `custom`. Без `source` Platform создаёт минимальный рабочий пример. С `source` она импортирует граф. Граф может содержать сообщения, вопросы, завершения, уточнения, повтор и молчание. Метаданные редактора передавайте в поле `editor` того же JSON. Platform хранит их отдельно, и строгий валидатор графа их не получает.

В ответе `source` содержит текст для редактора, `formAvailable` показывает, открывается ли форма, а `sourceInvalid` — не разобран ли текст. Форма доступна, пока граф повторяет шаги и переходы шаблона заказа. Тексты и результаты при этом меняются и в форме, и в JSON. Данные при переходе туда и обратно не меняются.

PUT на `/{scenario_id}/source` принимает `expectedRevision` и `source`. В той же редакции можно изменить `title` и `variables`. Если правка лишает граф совместимости с формой, Platform ничего не сохраняет и возвращает `requiresConfirmation`. Повторите запрос с `confirmCustom` равным `true` либо сохраните правку в копии через `duplicate`. Текст, который нельзя разобрать, сохраняется как есть. Это синтаксическая ошибка, повторяющиеся ключи, не объект или нулевой символ. Последний разобранный граф остаётся в черновике, а проверка подстановки для такого черновика возвращает `problem`. Размер текста до 1 МиБ.

Для пользовательского графа PUT на `/{scenario_id}` принимает название и переменные. Тексты и результаты он отклоняет с HTTP 400. Проверка подстановки пока работает только для графа по шаблону заказа.

POST на `/{scenario_id}/duplicate` с `title` создаёт отдельный черновик с редакцией 1. В него копируются граф, метаданные редактора, переменные и происхождение из шаблона. Изменение копии не затрагивает оригинал. Сценарий другой организации возвращает HTTP 404, оператор и наблюдатель получают 403.

Чтобы скопировать свои изменения при конфликте, добавьте в запрос `duplicate` объект `snapshot`. Передайте локальный `source` и все `variables` (пустой объект, если переменных нет). Для правок через форму укажите последний загруженный `source` и локальные `texts`, `results` и `mode`. Platform применит их к этому графу при создании копии.

### Публикация сценария

После [миграции 024](../../migrations/024_scenario_versions.sql) GET по идентификатору сценария возвращает `validation` с ошибкой и предупреждениями и, если сценарий выпускали, `published` и `hasUnpublishedChanges`. Владелец и администратор сравнивают черновик с `published`. Название в кабинете и метаданные редактора в версию не входят, их правка выпуска не требует. Предупреждения выпуск не блокируют, критическая ошибка блокирует.

POST на `/{scenario_id}/publish` принимает проверенную редакцию в `expectedRevision` и необязательный `comment` до 4096 символов. Устаревшая редакция даёт HTTP 409. Ошибка проверки сценария или недопустимый комментарий дают HTTP 400. Повторное подтверждение без изменений возвращает текущую версию. Оператор и наблюдатель получают HTTP 403, сценарий другой организации — HTTP 404.

Версия фиксирует режим, язык (`ru`), граф, определения переменных и результаты конечных шагов. Строка версии, граф для голосового пути, ссылка на текущую публикацию и событие `publish_scenario` с номером в `objectVersion` записываются одной SQL-командой. Номера идут с единицы без пропусков. Граф получает ключ `scenario-{scenario_id}-v{номер}` в `voice_scenario_versions`. Ключ уникален в организации, поэтому два сценария не делят граф. Звонок выбирает его в `scenario_version`. Выпущенные версии и графы не меняются: у роли `voice_app` нет прав на UPDATE и DELETE. Прежние звонки, их привязки и `order-v1` остаются как были.

## Черновики агентов

После [миграции 018](../../migrations/018_voice_preview.sql) клиент использует [AgentService](../../proto/platform/v1/agent.proto). Список и создание доступны по `/api/v1/organizations/{organization_id}/agents` через GET и POST. Для чтения и полного сохранения добавьте `/{agent_id}` и используйте GET и PUT. При сохранении передайте текущую редакцию в `expectedRevision`. При несовпадении сервер возвращает HTTP 409 и сохраняет прежние данные.

Название в кабинете (`title`) обязательно. Оно и имя агента в разговоре (`name`) допускают до 256 символов каждое, описание (`description`) — до 4096. Владелец и администратор могут создавать и менять черновики, оператор может их читать. Наблюдатель видит только опубликованных агентов с настройками текущей версии. Создание записывается в журнал организации как `create_agent` в той же транзакции.

### Публикация агента

После [миграции 023](../../migrations/023_agent_versions.sql) GET по идентификатору агента возвращает `compatible` для настроек из ответа и текущего каталога организации. Владелец и администратор сравнивают сохранённый черновик с `agent.published`. Поле `hasUnpublishedChanges` сравнивает имя для разговора, параметры речи и поведение. Название и описание в кабинете действуют сразу.

Для подтверждения отправьте POST на `/api/v1/organizations/{organization_id}/agents/{agent_id}/publish` с проверенной редакцией в `expectedRevision` и необязательным `comment` до 4096 символов. При HTTP 409 загрузите и заново проверьте черновик. Если голос или модели не выбраны, несовместимы или недоступны, выпуск блокируется с HTTP 400. Повторное подтверждение без изменений возвращает текущую версию. При выпуске журнал организации получает событие `publish_agent` с номером в `objectVersion`.

### История версий агента и сценария

Владелец, администратор и оператор могут открыть «Историю версий» в карточке объекта. Номера доступны от 1 до `published.number`. Для сравнения кабинет запрашивает две выбранные версии по отдельности. Каждый ответ содержит настройки, номер, автора, дату и комментарий.

| Объект | GET для чтения версии |
| --- | --- |
| Агент | `/api/v1/organizations/{organization_id}/agents/{agent_id}/versions/{number}` |
| Сценарий | `/api/v1/organizations/{organization_id}/scenarios/{scenario_id}/versions/{number}` |

Для восстановления владелец или администратор подтверждает замену общего черновика. Кабинет добавляет `/restore` к пути версии и отправляет POST с текущей редакцией в `expectedRevision`. Если редакция устарела, сервер возвращает HTTP 409. При успехе черновик получает следующую редакцию, а журнал организации — событие `restore_agent_version` или `restore_scenario_version` с исходным номером в `objectVersion`. Обе записи фиксируются в одной транзакции.

Внутреннее название и описание сохраняются. Восстановление сценария заменяет также незавершённый текст редактора и сбрасывает разметку прежнего графа. Текущая публикация остаётся в силе до отдельной проверки и выпуска черновика.

### Связи агентов и сценариев

После [миграции 026](../../migrations/026_scenario_links.sql) GET на `/api/v1/organizations/{organization_id}/scenario-links` принимает один параметр `agentId` или `scenarioId`. Оператор видит подключённые объекты, администратор и владелец также видят доступные варианты и причины несовместимости сохранённых черновиков. Архивные объекты скрыты из выбора и счётчиков. При возврате из архива связи снова видны.

Администратор и владелец отправляют POST на тот же путь с полями `agentId`, `scenarioId` и `action`. Действия `connect` и `disconnect` меняют связь. Для подключённого сценария `set_default` заменяет прежний выбор агента, а `clear_default` снимает выбор указанного сценария. Отключение снимает выбор автоматически. Изменения попадают в аудит без выпуска версий.

### Текстовая симуляция

После [миграции 027](../../migrations/027_simulations.sql) участник с правом симуляции отправляет POST на `/api/v1/organizations/{organization_id}/simulations`. Поля выбора совпадают с `launch-check`, в `values` передаются тестовые значения переменных. Platform повторяет проверки конфигурации, фиксирует граф, объявления, значения и системные имена и возвращает первую реплику. Без агента подставляется имя «Алиса». Опубликованную версию без агента может проверить любой участник с правом симуляции. Если данные не подходят, API возвращает в поле `problem` шаг и имя переменной и не создаёт состояние. Пока доступен только Scripted, для Hybrid API возвращает HTTP 400 с причиной.

Следующее событие клиент отправляет POST-запросом на `/simulations/{simulation_id}/events` с `kind`: `text` и непустым `text` до 8192 байт, `repeat` или `silence`. Platform блокирует строку симуляции, продолжает с сохранённой позиции и записывает новую. Если у вопроса нет ветки молчания, проверка завершается с `outcome` `no_response`. После завершения и по DELETE на путь симуляции строка удаляется, следующий запрос получает HTTP 404. Чужая симуляция, в том числе другого участника той же организации, тоже даёт HTTP 404. Для теста черновика право просмотра черновиков проверяется при каждом событии. Симуляция не создаёт звонков и событий аудита. Истечение через 30 минут и повтор событий описаны в задаче 20.

### Архив и удаление

После [миграции 025](../../migrations/025_archive.sql) обычные списки агентов и сценариев содержат только рабочие объекты. Владелец и администратор могут добавить к GET списка `?archived=true`, чтобы увидеть только архив. Поле `status` принимает значения `draft`, `published` и `archived`. У опубликованных и архивных объектов признак `hasUnpublishedChanges` показывает изменения черновика.

К пути объекта в API добавьте `/archive` и отправьте POST с `{"archived":true}` для архивирования или `{"archived":false}` для возврата. Оба действия доступны после первой публикации. Повтор запроса не дублирует событие аудита. Архив сохраняет черновик, версии и ссылки звонков на графы. Чтобы изменить настройки или проверить сценарий, сначала верните объект в работу.

До первой публикации владелец или администратор может подтвердить удаление черновика. Кабинет отправляет DELETE на путь объекта с параметром `expectedRevision`. При устаревшей редакции API возвращает HTTP 409, при наличии публикации — HTTP 400. При отмене кабинет не отправляет запрос.

### Поведение агента

В POST и PUT передайте объект `behavior`. Пропущенные поля при создании получают значения по умолчанию, при обновлении сохраняют прежние значения. При выходе за границы сервер возвращает HTTP 400 без изменения редакции.

| Поле | Значение по умолчанию | Ограничение |
| --- | --- | --- |
| `allowInterruption` | `true` | Можно разрешить или запретить перебивание |
| `responseTimeoutSeconds` | 15 | Целое число от 1 до 60 секунд |
| `maxDurationMinutes` | 5 | Целое число от 1 до 60 минут |
| `classificationContext` | Пустая строка | До 4096 символов без нулевого байта |

Дополнительная пауза перед началом разговора не предусмотрена. Контекст предназначен только для классификации ответов в Hybrid. Реплики, переходы, число уточнений и действия задаёт сценарий. Инструкции не записываются в аудит.

### Модели и образцы

GET `/api/v1/organizations/{organization_id}/model-catalog` возвращает участнику модели его организации. Для POST и PUT агента поле `speech` содержит `language`, `voice` и точные идентификаторы `asr`, `tts`, `llm`. Необязательные целые `speedPercent` и `pitchSemitones` ограничены возможностями TTS. Отсутствие `speech` при PUT сохраняет прежний выбор. Неподходящий набор даёт HTTP 400.

[Каталог](models.json) читается при запуске из `MODEL_CATALOG_FILE`. Без пути используется встроенная копия. Для другого провайдера задайте новый уникальный ID. Поле `organizations` ограничивает модель списком UUID, без него доступ есть у всех организаций. Непустая строка `unavailableReason` запрещает выбор и объясняет причину. В пределах языка кабинет предлагает первые доступные модели по порядку файла.

В карточке агента владелец, администратор и оператор могут озвучить от 1 до 200 символов через POST `/api/v1/organizations/{organization_id}/voice-preview` с полями `speech` и `text`. Для Compose запустите `docker compose --profile voice-preview up -d --build preview-speech`. Дождитесь завершения загрузки весов в `docker compose logs preview-speech`. Остановка — `docker compose --profile voice-preview stop preview-speech`. Для Platform вне Compose адрес `SPEECH_URL` по умолчанию равен `http://127.0.0.1:18089`. Обновите [речевой сервис](../../local-models/README.md) через `docker compose -f local-models/compose.yaml up -d --build speech`. Поддерживается Silero v5_6_ru с учётом по символам.

В [миграции 018](../../migrations/018_voice_preview.sql) лимит тестирования задаёт строка `testing_limits` для организации и единицы `character`. При отсутствии строки лимита нет, ноль запрещает синтез. Учитывается суммарное количество символов Unicode после удаления краевых пробелов. В `testing_model_usage` записи с `purpose='voice_preview'` и `reserved_until IS NULL` отражают успешный синтез. Действующий резерв уменьшает доступный остаток на время вызова. При ошибке резерв снимается, при аварийной остановке истекает через минуту.

Стандартный образец загружается при запуске из `VOICE_SAMPLE_DIR/{tts}/{voice}.wav` (моно PCM16, заголовок 44 байта, до 2 МиБ). Его можно получить через GET `/api/v1/organizations/{organization_id}/model-catalog/{tts}/voices/{voice}/sample`. Без файла выбор голоса сохраняется, стандартный образец недоступен. Для локального Compose подготовьте образцы перед запуском Platform из корня репозитория с [образом speech](../../local-models/README.md).

```sh
mkdir -p local-models/.cache/samples
docker compose -f local-models/compose.yaml run --rm --no-deps -T -v "$PWD/local-models/.cache/samples:/samples" speech python - < local-models/voice-samples.py
```

## Системные письма

Если база уже на версии 005, перед запуском обновлённой Platform выполните от владельца таблиц [миграцию 006](../../migrations/006_mail.sql), [007](../../migrations/007_registration.sql), [008](../../migrations/008_sessions.sql), [009](../../migrations/009_passwords.sql), [010](../../migrations/010_organizations.sql), [011](../../migrations/011_invitations.sql), [012](../../migrations/012_ownership.sql), [013](../../migrations/013_audit.sql), [014](../../migrations/014_restorable_organizations.sql), [015](../../migrations/015_agents.sql), [016](../../migrations/016_agent_speech.sql), [017](../../migrations/017_agent_behavior.sql), [018](../../migrations/018_voice_preview.sql), [019](../../migrations/019_scenarios.sql), [020](../../migrations/020_scenario_variables.sql), [021](../../migrations/021_call_results.sql), [022](../../migrations/022_scenario_source.sql), [023](../../migrations/023_agent_versions.sql), [024](../../migrations/024_scenario_versions.sql), [025](../../migrations/025_archive.sql), [026](../../migrations/026_scenario_links.sql) и [027](../../migrations/027_simulations.sql). Пропустите уже применённые миграции.

```sh
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/006_mail.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/007_registration.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/008_sessions.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/009_passwords.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/010_organizations.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/011_invitations.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/012_ownership.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/013_audit.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/014_restorable_organizations.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/015_agents.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/016_agent_speech.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/017_agent_behavior.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/018_voice_preview.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/019_scenarios.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/020_scenario_variables.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/021_call_results.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/022_scenario_source.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/023_agent_versions.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/024_scenario_versions.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/025_archive.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/026_scenario_links.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/027_simulations.sql
```

[Queue.Enqueue](internal/mail/application/queue.go) принимает [postgres.InTx(tx)](internal/mail/repository/postgres/outbox.go), где `tx` — открытая транзакция прикладной операции. Репозиторий одной SQL-командой резервирует лимит и добавляет письмо. При любой ошибке вызывающий код откатывает изменение вместе с заданием и лимитом. Повторный запрос того же действия для того же email без учёта регистра возвращает `domain.ErrRateLimited` до истечения интервала. Подтверждение адреса, сброс пароля, приглашение и передача владения имеют отдельные лимиты.

После фиксации обработчик Platform забирает по одному заданию с блокировкой `FOR UPDATE SKIP LOCKED`. При пустой очереди он ждёт секунду. На время отправки обработчик удерживает одну строку и одно соединение пула. Другие обработчики пропускают эту строку. При разрыве соединения с БД PostgreSQL откатывает попытку, и письмо снова доступно. На [отправку по SMTP](internal/mail/smtp/sender.go) выделено 15 секунд. Временные сбои увеличивают задержку от 1 до 512 секунд, повторная попытка доставки не расходует лимит запросов. Подтверждение SMTP или постоянный отказ получателю либо сообщению завершает задание и очищает адрес, тему и текст. Если процесс завершится между приёмом письма сервером и фиксацией результата, возможна повторная доставка. При остановке Platform отменяет отправку и ждёт выхода обработчика.

До завершения задания письмо может содержать одноразовую ссылку. Ограничьте доступ к базе и резервным копиям. Не включайте запись параметров SQL в журнал. Для диагностики от роли владельца проверяйте количество строк с заполненным `sent_at` или `failed_at` и число попыток `attempts`.

### Локальная проверка Mailpit

Корневой Compose запускает [Mailpit](http://127.0.0.1:8025) без пересылки наружу. Для отдельной проверки используйте выделенную тестовую БД после 001–006 с пустой очередью, без запущенной Platform. В `MAIL_TEST_DATABASE_URL` укажите подключение от `voice_app` с хоста. Тест меняет данные очереди и оставляет синтетическое письмо в Mailpit.

```sh
docker compose up -d --wait mailpit
MAIL_TEST_MAILPIT=1 go test -race -count=1 -run '^TestPostgresMail$' -v ./services/platform/internal/mail
```

Проверьте письмо с темой «Проверка Mailpit» в веб-интерфейсе. Тест сверяет тему и фрагмент текста через API Mailpit. При смене портов передайте `MAILPIT_SMTP_PORT` и `MAILPIT_HTTP_PORT` также процессу теста. Без `MAIL_TEST_MAILPIT=1` проверка PostgreSQL использует отправителя в памяти. Без `MAIL_TEST_DATABASE_URL` обычные тесты работают автономно.

### Настройка SMTP

| Переменная | Значение в корневом Compose | Назначение |
|---|---|---|
| `SMTP_ADDR` | `mailpit:1025` | Хост и порт сервера. При запуске Platform с хоста для Mailpit используйте `127.0.0.1:1025` |
| `SMTP_FROM` | `noreply@example.invalid` | Адрес отправителя без отображаемого имени |
| `SMTP_STARTTLS` | `false` | Для собственного сервера укажите `true`. При запуске без Compose по умолчанию включено |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | пусто | Оба значения для AUTH PLAIN через STARTTLS. Передавайте через окружение, не сохраняйте секреты в Git |
| `MAIL_RESEND_INTERVAL` | `1m` | Минимальный интервал между запросами, например `90s` |
| `MAILPIT_SMTP_PORT`, `MAILPIT_HTTP_PORT` | `1025`, `8025` | Порты локального SMTP и веб-интерфейса на хосте |

Для собственного SMTP укажите адрес сервера с STARTTLS, например `smtp.example.org:587`, разрешённого отправителя и при необходимости учётные данные. При проверке сертификата используется имя хоста из `SMTP_ADDR`. Прямое подключение с TLS на порту 465 не поддерживается.

## Настройка голосовых сервисов

| Переменная | Где задаётся | Назначение |
|---|---|---|
| `VOICE_ORGANIZATION_ID` | platform и dialer | UUID организации в формате PostgreSQL, со строчными буквами и дефисами |
| `VOICE_SERVICE_TOKEN` | platform и dialer | Общий секрет для gRPC metadata `authorization`. Передавайте через окружение процессов, не сохраняйте в Git |
| `VOICE_PLATFORM_ADDR` | dialer | Адрес gRPC, например `127.0.0.1:9000` |

Текущая конфигурация связывает один сервисный токен с одной организацией на экземпляр platform. Внутренний gRPC работает без TLS. Используйте изолированную доверенную сеть или защищённый туннель. Не публикуйте порт в интернете. Без обеих переменных platform не регистрирует VoiceService. При частичной настройке запуск завершается ошибкой.

Запустите `go run ./services/platform` и `go run ./services/voice-gateway/cmd/dialer` в разных терминалах с указанным окружением. Dialer слушает `127.0.0.1:9092` и обращается к сервису речи по адресу `http://speech:8000`. Убедитесь, что имя `speech` доступно из его сетевого пространства. Для автономного [SIP-стенда](../../local-models/dialer/README.md) оставьте все три переменные в dialer незаданными.

## Открытие и история

Доверенный инициатор до подключения создаёт строку звонка и передаёт возвращённый UUID стороне AudioSocket по защищённому каналу. Пример для отдельной тестовой базы с тестовой организацией `shop` и новым идентификатором звонка

```sql
BEGIN;
SET LOCAL app.organization_id = '11111111-1111-4111-8111-111111111111';
INSERT INTO voice_calls (organization_id, call_id, scenario_version, admission, expires_at)
VALUES ('11111111-1111-4111-8111-111111111111', gen_random_uuid()::text, 'order-v1', gen_random_uuid(), now() + interval '2 minutes')
RETURNING call_id, admission;
COMMIT;
```

Не используйте постоянный UUID локального dialplan. Внешнее создание звонков и доставка допуска провайдеру пока не реализованы.

- `Open` проверяет организацию, UUID, срок и признак отзыва `revoked`. Строка звонка блокируется до фиксации владельца и версии сценария. Ответ содержит закреплённую версию, JSON графа и строковые переменные. Для встроенного `order-v1` граф отсутствует. Каждый новый TCP-клиент получает новый ключ владельца. Потеря ответа допускает повтор с прежним ключом.
- `Append` нумерует реплики с единицы. В историю попадают запланированный текст агента и окончательный текст абонента. При перебивании часть фразы могла не прозвучать. В шлюзе один писатель и очередь на 16 реплик. Переполнение завершает сессию. При ошибке записи журнал содержит событие `voice_append_failed` с номером реплики.
- `Finish` сохраняет намерение, причину завершения сессии, признак ошибки модели, исход диалога и конечный узел. Подтверждение от магазина в этот результат не входит. На завершение записи реплик выделено до 1,5 секунды. Затем у `Finish` отдельный срок 2 секунды, в том числе после отмены сессии. На каждый RPC предусмотрено до двух попыток по 750 мс при `Unavailable` или `DeadlineExceeded`.

## Закрепление сценария

Инициатор сначала добавляет граф в `voice_scenario_versions` с ключом организации и версии. Для изменения графа создайте новую версию. При создании звонка укажите `scenario_version` и объект `scenario_variables` со строковыми значениями. Поле `graph_version` вычисляет PostgreSQL. Связь между организациями запрещена составным внешним ключом. После вставки менять организацию, версию или переменные звонка нельзя даже до первого Open.

На новой тестовой базе после 021 от роли миграций один раз создайте [организацию и владельца](testdata/identity.sql). Для обоих сервисов задайте `VOICE_ORGANIZATION_ID=11111111-1111-4111-8111-111111111111`. Для повторной выдачи [допусков](testdata/admissions.sql) запускайте только вторую команду.

```sh
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f services/platform/testdata/identity.sql
psql "$MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f services/platform/testdata/admissions.sql
```

Вторая команда создаёт два новых допуска на 10 минут. У `order-v1` первый вопрос — «Подтверждаете заказ?». У `delivery-v1` — «Ира, вам удобно получить заказ 1452 завтра?». Для каждого подключения передавайте соответствующий UUID в первом пакете AudioSocket. Повторный запрос Open с тем же владельцем допустим до окончания срока, отзыва допуска или завершения сессии.

Шлюз проверяет граф и связывает переменные до первого звука. Отсутствие графа для другой версии или повреждённая конфигурация после Open приводят к отказу в подключении и вызову Finish с причиной `failed`. Шлюз не запрашивает граф повторно для реплик и аудиокадров.

## Как читать историю

[Миграция 021](../../migrations/021_call_results.sql) добавляет в `voice_calls` поля `result_code` и `result_name`. При первом Finish Platform берёт их из конечного шага закреплённой версии сценария. Для прежних звонков, графов без результата и остановки вне графа оба поля остаются NULL.

В `voice_calls` поле `reason` описывает завершение голосовой сессии. Поле `dialogue_outcome` описывает завершение сценария. Узел `terminal_node` проверяется по версии `pinned_version`, закреплённой при Open. Шлюз не может сменить версию через Finish.

| Ситуация | reason | intent | dialogue_outcome | terminal_node |
| --- | --- | --- | --- | --- |
| Отказ от заказа | completed | no | finish | declined |
| Отказ от даты доставки | completed | no | finish | reschedule |
| Исчерпаны шаги или уточнения | completed | unknown | max_steps или max_clarifications | NULL |
| Разрыв на вопросе до решения | disconnected | пусто | NULL | NULL |
| Разрыв во время последней реплики о доставке | disconnected | no | finish | reschedule |

Идентификаторы узлов зависят от сценария. Встроенный `order-v1` использует `accepted` для обоих однозначных ответов. Достижение узла не гарантирует, что абонент услышал всю реплику. Старые записи и запросы без полей исхода сохраняют NULL в обоих новых столбцах. Восстановить узел только по `intent` нельзя.

Повтор идентичного Finish тем же владельцем успешен. Изменение любого поля ранее сохранённого итога возвращает `AlreadyExists` и оставляет первую запись без изменений.

## Сверка

При ошибке `voice_finish_failed` в журнале шлюза есть `organization_id`, `call_id`, `session_id` и код ошибки. Отсутствие подтверждения возможно и после фиксации результата. Сверьте эти идентификаторы с записью в platform. Если запрос не дошёл, сессия остаётся открытой. Локальной очереди повторной доставки нет.

Запрос для поиска кандидатов на сверку с учётом лимита 90 секунд на звонок и запаса на завершение

```sql
BEGIN;
SET LOCAL app.organization_id = '11111111-1111-4111-8111-111111111111';
SELECT organization_id, call_id, session_id, opened_at
FROM voice_calls
WHERE opened_at < now() - interval '2 minutes' AND finished_at IS NULL
ORDER BY opened_at;
COMMIT;
```

## Проверки

`go test ./...` запускает локальные gRPC-тесты без Docker. Для проверки самой миграции и одновременного открытия звонка укажите в `VOICE_TEST_DATABASE_URL` адрес **новой пустой тестовой базы**. Используйте отдельный тестовый кластер и подключение администратора с правами создания ролей и `SET ROLE voice_app`. Проверка оставляет роль в кластере, таблицы и синтетические записи в базе. Тест выполняет RPC под `voice_app`, проверяет изоляцию двух организаций, доступ к профилю и членствам, а также повторное использование одного соединения после фиксации и отката.

```sh
go test -race -count=1 -run '^TestPostgresVoice$' -v ./services/platform/internal/voice
```
