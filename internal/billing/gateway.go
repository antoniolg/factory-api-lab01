package billing

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
)

const (
	TokenOK      = "tok_ok"
	TokenDecline = "tok_decline"
)

// PaymentGateway abstracts charging a payment token in integer cents.
type PaymentGateway interface {
	Charge(ctx context.Context, token string, amountCents int64) (string, error)
}

// SimulatedGateway is the deterministic local Día 0 payment gateway.
type SimulatedGateway struct{}

func NewSimulatedGateway() *SimulatedGateway {
	return &SimulatedGateway{}
}

// Charge approves tok_ok, declines tok_decline, and rejects any other token.
func (g *SimulatedGateway) Charge(_ context.Context, token string, _ int64) (string, error) {
	switch strings.TrimSpace(token) {
	case TokenOK:
		return "pay_sim_" + randHex(4), nil
	case TokenDecline:
		return "", ErrPaymentDeclined
	default:
		return "", ErrInvalidPaymentToken
	}
}

func randHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
