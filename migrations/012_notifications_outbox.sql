CREATE TABLE IF NOT EXISTS notifications_outbox (
    id TEXT PRIMARY KEY,
    event_type TEXT NOT NULL,
    recipient_email TEXT NOT NULL,
    recipient_user_id TEXT REFERENCES users(id),
    subject TEXT NOT NULL,
    body TEXT NOT NULL,
    payload_json TEXT NOT NULL,
    status TEXT NOT NULL CHECK(status IN ('pending', 'sent', 'failed')),
    created_at TEXT NOT NULL,
    processed_at TEXT
);

CREATE INDEX IF NOT EXISTS idx_outbox_created ON notifications_outbox(created_at DESC);
