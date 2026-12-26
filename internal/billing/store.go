package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/devexpert-io/factory-api/internal/legacy/invoicing"
	"github.com/devexpert-io/factory-api/internal/notifications"
)

type Store struct {
	db     *sql.DB
	outbox *notifications.OutboxStore
}

func NewStore(db *sql.DB, outbox *notifications.OutboxStore) *Store {
	return &Store{db: db, outbox: outbox}
}

type checkoutCourseInfo struct {
	ID            string
	Slug          string
	Title         string
	CoverAccent   string
	PriceCents    int64
	LessonsCount  int
	EditionID     string
	EditionName   string
	EditionStatus string
	Capacity      int
	EnrolledCount int
}

type buyerInfo struct {
	ID       string
	FullName string
	Email    string
}

func (s *Store) GetCoursePrice(ctx context.Context, courseID string) (int64, error) {
	var price int64
	err := s.db.QueryRowContext(ctx, `SELECT price_cents FROM courses WHERE id = ? OR slug = ? LIMIT 1`, courseID, courseID).Scan(&price)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrCourseNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("get course price: %w", err)
	}
	return price, nil
}

func (s *Store) GetCheckoutContext(ctx context.Context, userID, courseID, editionID string) (*buyerInfo, *checkoutCourseInfo, error) {
	var buyer buyerInfo
	if err := s.db.QueryRowContext(ctx, `SELECT id, full_name, email FROM users WHERE id = ?`, userID).
		Scan(&buyer.ID, &buyer.FullName, &buyer.Email); err != nil {
		return nil, nil, fmt.Errorf("load buyer: %w", err)
	}

	var info checkoutCourseInfo
	err := s.db.QueryRowContext(ctx, `
		SELECT c.id, c.slug, c.title, c.cover_accent, c.price_cents,
		       (SELECT COUNT(*) FROM lessons l WHERE l.course_id = c.id) AS lessons_count
		FROM courses c
		WHERE c.id = ?
	`, courseID).Scan(&info.ID, &info.Slug, &info.Title, &info.CoverAccent, &info.PriceCents, &info.LessonsCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrCourseNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("load course for checkout: %w", err)
	}

	err = s.db.QueryRowContext(ctx, `
		SELECT id, name, status, capacity, enrolled_count
		FROM editions
		WHERE id = ? AND course_id = ?
	`, editionID, courseID).Scan(&info.EditionID, &info.EditionName, &info.EditionStatus, &info.Capacity, &info.EnrolledCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrEditionNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("load edition for checkout: %w", err)
	}
	return &buyer, &info, nil
}

func (s *Store) HasActiveOrCompletedEnrollment(ctx context.Context, userID, editionID string) (bool, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM enrollments
		WHERE user_id = ? AND edition_id = ? AND status IN ('active', 'completed')
	`, userID, editionID).Scan(&count); err != nil {
		return false, fmt.Errorf("check duplicate enrollment: %w", err)
	}
	return count > 0, nil
}

func (s *Store) GetCouponByCode(ctx context.Context, code string) (*Coupon, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, code, description, discount_type, discount_value, min_order_cents,
		       max_uses, current_uses, active, expires_at, created_at
		FROM coupons
		WHERE UPPER(code) = UPPER(?)
	`, code)
	return scanCouponRow(row)
}

func (s *Store) GetCouponByID(ctx context.Context, id string) (*Coupon, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, code, description, discount_type, discount_value, min_order_cents,
		       max_uses, current_uses, active, expires_at, created_at
		FROM coupons
		WHERE id = ?
	`, id)
	return scanCouponRow(row)
}

func (s *Store) ListCoupons(ctx context.Context) ([]Coupon, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, code, description, discount_type, discount_value, min_order_cents,
		       max_uses, current_uses, active, expires_at, created_at
		FROM coupons
		ORDER BY created_at DESC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list coupons: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]Coupon, 0)
	for rows.Next() {
		c, err := scanCouponRows(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *c)
	}
	return items, rows.Err()
}

func (s *Store) CreateCoupon(ctx context.Context, c *Coupon, now time.Time) error {
	activeInt := 0
	if c.Active {
		activeInt = 1
	}
	var expiresVal any = nil
	if c.ExpiresAt != nil {
		expiresVal = c.ExpiresAt.UTC().Format(time.RFC3339)
	}
	nowStr := now.UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO coupons (
			id, code, description, discount_type, discount_value, min_order_cents,
			max_uses, current_uses, active, expires_at, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?)
	`, c.ID, c.Code, c.Description, c.DiscountType, c.DiscountValue, c.MinOrderCents,
		c.MaxUses, activeInt, expiresVal, nowStr, nowStr)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrCouponAlreadyExists
		}
		return fmt.Errorf("insert coupon: %w", err)
	}
	return nil
}

func (s *Store) UpdateCoupon(ctx context.Context, couponID string, in UpdateCouponInput, now time.Time) (*Coupon, error) {
	existing, err := s.GetCouponByID(ctx, couponID)
	if err != nil {
		return nil, err
	}
	if in.Description != nil {
		existing.Description = *in.Description
	}
	if in.MinOrderCents != nil {
		existing.MinOrderCents = *in.MinOrderCents
	}
	if in.MaxUsesSet {
		existing.MaxUses = in.MaxUses
	}
	if in.Active != nil {
		existing.Active = *in.Active
	}
	if in.ExpiresAtSet {
		existing.ExpiresAt = in.ExpiresAt
	}

	activeInt := 0
	if existing.Active {
		activeInt = 1
	}
	var expiresVal any = nil
	if existing.ExpiresAt != nil {
		expiresVal = existing.ExpiresAt.UTC().Format(time.RFC3339)
	}

	_, err = s.db.ExecContext(ctx, `
		UPDATE coupons
		SET description = ?, min_order_cents = ?, max_uses = ?, active = ?, expires_at = ?, updated_at = ?
		WHERE id = ?
	`, existing.Description, existing.MinOrderCents, existing.MaxUses, activeInt, expiresVal,
		now.UTC().Format(time.RFC3339), existing.ID)
	if err != nil {
		return nil, fmt.Errorf("update coupon: %w", err)
	}
	return s.GetCouponByID(ctx, existing.ID)
}

func (s *Store) RecordFailedOrder(ctx context.Context, order *Order) error {
	nowStr := order.CreatedAt.UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO orders (
			id, order_number, user_id, course_id, edition_id, coupon_id, coupon_code,
			payment_plan, subtotal_cents, discount_cents, surcharge_cents,
			total_cents, paid_cents, refunded_cents, currency, status,
			payment_reference, refund_reason, refunded_at, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, 'EUR', 'failed', NULL, NULL, NULL, ?, ?)
	`, order.ID, order.OrderNumber, order.UserID, order.CourseID, order.EditionID,
		order.CouponID, order.CouponCode, order.PaymentPlan,
		order.SubtotalCents, order.DiscountCents, order.SurchargeCents, order.TotalCents,
		nowStr, nowStr)
	if err != nil {
		return fmt.Errorf("insert failed order: %w", err)
	}
	return nil
}

func (s *Store) CompleteCheckoutTx(
	ctx context.Context,
	buyer *buyerInfo,
	info *checkoutCourseInfo,
	order *Order,
	installmentAmounts []int64,
	paymentRef string,
	now time.Time,
) (*CheckoutResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin checkout tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Re-check duplicate enrollment inside tx
	var dupCount int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM enrollments
		WHERE user_id = ? AND edition_id = ? AND status IN ('active', 'completed')
	`, buyer.ID, info.EditionID).Scan(&dupCount); err != nil {
		return nil, fmt.Errorf("recheck enrollment: %w", err)
	}
	if dupCount > 0 {
		return nil, ErrAlreadyEnrolled
	}

	// Atomically reserve a seat in the edition
	seatRes, err := tx.ExecContext(ctx, `
		UPDATE editions
		SET enrolled_count = enrolled_count + 1
		WHERE id = ? AND status IN ('upcoming', 'active') AND enrolled_count < capacity
	`, info.EditionID)
	if err != nil {
		return nil, fmt.Errorf("reserve edition seat: %w", err)
	}
	if rows, _ := seatRes.RowsAffected(); rows == 0 {
		return nil, ErrEditionUnavailable
	}

	// Atomically consume coupon usage if applied
	if order.CouponID != nil {
		cpnRes, err := tx.ExecContext(ctx, `
			UPDATE coupons
			SET current_uses = current_uses + 1, updated_at = ?
			WHERE id = ? AND active = 1 AND (max_uses IS NULL OR current_uses < max_uses)
		`, now.UTC().Format(time.RFC3339), *order.CouponID)
		if err != nil {
			return nil, fmt.Errorf("increment coupon uses: %w", err)
		}
		if rows, _ := cpnRes.RowsAffected(); rows == 0 {
			return nil, ErrCouponExhausted
		}
	}

	nowStr := now.UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO orders (
			id, order_number, user_id, course_id, edition_id, coupon_id, coupon_code,
			payment_plan, subtotal_cents, discount_cents, surcharge_cents,
			total_cents, paid_cents, refunded_cents, currency, status,
			payment_reference, refund_reason, refunded_at, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 'EUR', ?, ?, NULL, NULL, ?, ?)
	`, order.ID, order.OrderNumber, order.UserID, order.CourseID, order.EditionID,
		order.CouponID, order.CouponCode, order.PaymentPlan,
		order.SubtotalCents, order.DiscountCents, order.SurchargeCents,
		order.TotalCents, order.PaidCents, order.Status, paymentRef, nowStr, nowStr); err != nil {
		return nil, fmt.Errorf("insert order: %w", err)
	}

	// Insert payment installments
	installments := make([]PaymentInstallment, 0, len(installmentAmounts))
	for i, amt := range installmentAmounts {
		num := i + 1
		dueDate := now.UTC().AddDate(0, 0, i*30).Format("2006-01-02")
		instID := fmt.Sprintf("inst_%s_%d", randHex(4), num)
		status := InstallmentScheduled
		var paidAtVal any = nil
		var paidAtPtr *time.Time
		var refVal any = nil
		var refPtr *string
		if num == 1 {
			status = InstallmentPaid
			paidAtVal = nowStr
			t := now.UTC().Truncate(time.Second)
			paidAtPtr = &t
			refVal = paymentRef
			r := paymentRef
			refPtr = &r
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO payment_installments (
				id, order_id, installment_number, amount_cents, due_date, status, paid_at, payment_reference
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, instID, order.ID, num, amt, dueDate, status, paidAtVal, refVal); err != nil {
			return nil, fmt.Errorf("insert installment %d: %w", num, err)
		}
		installments = append(installments, PaymentInstallment{
			ID:                instID,
			OrderID:           order.ID,
			InstallmentNumber: num,
			AmountCents:       amt,
			DueDate:           dueDate,
			Status:            status,
			PaidAt:            paidAtPtr,
			PaymentReference:  refPtr,
		})
	}

	// Auto-create active enrollment
	enrID := "enr_" + randHex(6)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO enrollments (
			id, user_id, course_id, edition_id, order_id, status,
			progress_percent, enrolled_at, completed_at, revoked_at
		) VALUES (?, ?, ?, ?, ?, 'active', 0, ?, NULL, NULL)
	`, enrID, buyer.ID, info.ID, info.EditionID, order.ID, nowStr); err != nil {
		return nil, fmt.Errorf("insert enrollment: %w", err)
	}

	// Generate sequential legacy invoice
	inv, err := invoicing.IssueInvoiceTx(ctx, tx, invoicing.IssueParams{
		OrderID:       order.ID,
		OrderNumber:   order.OrderNumber,
		CourseTitle:   info.Title,
		EditionName:   info.EditionName,
		CustomerName:  buyer.FullName,
		CustomerEmail: buyer.Email,
		TotalCents:    order.TotalCents,
		IssuedAt:      now.UTC(),
	})
	if err != nil {
		return nil, fmt.Errorf("issue legacy invoice: %w", err)
	}

	// Enqueue order.paid notification in the same transaction
	uid := buyer.ID
	_, err = s.outbox.Enqueue(ctx, tx, notifications.EnqueueInput{
		EventType:       notifications.EventOrderPaid,
		RecipientEmail:  buyer.Email,
		RecipientUserID: &uid,
		Subject:         fmt.Sprintf("Confirmación de matrícula · %s", info.Title),
		Body: fmt.Sprintf(
			"Hola %s, hemos confirmado el pago de %s del pedido %s (%s). Tu matrícula ya está activa.",
			buyer.FullName, FormatCentsES(order.PaidCents), order.OrderNumber, info.Title,
		),
		Payload: map[string]any{
			"order_id":       order.ID,
			"order_number":   order.OrderNumber,
			"enrollment_id":  enrID,
			"invoice_number": inv.InvoiceNumber,
			"paid_cents":     order.PaidCents,
			"total_cents":    order.TotalCents,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("enqueue order.paid notification: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit checkout tx: %w", err)
	}

	invNum := inv.InvoiceNumber
	enrIDPtr := enrID
	detail := OrderDetail{
		OrderSummary: OrderSummary{
			ID:              order.ID,
			OrderNumber:     order.OrderNumber,
			UserID:          order.UserID,
			BuyerName:       buyer.FullName,
			BuyerEmail:      buyer.Email,
			CourseID:        info.ID,
			CourseTitle:     info.Title,
			EditionID:       info.EditionID,
			EditionName:     info.EditionName,
			CouponCode:      order.CouponCode,
			PaymentPlan:     order.PaymentPlan,
			SubtotalCents:   order.SubtotalCents,
			DiscountCents:   order.DiscountCents,
			SurchargeCents:  order.SurchargeCents,
			TotalCents:      order.TotalCents,
			PaidCents:       order.PaidCents,
			RefundedCents:   0,
			RefundableCents: order.PaidCents,
			Currency:        "EUR",
			Status:          order.Status,
			InvoiceNumber:   &invNum,
			CanFullRefund:   order.CanFullRefund(),
			CreatedAt:       order.CreatedAt,
		},
		EnrollmentID: &enrIDPtr,
		Installments: installments,
	}

	enrollment := EnrollmentSnapshot{
		ID:                   enrID,
		UserID:               buyer.ID,
		StudentName:          buyer.FullName,
		CourseID:             info.ID,
		CourseSlug:           info.Slug,
		CourseTitle:          info.Title,
		CourseAccent:         info.CoverAccent,
		EditionID:            info.EditionID,
		EditionName:          info.EditionName,
		OrderID:              order.ID,
		Status:               "active",
		ProgressPercent:      0,
		CompletedLessons:     0,
		TotalLessons:         info.LessonsCount,
		CertificateAvailable: false,
		EnrolledAt:           now.UTC().Truncate(time.Second),
	}

	return &CheckoutResult{
		Order:      detail,
		Enrollment: enrollment,
	}, nil
}

func (s *Store) ListOrders(ctx context.Context, actorID, actorRole string, filter ListOrdersFilter) ([]OrderSummary, error) {
	var conds []string
	var args []any

	if actorRole != "admin" {
		conds = append(conds, "o.user_id = ?")
		args = append(args, actorID)
	} else if v := strings.TrimSpace(filter.UserID); v != "" {
		conds = append(conds, "o.user_id = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(filter.Status); v != "" {
		conds = append(conds, "o.status = ?")
		args = append(args, v)
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT o.id, o.order_number, o.user_id, u.full_name, u.email,
		       o.course_id, c.title, o.edition_id, ed.name, o.coupon_code,
		       o.payment_plan, o.subtotal_cents, o.discount_cents, o.surcharge_cents,
		       o.total_cents, o.paid_cents, o.refunded_cents, o.currency, o.status,
		       li.invoice_number, o.refund_reason, o.refunded_at, o.created_at
		FROM orders o
		JOIN users u ON u.id = o.user_id
		JOIN courses c ON c.id = o.course_id
		JOIN editions ed ON ed.id = o.edition_id
		LEFT JOIN legacy_invoices li ON li.order_id = o.id
		%s
		ORDER BY o.created_at DESC, o.id DESC
	`, where), args...)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]OrderSummary, 0)
	for rows.Next() {
		item, err := scanOrderSummaryRows(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetOrderDetail(ctx context.Context, orderID string) (*OrderDetail, error) {
	var summary OrderSummary
	var couponCode, invNum, refundReason, refundedAtStr, enrollmentID sql.NullString
	var createdStr string

	err := s.db.QueryRowContext(ctx, `
		SELECT o.id, o.order_number, o.user_id, u.full_name, u.email,
		       o.course_id, c.title, o.edition_id, ed.name, o.coupon_code,
		       o.payment_plan, o.subtotal_cents, o.discount_cents, o.surcharge_cents,
		       o.total_cents, o.paid_cents, o.refunded_cents, o.currency, o.status,
		       li.invoice_number, o.refund_reason, o.refunded_at, o.created_at,
		       e.id
		FROM orders o
		JOIN users u ON u.id = o.user_id
		JOIN courses c ON c.id = o.course_id
		JOIN editions ed ON ed.id = o.edition_id
		LEFT JOIN legacy_invoices li ON li.order_id = o.id
		LEFT JOIN enrollments e ON e.order_id = o.id
		WHERE o.id = ?
	`, orderID).Scan(
		&summary.ID, &summary.OrderNumber, &summary.UserID, &summary.BuyerName, &summary.BuyerEmail,
		&summary.CourseID, &summary.CourseTitle, &summary.EditionID, &summary.EditionName, &couponCode,
		&summary.PaymentPlan, &summary.SubtotalCents, &summary.DiscountCents, &summary.SurchargeCents,
		&summary.TotalCents, &summary.PaidCents, &summary.RefundedCents, &summary.Currency, &summary.Status,
		&invNum, &refundReason, &refundedAtStr, &createdStr,
		&enrollmentID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrOrderNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get order detail: %w", err)
	}

	populateOrderSummaryNullables(&summary, couponCode, invNum, refundReason, refundedAtStr, createdStr)

	instRows, err := s.db.QueryContext(ctx, `
		SELECT id, order_id, installment_number, amount_cents, due_date, status, paid_at, payment_reference
		FROM payment_installments
		WHERE order_id = ?
		ORDER BY installment_number ASC
	`, orderID)
	if err != nil {
		return nil, fmt.Errorf("list order installments: %w", err)
	}
	defer func() { _ = instRows.Close() }()

	installments := make([]PaymentInstallment, 0)
	for instRows.Next() {
		var inst PaymentInstallment
		var paidStr, payRef sql.NullString
		if err := instRows.Scan(
			&inst.ID, &inst.OrderID, &inst.InstallmentNumber, &inst.AmountCents,
			&inst.DueDate, &inst.Status, &paidStr, &payRef,
		); err != nil {
			return nil, fmt.Errorf("scan installment: %w", err)
		}
		if paidStr.Valid && paidStr.String != "" {
			if t, err := time.Parse(time.RFC3339, paidStr.String); err == nil {
				inst.PaidAt = &t
			}
		}
		if payRef.Valid && payRef.String != "" {
			v := payRef.String
			inst.PaymentReference = &v
		}
		installments = append(installments, inst)
	}
	if err := instRows.Err(); err != nil {
		return nil, err
	}

	var enrPtr *string
	if enrollmentID.Valid && enrollmentID.String != "" {
		v := enrollmentID.String
		enrPtr = &v
	}

	return &OrderDetail{
		OrderSummary: summary,
		EnrollmentID: enrPtr,
		Installments: installments,
	}, nil
}

func (s *Store) PayInstallmentTx(ctx context.Context, orderID string, installmentNumber int, paymentRef string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin pay installment tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var orderStatus, orderNumber, userID, buyerName, buyerEmail string
	var totalCents, paidCents int64
	err = tx.QueryRowContext(ctx, `
		SELECT o.status, o.order_number, o.user_id, u.full_name, u.email, o.total_cents, o.paid_cents
		FROM orders o
		JOIN users u ON u.id = o.user_id
		WHERE o.id = ?
	`, orderID).Scan(&orderStatus, &orderNumber, &userID, &buyerName, &buyerEmail, &totalCents, &paidCents)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrOrderNotFound
	}
	if err != nil {
		return fmt.Errorf("load order for installment: %w", err)
	}
	if orderStatus != OrderStatusPartiallyPaid {
		return ErrInstallmentNotPayable
	}

	var instID, instStatus string
	var amountCents int64
	err = tx.QueryRowContext(ctx, `
		SELECT id, status, amount_cents
		FROM payment_installments
		WHERE order_id = ? AND installment_number = ?
	`, orderID, installmentNumber).Scan(&instID, &instStatus, &amountCents)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInstallmentNotPayable
	}
	if err != nil {
		return fmt.Errorf("load installment: %w", err)
	}
	if instStatus != InstallmentScheduled {
		return ErrInstallmentNotPayable
	}

	nowStr := now.UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx, `
		UPDATE payment_installments
		SET status = 'paid', paid_at = ?, payment_reference = ?
		WHERE id = ? AND status = 'scheduled'
	`, nowStr, paymentRef, instID); err != nil {
		return fmt.Errorf("mark installment paid: %w", err)
	}

	newPaid := paidCents + amountCents
	newStatus := OrderStatusPartiallyPaid
	if newPaid >= totalCents {
		newStatus = OrderStatusPaid
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE orders
		SET paid_cents = ?, status = ?, updated_at = ?
		WHERE id = ?
	`, newPaid, newStatus, nowStr, orderID); err != nil {
		return fmt.Errorf("update order paid_cents: %w", err)
	}

	uid := userID
	_, err = s.outbox.Enqueue(ctx, tx, notifications.EnqueueInput{
		EventType:       notifications.EventInstallmentPaid,
		RecipientEmail:  buyerEmail,
		RecipientUserID: &uid,
		Subject:         fmt.Sprintf("Pago de cuota %d confirmado · %s", installmentNumber, orderNumber),
		Body: fmt.Sprintf(
			"Hola %s, hemos confirmado el cobro de la cuota %d (%s) del pedido %s. Total abonado: %s de %s.",
			buyerName, installmentNumber, FormatCentsES(amountCents), orderNumber, FormatCentsES(newPaid), FormatCentsES(totalCents),
		),
		Payload: map[string]any{
			"order_id":           orderID,
			"order_number":       orderNumber,
			"installment_number": installmentNumber,
			"amount_cents":       amountCents,
			"paid_cents":         newPaid,
			"total_cents":        totalCents,
		},
	})
	if err != nil {
		return fmt.Errorf("enqueue installment.paid: %w", err)
	}

	return tx.Commit()
}

// FullRefund executes an atomic full refund in SQLite:
// 1. Order status -> refunded, refunded_cents = paid_cents
// 2. Paid installments -> refunded; scheduled -> cancelled
// 3. Linked enrollment -> revoked; editions.enrolled_count = max(0, enrolled_count - 1)
// 4. Outbox -> order.refunded event
func (s *Store) FullRefund(ctx context.Context, orderID, reason, actorID string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin full refund tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var order Order
	var buyerName, buyerEmail string
	err = tx.QueryRowContext(ctx, `
		SELECT o.id, o.order_number, o.user_id, o.edition_id, o.paid_cents, o.refunded_cents, o.status,
		       u.full_name, u.email
		FROM orders o
		JOIN users u ON u.id = o.user_id
		WHERE o.id = ?
	`, orderID).Scan(
		&order.ID, &order.OrderNumber, &order.UserID, &order.EditionID,
		&order.PaidCents, &order.RefundedCents, &order.Status,
		&buyerName, &buyerEmail,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrOrderNotFound
	}
	if err != nil {
		return fmt.Errorf("load order for refund: %w", err)
	}

	if !order.CanFullRefund() {
		return ErrOrderNotRefundable
	}

	nowStr := now.UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx, `
		UPDATE orders
		SET status = 'refunded', refunded_cents = paid_cents, refund_reason = ?, refunded_at = ?, updated_at = ?
		WHERE id = ?
	`, reason, nowStr, nowStr, order.ID); err != nil {
		return fmt.Errorf("update order refunded: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE payment_installments SET status = 'refunded' WHERE order_id = ? AND status = 'paid'
	`, order.ID); err != nil {
		return fmt.Errorf("mark paid installments refunded: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE payment_installments SET status = 'cancelled' WHERE order_id = ? AND status = 'scheduled'
	`, order.ID); err != nil {
		return fmt.Errorf("cancel scheduled installments: %w", err)
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE enrollments
		SET status = 'revoked', revoked_at = ?
		WHERE order_id = ? AND status != 'revoked'
	`, nowStr, order.ID)
	if err != nil {
		return fmt.Errorf("revoke enrollment: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected > 0 {
		if _, err := tx.ExecContext(ctx, `
			UPDATE editions
			SET enrolled_count = MAX(0, enrolled_count - 1)
			WHERE id = ?
		`, order.EditionID); err != nil {
			return fmt.Errorf("decrement edition enrolled_count: %w", err)
		}
	}

	uid := order.UserID
	_, err = s.outbox.Enqueue(ctx, tx, notifications.EnqueueInput{
		EventType:       notifications.EventOrderRefunded,
		RecipientEmail:  buyerEmail,
		RecipientUserID: &uid,
		Subject:         fmt.Sprintf("Reembolso confirmado · Pedido %s", order.OrderNumber),
		Body: fmt.Sprintf(
			"Hola %s, hemos procesado el reembolso total de %s correspondiente al pedido %s. Motivo: %s. La matrícula asociada ha sido revocada.",
			buyerName, FormatCentsES(order.PaidCents), order.OrderNumber, reason,
		),
		Payload: map[string]any{
			"order_id":       order.ID,
			"order_number":   order.OrderNumber,
			"refunded_cents": order.PaidCents,
			"reason":         reason,
			"actor_id":       actorID,
		},
	})
	if err != nil {
		return fmt.Errorf("enqueue order.refunded: %w", err)
	}

	return tx.Commit()
}

// PartialRefund executes an atomic, idempotent partial refund in SQLite.
// Idempotency is scoped to (order_id, idempotency_key). Replaying the same
// key and amount is a no-op; replaying the key with another amount conflicts.
func (s *Store) PartialRefund(ctx context.Context, orderID string, amountCents int64, idempotencyKey, reason, actorID string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin partial refund tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var existingAmount int64
	err = tx.QueryRowContext(ctx, `
		SELECT amount_cents FROM refunds
		WHERE order_id = ? AND idempotency_key = ?
	`, orderID, idempotencyKey).Scan(&existingAmount)
	if err == nil {
		if existingAmount != amountCents {
			return ErrRefundIdempotencyConflict
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("load idempotent refund: %w", err)
	}

	var order Order
	var buyerName, buyerEmail string
	err = tx.QueryRowContext(ctx, `
		SELECT o.id, o.order_number, o.user_id, o.edition_id, o.paid_cents, o.refunded_cents, o.status,
		       u.full_name, u.email
		FROM orders o
		JOIN users u ON u.id = o.user_id
		WHERE o.id = ?
	`, orderID).Scan(
		&order.ID, &order.OrderNumber, &order.UserID, &order.EditionID,
		&order.PaidCents, &order.RefundedCents, &order.Status,
		&buyerName, &buyerEmail,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrOrderNotFound
	}
	if err != nil {
		return fmt.Errorf("load order for partial refund: %w", err)
	}

	if !order.CanPartiallyRefund() {
		return ErrOrderNotRefundable
	}
	refundable := order.RefundableCents()
	if amountCents > refundable {
		return &ValidationError{
			Message: "El importe del reembolso supera el saldo reembolsable.",
			Details: map[string]any{
				"refundable_cents":       refundable,
				"requested_amount_cents": amountCents,
			},
		}
	}

	nowStr := now.UTC().Format(time.RFC3339)
	refundID := "ref_" + randHex(6)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO refunds (id, order_id, amount_cents, idempotency_key, reason, actor_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, refundID, order.ID, amountCents, idempotencyKey, reason, actorID, nowStr); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrRefundIdempotencyConflict
		}
		return fmt.Errorf("insert refund: %w", err)
	}

	newRefunded := order.RefundedCents + amountCents
	exhausted := newRefunded >= order.PaidCents
	if exhausted {
		if _, err := tx.ExecContext(ctx, `
			UPDATE orders
			SET status = 'refunded', refunded_cents = ?, refund_reason = ?, refunded_at = ?, updated_at = ?
			WHERE id = ?
		`, newRefunded, reason, nowStr, nowStr, order.ID); err != nil {
			return fmt.Errorf("update fully refunded order: %w", err)
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE payment_installments SET status = 'refunded' WHERE order_id = ? AND status = 'paid'
		`, order.ID); err != nil {
			return fmt.Errorf("mark paid installments refunded: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE payment_installments SET status = 'cancelled' WHERE order_id = ? AND status = 'scheduled'
		`, order.ID); err != nil {
			return fmt.Errorf("cancel scheduled installments: %w", err)
		}

		res, err := tx.ExecContext(ctx, `
			UPDATE enrollments
			SET status = 'revoked', revoked_at = ?
			WHERE order_id = ? AND status != 'revoked'
		`, nowStr, order.ID)
		if err != nil {
			return fmt.Errorf("revoke enrollment: %w", err)
		}
		if affected, _ := res.RowsAffected(); affected > 0 {
			if _, err := tx.ExecContext(ctx, `
				UPDATE editions
				SET enrolled_count = MAX(0, enrolled_count - 1)
				WHERE id = ?
			`, order.EditionID); err != nil {
				return fmt.Errorf("decrement edition enrolled_count: %w", err)
			}
		}
	} else {
		if _, err := tx.ExecContext(ctx, `
			UPDATE orders
			SET refunded_cents = ?, updated_at = ?
			WHERE id = ?
		`, newRefunded, nowStr, order.ID); err != nil {
			return fmt.Errorf("update partially refunded order: %w", err)
		}
	}

	remaining := order.PaidCents - newRefunded
	if remaining < 0 {
		remaining = 0
	}
	uid := order.UserID
	subject := fmt.Sprintf("Reembolso parcial confirmado · Pedido %s", order.OrderNumber)
	body := fmt.Sprintf(
		"Hola %s, hemos procesado un reembolso parcial de %s correspondiente al pedido %s. Importe reembolsado total: %s. Saldo reembolsable restante: %s. Motivo: %s.",
		buyerName, FormatCentsES(amountCents), order.OrderNumber, FormatCentsES(newRefunded), FormatCentsES(remaining), reason,
	)
	if exhausted {
		subject = fmt.Sprintf("Reembolso confirmado · Pedido %s", order.OrderNumber)
		body = fmt.Sprintf(
			"Hola %s, hemos procesado el reembolso total de %s correspondiente al pedido %s. Motivo: %s. La matrícula asociada ha sido revocada.",
			buyerName, FormatCentsES(newRefunded), order.OrderNumber, reason,
		)
	}
	_, err = s.outbox.Enqueue(ctx, tx, notifications.EnqueueInput{
		EventType:       notifications.EventOrderRefunded,
		RecipientEmail:  buyerEmail,
		RecipientUserID: &uid,
		Subject:         subject,
		Body:            body,
		Payload: map[string]any{
			"order_id":         order.ID,
			"order_number":     order.OrderNumber,
			"refund_id":        refundID,
			"amount_cents":     amountCents,
			"refunded_cents":   newRefunded,
			"refundable_cents": remaining,
			"partial":          !exhausted,
			"idempotency_key":  idempotencyKey,
			"reason":           reason,
			"actor_id":         actorID,
		},
	})
	if err != nil {
		return fmt.Errorf("enqueue partial order.refunded: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit partial refund tx: %w", err)
	}
	return nil
}

func (s *Store) NextOrderNumber(ctx context.Context, now time.Time) (string, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders`).Scan(&count); err != nil {
		return "", fmt.Errorf("count orders for number: %w", err)
	}
	year := now.UTC().Year()
	for seq := count + 1; ; seq++ {
		candidate := fmt.Sprintf("FC-ORD-%04d-%04d", year, seq)
		var exists int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders WHERE order_number = ?`, candidate).Scan(&exists); err != nil {
			return "", fmt.Errorf("check order number uniqueness: %w", err)
		}
		if exists == 0 {
			return candidate, nil
		}
	}
}

func scanCouponRow(row *sql.Row) (*Coupon, error) {
	var c Coupon
	var maxUses sql.NullInt64
	var activeInt int
	var expiresStr sql.NullString
	var createdStr string
	err := row.Scan(
		&c.ID, &c.Code, &c.Description, &c.DiscountType, &c.DiscountValue,
		&c.MinOrderCents, &maxUses, &c.CurrentUses, &activeInt, &expiresStr, &createdStr,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCouponNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan coupon: %w", err)
	}
	hydrateCoupon(&c, maxUses, activeInt, expiresStr, createdStr)
	return &c, nil
}

func scanCouponRows(rows *sql.Rows) (*Coupon, error) {
	var c Coupon
	var maxUses sql.NullInt64
	var activeInt int
	var expiresStr sql.NullString
	var createdStr string
	if err := rows.Scan(
		&c.ID, &c.Code, &c.Description, &c.DiscountType, &c.DiscountValue,
		&c.MinOrderCents, &maxUses, &c.CurrentUses, &activeInt, &expiresStr, &createdStr,
	); err != nil {
		return nil, fmt.Errorf("scan coupon row: %w", err)
	}
	hydrateCoupon(&c, maxUses, activeInt, expiresStr, createdStr)
	return &c, nil
}

func hydrateCoupon(c *Coupon, maxUses sql.NullInt64, activeInt int, expiresStr sql.NullString, createdStr string) {
	if maxUses.Valid {
		v := int(maxUses.Int64)
		c.MaxUses = &v
	}
	c.Active = activeInt == 1
	if expiresStr.Valid && expiresStr.String != "" {
		if t, err := time.Parse(time.RFC3339, expiresStr.String); err == nil {
			c.ExpiresAt = &t
		}
	}
	c.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
}

func scanOrderSummaryRows(rows *sql.Rows) (OrderSummary, error) {
	var summary OrderSummary
	var couponCode, invNum, refundReason, refundedAtStr sql.NullString
	var createdStr string
	if err := rows.Scan(
		&summary.ID, &summary.OrderNumber, &summary.UserID, &summary.BuyerName, &summary.BuyerEmail,
		&summary.CourseID, &summary.CourseTitle, &summary.EditionID, &summary.EditionName, &couponCode,
		&summary.PaymentPlan, &summary.SubtotalCents, &summary.DiscountCents, &summary.SurchargeCents,
		&summary.TotalCents, &summary.PaidCents, &summary.RefundedCents, &summary.Currency, &summary.Status,
		&invNum, &refundReason, &refundedAtStr, &createdStr,
	); err != nil {
		return OrderSummary{}, fmt.Errorf("scan order summary: %w", err)
	}
	populateOrderSummaryNullables(&summary, couponCode, invNum, refundReason, refundedAtStr, createdStr)
	return summary, nil
}

func populateOrderSummaryNullables(summary *OrderSummary, couponCode, invNum, refundReason, refundedAtStr sql.NullString, createdStr string) {
	if couponCode.Valid && couponCode.String != "" {
		v := couponCode.String
		summary.CouponCode = &v
	}
	if invNum.Valid && invNum.String != "" {
		v := invNum.String
		summary.InvoiceNumber = &v
	}
	if refundReason.Valid && refundReason.String != "" {
		v := refundReason.String
		summary.RefundReason = &v
	}
	if refundedAtStr.Valid && refundedAtStr.String != "" {
		if t, err := time.Parse(time.RFC3339, refundedAtStr.String); err == nil {
			summary.RefundedAt = &t
		}
	}
	summary.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
	o := Order{
		PaidCents:     summary.PaidCents,
		RefundedCents: summary.RefundedCents,
		Status:        summary.Status,
	}
	summary.RefundableCents = o.RefundableCents()
	summary.CanFullRefund = o.CanFullRefund()
}
