---
name: pr-review
description: Structured code review checklist for factory-api Pull Requests covering domain purity, monetary arithmetic, SQLite safety, RBAC, and OpenAPI fidelity.
---

# Pull Request Review Skill (`factory-api`)

Review every `factory-api` PR against this checklist before approving:

## 1. Domain & Financial Invariants

- [ ] No `float32` or `float64` introduced in `internal/billing/` or monetary DTOs; all amounts use `int64` cents (`*_cents`).
- [ ] No `net/http` or `internal/http` imports inside `internal/billing/`.
- [ ] Rounding and remainder distribution satisfy exact conservation (`sum(installments) == total_cents`, `base + vat == total_cents`).

## 2. Security, Auth & RBAC

- [ ] Every non-public endpoint enforces `requireAuth` or `requireRoles`.
- [ ] Resource ownership checks (`owner || admin`, or `owner || instructor || admin`) are tested for cross-user `403 Forbidden`.
- [ ] All SQL queries use parameterized placeholders (`?`); zero string concatenation of user input into SQL.
- [ ] Error responses use `ErrorResponse` and do not leak raw database errors or stack traces.

## 3. Data Integrity & Transactions

- [ ] Multi-step state transitions (checkout, installment payment, refund, ticket reply) run inside a single `sql.Tx`.
- [ ] Existing migrations in `migrations/` were NOT modified; any schema change adds a new numbered file.
- [ ] Outbox notifications are written transactionally with the domain state change.

## 4. Contract & Test Quality

- [ ] `openapi.yaml` matches all routes, JSON property names, status codes, and required fields.
- [ ] Tests cover edge cases and failure modes, not just happy paths.
- [ ] `go vet ./...` and `go test -race -count=1 ./...` pass cleanly without race warnings.
