# Factory Campus API — Architecture Overview

`factory-api` is a modular monolith written in Go 1.27 using the standard `net/http` router and pure-Go embedded SQLite (`modernc.org/sqlite`, zero CGO).

## Package Boundaries

```text
cmd/server, cmd/api, cmd/seed
        │
        ▼
  internal/app          Bootstrap, env/flag loading, graceful shutdown
        │
        ▼
  internal/http         HTTP handlers, JWT/RBAC/CORS/JSONL middleware, OpenAPI DTOs
        │
        ├──▶ internal/auth              HS256 JWT, bcrypt, refresh token rotation, RBAC
        ├──▶ internal/catalog           Courses, editions, modules, Markdown lessons
        ├──▶ internal/learning          Enrollments, lesson progress, UTF-8 certificates
        ├──▶ internal/billing           PURE DOMAIN (0 net/http imports, int64 cents only)
        ├──▶ internal/support           Tickets, threaded messages, staff workflows
        ├──▶ internal/notifications     Transactional SQLite outbox (`notifications_outbox`)
        └──▶ internal/legacy/invoicing  Legacy sequential invoice seam (`FC-YYYY-NNNNNN`)
        │
        ▼
  internal/db           SQLite WAL opener, embedded migrations (001..013), idempotent seed
  internal/observability Structured JSONL logger (schemaVersion: 1)
```

## Core Architectural Invariants

1. **Pure billing domain (`internal/billing`):** Zero imports of `net/http` or `internal/http`. All pricing, coupon validation, 3-installment splits, and full-refund rules are directly testable without spinning up HTTP servers.
2. **Integer cents everywhere:** All monetary values in SQLite, Go structs, and OpenAPI payloads are stored and calculated strictly as `int64` cents (`*_cents`). See [ADR-001](./adr/001-money-in-cents.md).
3. **Atomic transactions + outbox:** Checkout, installment payment, full refund, and support replies update business tables and append `notifications_outbox` rows in the same SQLite transaction.
4. **Legacy invoicing seam (`internal/legacy/invoicing`):** Kept isolated in its own package with sequential yearly numbering (`legacy_invoice_seq`) and Spanish 21% included-VAT calculation until a future migration into `internal/billing`.
5. **SQLite operating mode:** Opened with `PRAGMA journal_mode = WAL`, `PRAGMA foreign_keys = ON`, `PRAGMA busy_timeout = 5000`, and `SetMaxOpenConns(1)` to avoid write-lock contention.

## High-Risk Change Paths

Changes touching any of the following areas require extra review care:

- `internal/auth/` — token signing, password verification, RBAC rules
- `internal/billing/` — pricing math, coupon caps, payment gateway, refunds
- `migrations/` — append-only SQLite schema migrations (`001`..`013`)
- `.github/workflows/` & `Dockerfile` — CI pipeline and container build
