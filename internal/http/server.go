package httpapi

import (
	"database/sql"
	"net/http"
	"time"

	"github.com/devexpert-io/factory-api/internal/auth"
	"github.com/devexpert-io/factory-api/internal/billing"
	"github.com/devexpert-io/factory-api/internal/catalog"
	"github.com/devexpert-io/factory-api/internal/learning"
	"github.com/devexpert-io/factory-api/internal/notifications"
	"github.com/devexpert-io/factory-api/internal/observability"
	"github.com/devexpert-io/factory-api/internal/support"
)

const ServiceVersion = "1.0.0-day0"

// DefaultCORSOrigins matches the Día 0 specification for factory-web (:5173) and factory-mobile Web (:8081).
var DefaultCORSOrigins = []string{
	"http://localhost:5173",
	"http://127.0.0.1:5173",
	"http://localhost:8081",
	"http://127.0.0.1:8081",
}

// Dependencies aggregates all domain services wired into the HTTP server.
type Dependencies struct {
	DB          *sql.DB
	Auth        *auth.Service
	Catalog     *catalog.Service
	Learning    *learning.Service
	Billing     *billing.Service
	Support     *support.Service
	Outbox      *notifications.OutboxStore
	Logger      *observability.Logger
	CORSOrigins []string
}

// Server exposes the 32 REST endpoints defined in openapi.yaml.
type Server struct {
	db          *sql.DB
	auth        *auth.Service
	catalog     *catalog.Service
	learning    *learning.Service
	billing     *billing.Service
	support     *support.Service
	outbox      *notifications.OutboxStore
	logger      *observability.Logger
	corsOrigins []string
	handler     http.Handler
}

// NewServer constructs the HTTP server and registers all 32 operations across 28 routes.
func NewServer(deps Dependencies) *Server {
	origins := deps.CORSOrigins
	if len(origins) == 0 {
		origins = DefaultCORSOrigins
	}
	s := &Server{
		db:          deps.DB,
		auth:        deps.Auth,
		catalog:     deps.Catalog,
		learning:    deps.Learning,
		billing:     deps.Billing,
		support:     deps.Support,
		outbox:      deps.Outbox,
		logger:      deps.Logger,
		corsOrigins: origins,
	}

	mux := http.NewServeMux()

	// 1. System
	mux.HandleFunc("GET /healthz", s.handleHealth)

	// 2-6. Auth
	mux.HandleFunc("POST /api/v1/auth/register", s.handleRegister)
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/refresh", s.handleRefresh)
	mux.HandleFunc("POST /api/v1/auth/logout", s.requireAuth(s.handleLogout))
	mux.HandleFunc("GET /api/v1/auth/me", s.requireAuth(s.handleMe))

	// 7-12. Catalog & Admin Catalog
	mux.HandleFunc("GET /api/v1/courses", s.optionalAuth(s.handleListCourses))
	mux.HandleFunc("GET /api/v1/courses/{courseId}", s.optionalAuth(s.handleGetCourseDetail))
	mux.HandleFunc("POST /api/v1/admin/courses", s.requireRoles([]string{auth.RoleAdmin}, s.handleCreateCourse))
	mux.HandleFunc("PUT /api/v1/admin/courses/{courseId}", s.requireRoles([]string{auth.RoleAdmin}, s.handleUpdateCourse))
	mux.HandleFunc("DELETE /api/v1/admin/courses/{courseId}", s.requireRoles([]string{auth.RoleAdmin}, s.handleDeleteCourse))
	mux.HandleFunc("POST /api/v1/admin/courses/{courseId}/editions", s.requireRoles([]string{auth.RoleAdmin}, s.handleCreateCourseEdition))

	// 13-16. Learning
	mux.HandleFunc("GET /api/v1/enrollments", s.requireAuth(s.handleListEnrollments))
	mux.HandleFunc("GET /api/v1/enrollments/{enrollmentId}", s.requireAuth(s.handleGetEnrollmentDetail))
	mux.HandleFunc("PUT /api/v1/enrollments/{enrollmentId}/lessons/{lessonId}/progress", s.requireAuth(s.handleUpdateLessonProgress))
	mux.HandleFunc("GET /api/v1/enrollments/{enrollmentId}/certificate", s.requireAuth(s.handleDownloadCertificate))

	// 17-24. Coupons & Billing
	mux.HandleFunc("POST /api/v1/coupons/validate", s.requireAuth(s.handleValidateCoupon))
	mux.HandleFunc("GET /api/v1/admin/coupons", s.requireRoles([]string{auth.RoleAdmin}, s.handleListCoupons))
	mux.HandleFunc("POST /api/v1/admin/coupons", s.requireRoles([]string{auth.RoleAdmin}, s.handleCreateCoupon))
	mux.HandleFunc("PATCH /api/v1/admin/coupons/{couponId}", s.requireRoles([]string{auth.RoleAdmin}, s.handleUpdateCoupon))
	mux.HandleFunc("POST /api/v1/orders/checkout", s.requireAuth(s.handleCheckoutOrder))
	mux.HandleFunc("GET /api/v1/orders", s.requireAuth(s.handleListOrders))
	mux.HandleFunc("GET /api/v1/orders/{orderId}", s.requireAuth(s.handleGetOrderDetail))
	mux.HandleFunc("POST /api/v1/orders/{orderId}/installments/{installmentNumber}/pay", s.requireAuth(s.handlePayInstallment))

	// 25. Refunds (full refund preserved; partial refunds with idempotency key)
	mux.HandleFunc("POST /api/v1/orders/{orderId}/refund", s.requireRoles([]string{auth.RoleAdmin}, s.handleFullRefundOrder))
	mux.HandleFunc("POST /api/v1/refunds", s.requireRoles([]string{auth.RoleAdmin}, s.handlePartialRefund))

	// 26. Legacy Invoicing
	mux.HandleFunc("GET /api/v1/orders/{orderId}/invoice", s.requireAuth(s.handleGetOrderInvoice))

	// 27-31. Support
	mux.HandleFunc("GET /api/v1/tickets", s.requireAuth(s.handleListTickets))
	mux.HandleFunc("POST /api/v1/tickets", s.requireAuth(s.handleCreateTicket))
	mux.HandleFunc("GET /api/v1/tickets/{ticketId}", s.requireAuth(s.handleGetTicketDetail))
	mux.HandleFunc("POST /api/v1/tickets/{ticketId}/messages", s.requireAuth(s.handleCreateTicketMessage))
	mux.HandleFunc("PATCH /api/v1/tickets/{ticketId}", s.requireRoles([]string{auth.RoleInstructor, auth.RoleAdmin}, s.handleUpdateTicket))

	// 32. Admin Notifications Outbox
	mux.HandleFunc("GET /api/v1/admin/outbox", s.requireRoles([]string{auth.RoleAdmin}, s.handleListOutboxNotifications))

	// Explicit JSON 404 fallback for unmatched API paths
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, http.StatusNotFound, "not_found", "Ruta no encontrada.", nil)
	})

	s.handler = s.withCORS(s.withObservability(mux))
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	dbState := "ok"
	status := "ok"
	code := http.StatusOK
	if err := s.db.PingContext(r.Context()); err != nil {
		dbState = "error"
		status = "degraded"
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]any{
		"status":  status,
		"version": ServiceVersion,
		"db":      dbState,
		"time":    time.Now().UTC().Format(time.RFC3339),
	})
}
