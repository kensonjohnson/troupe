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
	"github.com/kensonjohnson/troupe/internal/config"
	"github.com/kensonjohnson/troupe/internal/output"
	"github.com/kensonjohnson/troupe/internal/runner"
)

const usage = `Usage: troupe [options] "<shell-command>"...
       troupe --config path [options]

Run each shell command concurrently through /bin/sh -c.
Options must appear before commands; use -- to delimit commands beginning with -.

Options:
  --config path             Read commands and options from a JSON configuration file
  --prefix index|name|none  Output label style (default: index)
  --color auto|always|never Color output labels (default: auto)
  --raw                     Write command output without prefixes or color
  --kill-on-fail            Stop remaining commands after a terminal failure
  --kill-timeout duration   Grace period before forced cleanup (default 5s)
  --restart count           Retry each failed command up to count times
  --version                 Print version and exit
  --help                    Print this help and exit
`

type runOptions struct {
	prefix      string
	color       string
	raw         bool
	killOnFail  bool
	killTimeout time.Duration
	restart     int
}

func defaultRunOptions() runOptions {
	return runOptions{
		prefix:      string(output.PrefixIndex),
		color:       "auto",
		killTimeout: 5 * time.Second,
	}
}

// Run executes the CLI and returns its process exit status.
func Run(args []string, stdout, stderr io.Writer, version string) int {
	defaults := defaultRunOptions()
	flags := flag.NewFlagSet("troupe", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "read JSON configuration")
	prefix := flags.String("prefix", defaults.prefix, "output label style")
	color := flags.String("color", defaults.color, "output label color mode")
	raw := flags.Bool("raw", defaults.raw, "write output without decoration")
	killOnFail := flags.Bool("kill-on-fail", defaults.killOnFail, "stop remaining commands after a terminal failure")
	killTimeout := flags.Duration("kill-timeout", defaults.killTimeout, "grace period before forced cleanup")
	restart := flags.Int("restart", defaults.restart, "retry each failed command")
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

	cliValues := runOptions{
		prefix:      *prefix,
		color:       *color,
		raw:         *raw,
		killOnFail:  *killOnFail,
		killTimeout: *killTimeout,
		restart:     *restart,
	}
	provided := make(map[string]bool)
	flags.Visit(func(item *flag.Flag) { provided[item.Name] = true })

	var commands []command.Command
	options := cliValues
	if *configPath != "" {
		if flags.NArg() != 0 {
			fmt.Fprintln(stderr, "troupe: --config cannot be combined with positional commands")
			return 2
		}
		loaded, err := config.Load(*configPath)
		if err != nil {
			fmt.Fprintf(stderr, "troupe: %v\n", err)
			return 2
		}
		commands = loaded.Commands
		options = applyConfig(defaults, loaded.Options)
		applyProvided(&options, cliValues, provided)
	} else {
		if flags.NArg() == 0 {
			fmt.Fprintln(stderr, "troupe: at least one shell command is required")
			fmt.Fprint(stderr, "Run 'troupe --help' for usage.\n")
			return 2
		}
		commands = make([]command.Command, flags.NArg())
		for index, text := range flags.Args() {
			commands[index] = command.Command{Text: text}
		}
	}

	if err := validateRunOptions(options); err != nil {
		fmt.Fprintf(stderr, "troupe: %v\n", err)
		return 2
	}
	colorEnabled, err := colorEnabled(options.color, stdout)
	if err != nil {
		fmt.Fprintf(stderr, "troupe: %v\n", err)
		return 2
	}
	printer := output.New(stdout, stderr, output.Options{
		Prefix: output.Prefix(options.prefix),
		Color:  colorEnabled && !options.raw,
		Raw:    options.raw,
	})
	outcome := runner.RunWithOptions(commands,
		func(cmd command.Command, index int) io.WriteCloser { return printer.Writer(cmd, index, false) },
		func(cmd command.Command, index int) io.WriteCloser { return printer.Writer(cmd, index, true) },
		runner.Options{
			KillOnFail:  options.killOnFail,
			KillTimeout: options.killTimeout,
			Restart:     options.restart,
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

func applyConfig(options runOptions, values config.Options) runOptions {
	if values.Prefix != nil {
		options.prefix = *values.Prefix
	}
	if values.Color != nil {
		options.color = *values.Color
	}
	if values.Raw != nil {
		options.raw = *values.Raw
	}
	if values.KillOnFail != nil {
		options.killOnFail = *values.KillOnFail
	}
	if values.KillTimeout != nil {
		options.killTimeout = *values.KillTimeout
	}
	if values.Restart != nil {
		options.restart = *values.Restart
	}
	return options
}

func applyProvided(options *runOptions, values runOptions, provided map[string]bool) {
	if provided["prefix"] {
		options.prefix = values.prefix
	}
	if provided["color"] {
		options.color = values.color
	}
	if provided["raw"] {
		options.raw = values.raw
	}
	if provided["kill-on-fail"] {
		options.killOnFail = values.killOnFail
	}
	if provided["kill-timeout"] {
		options.killTimeout = values.killTimeout
	}
	if provided["restart"] {
		options.restart = values.restart
	}
}

func validateRunOptions(options runOptions) error {
	if options.killTimeout < 0 {
		return errors.New("--kill-timeout must not be negative")
	}
	if options.restart < 0 {
		return errors.New("--restart must not be negative")
	}
	outputPrefix := output.Prefix(options.prefix)
	if outputPrefix != output.PrefixIndex && outputPrefix != output.PrefixName && outputPrefix != output.PrefixNone {
		return fmt.Errorf("invalid --prefix value %q (want index, name, or none)", options.prefix)
	}
	if options.color != "auto" && options.color != "always" && options.color != "never" {
		return fmt.Errorf("invalid --color value %q (want auto, always, or never)", options.color)
	}
	return nil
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
