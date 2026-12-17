package httpapi

import (
	"net/http"

	"github.com/devexpert-io/factory-api/internal/billing"
)

type fullRefundHTTPRequest struct {
	Reason string `json:"reason"`
}

// handleFullRefundOrder handles Día 0 full refunds only (POST /api/v1/orders/{orderId}/refund).
// Partial refunds (POST /api/v1/refunds) are intentionally reserved for AI Factory Module 1.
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
