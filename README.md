# 754Studio — бэкенд

AI-консультант для сайтов и интернет-магазинов СНГ. Владелец регистрируется, создаёт сайт, загружает базу знаний, вставляет виджет — посетители общаются с ботом **на русском**, оставляют заявки, владелец получает уведомления.

Этот репозиторий — **только Go-бэкенд** (`studio` API + `worker`). Лендинг, кабинет и `install.js` — отдельный фронтенд-трек; контракт для них — OpenAPI ниже.

**Frontend:** [754studio-web](https://github.com/DimaSculp/754studio-web) (chat-first `/` + `/classic`).

---

## С чего начать команде

| Кому | Что читать |
|------|------------|
| Фронтенд | [Swagger UI](#swagger--openapi), сценарии виджета и кабинета ниже |
| Новый бэкендер | этот README → [Архитектура](#архитектура) → [Локальный запуск](docs/local-run.md) |
| Деплой на тест | [docs/deploy-test.md](docs/deploy-test.md) |

**Swagger (живой):** после `docker compose up` откройте http://localhost:8080/docs  
**Спека:** [`docs/openapi.yaml`](docs/openapi.yaml) и `GET /openapi.yaml`

---

## Что умеет бэкенд сейчас

### Готово

1. **Auth workspace** — регистрация, логин, logout, `/me`, forgot/reset пароля. При регистрации создаётся workspace + trial на тариф `business` (7 дней).
2. **Сайты и install-ключ** — `POST /v1/sites` создаёт сайт, персону (русский system prompt) и публичный `install_key` (`ik_…`).
3. **База знаний** — загрузка текста → Redis-очередь → worker режет на чанки, эмбеддит, пишет в Postgres (`pgvector`).
4. **Диалог** — публичный turn по `install_key`: RAG по базе + LLM (или fake без ключа). Ответы и промпты — на русском. При нехватке фактов / квоты — оффер оставить контакт.
5. **Заявки (inquiries)** — форма с виджета → запись в БД → job `notify_inquiry` → Telegram / MAX / email (если настроены).
6. **Уведомления** — каналы по JSON `workspaces.notify`; привязка MAX через link-code + webhook `/start CODE`.
7. **Биллинг** — checkout ЮKassa (`kassa`) и Т-Банк (`tbank`); без ключей честно **503**, без фейковых URL. Callback активирует entitlement. Refund для studio-admin.
8. **Лимит ответов (allowance)** — учёт reply-событий; при исчерпании лимита LLM не вызывается.
9. **Docker** — Postgres (pgvector), Redis, `studio`, `worker`; smoke-скрипты.
10. **Документация API** — OpenAPI 3 + Swagger UI на `/docs`.

### Пока заглушки / нет UI API

- Голосовая транскрипция: `POST …/transcriptions` возвращает `{ "text": "" }`.
- История тредов в HTTP: turn не читает прошлые сообщения из БД (история в запрос пока не передаётся фронтом).
- Нет REST «список заявок / экспорт CSV / смена статуса» — данные в БД есть, HTTP-кабинетных списков ещё нет.
- S3/MinIO в compose опционален (`--profile s3`); текст базы идёт в Postgres.
- Studio-admin endpoints требуют `members.is_studio_admin = true` (выставляется в БД вручную).

---

## Swagger / OpenAPI

```text
GET /docs           → Swagger UI
GET /openapi.yaml   → сырой OpenAPI 3.0
```

Файл-источник для ревью в git: `docs/openapi.yaml` (копия вшита в бинарь из `internal/httpapi/openapi.yaml` — при правках обновляй оба или скопируй).

Авторизация в Swagger: **Authorize** → Bearer-токен после register/login.

---

## Быстрый запуск

```bash
cp .env.example .env
docker compose up --build -d
curl -s http://localhost:8080/healthz
# Windows:
powershell -File scripts/smoke.ps1
```

Без `LLM_API_KEY` стек поднимается: чат на fake-ответах, эмбеддинги — hash. С ключом — живой ₽-шлюз (`LLM_BASE_URL` + `LLM_API_KEY`).

Подробнее: [docs/local-run.md](docs/local-run.md).

---

## Архитектура

```text
                    ┌─────────────┐
   Браузер/виджет ─►│  cmd/studio │──► Postgres (pgvector)
   Кабинет (Bearer) │   :8080     │──► Redis (asynq enqueue)
                    └──────┬──────┘
                           │ jobs
                    ┌──────▼──────┐
                    │  cmd/worker │──► Postgres, LLM, TG/MAX/email
                    └─────────────┘
```

| Процесс | Роль |
|---------|------|
| `cmd/studio` | HTTP API, миграции при старте, enqueue jobs |
| `cmd/worker` | `library:index_document`, `notify:inquiry` |
| Postgres | Источник истины: auth, сайты, library, inquiries, billing |
| Redis | Очередь asynq |
| LLM gateway | Chat + embeddings (OpenAI-compatible) |

Пакеты:

```text
internal/httpapi     HTTP-роуты
internal/appboot     Сборка зависимостей (DB, queue, LLM, services)
internal/workspace   Auth, members, sessions, entitlements
internal/library     Документы, чанки, поиск по embedding
internal/dialogue    Промпты (RU), сборка system, квота
internal/inquiry     Заявки
internal/notify      TG / MAX / email + link-code
internal/billing     Тарифы, checkout, callbacks, refund
internal/allowance   Лимит ответов в месяц
internal/queue       asynq client/server
internal/llm         HTTP-клиент к шлюзу
internal/store       Postgres + SQL-миграции
internal/config      Env
internal/install     SQL install_keys / configs / sites
```

---

## Модель данных (кратко)

- **workspace** — аккаунт клиента (магазин/агентство).
- **member** — пользователь кабинета (email/password).
- **site** — один сайт/витрина внутри workspace.
- **install_key** — публичный ключ виджета; **install_config** — title, allow-list Origin.
- **site_personas** — system prompt (по умолчанию русский консультант).
- **library_documents / library_passages** — тексты и векторы.
- **inquiries** — заявки с виджета.
- **tiers / entitlements / charges** — тарифы и оплаты.
- **allowance_events** — счётчик reply.
- **notify_link_codes** — одноразовые коды привязки бота.
- **workspaces.notify** (JSONB) — `email`, `telegram_chat_id`, `max_chat_id`.

Миграции: `internal/store/migrations/*.sql`, применяются при старте `studio`/`worker`.

---

## Сценарии для фронтенда

### A. Онбординг владельца (кабинет)

1. `POST /v1/auth/register` → сохранить `token`, `workspace_id`.
2. `POST /v1/sites` + `Authorization: Bearer …` → `site_id`, `install_key`, `title`.
3. `POST /v1/sites/{site_id}/library/text` с FAQ/офертой магазина.
4. Подождать 1–3 с (worker индексирует) или показать «индексация…».
5. Показать пользователю сниппет вставки:

```html
<script src="https://YOUR_CDN/install.js" data-key="ik_…" async></script>
```

(`install.js` пишет фронт; бэкенд отдаёт API под ключ.)

### B. Виджет на сайте клиента (публичный)

1. `GET /v1/installs/{installKey}/config` — title для шапки чата.  
   Если у ключа задан allow-list Origin — обязателен заголовок `Origin`.
2. Пользователь пишет → `POST /v1/installs/{installKey}/turns`  
   `{ "message": "…", "thread_id": "<optional>" }`  
   Ответ: `content` (RU), `offer_lead`, новый/тот же `thread_id`.
3. Если `offer_lead` или пользователь сам жмёт «Оставить заявку» →  
   `POST /v1/installs/{installKey}/inquiries`  
   Нужен **телефон или email**.

Рекомендация UI: хранить `thread_id` в `sessionStorage` виджета.

### C. Когда показывать форму заявки

- Флаг `offer_lead: true` в ответе turn.
- Или явный CTA в UI («Связаться с менеджером»).
- Сервер ставит `offer_lead` при: нехватке контекста в базе, исчерпании квоты, втором+ сообщении пользователя, ключевых словах про цену/заказ.

### D. Уведомления владельца

1. Пользователь в кабинете запрашивает код: `POST /v1/notify/link-codes` `{ "channel": "max" }`.
2. В боте MAX: `/start <CODE>`.
3. Бот бьёт в `POST /v1/notify/max/webhook` → в `workspaces.notify` пишется `max_chat_id`.
4. Новая заявка → worker шлёт сообщение в привязанные каналы.

Telegram: нужен `TELEGRAM_BOT_TOKEN` и `telegram_chat_id` в notify JSON (пока без отдельного HTTP bind-flow — можно проставить в БД/будущим API).

### E. Оплата тарифа

1. `POST /v1/charges/checkout`  
   `{ "workspace_id", "tier_code": "business", "provider": "kassa"|"tbank" }`
2. Редирект пользователя на `pay_url`.
3. Провайдер → `POST /v1/charges/callbacks/{provider}` → entitlement active.

Тарифы: `start` 3500₽ / `business` 5000₽ / `studio` (Про) 10000₽ (см. `billing.DefaultTiers`).

### F. Studio admin (внутренняя панель 754)

Только если `is_studio_admin`:

- `GET /v1/studio/tiers`
- `GET|PUT /v1/studio/settings`
- `POST /v1/studio/refunds` `{ "charge_id" }`

---

## Как работает диалог (для разработки)

1. Turn → поиск ближайших passages по embedding вопроса (site + workspace).
2. Если passages пустые → готовый RU-текст «данных нет… оставьте контакт», LLM не зовём.
3. Если квота кончилась → другой RU-текст + `offer_lead`, LLM не зовём.
4. Иначе system = `DefaultSystemPrompt` + `DefaultGuardrail` + блок «База знаний» → chat completion.
5. Язык общения с посетителем — **только русский** (жёстко в промптах `internal/dialogue/prompts.go`).

Без `LLM_API_KEY`: fake chat + hash-эмбеддер (для smoke/dev).

---

## Очередь и worker

| Job | Когда | Что делает |
|-----|-------|------------|
| `library:index_document` | После ingest текста/URL | Chunk → embed → `library_passages` |
| `notify:inquiry` | После создания заявки | Доставка в каналы |

API только ставит задачи; синхронной индексации в HTTP нет.

---

## Авторизация и ошибки

| Контекст | Как |
|----------|-----|
| Кабинет | `Authorization: Bearer <token>` |
| Виджет | `install_key` в path; опционально `Origin` |
| Webhook/callback | Без Bearer |

Типичный error body: `{ "error": "…" }`.

Частые коды: `400` валидация, `401` нет/битый токен, `403` Origin, `404` install/charge, `409` email taken, `503` billing/DB/библиотека недоступны.

---

## Переменные окружения

См. `.env.example`. Критичные:

| Группа | Переменные |
|--------|------------|
| Ядро | `DATABASE_URL`, `REDIS_URL`, `HTTP_ADDR`, `PUBLIC_BASE_URL` |
| LLM | `LLM_BASE_URL`, `LLM_API_KEY`, `LLM_CHAT_MODEL`, `LLM_EMBED_MODEL` |
| Боты | `TELEGRAM_BOT_TOKEN`, `MAX_BOT_TOKEN`, SMTP `MAIL_*` |
| Кассы | `YOOKASSA_SHOP_ID`, `YOOKASSA_SECRET_KEY`, `TBANK_TERMINAL_KEY`, `TBANK_PASSWORD` |

---

## Тесты и качество

```bash
go test ./...
go vet ./...
powershell -File scripts/smoke.ps1   # нужен поднятый compose
```

Smoke: register → site → ingest → turn → inquiry → login.

---

## Процесс разработки

- Ветки: `feature/AIC-<n>-short-slug` (или обычный feature-slug).
- Один PR → squash в `main`.
- Шаблоны CI: `deploy/github-workflows/` (скопировать в `.github/workflows/` при наличии scope `workflow`).

---

## Полезные URL локально

| URL | Назначение |
|-----|------------|
| http://localhost:8080/healthz | Health |
| http://localhost:8080/docs | Swagger |
| http://localhost:8080/openapi.yaml | OpenAPI |
| localhost:5432 | Postgres `studio`/`studio` |
| localhost:6379 | Redis |
