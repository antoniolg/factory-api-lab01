package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrRefundKeyConflict = errors.New("refund idempotency key conflict")

type PartialRefundRequest struct {
	OrderID        string
	ActorID        string
	IdempotencyKey string
	AmountCents    int64
	Reason         string
}

// PartialRefundReceipt records the balance at the time of this refund.
type PartialRefundReceipt struct {
	OrderID         string `json:"order_id"`
	AmountCents     int64  `json:"amount_cents"`
	RefundableCents int64  `json:"refundable_cents"`
}

func (s *Service) PartialRefund(ctx context.Context, req PartialRefundRequest) (*PartialRefundReceipt, error) {
	req.OrderID = strings.TrimSpace(req.OrderID)
	req.IdempotencyKey = strings.TrimSpace(req.IdempotencyKey)
	req.Reason = strings.TrimSpace(req.Reason)
	switch {
	case req.OrderID == "":
		return nil, &ValidationError{Message: "El campo order_id es obligatorio."}
	case req.AmountCents <= 0:
		return nil, &ValidationError{Message: "El campo amount_cents debe ser mayor que cero."}
	case req.IdempotencyKey == "" || utf8.RuneCountInString(req.IdempotencyKey) > 255:
		return nil, &ValidationError{Message: "La cabecera Idempotency-Key debe tener entre 1 y 255 caracteres."}
	case utf8.RuneCountInString(req.Reason) > 500:
		return nil, &ValidationError{Message: "El motivo del reembolso no puede superar los 500 caracteres."}
	}
	return s.store.partialRefund(ctx, req, s.now().UTC())
}

func (s *Store) partialRefund(ctx context.Context, req PartialRefundRequest, now time.Time) (*PartialRefundReceipt, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin partial refund tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var receipt PartialRefundReceipt
	var reason string
	err = tx.QueryRowContext(ctx, `
		SELECT order_id, amount_cents, refundable_cents, reason
		FROM refunds WHERE order_id = ? AND idempotency_key = ?
	`, req.OrderID, req.IdempotencyKey).Scan(&receipt.OrderID, &receipt.AmountCents, &receipt.RefundableCents, &reason)
	if err == nil {
		if receipt.AmountCents != req.AmountCents || reason != req.Reason {
			return nil, ErrRefundKeyConflict
		}
		return &receipt, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("load partial refund receipt: %w", err)
	}

	order, buyerName, buyerEmail, err := loadRefundOrder(ctx, tx, req.OrderID)
	if err != nil {
		return nil, err
	}
	if order.Status != OrderStatusPaid && order.Status != OrderStatusPartiallyPaid {
		return nil, ErrOrderNotRefundable
	}

	available := order.RefundableCents()
	if req.AmountCents > available {
		return nil, &ValidationError{
			Message: "El importe supera el saldo reembolsable.",
			Details: map[string]any{"refundable_cents": available},
		}
	}

	remaining := available - req.AmountCents
	nowStr := now.Format(time.RFC3339)
	if remaining == 0 {
		reason := req.Reason
		if reason == "" {
			reason = "Saldo reembolsable agotado"
		}
		if err := s.finishRefund(ctx, tx, order, buyerName, buyerEmail, reason, req.ActorID, now); err != nil {
			return nil, err
		}
	} else if _, err := tx.ExecContext(ctx, `
		UPDATE orders SET refunded_cents = refunded_cents + ?, updated_at = ? WHERE id = ?
	`, req.AmountCents, nowStr, order.ID); err != nil {
		return nil, fmt.Errorf("update partial refund balance: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO refunds (actor_id, idempotency_key, order_id, amount_cents, refundable_cents, reason, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, req.ActorID, req.IdempotencyKey, order.ID, req.AmountCents, remaining, req.Reason, nowStr); err != nil {
		return nil, fmt.Errorf("insert partial refund receipt: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit partial refund: %w", err)
	}
	return &PartialRefundReceipt{OrderID: order.ID, AmountCents: req.AmountCents, RefundableCents: remaining}, nil
}
