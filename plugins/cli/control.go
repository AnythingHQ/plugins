package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"
)

type remoteError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *remoteError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

type reply struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *remoteError    `json:"error"`
}

type helloResult struct {
	App               string `json:"app"`
	Version           string `json:"version"`
	Protocol          int    `json:"protocol"`
	MinClientProtocol int    `json:"minClientProtocol"`
}

type client struct {
	conn   net.Conn
	reader *bufio.Reader
	next   int
}

func connect(path string, timeout time.Duration) (*client, error) {
	conn, err := net.DialTimeout("unix", path, timeout)
	if err != nil {
		return nil, describeDial(path, err)
	}
	return &client{conn: conn, reader: bufio.NewReaderSize(conn, 64*1024)}, nil
}

func describeDial(path string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("AnythingHQ is not running, or control is off: there is no control socket at %s. Start AnythingHQ and turn on Command Line in Settings > Plugins", path)
	}
	if errors.Is(err, os.ErrPermission) {
		return fmt.Errorf("this user cannot open the control socket at %s", path)
	}
	return fmt.Errorf("cannot reach AnythingHQ at %s: %v", path, err)
}

func (c *client) close() {
	c.conn.Close()
}

func (c *client) readLine() ([]byte, error) {
	var line []byte
	for {
		chunk, err := c.reader.ReadSlice('\n')
		line = append(line, chunk...)
		if len(line) > maxLine {
			return nil, errors.New("AnythingHQ sent a line over 1 MiB")
		}
		if err == nil {
			return bytes.TrimRight(line, "\r\n"), nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) {
			return nil, errors.New("AnythingHQ closed the connection before it answered; control may have been turned off")
		}
		return nil, err
	}
}

func (c *client) call(method string, params any, timeout time.Duration) (json.RawMessage, error) {
	c.next++
	request := map[string]any{"id": c.next, "method": method}
	if params != nil {
		request["params"] = params
	}
	line, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	if len(line)+1 > maxLine {
		return nil, errors.New("the request is over 1 MiB")
	}
	c.conn.SetDeadline(time.Now().Add(timeout))
	if _, err := c.conn.Write(append(line, '\n')); err != nil {
		if raw, readErr := c.readLine(); readErr == nil {
			var answer reply
			if json.Unmarshal(raw, &answer) == nil && answer.Error != nil {
				return nil, answer.Error
			}
		}
		return nil, fmt.Errorf("cannot send to AnythingHQ: %v", err)
	}
	for {
		raw, err := c.readLine()
		if err != nil {
			var timeoutError net.Error
			if errors.As(err, &timeoutError) && timeoutError.Timeout() {
				return nil, errors.New("AnythingHQ did not answer in time; the request may still run")
			}
			return nil, err
		}
		var answer reply
		if json.Unmarshal(raw, &answer) != nil {
			continue
		}
		if len(answer.ID) == 0 && answer.Error == nil {
			continue
		}
		if string(answer.ID) != "null" && len(answer.ID) > 0 && string(answer.ID) != fmt.Sprint(c.next) {
			continue
		}
		if answer.Error != nil {
			return nil, answer.Error
		}
		return answer.Result, nil
	}
}

func (c *client) hello(timeout time.Duration) (helloResult, error) {
	raw, err := c.call("hello", map[string]any{
		"protocol": protocolNumber,
		"caller":   map[string]any{"name": "anythinghq", "app": "anythinghq"},
	}, timeout)
	if err != nil {
		var remote *remoteError
		if errors.As(err, &remote) && remote.Code == "unsupported_protocol" {
			return helloResult{}, fmt.Errorf("this anythinghq is older than AnythingHQ expects: update the command (%s)", remote.Message)
		}
		return helloResult{}, err
	}
	var result helloResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return helloResult{}, errors.New("AnythingHQ answered hello with something this command cannot read")
	}
	if result.Protocol < minAppProtocol {
		return helloResult{}, fmt.Errorf("AnythingHQ %s speaks control protocol %d and this command needs %d: update AnythingHQ", result.Version, result.Protocol, minAppProtocol)
	}
	return result, nil
}
