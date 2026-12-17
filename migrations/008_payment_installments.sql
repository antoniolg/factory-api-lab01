CREATE TABLE IF NOT EXISTS payment_installments (
    id TEXT PRIMARY KEY,
    order_id TEXT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    installment_number INTEGER NOT NULL CHECK(installment_number BETWEEN 1 AND 3),
    amount_cents INTEGER NOT NULL CHECK(amount_cents >= 0),
    due_date TEXT NOT NULL,
    status TEXT NOT NULL CHECK(status IN ('scheduled', 'paid', 'cancelled', 'refunded')),
    paid_at TEXT,
    payment_reference TEXT,
    UNIQUE(order_id, installment_number)
);

CREATE INDEX IF NOT EXISTS idx_installments_order ON payment_installments(order_id);
