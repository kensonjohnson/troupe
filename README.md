# troupe

`troupe` runs shell commands concurrently and attributes their output. It is a
small, dependency-free Go CLI for macOS and Linux.

## Scope and requirements

- Go **1.24 or newer** is required to install or run the tool with Go tools.
- Commands run through `/bin/sh -c`; shell syntax, quoting, expansion, and
  environment handling are therefore provided by that shell. Quote each whole
  command for the shell that invokes `troupe`.
- v1 supports **macOS and Linux only**. Each command has a Unix process group
  so Troupe can clean up its descendants. Windows support, including Windows
  process-tree lifecycle handling, is deferred.
- Troupe is Go-native. It does **not** aim to be compatible with
  [`concurrently`](https://github.com/open-cli-tools/concurrently): its flags,
  configuration format, output, and lifecycle behavior are its own contract.

There are no external runtime dependencies.

## Install and run

### Go tools (primary)

From the module or workspace where you want to use Troupe:

```sh
go get -tool github.com/kensonjohnson/troupe@<version>
go tool troupe "go run ./api" "go run ./web"
```

Go can also resolve the declared tool by complete package path:

```sh
go tool github.com/kensonjohnson/troupe "go run ./api" "go run ./web"
```

This workflow does not put a binary on `PATH`; `go tool` needs the tool to be
added with `go get -tool` (or declared in `go.mod`).

### PATH binary (alternative)

```sh
go install github.com/kensonjohnson/troupe@<version>
troupe "go run ./api" "go run ./web"
```

## Direct commands

```text
troupe [options] "<shell-command>"...
troupe --config troupe.json [options]
```

Every positional command starts concurrently. Options must precede positional
commands; use `--` before a command that starts with `-`.

```sh
troupe "printf 'api ready\\n'" "printf 'web ready\\n'"
# [1] api ready
# [2] web ready
```

The two lines can appear in either order.

### Flags

| Flag | Default | Behavior |
| --- | --- | --- |
| `--config path` | none | Read commands and optional settings from a strict JSON file. It cannot be combined with positional commands. |
| `--prefix index\|name\|none` | `index` | Use a one-based index, a configured command name (falling back to its index), or no output-line label. |
| `--color auto\|always\|never` | `auto` | Color labels only when stdout is a terminal, always color labels, or never color labels. |
| `--raw` | `false` | Pass command stdout/stderr through without Troupe-added labels or color, and suppress lifecycle messages. It does not strip ANSI sequences emitted by a command. |
| `--kill-on-fail` | `false` | After a command has exhausted retries and fails, stop the other active command process groups. |
| `--kill-timeout duration` | `5s` | Grace period after cleanup `SIGTERM` before `SIGKILL` is sent to surviving groups. It must be nonnegative; `0s` escalates immediately. Durations use Go syntax, such as `250ms`, `2s`, or `1m`. |
| `--restart count` | `0` | Retry each failed command at most this many times; the original invocation is not a retry. The count must be nonnegative. |
| `--version` | — | Print the build version (`dev` for an unreleased local build) and exit successfully. |
| `--help` | — | Print usage and exit successfully. |

For example, stop a long-running sibling when another command fails:

```sh
troupe --kill-on-fail --kill-timeout 2s "exit 1" "sleep 30"
```

Retry a command up to two times after failed attempts:

```sh
troupe --restart 2 "./start-service"
```

For undecorated data suitable for a pipe, use raw output. To retain ordinary
output but explicitly disable Troupe label color, use `--color never`:

```sh
troupe --raw "printf 'one\\ntwo\\n'"
troupe --color never "printf 'plain\\n'"
```

## JSON configuration

`troupe.json` in this repository is a runnable example:

```sh
go run . --config troupe.json
# or, after adding the tool:
# go tool troupe --config troupe.json
```

Its schema is:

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

`commands` is required and must be a nonempty array. Every item requires a
nonblank string `command`, which is passed unchanged to `/bin/sh -c`. Optional
`name` is a unique nonblank string; when omitted, `prefix: "name"` falls back
to the command index. Optional command `color` is a string from `black`, `red`,
`green`, `yellow`, `blue`, `magenta`, `cyan`, or `white`; when it is omitted,
a colored label uses cyan.

`options` is optional, and omitting a field uses the corresponding flag
default: `prefix: "index"`, `color: "auto"`, `raw: false`,
`killOnFail: false`, `killTimeout: "5s"`, and `restart: 0`. Its field names
are case-sensitive camelCase, and its JSON values must use the types shown in
the schema (notably, `killTimeout` is a duration string).
The document is strict: unknown fields, `null` option values, wrong types,
invalid enum/duration values, blank commands or names, duplicate names, and
extra JSON values are rejected before any command starts.

Explicitly supplied command-line flags override only their corresponding JSON
settings. Omitted flags leave the file's values intact. For example, this
keeps all other settings in the file while turning off raw mode and label
color:

```sh
troupe --config troupe.json --raw=false --color never
```

## Output, cleanup, and exit status

Troupe serializes completed output lines so fragments from different commands
do not interleave. Command order is intentionally nondeterministic. A final
line without a newline is emitted when that command exits. Stdout remains on
stdout and stderr remains on stderr.

Outside `--raw`, restart and cleanup messages go to stderr and are attributed
with the command label. `--prefix none` suppresses labels on command output
lines; lifecycle messages remain attributed. `--color auto` bases its terminal
decision on stdout, including when a command writes to stderr.

When `--kill-on-fail` is enabled, a terminal failure first emits its failure
message, then Troupe sends `SIGTERM` to active command process groups. It waits
up to `--kill-timeout`, polling for graceful exits, and sends `SIGKILL` only to
groups that remain. The same cleanup happens after parent `SIGINT` or
`SIGTERM`. Cleanup is scoped to the process groups Troupe created; it is not a
Windows process-tree guarantee.

| Condition | Exit status |
| --- | --- |
| Every command eventually exits zero | `0` |
| One or more commands terminally fail, including a start failure or exhausted retry budget | `1` |
| Invalid flags, invalid configuration, mixed `--config` and positional commands, or no command | `2` |
| Parent receives `SIGINT` | `130` |
| Parent receives `SIGTERM` | `143` |

## Development

The checked-in [`Justfile`](Justfile) provides reproducible local checks (and
requires only `just`, Go, and the repository's existing shell tools):

```sh
just fmt          # format Go source
just fmt-check    # fail if formatting is needed
just test         # normal test suite
just race         # race-enabled test suite
just vet          # go vet ./...
just build        # go build .
just cross-build  # CGO-free darwin/linux amd64/arm64 build check
just smoke        # run the checked-in troupe.json
just release-check v1.0.0-test  # build and verify local release archives
just check        # format check, vet, race tests, and build
```

The release check writes ignored files under `dist/`. Versioned GitHub releases
use Go-compatible semantic-version tags and contain CGO-free `darwin` and
`linux` archives for `amd64` and `arm64`, plus `SHA256SUMS`; no release is
published by these local commands.
