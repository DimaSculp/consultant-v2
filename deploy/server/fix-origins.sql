UPDATE install_configs
SET allowed_origins = '["http://localhost:3000","http://127.0.0.1:3000","http://46.149.68.193:3000"]'::jsonb,
    updated_at = now();

SELECT site_id, title, allowed_origins FROM install_configs;
