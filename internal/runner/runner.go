// Package runner executes shell commands concurrently.
package runner

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"sync"
	"time"

	"github.com/kensonjohnson/troupe/internal/command"
)

// ErrStopped reports that a command was not started because execution was
// stopped by another command's failure or an operating-system signal.
var ErrStopped = errors.New("command stopped before it could start")

// Result describes a command after its final attempt has exited.
type Result struct {
	Command  command.Command
	Err      error
	Attempts int
}

// Outcome describes a complete concurrent run.
type Outcome struct {
	Results []Result
	Signal  os.Signal
}

// Options controls command lifecycle behavior.
type Options struct {
	KillOnFail  bool
	KillTimeout time.Duration
	Restart     int
	Lifecycle   func(command.Command, int, string)

	// Signals is intended for tests. When nil, RunWithOptions listens for the
	// platform's interrupt and termination signals.
	Signals <-chan os.Signal
}

// Run starts every command through /bin/sh -c, waits for all of them, and
// returns one result for each command in input order.
func Run(commands []command.Command, stdout, stderr func(command.Command, int) io.WriteCloser) []Result {
	return RunWithOptions(commands, stdout, stderr, Options{}).Results
}

// RunWithOptions starts commands concurrently and applies the requested
// restart and process-group cleanup policies.
func RunWithOptions(commands []command.Command, stdout, stderr func(command.Command, int) io.WriteCloser, options Options) Outcome {
	results := make([]Result, len(commands))
	state := newLifecycleState(options.Lifecycle)

	signals := options.Signals
	stopSignals := func() {}
	if signals == nil {
		signals, stopSignals = lifecycleSignals()
	}
	defer stopSignals()

	done := make(chan struct{})
	monitorDone := make(chan struct{})
	go func() {
		defer close(monitorDone)
		select {
		case signal, ok := <-signals:
			if ok {
				state.stop(signal, options.KillTimeout, nil)
			}
		case <-done:
		}
	}()

	var group sync.WaitGroup
	group.Add(len(commands))
	for index, task := range commands {
		go func(index int, task command.Command) {
			defer group.Done()
			results[index] = runTask(state, task, index, stdout, stderr, options)
		}(index, task)
	}
	group.Wait()
	close(done)
	<-monitorDone

	return Outcome{Results: results, Signal: state.signal()}
}

func runTask(state *lifecycleState, task command.Command, index int, stdout, stderr func(command.Command, int) io.WriteCloser, options Options) Result {
	for attempts := 1; ; attempts++ {
		err := runAttempt(state, task, index, stdout, stderr)
		if err == nil {
			return Result{Command: task, Attempts: attempts}
		}
		if state.stopping() {
			return Result{Command: task, Err: err, Attempts: attempts}
		}
		if attempts <= options.Restart {
			state.message(task, index, fmt.Sprintf("command failed; restarting (%d/%d)\n", attempts, options.Restart))
			continue
		}
		if options.KillOnFail {
			state.stop(nil, options.KillTimeout, func() {
				state.message(task, index, "command failed; stopping remaining commands\n")
			})
		}
		return Result{Command: task, Err: err, Attempts: attempts}
	}
}

func runAttempt(state *lifecycleState, task command.Command, index int, stdout, stderr func(command.Command, int) io.WriteCloser) error {
	out := stdout(task, index)
	errOut := stderr(task, index)
	cmd := exec.Command("/bin/sh", "-c", task.Text)
	cmd.Stdout = out
	cmd.Stderr = errOut
	configureProcessGroup(cmd)

	if err := state.start(task, index, cmd); err != nil {
		return errors.Join(err, out.Close(), errOut.Close())
	}
	err := cmd.Wait()
	return errors.Join(err, out.Close(), errOut.Close())
}

type activeProcess struct {
	command command.Command
	index   int
	pid     int
}

type lifecycleState struct {
	mu          sync.Mutex
	groups      map[int]activeProcess
	isStopping  bool
	interrupted os.Signal
	lifecycle   func(command.Command, int, string)
}

func newLifecycleState(lifecycle func(command.Command, int, string)) *lifecycleState {
	return &lifecycleState{groups: make(map[int]activeProcess), lifecycle: lifecycle}
}

func (s *lifecycleState) start(task command.Command, index int, cmd *exec.Cmd) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.isStopping {
		return ErrStopped
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	// Retain every group until the full run completes: a shell can exit while
	// a background descendant remains available for later cleanup.
	s.groups[cmd.Process.Pid] = activeProcess{command: task, index: index, pid: cmd.Process.Pid}
	return nil
}

func (s *lifecycleState) stopping() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.isStopping
}

func (s *lifecycleState) signal() os.Signal {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.interrupted
}

func (s *lifecycleState) message(command command.Command, index int, text string) {
	if s.lifecycle != nil {
		s.lifecycle(command, index, text)
	}
}

// stop is idempotent. It snapshots process groups while no new child can be
// started, sends TERM, and waits only while a group survives the grace period
// before sending KILL to that group.
func (s *lifecycleState) stop(signal os.Signal, timeout time.Duration, before func()) {
	s.mu.Lock()
	if signal != nil && s.interrupted == nil {
		s.interrupted = signal
	}
	if s.isStopping {
		s.mu.Unlock()
		return
	}
	s.isStopping = true
	active := make([]activeProcess, 0, len(s.groups))
	for _, process := range s.groups {
		active = append(active, process)
	}
	s.mu.Unlock()

	sort.Slice(active, func(i, j int) bool { return active[i].index < active[j].index })
	if before != nil {
		before()
	}
	for _, process := range active {
		if terminateProcessGroup(process.pid) == nil {
			s.message(process.command, process.index, "stopping; sending SIGTERM\n")
		}
	}

	survivors := waitForSurvivingGroups(active, timeout)
	for _, process := range survivors {
		if killProcessGroup(process.pid) == nil {
			s.message(process.command, process.index, "stopping; sending SIGKILL\n")
		}
	}
}

func waitForSurvivingGroups(groups []activeProcess, timeout time.Duration) []activeProcess {
	deadline := time.Now().Add(timeout)
	for {
		survivors := groups[:0]
		for _, process := range groups {
			if processGroupAlive(process.pid) {
				survivors = append(survivors, process)
			}
		}
		if len(survivors) == 0 || timeout <= 0 || !time.Now().Before(deadline) {
			return survivors
		}
		groups = survivors
		wait := min(10*time.Millisecond, time.Until(deadline))
		time.Sleep(wait)
	}
}

// Succeeded reports whether every command exited successfully.
func Succeeded(results []Result) bool {
	for _, result := range results {
		if result.Err != nil {
			return false
		}
	}
	return true
}
