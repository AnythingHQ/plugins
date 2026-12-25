package main

import (
	"fmt"
	"io"
	"os"
	"time"
)

const callTimeout = 60 * time.Second
const dialTimeout = 5 * time.Second

type app struct {
	env    environment
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
}

func main() {
	program := app{env: systemEnvironment(), stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr}
	os.Exit(program.run(os.Args[1:]))
}

func (a app) fail(format string, values ...any) int {
	fmt.Fprintf(a.stderr, "anythinghq: "+format+"\n", values...)
	return 1
}

func (a app) usage(format string, values ...any) int {
	fmt.Fprintf(a.stderr, "anythinghq: "+format+"\nRun anythinghq help for the commands.\n", values...)
	return 2
}

func (a app) run(args []string) int {
	socket := ""
	for len(args) > 0 {
		switch {
		case args[0] == "--socket" && len(args) > 1:
			socket = args[1]
			args = args[2:]
			continue
		case len(args[0]) > 9 && args[0][:9] == "--socket=":
			socket = args[0][9:]
			args = args[1:]
			continue
		}
		break
	}
	if len(args) == 0 {
		fmt.Fprint(a.stdout, helpText)
		return 0
	}
	command, rest := args[0], args[1:]
	switch command {
	case "--version", "-V", "version":
		fmt.Fprintln(a.stdout, version)
		return 0
	case "help", "--help", "-h":
		fmt.Fprint(a.stdout, helpText)
		return 0
	case "skills":
		return a.skills(rest)
	case "computer":
		return a.computer(rest)
	case "hello", "methods", "call", "tabs", "open":
		return a.control(socket, command, rest)
	}
	return a.usage("unknown command %q", command)
}

const helpText = `anythinghq drives a running AnythingHQ from the terminal.

  anythinghq tabs [--json]            list the open tabs
  anythinghq open <url>...            open each address in a new tab
  anythinghq methods [--json]         list every method the control socket answers
  anythinghq call <method> [params]   call a method; params is a JSON object, or - to read it from stdin
  anythinghq hello                    show which AnythingHQ answers and its control protocol
  anythinghq --version                print this command's version

Options:
  --socket <path>   use this control socket (default: AnythingHQControl.sock in the data folder)

Environment:
  ANYTHINGHQ_DATA_DIR         the AnythingHQ data folder that holds the control socket
  ANYTHINGHQ_CONTROL_SOCKET   the control socket itself

AnythingHQ must be running with Command Line turned on in Settings > Plugins.
`
