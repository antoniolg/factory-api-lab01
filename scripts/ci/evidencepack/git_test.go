package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseNameStatusZ_SpecialFilenamesAndOperations(t *testing.T) {
	raw := []byte(
		"A\x00docs/archivo con espacios.md\x00" +
			"M\x00internal/auth/quote \"and\" `tick` | pipe.go\x00" +
			"D\x00migrations/001_ñandú.sql\x00" +
			"R100\x00internal/billing/old\tname.go\x00docs/new\nline.md\x00" +
			"C090\x00internal/http/auth_handler.go\x00docs/copy.go\x00",
	)

	changes, err := parseNameStatusZ(raw)
	if err != nil {
		t.Fatalf("parseNameStatusZ unexpected error: %v", err)
	}
	if len(changes) != 5 {
		t.Fatalf("len(changes) = %d, want 5", len(changes))
	}

	if changes[0].Status != StatusAdded || changes[0].Path != "docs/archivo con espacios.md" {
		t.Errorf("entry 0 = %+v", changes[0])
	}
	if changes[1].Status != StatusModified || changes[1].Path != "internal/auth/quote \"and\" `tick` | pipe.go" {
		t.Errorf("entry 1 = %+v", changes[1])
	}
	if changes[2].Status != StatusDeleted || changes[2].Path != "migrations/001_ñandú.sql" {
		t.Errorf("entry 2 = %+v", changes[2])
	}
	if changes[3].Status != StatusRenamed || changes[3].OldPath != "internal/billing/old\tname.go" || changes[3].Path != "docs/new\nline.md" {
		t.Errorf("entry 3 = %+v", changes[3])
	}
	if changes[4].Status != StatusCopied || changes[4].OldPath != "internal/http/auth_handler.go" || changes[4].Path != "docs/copy.go" {
		t.Errorf("entry 4 = %+v", changes[4])
	}
}

func TestParseNameStatusZ_TruncatedReturnsError(t *testing.T) {
	cases := []struct {
		name string
		raw  []byte
	}{
		{name: "missing path for M", raw: []byte("M\x00")},
		{name: "missing destination for R100", raw: []byte("R100\x00old.go\x00")},
		{name: "empty path for A", raw: []byte("A\x00\x00")},
		{name: "empty status", raw: []byte("\x00foo.go\x00")},
		{name: "single NUL byte", raw: []byte{0}},
		{name: "missing trailing NUL on modified path", raw: []byte("M\x00internal/http/middleware.g")},
		{name: "missing trailing NUL on unicode path", raw: []byte("A\x00docs/Sofía_Núñez_Álvarez.md")},
		{name: "missing trailing NUL on rename destination", raw: []byte("R100\x00internal/auth/jwt.go\x00docs/copia_ñandú.md")},
		{name: "missing trailing NUL on status only", raw: []byte("M")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseNameStatusZ(tc.raw); err == nil {
				t.Fatalf("parseNameStatusZ(%q) expected error, got nil", tc.raw)
			}
		})
	}
}

func TestParseNumstatZ_TruncatedReturnsError(t *testing.T) {
	cases := []struct {
		name string
		raw  []byte
	}{
		{name: "missing trailing NUL on standard entry", raw: []byte("12\t3\tinternal/auth/jwt.go")},
		{name: "missing trailing NUL on unicode path", raw: []byte("4\t1\tdocs/guía_española_🚀.md")},
		{name: "missing trailing NUL on binary entry", raw: []byte("-\t-\tassets/ícono_ñ.png")},
		{name: "missing trailing NUL on rename destination", raw: []byte("5\t2\t\x00internal/auth/old.go\x00docs/new_ñ.md")},
		{name: "truncated rename missing destination", raw: []byte("5\t2\t\x00internal/auth/old.go\x00")},
		{name: "single NUL byte", raw: []byte{0}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseNumstatZ(tc.raw); err == nil {
				t.Fatalf("parseNumstatZ(%q) expected error, got nil", tc.raw)
			}
		})
	}
}

func TestParseNumstatZ_NormalBinaryAndRenamedWithSpecialNames(t *testing.T) {
	raw := []byte(
		"12\t3\tdocs/tab\tin\tname.md\x00" +
			"-\t-\tassets/logo.png\x00" +
			"5\t2\t\x00internal/auth/old\nfile.go\x00docs/new\tfile.md\x00",
	)

	entries, err := parseNumstatZ(raw)
	if err != nil {
		t.Fatalf("parseNumstatZ unexpected error: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("len(entries) = %d, want 3", len(entries))
	}

	if entries[0].Additions != 12 || entries[0].Deletions != 3 || entries[0].Path != "docs/tab\tin\tname.md" {
		t.Errorf("entry 0 = %+v", entries[0])
	}
	if !entries[1].IsBinary || entries[1].Path != "assets/logo.png" {
		t.Errorf("entry 1 = %+v", entries[1])
	}
	if entries[2].Additions != 5 || entries[2].Deletions != 2 || entries[2].OldPath != "internal/auth/old\nfile.go" || entries[2].Path != "docs/new\tfile.md" {
		t.Errorf("entry 2 = %+v", entries[2])
	}
}

func TestGitReader_ReadDiff_RealRepository(t *testing.T) {
	repo := initTestGitRepo(t)

	// Base commit
	writeRepoFile(t, repo, "README.md", "# Base\n")
	writeRepoFile(t, repo, "internal/auth/jwt.go", "package auth\n\nfunc Sign() string { return \"ok\" }\n")
	writeRepoFile(t, repo, "internal/catalog/store.go", "package catalog\n")
	writeRepoFile(t, repo, "docs/old guide.md", "Old content\nline 2\nline 3\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-m", "initial")
	gitRun(t, repo, "branch", "-M", "main")

	// Feature branch with add, modify, delete, rename, and special filenames
	gitRun(t, repo, "checkout", "-b", "feat/sample")
	// Modify
	writeRepoFile(t, repo, "README.md", "# Updated\nMore docs\n")
	// Delete
	if err := os.Remove(filepath.Join(repo, "internal/catalog/store.go")); err != nil {
		t.Fatalf("remove file: %v", err)
	}
	// Rename HIGH -> LOW (identical content for R100)
	if err := os.MkdirAll(filepath.Join(repo, "docs"), 0o755); err != nil {
		t.Fatalf("mkdir docs: %v", err)
	}
	if err := os.Rename(
		filepath.Join(repo, "internal/auth/jwt.go"),
		filepath.Join(repo, "docs/moved_jwt.txt"),
	); err != nil {
		t.Fatalf("rename file: %v", err)
	}
	// Add special filename with spaces, quotes, pipe, backtick, accents, and tab
	specialName := "docs/guía 'especial' `test` | col\t1.md"
	writeRepoFile(t, repo, specialName, "Hola Sofía\n")

	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-m", "feature changes")

	// Advance main independently so three-dot vs two-dot diverges
	gitRun(t, repo, "checkout", "main")
	writeRepoFile(t, repo, ".github/workflows/main-only.yml", "name: MainOnly\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-m", "main-only workflow")

	reader := GitReader{RepoDir: repo}

	// Three-dot diff should NOT include .github/workflows/main-only.yml as deleted
	diffRes, err := reader.ReadDiff(context.Background(), "main", "feat/sample", DiffModeThreeDot)
	if err != nil {
		t.Fatalf("ReadDiff three-dot error: %v", err)
	}
	if diffRes.BaseSHA == "" || diffRes.HeadSHA == "" || diffRes.MergeBaseSHA == "" {
		t.Fatalf("expected non-empty SHAs: %+v", diffRes)
	}

	byPath := make(map[string]FileChange, len(diffRes.Changes))
	for _, ch := range diffRes.Changes {
		byPath[ch.Path] = ch
	}

	if len(diffRes.Changes) != 4 {
		t.Fatalf("got %d changes (%+v), want 4", len(diffRes.Changes), diffRes.Changes)
	}

	if ch, ok := byPath[specialName]; !ok || ch.Status != StatusAdded || !ch.HasNumstat || ch.Additions != 1 {
		t.Errorf("special filename change mismatch: %+v (found=%v)", ch, ok)
	}
	if ch, ok := byPath["docs/moved_jwt.txt"]; !ok || ch.Status != StatusRenamed || ch.OldPath != "internal/auth/jwt.go" {
		t.Errorf("renamed change mismatch: %+v (found=%v)", ch, ok)
	}
	if ch, ok := byPath["internal/catalog/store.go"]; !ok || ch.Status != StatusDeleted {
		t.Errorf("deleted change mismatch: %+v (found=%v)", ch, ok)
	}

	// Verify classification of the real diff detects HIGH from the renamed original path!
	cls := Classify(diffRes.Changes)
	if cls.OverallRisk != RiskHigh {
		t.Errorf("expected OverallRisk HIGH due to rename from internal/auth/jwt.go, got %s", cls.OverallRisk)
	}
}

func TestGitReader_ReadDiff_ErrorsDoNotReturnSuccess(t *testing.T) {
	repo := initTestGitRepo(t)
	writeRepoFile(t, repo, "README.md", "# Hi\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-m", "init")

	reader := GitReader{RepoDir: repo}

	cases := []struct {
		name string
		base string
		head string
		mode DiffMode
	}{
		{name: "invalid base ref", base: "refs/heads/does-not-exist", head: "HEAD", mode: DiffModeThreeDot},
		{name: "invalid head ref", base: "HEAD", head: "deadbeefdeadbeefdeadbeef", mode: DiffModeThreeDot},
		{name: "flag injection in base", base: "--output=/tmp/evil", head: "HEAD", mode: DiffModeThreeDot},
		{name: "flag injection in head", base: "HEAD", head: "--stat", mode: DiffModeThreeDot},
		{name: "empty base", base: "", head: "HEAD", mode: DiffModeThreeDot},
		{name: "unsupported diff mode", base: "HEAD", head: "HEAD", mode: DiffMode("invalid")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := reader.ReadDiff(context.Background(), tc.base, tc.head, tc.mode); err == nil {
				t.Fatalf("ReadDiff(%q, %q) expected error, got nil", tc.base, tc.head)
			}
		})
	}

	// Non-git directory must also fail
	nonGitReader := GitReader{RepoDir: t.TempDir()}
	if _, err := nonGitReader.ReadDiff(context.Background(), "HEAD", "HEAD", DiffModeThreeDot); err == nil {
		t.Fatalf("ReadDiff in non-git directory expected error, got nil")
	}
}

func initTestGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitRun(t, dir, "init")
	gitRun(t, dir, "config", "user.name", "Test User")
	gitRun(t, dir, "config", "user.email", "test@example.com")
	return dir
}

func writeRepoFile(t *testing.T, repo, relPath, content string) {
	t.Helper()
	full := filepath.Join(repo, relPath)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
}
