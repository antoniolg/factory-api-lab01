package invoicing

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// TODO(2025): migrar cálculo de impuestos a billing y reemplazar plantilla ASCII manual
var defaultVATRate = 21
var companyHeader = "FACTORY CAMPUS S.L. (ENTORNO DEMO) · FACTURA SIMPLIFICADA"

var ErrInvoiceNotFound = errors.New("legacy invoice not found")

type LegacyInvoice struct {
	ID                string
	InvoiceNumber     string
	OrderID           string
	CustomerName      string
	CustomerEmail     string
	SubtotalBaseCents int64
	VATRatePercent    int
	VATCents          int64
	TotalCents        int64
	IssuedAt          time.Time
	RawText           string
}

type IssueParams struct {
	OrderID       string
	OrderNumber   string
	CourseTitle   string
	EditionName   string
	CustomerName  string
	CustomerEmail string
	TotalCents    int64
	IssuedAt      time.Time
}

// ComputeSpanishVATBreakdown extracts base + 21% VAT included in totalCents.
// Invariant: subtotalBase + vat == totalCents.
func ComputeSpanishVATBreakdown(totalCents int64) (int64, int64) {
	if totalCents <= 0 {
		return 0, 0
	}
	// TODO(2025): soportar tipos reducidos si alguna vez cambian los cursos exentos
	divisor := int64(100 + defaultVATRate)
	half := divisor / 2
	subtotalBase := (totalCents*100 + half) / divisor
	vat := totalCents - subtotalBase
	return subtotalBase, vat
}

func formatEurosLegacy(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	euros := cents / 100
	rem := cents % 100
	return fmt.Sprintf("%s%d,%02d EUR", sign, euros, rem)
}

func BuildRawReceiptText(invNumber, orderNumber, courseTitle, editionName, customerName, customerEmail string, issuedAt time.Time, baseCents, vatCents, totalCents int64) string {
	var conceptLine string
	if courseTitle != "" {
		if editionName != "" {
			conceptLine = fmt.Sprintf("Concepto:  %s (%s)\n", courseTitle, editionName)
		} else {
			conceptLine = fmt.Sprintf("Concepto:  %s\n", courseTitle)
		}
	}
	return fmt.Sprintf(
		"============================================================\n"+
			"%s\n"+
			"============================================================\n"+
			"Numero:    %s\n"+
			"Pedido:    %s\n"+
			"Fecha:     %s\n"+
			"Cliente:   %s <%s>\n"+
			"%s"+
			"------------------------------------------------------------\n"+
			"Base imp.: %s\n"+
			"IVA (%d%%): %s\n"+
			"TOTAL:     %s\n"+
			"============================================================\n"+
			"Documento emitido en entorno demo sin validez fiscal.\n",
		companyHeader,
		invNumber,
		orderNumber,
		issuedAt.UTC().Format("2006-01-02"),
		customerName,
		customerEmail,
		conceptLine,
		formatEurosLegacy(baseCents),
		defaultVATRate,
		formatEurosLegacy(vatCents),
		formatEurosLegacy(totalCents),
	)
}

// IssueInvoiceTx assigns the next sequential FC-YYYY-NNNNNN number and stores a legacy invoice row.
func IssueInvoiceTx(ctx context.Context, tx *sql.Tx, params IssueParams) (*LegacyInvoice, error) {
	if params.IssuedAt.IsZero() {
		params.IssuedAt = time.Now().UTC().Truncate(time.Second)
	}
	year := params.IssuedAt.UTC().Year()

	_, err := tx.ExecContext(ctx, `
		INSERT INTO legacy_invoice_seq (year, last_seq) VALUES (?, 1)
		ON CONFLICT(year) DO UPDATE SET last_seq = last_seq + 1
	`, year)
	if err != nil {
		return nil, fmt.Errorf("increment legacy invoice seq: %w", err)
	}

	var seq int
	if err := tx.QueryRowContext(ctx, `SELECT last_seq FROM legacy_invoice_seq WHERE year = ?`, year).Scan(&seq); err != nil {
		return nil, fmt.Errorf("read legacy invoice seq: %w", err)
	}

	invNumber := fmt.Sprintf("FC-%04d-%06d", year, seq)
	baseCents, vatCents := ComputeSpanishVATBreakdown(params.TotalCents)
	rawText := BuildRawReceiptText(
		invNumber,
		params.OrderNumber,
		params.CourseTitle,
		params.EditionName,
		params.CustomerName,
		params.CustomerEmail,
		params.IssuedAt,
		baseCents,
		vatCents,
		params.TotalCents,
	)

	inv := &LegacyInvoice{
		ID:                "inv_" + legacyRandHex(6),
		InvoiceNumber:     invNumber,
		OrderID:           params.OrderID,
		CustomerName:      params.CustomerName,
		CustomerEmail:     params.CustomerEmail,
		SubtotalBaseCents: baseCents,
		VATRatePercent:    defaultVATRate,
		VATCents:          vatCents,
		TotalCents:        params.TotalCents,
		IssuedAt:          params.IssuedAt.UTC().Truncate(time.Second),
		RawText:           rawText,
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO legacy_invoices (
			id, invoice_number, order_id, customer_name, customer_email,
			subtotal_base_cents, vat_rate_percent, vat_cents, total_cents,
			issued_at, raw_text
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, inv.ID, inv.InvoiceNumber, inv.OrderID, inv.CustomerName, inv.CustomerEmail,
		inv.SubtotalBaseCents, inv.VATRatePercent, inv.VATCents, inv.TotalCents,
		inv.IssuedAt.Format(time.RFC3339), inv.RawText)
	if err != nil {
		return nil, fmt.Errorf("insert legacy invoice: %w", err)
	}

	return inv, nil
}

// GetInvoiceByOrderID loads an existing legacy invoice for an order.
func GetInvoiceByOrderID(ctx context.Context, db *sql.DB, orderID string) (*LegacyInvoice, error) {
	var inv LegacyInvoice
	var issuedStr string
	err := db.QueryRowContext(ctx, `
		SELECT id, invoice_number, order_id, customer_name, customer_email,
		       subtotal_base_cents, vat_rate_percent, vat_cents, total_cents,
		       issued_at, raw_text
		FROM legacy_invoices
		WHERE order_id = ?
	`, orderID).Scan(
		&inv.ID, &inv.InvoiceNumber, &inv.OrderID, &inv.CustomerName, &inv.CustomerEmail,
		&inv.SubtotalBaseCents, &inv.VATRatePercent, &inv.VATCents, &inv.TotalCents,
		&issuedStr, &inv.RawText,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvoiceNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query legacy invoice: %w", err)
	}
	inv.IssuedAt, _ = time.Parse(time.RFC3339, issuedStr)
	return &inv, nil
}

func legacyRandHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
