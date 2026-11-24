# Old name → 754Studio name

Reference only. New code must use the **New** column. Do not create aliases that keep old public names.

## Brand and product

| Old | New |
|-----|-----|
| 7 Ветров / Seven Bot | 754Studio |
| aionsite.ru (product host) | new 754Studio host (TBD) |
| ООО «СЕМЬ ВЕТРОВ М» + INN/OGRN | new legal entity (lawyer) |
| `/privacy-policy`, `/public-offer`, `/soglasie` | new legal routes after lawyer texts |
| promo `dtw26` / `dubai26` | excluded |

## Domain concepts

| Old | New |
|-----|-----|
| account | workspace |
| project | site |
| knowledge base / knowledge source | library / document |
| knowledge chunk | passage |
| conversation | thread |
| message | turn |
| lead | inquiry |
| widget key / public key | install key |
| widget config | install config |
| plan | tier |
| payment | charge |
| usage / monthly replies | allowance |
| subscription | entitlement |
| user (tenant member) | member |
| superadmin | studio admin |

## Public HTTP (examples)

| Old | New |
|-----|-----|
| `GET /widget/{key}/config` | `GET /v1/installs/{installKey}/config` |
| `POST /widget/{key}/chat` | `POST /v1/installs/{installKey}/turns` |
| `POST /widget/{key}/lead` | `POST /v1/installs/{installKey}/inquiries` |
| `POST /widget/{key}/transcribe` | `POST /v1/installs/{installKey}/transcriptions` |
| `GET/POST /knowledge` | `GET/POST /v1/sites/{siteId}/library` |
| `GET /leads` | `GET /v1/sites/{siteId}/inquiries` |
| `GET /dialogs` | `GET /v1/sites/{siteId}/threads` |
| `POST /webhooks/yookassa` | `POST /v1/charges/callbacks/kassa` |
| `POST /webhooks/tinkoff` | `POST /v1/charges/callbacks/tbank` |
| `POST /max-bot/webhook` | `POST /v1/notify/max/webhook` |
| `/admin/*` Blade | `/v1/studio/*` JSON API (UI later) |
| `/login`, `/register`, … | `/v1/auth/*` |
| embed script `w.js` / `widget.js` | `install.js` (frontend track) |

## Persistence (do not reuse old table names)

| Old table | New table (proposed) |
|-----------|----------------------|
| accounts | workspaces |
| users (+account_id) | members |
| projects | sites |
| prompt_configs | site_personas |
| widget_configs | install_configs |
| widget_keys | install_keys |
| knowledge_sources | library_documents |
| knowledge_chunks | library_passages |
| conversations | threads |
| messages | turns |
| leads | inquiries |
| plans | tiers |
| subscriptions | entitlements |
| payments | charges |
| usage_records | allowance_events |
| settings | studio_settings |
| widget_sessions | install_sessions |
| max_link_codes | max_link_codes → `notify_link_codes` |
| promo_orders | excluded |

## Packages / services (behavior owners)

| Old Laravel area | New Go package |
|------------------|----------------|
| Auth + Tenancy | `internal/workspace` |
| KnowledgeService / Rag/* | `internal/library` |
| ChatService / PromptBuilder | `internal/dialogue` |
| Lead + WidgetController@lead | `internal/inquiry` |
| UsageService | `internal/allowance` |
| Billing/* | `internal/billing` |
| Notify/* | `internal/notify` |
| Llm/* | `internal/llm` |
| Eloquent models / migrations | `internal/store` |
| routes + controllers | `internal/httpapi` |
