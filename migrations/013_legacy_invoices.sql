CREATE TABLE IF NOT EXISTS legacy_invoices (
    id TEXT PRIMARY KEY,
    invoice_number TEXT UNIQUE NOT NULL,
    order_id TEXT UNIQUE NOT NULL REFERENCES orders(id),
    customer_name TEXT NOT NULL,
    customer_email TEXT NOT NULL,
    subtotal_base_cents INTEGER NOT NULL,
    vat_rate_percent INTEGER NOT NULL DEFAULT 21,
    vat_cents INTEGER NOT NULL,
    total_cents INTEGER NOT NULL,
    issued_at TEXT NOT NULL,
    raw_text TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS legacy_invoice_seq (
    year INTEGER PRIMARY KEY,
    last_seq INTEGER NOT NULL DEFAULT 0
);
