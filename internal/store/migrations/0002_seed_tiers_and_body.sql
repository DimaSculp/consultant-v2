ALTER TABLE library_documents
    ADD COLUMN IF NOT EXISTS body_text TEXT NOT NULL DEFAULT '';

INSERT INTO tiers (code, name_ru, name_en, price_rub, monthly_replies, sites_limit, voice_minutes_limit, features)
VALUES
    ('start', 'Старт', 'Start', 4900, 300, 1, 0, '{"widget":true}'::jsonb),
    ('business', 'Бизнес', 'Business', 7900, 500, 3, 60, '{"widget":true,"telegram":true,"max":true}'::jsonb),
    ('studio', 'Студия', 'Studio', 12900, 1000, 5, 200, '{"widget":true,"telegram":true,"max":true,"auto_open":true}'::jsonb)
ON CONFLICT (code) DO UPDATE SET
    name_ru = EXCLUDED.name_ru,
    name_en = EXCLUDED.name_en,
    price_rub = EXCLUDED.price_rub,
    monthly_replies = EXCLUDED.monthly_replies,
    sites_limit = EXCLUDED.sites_limit,
    voice_minutes_limit = EXCLUDED.voice_minutes_limit,
    features = EXCLUDED.features,
    updated_at = now();
