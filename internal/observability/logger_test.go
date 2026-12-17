package observability

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoggerWritesJSONLSchemaV1(t *testing.T) {
	var buf bytes.Buffer
	logFile := filepath.Join(t.TempDir(), "requests.jsonl")

	logger, err := NewLogger("srv_20270222_abc123", &buf, logFile)
	if err != nil {
		t.Fatalf("NewLogger failed: %v", err)
	}
	defer func() { _ = logger.Close() }()

	logger.Log(Entry{
		RequestID: "req_0123456789abcdef",
		Method:    "POST",
		Route:     "/api/v1/orders/checkout",
		Status:    201,
		LatencyMs: 14,
		ActorID:   "usr_student_ana",
	})

	line := strings.TrimSpace(buf.String())
	if line == "" {
		t.Fatal("expected JSONL output on buffer")
	}

	var decoded map[string]any
	if err := json.Unmarshal([]byte(line), &decoded); err != nil {
		t.Fatalf("invalid JSONL: %v", err)
	}

	if decoded["schemaVersion"] != float64(1) {
		t.Errorf("expected schemaVersion 1, got %v", decoded["schemaVersion"])
	}
	if decoded["level"] != "info" {
		t.Errorf("expected level info, got %v", decoded["level"])
	}
	if decoded["runId"] != "srv_20270222_abc123" {
		t.Errorf("unexpected runId: %v", decoded["runId"])
	}
	if decoded["requestId"] != "req_0123456789abcdef" {
		t.Errorf("unexpected requestId: %v", decoded["requestId"])
	}
	if decoded["actorId"] != "usr_student_ana" {
		t.Errorf("unexpected actorId: %v", decoded["actorId"])
	}
	if _, ok := decoded["error"]; !ok {
		t.Errorf("expected error key to always be present")
	}

	fileBytes, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("read log file: %v", err)
	}
	if strings.TrimSpace(string(fileBytes)) != line {
		t.Errorf("log file mismatch: got %q, want %q", string(fileBytes), line)
	}
}

func TestLevelForStatus(t *testing.T) {
	tests := []struct {
		status int
		want   string
	}{
		{200, "info"},
		{201, "info"},
		{302, "info"},
		{400, "warn"},
		{402, "warn"},
		{404, "warn"},
		{409, "warn"},
		{500, "error"},
		{503, "error"},
	}
	for _, tc := range tests {
		if got := LevelForStatus(tc.status); got != tc.want {
			t.Errorf("LevelForStatus(%d) = %q, want %q", tc.status, got, tc.want)
		}
	}
}

func TestNewRequestIDAndRunID(t *testing.T) {
	reqID := NewRequestID()
	if !strings.HasPrefix(reqID, "req_") || len(reqID) != 20 {
		t.Errorf("unexpected requestId format: %q", reqID)
	}
	fixed := time.Date(2027, 2, 22, 10, 0, 0, 0, time.UTC)
	runID := NewRunID(fixed)
	if !strings.HasPrefix(runID, "srv_20270222_") || len(runID) != len("srv_20270222_")+6 {
		t.Errorf("unexpected runId format: %q", runID)
	}
}
