ALTER TABLE library_documents
    ADD COLUMN IF NOT EXISTS body_text TEXT NOT NULL DEFAULT '';

INSERT INTO tiers (code, name_ru, name_en, price_rub, monthly_replies, sites_limit, voice_minutes_limit, features)
VALUES
    ('start', 'Старт', 'Start', 3500, 300, 1, 0, '{"widget":true,"telegram":true,"knowledge":"basic","invoices":false}'::jsonb),
    ('business', 'Бизнес', 'Business', 5000, 500, 1, 60, '{"widget":true,"telegram":true,"knowledge":"extended","invoices":true,"yookassa_chat":true}'::jsonb),
    ('studio', 'Про', 'Pro', 10000, 1000, 3, 200, '{"widget":true,"telegram":true,"max":true,"email":true,"knowledge":"extended","priority":true,"invoices":true,"yookassa_chat":true,"messengers":"any"}'::jsonb)
ON CONFLICT (code) DO UPDATE SET
    name_ru = EXCLUDED.name_ru,
    name_en = EXCLUDED.name_en,
    price_rub = EXCLUDED.price_rub,
    monthly_replies = EXCLUDED.monthly_replies,
    sites_limit = EXCLUDED.sites_limit,
    voice_minutes_limit = EXCLUDED.voice_minutes_limit,
    features = EXCLUDED.features,
    updated_at = now();
