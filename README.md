# delayed-notifier

Сервис отложенных уведомлений на Go с поддержкой очередей и нескольких каналов доставки.

- Планирование уведомлений на конкретное время
- Отправка через Telegram, Email или в лог
- Автоматические повторные попытки при ошибках (экспоненциальная задержка)
- Фоновая обработка через RabbitMQ
- Хранение в PostgreSQL + кэширование в Redis
- Полная контейнеризация (Docker Compose)
- Web UI для тестирования

## Запуск

### Через Docker Compose

```
# Создайте .env из примера
cp .env.example .env
# Отредактируй .env (добавьте Telegram токен)
```
```
# Запуск всех сервисов
docker-compose -f deployments/docker-compose.yaml up -d --build
```
```
# Остановка
docker-compose -f deployments/docker-compose.yaml down
```

# Доступные сервисы

| Сервис             | URL                              | Логин/пароль  |
| -------------      |:--------------------------------:| -------------:|
| Web UI             | <http://localhost:8080/ui/>      |   -           |
| Healthcheck        | <http://localhost:8080/healthz>  |   -           |
| Mailpit            |  <http://localhost:8025>         |   -           |
| RabbitMQ management|  <http://localhost:15672>        |   guest/guest |

# Healthcheck

```
GET /healthz
```
Ответ:

```
{"status":"ok"}
```
# Web UI
Для удобного тестирования доступен веб-интерфейс по адресу /ui/:

- Форма создания уведомления
- Таблица с последними уведомлениями
- Автообновление каждые 2 секунды
- Отображение статусов

# API
## POST /notify
Создать отложенное уведомление.

### Пример запроса (Telegram):

```
{
  "channel": "telegram",
  "recipient": "123456789",
  "payload": {"text": "hello from notifier"},
  "send_at": "2026-02-19T10:00:00Z"
}
```

### Пример запроса (Email):

```
{
  "channel": "email",
  "recipient": "test@example.com",
  "payload": { "subject": "Hello", "text": "It works!" },
  "send_at": "2026-02-18T10:00:00Z"
}
```

### Пример запроса (лог):

```
{
  "channel": "log",
  "recipient": "user1",
  "payload": { "text": "hello" },
  "send_at": "2026-02-18T11:10:00Z"
}
```

### Успешный ответ (202 Accepted):

```
{
    "id": "f5928482-7c3b-4628-a05a-ef42ac3529de",
    "status": "scheduled"
}
```

## GET /notify/{id}

Получить статус уведомления.

```
GET /notify/78c231e7-f93f-4bd7-bc92-c49d398f315d
```
Успешный ответ (200 OK):

```
{
    "attempts": 0,
    "channel": "telegram",
    "id": "78c231e7-f93f-4bd7-bc92-c49d398f315d",
    "last_error": null,
    "next_attempt_at": "2026-02-19T17:34:01Z",
    "payload": {
        "text": "hello"
    },
    "recipient": "123456789",
    "send_at": "2026-02-19T17:34:01Z",
    "status": "sent"
}
```

### Статусы:

- scheduled — ожидает отправки
- processing — отправляется
- sent — успешно отправлено
- failed — ошибка после всех попыток

## DELETE /notify/{id}

Отменить запланированное уведомление.

```
DELETE /notify/9c45d77f-537a-43bf-9626-45ecd70261a4
```

Успех: 204 `No Content`

# HTTP коды:

- 200 OK — успешный GET
- 204 No Content — успешное DELETE
- 400 Bad Request — ошибка валидации
- 404 Not Found — уведомление не найдено
- 405 Method Not Allowed — неверный метод
- 500 Internal Server Error — внутренняя ошибка

# Переменные окружения (.env)
```
# Database
DATABASE_URL=postgres://notifier:notifier@postgres:5432/notifier?sslmode=disable

# RabbitMQ
RABBITMQ_URL=amqp://guest:guest@rabbitmq:5672/

# SMTP (для email)
SMTP_HOST=mailpit
SMTP_PORT=1025
SMTP_FROM=notifier@local.test

# Telegram (обязательно для telegram канала)
TELEGRAM_TOKEN=bot123456789:ABCdefGHIjklMNOpqrsTUVwxyz

# Redis (опционально, для кэширования)
REDIS_ADDR=redis:6379
REDIS_PASS=
REDIS_DB=0
```
# Структура проекта

```
.
├── cmd/
│   └── notifier/           # точка входа (main.go)
├── deployments/
│   └── docker-compose.yaml # Docker Compose конфиг
├── internal/
│   ├── cache/              # Redis клиент (redis_cache.go)
│   ├── config/             # конфигурация
│   ├── domain/             # модели данных (notification.go)
│   ├── httpapi/            # HTTP handlers (http.go)
│   ├── queue/              # RabbitMQ клиент (rabbit.go)
│   ├── scheduler/          # планировщик (rmq_scheduler.go)
│   ├── sender/             # отправка уведомлений
│   │   ├── email_sender.go
│   │   ├── log_sender.go
│   │   ├── multi_sender.go
│   │   ├── sender.go
│   │   └── telegram_sender.go
│   ├── store/              # PostgreSQL хранилище (pg_store.go)
│   ├── ui/                 # Web UI
│   │   ├── ui.go
│   │   └── assets/
│   │       └── index.html
│   └── worker/             # фоновый воркер (worker.go)
├── migrations/              # SQL миграции
├── scripts/                 # вспомогательные скрипты
├── .env                     # локальные переменные (в .gitignore)
├── .env.example             # пример переменных
├── .gitignore
├── Dockerfile
├── go.mod
└── go.sum
```
