// Package runner executes shell commands concurrently.
package runner

import (
	"errors"
	"io"
	"os/exec"
	"sync"

	"github.com/kensonjohnson/troupe/internal/command"
)

// Result describes a command after it has exited.
type Result struct {
	Command command.Command
	Err     error
}

// Run starts every command through /bin/sh -c, waits for all of them, and
// returns one result for each command in input order.
func Run(commands []command.Command, stdout, stderr func(command.Command, int) io.WriteCloser) []Result {
	results := make([]Result, len(commands))
	var group sync.WaitGroup
	group.Add(len(commands))

	for index, task := range commands {
		go func(index int, task command.Command) {
			defer group.Done()
			out := stdout(task, index)
			err := stderr(task, index)
			cmd := exec.Command("/bin/sh", "-c", task.Text)
			cmd.Stdout = out
			cmd.Stderr = err
			runErr := cmd.Run()
			closeErr := errors.Join(out.Close(), err.Close())
			results[index] = Result{Command: task, Err: errors.Join(runErr, closeErr)}
		}(index, task)
	}

	group.Wait()
	return results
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
