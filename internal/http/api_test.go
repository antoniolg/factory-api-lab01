package httpapi_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/devexpert-io/factory-api/internal/auth"
	"github.com/devexpert-io/factory-api/internal/billing"
	"github.com/devexpert-io/factory-api/internal/catalog"
	"github.com/devexpert-io/factory-api/internal/db"
	httpapi "github.com/devexpert-io/factory-api/internal/http"
	"github.com/devexpert-io/factory-api/internal/learning"
	"github.com/devexpert-io/factory-api/internal/notifications"
	"github.com/devexpert-io/factory-api/internal/observability"
	"github.com/devexpert-io/factory-api/internal/support"
	"golang.org/x/crypto/bcrypt"
)

type testEnv struct {
	server *httpapi.Server
	logs   *bytes.Buffer
	conn   *sql.DB
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("db.Migrate: %v", err)
	}
	if err := db.Seed(ctx, conn, db.SeedOptions{BcryptCost: bcrypt.MinCost}); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}

	var logBuf bytes.Buffer
	logger, err := observability.NewLogger("srv_test_run001", &logBuf, "")
	if err != nil {
		t.Fatalf("NewLogger: %v", err)
	}

	fixedNow := func() time.Time { return time.Date(2027, 2, 22, 18, 0, 0, 0, time.UTC) }
	outbox := notifications.NewOutboxStore(conn)

	srv := httpapi.NewServer(httpapi.Dependencies{
		DB: conn,
		Auth: auth.NewService(auth.NewStore(conn), auth.Config{
			JWTSecret:  "integration-test-secret",
			BcryptCost: bcrypt.MinCost,
			Now:        fixedNow,
		}),
		Catalog:  catalog.NewService(catalog.NewStore(conn)),
		Learning: learning.NewService(learning.NewStore(conn)),
		Billing:  billing.NewService(billing.NewStore(conn, outbox), billing.NewSimulatedGateway(), fixedNow),
		Support:  support.NewService(support.NewStore(conn, outbox)),
		Outbox:   outbox,
		Logger:   logger,
	})

	return &testEnv{server: srv, logs: &logBuf, conn: conn}
}

func (e *testEnv) do(t *testing.T, method, path, token string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		bodyReader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, bodyReader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.server.ServeHTTP(rec, req)
	return rec
}

func (e *testEnv) login(t *testing.T, email string) (string, string) {
	t.Helper()
	rec := e.do(t, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email":    email,
		"password": db.DemoPassword,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s failed: status=%d body=%s", email, rec.Code, rec.Body.String())
	}
	var resp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode login: %v", err)
	}
	return resp.AccessToken, resp.RefreshToken
}

func TestHealthCORSAndObservabilityJSONL(t *testing.T) {
	env := newTestEnv(t)

	t.Run("healthz_and_jsonl_schema", func(t *testing.T) {
		rec := env.do(t, http.MethodGet, "/healthz", "", nil, map[string]string{
			"X-Request-Id": "req_custom_health_01",
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("X-Request-Id"); got != "req_custom_health_01" {
			t.Errorf("expected echoed X-Request-Id, got %q", got)
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode healthz: %v", err)
		}
		if payload["status"] != "ok" || payload["db"] != "ok" || payload["version"] != httpapi.ServiceVersion {
			t.Fatalf("unexpected healthz payload: %+v", payload)
		}

		lines := strings.Split(strings.TrimSpace(env.logs.String()), "\n")
		var entry map[string]any
		if err := json.Unmarshal([]byte(lines[len(lines)-1]), &entry); err != nil {
			t.Fatalf("parse jsonl: %v", err)
		}
		if entry["schemaVersion"] != float64(1) || entry["requestId"] != "req_custom_health_01" || entry["route"] != "/healthz" || entry["actorId"] != "anonymous" {
			t.Fatalf("unexpected JSONL entry: %+v", entry)
		}
	})

	t.Run("cors_preflight_web_and_mobile_origins", func(t *testing.T) {
		for _, origin := range []string{"http://localhost:5173", "http://localhost:8081"} {
			rec := env.do(t, http.MethodOptions, "/api/v1/courses", "", nil, map[string]string{
				"Origin": origin,
			})
			if rec.Code != http.StatusNoContent {
				t.Errorf("origin %s: expected 204, got %d", origin, rec.Code)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != origin {
				t.Errorf("origin %s: got ACAO %q", origin, got)
			}
		}
	})

	t.Run("partial_refunds_endpoint_validates_body_and_logs_route", func(t *testing.T) {
		adminTok, _ := env.login(t, "admin@factory-campus.example")
		env.logs.Reset()
		rec := env.do(t, http.MethodPost, "/api/v1/refunds", adminTok, map[string]any{}, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid partial refund body, got %d: %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(env.logs.String(), `"route":"/api/v1/refunds"`) {
			t.Fatalf("expected JSONL log to record /api/v1/refunds, got: %s", env.logs.String())
		}
	})
}

func TestAuthEndpointsEndToEnd(t *testing.T) {
	env := newTestEnv(t)

	t.Run("register_me_refresh_logout", func(t *testing.T) {
		rec := env.do(t, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
			"email":     "lucia.dev@example.com",
			"password":  "CampusPassword2027!",
			"full_name": "Lucía Morales Torres",
		}, nil)
		if rec.Code != http.StatusCreated {
			t.Fatalf("register expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		var reg struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
			TokenType    string `json:"token_type"`
			ExpiresIn    int64  `json:"expires_in"`
			User         struct {
				ID    string `json:"id"`
				Email string `json:"email"`
				Role  string `json:"role"`
			} `json:"user"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &reg)
		if reg.TokenType != "Bearer" || reg.ExpiresIn != 3600 || reg.User.Role != "student" {
			t.Fatalf("unexpected register response: %+v", reg)
		}

		// Duplicate registration -> 409
		dupRec := env.do(t, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
			"email":     "lucia.dev@example.com",
			"password":  "CampusPassword2027!",
			"full_name": "Lucía",
		}, nil)
		if dupRec.Code != http.StatusConflict {
			t.Fatalf("expected 409 on duplicate email, got %d", dupRec.Code)
		}

		// GET /auth/me
		meRec := env.do(t, http.MethodGet, "/api/v1/auth/me", reg.AccessToken, nil, nil)
		if meRec.Code != http.StatusOK || !strings.Contains(meRec.Body.String(), "Lucía Morales Torres") {
			t.Fatalf("GET /auth/me failed: %d %s", meRec.Code, meRec.Body.String())
		}

		// Refresh rotates token
		refRec := env.do(t, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
			"refresh_token": reg.RefreshToken,
		}, nil)
		if refRec.Code != http.StatusOK {
			t.Fatalf("refresh failed: %d %s", refRec.Code, refRec.Body.String())
		}
		var rotated struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
		}
		_ = json.Unmarshal(refRec.Body.Bytes(), &rotated)

		// Replay old token -> 401
		replayRec := env.do(t, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
			"refresh_token": reg.RefreshToken,
		}, nil)
		if replayRec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 on refresh token replay, got %d", replayRec.Code)
		}

		// Logout revokes new token -> 204
		outRec := env.do(t, http.MethodPost, "/api/v1/auth/logout", rotated.AccessToken, map[string]string{
			"refresh_token": rotated.RefreshToken,
		}, nil)
		if outRec.Code != http.StatusNoContent {
			t.Fatalf("expected 204 on logout, got %d: %s", outRec.Code, outRec.Body.String())
		}

		// Refresh after logout -> 401
		afterLogout := env.do(t, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
			"refresh_token": rotated.RefreshToken,
		}, nil)
		if afterLogout.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 after logout, got %d", afterLogout.Code)
		}
	})

	t.Run("unauthenticated_me_returns_401_error_envelope", func(t *testing.T) {
		rec := env.do(t, http.MethodGet, "/api/v1/auth/me", "", nil, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
		var errResp httpapi.ErrorResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
		if errResp.Error.Code != "unauthorized" || errResp.Error.Message == "" {
			t.Fatalf("unexpected error envelope: %+v", errResp)
		}
	})
}

func TestCatalogAndAdminCourseEndpoints(t *testing.T) {
	env := newTestEnv(t)
	anaTok, _ := env.login(t, "ana.test@example.com")
	adminTok, _ := env.login(t, "admin@factory-campus.example")

	t.Run("public_list_and_filters", func(t *testing.T) {
		rec := env.do(t, http.MethodGet, "/api/v1/courses", "", nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var list struct {
			Items []catalog.CourseSummary `json:"items"`
			Total int                     `json:"total"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &list)
		if list.Total != 6 || len(list.Items) != 6 {
			t.Fatalf("expected 6 courses, got total=%d len=%d", list.Total, len(list.Items))
		}

		recQ := env.do(t, http.MethodGet, "/api/v1/courses?category=Backend&level=intermediate&q=Go", "", nil, nil)
		_ = json.Unmarshal(recQ.Body.Bytes(), &list)
		if list.Total != 1 || list.Items[0].Slug != "arquitectura-apis-go" {
			t.Fatalf("unexpected filtered list: %+v", list)
		}
	})

	t.Run("detail_by_slug_preview_vs_enrolled", func(t *testing.T) {
		recAnon := env.do(t, http.MethodGet, "/api/v1/courses/arquitectura-apis-go", "", nil, nil)
		if recAnon.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", recAnon.Code)
		}
		var detail catalog.CourseDetail
		_ = json.Unmarshal(recAnon.Body.Bytes(), &detail)
		if detail.Modules[0].Lessons[0].ContentMarkdown == nil || detail.Modules[0].Lessons[1].ContentMarkdown != nil {
			t.Fatalf("anonymous preview visibility broken")
		}

		recAna := env.do(t, http.MethodGet, "/api/v1/courses/crs_go_backend", anaTok, nil, nil)
		_ = json.Unmarshal(recAna.Body.Bytes(), &detail)
		if detail.Modules[0].Lessons[1].ContentMarkdown == nil {
			t.Fatalf("enrolled student should see full markdown")
		}
	})

	t.Run("student_blocked_from_admin_course_crud", func(t *testing.T) {
		rec := env.do(t, http.MethodPost, "/api/v1/admin/courses", anaTok, map[string]any{
			"slug": "forbidden-course",
		}, nil)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for student, got %d", rec.Code)
		}
	})

	t.Run("admin_course_and_edition_lifecycle", func(t *testing.T) {
		// Create
		recCreate := env.do(t, http.MethodPost, "/api/v1/admin/courses", adminTok, map[string]any{
			"slug":           "arquitectura-hexagonal-practica",
			"title":          "Arquitectura Hexagonal Práctica",
			"subtitle":       "Puertos y adaptadores",
			"description":    "Curso práctico",
			"level":          "advanced",
			"category":       "Backend",
			"instructor_id":  "usr_instructor_nino",
			"price_cents":    54900,
			"duration_hours": 30,
		}, nil)
		if recCreate.Code != http.StatusCreated {
			t.Fatalf("create course failed: %d %s", recCreate.Code, recCreate.Body.String())
		}
		var created catalog.CourseSummary
		_ = json.Unmarshal(recCreate.Body.Bytes(), &created)

		// Update
		recUpd := env.do(t, http.MethodPut, "/api/v1/admin/courses/"+created.ID, adminTok, map[string]any{
			"title":          "Arquitectura Hexagonal Editada",
			"subtitle":       "Puertos y adaptadores",
			"description":    "Curso actualizado",
			"level":          "advanced",
			"category":       "Backend",
			"instructor_id":  "usr_instructor_nino",
			"price_cents":    59900,
			"duration_hours": 32,
			"published":      true,
		}, nil)
		if recUpd.Code != http.StatusOK {
			t.Fatalf("update course failed: %d %s", recUpd.Code, recUpd.Body.String())
		}

		// Create edition
		recEd := env.do(t, http.MethodPost, "/api/v1/admin/courses/"+created.ID+"/editions", adminTok, map[string]any{
			"code":       "HEX-2027-01",
			"name":       "Edición Otoño 2027",
			"start_date": "2027-09-15",
			"end_date":   "2027-11-15",
			"capacity":   40,
			"status":     "upcoming",
		}, nil)
		if recEd.Code != http.StatusCreated {
			t.Fatalf("create edition failed: %d %s", recEd.Code, recEd.Body.String())
		}

		// Delete unused course succeeds (204), used course fails (409)
		recDelUsed := env.do(t, http.MethodDelete, "/api/v1/admin/courses/crs_go_backend", adminTok, nil, nil)
		if recDelUsed.Code != http.StatusConflict {
			t.Fatalf("expected 409 deleting course with orders, got %d", recDelUsed.Code)
		}
		recDel := env.do(t, http.MethodDelete, "/api/v1/admin/courses/"+created.ID, adminTok, nil, nil)
		if recDel.Code != http.StatusNoContent {
			t.Fatalf("expected 204 deleting unused course, got %d", recDel.Code)
		}
	})
}

func TestBillingCheckoutInstallmentsRefundAndInvoiceE2E(t *testing.T) {
	env := newTestEnv(t)
	anaTok, _ := env.login(t, "ana.test@example.com")
	sofiaTok, _ := env.login(t, "sofia.nunez@example.com")
	adminTok, _ := env.login(t, "admin@factory-campus.example")

	t.Run("validate_coupon_preview", func(t *testing.T) {
		rec := env.do(t, http.MethodPost, "/api/v1/coupons/validate", anaTok, map[string]any{
			"course_id":    "crs_react_ts",
			"payment_plan": "installments_3",
			"coupon_code":  "CAMPUS20",
		}, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("validateCoupon expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var res billing.CouponValidationResult
		_ = json.Unmarshal(rec.Body.Bytes(), &res)
		if !res.Valid || res.DiscountCents != 8980 || res.SurchargeCents != 1796 || res.TotalCents != 37716 {
			t.Fatalf("unexpected coupon validation: %+v", res)
		}
	})

	t.Run("checkout_declined_returns_402_with_order_id", func(t *testing.T) {
		rec := env.do(t, http.MethodPost, "/api/v1/orders/checkout", anaTok, map[string]any{
			"course_id":     "crs_react_ts",
			"edition_id":    "ed_react_2027_q1",
			"payment_plan":  "installments_3",
			"coupon_code":   "CAMPUS20",
			"payment_token": "tok_decline",
		}, nil)
		if rec.Code != http.StatusPaymentRequired {
			t.Fatalf("expected 402, got %d: %s", rec.Code, rec.Body.String())
		}
		var errResp httpapi.ErrorResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
		if errResp.Error.Code != "payment_declined" || errResp.Error.Details["order_id"] == "" {
			t.Fatalf("unexpected 402 payload: %+v", errResp)
		}
	})

	t.Run("checkout_expired_coupon_returns_400_coupon_expired", func(t *testing.T) {
		rec := env.do(t, http.MethodPost, "/api/v1/orders/checkout", anaTok, map[string]any{
			"course_id":     "crs_react_ts",
			"edition_id":    "ed_react_2027_q1",
			"payment_plan":  "single",
			"coupon_code":   "VERANO2025",
			"payment_token": "tok_ok",
		}, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
		var errResp httpapi.ErrorResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
		if errResp.Error.Code != "coupon_expired" {
			t.Fatalf("expected code coupon_expired, got %q", errResp.Error.Code)
		}
	})

	t.Run("checkout_with_coupon_and_3_installments", func(t *testing.T) {
		rec := env.do(t, http.MethodPost, "/api/v1/orders/checkout", anaTok, map[string]any{
			"course_id":     "crs_react_ts",
			"edition_id":    "ed_react_2027_q1",
			"payment_plan":  "installments_3",
			"coupon_code":   "CAMPUS20",
			"payment_token": "tok_ok",
		}, nil)
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		var res billing.CheckoutResult
		_ = json.Unmarshal(rec.Body.Bytes(), &res)
		if res.Order.TotalCents != 37716 || res.Order.PaidCents != 12572 || res.Order.Status != "partially_paid" {
			t.Fatalf("unexpected checkout order: %+v", res.Order)
		}
		if res.Enrollment.Status != "active" || res.Enrollment.CourseID != "crs_react_ts" {
			t.Fatalf("unexpected checkout enrollment: %+v", res.Enrollment)
		}

		// Legacy invoice available immediately
		invRec := env.do(t, http.MethodGet, "/api/v1/orders/"+res.Order.ID+"/invoice", anaTok, nil, nil)
		if invRec.Code != http.StatusOK || !strings.Contains(invRec.Body.String(), "377,16 EUR") {
			t.Fatalf("unexpected checkout invoice: %d %s", invRec.Code, invRec.Body.String())
		}
	})

	t.Run("pay_scheduled_installment_3_on_ord_002", func(t *testing.T) {
		rec := env.do(t, http.MethodPost, "/api/v1/orders/ord_002/installments/3/pay", anaTok, map[string]string{
			"payment_token": "tok_ok",
		}, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var detail billing.OrderDetail
		_ = json.Unmarshal(rec.Body.Bytes(), &detail)
		if detail.Status != "paid" || detail.PaidCents != 50316 {
			t.Fatalf("expected ord_002 paid=50316, got %+v", detail)
		}
	})

	t.Run("seeded_legacy_invoice_ord_001_and_ownership_guard", func(t *testing.T) {
		// Sofía cannot read Ana's invoice
		forbRec := env.do(t, http.MethodGet, "/api/v1/orders/ord_001/invoice", sofiaTok, nil, nil)
		if forbRec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for Sofía on ord_001 invoice, got %d", forbRec.Code)
		}

		rec := env.do(t, http.MethodGet, "/api/v1/orders/ord_001/invoice", anaTok, nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		body := rec.Body.String()
		for _, must := range []string{"FC-2027-000001", "412,40 EUR", "86,60 EUR", "499,00 EUR", "Ana García López"} {
			if !strings.Contains(body, must) {
				t.Errorf("invoice missing %q:\n%s", must, body)
			}
		}
	})

	t.Run("admin_full_refund_ord_001_and_outbox_audit", func(t *testing.T) {
		// Student cannot refund
		forb := env.do(t, http.MethodPost, "/api/v1/orders/ord_001/refund", anaTok, map[string]string{"reason": "test"}, nil)
		if forb.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for student refund, got %d", forb.Code)
		}

		// Admin full refund with empty body (requestBody optional in OpenAPI)
		rec := env.do(t, http.MethodPost, "/api/v1/orders/ord_001/refund", adminTok, nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 on full refund, got %d: %s", rec.Code, rec.Body.String())
		}
		var refunded billing.OrderDetail
		_ = json.Unmarshal(rec.Body.Bytes(), &refunded)
		if refunded.Status != "refunded" || refunded.RefundedCents != 49900 || refunded.RefundableCents != 0 {
			t.Fatalf("unexpected refunded order: %+v", refunded)
		}

		// Verify enrollment enr_001 is now revoked
		enrRec := env.do(t, http.MethodGet, "/api/v1/enrollments/enr_001", anaTok, nil, nil)
		var enr learning.EnrollmentDetail
		_ = json.Unmarshal(enrRec.Body.Bytes(), &enr)
		if enr.Status != "revoked" {
			t.Fatalf("expected enr_001 status=revoked after refund, got %q", enr.Status)
		}

		// Verify outbox contains order.refunded event
		outboxRec := env.do(t, http.MethodGet, "/api/v1/admin/outbox?event_type=order.refunded", adminTok, nil, nil)
		if outboxRec.Code != http.StatusOK {
			t.Fatalf("GET /admin/outbox failed: %d", outboxRec.Code)
		}
		var outboxResp struct {
			Items []notifications.Notification `json:"items"`
			Total int                          `json:"total"`
		}
		_ = json.Unmarshal(outboxRec.Body.Bytes(), &outboxResp)
		if outboxResp.Total < 2 {
			t.Fatalf("expected >= 2 order.refunded events in outbox, got %d", outboxResp.Total)
		}
	})

	t.Run("admin_coupons_crud_and_list_orders", func(t *testing.T) {
		listRec := env.do(t, http.MethodGet, "/api/v1/admin/coupons", adminTok, nil, nil)
		if listRec.Code != http.StatusOK {
			t.Fatalf("listCoupons expected 200, got %d", listRec.Code)
		}

		createRec := env.do(t, http.MethodPost, "/api/v1/admin/coupons", adminTok, map[string]any{
			"code":            "PRIMAVERA15",
			"description":     "Descuento de primavera 15%",
			"discount_type":   "percentage",
			"discount_value":  15,
			"min_order_cents": 20000,
			"max_uses":        50,
		}, nil)
		if createRec.Code != http.StatusCreated {
			t.Fatalf("createCoupon failed: %d %s", createRec.Code, createRec.Body.String())
		}
		var cpn billing.Coupon
		_ = json.Unmarshal(createRec.Body.Bytes(), &cpn)

		patchRec := env.do(t, http.MethodPatch, "/api/v1/admin/coupons/"+cpn.ID, adminTok, map[string]any{
			"active": false,
		}, nil)
		if patchRec.Code != http.StatusOK {
			t.Fatalf("patchCoupon failed: %d %s", patchRec.Code, patchRec.Body.String())
		}

		ordersRec := env.do(t, http.MethodGet, "/api/v1/orders?user_id=usr_student_sofia", adminTok, nil, nil)
		if ordersRec.Code != http.StatusOK {
			t.Fatalf("admin listOrders failed: %d", ordersRec.Code)
		}
		var ordersResp struct {
			Items []billing.OrderSummary `json:"items"`
			Total int                    `json:"total"`
		}
		_ = json.Unmarshal(ordersRec.Body.Bytes(), &ordersResp)
		if ordersResp.Total != 1 || ordersResp.Items[0].ID != "ord_004" {
			t.Fatalf("expected 1 order for sofia (ord_004), got %+v", ordersResp)
		}

		detailRec := env.do(t, http.MethodGet, "/api/v1/orders/ord_004", sofiaTok, nil, nil)
		if detailRec.Code != http.StatusOK {
			t.Fatalf("sofia getOrderDetail ord_004 failed: %d", detailRec.Code)
		}
	})
}

func insertHTTPTestPaidOrder(t *testing.T, conn *sql.DB, id, orderNumber, userID, courseID, editionID string, paidCents int64) {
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
		t.Fatalf("insert HTTP test order %s: %v", id, err)
	}
}

func TestPartialRefundEndpointsHTTP(t *testing.T) {
	env := newTestEnv(t)
	anaTok, _ := env.login(t, "ana.test@example.com")
	adminTok, _ := env.login(t, "admin@factory-campus.example")

	if _, err := env.conn.ExecContext(context.Background(), `
		INSERT INTO users (
			id, email, password_hash, full_name, role, avatar_initials, is_active, created_at, updated_at
		)
		SELECT 'usr_admin_two', 'admin2@factory-campus.example', password_hash,
		       'Elena Vidal Segunda', 'admin', 'ES', 1, created_at, updated_at
		FROM users WHERE id = 'usr_admin_campus'
	`); err != nil {
		t.Fatalf("insert second admin: %v", err)
	}
	admin2Tok, _ := env.login(t, "admin2@factory-campus.example")

	insertHTTPTestPaidOrder(t, env.conn, "ord_http_100", "FC-ORD-2027-1100", "usr_student_ana", "crs_go_backend", "ed_go_2027_q1", 10000)
	insertHTTPTestPaidOrder(t, env.conn, "ord_http_200", "FC-ORD-2027-1200", "usr_student_sofia", "crs_sql_perf", "ed_sql_2027_q1", 5000)

	t.Run("admin_required", func(t *testing.T) {
		anon := env.do(t, http.MethodPost, "/api/v1/refunds", "", map[string]any{
			"order_id":        "ord_http_100",
			"amount_cents":    3000,
			"idempotency_key": "auth-key",
		}, nil)
		if anon.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 anonymously, got %d", anon.Code)
		}
		student := env.do(t, http.MethodPost, "/api/v1/refunds", anaTok, map[string]any{
			"order_id":        "ord_http_100",
			"amount_cents":    3000,
			"idempotency_key": "auth-key",
		}, nil)
		if student.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for student, got %d", student.Code)
		}
	})

	var firstRefund billing.OrderDetail
	t.Run("thirty_euros_leaves_seventy_refundable", func(t *testing.T) {
		rec := env.do(t, http.MethodPost, "/api/v1/refunds", adminTok, map[string]any{
			"order_id":        "ord_http_100",
			"amount_cents":    3000,
			"idempotency_key": "http-key-1",
			"reason":          "Devolución parcial acordada",
		}, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &firstRefund); err != nil {
			t.Fatalf("decode partial refund: %v", err)
		}
		if firstRefund.RefundedCents != 3000 || firstRefund.RefundableCents != 7000 || firstRefund.Status != billing.OrderStatusPaid {
			t.Fatalf("unexpected partial refund: %+v", firstRefund.OrderSummary)
		}
	})

	t.Run("same_key_same_amount_by_second_admin_is_idempotent", func(t *testing.T) {
		rec := env.do(t, http.MethodPost, "/api/v1/refunds", admin2Tok, map[string]any{
			"order_id":        "ord_http_100",
			"amount_cents":    3000,
			"idempotency_key": "http-key-1",
		}, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 idempotent replay, got %d: %s", rec.Code, rec.Body.String())
		}
		var detail billing.OrderDetail
		_ = json.Unmarshal(rec.Body.Bytes(), &detail)
		if detail.RefundedCents != 3000 || detail.RefundableCents != 7000 {
			t.Fatalf("idempotent replay duplicated refund: %+v", detail.OrderSummary)
		}
		var count int
		_ = env.conn.QueryRowContext(context.Background(), `
			SELECT COUNT(*) FROM refunds WHERE order_id = 'ord_http_100' AND idempotency_key = 'http-key-1'
		`).Scan(&count)
		if count != 1 {
			t.Fatalf("expected 1 refund row, got %d", count)
		}
	})

	t.Run("same_key_different_amount_returns_409", func(t *testing.T) {
		rec := env.do(t, http.MethodPost, "/api/v1/refunds", adminTok, map[string]any{
			"order_id":        "ord_http_100",
			"amount_cents":    2000,
			"idempotency_key": "http-key-1",
		}, nil)
		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
		}
		var errResp httpapi.ErrorResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
		if errResp.Error.Code != "idempotency_conflict" {
			t.Fatalf("expected idempotency_conflict, got %q", errResp.Error.Code)
		}
	})

	t.Run("invalid_amounts_return_400", func(t *testing.T) {
		for _, amount := range []int64{-100, 0, 7001} {
			rec := env.do(t, http.MethodPost, "/api/v1/refunds", adminTok, map[string]any{
				"order_id":        "ord_http_100",
				"amount_cents":    amount,
				"idempotency_key": "invalid-http-amount",
			}, nil)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("amount %d: expected 400, got %d: %s", amount, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("same_key_usable_on_another_order", func(t *testing.T) {
		rec := env.do(t, http.MethodPost, "/api/v1/refunds", adminTok, map[string]any{
			"order_id":        "ord_http_200",
			"amount_cents":    3000,
			"idempotency_key": "http-key-1",
		}, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 on different order, got %d: %s", rec.Code, rec.Body.String())
		}
		var detail billing.OrderDetail
		_ = json.Unmarshal(rec.Body.Bytes(), &detail)
		if detail.RefundedCents != 3000 || detail.RefundableCents != 2000 {
			t.Fatalf("unexpected state for second order: %+v", detail.OrderSummary)
		}
	})

	t.Run("exhausting_remaining_balance_marks_order_refunded", func(t *testing.T) {
		rec := env.do(t, http.MethodPost, "/api/v1/refunds", adminTok, map[string]any{
			"order_id":        "ord_http_100",
			"amount_cents":    7000,
			"idempotency_key": "http-key-2",
		}, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var detail billing.OrderDetail
		_ = json.Unmarshal(rec.Body.Bytes(), &detail)
		if detail.RefundedCents != 10000 || detail.RefundableCents != 0 || detail.Status != billing.OrderStatusRefunded {
			t.Fatalf("unexpected exhausted order: %+v", detail.OrderSummary)
		}
	})

	t.Run("missing_order_returns_404", func(t *testing.T) {
		rec := env.do(t, http.MethodPost, "/api/v1/refunds", adminTok, map[string]any{
			"order_id":        "ord_does_not_exist",
			"amount_cents":    100,
			"idempotency_key": "missing-order-key",
		}, nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestLearningProgressAndUTF8CertificatesHTTP(t *testing.T) {
	env := newTestEnv(t)
	anaTok, _ := env.login(t, "ana.test@example.com")
	sofiaTok, _ := env.login(t, "sofia.nunez@example.com")

	t.Run("sofia_downloads_utf8_html_and_text_certificate", func(t *testing.T) {
		htmlRec := env.do(t, http.MethodGet, "/api/v1/enrollments/enr_004/certificate?format=html", sofiaTok, nil, nil)
		if htmlRec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", htmlRec.Code, htmlRec.Body.String())
		}
		if !strings.Contains(htmlRec.Header().Get("Content-Type"), "text/html; charset=utf-8") {
			t.Errorf("unexpected Content-Type: %q", htmlRec.Header().Get("Content-Type"))
		}
		if !strings.Contains(htmlRec.Body.String(), "Sofía Núñez Álvarez") {
			t.Errorf("UTF-8 Spanish name corrupted in HTML certificate")
		}

		txtRec := env.do(t, http.MethodGet, "/api/v1/enrollments/enr_004/certificate?format=text", sofiaTok, nil, nil)
		if txtRec.Code != http.StatusOK || !strings.Contains(txtRec.Body.String(), "Sofía Núñez Álvarez") {
			t.Fatalf("UTF-8 text certificate failed: %d", txtRec.Code)
		}
	})

	t.Run("ana_completes_remaining_lessons_and_unlocks_certificate", func(t *testing.T) {
		// List enrollments
		listRec := env.do(t, http.MethodGet, "/api/v1/enrollments", anaTok, nil, nil)
		if listRec.Code != http.StatusOK {
			t.Fatalf("listEnrollments failed: %d", listRec.Code)
		}

		// Certificate blocked at 78%
		blocked := env.do(t, http.MethodGet, "/api/v1/enrollments/enr_001/certificate", anaTok, nil, nil)
		if blocked.Code != http.StatusConflict {
			t.Fatalf("expected 409 before 100%%, got %d", blocked.Code)
		}

		// Complete lessons 3_2 and 3_3
		for _, lid := range []string{"les_go_3_2", "les_go_3_3"} {
			r := env.do(t, http.MethodPut, "/api/v1/enrollments/enr_001/lessons/"+lid+"/progress", anaTok, map[string]bool{
				"completed": true,
			}, nil)
			if r.Code != http.StatusOK {
				t.Fatalf("update progress %s failed: %d %s", lid, r.Code, r.Body.String())
			}
		}

		// Certificate now available
		certRec := env.do(t, http.MethodGet, "/api/v1/enrollments/enr_001/certificate", anaTok, nil, nil)
		if certRec.Code != http.StatusOK || !strings.Contains(certRec.Body.String(), "Ana García López") {
			t.Fatalf("expected unlocked certificate, got %d", certRec.Code)
		}
	})
}

func TestSupportTicketsFlowHTTP(t *testing.T) {
	env := newTestEnv(t)
	anaTok, _ := env.login(t, "ana.test@example.com")
	ninoTok, _ := env.login(t, "nino.test@example.com")
	adminTok, _ := env.login(t, "admin@factory-campus.example")

	// Ana opens ticket linked to ord_002
	createRec := env.do(t, http.MethodPost, "/api/v1/tickets", anaTok, map[string]any{
		"subject":  "Duda con la factura de la tercera cuota",
		"category": "billing",
		"priority": "high",
		"order_id": "ord_002",
		"message":  "Hola, ¿se emite un recibo nuevo al pagar la tercera cuota?",
	}, nil)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("createTicket failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var created support.TicketDetail
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)

	// Student cannot PATCH ticket status -> 403
	forbPatch := env.do(t, http.MethodPatch, "/api/v1/tickets/"+created.ID, anaTok, map[string]string{
		"status": "resolved",
	}, nil)
	if forbPatch.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for student PATCH ticket, got %d", forbPatch.Code)
	}

	// Instructor Nino replies -> ticket moves open -> in_progress
	replyRec := env.do(t, http.MethodPost, "/api/v1/tickets/"+created.ID+"/messages", ninoTok, map[string]string{
		"body": "La factura simplificada ya recoge el total desde el alta del pedido.",
	}, nil)
	if replyRec.Code != http.StatusCreated {
		t.Fatalf("staff reply failed: %d %s", replyRec.Code, replyRec.Body.String())
	}

	// Check detail shows in_progress and 2 messages
	detailRec := env.do(t, http.MethodGet, "/api/v1/tickets/"+created.ID, anaTok, nil, nil)
	var detail support.TicketDetail
	_ = json.Unmarshal(detailRec.Body.Bytes(), &detail)
	if detail.Status != "in_progress" || len(detail.Messages) != 2 {
		t.Fatalf("expected in_progress with 2 messages, got %+v", detail)
	}

	// Admin resolves ticket
	resRec := env.do(t, http.MethodPatch, "/api/v1/tickets/"+created.ID, adminTok, map[string]string{
		"status": "resolved",
	}, nil)
	if resRec.Code != http.StatusOK {
		t.Fatalf("admin resolve ticket failed: %d %s", resRec.Code, resRec.Body.String())
	}

	// List tickets works with filters
	listRec := env.do(t, http.MethodGet, "/api/v1/tickets?status=resolved", adminTok, nil, nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list tickets failed: %d", listRec.Code)
	}
}

func TestRBACMatrixAndEdgeCasesHTTP(t *testing.T) {
	env := newTestEnv(t)
	anaTok, _ := env.login(t, "ana.test@example.com")
	ninoTok, _ := env.login(t, "nino.test@example.com")
	adminTok, _ := env.login(t, "admin@factory-campus.example")

	rbacCases := []struct {
		name   string
		method string
		path   string
		token  string
		want   int
	}{
		{"anon_orders", http.MethodGet, "/api/v1/orders", "", http.StatusUnauthorized},
		{"anon_enrollments", http.MethodGet, "/api/v1/enrollments", "", http.StatusUnauthorized},
		{"anon_tickets", http.MethodGet, "/api/v1/tickets", "", http.StatusUnauthorized},
		{"anon_outbox", http.MethodGet, "/api/v1/admin/outbox", "", http.StatusUnauthorized},
		{"student_admin_coupons", http.MethodGet, "/api/v1/admin/coupons", anaTok, http.StatusForbidden},
		{"student_admin_outbox", http.MethodGet, "/api/v1/admin/outbox", anaTok, http.StatusForbidden},
		{"instructor_admin_coupons", http.MethodGet, "/api/v1/admin/coupons", ninoTok, http.StatusForbidden},
		{"instructor_admin_refund", http.MethodPost, "/api/v1/orders/ord_001/refund", ninoTok, http.StatusForbidden},
		{"instructor_admin_outbox", http.MethodGet, "/api/v1/admin/outbox", ninoTok, http.StatusForbidden},
		{"admin_outbox_ok", http.MethodGet, "/api/v1/admin/outbox?limit=10&offset=0", adminTok, http.StatusOK},
		{"admin_outbox_bad_limit", http.MethodGet, "/api/v1/admin/outbox?limit=999", adminTok, http.StatusBadRequest},
		{"admin_outbox_bad_offset", http.MethodGet, "/api/v1/admin/outbox?offset=-1", adminTok, http.StatusBadRequest},
	}

	for _, tc := range rbacCases {
		t.Run(tc.name, func(t *testing.T) {
			rec := env.do(t, tc.method, tc.path, tc.token, nil, nil)
			if rec.Code != tc.want {
				t.Fatalf("%s %s: got status %d, want %d (body=%s)", tc.method, tc.path, rec.Code, tc.want, rec.Body.String())
			}
		})
	}

	couponCheckoutErrors := []struct {
		name     string
		courseID string
		edID     string
		code     string
		wantCode string
	}{
		{"not_found", "crs_react_ts", "ed_react_2027_q1", "NOEXISTE99", "coupon_not_found"},
		{"expired", "crs_react_ts", "ed_react_2027_q1", "VERANO2025", "coupon_expired"},
		{"exhausted", "crs_react_ts", "ed_react_2027_q1", "LANZAMIENTO10", "coupon_exhausted"},
		{"min_order", "crs_sql_perf", "ed_sql_2027_q1", "BIENVENIDA50", "coupon_min_order_not_met"},
	}

	for _, tc := range couponCheckoutErrors {
		t.Run("checkout_"+tc.name, func(t *testing.T) {
			rec := env.do(t, http.MethodPost, "/api/v1/orders/checkout", anaTok, map[string]any{
				"course_id":     tc.courseID,
				"edition_id":    tc.edID,
				"payment_plan":  "single",
				"coupon_code":   tc.code,
				"payment_token": "tok_ok",
			}, nil)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
			var errResp httpapi.ErrorResponse
			_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
			if errResp.Error.Code != tc.wantCode {
				t.Fatalf("expected error code %q, got %q", tc.wantCode, errResp.Error.Code)
			}
		})
	}

	t.Run("pay_installment_decline_and_validation", func(t *testing.T) {
		badNum := env.do(t, http.MethodPost, "/api/v1/orders/ord_002/installments/9/pay", anaTok, map[string]string{
			"payment_token": "tok_ok",
		}, nil)
		if badNum.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for installment 9, got %d", badNum.Code)
		}

		declined := env.do(t, http.MethodPost, "/api/v1/orders/ord_002/installments/3/pay", anaTok, map[string]string{
			"payment_token": "tok_decline",
		}, nil)
		if declined.Code != http.StatusPaymentRequired {
			t.Fatalf("expected 402 for tok_decline on installment, got %d", declined.Code)
		}

		invalidTok := env.do(t, http.MethodPost, "/api/v1/orders/ord_002/installments/3/pay", anaTok, map[string]string{
			"payment_token": "tok_bogus",
		}, nil)
		if invalidTok.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid token, got %d", invalidTok.Code)
		}
	})

	t.Run("certificate_invalid_format_returns_400", func(t *testing.T) {
		sofiaTok, _ := env.login(t, "sofia.nunez@example.com")
		rec := env.do(t, http.MethodGet, "/api/v1/enrollments/enr_004/certificate?format=pdf", sofiaTok, nil, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for unsupported format=pdf, got %d", rec.Code)
		}
	})
}
