# ADR-001: Represent All Monetary Values Strictly in Integer Cents (`int64`)

- **Status:** Accepted
- **Date:** 2026-09-12
- **Scope:** `factory-api` (SQLite schema, Go domain packages, OpenAPI contract) and downstream clients (`factory-web`, `factory-mobile`)

## Context

Factory Campus calculates percentage and fixed-amount coupon discounts, a +5% financing surcharge on 3-installment plans, 3-way installment splits, Spanish 21% included VAT breakdowns, and order refunds. Representing euros as IEEE-754 floating-point numbers (`float32`/`float64` in Go, `REAL` in SQLite, `number` decimals in JSON) introduces binary rounding drift (for example `499.00 * 0.20` or splitting `503.16 / 3`), creating penny discrepancies across API, Web, and Mobile.

## Decision

1. **Database:** Every monetary column in SQLite uses `INTEGER` storing exact euro cents and is named with the suffix `*_cents` (e.g., `price_cents`, `subtotal_cents`, `discount_cents`, `surcharge_cents`, `total_cents`, `paid_cents`, `refunded_cents`, `amount_cents`, `subtotal_base_cents`, `vat_cents`).
2. **Go domain & transport:** All monetary fields use `int64`. Structs in `internal/billing/` MUST NOT contain `float32` or `float64` fields.
3. **OpenAPI contract:** Monetary properties declare `type: integer`, `format: int64`.
4. **Deterministic integer rounding rules:**
   - Percentage discount: `(subtotal_cents * discount_value) / 100`
   - Fixed discount: `min(discount_value, subtotal_cents)`
   - 3-installment surcharge (+5% half-up): `(net_after_discount * 5 + 50) / 100`
   - 3-installment split: `base = total_cents / 3`, `rem = total_cents % 3`, schedule `[base + rem, base, base]` so the sum always equals `total_cents`.
   - Spanish 21% included VAT: `subtotal_base_cents = (total_cents * 100 + 60) / 121`, `vat_cents = total_cents - subtotal_base_cents`.
5. **Presentation:** Clients format integer cents into Spanish euro strings (`499,00 €`) at the UI boundary only.

## Consequences

- Zero binary floating-point drift across Go, SQLite, TypeScript, and Dart.
- Every installment schedule and VAT breakdown satisfies exact integer conservation invariants (`sum(installments) == total_cents`, `base + vat == total_cents`).
- Slightly more explicit integer formulas in Go (`+ 50 / 100` for half-up rounding), which are straightforward to unit test exhaustively.
