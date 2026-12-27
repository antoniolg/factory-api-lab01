package main

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRenderMarkdown_MarkerStructureAndNoFabricatedCI(t *testing.T) {
	changes := []FileChange{
		{
			Status:     StatusAdded,
			Path:       "migrations/014_refunds.sql",
			Additions:  40,
			Deletions:  0,
			HasNumstat: true,
		},
		{
			Status:     StatusModified,
			Path:       "openapi.yaml",
			Additions:  25,
			Deletions:  5,
			HasNumstat: true,
		},
		{
			Status:     StatusModified,
			Path:       "docs/architecture.md",
			Additions:  4,
			Deletions:  1,
			HasNumstat: true,
		},
	}

	input := ReportInput{
		Diff: DiffResult{
			BaseRef:      "main",
			BaseSHA:      "1d147e1abcdef1234567890",
			HeadRef:      "feat/1-partial-refunds",
			HeadSHA:      "b39d351abcdef1234567890",
			MergeBaseSHA: "1fb22b1abcdef1234567890",
			DiffMode:     DiffModeThreeDot,
			Changes:      changes,
		},
		Classification: Classify(changes),
		CIChecks:       nil, // Intentionally not executed
	}

	md, err := RenderMarkdown(input)
	if err != nil {
		t.Fatalf("RenderMarkdown unexpected error: %v", err)
	}

	// 1. Exact marker on the very first line.
	lines := strings.Split(md, "\n")
	if len(lines) == 0 || lines[0] != "<!-- devexpert-evidence-pack -->" {
		t.Fatalf("first line = %q, want exact marker %q", lines[0], EvidencePackMarker)
	}

	// 2. Visual risk indicator and references.
	for _, want := range []string{
		"🔴 HIGH",
		"`main`",
		"`1d147e1abcde`",
		"`feat/1-partial-refunds`",
		"`b39d351abcde`",
		"`1fb22b1abcde`",
		"## Resumen determinista del cambio",
		"## Archivos afectados y motivo de clasificación",
		"## Comprobaciones de CI",
		"+69 / -6 líneas",
		"`migrations/014_refunds.sql`",
		"`openapi.yaml`",
		"`docs/architecture.md`",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("rendered markdown missing %q\n---\n%s", want, md)
		}
	}

	// 3. Must explicitly state CI checks were NOT executed and must not fabricate pass/fail badges.
	if !strings.Contains(md, "no ha ejecutado") {
		t.Errorf("CI section must explicitly state checks were not executed:\n%s", md)
	}
	if strings.Contains(md, "✅ Correcto") || strings.Contains(md, "❌ Fallido") {
		t.Errorf("CI section fabricated check results when none were provided:\n%s", md)
	}

	// 4. Deterministic output: rendering twice produces byte-for-byte identical output.
	md2, err := RenderMarkdown(input)
	if err != nil {
		t.Fatalf("RenderMarkdown second call unexpected error: %v", err)
	}
	if md != md2 {
		t.Errorf("RenderMarkdown is not deterministic across invocations")
	}
}

func TestRenderMarkdown_TreatsFilenamesAsUntrustedData(t *testing.T) {
	adversarial := []FileChange{
		{
			Status: StatusAdded,
			Path:   "docs/inject\n# Fake Heading\n<!-- devexpert-evidence-pack -->.md",
		},
		{
			Status: StatusModified,
			Path:   "docs/pipe|col1|col2\\|escaped.md",
		},
		{
			Status: StatusAdded,
			Path:   "docs/`backtick``fence`[click](https://evil.example)<script>alert(1)</script>.md",
		},
		{
			Status:  StatusRenamed,
			OldPath: "internal/auth/bidi\u202eog.tset.go",
			Path:    "docs/img![x](https://evil.example/pixel).md",
		},
	}

	md, err := RenderMarkdown(ReportInput{
		Diff: DiffResult{
			BaseRef:  "main",
			BaseSHA:  "111111111111",
			HeadRef:  "feat/untrusted\n## injected",
			HeadSHA:  "222222222222",
			DiffMode: DiffModeThreeDot,
			Changes:  adversarial,
		},
		Classification: Classify(adversarial),
	})
	if err != nil {
		t.Fatalf("RenderMarkdown unexpected error: %v", err)
	}

	// Exact marker must appear ONLY on line 1 (not injected as a raw HTML comment line).
	lines := strings.Split(md, "\n")
	if lines[0] != EvidencePackMarker {
		t.Fatalf("first line = %q, want %q", lines[0], EvidencePackMarker)
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == EvidencePackMarker {
			t.Errorf("injected raw marker found on line %d: %q", i+1, lines[i])
		}
		if strings.HasPrefix(lines[i], "# Fake Heading") || strings.HasPrefix(lines[i], "## injected") {
			t.Errorf("newline injection created heading on line %d: %q", i+1, lines[i])
		}
	}

	// No raw bidi override rune U+202E anywhere in output.
	if strings.ContainsRune(md, '\u202e') {
		t.Errorf("raw Unicode bidi override character leaked into markdown")
	}
	if !strings.Contains(md, `\u202e`) {
		t.Errorf("expected visible escaped bidi sequence \\u202e in markdown")
	}

	// Verify every table row in the affected files section has exactly 4 columns (5 unescaped '|').
	inTable := false
	for _, line := range lines {
		if line == "| Riesgo | Cambio | Archivo | Motivo |" {
			inTable = true
			continue
		}
		if inTable {
			if !strings.HasPrefix(line, "|") {
				break
			}
			unescapedPipes := countUnescapedPipes(line)
			if unescapedPipes != 5 {
				t.Errorf("table row broken (got %d unescaped pipes, want 5): %s", unescapedPipes, line)
			}
		}
	}

	// Verify backtick filename uses a fence wider than double backticks (i.e. triple backticks).
	if !strings.Contains(md, "```docs/`backtick``fence`[click](https://evil.example)<script>alert(1)</script>.md```") {
		t.Errorf("expected triple-backtick code span protecting embedded double backticks:\n%s", md)
	}
}

func TestRenderMarkdown_ExplicitCIChecksRenderedWithoutMutation(t *testing.T) {
	md, err := RenderMarkdown(ReportInput{
		Diff: DiffResult{
			BaseRef:  "main",
			BaseSHA:  "aaaaaaaaaaaa",
			HeadRef:  "HEAD",
			HeadSHA:  "bbbbbbbbbbbb",
			DiffMode: DiffModeThreeDot,
		},
		Classification: Classify(nil),
		CIChecks: []CICheck{
			{Name: "go vet ./...", Status: CICheckPass, Detail: "0 issues"},
			{Name: "go test -race -count=1 ./...", Status: CICheckNotRun, Detail: "pendiente de runner"},
		},
	})
	if err != nil {
		t.Fatalf("RenderMarkdown unexpected error: %v", err)
	}

	for _, want := range []string{
		"`go vet ./...`",
		"✅ Correcto",
		"`go test -race -count=1 ./...`",
		"⏸️ No ejecutado",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("expected CI table to contain %q:\n%s", want, md)
		}
	}
}

func TestRenderMarkdown_LargeUnicodeDiffRespects64KiBLimitAndPreservesRequiredSections(t *testing.T) {
	const (
		numHigh   = 15
		numMedium = 400
		numLow    = 1100
		total     = numHigh + numMedium + numLow
	)

	changes := make([]FileChange, 0, total)
	// Put LOW and MEDIUM before HIGH to confirm full-diff risk evaluation regardless of input order.
	for i := 0; i < numLow; i++ {
		changes = append(changes, FileChange{
			Status:     StatusAdded,
			Path:       fmt.Sprintf("docs/sección_ñandú_%04d/guía_Sofía_Núñez_Álvarez_🚀.md", i),
			Additions:  3,
			Deletions:  0,
			HasNumstat: true,
		})
	}
	for i := 0; i < numMedium; i++ {
		// Distinct top-level Unicode areas also verify area summary stays bounded.
		changes = append(changes, FileChange{
			Status:     StatusModified,
			Path:       fmt.Sprintf("módulo_área_ñ_%04d/servicio_catálogo_español.go", i),
			Additions:  5,
			Deletions:  2,
			HasNumstat: true,
		})
	}
	for i := 0; i < numHigh; i++ {
		changes = append(changes, FileChange{
			Status:     StatusModified,
			Path:       fmt.Sprintf("internal/billing/facturación_ñandú_%04d.go", i),
			Additions:  10,
			Deletions:  1,
			HasNumstat: true,
		})
	}

	cls := Classify(changes)
	md, err := RenderMarkdown(ReportInput{
		Diff: DiffResult{
			BaseRef:      "main",
			BaseSHA:      "1d147e199c8d0000000000000000000000000000",
			HeadRef:      "feat/large-unicode-diff",
			HeadSHA:      "b39d3515f9430000000000000000000000000000",
			MergeBaseSHA: "1fb22b1efa170000000000000000000000000000",
			DiffMode:     DiffModeThreeDot,
			Changes:      changes,
		},
		Classification: cls,
	})
	if err != nil {
		t.Fatalf("RenderMarkdown unexpected error: %v", err)
	}

	if len(md) > MaxReportBytes {
		t.Fatalf("report size = %d bytes, exceeds limit %d bytes", len(md), MaxReportBytes)
	}
	if !utf8.ValidString(md) {
		t.Fatalf("rendered markdown contains invalid UTF-8 sequences")
	}

	lines := strings.Split(md, "\n")
	if lines[0] != EvidencePackMarker {
		t.Fatalf("first line = %q, want %q", lines[0], EvidencePackMarker)
	}

	// Mandatory sections and complete counts must always be preserved.
	for _, want := range []string{
		"- **Nivel de riesgo:** 🔴 HIGH",
		"- **Referencia base:** `main` (`1d147e199c8d`)",
		"- **Commit analizado:** `feat/large-unicode-diff` (`b39d3515f943`)",
		fmt.Sprintf("- **Total de archivos afectados:** %d (HIGH: %d, MEDIUM: %d, LOW: %d)", total, numHigh, numMedium, numLow),
		"> **Tabla resumida:**",
		"## Comprobaciones de CI",
		"no ha ejecutado",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("truncated report missing required content %q", want)
		}
	}

	// Count rendered table data rows and verify shown + omitted == total.
	shownRows := countAffectedTableDataRows(md)
	if shownRows == 0 || shownRows >= total {
		t.Fatalf("expected partial table rows (0 < shown < %d), got %d", total, shownRows)
	}
	omitted := total - shownRows
	wantOmissionFragment := fmt.Sprintf("se muestran %d de %d archivos; se omitieron %d archivo(s)", shownRows, total, omitted)
	if !strings.Contains(md, wantOmissionFragment) {
		t.Errorf("expected omission summary %q in report", wantOmissionFragment)
	}
}

func TestRenderMarkdown_LargeDiffWithOmittedHighFilesStillComputesFullRisk(t *testing.T) {
	const totalHigh = 1000
	changes := make([]FileChange, 0, totalHigh)
	for i := 0; i < totalHigh; i++ {
		changes = append(changes, FileChange{
			Status: StatusModified,
			Path:   fmt.Sprintf("internal/auth/autenticación_crítica_Sofía_日本語_%04d.go", i),
		})
	}

	cls := Classify(changes)
	md, err := RenderMarkdown(ReportInput{
		Diff: DiffResult{
			BaseRef:  "main",
			BaseSHA:  "aaaaaaaaaaaa",
			HeadRef:  "feat/many-high-files",
			HeadSHA:  "bbbbbbbbbbbb",
			DiffMode: DiffModeThreeDot,
			Changes:  changes,
		},
		Classification: cls,
		CIChecks: []CICheck{
			{Name: "go vet ./...", Status: CICheckPass},
		},
	})
	if err != nil {
		t.Fatalf("RenderMarkdown unexpected error: %v", err)
	}

	if len(md) > MaxReportBytes {
		t.Fatalf("report size = %d bytes, exceeds limit %d bytes", len(md), MaxReportBytes)
	}
	if !utf8.ValidString(md) {
		t.Fatalf("rendered markdown contains invalid UTF-8 sequences")
	}

	shownRows := countAffectedTableDataRows(md)
	if shownRows == 0 || shownRows >= totalHigh {
		t.Fatalf("expected some HIGH rows omitted (0 < shown < %d), got %d", totalHigh, shownRows)
	}
	omitted := totalHigh - shownRows

	for _, want := range []string{
		EvidencePackMarker,
		"- **Nivel de riesgo:** 🔴 HIGH",
		fmt.Sprintf("- **Total de archivos afectados:** %d (HIGH: %d, MEDIUM: 0, LOW: 0)", totalHigh, totalHigh),
		fmt.Sprintf("se omitieron %d archivo(s) (HIGH: %d, MEDIUM: 0, LOW: 0)", omitted, omitted),
		"## Comprobaciones de CI",
		"`go vet ./...`",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("report missing %q", want)
		}
	}
}

func TestRenderMarkdown_SingleOversizedUnicodeFilenameFallsBackToOmissionOnly(t *testing.T) {
	// Single filename larger than 64 KiB using multi-byte Unicode runes.
	hugePath := "internal/auth/" + strings.Repeat("ñandú_🚀_", 6000) + ".go"
	changes := []FileChange{
		{
			Status: StatusAdded,
			Path:   hugePath,
		},
	}

	md, err := RenderMarkdown(ReportInput{
		Diff: DiffResult{
			BaseRef:  "main",
			BaseSHA:  "111111111111",
			HeadRef:  "feat/huge-name",
			HeadSHA:  "222222222222",
			DiffMode: DiffModeThreeDot,
			Changes:  changes,
		},
		Classification: Classify(changes),
	})
	if err != nil {
		t.Fatalf("RenderMarkdown unexpected error: %v", err)
	}

	if len(md) > MaxReportBytes {
		t.Fatalf("report size = %d bytes, exceeds limit %d bytes", len(md), MaxReportBytes)
	}
	if !utf8.ValidString(md) {
		t.Fatalf("rendered markdown contains invalid UTF-8 sequences")
	}
	if got := countAffectedTableDataRows(md); got != 0 {
		t.Fatalf("expected 0 rendered table rows for oversized filename, got %d", got)
	}
	for _, want := range []string{
		EvidencePackMarker,
		"- **Nivel de riesgo:** 🔴 HIGH",
		"- **Total de archivos afectados:** 1 (HIGH: 1, MEDIUM: 0, LOW: 0)",
		"se omitieron 1 de 1 archivo(s) (HIGH: 1, MEDIUM: 0, LOW: 0)",
		"## Comprobaciones de CI",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("report missing %q", want)
		}
	}
}

func TestRenderMarkdown_OversizedCIDetailReturnsError(t *testing.T) {
	cases := []struct {
		name   string
		detail string
	}{
		{
			name:   "CI detail alone exceeds 64 KiB",
			detail: strings.Repeat("log_fallo_ñandú_", 4500),
		},
		{
			name:   "CI detail pushes mandatory sections just over 64 KiB",
			detail: strings.Repeat("x", MaxReportBytes-100),
		},
	}

	changes := []FileChange{{Status: StatusModified, Path: "docs/guide.md"}}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			md, err := RenderMarkdown(ReportInput{
				Diff: DiffResult{
					BaseRef:  "main",
					BaseSHA:  "111111111111",
					HeadRef:  "HEAD",
					HeadSHA:  "222222222222",
					DiffMode: DiffModeThreeDot,
					Changes:  changes,
				},
				Classification: Classify(changes),
				CIChecks: []CICheck{
					{Name: "go test -race -count=1 ./...", Status: CICheckFail, Detail: tc.detail},
				},
			})
			if err == nil {
				t.Fatalf("expected error when mandatory sections exceed %d bytes, got report of %d bytes", MaxReportBytes, len(md))
			}
			if md != "" {
				t.Errorf("expected empty markdown on error, got %d bytes", len(md))
			}
		})
	}
}

func TestTruncateUTF8Bytes_PreservesValidUTF8(t *testing.T) {
	input := "área_ñandú_€_🚀_日本語_larga"
	for maxBytes := 1; maxBytes <= len(input)+2; maxBytes++ {
		got := truncateUTF8Bytes(input, maxBytes)
		if len(got) > maxBytes {
			t.Errorf("truncateUTF8Bytes(%d): len=%d > %d (%q)", maxBytes, len(got), maxBytes, got)
		}
		if !utf8.ValidString(got) {
			t.Errorf("truncateUTF8Bytes(%d): produced invalid UTF-8: %q", maxBytes, got)
		}
	}
}

func countAffectedTableDataRows(md string) int {
	lines := strings.Split(md, "\n")
	inTable := false
	rows := 0
	for _, line := range lines {
		if line == "| Riesgo | Cambio | Archivo | Motivo |" {
			inTable = true
			continue
		}
		if !inTable {
			continue
		}
		if line == "| --- | --- | --- | --- |" {
			continue
		}
		if !strings.HasPrefix(line, "|") {
			break
		}
		rows++
	}
	return rows
}

// countUnescapedPipes counts '|' characters that are NOT escaped by an odd number of preceding '\'.
func countUnescapedPipes(line string) int {
	count := 0
	backslashes := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\\':
			backslashes++
		case '|':
			if backslashes%2 == 0 {
				count++
			}
			backslashes = 0
		default:
			backslashes = 0
		}
	}
	return count
}
