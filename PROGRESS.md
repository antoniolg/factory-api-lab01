# PROGRESS.md

> **Note (2026-10-20):** This file is no longer actively updated. After Sprint 2 the team migrated task tracking to GitHub Issues and Pull Requests. Kept here for historical context from the initial bootstrap.

## Sprint 1 (2026-09-14 – 2026-09-25)

- [x] Bootstrapped Go module, SQLite WAL setup, and embedded migration runner (`001`–`005`).
- [x] Implemented `internal/auth` with HS256 JWT, bcrypt, and refresh token rotation.
- [x] Built public catalog endpoints (`GET /api/v1/courses`, `GET /api/v1/courses/{courseId}`) and initial Markdown seed.
- [x] Added basic GitHub Actions CI (`go vet ./...`, `go test -race ./...`).

## Sprint 2 (2026-09-28 – 2026-10-16)

- [x] Added migrations `006`–`010` for coupons, orders, payment installments, enrollments, and lesson progress.
- [x] Kept `internal/billing` free of `net/http` dependencies and enforced `int64` cents arithmetic (ADR-001).
- [x] Wired deterministic simulated payment gateway (`tok_ok` / `tok_decline`).
- [ ] Finish UTF-8 certificate export for accented Spanish names (`Sofía Núñez Álvarez`).
- [ ] Add support tickets (`011_support_tickets.sql`) and notifications outbox (`012_notifications_outbox.sql`).
- [ ] Connect legacy invoice generator (`013_legacy_invoices.sql`) and plan future refactoring.
