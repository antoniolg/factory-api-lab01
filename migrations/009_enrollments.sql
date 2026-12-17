CREATE TABLE IF NOT EXISTS enrollments (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id),
    course_id TEXT NOT NULL REFERENCES courses(id),
    edition_id TEXT NOT NULL REFERENCES editions(id),
    order_id TEXT UNIQUE NOT NULL REFERENCES orders(id),
    status TEXT NOT NULL CHECK(status IN ('active', 'completed', 'revoked')),
    progress_percent INTEGER NOT NULL DEFAULT 0 CHECK(progress_percent BETWEEN 0 AND 100),
    enrolled_at TEXT NOT NULL,
    completed_at TEXT,
    revoked_at TEXT
);

CREATE INDEX IF NOT EXISTS idx_enrollments_user ON enrollments(user_id);
