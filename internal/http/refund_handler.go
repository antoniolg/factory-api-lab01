package httpapi

import (
	"net/http"
	"strings"

	"github.com/devexpert-io/factory-api/internal/billing"
)

type fullRefundHTTPRequest struct {
	Reason string `json:"reason"`
}

type partialRefundHTTPRequest struct {
	OrderID        string `json:"order_id"`
	AmountCents    *int64 `json:"amount_cents"`
	Amount         *int64 `json:"amount"`
	IdempotencyKey string `json:"idempotency_key"`
	Reason         string `json:"reason"`
}

// handleFullRefundOrder handles Día 0 full refunds only (POST /api/v1/orders/{orderId}/refund).
// Partial refunds are handled separately by handlePartialRefund (POST /api/v1/refunds).
func (s *Server) handleFullRefundOrder(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	orderID := r.PathValue("orderId")

	var req fullRefundHTTPRequest
	if err := decodeOptionalJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}

	detail, err := s.billing.Refund(r.Context(), billing.FullRefundRequest{
		OrderID: orderID,
		Reason:  req.Reason,
		ActorID: actor.UserID,
	})
	if err != nil {
		s.writeBillingError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// handlePartialRefund handles idempotent partial refunds (POST /api/v1/refunds, admin only).
func (s *Server) handlePartialRefund(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())

	var req partialRefundHTTPRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}

	amountCents := int64(0)
	if req.AmountCents != nil {
		amountCents = *req.AmountCents
	} else if req.Amount != nil {
		amountCents = *req.Amount
	}
	idempotencyKey := strings.TrimSpace(req.IdempotencyKey)
	if idempotencyKey == "" {
		idempotencyKey = strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	}

	detail, err := s.billing.PartialRefund(r.Context(), billing.PartialRefundRequest{
		OrderID:        req.OrderID,
		AmountCents:    amountCents,
		IdempotencyKey: idempotencyKey,
		Reason:         req.Reason,
		ActorID:        actor.UserID,
	})
	if err != nil {
		s.writeBillingError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}
