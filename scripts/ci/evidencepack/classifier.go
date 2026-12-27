package main

import (
	"path"
	"sort"
	"strings"
)

type pathRule struct {
	prefix string
	exact  string
	level  RiskLevel
	rule   string
	reason string
}

var highRules = []pathRule{
	{prefix: "internal/auth/", level: RiskHigh, rule: "high:internal/auth/", reason: "ruta crítica de autenticación (internal/auth/)"},
	{prefix: "internal/billing/", level: RiskHigh, rule: "high:internal/billing/", reason: "ruta crítica de facturación y pagos (internal/billing/)"},
	{prefix: "internal/legacy/invoicing/", level: RiskHigh, rule: "high:internal/legacy/invoicing/", reason: "ruta crítica de facturación legacy (internal/legacy/invoicing/)"},
	{prefix: "migrations/", level: RiskHigh, rule: "high:migrations/", reason: "migración de base de datos (migrations/)"},
	{prefix: ".github/workflows/", level: RiskHigh, rule: "high:.github/workflows/", reason: "workflow de CI/CD (.github/workflows/)"},
	{exact: "Dockerfile", level: RiskHigh, rule: "high:Dockerfile", reason: "definición de contenedor (Dockerfile)"},
	{exact: "internal/http/middleware.go", level: RiskHigh, rule: "high:internal/http/middleware.go", reason: "middleware HTTP crítico (internal/http/middleware.go)"},
	{exact: "internal/http/auth_handler.go", level: RiskHigh, rule: "high:internal/http/auth_handler.go", reason: "handler HTTP de autenticación (internal/http/auth_handler.go)"},
	{exact: "internal/http/admin_handler.go", level: RiskHigh, rule: "high:internal/http/admin_handler.go", reason: "handler HTTP de administración (internal/http/admin_handler.go)"},
	{exact: "internal/http/billing_handler.go", level: RiskHigh, rule: "high:internal/http/billing_handler.go", reason: "handler HTTP de facturación (internal/http/billing_handler.go)"},
	{exact: "internal/http/refund_handler.go", level: RiskHigh, rule: "high:internal/http/refund_handler.go", reason: "handler HTTP de reembolsos (internal/http/refund_handler.go)"},
	{exact: "internal/http/legacy_invoice_handler.go", level: RiskHigh, rule: "high:internal/http/legacy_invoice_handler.go", reason: "handler HTTP de facturación legacy (internal/http/legacy_invoice_handler.go)"},
}

var mediumRules = []pathRule{
	{prefix: "internal/", level: RiskMedium, rule: "medium:internal/", reason: "código interno de la aplicación (internal/)"},
	{prefix: "cmd/", level: RiskMedium, rule: "medium:cmd/", reason: "punto de entrada de binario (cmd/)"},
	{exact: "go.mod", level: RiskMedium, rule: "medium:go.mod", reason: "definición de módulo y dependencias (go.mod)"},
	{exact: "go.sum", level: RiskMedium, rule: "medium:go.sum", reason: "checksums de dependencias (go.sum)"},
	{exact: "openapi.yaml", level: RiskMedium, rule: "medium:openapi.yaml", reason: "contrato OpenAPI de la API (openapi.yaml)"},
}

// Classify evaluates a slice of Git file changes using purely deterministic rules.
// It has no dependency on Git execution or report formatting.
func Classify(changes []FileChange) ClassificationResult {
	result := ClassificationResult{
		OverallRisk: RiskLow,
		Files:       make([]ClassifiedFile, 0, len(changes)),
	}

	for _, ch := range changes {
		cf := ClassifyFileChange(ch)
		result.Files = append(result.Files, cf)

		if cf.Risk > result.OverallRisk {
			result.OverallRisk = cf.Risk
		}

		switch cf.Risk {
		case RiskHigh:
			result.HighCount++
		case RiskMedium:
			result.MediumCount++
		case RiskLow:
			result.LowCount++
		}
	}

	// Deterministic order: highest risk first, then lexicographical path and old path.
	sort.Slice(result.Files, func(i, j int) bool {
		if result.Files[i].Risk != result.Files[j].Risk {
			return result.Files[i].Risk > result.Files[j].Risk
		}
		if result.Files[i].Change.Path != result.Files[j].Change.Path {
			return result.Files[i].Change.Path < result.Files[j].Change.Path
		}
		if result.Files[i].Change.OldPath != result.Files[j].Change.OldPath {
			return result.Files[i].Change.OldPath < result.Files[j].Change.OldPath
		}
		return result.Files[i].Change.Status < result.Files[j].Change.Status
	})

	return result
}

// ClassifyFileChange classifies a single FileChange. For renames and copies it evaluates
// both the original path and the destination path, keeping the highest risk level.
func ClassifyFileChange(ch FileChange) ClassifiedFile {
	newLevel, newRule, newReason := ClassifyPath(ch.Path)

	if ch.OldPath == "" {
		return ClassifiedFile{
			Change: ch,
			Risk:   newLevel,
			Rule:   newRule,
			Reason: newReason,
		}
	}

	oldLevel, oldRule, oldReason := ClassifyPath(ch.OldPath)

	switch {
	case oldLevel > newLevel:
		return ClassifiedFile{
			Change:     ch,
			Risk:       oldLevel,
			Rule:       oldRule,
			Reason:     "ruta original clasificada por " + oldReason,
			FromOldRef: true,
		}
	case newLevel > oldLevel:
		return ClassifiedFile{
			Change: ch,
			Risk:   newLevel,
			Rule:   newRule,
			Reason: "ruta destino clasificada por " + newReason,
		}
	default:
		reason := newReason
		if oldRule != newRule {
			reason = "ruta destino (" + newReason + ") y ruta original (" + oldReason + ")"
		}
		return ClassifiedFile{
			Change: ch,
			Risk:   newLevel,
			Rule:   newRule,
			Reason: reason,
		}
	}
}

// ClassifyPath deterministically classifies a single repository-relative POSIX path.
// Evaluation priority:
//  1. HIGH rules (always take precedence, including over *_test.go files).
//  2. LOW rules (docs/, README.md, and *_test.go outside HIGH paths).
//  3. MEDIUM rules (remaining internal/, cmd/, go.mod, go.sum, openapi.yaml, or any unknown path).
func ClassifyPath(rawPath string) (RiskLevel, string, string) {
	norm, valid := normalizeRepoPath(rawPath)
	if !valid {
		return RiskMedium, "medium:unknown", "ruta desconocida o no normalizable (clasificación conservadora por defecto)"
	}

	// 1. HIGH rules always take precedence (including over test files).
	for _, r := range highRules {
		if matchesRule(norm, r) {
			if isGoTestFile(norm) {
				return r.level, r.rule, r.reason + " (HIGH prevalece sobre excepción de tests)"
			}
			return r.level, r.rule, r.reason
		}
	}

	// 2. LOW rules (docs/, README.md, and *_test.go outside HIGH paths).
	if strings.HasPrefix(norm, "docs/") {
		return RiskLow, "low:docs/", "documentación (docs/)"
	}
	if norm == "README.md" {
		return RiskLow, "low:README.md", "documentación raíz (README.md)"
	}
	if isGoTestFile(norm) {
		return RiskLow, "low:*_test.go", "archivo de test (*_test.go) fuera de rutas HIGH"
	}

	// 3. Explicit MEDIUM rules.
	for _, r := range mediumRules {
		if matchesRule(norm, r) {
			return r.level, r.rule, r.reason
		}
	}

	// 4. Unknown paths default conservatively to MEDIUM.
	return RiskMedium, "medium:unknown", "ruta desconocida (clasificación conservadora por defecto)"
}

func matchesRule(normPath string, r pathRule) bool {
	if r.exact != "" {
		return normPath == r.exact
	}
	if r.prefix != "" {
		return strings.HasPrefix(normPath, r.prefix)
	}
	return false
}

func isGoTestFile(normPath string) bool {
	base := path.Base(normPath)
	return strings.HasSuffix(base, "_test.go")
}

// normalizeRepoPath cleans a repository-relative POSIX path without corrupting special filenames.
// Paths escaping the repository root ("..") or empty paths are flagged invalid so they never become LOW.
func normalizeRepoPath(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}

	cleaned := path.Clean(raw)
	cleaned = strings.TrimPrefix(cleaned, "/")

	if cleaned == "" || cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", false
	}

	return cleaned, true
}
