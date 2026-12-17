package invoicing

import "testing"

// Minimal smoke test only; full characterization tests are intentionally deferred to Module 3.
func TestComputeSpanishVATBreakdownSmoke(t *testing.T) {
	base, vat := ComputeSpanishVATBreakdown(49900)
	if base != 41240 || vat != 8660 || base+vat != 49900 {
		t.Fatalf("unexpected VAT breakdown for 49900: base=%d vat=%d", base, vat)
	}
}
