//go:build darwin || linux

package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

var (
	troupeBuildOnce sync.Once
	troupeBinary    string
	troupeBuildErr  error
)

func TestTroupeSignalCleanup(t *testing.T) {
	for _, test := range []struct {
		name   string
		signal os.Signal
		status int
	}{
		{name: "interrupt", signal: os.Interrupt, status: 130},
		{name: "terminate", signal: syscall.SIGTERM, status: 143},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			ready := filepath.Join(directory, "ready")
			pidFile := filepath.Join(directory, "child.pid")
			command := "(trap '' TERM; sleep 20) & child=$!; printf '%s\\n' \"$child\" > " + shellQuoteCLI(pidFile) + "; : > " + shellQuoteCLI(ready) + "; wait \"$child\""
			process := exec.Command(testBinary(t), "--kill-timeout", "20ms", command)
			if err := process.Start(); err != nil {
				t.Fatal(err)
			}
			waitForFileCLI(t, ready)
			if err := process.Process.Signal(test.signal); err != nil {
				t.Fatal(err)
			}
			err := process.Wait()
			var exitError *exec.ExitError
			if !errors.As(err, &exitError) || exitError.ExitCode() != test.status {
				t.Fatalf("exit error = %v, want status %d", err, test.status)
			}
			waitForNoLiveProcessCLI(t, readPIDCLI(t, pidFile))
		})
	}
}

func testBinary(t *testing.T) string {
	t.Helper()
	troupeBuildOnce.Do(func() {
		directory, err := os.MkdirTemp("", "troupe-test-*")
		if err != nil {
			troupeBuildErr = err
			return
		}
		troupeBinary = filepath.Join(directory, "troupe")
		troupeBuildErr = exec.Command("go", "build", "-o", troupeBinary, "../..").Run()
	})
	if troupeBuildErr != nil {
		t.Fatal(troupeBuildErr)
	}
	return troupeBinary
}

func readPIDCLI(t *testing.T, path string) int {
	t.Helper()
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

func waitForFileCLI(t *testing.T, path string) {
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

func waitForNoLiveProcessCLI(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return
		}
		if err == nil && !processIsLiveCLI(pid) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("process %d is still live", pid)
}

func processIsLiveCLI(pid int) bool {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err == nil {
		fields := strings.Fields(string(data))
		return len(fields) < 3 || fields[2] != "Z"
	}
	return true
}
