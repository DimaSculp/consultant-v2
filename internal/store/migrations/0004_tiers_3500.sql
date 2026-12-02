UPDATE tiers SET
    name_ru = 'Старт',
    name_en = 'Start',
    price_rub = 3500,
    monthly_replies = 300,
    sites_limit = 1,
    voice_minutes_limit = 0,
    features = '{"widget":true,"telegram":true,"knowledge":"basic","invoices":false}'::jsonb,
    updated_at = now()
WHERE code = 'start';

UPDATE tiers SET
    name_ru = 'Бизнес',
    name_en = 'Business',
    price_rub = 5000,
    monthly_replies = 500,
    sites_limit = 1,
    voice_minutes_limit = 60,
    features = '{"widget":true,"telegram":true,"knowledge":"extended","invoices":true,"yookassa_chat":true}'::jsonb,
    updated_at = now()
WHERE code = 'business';

UPDATE tiers SET
    name_ru = 'Про',
    name_en = 'Pro',
    price_rub = 10000,
    monthly_replies = 1000,
    sites_limit = 3,
    voice_minutes_limit = 200,
    features = '{"widget":true,"telegram":true,"max":true,"email":true,"knowledge":"extended","priority":true,"invoices":true,"yookassa_chat":true,"messengers":"any"}'::jsonb,
    updated_at = now()
WHERE code = 'studio';
