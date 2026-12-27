package main

import (
	"strings"
	"testing"
)

func TestClassifyPath_AllPolicyLevels(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		wantRisk RiskLevel
		wantRule string
	}{
		// HIGH directories
		{name: "high auth", path: "internal/auth/jwt.go", wantRisk: RiskHigh, wantRule: "high:internal/auth/"},
		{name: "high auth nested", path: "internal/auth/sub/rbac.go", wantRisk: RiskHigh, wantRule: "high:internal/auth/"},
		{name: "high billing", path: "internal/billing/pricing.go", wantRisk: RiskHigh, wantRule: "high:internal/billing/"},
		{name: "high legacy invoicing", path: "internal/legacy/invoicing/generator.go", wantRisk: RiskHigh, wantRule: "high:internal/legacy/invoicing/"},
		{name: "high migrations", path: "migrations/014_refunds.sql", wantRisk: RiskHigh, wantRule: "high:migrations/"},
		{name: "high github workflows", path: ".github/workflows/ci.yml", wantRisk: RiskHigh, wantRule: "high:.github/workflows/"},

		// HIGH exact files
		{name: "high Dockerfile", path: "Dockerfile", wantRisk: RiskHigh, wantRule: "high:Dockerfile"},
		{name: "high middleware", path: "internal/http/middleware.go", wantRisk: RiskHigh, wantRule: "high:internal/http/middleware.go"},
		{name: "high auth_handler", path: "internal/http/auth_handler.go", wantRisk: RiskHigh, wantRule: "high:internal/http/auth_handler.go"},
		{name: "high admin_handler", path: "internal/http/admin_handler.go", wantRisk: RiskHigh, wantRule: "high:internal/http/admin_handler.go"},
		{name: "high billing_handler", path: "internal/http/billing_handler.go", wantRisk: RiskHigh, wantRule: "high:internal/http/billing_handler.go"},
		{name: "high refund_handler", path: "internal/http/refund_handler.go", wantRisk: RiskHigh, wantRule: "high:internal/http/refund_handler.go"},
		{name: "high legacy_invoice_handler", path: "internal/http/legacy_invoice_handler.go", wantRisk: RiskHigh, wantRule: "high:internal/http/legacy_invoice_handler.go"},

		// HIGH priority over *_test.go exception
		{name: "high overrides test in auth", path: "internal/auth/jwt_test.go", wantRisk: RiskHigh, wantRule: "high:internal/auth/"},
		{name: "high overrides test in billing", path: "internal/billing/store_test.go", wantRisk: RiskHigh, wantRule: "high:internal/billing/"},
		{name: "high overrides test in legacy invoicing", path: "internal/legacy/invoicing/invoice_test.go", wantRisk: RiskHigh, wantRule: "high:internal/legacy/invoicing/"},
		{name: "high overrides test in migrations", path: "migrations/embed_test.go", wantRisk: RiskHigh, wantRule: "high:migrations/"},
		{name: "high overrides test in workflows", path: ".github/workflows/lint_test.go", wantRisk: RiskHigh, wantRule: "high:.github/workflows/"},
		{name: "high overrides README in auth", path: "internal/auth/README.md", wantRisk: RiskHigh, wantRule: "high:internal/auth/"},

		// MEDIUM explicit paths
		{name: "medium other internal catalog", path: "internal/catalog/store.go", wantRisk: RiskMedium, wantRule: "medium:internal/"},
		{name: "medium other internal http server", path: "internal/http/server.go", wantRisk: RiskMedium, wantRule: "medium:internal/"},
		{name: "medium other internal http catalog handler", path: "internal/http/catalog_handler.go", wantRisk: RiskMedium, wantRule: "medium:internal/"},
		{name: "medium internal prefix boundary auth_extra", path: "internal/auth_extra/helper.go", wantRisk: RiskMedium, wantRule: "medium:internal/"},
		{name: "medium cmd server", path: "cmd/server/main.go", wantRisk: RiskMedium, wantRule: "medium:cmd/"},
		{name: "medium go.mod", path: "go.mod", wantRisk: RiskMedium, wantRule: "medium:go.mod"},
		{name: "medium go.sum", path: "go.sum", wantRisk: RiskMedium, wantRule: "medium:go.sum"},
		{name: "medium openapi.yaml", path: "openapi.yaml", wantRisk: RiskMedium, wantRule: "medium:openapi.yaml"},

		// MEDIUM unknown / boundary paths
		{name: "medium unknown Makefile", path: "Makefile", wantRisk: RiskMedium, wantRule: "medium:unknown"},
		{name: "medium unknown script", path: "scripts/ci/evidencepack/main.go", wantRisk: RiskMedium, wantRule: "medium:unknown"},
		{name: "medium unknown docs-like prefix", path: "docs-extra/guide.md", wantRisk: RiskMedium, wantRule: "medium:unknown"},
		{name: "medium unknown nested README", path: "scripts/README.md", wantRisk: RiskMedium, wantRule: "medium:unknown"},
		{name: "medium unknown nested Dockerfile", path: "deploy/Dockerfile", wantRisk: RiskMedium, wantRule: "medium:unknown"},
		{name: "medium unknown empty path", path: "", wantRisk: RiskMedium, wantRule: "medium:unknown"},
		{name: "medium unknown parent traversal test", path: "../outside_test.go", wantRisk: RiskMedium, wantRule: "medium:unknown"},

		// LOW paths
		{name: "low docs", path: "docs/architecture.md", wantRisk: RiskLow, wantRule: "low:docs/"},
		{name: "low docs nested", path: "docs/adr/001-money-in-cents.md", wantRisk: RiskLow, wantRule: "low:docs/"},
		{name: "low root README", path: "README.md", wantRisk: RiskLow, wantRule: "low:README.md"},
		{name: "low test in internal db", path: "internal/db/db_test.go", wantRisk: RiskLow, wantRule: "low:*_test.go"},
		{name: "low test in internal http", path: "internal/http/api_test.go", wantRisk: RiskLow, wantRule: "low:*_test.go"},
		{name: "low test in internal http auth_handler_test", path: "internal/http/auth_handler_test.go", wantRisk: RiskLow, wantRule: "low:*_test.go"},
		{name: "low test in cmd", path: "cmd/server/main_test.go", wantRisk: RiskLow, wantRule: "low:*_test.go"},
		{name: "low test in scripts", path: "scripts/ci/evidencepack/classifier_test.go", wantRisk: RiskLow, wantRule: "low:*_test.go"},

		// Path normalization & special filenames
		{name: "normalized leading dot-slash high", path: "./internal/auth/jwt.go", wantRisk: RiskHigh, wantRule: "high:internal/auth/"},
		{name: "normalized traversal into high", path: "docs/../internal/billing/calc.go", wantRisk: RiskHigh, wantRule: "high:internal/billing/"},
		{name: "special filename spaces in docs", path: "docs/guía rápida v2.md", wantRisk: RiskLow, wantRule: "low:docs/"},
		{name: "special filename quotes and pipes in auth", path: "internal/auth/weird `file` | [x].go", wantRisk: RiskHigh, wantRule: "high:internal/auth/"},
		{name: "special filename newline in unknown", path: "custom/line1\nline2.txt", wantRisk: RiskMedium, wantRule: "medium:unknown"},
		{name: "directory named _test.go with non-test file", path: "internal/foo_test.go/helper.go", wantRisk: RiskMedium, wantRule: "medium:internal/"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotRisk, gotRule, gotReason := ClassifyPath(tc.path)
			if gotRisk != tc.wantRisk {
				t.Errorf("ClassifyPath(%q) risk = %s, want %s (rule=%q, reason=%q)", tc.path, gotRisk, tc.wantRisk, gotRule, gotReason)
			}
			if gotRule != tc.wantRule {
				t.Errorf("ClassifyPath(%q) rule = %q, want %q", tc.path, gotRule, tc.wantRule)
			}
			if strings.TrimSpace(gotReason) == "" {
				t.Errorf("ClassifyPath(%q) returned empty reason", tc.path)
			}
		})
	}
}

func TestClassifyFileChange_RenamesCopiesAndDeletions(t *testing.T) {
	tests := []struct {
		name           string
		change         FileChange
		wantRisk       RiskLevel
		wantFromOldRef bool
	}{
		{
			name: "rename HIGH to LOW preserves HIGH from original path",
			change: FileChange{
				Status:  StatusRenamed,
				OldPath: "internal/auth/token.go",
				Path:    "docs/token.md",
			},
			wantRisk:       RiskHigh,
			wantFromOldRef: true,
		},
		{
			name: "rename HIGH exact handler to MEDIUM preserves HIGH",
			change: FileChange{
				Status:  StatusRenamed,
				OldPath: "internal/http/refund_handler.go",
				Path:    "internal/http/refund_handler_v2.go",
			},
			wantRisk:       RiskHigh,
			wantFromOldRef: true,
		},
		{
			name: "rename LOW to HIGH elevates to HIGH from destination",
			change: FileChange{
				Status:  StatusRenamed,
				OldPath: "docs/example.sql",
				Path:    "migrations/015_example.sql",
			},
			wantRisk:       RiskHigh,
			wantFromOldRef: false,
		},
		{
			name: "rename MEDIUM to LOW preserves MEDIUM from original path",
			change: FileChange{
				Status:  StatusRenamed,
				OldPath: "internal/catalog/helper.go",
				Path:    "internal/catalog/helper_test.go",
			},
			wantRisk:       RiskMedium,
			wantFromOldRef: true,
		},
		{
			name: "rename LOW to MEDIUM elevates to MEDIUM",
			change: FileChange{
				Status:  StatusRenamed,
				OldPath: "docs/spec.yaml",
				Path:    "openapi.yaml",
			},
			wantRisk:       RiskMedium,
			wantFromOldRef: false,
		},
		{
			name: "rename LOW to LOW remains LOW",
			change: FileChange{
				Status:  StatusRenamed,
				OldPath: "docs/old.md",
				Path:    "docs/new.md",
			},
			wantRisk:       RiskLow,
			wantFromOldRef: false,
		},
		{
			name: "copy from HIGH to LOW preserves HIGH",
			change: FileChange{
				Status:  StatusCopied,
				OldPath: "internal/billing/pricing.go",
				Path:    "docs/pricing_sample.go",
			},
			wantRisk:       RiskHigh,
			wantFromOldRef: true,
		},
		{
			name: "deleted HIGH file is HIGH",
			change: FileChange{
				Status: StatusDeleted,
				Path:   "migrations/001_users.sql",
			},
			wantRisk: RiskHigh,
		},
		{
			name: "deleted Dockerfile is HIGH",
			change: FileChange{
				Status: StatusDeleted,
				Path:   "Dockerfile",
			},
			wantRisk: RiskHigh,
		},
		{
			name: "deleted MEDIUM file is MEDIUM",
			change: FileChange{
				Status: StatusDeleted,
				Path:   "openapi.yaml",
			},
			wantRisk: RiskMedium,
		},
		{
			name: "deleted LOW file is LOW",
			change: FileChange{
				Status: StatusDeleted,
				Path:   "docs/obsolete.md",
			},
			wantRisk: RiskLow,
		},
		{
			name: "added HIGH file is HIGH",
			change: FileChange{
				Status: StatusAdded,
				Path:   ".github/workflows/evidence.yml",
			},
			wantRisk: RiskHigh,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyFileChange(tc.change)
			if got.Risk != tc.wantRisk {
				t.Errorf("ClassifyFileChange(%+v) risk = %s, want %s (reason=%q)", tc.change, got.Risk, tc.wantRisk, got.Reason)
			}
			if got.FromOldRef != tc.wantFromOldRef {
				t.Errorf("ClassifyFileChange(%+v) FromOldRef = %v, want %v", tc.change, got.FromOldRef, tc.wantFromOldRef)
			}
		})
	}
}

func TestClassify_CombinationsAndPrecedence(t *testing.T) {
	tests := []struct {
		name        string
		changes     []FileChange
		wantOverall RiskLevel
		wantHigh    int
		wantMedium  int
		wantLow     int
	}{
		{
			name:        "empty diff",
			changes:     nil,
			wantOverall: RiskLow,
		},
		{
			name: "only LOW files",
			changes: []FileChange{
				{Status: StatusModified, Path: "README.md"},
				{Status: StatusAdded, Path: "docs/guide.md"},
				{Status: StatusModified, Path: "internal/http/api_test.go"},
			},
			wantOverall: RiskLow,
			wantLow:     3,
		},
		{
			name: "LOW and MEDIUM yields MEDIUM",
			changes: []FileChange{
				{Status: StatusModified, Path: "README.md"},
				{Status: StatusModified, Path: "internal/catalog/store.go"},
				{Status: StatusAdded, Path: "scripts/helper.sh"},
			},
			wantOverall: RiskMedium,
			wantMedium:  2,
			wantLow:     1,
		},
		{
			name: "LOW, MEDIUM and HIGH yields HIGH",
			changes: []FileChange{
				{Status: StatusModified, Path: "docs/notes.md"},
				{Status: StatusModified, Path: "openapi.yaml"},
				{Status: StatusModified, Path: "internal/http/middleware.go"},
			},
			wantOverall: RiskHigh,
			wantHigh:    1,
			wantMedium:  1,
			wantLow:     1,
		},
		{
			name: "LOW files plus HIGH test file yields HIGH",
			changes: []FileChange{
				{Status: StatusModified, Path: "docs/notes.md"},
				{Status: StatusModified, Path: "internal/billing/pricing_test.go"},
			},
			wantOverall: RiskHigh,
			wantHigh:    1,
			wantLow:     1,
		},
		{
			name: "rename away from HIGH among LOW files yields HIGH",
			changes: []FileChange{
				{Status: StatusModified, Path: "README.md"},
				{Status: StatusRenamed, OldPath: "internal/legacy/invoicing/old.go", Path: "docs/archived.txt"},
			},
			wantOverall: RiskHigh,
			wantHigh:    1,
			wantLow:     1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Classify(tc.changes)
			if got.OverallRisk != tc.wantOverall {
				t.Errorf("OverallRisk = %s, want %s", got.OverallRisk, tc.wantOverall)
			}
			if got.HighCount != tc.wantHigh || got.MediumCount != tc.wantMedium || got.LowCount != tc.wantLow {
				t.Errorf("counts = (H:%d M:%d L:%d), want (H:%d M:%d L:%d)",
					got.HighCount, got.MediumCount, got.LowCount,
					tc.wantHigh, tc.wantMedium, tc.wantLow)
			}
			if len(got.Files) != len(tc.changes) {
				t.Fatalf("len(Files) = %d, want %d", len(got.Files), len(tc.changes))
			}
			// Verify deterministic descending risk ordering.
			for i := 1; i < len(got.Files); i++ {
				if got.Files[i].Risk > got.Files[i-1].Risk {
					t.Errorf("Files not sorted by risk descending at index %d: %s > %s",
						i, got.Files[i].Risk, got.Files[i-1].Risk)
				}
			}
		})
	}
}
