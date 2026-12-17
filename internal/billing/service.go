package billing

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

type Service struct {
	store   *Store
	gateway PaymentGateway
	now     func() time.Time
}

func NewService(store *Store, gateway PaymentGateway, nowFn func() time.Time) *Service {
	if gateway == nil {
		gateway = NewSimulatedGateway()
	}
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &Service{
		store:   store,
		gateway: gateway,
		now:     nowFn,
	}
}

func (s *Service) ValidateCoupon(ctx context.Context, in ValidateCouponInput) (*CouponValidationResult, error) {
	if in.PaymentPlan != PlanSingle && in.PaymentPlan != PlanInstallments3 {
		return nil, &ValidationError{Message: "El plan de pago debe ser single o installments_3."}
	}
	if strings.TrimSpace(in.CourseID) == "" {
		return nil, &ValidationError{Message: "El campo course_id es obligatorio."}
	}

	subtotal, err := s.store.GetCoursePrice(ctx, strings.TrimSpace(in.CourseID))
	if err != nil {
		return nil, err
	}

	rawCode := ""
	if in.CouponCode != nil {
		rawCode = NormalizeCouponCode(*in.CouponCode)
	}
	if rawCode == "" {
		pricing, err := CalculatePricing(subtotal, in.PaymentPlan, nil)
		if err != nil {
			return nil, err
		}
		return &CouponValidationResult{
			Valid:                   true,
			CouponCode:              nil,
			Reason:                  nil,
			SubtotalCents:           pricing.SubtotalCents,
			DiscountCents:           pricing.DiscountCents,
			SurchargeCents:          pricing.SurchargeCents,
			TotalCents:              pricing.TotalCents,
			Currency:                "EUR",
			InstallmentAmountsCents: pricing.InstallmentAmountsCents,
		}, nil
	}

	coupon, err := s.store.GetCouponByCode(ctx, rawCode)
	if err != nil && !errors.Is(err, ErrCouponNotFound) {
		return nil, err
	}

	now := s.now().UTC()
	if valErr := ValidateCouponRules(coupon, subtotal, now); valErr != nil {
		pricing, err := CalculatePricing(subtotal, in.PaymentPlan, nil)
		if err != nil {
			return nil, err
		}
		msg := CouponErrorMessageES(rawCode, valErr, coupon)
		return &CouponValidationResult{
			Valid:                   false,
			CouponCode:              &rawCode,
			Reason:                  &msg,
			SubtotalCents:           pricing.SubtotalCents,
			DiscountCents:           0,
			SurchargeCents:          pricing.SurchargeCents,
			TotalCents:              pricing.TotalCents,
			Currency:                "EUR",
			InstallmentAmountsCents: pricing.InstallmentAmountsCents,
		}, nil
	}

	pricing, err := CalculatePricing(subtotal, in.PaymentPlan, coupon)
	if err != nil {
		return nil, err
	}
	code := coupon.Code
	return &CouponValidationResult{
		Valid:                   true,
		CouponCode:              &code,
		Reason:                  nil,
		SubtotalCents:           pricing.SubtotalCents,
		DiscountCents:           pricing.DiscountCents,
		SurchargeCents:          pricing.SurchargeCents,
		TotalCents:              pricing.TotalCents,
		Currency:                "EUR",
		InstallmentAmountsCents: pricing.InstallmentAmountsCents,
	}, nil
}

func (s *Service) ListCoupons(ctx context.Context) ([]Coupon, error) {
	return s.store.ListCoupons(ctx)
}

func (s *Service) CreateCoupon(ctx context.Context, in CreateCouponInput) (*Coupon, error) {
	code := NormalizeCouponCode(in.Code)
	if l := utf8.RuneCountInString(code); l < 3 || l > 40 {
		return nil, &ValidationError{Message: "El código de cupón debe tener entre 3 y 40 caracteres."}
	}
	desc := strings.TrimSpace(in.Description)
	if desc == "" {
		return nil, &ValidationError{Message: "La descripción del cupón es obligatoria."}
	}
	if in.DiscountType != DiscountPercentage && in.DiscountType != DiscountFixedCents {
		return nil, &ValidationError{Message: "discount_type debe ser percentage o fixed_cents."}
	}
	if in.DiscountValue < 1 {
		return nil, &ValidationError{Message: "discount_value debe ser mayor o igual a 1."}
	}
	if in.DiscountType == DiscountPercentage && in.DiscountValue > 100 {
		return nil, &ValidationError{Message: "El descuento porcentual debe estar entre 1 y 100."}
	}
	if in.MinOrderCents < 0 {
		return nil, &ValidationError{Message: "min_order_cents no puede ser negativo."}
	}
	if in.MaxUses != nil && *in.MaxUses < 1 {
		return nil, &ValidationError{Message: "max_uses debe ser mayor o igual a 1."}
	}

	active := true
	if in.Active != nil {
		active = *in.Active
	}
	now := s.now().UTC().Truncate(time.Second)
	c := &Coupon{
		ID:            "cpn_" + randHex(6),
		Code:          code,
		Description:   desc,
		DiscountType:  in.DiscountType,
		DiscountValue: in.DiscountValue,
		MinOrderCents: in.MinOrderCents,
		MaxUses:       in.MaxUses,
		CurrentUses:   0,
		Active:        active,
		ExpiresAt:     in.ExpiresAt,
		CreatedAt:     now,
	}
	if err := s.store.CreateCoupon(ctx, c, now); err != nil {
		return nil, err
	}
	return s.store.GetCouponByID(ctx, c.ID)
}

func (s *Service) UpdateCoupon(ctx context.Context, couponID string, in UpdateCouponInput) (*Coupon, error) {
	if in.MinOrderCents != nil && *in.MinOrderCents < 0 {
		return nil, &ValidationError{Message: "min_order_cents no puede ser negativo."}
	}
	if in.MaxUsesSet && in.MaxUses != nil && *in.MaxUses < 1 {
		return nil, &ValidationError{Message: "max_uses debe ser mayor o igual a 1."}
	}
	return s.store.UpdateCoupon(ctx, couponID, in, s.now().UTC().Truncate(time.Second))
}

func (s *Service) Checkout(ctx context.Context, in CheckoutInput) (*CheckoutResult, error) {
	if in.PaymentPlan != PlanSingle && in.PaymentPlan != PlanInstallments3 {
		return nil, &ValidationError{Message: "El plan de pago debe ser single o installments_3."}
	}
	if strings.TrimSpace(in.CourseID) == "" || strings.TrimSpace(in.EditionID) == "" {
		return nil, &ValidationError{Message: "Los campos course_id y edition_id son obligatorios."}
	}

	buyer, info, err := s.store.GetCheckoutContext(ctx, in.UserID, strings.TrimSpace(in.CourseID), strings.TrimSpace(in.EditionID))
	if err != nil {
		return nil, err
	}

	alreadyEnrolled, err := s.store.HasActiveOrCompletedEnrollment(ctx, in.UserID, info.EditionID)
	if err != nil {
		return nil, err
	}
	if alreadyEnrolled {
		return nil, ErrAlreadyEnrolled
	}

	if (info.EditionStatus != "upcoming" && info.EditionStatus != "active") || info.EnrolledCount >= info.Capacity {
		return nil, ErrEditionUnavailable
	}

	now := s.now().UTC().Truncate(time.Second)
	var appliedCoupon *Coupon
	var couponID *string
	var couponCode *string
	if in.CouponCode != nil && NormalizeCouponCode(*in.CouponCode) != "" {
		norm := NormalizeCouponCode(*in.CouponCode)
		cpn, err := s.store.GetCouponByCode(ctx, norm)
		if err != nil && !errors.Is(err, ErrCouponNotFound) {
			return nil, err
		}
		if valErr := ValidateCouponRules(cpn, info.PriceCents, now); valErr != nil {
			return nil, valErr
		}
		appliedCoupon = cpn
		cid := cpn.ID
		ccode := cpn.Code
		couponID = &cid
		couponCode = &ccode
	}

	pricing, err := CalculatePricing(info.PriceCents, in.PaymentPlan, appliedCoupon)
	if err != nil {
		return nil, err
	}

	orderNumber, err := s.store.NextOrderNumber(ctx, now)
	if err != nil {
		return nil, err
	}
	orderID := "ord_" + randHex(6)

	firstChargeCents := pricing.InstallmentAmountsCents[0]
	paymentRef, payErr := s.gateway.Charge(ctx, in.PaymentToken, firstChargeCents)
	if payErr != nil {
		if errors.Is(payErr, ErrPaymentDeclined) {
			failedOrder := &Order{
				ID:             orderID,
				OrderNumber:    orderNumber,
				UserID:         buyer.ID,
				CourseID:       info.ID,
				EditionID:      info.EditionID,
				CouponID:       couponID,
				CouponCode:     couponCode,
				PaymentPlan:    in.PaymentPlan,
				SubtotalCents:  pricing.SubtotalCents,
				DiscountCents:  pricing.DiscountCents,
				SurchargeCents: pricing.SurchargeCents,
				TotalCents:     pricing.TotalCents,
				PaidCents:      0,
				RefundedCents:  0,
				Currency:       "EUR",
				Status:         OrderStatusFailed,
				CreatedAt:      now,
				UpdatedAt:      now,
			}
			if recErr := s.store.RecordFailedOrder(ctx, failedOrder); recErr != nil {
				return nil, recErr
			}
			return nil, &PaymentDeclinedError{
				OrderID:     failedOrder.ID,
				GatewayCode: "card_declined",
			}
		}
		return nil, payErr
	}

	status := OrderStatusPaid
	if in.PaymentPlan == PlanInstallments3 {
		status = OrderStatusPartiallyPaid
	}
	refCopy := paymentRef
	order := &Order{
		ID:               orderID,
		OrderNumber:      orderNumber,
		UserID:           buyer.ID,
		CourseID:         info.ID,
		EditionID:        info.EditionID,
		CouponID:         couponID,
		CouponCode:       couponCode,
		PaymentPlan:      in.PaymentPlan,
		SubtotalCents:    pricing.SubtotalCents,
		DiscountCents:    pricing.DiscountCents,
		SurchargeCents:   pricing.SurchargeCents,
		TotalCents:       pricing.TotalCents,
		PaidCents:        firstChargeCents,
		RefundedCents:    0,
		Currency:         "EUR",
		Status:           status,
		PaymentReference: &refCopy,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	return s.store.CompleteCheckoutTx(ctx, buyer, info, order, pricing.InstallmentAmountsCents, paymentRef, now)
}

func (s *Service) ListOrders(ctx context.Context, actorID, actorRole string, filter ListOrdersFilter) ([]OrderSummary, error) {
	return s.store.ListOrders(ctx, actorID, actorRole, filter)
}

func (s *Service) GetOrderDetail(ctx context.Context, orderID, actorID, actorRole string) (*OrderDetail, error) {
	detail, err := s.store.GetOrderDetail(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if actorRole != "admin" && detail.UserID != actorID {
		return nil, ErrForbidden
	}
	return detail, nil
}

func (s *Service) PayInstallment(ctx context.Context, orderID string, installmentNumber int, paymentToken, actorID, actorRole string) (*OrderDetail, error) {
	if installmentNumber < 1 || installmentNumber > 3 {
		return nil, &ValidationError{Message: "installmentNumber debe estar entre 1 y 3."}
	}

	detail, err := s.store.GetOrderDetail(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if actorRole != "admin" && detail.UserID != actorID {
		return nil, ErrForbidden
	}
	if detail.Status != OrderStatusPartiallyPaid {
		return nil, ErrInstallmentNotPayable
	}

	var target *PaymentInstallment
	for i := range detail.Installments {
		if detail.Installments[i].InstallmentNumber == installmentNumber {
			target = &detail.Installments[i]
			break
		}
	}
	if target == nil || target.Status != InstallmentScheduled {
		return nil, ErrInstallmentNotPayable
	}

	paymentRef, payErr := s.gateway.Charge(ctx, paymentToken, target.AmountCents)
	if payErr != nil {
		if errors.Is(payErr, ErrPaymentDeclined) {
			return nil, &PaymentDeclinedError{
				OrderID:           orderID,
				InstallmentNumber: installmentNumber,
				GatewayCode:       "card_declined",
			}
		}
		return nil, payErr
	}

	if err := s.store.PayInstallmentTx(ctx, orderID, installmentNumber, paymentRef, s.now().UTC().Truncate(time.Second)); err != nil {
		return nil, err
	}
	return s.store.GetOrderDetail(ctx, orderID)
}
