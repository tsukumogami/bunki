// Command fakeniwa stands in for niwa in tests. Each run appends one JSON
// line holding its arguments, environment and working directory to calls.log
// beside its executable, prints stdout.txt and stderr.txt from beside it to
// standard output and standard error, and exits with the code in exit.txt (0
// when that file is missing). A missing stdout.txt or stderr.txt prints
// nothing. For subcommand <sub>, the first argument, <sub>.stdout.txt,
// <sub>.stderr.txt and <sub>.exit.txt are used instead when present.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func main() {
	exe, err := os.Executable()
	if err != nil {
		fail(err)
	}
	dir := filepath.Dir(exe)

	cwd, err := os.Getwd()
	if err != nil {
		fail(err)
	}
	call, err := json.Marshal(struct {
		Args []string `json:"args"`
		Env  []string `json:"env"`
		Dir  string   `json:"dir"`
	}{os.Args[1:], os.Environ(), cwd})
	if err != nil {
		fail(err)
	}
	log, err := os.OpenFile(filepath.Join(dir, "calls.log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		fail(err)
	}
	if _, err := log.Write(append(call, '\n')); err != nil {
		fail(err)
	}
	if err := log.Close(); err != nil {
		fail(err)
	}

	sub := ""
	if len(os.Args) > 1 {
		sub = filepath.Base(os.Args[1])
	}
	file := func(name string) string {
		if sub != "" {
			own := filepath.Join(dir, sub+"."+name)
			if _, err := os.Stat(own); err == nil {
				return own
			}
		}
		return filepath.Join(dir, name)
	}

	out, err := os.ReadFile(file("stdout.txt"))
	if err != nil && !os.IsNotExist(err) {
		fail(err)
	}
	if _, err := os.Stdout.Write(out); err != nil {
		fail(err)
	}
	errOut, err := os.ReadFile(file("stderr.txt"))
	if err != nil && !os.IsNotExist(err) {
		fail(err)
	}
	if _, err := os.Stderr.Write(errOut); err != nil {
		fail(err)
	}

	code := 0
	if b, err := os.ReadFile(file("exit.txt")); err == nil {
		if code, err = strconv.Atoi(strings.TrimSpace(string(b))); err != nil {
			fail(err)
		}
	}
	os.Exit(code)
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "fakeniwa: %v\n", err)
	os.Exit(70)
}
