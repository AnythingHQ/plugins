package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strings"
)

func (a app) skills(args []string) int {
	if len(args) > 0 && (args[0] == "install" || args[0] == "refresh") {
		fmt.Fprintln(a.stdout, "This release of anythinghq ships no agent skills, so there is nothing to install.")
		return 0
	}
	return a.usage("skills takes install or refresh")
}

func (a app) computer(args []string) int {
	if len(args) > 0 && args[0] == "refresh" {
		return 0
	}
	return a.fail("computer control is not part of this release of anythinghq")
}

func (a app) control(socketFlag, command string, args []string) int {
	switch command {
	case "tabs":
		if len(args) > 1 || (len(args) == 1 && args[0] != "--json") {
			return a.usage("tabs takes only --json")
		}
	case "methods":
		if len(args) > 1 || (len(args) == 1 && args[0] != "--json") {
			return a.usage("methods takes only --json")
		}
	case "hello":
		if len(args) != 0 {
			return a.usage("hello takes no arguments")
		}
	case "open":
		if len(args) == 0 {
			return a.usage("open needs at least one address")
		}
	case "call":
		if len(args) == 0 || len(args) > 2 {
			return a.usage("call takes a method and optional JSON params")
		}
	}
	params, err := a.callParams(command, args)
	if err != nil {
		return a.usage("%v", err)
	}
	path, err := a.env.socketPath(socketFlag)
	if err != nil {
		return a.fail("%v", err)
	}
	session, err := connect(path, dialTimeout)
	if err != nil {
		return a.fail("%v", err)
	}
	defer session.close()
	info, err := session.hello(callTimeout)
	if err != nil {
		var remote *remoteError
		if errors.As(err, &remote) {
			return a.fail("%s", remoteMessage(remote))
		}
		return a.fail("%v", err)
	}
	if command == "hello" {
		return a.print(info)
	}
	method := methodFor(command, args)
	raw, err := session.call(method, params, callTimeout)
	if err != nil {
		var remote *remoteError
		if errors.As(err, &remote) {
			return a.fail("%s", remoteMessage(remote))
		}
		return a.fail("%v", err)
	}
	return a.show(command, args, raw)
}

func remoteMessage(remote *remoteError) string {
	switch remote.Code {
	case "refused":
		return "AnythingHQ refused this program: allow it in the prompt AnythingHQ shows, then run the command again (" + remote.Message + ")"
	case "unknown_method":
		return "this AnythingHQ does not know that method: " + remote.Message
	}
	return remote.Message + " (" + remote.Code + ")"
}

func methodFor(command string, args []string) string {
	switch command {
	case "tabs":
		return "windows"
	case "open":
		return "apply"
	case "call":
		return args[0]
	}
	return command
}

func (a app) callParams(command string, args []string) (any, error) {
	switch command {
	case "open":
		addresses := make([]string, 0, len(args))
		for _, raw := range args {
			parsed, err := url.Parse(raw)
			if err != nil || parsed.Scheme == "" || parsed.Host == "" && parsed.Scheme != "file" {
				return nil, fmt.Errorf("%q is not an address with a scheme, like https://example.com", raw)
			}
			addresses = append(addresses, raw)
		}
		return map[string]any{"ops": []any{map[string]any{"op": "open", "urls": addresses, "activate": true}}}, nil
	case "call":
		if len(args) < 2 {
			return nil, nil
		}
		text := args[1]
		if text == "-" {
			data, err := io.ReadAll(io.LimitReader(a.stdin, maxLine))
			if err != nil {
				return nil, fmt.Errorf("cannot read params from stdin: %v", err)
			}
			text = string(data)
		}
		var value map[string]any
		if err := json.Unmarshal([]byte(text), &value); err != nil || value == nil {
			return nil, errors.New("params must be one JSON object")
		}
		return value, nil
	}
	return nil, nil
}

func (a app) print(value any) int {
	text, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return a.fail("%v", err)
	}
	fmt.Fprintln(a.stdout, string(text))
	return 0
}

func (a app) show(command string, args []string, raw json.RawMessage) int {
	asJSON := len(args) == 1 && args[0] == "--json"
	switch {
	case command == "tabs" && !asJSON:
		return a.tabsTable(raw)
	case command == "methods" && !asJSON:
		return a.methodsTable(raw)
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return a.fail("AnythingHQ sent a result this command cannot read")
	}
	return a.print(value)
}

type tab struct {
	ID     any    `json:"id"`
	URL    string `json:"url"`
	Title  string `json:"title"`
	Active bool   `json:"active"`
}

type window struct {
	ID   any   `json:"id"`
	Tabs []tab `json:"tabs"`
}

func clean(text string) string {
	var out strings.Builder
	for _, r := range text {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			out.WriteRune(' ')
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

func (a app) tabsTable(raw json.RawMessage) int {
	var windows []window
	if err := json.Unmarshal(raw, &windows); err != nil {
		return a.fail("AnythingHQ sent a window list this command cannot read")
	}
	for _, w := range windows {
		for _, t := range w.Tabs {
			mark := " "
			if t.Active {
				mark = "*"
			}
			fmt.Fprintf(a.stdout, "%s %v\t%v\t%s\t%s\n", mark, w.ID, t.ID, clean(t.Title), clean(t.URL))
		}
	}
	return 0
}

type methodInfo struct {
	Name        string `json:"name"`
	Area        string `json:"area"`
	Mutates     bool   `json:"mutates"`
	Description string `json:"description"`
}

func (a app) methodsTable(raw json.RawMessage) int {
	var methods []methodInfo
	if err := json.Unmarshal(raw, &methods); err != nil {
		return a.fail("AnythingHQ sent a method list this command cannot read")
	}
	sort.Slice(methods, func(i, j int) bool { return methods[i].Name < methods[j].Name })
	for _, m := range methods {
		kind := "reads"
		if m.Mutates {
			kind = "changes"
		}
		fmt.Fprintf(a.stdout, "%s\t%s\t%s\n", m.Name, kind, clean(m.Description))
	}
	return 0
}
