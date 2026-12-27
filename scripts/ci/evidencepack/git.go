package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// GitReader extracts diff metadata and changed files from a Git repository.
type GitReader struct {
	RepoDir string
}

// ReadDiff resolves baseRef and headRef and reads all changed files using git diff.
// Any Git or parsing error is returned explicitly so callers never degrade failures to LOW.
func (g GitReader) ReadDiff(ctx context.Context, baseRef, headRef string, mode DiffMode) (DiffResult, error) {
	if err := validateGitRefArg(baseRef, "base"); err != nil {
		return DiffResult{}, err
	}
	if err := validateGitRefArg(headRef, "head"); err != nil {
		return DiffResult{}, err
	}
	if mode == "" {
		mode = DiffModeThreeDot
	}
	if mode != DiffModeThreeDot && mode != DiffModeTwoDot {
		return DiffResult{}, fmt.Errorf("modo de diff no soportado: %q", mode)
	}

	baseSHA, err := g.resolveCommit(ctx, baseRef)
	if err != nil {
		return DiffResult{}, fmt.Errorf("no se pudo resolver la referencia base %q: %w", baseRef, err)
	}

	headSHA, err := g.resolveCommit(ctx, headRef)
	if err != nil {
		return DiffResult{}, fmt.Errorf("no se pudo resolver la referencia head %q: %w", headRef, err)
	}

	var diffRange string
	var mergeBaseSHA string

	if mode == DiffModeThreeDot {
		mb, err := g.runGit(ctx, "merge-base", baseSHA, headSHA)
		if err != nil {
			return DiffResult{}, fmt.Errorf("no se pudo calcular merge-base entre %q y %q: %w", baseRef, headRef, err)
		}
		mergeBaseSHA = strings.TrimSpace(string(mb))
		if mergeBaseSHA == "" {
			return DiffResult{}, fmt.Errorf("merge-base vacío entre %q y %q", baseRef, headRef)
		}
		diffRange = baseSHA + "..." + headSHA
	} else {
		diffRange = baseSHA + ".." + headSHA
	}

	nameStatusRaw, err := g.runGit(ctx, "-c", "core.quotepath=false", "diff", "--name-status", "-z", "-M", diffRange, "--")
	if err != nil {
		return DiffResult{}, fmt.Errorf("error ejecutando git diff --name-status entre %q y %q: %w", baseRef, headRef, err)
	}

	changes, err := parseNameStatusZ(nameStatusRaw)
	if err != nil {
		return DiffResult{}, fmt.Errorf("error parseando salida de git diff --name-status: %w", err)
	}

	numstatRaw, err := g.runGit(ctx, "-c", "core.quotepath=false", "diff", "--numstat", "-z", "-M", diffRange, "--")
	if err != nil {
		return DiffResult{}, fmt.Errorf("error ejecutando git diff --numstat entre %q y %q: %w", baseRef, headRef, err)
	}

	stats, err := parseNumstatZ(numstatRaw)
	if err != nil {
		return DiffResult{}, fmt.Errorf("error parseando salida de git diff --numstat: %w", err)
	}

	applyNumstats(changes, stats)

	return DiffResult{
		BaseRef:      baseRef,
		BaseSHA:      baseSHA,
		HeadRef:      headRef,
		HeadSHA:      headSHA,
		MergeBaseSHA: mergeBaseSHA,
		DiffMode:     mode,
		Changes:      changes,
	}, nil
}

func validateGitRefArg(ref, label string) error {
	if strings.TrimSpace(ref) == "" {
		return fmt.Errorf("la referencia %s no puede estar vacía", label)
	}
	if strings.HasPrefix(ref, "-") {
		return fmt.Errorf("la referencia %s %q no puede comenzar por '-'", label, ref)
	}
	if strings.ContainsRune(ref, '\x00') {
		return fmt.Errorf("la referencia %s contiene un byte nulo no válido", label)
	}
	return nil
}

func (g GitReader) resolveCommit(ctx context.Context, ref string) (string, error) {
	out, err := g.runGit(ctx, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return "", err
	}
	sha := strings.TrimSpace(string(out))
	if sha == "" {
		return "", errors.New("git rev-parse devolvió un hash vacío")
	}
	return sha, nil
}

func (g GitReader) runGit(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	if g.RepoDir != "" {
		cmd.Dir = g.RepoDir
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			return nil, fmt.Errorf("%w: %s", err, errMsg)
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

// parseNameStatusZ parses NUL-delimited output from `git diff --name-status -z -M`.
// This preserves special characters in filenames (spaces, tabs, newlines, quotes, UTF-8).
func parseNameStatusZ(data []byte) ([]FileChange, error) {
	if len(data) == 0 {
		return []FileChange{}, nil
	}

	tokens, err := splitNulTokens(data, "git diff --name-status -z")
	if err != nil {
		return nil, err
	}
	changes := make([]FileChange, 0)

	for i := 0; i < len(tokens); {
		rawStatus := tokens[i]
		if rawStatus == "" {
			return nil, fmt.Errorf("estado vacío en el token %d de git diff --name-status", i)
		}
		i++

		status := normalizeGitStatus(rawStatus)

		if status == StatusRenamed || status == StatusCopied {
			if i+1 >= len(tokens) {
				return nil, fmt.Errorf("salida truncada para estado %q: se esperaban ruta origen y destino", rawStatus)
			}
			oldPath := tokens[i]
			newPath := tokens[i+1]
			i += 2

			if oldPath == "" || newPath == "" {
				return nil, fmt.Errorf("ruta vacía en entrada %q de git diff --name-status", rawStatus)
			}

			changes = append(changes, FileChange{
				Status:    status,
				RawStatus: rawStatus,
				OldPath:   oldPath,
				Path:      newPath,
			})
			continue
		}

		if i >= len(tokens) {
			return nil, fmt.Errorf("salida truncada para estado %q: faltaba la ruta del archivo", rawStatus)
		}
		filePath := tokens[i]
		i++

		if filePath == "" {
			return nil, fmt.Errorf("ruta vacía en entrada %q de git diff --name-status", rawStatus)
		}

		changes = append(changes, FileChange{
			Status:    status,
			RawStatus: rawStatus,
			Path:      filePath,
		})
	}

	return changes, nil
}

type numstatEntry struct {
	OldPath   string
	Path      string
	Additions int
	Deletions int
	IsBinary  bool
}

// parseNumstatZ parses NUL-delimited output from `git diff --numstat -z -M`.
// Format:
//   - Standard: "<add>\t<del>\t<path>\x00"
//   - Rename/Copy: "<add>\t<del>\t\x00<old_path>\x00<new_path>\x00"
func parseNumstatZ(data []byte) ([]numstatEntry, error) {
	if len(data) == 0 {
		return nil, nil
	}

	tokens, err := splitNulTokens(data, "git diff --numstat -z")
	if err != nil {
		return nil, err
	}
	entries := make([]numstatEntry, 0)

	for i := 0; i < len(tokens); {
		record := tokens[i]
		i++

		tab1 := strings.IndexByte(record, '\t')
		if tab1 < 0 {
			return nil, fmt.Errorf("formato inesperado en numstat (falta primer tab): %q", record)
		}
		rest := record[tab1+1:]
		tab2 := strings.IndexByte(rest, '\t')
		if tab2 < 0 {
			return nil, fmt.Errorf("formato inesperado en numstat (falta segundo tab): %q", record)
		}

		addStr := record[:tab1]
		delStr := rest[:tab2]
		pathPart := rest[tab2+1:]

		entry := numstatEntry{}
		if addStr == "-" && delStr == "-" {
			entry.IsBinary = true
		} else {
			adds, err := strconv.Atoi(addStr)
			if err != nil {
				return nil, fmt.Errorf("conteo de adiciones inválido en numstat %q: %w", addStr, err)
			}
			dels, err := strconv.Atoi(delStr)
			if err != nil {
				return nil, fmt.Errorf("conteo de eliminaciones inválido en numstat %q: %w", delStr, err)
			}
			entry.Additions = adds
			entry.Deletions = dels
		}

		if pathPart == "" {
			if i+1 >= len(tokens) {
				return nil, errors.New("salida truncada en numstat para archivo renombrado/copiado")
			}
			entry.OldPath = tokens[i]
			entry.Path = tokens[i+1]
			i += 2
		} else {
			entry.Path = pathPart
		}

		entries = append(entries, entry)
	}

	return entries, nil
}

func applyNumstats(changes []FileChange, stats []numstatEntry) {
	type statKey struct {
		oldPath string
		path    string
	}
	byKey := make(map[statKey]numstatEntry, len(stats))
	for _, st := range stats {
		byKey[statKey{oldPath: st.OldPath, path: st.Path}] = st
	}

	for i := range changes {
		k := statKey{oldPath: changes[i].OldPath, path: changes[i].Path}
		if st, ok := byKey[k]; ok {
			changes[i].Additions = st.Additions
			changes[i].Deletions = st.Deletions
			changes[i].IsBinary = st.IsBinary
			changes[i].HasNumstat = true
		}
	}
}

func splitNulTokens(data []byte, source string) ([]string, error) {
	if len(data) == 0 {
		return nil, nil
	}
	if data[len(data)-1] != 0 {
		return nil, fmt.Errorf("salida truncada de %s: no termina en byte nulo (NUL)", source)
	}
	// Strip the single trailing NUL terminator guaranteed by git -z.
	parts := bytes.Split(data[:len(data)-1], []byte{0})
	tokens := make([]string, len(parts))
	for i, p := range parts {
		tokens[i] = string(p)
	}
	return tokens, nil
}

func normalizeGitStatus(raw string) ChangeStatus {
	if raw == "" {
		return StatusUnknown
	}
	switch raw[0] {
	case 'A':
		return StatusAdded
	case 'M':
		return StatusModified
	case 'D':
		return StatusDeleted
	case 'R':
		return StatusRenamed
	case 'C':
		return StatusCopied
	case 'T':
		return StatusTypeChange
	case 'U':
		return StatusUnmerged
	default:
		return StatusUnknown
	}
}
