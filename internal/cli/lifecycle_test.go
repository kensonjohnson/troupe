package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRestartLifecycle(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	marker := filepath.Join(directory, "attempted")
	command := fmt.Sprintf("if [ -f %s ]; then printf 'recovered\\n'; else : > %s; exit 1; fi", shellQuoteCLI(marker), shellQuoteCLI(marker))
	var stdout, stderr bytes.Buffer

	if status := Run([]string{"--restart", "1", command}, &stdout, &stderr, "test"); status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got, want := stdout.String(), "[1] recovered\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if got, want := stderr.String(), "[1] command failed; restarting (1/1)\n"; got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}

func TestRunRestartExhaustionAndRawLifecycle(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	attempts := filepath.Join(directory, "attempts")
	command := "printf x >> " + shellQuoteCLI(attempts) + "; exit 1"
	var stdout, stderr bytes.Buffer

	if status := Run([]string{"--restart", "2", command}, &stdout, &stderr, "test"); status != 1 {
		t.Fatalf("status = %d, want 1", status)
	}
	data, err := os.ReadFile(attempts)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != "xxx" {
		t.Errorf("attempt markers = %q, want three attempts", got)
	}
	if got := strings.Count(stderr.String(), "command failed; restarting"); got != 2 {
		t.Errorf("restart messages = %d, want 2; stderr = %q", got, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if status := Run([]string{"--raw", "--restart", "1", "exit 1"}, &stdout, &stderr, "test"); status != 1 {
		t.Fatalf("raw status = %d, want 1", status)
	}
	if got := stderr.String(); got != "" {
		t.Errorf("raw lifecycle stderr = %q, want empty", got)
	}
}

func TestRunLifecycleUsageErrors(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		args []string
		want string
	}{
		{args: []string{"--restart", "-1", "printf ok"}, want: "--restart must not be negative"},
		{args: []string{"--kill-timeout", "-1s", "printf ok"}, want: "--kill-timeout must not be negative"},
	} {
		var stdout, stderr bytes.Buffer
		if status := Run(test.args, &stdout, &stderr, "test"); status != 2 {
			t.Errorf("Run(%q) = %d, want 2", test.args, status)
		}
		if !strings.Contains(stderr.String(), test.want) {
			t.Errorf("stderr = %q, want %q", stderr.String(), test.want)
		}
	}
}

func shellQuoteCLI(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
