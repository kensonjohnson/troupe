# troupe

`troupe` runs shell commands concurrently and labels their output.

## Requirements

Go 1.24 or newer. Commands run through `/bin/sh -c`, so troupe supports macOS
and Linux.

## Use with Go tools (primary)

From the module or workspace where you want to use it:

```sh
go get -tool github.com/kensonjohnson/troupe@<version>
go tool troupe "go run ./api" "go run ./web"
```

Go can also resolve the declared tool by its complete package path:

```sh
go tool github.com/kensonjohnson/troupe "go run ./api" "go run ./web"
```

This does not install a binary on `PATH`. `go tool` requires that the tool was
first added with `go get -tool` (or declared in `go.mod`).

## Install a PATH binary (alternative)

```sh
go install github.com/kensonjohnson/troupe@<version>
troupe "go run ./api" "go run ./web"
```

## Usage

```text
troupe [options] "<shell-command>"...
troupe --config troupe.json [options]
```

Every positional command starts concurrently. Troupe exits successfully only
when every command exits successfully. Options must be placed before commands;
use `--` to delimit commands that begin with `-`.

| Option | Behavior |
| --- | --- |
| `--config path` | Run commands and options from a strict JSON configuration file; cannot be combined with positional commands. Explicitly supplied options override values from the file. |
| `--prefix index` | Label each line with a one-based command index (default). |
| `--prefix name` | Label named commands by name; direct positional commands are unnamed and fall back to their one-based index. |
| `--prefix none` | Do not add a label. |
| `--color auto` | Color labels only when stdout is a terminal (default). |
| `--color always` | Always color labels. |
| `--color never` | Never color labels. |
| `--raw` | Pass command output through without troupe-added labels, ANSI color, or lifecycle messages. |
| `--kill-on-fail` | After a command exhausts its retries and fails, stop the other command process groups. |
| `--kill-timeout duration` | Wait this long after `SIGTERM` before sending `SIGKILL` during cleanup (default `5s`). |
| `--restart count` | Retry a failed command at most this many times (default `0`). |

For example:

```sh
troupe "printf 'api\\n'" "printf 'web\\n'"
# [1] api
# [2] web
```

A JSON configuration supplies names and optional per-command label colors:

```json
{
  "commands": [
    {"command": "go run ./cmd/api", "name": "api", "color": "cyan"},
    {"command": "go run ./cmd/web", "name": "web", "color": "magenta"}
  ],
  "options": {
    "prefix": "name",
    "color": "auto",
    "raw": false,
    "killOnFail": true,
    "killTimeout": "5s",
    "restart": 0
  }
}
```

All fields under `options` are optional and otherwise use CLI defaults. Command
colors are `black`, `red`, `green`, `yellow`, `blue`, `magenta`, `cyan`, or
`white`. Unknown fields and invalid values are rejected before any command
starts. See [`examples/troupe.json`](examples/troupe.json).

Output order is intentionally nondeterministic because commands run
concurrently, but individual completed lines are serialized. Commands that do
not end with a newline are emitted when they exit. On `SIGINT`, `SIGTERM`, or a
terminal failure with `--kill-on-fail`, Troupe sends `SIGTERM` to each active
command process group, waits for `--kill-timeout`, then sends `SIGKILL` to any
remaining group. Lifecycle messages are written to stderr with command labels
unless `--raw` is set.

## Releases

Versioned GitHub releases contain `darwin` and `linux` archives for `amd64` and
`arm64`, plus `SHA256SUMS`. Release tags use Go-compatible semantic versions.
