package issuetopr_test

import (
	"os/exec"
	"testing"
)

func TestIssueToPRWorkflowSuite(t *testing.T) {
	pythonBin, err := exec.LookPath("python3")
	if err != nil {
		t.Fatalf("python3 is required to run issue-to-pr workflow tests: %v", err)
	}

	cmd := exec.Command(pythonBin, "-I", "-B", "issue_to_pr_test.py", "-v")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("issue_to_pr_test.py failed: %v\n%s", err, string(out))
	}
}
