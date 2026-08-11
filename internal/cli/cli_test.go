package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kensonjohnson/troupe/internal/command"
	"github.com/kensonjohnson/troupe/internal/output"
	"github.com/kensonjohnson/troupe/internal/runner"
)

func TestRunExecutesCommandsConcurrently(t *testing.T) {
	var stdout, stderr bytes.Buffer
	started := time.Now()
	status := Run([]string{
		"sleep 0.15; printf 'api\\n'",
		"sleep 0.15; printf 'web\\n'",
	}, &stdout, &stderr, "test")
	elapsed := time.Since(started)

	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if elapsed >= 280*time.Millisecond {
		t.Fatalf("commands appear sequential: elapsed %s", elapsed)
	}
	for _, line := range []string{"[1] api\n", "[2] web\n"} {
		if !strings.Contains(stdout.String(), line) {
			t.Errorf("stdout %q does not contain %q", stdout.String(), line)
		}
	}
}

func TestRunAggregateStatusAndShellSyntax(t *testing.T) {
	tests := []struct {
		name     string
		commands []string
		want     int
	}{
		{name: "all succeed", commands: []string{"test $((2 + 2)) -eq 4", "printf 'ok\\n'"}, want: 0},
		{name: "all fail", commands: []string{"exit 1", "exit 2"}, want: 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := Run(test.commands, &stdout, &stderr, "test"); got != test.want {
				t.Errorf("Run() = %d, want %d (stderr %q)", got, test.want, stderr.String())
			}
		})
	}
}

func TestRunOutputModes(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "no prefix", args: []string{"--prefix", "none", "printf 'plain\\n'"}, want: "plain\n"},
		{name: "raw", args: []string{"--raw", "--color", "always", "printf 'raw\\n'"}, want: "raw\n"},
		{name: "never color", args: []string{"--color", "never", "printf 'plain\\n'"}, want: "[1] plain\n"},
		{name: "always color", args: []string{"--color", "always", "printf 'colored\\n'"}, want: "[\x1b[36m1\x1b[0m] colored\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			status := Run(test.args, &stdout, &stderr, "test")
			if status != 0 {
				t.Fatalf("status = %d, stderr = %q", status, stderr.String())
			}
			if got := stdout.String(); got != test.want {
				t.Errorf("stdout = %q, want %q", got, test.want)
			}
			if (strings.Contains(test.name, "raw") || strings.Contains(test.name, "never")) && strings.Contains(stdout.String(), "\x1b[") {
				t.Errorf("unexpected ANSI sequence in %q", stdout.String())
			}
		})
	}
}

func TestRunConfigurationExecutesNamedColoredCommands(t *testing.T) {
	path := writeConfig(t, `{
		"commands": [
			{"command": "printf 'api\\n'", "name": "api", "color": "red"},
			{"command": "printf 'web\\n'", "name": "web", "color": "cyan"}
		],
		"options": {"prefix": "name", "color": "always", "killTimeout": "10ms"}
	}`)
	var stdout, stderr bytes.Buffer

	if status := Run([]string{"--config", path}, &stdout, &stderr, "test"); status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	for _, line := range []string{"[\x1b[31mapi\x1b[0m] api\n", "[\x1b[36mweb\x1b[0m] web\n"} {
		if !strings.Contains(stdout.String(), line) {
			t.Errorf("stdout = %q, want %q", stdout.String(), line)
		}
	}
}

func TestRunConfigurationFlagsOverrideOnlyWhenSupplied(t *testing.T) {
	path := writeConfig(t, `{
		"commands": [{"command": "printf 'api\\n'", "name": "api"}],
		"options": {"prefix": "name", "color": "always", "raw": true, "restart": 2, "killTimeout": "2s"}
	}`)

	var stdout, stderr bytes.Buffer
	if status := Run([]string{"--config", path}, &stdout, &stderr, "test"); status != 0 {
		t.Fatalf("configured status = %d, stderr = %q", status, stderr.String())
	}
	if got, want := stdout.String(), "api\n"; got != want {
		t.Errorf("configured stdout = %q, want raw output %q", got, want)
	}

	stdout.Reset()
	stderr.Reset()
	args := []string{"--config", path, "--raw=false", "--color", "never", "--restart", "0", "--kill-timeout", "0s"}
	if status := Run(args, &stdout, &stderr, "test"); status != 0 {
		t.Fatalf("overridden status = %d, stderr = %q", status, stderr.String())
	}
	if got, want := stdout.String(), "[api] api\n"; got != want {
		t.Errorf("overridden stdout = %q, want %q", got, want)
	}
}

func TestRunConfigurationCombinesOutputLifecycleAndCLIOverrides(t *testing.T) {
	directory := t.TempDir()
	marker := filepath.Join(directory, "attempted")
	path := writeConfig(t, `{
		"commands": [{
			"command": "if [ -f `+shellQuoteConfig(marker)+` ]; then printf 'recovered\\n'; else : > `+shellQuoteConfig(marker)+`; exit 1; fi",
			"name": "api",
			"color": "red"
		}],
		"options": {
			"prefix": "name",
			"color": "always",
			"raw": false,
			"killOnFail": true,
			"killTimeout": "10ms",
			"restart": 1
		}
	}`)
	var stdout, stderr bytes.Buffer

	if status := Run([]string{"--config", path, "--color", "never"}, &stdout, &stderr, "test"); status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got, want := stdout.String(), "[api] recovered\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if got, want := stderr.String(), "[api] command failed; restarting (1/1)\n"; got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}

func TestRepositoryExampleConfigSmoke(t *testing.T) {
	path := filepath.Join("..", "..", "troupe.json")
	var stdout, stderr bytes.Buffer

	if status := Run([]string{"--config", path}, &stdout, &stderr, "test"); status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	for _, line := range []string{"[api] api ready\n", "[web] web ready\n"} {
		if !strings.Contains(stdout.String(), line) {
			t.Errorf("stdout = %q, want line %q", stdout.String(), line)
		}
	}
	if got := stderr.String(); got != "" {
		t.Errorf("stderr = %q, want no lifecycle output", got)
	}
}

func TestRunConfigurationAppliesLifecycleOptions(t *testing.T) {
	directory := t.TempDir()
	marker := filepath.Join(directory, "attempted")
	path := writeConfig(t, `{
		"commands": [{
			"command": "if [ -f `+shellQuoteConfig(marker)+` ]; then printf 'recovered\\n'; else : > `+shellQuoteConfig(marker)+`; exit 1; fi",
			"name": "api"
		}],
		"options": {"prefix": "name", "restart": 1}
	}`)
	var stdout, stderr bytes.Buffer

	if status := Run([]string{"--config", path}, &stdout, &stderr, "test"); status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got, want := stdout.String(), "[api] recovered\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if got, want := stderr.String(), "[api] command failed; restarting (1/1)\n"; got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}

func TestRunConfigurationUsageErrorsDoNotStartCommands(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "started")
	path := writeConfig(t, `{
		"commands": [{"command": ": > `+shellQuoteConfig(marker)+`"}],
		"options": {"color": "rainbow"}
	}`)
	var stdout, stderr bytes.Buffer
	if status := Run([]string{"--config", path}, &stdout, &stderr, "test"); status != 2 {
		t.Fatalf("status = %d, want 2", status)
	}
	if !strings.Contains(stderr.String(), "options.color") {
		t.Errorf("stderr = %q, want configuration error", stderr.String())
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Errorf("invalid configuration started command; marker error = %v", err)
	}

	stdout.Reset()
	stderr.Reset()
	if status := Run([]string{"--config", path, "printf unexpected"}, &stdout, &stderr, "test"); status != 2 {
		t.Errorf("mixed config status = %d, want 2", status)
	}
	if !strings.Contains(stderr.String(), "cannot be combined") {
		t.Errorf("stderr = %q, want mixed-input error", stderr.String())
	}
}

func writeConfig(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "troupe.json")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func shellQuoteConfig(value string) string {
	return strings.ReplaceAll(value, "\\", "\\\\")
}

func TestNamePrefixUsesNameAndFallsBackToIndex(t *testing.T) {
	var stdout, stderr bytes.Buffer
	printer := output.New(&stdout, &stderr, output.Options{Prefix: output.PrefixName})
	commands := []command.Command{
		{Name: "api", Text: "printf 'ready\\n'"},
		{Text: "printf 'unnamed\\n'"},
	}
	results := runner.Run(commands,
		func(cmd command.Command, index int) io.WriteCloser { return printer.Writer(cmd, index, false) },
		func(cmd command.Command, index int) io.WriteCloser { return printer.Writer(cmd, index, true) },
	)
	if !runner.Succeeded(results) {
		t.Fatalf("runner failed: %+v", results)
	}
	if got := stdout.String(); !strings.Contains(got, "[api] ready\n") || !strings.Contains(got, "[2] unnamed\n") {
		t.Errorf("stdout = %q, want named and fallback labels", got)
	}
}

func TestRunUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "missing command", want: "at least one shell command is required"},
		{name: "invalid flag", args: []string{"--unknown"}, want: "flag provided but not defined"},
		{name: "invalid prefix", args: []string{"--prefix", "bad", "printf ok"}, want: "invalid --prefix"},
		{name: "invalid color", args: []string{"--color", "bad", "printf ok"}, want: "invalid --color"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := Run(test.args, &stdout, &stderr, "test"); got != 2 {
				t.Errorf("Run() = %d, want 2", got)
			}
			if !strings.Contains(stderr.String(), test.want) {
				t.Errorf("stderr = %q, want substring %q", stderr.String(), test.want)
			}
		})
	}
}
