# Factory Campus API (`factory-api`)

Backend REST API for **Factory Campus**, built with Go 1.27, standard `net/http`, and pure-Go embedded SQLite (`modernc.org/sqlite`, zero CGO).

- **OpenAPI 3.0.3 contract:** [openapi.yaml](./openapi.yaml) (28 paths, 32 operations)
- **Architecture & ADRs:** [docs/architecture.md](./docs/architecture.md), [docs/adr/001-money-in-cents.md](./docs/adr/001-money-in-cents.md)
- **Incident runbook:** [docs/runbooks/incident-response.md](./docs/runbooks/incident-response.md)

## Quickstart

```bash
# Start server on :8080 with automatic SQLite migrations (001..013) and idempotent demo seed
go run ./cmd/server
```

Optional CLI flags and environment variables (see [.env.example](./.env.example)):

```bash
PORT=8080 \
DATABASE_PATH=./data/factory_campus.db \
SEED_DEMO=true \
CORS_ORIGINS=http://localhost:5173,http://127.0.0.1:5173,http://localhost:8081,http://127.0.0.1:8081 \
LOG_FILE= \
go run ./cmd/server
```

You can also run the standalone idempotent seeder:

```bash
go run ./cmd/seed --db ./data/factory_campus.db
```

## Health Check Endpoint

`GET /healthz` is an unauthenticated liveness/readiness probe that verifies the API process is up and can reach the SQLite database. It echoes the `X-Request-Id` header when provided.

Request:

```bash
curl -s http://localhost:8080/healthz | jq
```

Expected response when the database responds (`HTTP 200 OK`):

```json
{
  "status": "ok",
  "version": "1.0.0-day0",
  "db": "ok",
  "time": "2026-12-30T10:15:42Z"
}
```

If the database ping fails, the endpoint responds with `HTTP 503 Service Unavailable` and the same shape with `"status": "degraded"` and `"db": "error"`.

## Synthetic Demo Accounts

All seeded accounts share the local development password **`DemoCampus2027!`**:

| User ID | Email | Name | Role |
|---|---|---|---|
| `usr_student_ana` | `ana.test@example.com` | Ana García López | `student` |
| `usr_instructor_nino` | `nino.test@example.com` | Nino Ruano Martín | `instructor` |
| `usr_admin_campus` | `admin@factory-campus.example` | Elena Vidal Ruiz | `admin` |
| `usr_student_sofia` | `sofia.nunez@example.com` | Sofía Núñez Álvarez | `student` |
| `usr_instructor_carlos` | `carlos.vega@example.com` | Carlos Vega Prieto | `instructor` |

## Deterministic Simulated Payment Gateway

Checkout (`POST /api/v1/orders/checkout`) and installment payments (`POST /api/v1/orders/{orderId}/installments/{installmentNumber}/pay`) use a local simulated gateway:

- `tok_ok` → Approved (creates payment reference `pay_sim_*`)
- `tok_decline` → Declined with HTTP `402 Payment Required` (`code: "payment_declined"`)
- Any other token → HTTP `400 Bad Request` (`code: "invalid_payment_token"`)

## Testing & Verification

```bash
go vet ./...
go test -race -count=1 ./...
```

## Sample Requests

```bash
# Health check
curl -s http://localhost:8080/healthz | jq

# Login as student Ana
TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"ana.test@example.com","password":"DemoCampus2027!"}' | jq -r '.access_token')

# List catalog
curl -s http://localhost:8080/api/v1/courses | jq '.total'

# Validate coupon CAMPUS20 with 3 installments
curl -s -X POST http://localhost:8080/api/v1/coupons/validate \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"course_id":"crs_react_ts","payment_plan":"installments_3","coupon_code":"CAMPUS20"}' | jq
```
