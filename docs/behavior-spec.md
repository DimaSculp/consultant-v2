# 754Studio — behavior specification

Source of behavior: Laravel product under `../Full` (not root archive, not `../new` copy).
This document describes **what the system does**. It is not a license to copy PHP, Blade, JS, table names, or brand strings.

Product name: **754Studio**.
Old brand («7 Ветров», `7vetrov`, ООО «СЕМЬ ВЕТРОВ М», aionsite.ru legal pages, promo `dtw26`/`dubai26`) is **out of scope**.

## Public outcomes to preserve

1. Owner registers, signs in, resets password; data is isolated per client workspace.
2. Owner can manage multiple sites under one workspace, limited by tier.
3. Owner uploads a knowledge file or URL; the system indexes it asynchronously (chunk → embed → search).
4. Guest chat answers only from retrieved passages; if no fact is found, the bot asks for a contact instead of inventing.
5. Owner can run a test dialogue against their own site knowledge.
6. Public install API serves widget config, dialogue turns, inquiry capture, and voice transcription with domain allow-list and rate limits.
7. Owner sees threads and inquiries; can export inquiries; can update inquiry status.
8. New inquiry notifies email, Telegram, MAX, and optional CRM webhook.
9. Tiers and trial: Start 4900 ₽ / 300 replies / 1 site; Business 7900 ₽ / 500 / 3; Studio 12900 ₽ / 1000 / 5; 7-day trial without card. Monthly reply quota is per workspace. Voice minutes follow tier.
10. Payments via YooKassa and T-Bank webhooks; invoice download; admin refund.
11. Studio admin API: workspaces, tiers, manual charge, LLM/bot keys, usage.

## Scenarios (acceptance language)

| ID | Actor | Scenario |
|----|-------|----------|
| S1 | Guest owner | Registers with email/password, gets trial on Business by default, lands in cabinet API session |
| S2 | Owner | Creates a site within tier limit; switching active site scopes library/dialogs |
| S3 | Owner | Uploads PDF/DOCX/TXT or URL; job marks document indexed; passages searchable |
| S4 | Owner | Configures persona/prompt; test turn returns answer grounded in passages |
| S5 | Guest visitor | Loads install config by install key from allow-listed origin |
| S6 | Guest visitor | Sends turn; receives assistant reply or lead offer when facts missing / intent to buy |
| S7 | Guest visitor | Submits inquiry (name/phone); owner notified on configured channels |
| S8 | Guest visitor | Sends audio; STT returns text used as turn input |
| S9 | Owner | Lists threads and inquiries; exports CSV; changes inquiry status |
| S10 | Owner | Starts checkout for a tier; provider webhook activates subscription |
| S11 | Studio admin | Lists workspaces, adjusts subscription, records/refunds charge, sets LLM keys |

## Explicitly deferred (frontend track)

- Marketing landing UI
- Blade/React cabinet UI
- Admin UI chrome
- New `install.js` (one-line embed script) — behavior of API first; script later
- New legal texts for the new legal entity (lawyer-authored)

## Explicitly excluded

- Promo flows `dtw26`, `dubai26`
- Copying `widget.js`, Blade views, or Eloquent models
- Reusing old public paths `/widget/*`, `/knowledge`, `/leads`, `/admin`
- Reusing old table names `accounts`, `projects`, `knowledge_*`, `widget_*`, `leads`, `conversations`, `messages`, `plans`, `payments`
