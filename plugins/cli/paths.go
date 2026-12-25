package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

const socketName = "AnythingHQControl.sock"

type environment struct {
	get  func(string) string
	home string
	os   string
}

func systemEnvironment() environment {
	home, _ := os.UserHomeDir()
	return environment{get: os.Getenv, home: home, os: runtime.GOOS}
}

func (e environment) dataDir() (string, error) {
	if dir := e.get("ANYTHINGHQ_DATA_DIR"); dir != "" {
		return dir, nil
	}
	if e.home == "" {
		return "", errors.New("cannot find your home folder; set ANYTHINGHQ_DATA_DIR")
	}
	if e.os == "darwin" {
		return filepath.Join(e.home, "Library", "Application Support", "AnythingHQ"), nil
	}
	share := e.get("XDG_DATA_HOME")
	if share == "" || !filepath.IsAbs(share) {
		share = filepath.Join(e.home, ".local", "share")
	}
	return filepath.Join(share, "anythinghq-gpui"), nil
}

func (e environment) socketPath(flag string) (string, error) {
	if flag != "" {
		return flag, nil
	}
	if path := e.get("ANYTHINGHQ_CONTROL_SOCKET"); path != "" {
		return path, nil
	}
	dir, err := e.dataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, socketName), nil
}
