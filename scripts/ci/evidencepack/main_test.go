package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCLI_EndToEndAndFailClosedOnGitError(t *testing.T) {
	repo := initTestGitRepo(t)
	writeRepoFile(t, repo, "README.md", "base\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-m", "base")
	gitRun(t, repo, "branch", "-M", "main")

	gitRun(t, repo, "checkout", "-b", "feat/docs-only")
	writeRepoFile(t, repo, "docs/guide.md", "guía\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-m", "docs")

	// 1. Positional args generate evidence-pack.md cleanly.
	outFile := filepath.Join(t.TempDir(), "evidence-pack.md")
	var stdout, stderr bytes.Buffer
	code := runCLI(context.Background(), []string{"-repo", repo, "-out", outFile, "main", "feat/docs-only"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("runCLI success case exit code = %d, stderr = %s", code, stderr.String())
	}

	raw, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("read generated report: %v", err)
	}
	content := string(raw)
	if !strings.HasPrefix(content, EvidencePackMarker+"\n") {
		t.Errorf("report does not start with exact marker: %q", content[:min(len(content), 60)])
	}
	if !strings.Contains(content, "🟢 LOW") {
		t.Errorf("expected LOW risk badge in report:\n%s", content)
	}

	// 2. Git diff error MUST fail with non-zero exit code and MUST NOT create a LOW report.
	errOutFile := filepath.Join(t.TempDir(), "should-not-exist.md")
	stdout.Reset()
	stderr.Reset()
	code = runCLI(context.Background(), []string{"-repo", repo, "-out", errOutFile, "-base", "main", "-head", "nonexistent-ref"}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected non-zero exit code for invalid ref, got 0")
	}
	if _, err := os.Stat(errOutFile); !os.IsNotExist(err) {
		t.Fatalf("error case must not write report file %s", errOutFile)
	}

	// 3. Invalid CLI arguments return exit code 2.
	stdout.Reset()
	stderr.Reset()
	code = runCLI(context.Background(), []string{"-repo", repo, "only-one-ref"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("expected exit code 2 for missing second ref, got %d", code)
	}

	// 4. Oversized mandatory CI check detail MUST fail before writing to disk or stdout.
	oversizedDetail := strings.Repeat("detalle_ci_muy_largo_ñ_", 3500)
	oversizedOutFile := filepath.Join(t.TempDir(), "oversized-should-not-exist.md")
	stdout.Reset()
	stderr.Reset()
	code = runCLI(context.Background(), []string{
		"-repo", repo,
		"-out", oversizedOutFile,
		"-ci-check", "go test -race ./...=fail:" + oversizedDetail,
		"main", "feat/docs-only",
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("expected exit code 1 for oversized CI detail (file output), got %d (stderr=%s)", code, stderr.String())
	}
	if _, err := os.Stat(oversizedOutFile); !os.IsNotExist(err) {
		t.Fatalf("oversized report must not be written to disk: %s", oversizedOutFile)
	}
	if stdout.Len() != 0 {
		t.Fatalf("oversized report must not write to stdout on error, got %d bytes", stdout.Len())
	}
	if !strings.Contains(stderr.String(), "65536") {
		t.Errorf("expected explicit 65536-byte limit error on stderr, got: %s", stderr.String())
	}

	// Same check with stdout mode (-out -): nothing written to stdout.
	stdout.Reset()
	stderr.Reset()
	code = runCLI(context.Background(), []string{
		"-repo", repo,
		"-out", "-",
		"-ci-check", "go test -race ./...=fail:" + oversizedDetail,
		"main", "feat/docs-only",
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("expected exit code 1 for oversized CI detail (stdout output), got %d", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("oversized report must not write anything to stdout, got %d bytes", stdout.Len())
	}
}

func TestCICheckFlag_SupportsEqualsInCheckNameAndDetail(t *testing.T) {
	var checks ciCheckFlag
	inputs := []string{
		"go vet ./...=pass",
		"go test -race -count=1 ./...=fail:exit_code=1",
		"go test -race -count=1 ./...=pass:result=ok",
	}
	for _, raw := range inputs {
		if err := checks.Set(raw); err != nil {
			t.Fatalf("Set(%q) unexpected error: %v", raw, err)
		}
	}

	if len(checks) != 3 {
		t.Fatalf("len(checks) = %d, want 3", len(checks))
	}
	if checks[0].Name != "go vet ./..." || checks[0].Status != CICheckPass || checks[0].Detail != "" {
		t.Errorf("check 0 = %+v", checks[0])
	}
	if checks[1].Name != "go test -race -count=1 ./..." || checks[1].Status != CICheckFail || checks[1].Detail != "exit_code=1" {
		t.Errorf("check 1 = %+v", checks[1])
	}
	if checks[2].Name != "go test -race -count=1 ./..." || checks[2].Status != CICheckPass || checks[2].Detail != "result=ok" {
		t.Errorf("check 2 = %+v", checks[2])
	}

	if err := checks.Set("go test -race -count=1 ./...=invalid"); err == nil {
		t.Fatalf("expected error for invalid status")
	}
}
