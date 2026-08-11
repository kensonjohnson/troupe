//go:build !darwin && !linux

package runner

import (
	"os"
	"os/exec"
	"os/signal"
)

func configureProcessGroup(cmd *exec.Cmd) {}

func terminateProcessGroup(pid int) error { return nil }

func killProcessGroup(pid int) error { return nil }

func processGroupAlive(pid int) bool { return false }

func lifecycleSignals() (<-chan os.Signal, func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	return signals, func() { signal.Stop(signals) }
}

func SignalExitStatus(signal os.Signal) int { return 1 }
