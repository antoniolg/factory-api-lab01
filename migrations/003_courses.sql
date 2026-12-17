CREATE TABLE IF NOT EXISTS courses (
    id TEXT PRIMARY KEY,
    slug TEXT UNIQUE NOT NULL,
    title TEXT NOT NULL,
    subtitle TEXT NOT NULL,
    description TEXT NOT NULL,
    level TEXT NOT NULL CHECK(level IN ('beginner', 'intermediate', 'advanced')),
    category TEXT NOT NULL,
    instructor_id TEXT NOT NULL REFERENCES users(id),
    price_cents INTEGER NOT NULL CHECK(price_cents >= 0),
    currency TEXT NOT NULL DEFAULT 'EUR',
    duration_hours INTEGER NOT NULL CHECK(duration_hours > 0),
    cover_accent TEXT NOT NULL DEFAULT '#2563EB',
    published INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_courses_slug ON courses(slug);
