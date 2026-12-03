# 754Studio — API личного кабинета (для фронта)

База: `NEXT_PUBLIC_API_BASE_URL` (локально `http://localhost:8080`).  
Все ручки кабинета (кроме auth register/login и public tiers) требуют заголовок:

```http
Authorization: Bearer <token>
Content-Type: application/json
```

`token` приходит из register/login. Храните в `localStorage` / cookie и подставляйте на каждый запрос.

---

## 1. Регистрация и вход

### `POST /v1/auth/register` — создать кабинет

```json
{ "email": "owner@shop.ru", "password": "secret123", "name": "Мой магазин", "locale": "ru" }
```

Ответ `201`:

```json
{
  "token": "...",
  "expires_at": "...",
  "member_id": "...",
  "workspace_id": "...",
  "email": "owner@shop.ru"
}
```

При регистрации сразу создаётся workspace + trial-подписка (тариф `business`, 7 дней).

### `POST /v1/auth/login`

```json
{ "email": "owner@shop.ru", "password": "secret123" }
```

Ответ как у register (`200`).

### `POST /v1/auth/logout` → `204`  
### `GET /v1/auth/me`

```json
{
  "member_id": "...",
  "workspace_id": "...",
  "email": "...",
  "role": "owner",
  "is_studio_admin": false,
  "subscription": {
    "status": "trial",
    "tier_code": "business",
    "trial_ends_at": "...",
    "current_period_end": "..."
  }
}
```

### Пароль

- `POST /v1/auth/password/forgot` `{ "email": "..." }` → `{ "ok": true, "reset_token": "..." }` (dev)
- `POST /v1/auth/password/reset` `{ "token": "...", "new_password": "..." }` → `204`

---

## 2. Сайты

### `GET /v1/sites` — список сайтов воркспейса

```json
{
  "sites": [
    {
      "site_id": "...",
      "name": "Витрина",
      "title": "Консультант",
      "install_key": "ik_...",
      "allowed_origins": ["http://localhost:3000"],
      "created_at": "..."
    }
  ]
}
```

### `POST /v1/sites` — добавить сайт

```json
{
  "name": "Магазин DIY",
  "title": "754",
  "allowed_origins": ["https://myshop.ru", "http://localhost:3000"]
}
```

Ответ `201`:

```json
{
  "site_id": "...",
  "install_key": "ik_...",
  "name": "Магазин DIY",
  "title": "754",
  "allowed_origins": ["https://myshop.ru", "http://localhost:3000"]
}
```

Виджет на витрине:

```html
<script src="https://cdn.754.studio/widget.js" data-key="ik_..." async></script>
```

### `GET /v1/sites/{siteID}`  
### `PATCH /v1/sites/{siteID}`

```json
{
  "name": "Новое имя",
  "title": "Консультант",
  "allowed_origins": ["https://myshop.ru"]
}
```

---

## 3. База знаний (MD / текст)

### `GET /v1/sites/{siteID}/library`

```json
{
  "documents": [
    { "document_id": "...", "title": "faq.md", "status": "ready", "created_at": "..." }
  ]
}
```

Статусы: `pending` → `ready` | `error`.

### `POST /v1/sites/{siteID}/library/text` — JSON

```json
{
  "title": "price.md",
  "content": "# Прайс\n\nТовар А — 1000 ₽\n"
}
```

Ответ `202`: `{ "document_id", "status", "title" }`.

### `POST /v1/sites/{siteID}/library/markdown` — удобно для MD

Вариант A — JSON как выше.  
Вариант B — raw body `text/markdown` + query `?title=faq.md`.

### `DELETE /v1/sites/{siteID}/library/{documentID}` → `204`

---

## 4. Подписка и «баланс»

Баланс = оставшиеся ответы консультанта в текущем месяце (`replies_remaining`).

### `GET /v1/billing/subscription`

```json
{
  "workspace_id": "...",
  "has_subscription": true,
  "status": "trial",
  "tier_code": "business",
  "tier_name": "Бизнес",
  "price_rub": 5000,
  "trial_ends_at": "...",
  "current_period_end": "...",
  "sites_limit": 1,
  "sites_used": 1,
  "replies_limit": 500,
  "replies_used": 12,
  "replies_remaining": 488,
  "balance": {
    "replies_remaining": 488,
    "replies_used": 12,
    "replies_limit": 500,
    "unit": "replies"
  }
}
```

### `GET /v1/billing/usage` — короткий баланс

```json
{
  "replies_used": 12,
  "replies_limit": 500,
  "replies_remaining": 488,
  "balance": 488,
  "unit": "replies"
}
```

### `GET /v1/billing/tiers` — публичный прайс (без auth)

`start` 3500 / `business` 5000 / `studio` (Про) 10000.

### `POST /v1/charges/checkout` (нужен Bearer)

```json
{ "tier_code": "business", "provider": "kassa" }
```

Ответ: `{ "charge_id", "pay_url", "provider_ref", "status" }`.  
Без ключей платёжки бэкенд вернёт `503` — UI может показать «оплата скоро» / заявку менеджеру.

---

## 5. Уведомления (Telegram)

### `GET /v1/workspace/notify`

```json
{
  "email": "",
  "telegram_chat_id": "647040788",
  "telegram_connected": true,
  "max_chat_id": "",
  "max_connected": false
}
```

### `PUT /v1/workspace/notify`

```json
{ "telegram_chat_id": "647040788", "email": "owner@shop.ru" }
```

### Привязка через бота (рекомендуется)

1. `POST /v1/notify/link-codes` `{ "channel": "telegram" }`  
   → `{ "code": "ABCD1234", "channel": "telegram", "expires_in_sec": 1800 }`
2. Пользователь пишет боту: `/start ABCD1234`
3. Бэкенд пишет `telegram_chat_id` в `workspaces.notify`

После этого заявки с виджета (`POST /v1/installs/{installKey}/inquiries`) уходят в Telegram.

---

## 6. Минимальный UI-флоу для фронтендера

1. Экран **Регистрация / Вход** → сохранить `token`.
2. **Dashboard**: `GET /v1/auth/me` + `GET /v1/billing/subscription` (тариф, trial, баланс ответов).
3. **Сайты**: список / создать сайт / показать `install_key` + snippet.
4. **Знания сайта**: список документов, форма загрузки MD (`library/markdown`), удаление.
5. **Уведомления**: статус Telegram + кнопка «получить код» + инструкция `/start CODE`.
6. **Тарифы**: `GET /v1/billing/tiers` + (опционально) checkout.

Ошибочный формат:

```json
{ "error": "unauthorized" }
```

Типичные коды: `400` валидация, `401` нет/протух токен, `404` сайт/док, `409` email занят, `503` сервис не сконфигурирован.

---

## 7. CORS / Origin

Для виджета на чужом домене в `allowed_origins` сайта должен быть origin витрины.  
Кабинет (Next) ходит с `Authorization`, origin кабинета лучше тоже добавить при создании сайта.
