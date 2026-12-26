package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devexpert-io/factory-api/internal/billing"
)

type validateCouponRequest struct {
	CourseID    string  `json:"course_id"`
	PaymentPlan string  `json:"payment_plan"`
	CouponCode  *string `json:"coupon_code"`
}

type createCouponRequest struct {
	Code          string  `json:"code"`
	Description   string  `json:"description"`
	DiscountType  string  `json:"discount_type"`
	DiscountValue int64   `json:"discount_value"`
	MinOrderCents int64   `json:"min_order_cents"`
	MaxUses       *int    `json:"max_uses"`
	Active        *bool   `json:"active"`
	ExpiresAt     *string `json:"expires_at"`
}

type checkoutRequest struct {
	CourseID     string  `json:"course_id"`
	EditionID    string  `json:"edition_id"`
	PaymentPlan  string  `json:"payment_plan"`
	CouponCode   *string `json:"coupon_code"`
	PaymentToken string  `json:"payment_token"`
}

type payInstallmentRequest struct {
	PaymentToken string `json:"payment_token"`
}

func (s *Server) handleValidateCoupon(w http.ResponseWriter, r *http.Request) {
	var req validateCouponRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}
	res, err := s.billing.ValidateCoupon(r.Context(), billing.ValidateCouponInput{
		CourseID:    req.CourseID,
		PaymentPlan: req.PaymentPlan,
		CouponCode:  req.CouponCode,
	})
	if err != nil {
		s.writeBillingError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListCoupons(w http.ResponseWriter, r *http.Request) {
	items, err := s.billing.ListCoupons(r.Context())
	if err != nil {
		s.writeBillingError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": len(items),
	})
}

func (s *Server) handleCreateCoupon(w http.ResponseWriter, r *http.Request) {
	var req createCouponRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}
	var expiresAt *time.Time
	if req.ExpiresAt != nil && strings.TrimSpace(*req.ExpiresAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(*req.ExpiresAt))
		if err != nil {
			writeError(w, r, http.StatusBadRequest, "validation_error", "expires_at debe estar en formato RFC3339.", nil)
			return
		}
		expiresAt = &t
	}
	c, err := s.billing.CreateCoupon(r.Context(), billing.CreateCouponInput{
		Code:          req.Code,
		Description:   req.Description,
		DiscountType:  req.DiscountType,
		DiscountValue: req.DiscountValue,
		MinOrderCents: req.MinOrderCents,
		MaxUses:       req.MaxUses,
		Active:        req.Active,
		ExpiresAt:     expiresAt,
	})
	if err != nil {
		s.writeBillingError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleUpdateCoupon(w http.ResponseWriter, r *http.Request) {
	couponID := r.PathValue("couponId")
	var raw map[string]json.RawMessage
	if err := decodeJSON(w, r, &raw); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}

	var in billing.UpdateCouponInput
	if v, ok := raw["description"]; ok {
		var desc string
		if err := json.Unmarshal(v, &desc); err != nil {
			writeError(w, r, http.StatusBadRequest, "validation_error", "description no válido.", nil)
			return
		}
		in.Description = &desc
	}
	if v, ok := raw["min_order_cents"]; ok {
		var minCents int64
		if err := json.Unmarshal(v, &minCents); err != nil {
			writeError(w, r, http.StatusBadRequest, "validation_error", "min_order_cents debe ser entero.", nil)
			return
		}
		in.MinOrderCents = &minCents
	}
	if v, ok := raw["max_uses"]; ok {
		in.MaxUsesSet = true
		if string(v) != "null" {
			var maxUses int
			if err := json.Unmarshal(v, &maxUses); err != nil {
				writeError(w, r, http.StatusBadRequest, "validation_error", "max_uses debe ser entero o null.", nil)
				return
			}
			in.MaxUses = &maxUses
		}
	}
	if v, ok := raw["active"]; ok {
		var active bool
		if err := json.Unmarshal(v, &active); err != nil {
			writeError(w, r, http.StatusBadRequest, "validation_error", "active debe ser booleano.", nil)
			return
		}
		in.Active = &active
	}
	if v, ok := raw["expires_at"]; ok {
		in.ExpiresAtSet = true
		if string(v) != "null" {
			var expStr string
			if err := json.Unmarshal(v, &expStr); err != nil {
				writeError(w, r, http.StatusBadRequest, "validation_error", "expires_at debe ser fecha RFC3339 o null.", nil)
				return
			}
			if strings.TrimSpace(expStr) != "" {
				t, err := time.Parse(time.RFC3339, strings.TrimSpace(expStr))
				if err != nil {
					writeError(w, r, http.StatusBadRequest, "validation_error", "expires_at debe estar en formato RFC3339.", nil)
					return
				}
				in.ExpiresAt = &t
			}
		}
	}

	c, err := s.billing.UpdateCoupon(r.Context(), couponID, in)
	if err != nil {
		s.writeBillingError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleCheckoutOrder(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	var req checkoutRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}
	res, err := s.billing.Checkout(r.Context(), billing.CheckoutInput{
		UserID:       actor.UserID,
		CourseID:     req.CourseID,
		EditionID:    req.EditionID,
		PaymentPlan:  req.PaymentPlan,
		CouponCode:   req.CouponCode,
		PaymentToken: req.PaymentToken,
	})
	if err != nil {
		s.writeBillingError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleListOrders(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	q := r.URL.Query()
	items, err := s.billing.ListOrders(r.Context(), actor.UserID, actor.Role, billing.ListOrdersFilter{
		Status: q.Get("status"),
		UserID: q.Get("user_id"),
	})
	if err != nil {
		s.writeBillingError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": len(items),
	})
}

func (s *Server) handleGetOrderDetail(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	orderID := r.PathValue("orderId")
	detail, err := s.billing.GetOrderDetail(r.Context(), orderID, actor.UserID, actor.Role)
	if err != nil {
		s.writeBillingError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handlePayInstallment(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	orderID := r.PathValue("orderId")
	instNum, err := strconv.Atoi(r.PathValue("installmentNumber"))
	if err != nil || instNum < 1 || instNum > 3 {
		writeError(w, r, http.StatusBadRequest, "validation_error", "installmentNumber debe ser un entero entre 1 y 3.", nil)
		return
	}
	var req payInstallmentRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}
	detail, err := s.billing.PayInstallment(r.Context(), orderID, instNum, req.PaymentToken, actor.UserID, actor.Role)
	if err != nil {
		s.writeBillingError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) writeBillingError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *billing.ValidationError
	var declErr *billing.PaymentDeclinedError
	switch {
	case errors.As(err, &valErr):
		writeError(w, r, http.StatusBadRequest, "validation_error", valErr.Message, valErr.Details)
	case errors.As(err, &declErr):
		details := map[string]any{
			"order_id":     declErr.OrderID,
			"gateway_code": declErr.GatewayCode,
		}
		if declErr.InstallmentNumber > 0 {
			details["installment_number"] = declErr.InstallmentNumber
		}
		writeError(w, r, http.StatusPaymentRequired, "payment_declined", declErr.Error(), details)
	case errors.Is(err, billing.ErrInvalidPaymentToken):
		writeError(w, r, http.StatusBadRequest, "invalid_payment_token", "Token de pago no válido. Usa tok_ok o tok_decline.", nil)
	case errors.Is(err, billing.ErrCouponNotFound):
		writeError(w, r, http.StatusBadRequest, "coupon_not_found", "El cupón indicado no existe.", nil)
	case errors.Is(err, billing.ErrCouponInactive):
		writeError(w, r, http.StatusBadRequest, "coupon_inactive", "El cupón indicado no está activo.", nil)
	case errors.Is(err, billing.ErrCouponExpired):
		writeError(w, r, http.StatusBadRequest, "coupon_expired", "El cupón indicado ha caducado.", nil)
	case errors.Is(err, billing.ErrCouponExhausted):
		writeError(w, r, http.StatusBadRequest, "coupon_exhausted", "El cupón indicado ha alcanzado su límite de usos.", nil)
	case errors.Is(err, billing.ErrCouponMinOrderNotMet):
		writeError(w, r, http.StatusBadRequest, "coupon_min_order_not_met", "El importe del pedido no alcanza el mínimo del cupón.", nil)
	case errors.Is(err, billing.ErrCourseNotFound), errors.Is(err, billing.ErrEditionNotFound), errors.Is(err, billing.ErrOrderNotFound):
		writeError(w, r, http.StatusNotFound, "not_found", "Recurso no encontrado.", nil)
	case errors.Is(err, billing.ErrForbidden):
		writeError(w, r, http.StatusForbidden, "forbidden", "No tienes permisos para acceder a este pedido.", nil)
	case errors.Is(err, billing.ErrAlreadyEnrolled):
		writeError(w, r, http.StatusConflict, "already_enrolled", "Ya tienes una matrícula activa o completada en esta edición.", nil)
	case errors.Is(err, billing.ErrEditionUnavailable):
		writeError(w, r, http.StatusConflict, "edition_unavailable", "La edición seleccionada no admite nuevas matrículas.", nil)
	case errors.Is(err, billing.ErrCouponAlreadyExists):
		writeError(w, r, http.StatusConflict, "coupon_already_exists", "Ya existe un cupón con ese código.", nil)
	case errors.Is(err, billing.ErrInstallmentNotPayable):
		writeError(w, r, http.StatusConflict, "installment_not_payable", "La cuota indicada no se encuentra en estado programado.", nil)
	case errors.Is(err, billing.ErrOrderNotRefundable):
		writeError(w, r, http.StatusConflict, "order_not_refundable", "El pedido no admite reembolso en su estado actual.", nil)
	case errors.Is(err, billing.ErrRefundIdempotencyConflict):
		writeError(w, r, http.StatusConflict, "idempotency_conflict", "La clave de idempotencia ya se utilizó en este pedido con un importe diferente.", nil)
	default:
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Error interno del servidor.", nil)
	}
}
