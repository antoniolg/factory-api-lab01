package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/devexpert-io/factory-api/internal/billing"
	"github.com/devexpert-io/factory-api/internal/legacy/invoicing"
)

func (s *Server) handleGetOrderInvoice(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	orderID := r.PathValue("orderId")

	order, err := s.billing.GetOrderDetail(r.Context(), orderID, actor.UserID, actor.Role)
	if err != nil {
		s.writeBillingError(w, r, err)
		return
	}
	if order.Status != billing.OrderStatusPaid &&
		order.Status != billing.OrderStatusPartiallyPaid &&
		order.Status != billing.OrderStatusRefunded {
		writeError(w, r, http.StatusConflict, "invoice_not_available", "La factura solo está disponible para pedidos pagados o reembolsados.", nil)
		return
	}

	inv, err := invoicing.GetInvoiceByOrderID(r.Context(), s.db, order.ID)
	if err != nil {
		if errors.Is(err, invoicing.ErrInvoiceNotFound) {
			writeError(w, r, http.StatusConflict, "invoice_not_available", "No se ha emitido factura para este pedido.", nil)
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Error interno del servidor.", nil)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="factura-%s.txt"`, inv.InvoiceNumber))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(inv.RawText))
}
