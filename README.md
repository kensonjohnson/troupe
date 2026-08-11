# troupe

Run multiple shell commands at once with readable, attributed output and Unix
process-group cleanup.

## Requirements

- Go 1.24 or later
- macOS or Linux
- `/bin/sh` for command execution

Troupe has no runtime dependencies beyond the Go binary it builds.

## Install and run

### Go tools

Add Troupe to a Go module or workspace, then run it through Go:

```sh
go get -tool github.com/kensonjohnson/troupe@<version>
go tool troupe "go run ./api" "go run ./web"
```

A declared tool can also be addressed by its complete package path:

```sh
go tool github.com/kensonjohnson/troupe "go run ./api" "go run ./web"
```

This workflow does not install a binary on `PATH`.

### PATH binary

```sh
go install github.com/kensonjohnson/troupe@<version>
troupe "go run ./api" "go run ./web"
```

## Direct commands

```text
troupe [options] "<shell-command>"...
troupe --config troupe.json [options]
```

Each positional command is executed by `/bin/sh -c`. Quote each complete
command for the shell that starts Troupe. Options precede positional commands;
use `--` before a command that begins with `-`.

```sh
troupe "printf 'api ready\n'" "printf 'web ready\n'"
# [1] api ready
# [2] web ready
```

Commands start at the same time, so line order is not guaranteed. Completed
lines are serialized, and a final line without a newline is emitted when its
command exits.

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--config path` | — | Read commands and settings from a strict JSON file. It cannot be combined with positional commands. |
| `--prefix index\|name\|none` | `index` | Label command output with a one-based index, a configured name (falling back to its index), or no label. |
| `--color auto\|always\|never` | `auto` | Color labels when stdout is a terminal, always color labels, or never color labels. |
| `--raw` | `false` | Pass through command stdout/stderr without Troupe labels or color, and omit lifecycle messages. Command-generated ANSI escapes are unchanged. |
| `--kill-on-fail` | `false` | After a command exhausts its retries and fails, stop the other active command process groups. |
| `--kill-timeout duration` | `5s` | Grace period after cleanup `SIGTERM` before `SIGKILL` is sent to surviving groups. Accepts Go durations such as `250ms`, `2s`, and `1m`. |
| `--restart count` | `0` | Retry a failed command up to this many times. The original invocation is not a retry. |
| `--version` | — | Print the build version. Local builds report `dev`. |
| `--help` | — | Print command help. |

`--restart` and `--kill-timeout` reject negative values.

### Lifecycle examples

Stop a long-running sibling after a failure:

```sh
troupe --kill-on-fail --kill-timeout 2s "exit 1" "sleep 30"
```

Retry a command twice after failed attempts:

```sh
troupe --restart 2 "./start-service"
```

Use raw output for piping, or disable Troupe label color while retaining labels:

```sh
troupe --raw "printf 'one\ntwo\n'"
troupe --color never "printf 'plain\n'"
```

## JSON configuration

The repository includes a runnable example:

```sh
go run . --config troupe.json
```

Configuration files use this shape:

```json
{
  "commands": [
    {
      "command": "go run ./cmd/api",
      "name": "api",
      "color": "cyan"
    }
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

`commands` is required and must be a nonempty array. Each command requires a
nonblank `command` string. `name` is optional but, when set, must be unique and
nonblank. `color` is optional and accepts `black`, `red`, `green`, `yellow`,
`blue`, `magenta`, `cyan`, or `white`.

`options` is optional. Omitted fields use the flag defaults. Field names are
case-sensitive camelCase; `killTimeout` is a duration string. Unknown fields,
null values, wrong types, invalid durations or enum values, blank commands or
names, duplicate names, and extra JSON values are rejected before a command
starts.

Explicit command-line flags override only the corresponding configuration
values:

```sh
troupe --config troupe.json --raw=false --color never
```

## Output, cleanup, and exit status

Stdout remains on stdout and stderr remains on stderr. Outside `--raw`, retry
and cleanup messages go to stderr with a command label. `--prefix none`
removes labels from command output lines; lifecycle messages remain attributed.

After `--kill-on-fail`, `SIGINT`, or `SIGTERM`, Troupe sends `SIGTERM` to each
active command process group. It waits up to `--kill-timeout` for graceful
exit, then sends `SIGKILL` only to surviving groups. Cleanup applies to process
groups created by Troupe.

| Condition | Exit status |
| --- | --- |
| Every command eventually exits zero | `0` |
| A command fails to start or exhausts its retry budget | `1` |
| Invalid flags or configuration, mixed inputs, or no command | `2` |
| Parent receives `SIGINT` | `130` |
| Parent receives `SIGTERM` | `143` |

## Development

The [Justfile](Justfile) provides local checks:

```sh
just fmt
just fmt-check
just test
just race
just vet
just build
just cross-build
just smoke
just release-check v1.0.0-test
just check
```

`release-check` writes ignored archives under `dist/`. Versioned GitHub
releases contain CGO-free macOS and Linux archives for `amd64` and `arm64`,
along with `SHA256SUMS`.
