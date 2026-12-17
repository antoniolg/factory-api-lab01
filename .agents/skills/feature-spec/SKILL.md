---
name: feature-spec
description: Draft a concise technical feature specification for changes to factory-api before writing code.
---

# Feature Specification Skill (`factory-api`)

Use this skill before implementing a new endpoint, domain rule, or schema change in `factory-api`.

## Required Sections

1. **Problem & Goal:** State user/business outcome in 2–4 sentences.
2. **Scope & Non-Goals:** Explicitly list what is out of scope to prevent accidental scope creep.
3. **API Contract Changes (`openapi.yaml`):**
   - Exact HTTP method, path, status codes, request/response schemas, and error codes (`ErrorResponse`).
   - Confirm all monetary fields use integer `int64` cents (`*_cents`).
   - Flag whether changes are backwards-compatible with `factory-web` and `factory-mobile`.
4. **Data Model & Migrations:**
   - Specify whether a new numbered SQL migration (`migrations/NNN_<name>.sql`) is required.
   - Document constraints (`CHECK`, `UNIQUE`, `FOREIGN KEY`) and index impact.
5. **Domain & Architectural Boundaries:**
   - Keep `internal/billing/` free of `net/http` and floating-point types.
   - Identify any `notifications_outbox` events emitted inside transactions.
   - Note RBAC rules (`student`, `instructor`, `admin`).
6. **Verification Plan:**
   - Unit tests for pure domain logic and edge cases.
   - HTTP integration tests covering happy path, validation `400`, auth `401`/`403`, and conflict `409`.
   - Confirm `go vet ./...` and `go test -race -count=1 ./...` remain fast (< 15 seconds).
