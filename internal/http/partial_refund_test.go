package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/devexpert-io/factory-api/internal/billing"
	httpapi "github.com/devexpert-io/factory-api/internal/http"
)

func TestPartialRefunds(t *testing.T) {
	env := newTestEnv(t)
	admin, _ := env.login(t, "admin@factory-campus.example")
	student, _ := env.login(t, "ana.test@example.com")

	if _, err := env.db.Exec(`UPDATE orders SET subtotal_cents = 10000, total_cents = 10000, paid_cents = 10000 WHERE id = 'ord_001'`); err != nil {
		t.Fatal(err)
	}
	post := func(token, key, order string, amount int64) *httptest.ResponseRecorder {
		return env.do(t, http.MethodPost, "/api/v1/refunds", token,
			map[string]any{"order_id": order, "amount_cents": amount},
			map[string]string{"Idempotency-Key": key})
	}
	assertError := func(rec *httptest.ResponseRecorder, status int, code string) {
		t.Helper()
		var result httpapi.ErrorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || rec.Code != status || result.Error.Code != code {
			t.Fatalf("want %d %s, got %d: %s", status, code, rec.Code, rec.Body.String())
		}
	}
	assertReceipt := func(rec *httptest.ResponseRecorder, amount, remaining int64) {
		t.Helper()
		want := billing.PartialRefundReceipt{OrderID: "ord_001", AmountCents: amount, RefundableCents: remaining}
		var got billing.PartialRefundReceipt
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got != want {
			t.Fatalf("want 200 %+v, got %d: %s", want, rec.Code, rec.Body.String())
		}
	}
	assertOrder := func(refunded, remaining int64, status, enrollment string) {
		t.Helper()
		rec := env.do(t, http.MethodGet, "/api/v1/orders/ord_001", admin, nil, nil)
		var order billing.OrderDetail
		if err := json.Unmarshal(rec.Body.Bytes(), &order); err != nil || rec.Code != http.StatusOK ||
			order.Status != status || order.PaidCents != 10000 || order.RefundedCents != refunded ||
			order.RefundableCents != remaining || order.CanFullRefund {
			t.Fatalf("unexpected order: %d %s", rec.Code, rec.Body.String())
		}
		var actualEnrollment string
		if err := env.db.QueryRow(`SELECT status FROM enrollments WHERE order_id = 'ord_001'`).Scan(&actualEnrollment); err != nil ||
			actualEnrollment != enrollment {
			t.Fatalf("want enrollment %s, got %s (%v)", enrollment, actualEnrollment, err)
		}
	}

	preflight := env.do(t, http.MethodOptions, "/api/v1/refunds", "", nil, map[string]string{
		"Origin": "http://localhost:5173", "Access-Control-Request-Headers": "Idempotency-Key",
	})
	if preflight.Code != http.StatusNoContent || !strings.Contains(preflight.Header().Get("Access-Control-Allow-Headers"), "Idempotency-Key") {
		t.Fatalf("invalid CORS preflight: %d %v", preflight.Code, preflight.Header())
	}
	assertError(post("", "first", "ord_001", 3000), 401, "unauthorized")
	assertError(post(student, "first", "ord_001", 3000), 403, "forbidden")
	assertError(post(admin, "", "ord_001", 3000), 400, "validation_error")
	assertError(post(admin, "first", "missing", 3000), 404, "not_found")
	assertError(post(admin, "first", "ord_001", -1), 400, "validation_error")
	assertError(post(admin, "first", "ord_001", 0), 400, "validation_error")

	first := post(admin, "first", "ord_001", 3000)
	assertReceipt(first, 3000, 7000)
	assertOrder(3000, 7000, "paid", "active")
	assertError(post(admin, "first", "ord_001", 3001), 409, "idempotency_key_conflict")
	assertError(post(admin, "second", "ord_001", 7001), 400, "validation_error")
	full := env.do(t, http.MethodPost, "/api/v1/orders/ord_001/refund", admin, nil, nil)
	assertError(full, 409, "order_not_refundable")
	assertReceipt(post(admin, "second", "ord_001", 2000), 2000, 5000)

	// A receipt insert failure must roll back the balance, enrollment and closure event.
	if _, err := env.db.Exec(`CREATE TRIGGER reject_test_receipt BEFORE INSERT ON refunds
		BEGIN SELECT RAISE(ABORT, 'test receipt failure'); END`); err != nil {
		t.Fatal(err)
	}
	assertError(post(admin, "last", "ord_001", 5000), 500, "internal_error")
	assertOrder(5000, 5000, "paid", "active")
	if _, err := env.db.Exec(`DROP TRIGGER reject_test_receipt`); err != nil {
		t.Fatal(err)
	}

	assertReceipt(post(admin, "last", "ord_001", 5000), 5000, 0)
	assertOrder(10000, 0, "refunded", "revoked")
	assertReceipt(post(admin, "last", "ord_001", 5000), 5000, 0)
	if replay := post(admin, "first", "ord_001", 3000); replay.Code != first.Code || replay.Body.String() != first.Body.String() {
		t.Fatalf("replay changed receipt: %d %s", replay.Code, replay.Body.String())
	}
	assertError(post(admin, "extra", "ord_001", 1), 409, "order_not_refundable")
	var receipts, events int
	if err := env.db.QueryRow(`SELECT count(*) FROM refunds WHERE order_id = 'ord_001'`).Scan(&receipts); err != nil || receipts != 3 {
		t.Fatalf("want 3 receipts, got %d (%v)", receipts, err)
	}
	if err := env.db.QueryRow(`SELECT count(*) FROM notifications_outbox
		WHERE event_type = 'order.refunded' AND json_extract(payload_json, '$.order_id') = 'ord_001'`).Scan(&events); err != nil || events != 1 {
		t.Fatalf("want 1 closure event, got %d (%v)", events, err)
	}
}

func TestPartialRefundIdempotencyAcrossAdministrators(t *testing.T) {
	env := newTestEnv(t)
	originalAdmin, _ := env.login(t, "admin@factory-campus.example")
	if _, err := env.db.Exec(`UPDATE users SET role = 'admin' WHERE id = 'usr_instructor_nino'`); err != nil {
		t.Fatal(err)
	}
	secondAdmin, _ := env.login(t, "nino.test@example.com")

	post := func(token, order string, amount int64) *httptest.ResponseRecorder {
		return env.do(t, http.MethodPost, "/api/v1/refunds", token,
			map[string]any{"order_id": order, "amount_cents": amount},
			map[string]string{"Idempotency-Key": "shared-key"})
	}

	first := post(originalAdmin, "ord_001", 3000)
	if first.Code != http.StatusOK {
		t.Fatalf("first administrator: got %d: %s", first.Code, first.Body.String())
	}
	replay := post(secondAdmin, "ord_001", 3000)
	if replay.Code != http.StatusOK || replay.Body.String() != first.Body.String() {
		t.Fatalf("second administrator: expected original receipt %s, got %d: %s", first.Body.String(), replay.Code, replay.Body.String())
	}
	conflict := post(secondAdmin, "ord_001", 3001)
	var result httpapi.ErrorResponse
	if err := json.Unmarshal(conflict.Body.Bytes(), &result); err != nil ||
		conflict.Code != http.StatusConflict || result.Error.Code != "idempotency_key_conflict" {
		t.Fatalf("changed amount: expected idempotency conflict, got %d: %s", conflict.Code, conflict.Body.String())
	}
	otherOrder := post(originalAdmin, "ord_002", 3000)
	if otherOrder.Code != http.StatusOK {
		t.Fatalf("same key on a different order: got %d: %s", otherOrder.Code, otherOrder.Body.String())
	}

	var refunded int64
	var count int
	var actorID string
	err := env.db.QueryRow(`
		SELECT o.refunded_cents, COUNT(r.idempotency_key), MIN(r.actor_id)
		FROM orders o JOIN refunds r ON r.order_id = o.id
		WHERE o.id = 'ord_001' AND r.idempotency_key = 'shared-key'
		GROUP BY o.id
	`).Scan(&refunded, &count, &actorID)
	if err != nil {
		t.Fatal(err)
	}
	if refunded != 3000 || count != 1 || actorID != "usr_admin_campus" {
		t.Fatalf("expected one refund of 3000 cents by the original admin, got %d cents, %d receipts, actor %q", refunded, count, actorID)
	}
}

func TestPartialRefundsConcurrent(t *testing.T) {
	env := newTestEnv(t)
	admin, _ := env.login(t, "admin@factory-campus.example")
	var paid int64
	if err := env.db.QueryRow(`SELECT paid_cents FROM orders WHERE id = 'ord_002'`).Scan(&paid); err != nil {
		t.Fatal(err)
	}

	post := func(key string, amount int64) int {
		return env.do(t, http.MethodPost, "/api/v1/refunds", admin,
			map[string]any{"order_id": "ord_002", "amount_cents": amount},
			map[string]string{"Idempotency-Key": key}).Code
	}
	concurrent := func(first, second string, amount int64) (int, int) {
		start := make(chan struct{})
		results := make(chan int, 2)
		for _, key := range []string{first, second} {
			go func() {
				<-start
				results <- post(key, amount)
			}()
		}
		close(start)
		return <-results, <-results
	}
	first, second := concurrent("same", "same", 1)
	if first != 200 || second != 200 {
		t.Fatalf("concurrent replay: want two successes, got %d and %d", first, second)
	}

	lastAmount := paid - 1
	first, second = concurrent("last-a", "last-b", lastAmount)
	if first != 200 && second != 200 || first != 409 && second != 409 {
		t.Fatalf("competing refunds: want 200 and 409, got %d and %d", first, second)
	}

	rec := env.do(t, http.MethodGet, "/api/v1/orders/ord_002", admin, nil, nil)
	var order billing.OrderDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &order); err != nil || rec.Code != 200 ||
		order.Status != "refunded" || order.RefundedCents != paid || order.RefundableCents != 0 {
		t.Fatalf("unexpected installment order: %d %s", rec.Code, rec.Body.String())
	}
	var cancelled, refunded int
	for _, installment := range order.Installments {
		switch installment.Status {
		case billing.InstallmentCancelled:
			cancelled++
		case billing.InstallmentRefunded:
			refunded++
		}
	}
	if cancelled != 1 || refunded != 2 {
		t.Fatalf("want 1 cancelled and 2 refunded installments, got %+v", order.Installments)
	}

	var receipts int
	if err := env.db.QueryRow(`SELECT count(*) FROM refunds WHERE order_id = 'ord_002'`).Scan(&receipts); err != nil || receipts != 2 {
		t.Fatalf("want 2 receipts, got %d (%v)", receipts, err)
	}
}
