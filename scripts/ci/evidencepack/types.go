package main

// RiskLevel represents the deterministic risk classification of a change.
type RiskLevel int

const (
	RiskLow RiskLevel = iota + 1
	RiskMedium
	RiskHigh
)

// String returns the canonical uppercase risk level name.
func (r RiskLevel) String() string {
	switch r {
	case RiskHigh:
		return "HIGH"
	case RiskMedium:
		return "MEDIUM"
	case RiskLow:
		return "LOW"
	default:
		return "UNKNOWN"
	}
}

// Badge returns a visual indicator paired with the canonical risk level.
func (r RiskLevel) Badge() string {
	switch r {
	case RiskHigh:
		return "🔴 HIGH"
	case RiskMedium:
		return "🟡 MEDIUM"
	case RiskLow:
		return "🟢 LOW"
	default:
		return "⚪ UNKNOWN"
	}
}

// ChangeStatus represents the Git diff file change status code.
type ChangeStatus string

const (
	StatusAdded      ChangeStatus = "A"
	StatusModified   ChangeStatus = "M"
	StatusDeleted    ChangeStatus = "D"
	StatusRenamed    ChangeStatus = "R"
	StatusCopied     ChangeStatus = "C"
	StatusTypeChange ChangeStatus = "T"
	StatusUnmerged   ChangeStatus = "U"
	StatusUnknown    ChangeStatus = "X"
)

// LabelSpanish returns a readable Spanish label for a Git change status.
func (s ChangeStatus) LabelSpanish() string {
	switch s {
	case StatusAdded:
		return "Añadido (A)"
	case StatusModified:
		return "Modificado (M)"
	case StatusDeleted:
		return "Eliminado (D)"
	case StatusRenamed:
		return "Renombrado (R)"
	case StatusCopied:
		return "Copiado (C)"
	case StatusTypeChange:
		return "Cambio de tipo (T)"
	case StatusUnmerged:
		return "Sin fusionar (U)"
	default:
		if s == "" {
			return "Desconocido"
		}
		return "Otro (" + string(s) + ")"
	}
}

// DiffMode controls how Git compares base and head references.
type DiffMode string

const (
	DiffModeThreeDot DiffMode = "three-dot"
	DiffModeTwoDot   DiffMode = "two-dot"
)

// FileChange represents a single changed file obtained from git diff.
type FileChange struct {
	Status     ChangeStatus
	RawStatus  string
	Path       string
	OldPath    string // Populated for renames (R) and copies (C).
	Additions  int
	Deletions  int
	IsBinary   bool
	HasNumstat bool
}

// ClassifiedFile pairs a FileChange with its deterministic risk classification.
type ClassifiedFile struct {
	Change     FileChange
	Risk       RiskLevel
	Reason     string
	Rule       string
	FromOldRef bool // True when OldPath produced a strictly higher risk level than Path.
}

// ClassificationResult holds the overall and per-file deterministic risk output.
type ClassificationResult struct {
	OverallRisk RiskLevel
	Files       []ClassifiedFile
	HighCount   int
	MediumCount int
	LowCount    int
}

// DiffResult holds the resolved Git references and file changes from git diff.
type DiffResult struct {
	BaseRef      string
	BaseSHA      string
	HeadRef      string
	HeadSHA      string
	MergeBaseSHA string
	DiffMode     DiffMode
	Changes      []FileChange
}

// CICheckStatus represents the verified state of an individual CI check.
type CICheckStatus string

const (
	CICheckPass    CICheckStatus = "pass"
	CICheckFail    CICheckStatus = "fail"
	CICheckSkipped CICheckStatus = "skipped"
	CICheckNotRun  CICheckStatus = "not_run"
)

// CICheck represents an observed CI check provided externally to the report.
type CICheck struct {
	Name   string
	Status CICheckStatus
	Detail string
}

// ReportInput bundles all decoupled inputs required to render evidence-pack.md.
type ReportInput struct {
	Diff           DiffResult
	Classification ClassificationResult
	CIChecks       []CICheck
}
