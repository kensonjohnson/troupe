//go:build darwin || linux

package runner

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/kensonjohnson/troupe/internal/command"
)

type discardWriteCloser struct{}

func (discardWriteCloser) Write(data []byte) (int, error) { return len(data), nil }
func (discardWriteCloser) Close() error                   { return nil }

func TestRunWithOptionsKillOnFailEscalatesAndCleansDescendants(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	ready := filepath.Join(directory, "ready")
	pidFile := filepath.Join(directory, "child.pid")
	var messages []string
	var messageMu sync.Mutex
	started := time.Now()
	outcome := RunWithOptions([]command.Command{
		{Text: "while [ ! -f " + shellQuote(ready) + " ]; do sleep 0.01; done; exit 7"},
		{Text: "(trap '' TERM; sleep 20) & child=$!; printf '%s\\n' \"$child\" > " + shellQuote(pidFile) + "; : > " + shellQuote(ready) + "; wait \"$child\""},
	}, discardWriters, discardWriters, Options{
		KillOnFail:  true,
		KillTimeout: 100 * time.Millisecond,
		Lifecycle: func(_ command.Command, _ int, message string) {
			messageMu.Lock()
			defer messageMu.Unlock()
			messages = append(messages, message)
		},
	})
	elapsed := time.Since(started)

	if outcome.Signal != nil {
		t.Fatalf("signal = %v, want nil", outcome.Signal)
	}
	if Succeeded(outcome.Results) {
		t.Fatalf("results = %+v, want failure", outcome.Results)
	}
	if elapsed < 80*time.Millisecond {
		t.Fatalf("cleanup elapsed %s, want TERM grace period before KILL", elapsed)
	}
	pid := readPID(t, pidFile)
	waitForNoLiveProcess(t, pid)
	messageMu.Lock()
	gotMessages := strings.Join(messages, "")
	messageMu.Unlock()
	for _, message := range []string{"command failed; stopping remaining commands\n", "stopping; sending SIGTERM\n", "stopping; sending SIGKILL\n"} {
		if !strings.Contains(gotMessages, message) {
			t.Errorf("lifecycle messages %q do not contain %q", gotMessages, message)
		}
	}
}

func TestRunWithOptionsKillOnFailReturnsPromptlyAfterGracefulCleanup(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	ready := filepath.Join(directory, "ready")
	pidFile := filepath.Join(directory, "child.pid")
	var messages []string
	var messageMu sync.Mutex
	started := time.Now()
	outcome := RunWithOptions([]command.Command{
		{Text: "while [ ! -f " + shellQuote(ready) + " ]; do sleep 0.01; done; exit 7"},
		{Text: "sleep 20 & child=$!; printf '%s\\n' \"$child\" > " + shellQuote(pidFile) + "; : > " + shellQuote(ready) + "; wait \"$child\""},
	}, discardWriters, discardWriters, Options{
		KillOnFail:  true,
		KillTimeout: 500 * time.Millisecond,
		Lifecycle: func(_ command.Command, _ int, message string) {
			messageMu.Lock()
			defer messageMu.Unlock()
			messages = append(messages, message)
		},
	})

	if Succeeded(outcome.Results) {
		t.Fatalf("results = %+v, want failure", outcome.Results)
	}
	if elapsed := time.Since(started); elapsed >= 250*time.Millisecond {
		t.Fatalf("graceful cleanup took %s, want prompt return before 500ms timeout", elapsed)
	}
	waitForNoLiveProcess(t, readPID(t, pidFile))
	messageMu.Lock()
	gotMessages := strings.Join(messages, "")
	messageMu.Unlock()
	if strings.Contains(gotMessages, "stopping; sending SIGKILL\n") {
		t.Errorf("lifecycle messages %q include SIGKILL after graceful cleanup", gotMessages)
	}
}

func TestRunWithOptionsSignalCleansDescendants(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	ready := filepath.Join(directory, "ready")
	pidFile := filepath.Join(directory, "child.pid")
	signals := make(chan os.Signal, 1)
	done := make(chan Outcome, 1)
	go func() {
		done <- RunWithOptions([]command.Command{
			{Text: "(trap '' TERM; sleep 20) & child=$!; printf '%s\\n' \"$child\" > " + shellQuote(pidFile) + "; : > " + shellQuote(ready) + "; wait \"$child\""},
		}, discardWriters, discardWriters, Options{KillTimeout: 20 * time.Millisecond, Signals: signals})
	}()
	waitForFile(t, ready)
	signals <- syscall.SIGTERM
	outcome := <-done

	if outcome.Signal != syscall.SIGTERM {
		t.Fatalf("signal = %v, want SIGTERM", outcome.Signal)
	}
	if SignalExitStatus(outcome.Signal) != 143 {
		t.Fatalf("signal exit status = %d, want 143", SignalExitStatus(outcome.Signal))
	}
	waitForNoLiveProcess(t, readPID(t, pidFile))
}

func discardWriters(command.Command, int) io.WriteCloser { return discardWriteCloser{} }

func readPID(t *testing.T, path string) int {
	t.Helper()
	waitForFile(t, path)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("invalid pid %q: %v", data, err)
	}
	return pid
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", path)
}

func waitForNoLiveProcess(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return
		}
		if err == nil && !processIsLive(pid) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("process %d is still live", pid)
}

func processIsLive(pid int) bool {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err == nil {
		fields := strings.Fields(string(data))
		return len(fields) < 3 || fields[2] != "Z"
	}
	return true // macOS has no /proc; a successful kill(0) means it is live.
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
