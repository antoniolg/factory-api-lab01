package billing

import (
	"errors"
	"time"
)

const (
	PlanSingle        = "single"
	PlanInstallments3 = "installments_3"

	DiscountPercentage = "percentage"
	DiscountFixedCents = "fixed_cents"

	OrderStatusPending       = "pending"
	OrderStatusPaid          = "paid"
	OrderStatusPartiallyPaid = "partially_paid"
	OrderStatusFailed        = "failed"
	OrderStatusRefunded      = "refunded"

	InstallmentScheduled = "scheduled"
	InstallmentPaid      = "paid"
	InstallmentCancelled = "cancelled"
	InstallmentRefunded  = "refunded"
)

var (
	ErrCourseNotFound            = errors.New("course not found")
	ErrEditionNotFound           = errors.New("edition not found")
	ErrEditionUnavailable        = errors.New("edition unavailable")
	ErrAlreadyEnrolled           = errors.New("already enrolled in edition")
	ErrOrderNotFound             = errors.New("order not found")
	ErrForbidden                 = errors.New("forbidden")
	ErrCouponNotFound            = errors.New("coupon not found")
	ErrCouponInactive            = errors.New("coupon inactive")
	ErrCouponExpired             = errors.New("coupon expired")
	ErrCouponExhausted           = errors.New("coupon exhausted")
	ErrCouponMinOrderNotMet      = errors.New("coupon minimum order not met")
	ErrCouponAlreadyExists       = errors.New("coupon code already exists")
	ErrPaymentDeclined           = errors.New("payment declined")
	ErrInvalidPaymentToken       = errors.New("invalid payment token")
	ErrInstallmentNotPayable     = errors.New("installment not payable")
	ErrOrderNotRefundable        = errors.New("order not refundable")
	ErrRefundIdempotencyConflict = errors.New("refund idempotency conflict")
	ErrValidation                = errors.New("validation error")
)

type ValidationError struct {
	Message string
	Details map[string]any
}

func (e *ValidationError) Error() string { return e.Message }
func (e *ValidationError) Unwrap() error { return ErrValidation }

// PaymentDeclinedError wraps ErrPaymentDeclined with metadata returned in HTTP 402 details.
type PaymentDeclinedError struct {
	OrderID           string
	InstallmentNumber int
	GatewayCode       string
}

func (e *PaymentDeclinedError) Error() string {
	return "El pago ha sido rechazado por la pasarela simulada (tok_decline)."
}
func (e *PaymentDeclinedError) Unwrap() error { return ErrPaymentDeclined }

// Order is the canonical billing domain entity (strictly int64 cents, zero floats).
type Order struct {
	ID               string
	OrderNumber      string
	UserID           string
	CourseID         string
	EditionID        string
	CouponID         *string
	CouponCode       *string
	PaymentPlan      string // "single" | "installments_3"
	SubtotalCents    int64
	DiscountCents    int64
	SurchargeCents   int64
	TotalCents       int64
	PaidCents        int64 // Canonical field name aligned with Module 2
	RefundedCents    int64 // Canonical field name aligned with Module 2
	Currency         string
	Status           string // "pending" | "paid" | "partially_paid" | "failed" | "refunded"
	PaymentReference *string
	RefundReason     *string
	RefundedAt       *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// RefundableCents returns the remaining refundable amount in integer cents.
func (o Order) RefundableCents() int64 {
	if o.PaidCents <= o.RefundedCents {
		return 0
	}
	return o.PaidCents - o.RefundedCents
}

// CanFullRefund reports whether the order is eligible for a Día 0 full refund.
func (o Order) CanFullRefund() bool {
	return (o.Status == OrderStatusPaid || o.Status == OrderStatusPartiallyPaid) &&
		o.PaidCents > 0 && o.RefundedCents == 0
}

// CanPartiallyRefund reports whether the order has a positive refundable balance.
func (o Order) CanPartiallyRefund() bool {
	return (o.Status == OrderStatusPaid || o.Status == OrderStatusPartiallyPaid) &&
		o.RefundableCents() > 0
}

type PaymentInstallment struct {
	ID                string     `json:"id"`
	OrderID           string     `json:"order_id"`
	InstallmentNumber int        `json:"installment_number"`
	AmountCents       int64      `json:"amount_cents"`
	DueDate           string     `json:"due_date"`
	Status            string     `json:"status"`
	PaidAt            *time.Time `json:"paid_at"`
	PaymentReference  *string    `json:"payment_reference"`
}

type Coupon struct {
	ID            string     `json:"id"`
	Code          string     `json:"code"`
	Description   string     `json:"description"`
	DiscountType  string     `json:"discount_type"`
	DiscountValue int64      `json:"discount_value"`
	MinOrderCents int64      `json:"min_order_cents"`
	MaxUses       *int       `json:"max_uses"`
	CurrentUses   int        `json:"current_uses"`
	Active        bool       `json:"active"`
	ExpiresAt     *time.Time `json:"expires_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

type OrderSummary struct {
	ID              string     `json:"id"`
	OrderNumber     string     `json:"order_number"`
	UserID          string     `json:"user_id"`
	BuyerName       string     `json:"buyer_name"`
	BuyerEmail      string     `json:"buyer_email"`
	CourseID        string     `json:"course_id"`
	CourseTitle     string     `json:"course_title"`
	EditionID       string     `json:"edition_id"`
	EditionName     string     `json:"edition_name"`
	CouponCode      *string    `json:"coupon_code"`
	PaymentPlan     string     `json:"payment_plan"`
	SubtotalCents   int64      `json:"subtotal_cents"`
	DiscountCents   int64      `json:"discount_cents"`
	SurchargeCents  int64      `json:"surcharge_cents"`
	TotalCents      int64      `json:"total_cents"`
	PaidCents       int64      `json:"paid_cents"`
	RefundedCents   int64      `json:"refunded_cents"`
	RefundableCents int64      `json:"refundable_cents"`
	Currency        string     `json:"currency"`
	Status          string     `json:"status"`
	InvoiceNumber   *string    `json:"invoice_number"`
	CanFullRefund   bool       `json:"can_full_refund"`
	RefundReason    *string    `json:"refund_reason"`
	RefundedAt      *time.Time `json:"refunded_at"`
	CreatedAt       time.Time  `json:"created_at"`
}

type OrderDetail struct {
	OrderSummary
	EnrollmentID *string              `json:"enrollment_id"`
	Installments []PaymentInstallment `json:"installments"`
}

type EnrollmentSnapshot struct {
	ID                   string     `json:"id"`
	UserID               string     `json:"user_id"`
	StudentName          string     `json:"student_name"`
	CourseID             string     `json:"course_id"`
	CourseSlug           string     `json:"course_slug"`
	CourseTitle          string     `json:"course_title"`
	CourseAccent         string     `json:"course_accent"`
	EditionID            string     `json:"edition_id"`
	EditionName          string     `json:"edition_name"`
	OrderID              string     `json:"order_id"`
	Status               string     `json:"status"`
	ProgressPercent      int        `json:"progress_percent"`
	CompletedLessons     int        `json:"completed_lessons"`
	TotalLessons         int        `json:"total_lessons"`
	CertificateAvailable bool       `json:"certificate_available"`
	EnrolledAt           time.Time  `json:"enrolled_at"`
	CompletedAt          *time.Time `json:"completed_at"`
	RevokedAt            *time.Time `json:"revoked_at"`
}

type CheckoutInput struct {
	UserID       string
	CourseID     string
	EditionID    string
	PaymentPlan  string
	CouponCode   *string
	PaymentToken string
}

type CheckoutResult struct {
	Order      OrderDetail        `json:"order"`
	Enrollment EnrollmentSnapshot `json:"enrollment"`
}

type ValidateCouponInput struct {
	CourseID    string
	PaymentPlan string
	CouponCode  *string
}

type CouponValidationResult struct {
	Valid                   bool    `json:"valid"`
	CouponCode              *string `json:"coupon_code"`
	Reason                  *string `json:"reason"`
	SubtotalCents           int64   `json:"subtotal_cents"`
	DiscountCents           int64   `json:"discount_cents"`
	SurchargeCents          int64   `json:"surcharge_cents"`
	TotalCents              int64   `json:"total_cents"`
	Currency                string  `json:"currency"`
	InstallmentAmountsCents []int64 `json:"installment_amounts_cents"`
}

type CreateCouponInput struct {
	Code          string
	Description   string
	DiscountType  string
	DiscountValue int64
	MinOrderCents int64
	MaxUses       *int
	Active        *bool
	ExpiresAt     *time.Time
}

type UpdateCouponInput struct {
	Description   *string
	MinOrderCents *int64
	MaxUsesSet    bool
	MaxUses       *int
	Active        *bool
	ExpiresAtSet  bool
	ExpiresAt     *time.Time
}

type ListOrdersFilter struct {
	Status string
	UserID string
}

type PricingBreakdown struct {
	SubtotalCents           int64
	DiscountCents           int64
	SurchargeCents          int64
	TotalCents              int64
	InstallmentAmountsCents []int64
}
