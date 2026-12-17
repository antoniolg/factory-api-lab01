---
name: db-migration
description: Safe workflow for authoring and validating append-only SQLite migrations in factory-api/migrations/.
---

# SQLite Migration Skill (`factory-api`)

Follow these rules whenever modifying the database schema in `factory-api`.

## Rules

1. **Append-only numbering:** Never edit or delete an existing migration file (`001_users.sql` .. `013_legacy_invoices.sql`). Always create the next sequential file (`NNN_short_snake_name.sql`).
2. **Embedded automatically:** `migrations/embed.go` embeds `*.sql` via `//go:embed *.sql`, and `internal/db/migrate.go` applies them in lexical order tracked in `schema_migrations`.
3. **SQLite strictness:**
   - Enforce invariants directly in DDL using `NOT NULL`, `UNIQUE`, `CHECK(...)`, and `REFERENCES ...`.
   - Store all monetary columns as `INTEGER` (`*_cents`) and all timestamps as ISO-8601 UTC `TEXT` (`RFC3339`).
   - Add indexes for foreign keys and high-frequency query filters (`CREATE INDEX IF NOT EXISTS ...`).
4. **Idempotency & Seed compatibility:**
   - Use `CREATE TABLE IF NOT EXISTS` and `CREATE INDEX IF NOT EXISTS` where appropriate.
   - Verify `internal/db/seed.go` continues to run cleanly twice in a row after the migration.

## Verification

```bash
go test -v -race ./internal/db/...
go test -race -count=1 ./...
```
