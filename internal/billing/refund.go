package billing

import (
	"context"
	"strings"
	"unicode/utf8"
)

// FullRefundRequest holds parameters for a Día 0 full order refund.
type FullRefundRequest struct {
	OrderID string
	Reason  string
	ActorID string
}

// Refund processes an order refund.
// On Día 0 it always delegates to FullRefund; Module 1 evolves this seam into partial refunds.
func (s *Service) Refund(ctx context.Context, req FullRefundRequest) (*OrderDetail, error) {
	return s.FullRefund(ctx, req)
}

// FullRefund executes an atomic full refund on a paid or partially paid order,
// revoking the linked enrollment and enqueueing an order.refunded outbox event.
func (s *Service) FullRefund(ctx context.Context, req FullRefundRequest) (*OrderDetail, error) {
	reason := strings.TrimSpace(req.Reason)
	if utf8.RuneCountInString(reason) > 500 {
		return nil, &ValidationError{Message: "El motivo del reembolso no puede superar los 500 caracteres."}
	}
	if reason == "" {
		reason = "Reembolso total procesado por administración"
	}

	if err := s.store.FullRefund(ctx, req.OrderID, reason, req.ActorID, s.now().UTC()); err != nil {
		return nil, err
	}
	return s.store.GetOrderDetail(ctx, req.OrderID)
}
