// Command fakeniwa stands in for niwa in tests. Each run appends one JSON
// line holding its arguments, environment and working directory to calls.log
// beside its executable, prints stdout.txt and stderr.txt from beside it to
// standard output and standard error, and exits with the code in exit.txt (0
// when that file is missing). A missing stdout.txt or stderr.txt prints
// nothing. For subcommand <sub>, the first argument, <sub>.stdout.txt,
// <sub>.stderr.txt and <sub>.exit.txt are used instead when present, and
// when the last argument is a plain lowercase word <last>,
// <sub>.<last>.stdout.txt and the others come before those. Given
// `--environment -`, it reads its standard input and logs it as stdin.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// wordRe is the shape of a last argument that picks its own files.
var wordRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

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
	stdin := ""
	if i := slices.Index(os.Args, "--environment"); i > 0 && i+1 < len(os.Args) && os.Args[i+1] == "-" {
		in, err := io.ReadAll(os.Stdin)
		if err != nil {
			fail(err)
		}
		stdin = string(in)
	}
	call, err := json.Marshal(struct {
		Args  []string `json:"args"`
		Env   []string `json:"env"`
		Dir   string   `json:"dir"`
		Stdin string   `json:"stdin,omitempty"`
	}{os.Args[1:], os.Environ(), cwd, stdin})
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
	last := ""
	if len(os.Args) > 2 && wordRe.MatchString(os.Args[len(os.Args)-1]) {
		last = os.Args[len(os.Args)-1]
	}
	file := func(name string) string {
		if sub != "" && last != "" {
			own := filepath.Join(dir, sub+"."+last+"."+name)
			if _, err := os.Stat(own); err == nil {
				return own
			}
		}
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
