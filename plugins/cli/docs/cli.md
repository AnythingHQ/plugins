# The anythinghq command

`anythinghq` drives a running AnythingHQ from the terminal through its control socket. AnythingHQ must be running with
Command Line turned on in Settings > Plugins.

## Commands

| Command | What it does |
| --- | --- |
| `anythinghq tabs [--json]` | Lists the open tabs: window, tab id, title and address. The active tab is marked with `*`. |
| `anythinghq open <url>...` | Opens each address in a new tab and shows the first. |
| `anythinghq methods [--json]` | Lists every method the control socket answers, and whether it reads or changes. |
| `anythinghq call <method> [params]` | Calls any method. `params` is one JSON object, or `-` to read it from standard input. |
| `anythinghq hello` | Shows which AnythingHQ answered and its control protocol. |
| `anythinghq --version` | Prints this command's own version. |

`--socket <path>` before the command uses another control socket.

## Finding the socket

In order: `--socket`, `ANYTHINGHQ_CONTROL_SOCKET`, then `AnythingHQControl.sock` in the data folder: `ANYTHINGHQ_DATA_DIR`,
else `~/Library/Application Support/AnythingHQ` on macOS and `${XDG_DATA_HOME:-~/.local/share}/anythinghq-gpui` on Linux.

## What it checks

- It sends `hello` with control protocol 4 before anything else and stops if AnythingHQ speaks an older one.
- A missing socket says AnythingHQ is not running or control is off. A refusal tells you to allow the program in the
  prompt AnythingHQ shows. An unknown method says the AnythingHQ is older than the command expects.
- Replies and requests are limited to 1 MiB a line, the limit the socket keeps.
- Control characters in titles and addresses are replaced before they reach your terminal.

## Exit codes

`0` on success, `1` when AnythingHQ could not be reached or refused, `2` for a command used wrongly.

## What this release does not have

This is a small first release. It has no `browse`, `repl`, `computer` or agent skills commands. `skills install`,
`skills refresh` and `computer refresh` succeed without doing anything so AnythingHQ's after-update steps pass, and
`computer setup` says it is not part of this release. The command sends no usage data and makes no network requests.
