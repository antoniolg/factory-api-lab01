package sodcheck_test

import (
	"os/exec"
	"testing"
)

func TestSoDCheckWorkflowSuite(t *testing.T) {
	pythonBin, err := exec.LookPath("python3")
	if err != nil {
		t.Fatalf("python3 is required to run SoD workflow tests: %v", err)
	}

	cmd := exec.Command(pythonBin, "-I", "-B", "sod_check_test.py", "-v")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sod_check_test.py failed: %v\n%s", err, string(out))
	}
}
