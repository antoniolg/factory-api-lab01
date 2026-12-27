package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type ciCheckFlag []CICheck

func (f *ciCheckFlag) String() string {
	return fmt.Sprintf("%d checks", len(*f))
}

// Set parses "<name>=<status>[:<detail>]" where status is pass|fail|skipped|not_run.
// Supports check names containing '=' (e.g. "go test -race -count=1 ./...=pass").
func (f *ciCheckFlag) Set(raw string) error {
	for idx := 0; idx < len(raw); idx++ {
		if raw[idx] != '=' {
			continue
		}
		name := strings.TrimSpace(raw[:idx])
		rest := strings.TrimSpace(raw[idx+1:])
		if name == "" || rest == "" {
			continue
		}

		statusStr := rest
		detail := ""
		if colon := strings.IndexByte(rest, ':'); colon >= 0 {
			statusStr = strings.TrimSpace(rest[:colon])
			detail = strings.TrimSpace(rest[colon+1:])
		}

		status, ok := parseCICheckStatus(statusStr)
		if !ok {
			continue
		}

		*f = append(*f, CICheck{
			Name:   name,
			Status: status,
			Detail: detail,
		})
		return nil
	}

	return fmt.Errorf("formato o estado inválido para -ci-check %q (esperado nombre=pass|fail|skipped|not_run[:detalle])", raw)
}

func parseCICheckStatus(raw string) (CICheckStatus, bool) {
	switch strings.ToLower(raw) {
	case "pass", "passed", "ok":
		return CICheckPass, true
	case "fail", "failed", "error":
		return CICheckFail, true
	case "skipped", "skip":
		return CICheckSkipped, true
	case "not_run", "pending":
		return CICheckNotRun, true
	default:
		return "", false
	}
}

func main() {
	os.Exit(runCLI(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

func runCLI(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("evidencepack", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		baseRef  string
		headRef  string
		outPath  string
		repoDir  string
		diffMode string
		ciChecks ciCheckFlag
	)

	fs.StringVar(&baseRef, "base", "", "Referencia Git base (ej. main, origin/main o SHA)")
	fs.StringVar(&headRef, "head", "", "Referencia Git o commit analizado (ej. HEAD o nombre de rama)")
	fs.StringVar(&outPath, "out", "evidence-pack.md", "Ruta del archivo Markdown de salida ('-' para stdout)")
	fs.StringVar(&repoDir, "repo", ".", "Directorio del repositorio Git")
	fs.StringVar(&diffMode, "diff-mode", string(DiffModeThreeDot), "Modo de diff: three-dot (base...head) o two-dot (base..head)")
	fs.Var(&ciChecks, "ci-check", "Resultado real de una comprobación de CI en formato nombre=pass|fail|skipped|not_run[:detalle] (repetible)")

	fs.Usage = func() {
		fmt.Fprintln(stderr, "Uso:")
		fmt.Fprintln(stderr, "  evidencepack [flags] <base-ref> <head-ref>")
		fmt.Fprintln(stderr, "  evidencepack -base <base-ref> -head <head-ref> [-out evidence-pack.md]")
		fmt.Fprintln(stderr, "\nFlags:")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	pos := fs.Args()
	switch {
	case baseRef == "" && headRef == "" && len(pos) == 2:
		baseRef = pos[0]
		headRef = pos[1]
	case baseRef != "" && headRef != "" && len(pos) == 0:
		// Both provided via flags.
	default:
		fmt.Fprintln(stderr, "error: debes indicar exactamente dos referencias Git (mediante -base/-head o dos argumentos posicionales <base> <head>).")
		fs.Usage()
		return 2
	}

	reader := GitReader{RepoDir: repoDir}
	diffRes, err := reader.ReadDiff(ctx, baseRef, headRef, DiffMode(diffMode))
	if err != nil {
		fmt.Fprintf(stderr, "error obteniendo diff de Git: %v\n", err)
		return 1
	}

	classification := Classify(diffRes.Changes)
	markdown, err := RenderMarkdown(ReportInput{
		Diff:           diffRes,
		Classification: classification,
		CIChecks:       ciChecks,
	})
	if err != nil {
		fmt.Fprintf(stderr, "error generando informe Markdown: %v\n", err)
		return 1
	}

	if outPath == "-" {
		if _, err := io.WriteString(stdout, markdown); err != nil {
			fmt.Fprintf(stderr, "error escribiendo informe por stdout: %v\n", err)
			return 1
		}
		return 0
	}

	if err := writeReportFile(outPath, markdown); err != nil {
		fmt.Fprintf(stderr, "error escribiendo %s: %v\n", outPath, err)
		return 1
	}

	fmt.Fprintf(stdout, "Evidence pack generado en %s (riesgo: %s, archivos: %d)\n",
		outPath, classification.OverallRisk.String(), len(classification.Files))
	return 0
}

func writeReportFile(outPath, content string) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(outPath, []byte(content), 0o644)
}
