package main

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	// EvidencePackMarker is the exact HTML comment required on line 1 of evidence-pack.md.
	EvidencePackMarker = "<!-- devexpert-evidence-pack -->"

	// MaxReportBytes is the hard size limit for the rendered Markdown report (64 KiB).
	MaxReportBytes = 64 * 1024

	maxDisplayedAreas   = 20
	maxAreaDisplayBytes = 120
)

// RenderMarkdown generates the deterministic Markdown PR Evidence Pack report bounded to 64 KiB.
// All filenames, Git references, and external check fields are treated as untrusted data.
// Risk and counts are always taken from the full ClassificationResult over all files, even when
// the affected-files table must be summarized to respect MaxReportBytes.
// If the mandatory sections alone exceed MaxReportBytes, it returns an explicit error.
func RenderMarkdown(in ReportInput) (string, error) {
	return renderMarkdownWithLimit(in, MaxReportBytes)
}

func renderMarkdownWithLimit(in ReportInput, maxBytes int) (string, error) {
	var prefix strings.Builder

	// Exact required marker on the very first line.
	prefix.WriteString(EvidencePackMarker)
	prefix.WriteString("\n\n")

	prefix.WriteString("# PR Evidence Pack\n\n")

	// Visual risk indicator and references block (always preserved).
	prefix.WriteString("## Nivel de riesgo y referencias\n\n")
	fmt.Fprintf(&prefix, "- **Nivel de riesgo:** %s\n", in.Classification.OverallRisk.Badge())
	fmt.Fprintf(&prefix, "- **Referencia base:** %s (%s)\n",
		formatUntrustedInlineCode(in.Diff.BaseRef),
		formatUntrustedInlineCode(shortSHA(in.Diff.BaseSHA)),
	)
	fmt.Fprintf(&prefix, "- **Commit analizado:** %s (%s)\n",
		formatUntrustedInlineCode(in.Diff.HeadRef),
		formatUntrustedInlineCode(shortSHA(in.Diff.HeadSHA)),
	)
	if in.Diff.MergeBaseSHA != "" {
		fmt.Fprintf(&prefix, "- **Merge-base:** %s (modo %s)\n",
			formatUntrustedInlineCode(shortSHA(in.Diff.MergeBaseSHA)),
			formatUntrustedInlineCode(string(in.Diff.DiffMode)),
		)
	} else if in.Diff.DiffMode != "" {
		fmt.Fprintf(&prefix, "- **Modo de diff:** %s\n",
			formatUntrustedInlineCode(string(in.Diff.DiffMode)),
		)
	}
	prefix.WriteString("\n")

	// Deterministic summary of the change with complete counts (always preserved).
	prefix.WriteString("## Resumen determinista del cambio\n\n")
	writeDeterministicSummary(&prefix, in.Classification)
	prefix.WriteString("\n")

	// Section heading for affected files table.
	prefix.WriteString("## Archivos afectados y motivo de clasificación\n\n")

	// Independent CI checks section (always preserved, reserved before budgeting the table).
	var suffix strings.Builder
	suffix.WriteString("\n## Comprobaciones de CI\n\n")
	writeCIChecksSection(&suffix, in.CIChecks)

	prefixStr := prefix.String()
	suffixStr := suffix.String()
	mandatoryBytes := len(prefixStr) + len(suffixStr)
	if mandatoryBytes > maxBytes {
		return "", fmt.Errorf("las secciones obligatorias del informe superan el límite máximo de %d bytes (%d bytes)", maxBytes, mandatoryBytes)
	}

	tableBudget := maxBytes - mandatoryBytes
	tableStr := buildAffectedFilesSection(in.Classification, tableBudget)

	report := prefixStr + tableStr + suffixStr
	if len(report) > maxBytes {
		return "", fmt.Errorf("el informe final supera el límite máximo de %d bytes (%d bytes) incluso tras resumir la tabla", maxBytes, len(report))
	}
	return report, nil
}

func writeDeterministicSummary(b *strings.Builder, c ClassificationResult) {
	total := len(c.Files)
	if total == 0 {
		b.WriteString("- No se detectaron archivos modificados entre las referencias analizadas.\n")
		b.WriteString("- Clasificación resultante: **🟢 LOW** (sin cambios en el diff).\n")
		return
	}

	var added, modified, deleted, renamed, copied, other int
	var totalAdditions, totalDeletions, binaryFiles int
	hasAnyNumstat := false

	areaSet := make(map[string]struct{})
	topRulesSet := make(map[string]struct{})

	for _, f := range c.Files {
		switch f.Change.Status {
		case StatusAdded:
			added++
		case StatusModified:
			modified++
		case StatusDeleted:
			deleted++
		case StatusRenamed:
			renamed++
		case StatusCopied:
			copied++
		default:
			other++
		}

		if f.Change.HasNumstat {
			hasAnyNumstat = true
			if f.Change.IsBinary {
				binaryFiles++
			} else {
				totalAdditions += f.Change.Additions
				totalDeletions += f.Change.Deletions
			}
		}

		areaSet[extractArea(f.Change.Path)] = struct{}{}
		if f.Change.OldPath != "" {
			areaSet[extractArea(f.Change.OldPath)] = struct{}{}
		}

		if f.Risk == c.OverallRisk {
			topRulesSet[f.Reason] = struct{}{}
		}
	}

	fmt.Fprintf(b, "- **Total de archivos afectados:** %d (HIGH: %d, MEDIUM: %d, LOW: %d)\n",
		total, c.HighCount, c.MediumCount, c.LowCount)

	var ops []string
	if added > 0 {
		ops = append(ops, fmt.Sprintf("%d añadidos", added))
	}
	if modified > 0 {
		ops = append(ops, fmt.Sprintf("%d modificados", modified))
	}
	if deleted > 0 {
		ops = append(ops, fmt.Sprintf("%d eliminados", deleted))
	}
	if renamed > 0 {
		ops = append(ops, fmt.Sprintf("%d renombrados", renamed))
	}
	if copied > 0 {
		ops = append(ops, fmt.Sprintf("%d copiados", copied))
	}
	if other > 0 {
		ops = append(ops, fmt.Sprintf("%d otros", other))
	}
	fmt.Fprintf(b, "- **Operaciones detectadas:** %s.\n", strings.Join(ops, ", "))

	if hasAnyNumstat {
		if binaryFiles > 0 {
			fmt.Fprintf(b, "- **Volumen del diff:** +%d / -%d líneas (%d archivo(s) binario(s)).\n",
				totalAdditions, totalDeletions, binaryFiles)
		} else {
			fmt.Fprintf(b, "- **Volumen del diff:** +%d / -%d líneas.\n", totalAdditions, totalDeletions)
		}
	}

	areas := sortedKeys(areaSet)
	shownAreas := areas
	omittedAreas := 0
	if len(areas) > maxDisplayedAreas {
		shownAreas = areas[:maxDisplayedAreas]
		omittedAreas = len(areas) - maxDisplayedAreas
	}
	formattedAreas := make([]string, len(shownAreas))
	for i, a := range shownAreas {
		formattedAreas[i] = formatUntrustedInlineCode(truncateUTF8Bytes(a, maxAreaDisplayBytes))
	}
	if omittedAreas > 0 {
		fmt.Fprintf(b, "- **Áreas afectadas:** %s y %d área(s) más.\n", strings.Join(formattedAreas, ", "), omittedAreas)
	} else {
		fmt.Fprintf(b, "- **Áreas afectadas:** %s.\n", strings.Join(formattedAreas, ", "))
	}

	topReasons := sortedKeys(topRulesSet)
	fmt.Fprintf(b, "- **Motivo determinante (%s):** %s.\n",
		c.OverallRisk.String(),
		strings.Join(topReasons, "; "),
	)
}

func buildAffectedFilesSection(c ClassificationResult, budget int) string {
	total := len(c.Files)
	if total == 0 {
		return "No hay archivos modificados en el rango analizado.\n"
	}

	const tableHeader = "| Riesgo | Cambio | Archivo | Motivo |\n| --- | --- | --- | --- |\n"

	// Fast path: check whether all rows fit without needing an omission notice.
	var fullRows strings.Builder
	fitsAll := len(tableHeader) <= budget
	if fitsAll {
		for _, f := range c.Files {
			row := formatAffectedFileRow(f)
			if len(tableHeader)+fullRows.Len()+len(row) > budget {
				fitsAll = false
				break
			}
			fullRows.WriteString(row)
		}
		if fitsAll {
			return tableHeader + fullRows.String()
		}
	}

	// Budget exceeded: include the highest-priority prefix of rows that fits alongside the omission notice.
	var rows strings.Builder
	omittedHigh := c.HighCount
	omittedMedium := c.MediumCount
	omittedLow := c.LowCount
	shown := 0

	for i, f := range c.Files {
		row := formatAffectedFileRow(f)

		nextHigh, nextMedium, nextLow := omittedHigh, omittedMedium, omittedLow
		switch f.Risk {
		case RiskHigh:
			nextHigh--
		case RiskMedium:
			nextMedium--
		case RiskLow:
			nextLow--
		}

		remainingAfter := total - (i + 1)
		notice := "\n" + formatOmissionNotice(i+1, total, remainingAfter, nextHigh, nextMedium, nextLow)
		if len(tableHeader)+rows.Len()+len(row)+len(notice) > budget {
			break
		}

		rows.WriteString(row)
		omittedHigh, omittedMedium, omittedLow = nextHigh, nextMedium, nextLow
		shown = i + 1
	}

	omitted := total - shown
	if shown == 0 {
		return formatOmissionOnlyNotice(total, omitted, omittedHigh, omittedMedium, omittedLow)
	}

	return tableHeader + rows.String() + "\n" + formatOmissionNotice(shown, total, omitted, omittedHigh, omittedMedium, omittedLow)
}

func formatAffectedFileRow(f ClassifiedFile) string {
	var fileCell string
	if f.Change.OldPath != "" {
		fileCell = formatUntrustedTableCode(f.Change.OldPath) + " -> " + formatUntrustedTableCode(f.Change.Path)
	} else {
		fileCell = formatUntrustedTableCode(f.Change.Path)
	}

	return fmt.Sprintf("| %s | %s | %s | %s |\n",
		f.Risk.Badge(),
		escapeTableText(f.Change.Status.LabelSpanish()),
		fileCell,
		escapeTableText(f.Reason),
	)
}

func formatOmissionNotice(shown, total, omitted, omittedHigh, omittedMedium, omittedLow int) string {
	return fmt.Sprintf(
		"> **Tabla resumida:** se muestran %d de %d archivos; se omitieron %d archivo(s) (HIGH: %d, MEDIUM: %d, LOW: %d) para respetar el límite de 64 KiB (65536 bytes). El riesgo global y los recuentos incluyen todos los archivos.\n",
		shown, total, omitted, omittedHigh, omittedMedium, omittedLow,
	)
}

func formatOmissionOnlyNotice(total, omitted, omittedHigh, omittedMedium, omittedLow int) string {
	return fmt.Sprintf(
		"> **Tabla resumida:** se omitieron %d de %d archivo(s) (HIGH: %d, MEDIUM: %d, LOW: %d) para respetar el límite de 64 KiB (65536 bytes). El riesgo global y los recuentos incluyen todos los archivos.\n",
		omitted, total, omittedHigh, omittedMedium, omittedLow,
	)
}

func writeCIChecksSection(b *strings.Builder, checks []CICheck) {
	if len(checks) == 0 {
		b.WriteString("> **Estado:** No ejecutadas en esta generación.\n\n")
		b.WriteString("Este generador **no ha ejecutado** pruebas ni comprobaciones de CI y no fabrica resultados. ")
		b.WriteString("Los resultados verificados deben completarse tras ejecutar el pipeline de CI (por ejemplo, `go vet ./...` y `go test -race -count=1 ./...`).\n")
		return
	}

	b.WriteString("| Comprobación | Estado | Detalle |\n")
	b.WriteString("| --- | --- | --- |\n")

	for _, chk := range checks {
		detail := "—"
		if strings.TrimSpace(chk.Detail) != "" {
			detail = formatUntrustedTableCode(chk.Detail)
		}
		fmt.Fprintf(b, "| %s | %s | %s |\n",
			formatUntrustedTableCode(chk.Name),
			formatCICheckStatus(chk.Status),
			detail,
		)
	}
}

func formatCICheckStatus(status CICheckStatus) string {
	switch status {
	case CICheckPass:
		return "✅ Correcto"
	case CICheckFail:
		return "❌ Fallido"
	case CICheckSkipped:
		return "⏭️ Omitido"
	case CICheckNotRun:
		return "⏸️ No ejecutado"
	default:
		return "⏸️ No ejecutado"
	}
}

func extractArea(rawPath string) string {
	norm, ok := normalizeRepoPath(rawPath)
	if !ok {
		return rawPath
	}
	parts := strings.Split(norm, "/")
	if len(parts) == 1 {
		return parts[0]
	}
	if parts[0] == "internal" && len(parts) >= 2 {
		if parts[1] == "legacy" && len(parts) >= 3 {
			return "internal/legacy/" + parts[2] + "/"
		}
		return "internal/" + parts[1] + "/"
	}
	if parts[0] == ".github" && len(parts) >= 2 {
		return ".github/" + parts[1] + "/"
	}
	return parts[0] + "/"
}

func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func sortedKeys(m map[string]struct{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// truncateUTF8Bytes trims s to at most maxBytes bytes without splitting multi-byte UTF-8 runes.
func truncateUTF8Bytes(s string, maxBytes int) string {
	if len(s) <= maxBytes || maxBytes <= 0 {
		return s
	}
	const ellipsis = "..."
	if maxBytes <= len(ellipsis) {
		return ellipsis[:maxBytes]
	}
	limit := maxBytes - len(ellipsis)
	cut := 0
	for i, r := range s {
		runeLen := utf8.RuneLen(r)
		if runeLen < 0 {
			runeLen = 1
		}
		if i+runeLen > limit {
			break
		}
		cut = i + runeLen
	}
	return s[:cut] + ellipsis
}

// sanitizeControlAndBidi replaces ASCII control characters and Unicode bidirectional
// override characters with visible escape sequences so untrusted strings cannot break
// Markdown structure, inject newlines, or spoof text direction.
func sanitizeControlAndBidi(s string) string {
	var b strings.Builder
	b.Grow(len(s))

	for _, r := range s {
		switch {
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		case isBidiOrUnsafeFormatRune(r):
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}

	return b.String()
}

func isBidiOrUnsafeFormatRune(r rune) bool {
	switch {
	case r == 0x061c: // Arabic Letter Mark
		return true
	case r == 0x200e || r == 0x200f: // LRM, RLM
		return true
	case r >= 0x202a && r <= 0x202e: // LRE, RLE, PDF, LRO, RLO
		return true
	case r >= 0x2066 && r <= 0x2069: // LRI, RLI, FSI, PDI
		return true
	case r == 0xfeff: // BOM / ZWNBSP
		return true
	default:
		return false
	}
}

// formatUntrustedInlineCode safely wraps an untrusted string inside a CommonMark code span.
// Using a dynamic backtick fence longer than any backtick run in the content prevents
// breakout into arbitrary Markdown or HTML.
func formatUntrustedInlineCode(s string) string {
	safe := sanitizeControlAndBidi(s)
	return wrapInCodeSpan(safe)
}

// formatUntrustedTableCode safely wraps an untrusted string for placement inside a GFM table cell.
// Pipes are escaped with an odd number of backslashes so neither cmark-gfm nor other
// Markdown table parsers split the cell before inline code span parsing.
func formatUntrustedTableCode(s string) string {
	safe := sanitizeControlAndBidi(s)
	safe = escapePipesForTable(safe)
	return wrapInCodeSpan(safe)
}

func escapePipesForTable(s string) string {
	if !strings.ContainsRune(s, '|') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 4)
	backslashes := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			backslashes++
			b.WriteByte('\\')
		case '|':
			// Double any preceding backslashes and add one more so total backslashes
			// before '|' is always 2*k+1 (odd), preventing table cell splitting across parsers.
			for j := 0; j < backslashes; j++ {
				b.WriteByte('\\')
			}
			b.WriteString(`\|`)
			backslashes = 0
		default:
			backslashes = 0
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func wrapInCodeSpan(s string) string {
	maxRun := 0
	curRun := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '`' {
			curRun++
			if curRun > maxRun {
				maxRun = curRun
			}
		} else {
			curRun = 0
		}
	}

	fence := strings.Repeat("`", maxRun+1)
	needsPad := len(s) > 0 && (s[0] == '`' || s[len(s)-1] == '`' || (s[0] == ' ' && s[len(s)-1] == ' '))
	if needsPad {
		return fence + " " + s + " " + fence
	}
	return fence + s + fence
}

func escapeTableText(s string) string {
	safe := sanitizeControlAndBidi(s)
	safe = strings.ReplaceAll(safe, "|", `\|`)
	return safe
}
