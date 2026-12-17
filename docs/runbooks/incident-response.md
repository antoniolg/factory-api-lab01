# Incident Response Runbook — Factory Campus API

## 1. Incident Identification & Severity Levels

Every production or staging incident receives a sequential identifier using the format:

**`IR-YYYYMMDD-NNN`** (for example: `IR-20270315-001`).

| Severity | Definition | Target Initial Triage |
|---|---|---|
| **P1** | Billing corruption (`refunded_cents > paid_cents`), checkout completely unavailable, authentication bypass, or database corruption. | < 15 minutes |
| **P2** | Elevated `5xx` rate on non-checkout endpoints, broken certificate/invoice downloads, or stalled outbox writes. | < 1 hour |
| **P3** | Minor UI/API degradation, isolated validation bug, or single-user support escalation with workaround. | Next business day |

## 2. Operational Golden Rule

> **No agent or automated process deploys directly to production.**  
> Initial triage is strictly **read-only**. Every code or schema fix MUST arrive through a Pull Request containing a failing-before / passing-after regression test (`red -> green`) reviewed and approved by a human engineer.

## 3. Read-Only Triage Procedure

### 3.1 Inspect Structured JSONL Request Logs (`schemaVersion: 1`)

Each HTTP request writes one JSONL line to `stdout` (and `LOG_FILE` when configured) with fields:
`schemaVersion`, `timestamp`, `level`, `requestId`, `runId`, `method`, `route`, `status`, `latencyMs`, `actorId`, `error`.

```bash
# Find all 5xx errors in the log stream
jq 'select(.status >= 500) | {timestamp, requestId, runId, method, route, status, actorId, error}' "$LOG_FILE"

# Trace a single user-reported request by X-Request-Id
jq 'select(.requestId == "req_a1b2c3d4e5f60718")' "$LOG_FILE"

# Inspect slow requests (> 250 ms)
jq 'select(.latencyMs > 250) | {timestamp, route, status, latencyMs, requestId}' "$LOG_FILE"
```

### 3.2 Read-Only SQLite Integrity Checks

Always open the database in read-only mode during investigation (`sqlite3 -readonly "$DATABASE_PATH"`):

```sql
-- 1. Core SQLite structural & foreign key checks
PRAGMA integrity_check;
PRAGMA foreign_key_check;

-- 2. Financial invariant: refunded_cents must never exceed paid_cents
SELECT id, order_number, status, total_cents, paid_cents, refunded_cents
FROM orders
WHERE refunded_cents > paid_cents OR paid_cents < 0 OR refunded_cents < 0;

-- 3. Installment reconciliation: sum of paid/refunded installments vs order.paid_cents
SELECT o.id, o.order_number, o.paid_cents,
       COALESCE(SUM(CASE WHEN pi.status IN ('paid','refunded') THEN pi.amount_cents ELSE 0 END), 0) AS inst_sum
FROM orders o
LEFT JOIN payment_installments pi ON pi.order_id = o.id
WHERE o.status IN ('paid', 'partially_paid', 'refunded')
GROUP BY o.id
HAVING o.paid_cents != inst_sum;

-- 4. Enrollment consistency: refunded orders must have revoked enrollments
SELECT o.id AS order_id, o.status AS order_status, e.id AS enrollment_id, e.status AS enrollment_status
FROM orders o
JOIN enrollments e ON e.order_id = o.id
WHERE o.status = 'refunded' AND e.status != 'revoked';

-- 5. Edition capacity audit
SELECT id, code, capacity, enrolled_count
FROM editions
WHERE enrolled_count < 0 OR enrolled_count > capacity;

-- 6. Recent outbox failures or backlog
SELECT event_type, status, COUNT(*) AS cnt
FROM notifications_outbox
GROUP BY event_type, status;
```

## 4. Mitigation & Fix Workflow

1. Capture the failing request trace (`requestId`, `runId`, HTTP payload class) and SQLite query evidence.
2. Open a tracking issue referencing `IR-YYYYMMDD-NNN`.
3. Write a deterministic regression test in Go reproducing the failure (`red`).
4. Implement the minimal fix and verify `go vet ./...` and `go test -race -count=1 ./...` pass (`green`).
5. Submit a PR for human review and approval before release.

## 5. Post-Incident Report Template (`docs/incidents/IR-YYYYMMDD-NNN.md`)

```markdown
# IR-YYYYMMDD-NNN — <Short Incident Title>

- **Severity:** P1 | P2 | P3
- **Status:** Mitigated | Resolved
- **Detected at (UTC):** YYYY-MM-DDTHH:MM:SSZ
- **Resolved at (UTC):** YYYY-MM-DDTHH:MM:SSZ
- **Owner:** <Name>

## Summary
<2-3 sentences describing user impact and scope.>

## Timeline (UTC)
- `HH:MM` — Alert or report received (`requestId` / `runId`).
- `HH:MM` — Root cause identified via read-only log & SQLite triage.
- `HH:MM` — Regression test + fix merged in PR #<number>.

## Root Cause
<Technical explanation grounded in evidence.>

## Evidence
- Log queries / `requestId` samples
- Read-only SQLite integrity query outputs

## Corrective & Preventive Actions
| Action | Owner | PR / Issue | Status |
|---|---|---|---|
| Add regression test for ... | ... | #... | Done |
```
