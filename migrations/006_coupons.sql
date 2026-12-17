CREATE TABLE IF NOT EXISTS coupons (
    id TEXT PRIMARY KEY,
    code TEXT UNIQUE NOT NULL,
    description TEXT NOT NULL,
    discount_type TEXT NOT NULL CHECK(discount_type IN ('percentage', 'fixed_cents')),
    discount_value INTEGER NOT NULL CHECK(discount_value > 0),
    min_order_cents INTEGER NOT NULL DEFAULT 0 CHECK(min_order_cents >= 0),
    max_uses INTEGER,
    current_uses INTEGER NOT NULL DEFAULT 0 CHECK(current_uses >= 0),
    active INTEGER NOT NULL DEFAULT 1,
    expires_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_coupons_code ON coupons(code);
