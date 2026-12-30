package httpapi

import (
	"errors"
	"net/http"

	"github.com/devexpert-io/factory-api/internal/billing"
)

type fullRefundHTTPRequest struct {
	Reason string `json:"reason"`
}

// handleFullRefundOrder handles Día 0 full refunds only (POST /api/v1/orders/{orderId}/refund).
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

type partialRefundHTTPRequest struct {
	OrderID     string `json:"order_id"`
	AmountCents int64  `json:"amount_cents"`
	Reason      string `json:"reason"`
}

func (s *Server) handlePartialRefund(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	var req partialRefundHTTPRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}

	receipt, err := s.billing.PartialRefund(r.Context(), billing.PartialRefundRequest{
		OrderID:        req.OrderID,
		ActorID:        actor.UserID,
		IdempotencyKey: r.Header.Get("Idempotency-Key"),
		AmountCents:    req.AmountCents,
		Reason:         req.Reason,
	})
	if errors.Is(err, billing.ErrRefundKeyConflict) {
		writeError(w, r, http.StatusConflict, "idempotency_key_conflict", "La clave de idempotencia ya se utilizó para otro reembolso.", nil)
		return
	}
	if err != nil {
		s.writeBillingError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, receipt)
}
