CREATE TABLE IF NOT EXISTS refunds (
    actor_id TEXT NOT NULL REFERENCES users(id),
    idempotency_key TEXT NOT NULL CHECK(length(idempotency_key) BETWEEN 1 AND 255),
    order_id TEXT NOT NULL REFERENCES orders(id),
    amount_cents INTEGER NOT NULL CHECK(amount_cents > 0),
    refundable_cents INTEGER NOT NULL CHECK(refundable_cents >= 0),
    reason TEXT NOT NULL CHECK(length(reason) <= 500),
    created_at TEXT NOT NULL,
    PRIMARY KEY (order_id, idempotency_key)
);

CREATE INDEX IF NOT EXISTS idx_refunds_actor ON refunds(actor_id);
