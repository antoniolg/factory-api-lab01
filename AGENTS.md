# AGENTS.md — Factory Campus Backend (`factory-api`)

Welcome to `factory-api`, the Go 1.27 REST API powering Factory Campus. Read this file carefully before modifying any package, SQL migration, or OpenAPI contract.

## 1. Tech Stack & Runtime

- **Language:** Go 1.27 (`module github.com/devexpert-io/factory-api`)
- **HTTP:** Standard library `net/http` (`http.NewServeMux` with Go 1.22+ method/path patterns) — no Gin, Echo, or Fiber.
- **Database:** Embedded SQLite via `modernc.org/sqlite` (pure Go, zero CGO), always opened with `PRAGMA journal_mode = WAL`, `PRAGMA foreign_keys = ON`, and `PRAGMA busy_timeout = 5000`.
- **Auth:** Custom HS256 JWT (`internal/auth/jwt.go`) + `golang.org/x/crypto/bcrypt` + SHA-256 hashed refresh tokens rotated on `/api/v1/auth/refresh`.
- **Contract:** [openapi.yaml](./openapi.yaml) is the OpenAPI 3.0.3 source of truth (28 paths, 32 operations).

## 2. Hard Invariants (Do Not Break)

1. **Money is always `int64` cents:** Every price, discount, surcharge, installment, VAT amount, and refund uses `int64` cents (`*_cents`). Never introduce `float32` or `float64` in `internal/billing/` or API schemas. See `docs/adr/001-money-in-cents.md` and `docs/architecture/billing-v1.md` for background notes on early pricing rules.
2. **Pure billing domain:** `internal/billing/` MUST NEVER import `net/http` or `internal/http`. Keep all HTTP decoding and status-code mapping inside `internal/http/`.
3. **Full refunds only on this baseline:** Only `POST /api/v1/orders/{orderId}/refund` (`FullRefund`) is implemented. Do not add partial refunds or migration `014_refunds.sql` without an explicit feature spec and schema design.
4. **Deterministic simulated payments:** Local checkout and installment payments accept only `tok_ok` (approved) and `tok_decline` (HTTP 402 `payment_declined`). Never wire external Stripe keys or SMTP credentials into this repository.
5. **Spanish UI copy, English code:** Error `message` strings, certificates, invoice text, and seed content are Spanish (`es-ES`); all Go identifiers, JSON keys, SQL columns, and error `code` values are English (`snake_case` in SQL/JSON).
6. **Transactional outbox:** Business state transitions (`order.paid`, `installment.paid`, `order.refunded`, `ticket.created`, `ticket.replied`) write to `notifications_outbox` inside the same SQLite transaction.

## 3. Repository Directory Layout

```text
factory-api/
├── .github/workflows/ci.yml        # Classic Go CI (go vet + go test -race)
├── .agents/skills/                 # Local workflow skills (feature-spec, pr-review, db-migration)
├── cmd/
│   ├── server/main.go              # Primary HTTP server entrypoint
│   ├── api/main.go                 # Alias server entrypoint
│   └── seed/main.go                # Standalone idempotent demo seeder
├── docs/
│   ├── architecture.md             # Package diagram and domain boundaries
│   ├── adr/001-money-in-cents.md   # Integer cents ADR
│   └── runbooks/incident-response.md # Incident triage runbook (IR-YYYYMMDD-NNN)
├── internal/
│   ├── app/run.go                  # Server wiring, flags, graceful shutdown
│   ├── auth/                       # HIGH RISK: JWT HS256, bcrypt, refresh rotation, RBAC
│   ├── billing/                    # HIGH RISK: pure domain pricing, checkout, installments, full refund
│   ├── catalog/                    # Courses, editions, modules, Markdown lessons
│   ├── db/                         # SQLite opener, migration runner, deterministic seed
│   ├── http/                       # All 32 REST handlers, CORS, JSONL middleware, error envelope
│   ├── learning/                   # Enrollments, lesson progress, UTF-8 certificates
│   ├── legacy/invoicing/           # Legacy sequential invoice generator (FC-YYYY-NNNNNN, 21% VAT)
│   ├── notifications/              # Transactional notifications_outbox store
│   ├── observability/              # Structured JSONL logger (schemaVersion: 1)
│   └── support/                    # Support tickets, threaded messages, staff status transitions
├── migrations/                     # 001_users.sql .. 013_legacy_invoices.sql + embed.go
├── Dockerfile
├── Makefile
├── PROGRESS.md
├── README.md
├── feature_list.json
├── go.mod
└── openapi.yaml
```

## 4. Environment Variables & Common Commands

| Variable | Default | Notes |
|---|---|---|
| `PORT` | `8080` | HTTP listen port |
| `DATABASE_PATH` | `./data/factory_campus.db` | SQLite database file (created automatically) |
| `SEED_DEMO` | `true` | Runs idempotent synthetic demo seed on startup |
| `JWT_SECRET` | dev fallback | Required when `ENV=production` |
| `CORS_ORIGINS` | `localhost:5173,8081` | Comma-separated allowed browser origins |
| `LOG_FILE` | empty | Optional path to also append JSONL request logs |

```bash
# Run API locally on :8080 with migrations + demo seed
go run ./cmd/server

# Re-run seed manually (idempotent)
go run ./cmd/seed --db ./data/factory_campus.db

# Reset local SQLite DB quickly during manual testing
./scripts/reset-local-db.sh

# Static analysis and full race-checked test suite (keep < 15s)
go vet ./...
go test -race -count=1 ./...
```

## 5. Embedded Migrations (`migrations/`)

All 13 SQLite migrations are embedded via `migrations/embed.go` and applied in lexical order:
`001_users`, `002_refresh_tokens`, `003_courses`, `004_editions`, `005_modules_and_lessons`, `006_coupons`, `007_orders`, `008_payment_installments`, `009_enrollments`, `010_lesson_progress`, `011_support_tickets`, `012_notifications_outbox`, `013_legacy_invoices`.
Never modify an already-applied migration; always append a new numbered file.

## 6. Seed Accounts & Demo Flows

All 5 seeded accounts use password `DemoCampus2027!`:
- `ana.test@example.com` (`student`, `usr_student_ana`) — enrolled in Go (78%), Testing (22%, `ord_002` with `CAMPUS20` and 3 installments, installment #3 still `scheduled`), Flutter (revoked `ord_003`).
- `sofia.nunez@example.com` (`student`, `usr_student_sofia`) — completed SQL course (`enr_004`, 100%) for testing UTF-8 accented certificate downloads (`Sofía Núñez Álvarez`).
- `nino.test@example.com` (`instructor`, `usr_instructor_nino`) — teaches Backend, Calidad, and DevOps courses.
- `carlos.vega@example.com` (`instructor`, `usr_instructor_carlos`) — teaches Frontend, Mobile, and Datos courses.
- `admin@factory-campus.example` (`admin`, `usr_admin_campus`) — full admin access.

## 7. Error Envelope & HTTP Conventions

- Every JSON error response MUST use `{"error":{"code":"...","message":"...","details":{...}}}`.
- Standard status mapping: `400` validation/coupon errors, `401` invalid/missing JWT, `402` simulated card decline (`tok_decline`), `403` RBAC/ownership denial, `404` missing entity, `409` state conflict (`already_enrolled`, `edition_unavailable`, `order_not_refundable`, `certificate_not_available`, `ticket_closed`).
- Never leak raw SQLite error strings in HTTP responses.
- Keep `X-Request-Id` propagation intact and emit one JSONL `schemaVersion: 1` record per request.
- CORS defaults allow `http://localhost:5173`, `http://127.0.0.1:5173`, `http://localhost:8081`, and `http://127.0.0.1:8081`.

## 8. Commit & Pull Request Conventions

- Use Conventional Commits (`feat:`, `fix:`, `refactor:`, `test:`, `docs:`, `chore:`).
- Keep PRs focused; update `openapi.yaml` whenever any request/response schema changes.
- Before pushing, always verify `gofmt`, `go vet ./...`, and `go test -race -count=1 ./...`.
- For database migrations, read `.agents/skills/db-migration/SKILL.md` first; never edit an already-applied migration file.
- For feature planning or reviews, consult `.agents/skills/feature-spec/SKILL.md` and `.agents/skills/pr-review/SKILL.md`.
- Remember that `internal/legacy/invoicing/` intentionally uses older procedural formatting and currently has minimal test coverage — add characterization tests before refactoring it.
- Do not modify `openapi.yaml` response shapes without checking compatibility with `factory-web` and `factory-mobile`.
- Check `docs/runbooks/incident-response.md` when investigating production anomalies (`IR-YYYYMMDD-NNN`).

## 9. Local Smoke-Test Checklist Before Merging

1. Confirm `GET /healthz` returns `200` with `status: "ok"`, `db: "ok"`, and echoes `X-Request-Id`.
2. Confirm `POST /api/v1/auth/login` works with `ana.test@example.com` and `admin@factory-campus.example` using `DemoCampus2027!`.
3. Confirm `POST /api/v1/orders/checkout` with `CAMPUS20` + `installments_3` + `tok_ok` creates 3 integer-cent installments summing to `total_cents`, activates an enrollment, issues a legacy invoice, and writes `order.paid` to `notifications_outbox`.
4. Confirm `POST /api/v1/orders/{orderId}/refund` revokes the enrollment, cancels remaining scheduled installments, and enqueues `order.refunded`.
5. Confirm `GET /api/v1/enrollments/enr_004/certificate` preserves UTF-8 Spanish accents (`Sofía Núñez Álvarez`) in both HTML and plain-text formats.
6. Confirm structured JSONL logs (`schemaVersion: 1`) are emitted cleanly with valid `route`, `status`, `latencyMs`, and `actorId`.

