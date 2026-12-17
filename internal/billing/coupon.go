package billing

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// NormalizeCouponCode trims whitespace and uppercases a coupon code.
func NormalizeCouponCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// ValidateCouponRules applies the canonical validation checks in strict order:
// existence -> active -> expiration -> usage cap -> min_order_cents.
func ValidateCouponRules(c *Coupon, subtotalCents int64, now time.Time) error {
	if c == nil {
		return ErrCouponNotFound
	}
	if !c.Active {
		return ErrCouponInactive
	}
	if c.ExpiresAt != nil && now.After(*c.ExpiresAt) {
		return ErrCouponExpired
	}
	if c.MaxUses != nil && c.CurrentUses >= *c.MaxUses {
		return ErrCouponExhausted
	}
	if subtotalCents < c.MinOrderCents {
		return ErrCouponMinOrderNotMet
	}
	return nil
}

// CouponErrorMessageES returns a Spanish human-readable message for a coupon validation error.
func CouponErrorMessageES(code string, err error, c *Coupon) string {
	switch {
	case errors.Is(err, ErrCouponNotFound):
		return fmt.Sprintf("El cupón %s no existe.", code)
	case errors.Is(err, ErrCouponInactive):
		return fmt.Sprintf("El cupón %s no está activo.", code)
	case errors.Is(err, ErrCouponExpired):
		return fmt.Sprintf("El cupón %s ha caducado.", code)
	case errors.Is(err, ErrCouponExhausted):
		return fmt.Sprintf("El cupón %s ha alcanzado el máximo de usos permitidos.", code)
	case errors.Is(err, ErrCouponMinOrderNotMet):
		if c != nil {
			return fmt.Sprintf("El cupón %s requiere un pedido mínimo de %s.", code, FormatCentsES(c.MinOrderCents))
		}
		return fmt.Sprintf("El pedido no alcanza el importe mínimo para el cupón %s.", code)
	default:
		return "Cupón no válido."
	}
}

// CalculateDiscountCents computes the exact integer-cent discount for a validated coupon.
func CalculateDiscountCents(subtotalCents int64, c *Coupon) int64 {
	if c == nil || subtotalCents <= 0 {
		return 0
	}
	switch c.DiscountType {
	case DiscountPercentage:
		return (subtotalCents * c.DiscountValue) / 100
	case DiscountFixedCents:
		if c.DiscountValue >= subtotalCents {
			return subtotalCents
		}
		return c.DiscountValue
	default:
		return 0
	}
}

// CalculateSurchargeCents applies 0 for single payment or +5% half-up for 3 installments.
func CalculateSurchargeCents(netAfterDiscount int64, paymentPlan string) (int64, error) {
	if netAfterDiscount < 0 {
		netAfterDiscount = 0
	}
	switch paymentPlan {
	case PlanSingle:
		return 0, nil
	case PlanInstallments3:
		return (netAfterDiscount*5 + 50) / 100, nil
	default:
		return 0, &ValidationError{Message: "El plan de pago debe ser single o installments_3."}
	}
}

// BuildInstallmentSchedule splits totalCents into 1 or 3 exact integer-cent installments
// whose sum always equals totalCents.
func BuildInstallmentSchedule(totalCents int64, paymentPlan string) ([]int64, error) {
	if totalCents < 0 {
		totalCents = 0
	}
	switch paymentPlan {
	case PlanSingle:
		return []int64{totalCents}, nil
	case PlanInstallments3:
		base := totalCents / 3
		rem := totalCents % 3
		return []int64{base + rem, base, base}, nil
	default:
		return nil, &ValidationError{Message: "El plan de pago debe ser single o installments_3."}
	}
}

// CalculatePricing computes subtotal, discount, surcharge, total, and installment schedule in int64 cents.
func CalculatePricing(subtotalCents int64, paymentPlan string, coupon *Coupon) (PricingBreakdown, error) {
	if subtotalCents < 0 {
		return PricingBreakdown{}, &ValidationError{Message: "El subtotal no puede ser negativo."}
	}
	discount := CalculateDiscountCents(subtotalCents, coupon)
	net := subtotalCents - discount
	surcharge, err := CalculateSurchargeCents(net, paymentPlan)
	if err != nil {
		return PricingBreakdown{}, err
	}
	total := net + surcharge
	schedule, err := BuildInstallmentSchedule(total, paymentPlan)
	if err != nil {
		return PricingBreakdown{}, err
	}
	return PricingBreakdown{
		SubtotalCents:           subtotalCents,
		DiscountCents:           discount,
		SurchargeCents:          surcharge,
		TotalCents:              total,
		InstallmentAmountsCents: schedule,
	}, nil
}

// FormatCentsES formats integer cents into Spanish Euro notation (e.g. 49900 -> "499,00 €")
// using pure integer arithmetic.
func FormatCentsES(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	euros := cents / 100
	rem := cents % 100
	return fmt.Sprintf("%s%s,%02d €", sign, formatThousandsES(euros), rem)
}

func formatThousandsES(n int64) string {
	raw := fmt.Sprintf("%d", n)
	if len(raw) <= 3 {
		return raw
	}
	var out strings.Builder
	lead := len(raw) % 3
	if lead > 0 {
		out.WriteString(raw[:lead])
		if len(raw) > lead {
			out.WriteByte('.')
		}
	}
	for i := lead; i < len(raw); i += 3 {
		if i > lead {
			out.WriteByte('.')
		}
		out.WriteString(raw[i : i+3])
	}
	return out.String()
}
