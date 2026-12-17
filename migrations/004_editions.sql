CREATE TABLE IF NOT EXISTS editions (
    id TEXT PRIMARY KEY,
    course_id TEXT NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    code TEXT UNIQUE NOT NULL,
    name TEXT NOT NULL,
    start_date TEXT NOT NULL,
    end_date TEXT NOT NULL,
    capacity INTEGER NOT NULL CHECK(capacity > 0),
    enrolled_count INTEGER NOT NULL DEFAULT 0 CHECK(enrolled_count >= 0),
    status TEXT NOT NULL CHECK(status IN ('upcoming', 'active', 'completed', 'archived')),
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_editions_course ON editions(course_id);
