package observability

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const SchemaVersion = 1

// Entry represents a single structured JSONL HTTP/runtime log record (schemaVersion 1).
type Entry struct {
	SchemaVersion int    `json:"schemaVersion"`
	Timestamp     string `json:"timestamp"`
	Level         string `json:"level"`
	RequestID     string `json:"requestId"`
	RunID         string `json:"runId"`
	Method        string `json:"method"`
	Route         string `json:"route"`
	Status        int    `json:"status"`
	LatencyMs     int64  `json:"latencyMs"`
	ActorID       string `json:"actorId"`
	Error         string `json:"error"`
}

// Logger writes schemaVersion 1 JSONL entries to stdout and optionally a log file.
type Logger struct {
	mu      sync.Mutex
	runID   string
	writers []io.Writer
	closers []io.Closer
}

// NewRunID returns env RUN_ID if non-empty, otherwise generates srv_<YYYYMMDD>_<6 hex>.
func NewRunID(now time.Time) string {
	if v := strings.TrimSpace(os.Getenv("RUN_ID")); v != "" {
		return v
	}
	return fmt.Sprintf("srv_%s_%s", now.UTC().Format("20060102"), randomHex(3))
}

// NewRequestID generates a request identifier in the form req_<16 hex>.
func NewRequestID() string {
	return "req_" + randomHex(8)
}

// LevelForStatus maps an HTTP status code to info/warn/error.
func LevelForStatus(status int) string {
	switch {
	case status >= 500:
		return "error"
	case status >= 400:
		return "warn"
	default:
		return "info"
	}
}

// NewLogger creates a JSONL logger writing to out (defaults to os.Stdout) and
// optionally appending to logFilePath if non-empty.
func NewLogger(runID string, out io.Writer, logFilePath string) (*Logger, error) {
	if out == nil {
		out = os.Stdout
	}
	if strings.TrimSpace(runID) == "" {
		runID = NewRunID(time.Now().UTC())
	}
	l := &Logger{
		runID:   runID,
		writers: []io.Writer{out},
	}
	if strings.TrimSpace(logFilePath) != "" {
		if dir := filepath.Dir(logFilePath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create log directory: %w", err)
			}
		}
		f, err := os.OpenFile(logFilePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return nil, fmt.Errorf("open log file %s: %w", logFilePath, err)
		}
		l.writers = append(l.writers, f)
		l.closers = append(l.closers, f)
	}
	return l, nil
}

// RunID returns the current process run identifier.
func (l *Logger) RunID() string {
	return l.runID
}

// Log writes a single JSONL record.
func (l *Logger) Log(entry Entry) {
	if entry.SchemaVersion == 0 {
		entry.SchemaVersion = SchemaVersion
	}
	if entry.Timestamp == "" {
		entry.Timestamp = time.Now().UTC().Format("2006-01-02T15:04:05.000000Z")
	}
	if entry.RunID == "" {
		entry.RunID = l.runID
	}
	if entry.Level == "" {
		entry.Level = LevelForStatus(entry.Status)
	}
	if entry.ActorID == "" {
		entry.ActorID = "anonymous"
	}

	raw, err := json.Marshal(entry)
	if err != nil {
		return
	}
	raw = append(raw, '\n')

	l.mu.Lock()
	defer l.mu.Unlock()
	for _, w := range l.writers {
		_, _ = w.Write(raw)
	}
}

// LogEvent writes a lifecycle or startup message using the same JSONL schema.
func (l *Logger) LogEvent(level, route, msg string) {
	l.Log(Entry{
		SchemaVersion: SchemaVersion,
		Timestamp:     time.Now().UTC().Format("2006-01-02T15:04:05.000000Z"),
		Level:         level,
		RequestID:     NewRequestID(),
		RunID:         l.runID,
		Method:        "SYSTEM",
		Route:         route,
		Status:        0,
		LatencyMs:     0,
		ActorID:       "system",
		Error:         msg,
	})
}

// Close closes any file handles opened by the logger.
func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	var firstErr error
	for _, c := range l.closers {
		if err := c.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	l.closers = nil
	return firstErr
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return strings.Repeat("0", nBytes*2)
	}
	return hex.EncodeToString(b)
}
