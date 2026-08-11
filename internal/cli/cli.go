// Package cli implements troupe's command-line interface.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/kensonjohnson/troupe/internal/command"
	"github.com/kensonjohnson/troupe/internal/output"
	"github.com/kensonjohnson/troupe/internal/runner"
)

const usage = `Usage: troupe [options] "<shell-command>"...

Run each positional shell command concurrently through /bin/sh -c.
Options must appear before commands; use -- to delimit commands beginning with -.

Options:
  --prefix index|name|none  Output label style (default: index)
  --color auto|always|never Color output labels (default: auto)
  --raw                     Write command output without prefixes or color
  --kill-on-fail            Stop remaining commands after a terminal failure
  --kill-timeout duration   Grace period before forced cleanup (default 5s)
  --restart count           Retry each failed command up to count times
  --version                 Print version and exit
  --help                    Print this help and exit
`

// Run executes the CLI and returns its process exit status.
func Run(args []string, stdout, stderr io.Writer, version string) int {
	flags := flag.NewFlagSet("troupe", flag.ContinueOnError)
	flags.SetOutput(stderr)
	prefix := flags.String("prefix", string(output.PrefixIndex), "output label style")
	color := flags.String("color", "auto", "output label color mode")
	raw := flags.Bool("raw", false, "write output without decoration")
	killOnFail := flags.Bool("kill-on-fail", false, "stop remaining commands after a terminal failure")
	killTimeout := flags.Duration("kill-timeout", 5*time.Second, "grace period before forced cleanup")
	restart := flags.Int("restart", 0, "retry each failed command")
	showVersion := flags.Bool("version", false, "print version")
	flags.Usage = func() { fmt.Fprint(stderr, usage) }

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, version)
		return 0
	}
	if *killTimeout < 0 {
		fmt.Fprintln(stderr, "troupe: --kill-timeout must not be negative")
		return 2
	}
	if *restart < 0 {
		fmt.Fprintln(stderr, "troupe: --restart must not be negative")
		return 2
	}

	outputPrefix := output.Prefix(*prefix)
	if outputPrefix != output.PrefixIndex && outputPrefix != output.PrefixName && outputPrefix != output.PrefixNone {
		fmt.Fprintf(stderr, "troupe: invalid --prefix value %q (want index, name, or none)\n", *prefix)
		return 2
	}
	colorEnabled, err := colorEnabled(*color, stdout)
	if err != nil {
		fmt.Fprintf(stderr, "troupe: %v\n", err)
		return 2
	}
	if flags.NArg() == 0 {
		fmt.Fprintln(stderr, "troupe: at least one shell command is required")
		fmt.Fprint(stderr, "Run 'troupe --help' for usage.\n")
		return 2
	}

	commands := make([]command.Command, flags.NArg())
	for index, text := range flags.Args() {
		commands[index] = command.Command{Text: text}
	}
	printer := output.New(stdout, stderr, output.Options{
		Prefix: outputPrefix,
		Color:  colorEnabled && !*raw,
		Raw:    *raw,
	})
	outcome := runner.RunWithOptions(commands,
		func(cmd command.Command, index int) io.WriteCloser { return printer.Writer(cmd, index, false) },
		func(cmd command.Command, index int) io.WriteCloser { return printer.Writer(cmd, index, true) },
		runner.Options{
			KillOnFail:  *killOnFail,
			KillTimeout: *killTimeout,
			Restart:     *restart,
			Lifecycle:   printer.Lifecycle,
		},
	)
	if outcome.Signal != nil {
		return runner.SignalExitStatus(outcome.Signal)
	}
	if runner.Succeeded(outcome.Results) {
		return 0
	}
	return 1
}

func colorEnabled(mode string, stdout io.Writer) (bool, error) {
	switch mode {
	case "always":
		return true, nil
	case "never":
		return false, nil
	case "auto":
		file, ok := stdout.(*os.File)
		if !ok {
			return false, nil
		}
		info, err := file.Stat()
		if err != nil {
			return false, nil
		}
		return info.Mode()&os.ModeCharDevice != 0, nil
	default:
		return false, fmt.Errorf("invalid --color value %q (want auto, always, or never)", mode)
	}
}
