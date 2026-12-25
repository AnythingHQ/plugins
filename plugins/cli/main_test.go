package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type fakeApp struct {
	lock     sync.Mutex
	listener net.Listener
	requests []map[string]any
	answers  map[string]string
	protocol atomic.Int64
	refuse   atomic.Bool
}

func startFake(t *testing.T, answers map[string]string) (*fakeApp, string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "ahq")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, socketName)
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeApp{listener: listener, answers: answers}
	fake.protocol.Store(4)
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go fake.serve(conn)
		}
	}()
	return fake, path
}

func (f *fakeApp) serve(conn net.Conn) {
	defer conn.Close()
	if f.refuse.Load() {
		conn.Write([]byte(`{"id":null,"error":{"code":"refused","message":"not allowed"}}` + "\n"))
		return
	}
	reader := bufio.NewReader(conn)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return
		}
		var request map[string]any
		json.Unmarshal(line, &request)
		f.lock.Lock()
		f.requests = append(f.requests, request)
		f.lock.Unlock()
		id := request["id"]
		method, _ := request["method"].(string)
		conn.Write([]byte(`{"event":"tick","data":{}}` + "\n"))
		if method == "hello" {
			out, _ := json.Marshal(map[string]any{"id": id, "result": map[string]any{"app": "AnythingHQ", "version": "9.9.9", "protocol": f.protocol.Load(), "minClientProtocol": 4}})
			conn.Write(append(out, '\n'))
			continue
		}
		answer, ok := f.answers[method]
		if !ok {
			out, _ := json.Marshal(map[string]any{"id": id, "error": map[string]any{"code": "unknown_method", "message": method}})
			conn.Write(append(out, '\n'))
			continue
		}
		conn.Write([]byte(`{"id":` + jsonOf(id) + `,"result":` + answer + "}\n"))
	}
}

func (f *fakeApp) seen() []map[string]any {
	f.lock.Lock()
	defer f.lock.Unlock()
	return append([]map[string]any(nil), f.requests...)
}

func jsonOf(value any) string {
	out, _ := json.Marshal(value)
	return string(out)
}

func run(path string, stdin string, args ...string) (int, string, string) {
	var out, errs bytes.Buffer
	program := app{
		env:    environment{get: func(string) string { return "" }, home: "/home/x", os: "linux"},
		stdin:  strings.NewReader(stdin),
		stdout: &out,
		stderr: &errs,
	}
	if path != "" {
		args = append([]string{"--socket", path}, args...)
	}
	code := program.run(args)
	return code, out.String(), errs.String()
}

func TestVersionAndHelpNeedNoAnythingHQ(t *testing.T) {
	code, out, _ := run("", "", "--version")
	if code != 0 || strings.TrimSpace(out) != version {
		t.Fatalf("version: %d %q", code, out)
	}
	code, out, _ = run("", "", "help")
	if code != 0 || !strings.Contains(out, "anythinghq tabs") {
		t.Fatalf("help: %d %q", code, out)
	}
	code, out, _ = run("", "")
	if code != 0 || !strings.Contains(out, "drives a running AnythingHQ") {
		t.Fatalf("bare: %d", code)
	}
}

func TestTabsListsEveryTabAndMarksTheActiveOne(t *testing.T) {
	_, path := startFake(t, map[string]string{"windows": `[{"id":1,"tabs":[{"id":"a","url":"https://x.test/","title":"X\u0007","active":true},{"id":"b","url":"https://y.test/","title":"Y","active":false}]}]`})
	code, out, errs := run(path, "", "tabs")
	if code != 0 {
		t.Fatalf("code %d %s", code, errs)
	}
	want := "* 1\ta\tX \thttps://x.test/\n  1\tb\tY\thttps://y.test/\n"
	if out != want {
		t.Fatalf("got %q want %q", out, want)
	}
}

func TestHelloIsSentFirstWithTheProtocolAndEveryCallFollowsIt(t *testing.T) {
	fake, path := startFake(t, map[string]string{"windows": `[]`})
	run(path, "", "tabs")
	if len(fake.seen()) != 2 || fake.seen()[0]["method"] != "hello" || fake.seen()[1]["method"] != "windows" {
		t.Fatalf("requests %v", fake.seen())
	}
	params := fake.seen()[0]["params"].(map[string]any)
	if params["protocol"].(float64) != 4 {
		t.Fatalf("params %v", params)
	}
}

func TestOpenSendsOneApplyWithEveryAddressAndRefusesBadOnes(t *testing.T) {
	fake, path := startFake(t, map[string]string{"apply": `{"ok":true}`})
	code, _, errs := run(path, "", "open", "https://a.test/", "https://b.test/x")
	if code != 0 {
		t.Fatalf("code %d %s", code, errs)
	}
	ops := fake.seen()[1]["params"].(map[string]any)["ops"].([]any)
	urls := ops[0].(map[string]any)["urls"].([]any)
	if len(ops) != 1 || len(urls) != 2 || urls[1] != "https://b.test/x" {
		t.Fatalf("ops %v", ops)
	}
	code, _, errs = run(path, "", "open", "not a url")
	if code != 2 || !strings.Contains(errs, "not an address") {
		t.Fatalf("bad address: %d %q", code, errs)
	}
	code, _, _ = run(path, "", "open")
	if code != 2 {
		t.Fatalf("no address: %d", code)
	}
}

func TestCallTakesParamsFromTheArgumentOrStdinAndRejectsNonObjects(t *testing.T) {
	fake, path := startFake(t, map[string]string{"workspace": `{"ok":1}`})
	code, out, _ := run(path, "", "call", "workspace", `{"window":3}`)
	if code != 0 || !strings.Contains(out, `"ok": 1`) {
		t.Fatalf("call: %d %q", code, out)
	}
	if fake.seen()[1]["params"].(map[string]any)["window"].(float64) != 3 {
		t.Fatalf("params %v", fake.seen()[1])
	}
	code, _, _ = run(path, `{"window":4}`, "call", "workspace", "-")
	if code != 0 || fake.seen()[3]["params"].(map[string]any)["window"].(float64) != 4 {
		t.Fatalf("stdin: %d", code)
	}
	for _, bad := range []string{`[1]`, `"x"`, `null`, `{`, ``} {
		code, _, _ = run(path, "", "call", "workspace", bad)
		if code != 2 {
			t.Fatalf("%q gave %d", bad, code)
		}
	}
}

func TestAnUnknownMethodAndARefusalSayWhatToDo(t *testing.T) {
	_, path := startFake(t, nil)
	code, _, errs := run(path, "", "call", "nope")
	if code != 1 || !strings.Contains(errs, "does not know that method") {
		t.Fatalf("unknown: %d %q", code, errs)
	}
	fake, refusing := startFake(t, nil)
	fake.refuse.Store(true)
	code, _, errs = run(refusing, "", "tabs")
	if code != 1 || !strings.Contains(errs, "allow it in the prompt") {
		t.Fatalf("refused: %d %q", code, errs)
	}
}

func TestAnOldAnythingHQIsNamedAndNothingElseIsSent(t *testing.T) {
	fake, path := startFake(t, map[string]string{"windows": `[]`})
	fake.protocol.Store(3)
	code, _, errs := run(path, "", "tabs")
	if code != 1 || !strings.Contains(errs, "update AnythingHQ") {
		t.Fatalf("old app: %d %q", code, errs)
	}
	if len(fake.seen()) != 1 {
		t.Fatalf("sent %d requests", len(fake.seen()))
	}
}

func TestAMissingSocketSaysAnythingHQIsNotRunningOrControlIsOff(t *testing.T) {
	code, _, errs := run(filepath.Join(os.TempDir(), "ahq-none", socketName), "", "tabs")
	if code != 1 || !strings.Contains(errs, "not running, or control is off") {
		t.Fatalf("missing: %d %q", code, errs)
	}
}

func TestSocketDiscoveryFollowsTheFlagThenTheEnvironmentThenTheDataFolder(t *testing.T) {
	linux := func(values map[string]string) environment {
		return environment{get: func(key string) string { return values[key] }, home: "/home/u", os: "linux"}
	}
	cases := []struct {
		env  environment
		flag string
		want string
	}{
		{linux(nil), "/x/s", "/x/s"},
		{linux(map[string]string{"ANYTHINGHQ_CONTROL_SOCKET": "/y/s"}), "", "/y/s"},
		{linux(map[string]string{"ANYTHINGHQ_DATA_DIR": "/d"}), "", "/d/" + socketName},
		{linux(map[string]string{"XDG_DATA_HOME": "/xdg"}), "", "/xdg/anythinghq-gpui/" + socketName},
		{linux(map[string]string{"XDG_DATA_HOME": "relative"}), "", "/home/u/.local/share/anythinghq-gpui/" + socketName},
		{linux(nil), "", "/home/u/.local/share/anythinghq-gpui/" + socketName},
		{environment{get: func(string) string { return "" }, home: "/Users/u", os: "darwin"}, "", "/Users/u/Library/Application Support/AnythingHQ/" + socketName},
	}
	for _, c := range cases {
		got, err := c.env.socketPath(c.flag)
		if err != nil || got != c.want {
			t.Errorf("%v %q: got %q %v want %q", c.env.os, c.flag, got, err, c.want)
		}
	}
}

func TestTheAfterUpdateStepsSucceedWithoutAnythingHQRunning(t *testing.T) {
	for _, args := range [][]string{{"skills", "install", "--auto"}, {"skills", "refresh"}, {"computer", "refresh"}} {
		code, _, errs := run("", "", args...)
		if code != 0 {
			t.Errorf("%v: %d %q", args, code, errs)
		}
	}
	code, _, _ := run("", "", "computer", "setup")
	if code != 1 {
		t.Errorf("computer setup should say it is not part of this release: %d", code)
	}
}

func TestMethodsPrintsASortedTableOrTheRawJSON(t *testing.T) {
	_, path := startFake(t, map[string]string{"methods": `[{"name":"b","area":"x","mutates":true,"description":"Does b."},{"name":"a","area":"x","mutates":false,"description":"Does a."}]`})
	_, out, _ := run(path, "", "methods")
	if out != "a\treads\tDoes a.\nb\tchanges\tDoes b.\n" {
		t.Fatalf("table %q", out)
	}
	_, out, _ = run(path, "", "methods", "--json")
	if !strings.Contains(out, `"name": "b"`) {
		t.Fatalf("json %q", out)
	}
}
