-- Agentic commerce: site-scoped catalog, thread carts, orders (stub/MCP checkout).

CREATE TABLE IF NOT EXISTS products (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    sku TEXT NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    category TEXT NOT NULL DEFAULT 'general',
    price_kopeks BIGINT NOT NULL CHECK (price_kopeks > 0),
    stock INT NOT NULL CHECK (stock >= 0),
    vat_code INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (site_id, sku)
);
CREATE INDEX IF NOT EXISTS products_site_id_idx ON products(site_id);
CREATE INDEX IF NOT EXISTS products_site_category_idx ON products(site_id, category);

CREATE TABLE IF NOT EXISTS session_carts (
    thread_id TEXT NOT NULL,
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    quantity INT NOT NULL CHECK (quantity > 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (thread_id, product_id)
);
CREATE INDEX IF NOT EXISTS session_carts_thread_idx ON session_carts(thread_id);

CREATE TABLE IF NOT EXISTS orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    thread_id TEXT NOT NULL,
    customer_contact TEXT NOT NULL,
    items_json JSONB NOT NULL,
    total_kopeks BIGINT NOT NULL CHECK (total_kopeks > 0),
    status TEXT NOT NULL DEFAULT 'pending',
    external_payment_id TEXT,
    payment_url TEXT,
    idempotence_key TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT orders_status_chk CHECK (status IN ('pending', 'succeeded', 'canceled'))
);
CREATE INDEX IF NOT EXISTS orders_thread_idx ON orders(thread_id);
CREATE INDEX IF NOT EXISTS orders_external_payment_idx ON orders(external_payment_id);
