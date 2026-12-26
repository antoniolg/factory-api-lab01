package billing_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/devexpert-io/factory-api/internal/billing"
	"github.com/devexpert-io/factory-api/internal/db"
	"github.com/devexpert-io/factory-api/internal/notifications"
	"golang.org/x/crypto/bcrypt"
)

func setupBilling(t *testing.T, now time.Time) (*billing.Service, *notifications.OutboxStore, *sql.DB) {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if err := db.Seed(ctx, conn, db.SeedOptions{BcryptCost: bcrypt.MinCost}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	outbox := notifications.NewOutboxStore(conn)
	store := billing.NewStore(conn, outbox)
	svc := billing.NewService(store, billing.NewSimulatedGateway(), func() time.Time { return now })
	return svc, outbox, conn
}

func TestCalculatePricingInvariantsAndExactSpecCases(t *testing.T) {
	campus20 := &billing.Coupon{
		Code:          "CAMPUS20",
		DiscountType:  billing.DiscountPercentage,
		DiscountValue: 20,
		Active:        true,
	}

	// Spec Section 8.4 ord_002: 59900 + CAMPUS20 + installments_3
	p1, err := billing.CalculatePricing(59900, billing.PlanInstallments3, campus20)
	if err != nil {
		t.Fatalf("ord_002 pricing: %v", err)
	}
	if p1.DiscountCents != 11980 || p1.SurchargeCents != 2396 || p1.TotalCents != 50316 {
		t.Fatalf("unexpected ord_002 pricing: %+v", p1)
	}
	if len(p1.InstallmentAmountsCents) != 3 || p1.InstallmentAmountsCents[0] != 16772 || p1.InstallmentAmountsCents[1] != 16772 || p1.InstallmentAmountsCents[2] != 16772 {
		t.Fatalf("unexpected ord_002 installments: %+v", p1.InstallmentAmountsCents)
	}

	// Spec Section 13.2 #4: crs_react_ts 44900 + CAMPUS20 + installments_3
	p2, err := billing.CalculatePricing(44900, billing.PlanInstallments3, campus20)
	if err != nil {
		t.Fatalf("react pricing: %v", err)
	}
	if p2.DiscountCents != 8980 || p2.SurchargeCents != 1796 || p2.TotalCents != 37716 {
		t.Fatalf("unexpected react pricing: %+v", p2)
	}
	if p2.InstallmentAmountsCents[0] != 12572 || p2.InstallmentAmountsCents[1] != 12572 || p2.InstallmentAmountsCents[2] != 12572 {
		t.Fatalf("unexpected react installments: %+v", p2.InstallmentAmountsCents)
	}

	// Remainder distribution invariant across 1..1000 cents
	for total := int64(0); total <= 1000; total++ {
		sched, err := billing.BuildInstallmentSchedule(total, billing.PlanInstallments3)
		if err != nil {
			t.Fatalf("schedule(%d): %v", total, err)
		}
		sum := sched[0] + sched[1] + sched[2]
		if sum != total {
			t.Fatalf("total=%d: installment sum=%d (%v)", total, sum, sched)
		}
		if sched[0] < sched[1] || sched[1] != sched[2] || sched[0]-sched[1] > 2 {
			t.Fatalf("total=%d: invalid remainder distribution %v", total, sched)
		}
	}

	// Fixed coupon larger than subtotal caps at subtotal
	hugeCoupon := &billing.Coupon{
		Code:          "FREE1000",
		DiscountType:  billing.DiscountFixedCents,
		DiscountValue: 100000,
		Active:        true,
	}
	pFree, err := billing.CalculatePricing(29900, billing.PlanSingle, hugeCoupon)
	if err != nil {
		t.Fatalf("huge fixed coupon: %v", err)
	}
	if pFree.DiscountCents != 29900 || pFree.TotalCents != 0 {
		t.Fatalf("expected capped discount=29900 total=0, got %+v", pFree)
	}
}

func TestFormatCentsES(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0,00 €"},
		{5, "0,05 €"},
		{49900, "499,00 €"},
		{50316, "503,16 €"},
		{123456, "1.234,56 €"},
		{100000000, "1.000.000,00 €"},
	}
	for _, tc := range cases {
		if got := billing.FormatCentsES(tc.in); got != tc.want {
			t.Errorf("FormatCentsES(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestValidateCouponSeedCases(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2027, 2, 22, 12, 0, 0, 0, time.UTC)
	svc, _, _ := setupBilling(t, now)

	strPtr := func(s string) *string { return &s }

	// Valid CAMPUS20 (with whitespace & lowercase normalization)
	res, err := svc.ValidateCoupon(ctx, billing.ValidateCouponInput{
		CourseID:    "crs_testing_ci",
		PaymentPlan: billing.PlanInstallments3,
		CouponCode:  strPtr("  campus20 "),
	})
	if err != nil || !res.Valid || res.TotalCents != 50316 {
		t.Fatalf("expected valid CAMPUS20 total=50316, got %+v err=%v", res, err)
	}

	// Expired VERANO2025
	resExp, err := svc.ValidateCoupon(ctx, billing.ValidateCouponInput{
		CourseID:    "crs_testing_ci",
		PaymentPlan: billing.PlanSingle,
		CouponCode:  strPtr("VERANO2025"),
	})
	if err != nil || resExp.Valid || resExp.DiscountCents != 0 || resExp.Reason == nil {
		t.Fatalf("expected expired coupon invalid, got %+v err=%v", resExp, err)
	}

	// Exhausted LANZAMIENTO10
	resExh, err := svc.ValidateCoupon(ctx, billing.ValidateCouponInput{
		CourseID:    "crs_testing_ci",
		PaymentPlan: billing.PlanSingle,
		CouponCode:  strPtr("LANZAMIENTO10"),
	})
	if err != nil || resExh.Valid {
		t.Fatalf("expected exhausted coupon invalid, got %+v err=%v", resExh, err)
	}

	// Min order not met: BIENVENIDA50 requires 30000, crs_sql_perf is 29900
	resMin, err := svc.ValidateCoupon(ctx, billing.ValidateCouponInput{
		CourseID:    "crs_sql_perf",
		PaymentPlan: billing.PlanSingle,
		CouponCode:  strPtr("BIENVENIDA50"),
	})
	if err != nil || resMin.Valid {
		t.Fatalf("expected min order not met for BIENVENIDA50 on 29900, got %+v err=%v", resMin, err)
	}
}

func TestCheckoutThreeInstallmentsDeclineAndPayInstallment(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2027, 2, 22, 12, 0, 0, 0, time.UTC)
	svc, outbox, conn := setupBilling(t, now)
	code := "CAMPUS20"

	// 1. Declined payment does not create enrollment or increment coupon uses
	var usesBefore int
	_ = conn.QueryRowContext(ctx, `SELECT current_uses FROM coupons WHERE code = 'CAMPUS20'`).Scan(&usesBefore)

	_, err := svc.Checkout(ctx, billing.CheckoutInput{
		UserID:       "usr_student_ana",
		CourseID:     "crs_react_ts",
		EditionID:    "ed_react_2027_q1",
		PaymentPlan:  billing.PlanInstallments3,
		CouponCode:   &code,
		PaymentToken: billing.TokenDecline,
	})
	var declErr *billing.PaymentDeclinedError
	if !errors.As(err, &declErr) || declErr.OrderID == "" {
		t.Fatalf("expected PaymentDeclinedError with order_id, got %v", err)
	}

	var usesAfterDecline int
	_ = conn.QueryRowContext(ctx, `SELECT current_uses FROM coupons WHERE code = 'CAMPUS20'`).Scan(&usesAfterDecline)
	if usesAfterDecline != usesBefore {
		t.Fatalf("coupon uses must not increment on decline: before=%d after=%d", usesBefore, usesAfterDecline)
	}

	// 2. Approved checkout with CAMPUS20 + installments_3
	res, err := svc.Checkout(ctx, billing.CheckoutInput{
		UserID:       "usr_student_ana",
		CourseID:     "crs_react_ts",
		EditionID:    "ed_react_2027_q1",
		PaymentPlan:  billing.PlanInstallments3,
		CouponCode:   &code,
		PaymentToken: billing.TokenOK,
	})
	if err != nil {
		t.Fatalf("Checkout approved failed: %v", err)
	}
	if res.Order.DiscountCents != 8980 || res.Order.SurchargeCents != 1796 || res.Order.TotalCents != 37716 {
		t.Fatalf("unexpected totals: %+v", res.Order)
	}
	if res.Order.PaidCents != 12572 || res.Order.Status != billing.OrderStatusPartiallyPaid || len(res.Order.Installments) != 3 {
		t.Fatalf("unexpected installment state: %+v", res.Order)
	}
	if res.Order.InvoiceNumber == nil || res.Enrollment.Status != "active" {
		t.Fatalf("expected invoice and active enrollment, got %+v", res)
	}

	// Duplicate enrollment in same edition is rejected with ErrAlreadyEnrolled
	if _, err := svc.Checkout(ctx, billing.CheckoutInput{
		UserID:       "usr_student_ana",
		CourseID:     "crs_react_ts",
		EditionID:    "ed_react_2027_q1",
		PaymentPlan:  billing.PlanSingle,
		PaymentToken: billing.TokenOK,
	}); !errors.Is(err, billing.ErrAlreadyEnrolled) {
		t.Fatalf("expected ErrAlreadyEnrolled, got %v", err)
	}

	// 3. Pay installment #3 on seeded ord_002 completes the order
	paidOrder, err := svc.PayInstallment(ctx, "ord_002", 3, billing.TokenOK, "usr_student_ana", "student")
	if err != nil {
		t.Fatalf("PayInstallment #3 failed: %v", err)
	}
	if paidOrder.Status != billing.OrderStatusPaid || paidOrder.PaidCents != 50316 {
		t.Fatalf("expected ord_002 paid=50316 status=paid, got %+v", paidOrder)
	}

	// Paying an already paid installment fails with ErrInstallmentNotPayable
	if _, err := svc.PayInstallment(ctx, "ord_002", 3, billing.TokenOK, "usr_student_ana", "student"); !errors.Is(err, billing.ErrInstallmentNotPayable) {
		t.Fatalf("expected ErrInstallmentNotPayable, got %v", err)
	}

	// Verify installment.paid event was enqueued in outbox
	items, _, err := outbox.List(ctx, notifications.ListFilter{EventType: notifications.EventInstallmentPaid})
	if err != nil || len(items) != 1 {
		t.Fatalf("expected 1 installment.paid outbox item, got %d err=%v", len(items), err)
	}
}

func TestFullRefundRevokesEnrollmentAndBlocksRepeat(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2027, 2, 22, 12, 0, 0, 0, time.UTC)
	svc, outbox, conn := setupBilling(t, now)

	refunded, err := svc.Refund(ctx, billing.FullRefundRequest{
		OrderID: "ord_002",
		Reason:  "Solicitud de devolución total del alumno",
		ActorID: "usr_admin_campus",
	})
	if err != nil {
		t.Fatalf("FullRefund ord_002 failed: %v", err)
	}
	if refunded.Status != billing.OrderStatusRefunded || refunded.RefundedCents != 33544 || refunded.RefundableCents != 0 || refunded.CanFullRefund {
		t.Fatalf("unexpected refunded order: %+v", refunded)
	}

	// Paid installments -> refunded; scheduled -> cancelled
	if refunded.Installments[0].Status != billing.InstallmentRefunded ||
		refunded.Installments[1].Status != billing.InstallmentRefunded ||
		refunded.Installments[2].Status != billing.InstallmentCancelled {
		t.Fatalf("unexpected installment statuses after refund: %+v", refunded.Installments)
	}

	// Enrollment revoked and edition count decremented to 0
	var enrStatus string
	_ = conn.QueryRowContext(ctx, `SELECT status FROM enrollments WHERE order_id = 'ord_002'`).Scan(&enrStatus)
	if enrStatus != "revoked" {
		t.Fatalf("expected enr_002 revoked, got %q", enrStatus)
	}
	var edCount int
	_ = conn.QueryRowContext(ctx, `SELECT enrolled_count FROM editions WHERE id = 'ed_testing_2027_q1'`).Scan(&edCount)
	if edCount != 0 {
		t.Fatalf("expected ed_testing_2027_q1 enrolled_count=0, got %d", edCount)
	}

	// Second refund must fail with ErrOrderNotRefundable
	if _, err := svc.Refund(ctx, billing.FullRefundRequest{
		OrderID: "ord_002",
		Reason:  "Duplicado",
		ActorID: "usr_admin_campus",
	}); !errors.Is(err, billing.ErrOrderNotRefundable) {
		t.Fatalf("expected ErrOrderNotRefundable on second refund, got %v", err)
	}

	// Outbox has order.refunded event
	items, _, err := outbox.List(ctx, notifications.ListFilter{EventType: notifications.EventOrderRefunded})
	if err != nil || len(items) < 2 {
		t.Fatalf("expected at least 2 order.refunded outbox items (seed + new), got %d err=%v", len(items), err)
	}
}

func insertTestPaidOrder(t *testing.T, conn *sql.DB, id, orderNumber, userID, courseID, editionID string, paidCents int64) {
	t.Helper()
	ctx := context.Background()
	now := "2027-02-22T12:00:00Z"
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO orders (
			id, order_number, user_id, course_id, edition_id,
			payment_plan, subtotal_cents, discount_cents, surcharge_cents,
			total_cents, paid_cents, refunded_cents, currency, status,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, 'single', ?, 0, 0, ?, ?, 0, 'EUR', 'paid', ?, ?)
	`, id, orderNumber, userID, courseID, editionID, paidCents, paidCents, paidCents, now, now); err != nil {
		t.Fatalf("insert test order %s: %v", id, err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO enrollments (
			id, user_id, course_id, edition_id, order_id, status, progress_percent, enrolled_at
		) VALUES (?, ?, ?, ?, ?, 'active', 0, ?)
	`, "enr_"+id, userID, courseID, editionID, id, now); err != nil {
		t.Fatalf("insert test enrollment for %s: %v", id, err)
	}
}

func TestPartialRefundFlowIdempotencyAndExhaustion(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2027, 2, 22, 12, 0, 0, 0, time.UTC)
	svc, outbox, conn := setupBilling(t, now)

	// A 100,00 € paid order admits a 30,00 € partial refund, retaining 70,00 € refundable.
	insertTestPaidOrder(t, conn, "ord_test_100", "FC-ORD-2027-0100", "usr_student_ana", "crs_go_backend", "ed_go_2027_q1", 10000)
	insertTestPaidOrder(t, conn, "ord_test_200", "FC-ORD-2027-0200", "usr_student_sofia", "crs_sql_perf", "ed_sql_2027_q1", 5000)

	detail, err := svc.PartialRefund(ctx, billing.PartialRefundRequest{
		OrderID:        "ord_test_100",
		AmountCents:    3000,
		IdempotencyKey: "refund-key-1",
		Reason:         "Devolución parcial acordada",
		ActorID:        "usr_admin_campus",
	})
	if err != nil {
		t.Fatalf("PartialRefund 3000 failed: %v", err)
	}
	if detail.RefundedCents != 3000 || detail.RefundableCents != 7000 || detail.Status != billing.OrderStatusPaid {
		t.Fatalf("unexpected state after 30 EUR refund: %+v", detail.OrderSummary)
	}

	// Replaying the same key and amount as a different admin is idempotent.
	replayed, err := svc.PartialRefund(ctx, billing.PartialRefundRequest{
		OrderID:        "ord_test_100",
		AmountCents:    3000,
		IdempotencyKey: "refund-key-1",
		ActorID:        "usr_admin_other",
	})
	if err != nil {
		t.Fatalf("idempotent replay failed: %v", err)
	}
	if replayed.RefundedCents != 3000 || replayed.RefundableCents != 7000 {
		t.Fatalf("replay must not duplicate refund: %+v", replayed.OrderSummary)
	}
	var refundCount int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM refunds WHERE order_id = 'ord_test_100' AND idempotency_key = 'refund-key-1'`).Scan(&refundCount); err != nil || refundCount != 1 {
		t.Fatalf("expected 1 refund row for idempotent key, got %d err=%v", refundCount, err)
	}

	// Same key on the same order with a different amount is a conflict.
	_, err = svc.PartialRefund(ctx, billing.PartialRefundRequest{
		OrderID:        "ord_test_100",
		AmountCents:    2000,
		IdempotencyKey: "refund-key-1",
		ActorID:        "usr_admin_campus",
	})
	if !errors.Is(err, billing.ErrRefundIdempotencyConflict) {
		t.Fatalf("expected ErrRefundIdempotencyConflict, got %v", err)
	}

	// The same key may be reused on a different order.
	otherOrder, err := svc.PartialRefund(ctx, billing.PartialRefundRequest{
		OrderID:        "ord_test_200",
		AmountCents:    3000,
		IdempotencyKey: "refund-key-1",
		ActorID:        "usr_admin_campus",
	})
	if err != nil {
		t.Fatalf("same key on different order failed: %v", err)
	}
	if otherOrder.RefundedCents != 3000 || otherOrder.RefundableCents != 2000 {
		t.Fatalf("unexpected state for second order: %+v", otherOrder.OrderSummary)
	}

	// Negative, zero, and above-balance amounts are rejected.
	for _, amount := range []int64{-1, 0, 7001} {
		_, err := svc.PartialRefund(ctx, billing.PartialRefundRequest{
			OrderID:        "ord_test_100",
			AmountCents:    amount,
			IdempotencyKey: "invalid-amount-key",
			ActorID:        "usr_admin_campus",
		})
		if !errors.Is(err, billing.ErrValidation) {
			t.Fatalf("amount %d: expected ErrValidation, got %v", amount, err)
		}
	}

	// Several partial refunds are allowed until the paid amount is exhausted.
	exhausted, err := svc.PartialRefund(ctx, billing.PartialRefundRequest{
		OrderID:        "ord_test_100",
		AmountCents:    7000,
		IdempotencyKey: "refund-key-2",
		ActorID:        "usr_admin_campus",
	})
	if err != nil {
		t.Fatalf("second partial refund failed: %v", err)
	}
	if exhausted.RefundedCents != 10000 || exhausted.RefundableCents != 0 || exhausted.Status != billing.OrderStatusRefunded {
		t.Fatalf("expected exhausted refunded order, got %+v", exhausted.OrderSummary)
	}
	var enrStatus string
	if err := conn.QueryRowContext(ctx, `SELECT status FROM enrollments WHERE order_id = 'ord_test_100'`).Scan(&enrStatus); err != nil || enrStatus != "revoked" {
		t.Fatalf("expected enrollment revoked when balance exhausted, got %q err=%v", enrStatus, err)
	}

	// Replaying the exhausting key stays idempotent even after status=refunded.
	replayExhausted, err := svc.PartialRefund(ctx, billing.PartialRefundRequest{
		OrderID:        "ord_test_100",
		AmountCents:    7000,
		IdempotencyKey: "refund-key-2",
		ActorID:        "usr_admin_campus",
	})
	if err != nil || replayExhausted.RefundedCents != 10000 || replayExhausted.Status != billing.OrderStatusRefunded {
		t.Fatalf("idempotent replay after exhaustion failed: detail=%+v err=%v", replayExhausted, err)
	}

	// A new key after exhaustion is rejected as non-refundable.
	if _, err := svc.PartialRefund(ctx, billing.PartialRefundRequest{
		OrderID:        "ord_test_100",
		AmountCents:    1,
		IdempotencyKey: "refund-key-3",
		ActorID:        "usr_admin_campus",
	}); !errors.Is(err, billing.ErrOrderNotRefundable) {
		t.Fatalf("expected ErrOrderNotRefundable after exhaustion, got %v", err)
	}

	// Idempotent replays did not create duplicate outbox events.
	var outboxCount int
	if err := conn.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM notifications_outbox
		WHERE event_type = 'order.refunded' AND json_extract(payload_json, '$.order_id') = 'ord_test_100'
	`).Scan(&outboxCount); err != nil || outboxCount != 2 {
		t.Fatalf("expected 2 order.refunded outbox events for ord_test_100, got %d err=%v", outboxCount, err)
	}
	items, _, err := outbox.List(ctx, notifications.ListFilter{EventType: notifications.EventOrderRefunded, Limit: 100})
	if err != nil || len(items) == 0 {
		t.Fatalf("expected outbox items, got %d err=%v", len(items), err)
	}
}

func TestFullRefundAfterPartialRefundPreservesExistingBehavior(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2027, 2, 22, 12, 0, 0, 0, time.UTC)
	svc, _, _ := setupBilling(t, now)

	if _, err := svc.PartialRefund(ctx, billing.PartialRefundRequest{
		OrderID:        "ord_001",
		AmountCents:    5000,
		IdempotencyKey: "partial-before-full",
		ActorID:        "usr_admin_campus",
	}); err != nil {
		t.Fatalf("partial refund failed: %v", err)
	}
	if _, err := svc.Refund(ctx, billing.FullRefundRequest{
		OrderID: "ord_001",
		ActorID: "usr_admin_campus",
	}); !errors.Is(err, billing.ErrOrderNotRefundable) {
		t.Fatalf("existing full refund eligibility must remain unchanged after partial refund, got %v", err)
	}
}

func TestCouponValidationRulePriorityOrder(t *testing.T) {
	now := time.Date(2027, 2, 22, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	cap5 := 5

	cases := []struct {
		name     string
		coupon   *billing.Coupon
		subtotal int64
		wantErr  error
	}{
		{"nil_not_found", nil, 50000, billing.ErrCouponNotFound},
		{"inactive_beats_expired", &billing.Coupon{Active: false, ExpiresAt: &past}, 50000, billing.ErrCouponInactive},
		{"expired_beats_exhausted", &billing.Coupon{Active: true, ExpiresAt: &past, MaxUses: &cap5, CurrentUses: 5}, 50000, billing.ErrCouponExpired},
		{"exhausted_beats_min_order", &billing.Coupon{Active: true, ExpiresAt: &future, MaxUses: &cap5, CurrentUses: 5, MinOrderCents: 99999}, 10000, billing.ErrCouponExhausted},
		{"min_order_not_met", &billing.Coupon{Active: true, ExpiresAt: &future, MaxUses: &cap5, CurrentUses: 1, MinOrderCents: 30000}, 29900, billing.ErrCouponMinOrderNotMet},
		{"valid_at_exact_min", &billing.Coupon{Active: true, ExpiresAt: &future, MaxUses: &cap5, CurrentUses: 4, MinOrderCents: 29900}, 29900, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := billing.ValidateCouponRules(tc.coupon, tc.subtotal, now)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ValidateCouponRules() = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestOrderDomainHelpers(t *testing.T) {
	cases := []struct {
		name           string
		order          billing.Order
		wantRefundable int64
		wantCanFull    bool
	}{
		{"paid_full", billing.Order{Status: billing.OrderStatusPaid, PaidCents: 49900, RefundedCents: 0}, 49900, true},
		{"partially_paid", billing.Order{Status: billing.OrderStatusPartiallyPaid, PaidCents: 33544, RefundedCents: 0}, 33544, true},
		{"already_refunded", billing.Order{Status: billing.OrderStatusRefunded, PaidCents: 44900, RefundedCents: 44900}, 0, false},
		{"failed_order", billing.Order{Status: billing.OrderStatusFailed, PaidCents: 0, RefundedCents: 0}, 0, false},
		{"zero_paid", billing.Order{Status: billing.OrderStatusPaid, PaidCents: 0, RefundedCents: 0}, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.order.RefundableCents(); got != tc.wantRefundable {
				t.Errorf("RefundableCents() = %d, want %d", got, tc.wantRefundable)
			}
			if got := tc.order.CanFullRefund(); got != tc.wantCanFull {
				t.Errorf("CanFullRefund() = %v, want %v", got, tc.wantCanFull)
			}
		})
	}
}

func TestCheckoutGuardsAndCouponCRUD(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2027, 2, 22, 12, 0, 0, 0, time.UTC)
	svc, _, conn := setupBilling(t, now)

	// Invalid payment token returns ErrInvalidPaymentToken
	_, err := svc.Checkout(ctx, billing.CheckoutInput{
		UserID:       "usr_student_ana",
		CourseID:     "crs_react_ts",
		EditionID:    "ed_react_2027_q1",
		PaymentPlan:  billing.PlanSingle,
		PaymentToken: "tok_unknown",
	})
	if !errors.Is(err, billing.ErrInvalidPaymentToken) {
		t.Fatalf("expected ErrInvalidPaymentToken, got %v", err)
	}

	// Completed edition returns ErrEditionUnavailable
	_, err = svc.Checkout(ctx, billing.CheckoutInput{
		UserID:       "usr_student_ana",
		CourseID:     "crs_sql_perf",
		EditionID:    "ed_sql_2026_q4",
		PaymentPlan:  billing.PlanSingle,
		PaymentToken: billing.TokenOK,
	})
	if !errors.Is(err, billing.ErrEditionUnavailable) {
		t.Fatalf("expected ErrEditionUnavailable for completed edition, got %v", err)
	}

	// Full edition capacity returns ErrEditionUnavailable
	_, _ = conn.ExecContext(ctx, `UPDATE editions SET capacity = 1, enrolled_count = 1 WHERE id = 'ed_sre_2027_q1'`)
	_, err = svc.Checkout(ctx, billing.CheckoutInput{
		UserID:       "usr_student_ana",
		CourseID:     "crs_k8s_sre",
		EditionID:    "ed_sre_2027_q1",
		PaymentPlan:  billing.PlanSingle,
		PaymentToken: billing.TokenOK,
	})
	if !errors.Is(err, billing.ErrEditionUnavailable) {
		t.Fatalf("expected ErrEditionUnavailable for full capacity edition, got %v", err)
	}

	// Admin coupon CRUD
	maxUses := 25
	exp := now.Add(30 * 24 * time.Hour)
	created, err := svc.CreateCoupon(ctx, billing.CreateCouponInput{
		Code:          "primavera15",
		Description:   "Descuento primavera 15%",
		DiscountType:  billing.DiscountPercentage,
		DiscountValue: 15,
		MinOrderCents: 25000,
		MaxUses:       &maxUses,
		ExpiresAt:     &exp,
	})
	if err != nil {
		t.Fatalf("CreateCoupon: %v", err)
	}
	if created.Code != "PRIMAVERA15" || !created.Active {
		t.Fatalf("unexpected coupon: %+v", created)
	}

	// Duplicate coupon fails
	if _, err := svc.CreateCoupon(ctx, billing.CreateCouponInput{
		Code:          "PRIMAVERA15",
		Description:   "Dup",
		DiscountType:  billing.DiscountPercentage,
		DiscountValue: 10,
	}); !errors.Is(err, billing.ErrCouponAlreadyExists) {
		t.Fatalf("expected ErrCouponAlreadyExists, got %v", err)
	}

	// Update coupon active=false and clear max_uses
	inactive := false
	updated, err := svc.UpdateCoupon(ctx, created.ID, billing.UpdateCouponInput{
		Active:     &inactive,
		MaxUsesSet: true,
		MaxUses:    nil,
	})
	if err != nil {
		t.Fatalf("UpdateCoupon: %v", err)
	}
	if updated.Active || updated.MaxUses != nil {
		t.Fatalf("expected inactive with nil max_uses, got %+v", updated)
	}
}
