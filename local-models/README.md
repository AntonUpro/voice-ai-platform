# Локальные модели для Voice Gateway

Отдельный проект Docker Compose. Работает на CPU. Основной Compose платформы не запускает модели. Старый проект silero-vad для запуска не требуется.

| Адрес на 127.0.0.1 | Назначение |
|---|---|
| 18089 | FastAPI. Faster Whisper small (int8, ru), Silero VAD и Silero TTS v5_6_ru, голос eugene |
| 18090 | Go Voice Gateway, текстовый симулятор |
| 18091 | llama.cpp, RusMind Вспышка 4.7 Q4_K_M под именем rusmind |

## Запуск из корня репозитория

```sh
docker compose -f local-models/compose.yaml up -d
docker compose -f local-models/compose.yaml logs -f
```

Первичная сборка требует доступа в сеть и места под Python, PyTorch и веса. Только GGUF занимает около 5,3 ГБ. На этой машине уже перенесён локальный кэш. В новом клоне кэш создаётся при первом запуске. Установка зависимостей через Dockerfile нужна при отсутствии образов. Для принудительной пересборки после изменения Python-кода добавьте `--build`. Для запуска одного речевого сервиса укажите `up -d speech`.

Проверить готовность и запустить шлюз можно так

```sh
curl -f http://127.0.0.1:18089/health
curl -f http://127.0.0.1:18091/health
VOICE_MODEL_URL=http://127.0.0.1:18091 VOICE_MODEL=rusmind go run ./services/voice-gateway
```

Во втором терминале запустите проверку с Python 3 и curl

```sh
python3 local-models/check.py
```

Скрипт озвучивает тестовое согласие, преобразует WAV с 48 до 16 кГц, отправляет его в Whisper и передаёт распознанную фразу в `POST /simulate`. Шлюз запрашивает классификацию у RusMind. Скрипт проверяет результат yes и синтезирует последнюю реплику в `local-models/.cache/reply.wav`. Обмен WAV-файлами проверяет отдельные реплики. Для разговора с микрофоном через SIP используйте [отдельный стенд Asterisk](dialer/README.md).

Альтернативные команды mise — `mise run models-up`, `mise run voice-local`, `mise run models-check`, `mise run models-down`.

## Речевой API

- `POST /tts` принимает JSON `{"text":"Добрый день","format":"wav"}`. Вариант raw возвращает PCM16 mono 48 кГц.
- `POST /stt` принимает multipart-поле file с WAV PCM16 mono 16 кГц.
- `WS /ws/stt` принимает бинарные фрагменты PCM16 mono 16 кГц. Silero VAD определяет паузу, Whisper выдаёт финальный текст. Перед завершением соединения передайте тишину для завершения фразы.

## Хранение и остановка

```sh
docker compose -f local-models/compose.yaml down
```

Кэш остаётся на диске в каталогах `.cache/models`, `.cache/huggingface` и `.cache/torch`. В Git и основной контекст сборки Docker он не входит. Загрузчик проверяет SHA-256 файла GGUF. Для VAD используется версия Torch Hub из кэша старого сервиса. Отдельный silero_vad.onnx из корня старого проекта исходный сервис не загружал.
