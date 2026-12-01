// Command fakeniwa stands in for niwa in tests. Each run appends one JSON
// line holding its arguments and environment to calls.log beside its
// executable, prints stdout.txt and stderr.txt from beside it to standard
// output and standard error, and exits with the code in exit.txt (0 when
// that file is missing). A missing stdout.txt or stderr.txt prints nothing.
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

	call, err := json.Marshal(struct {
		Args []string `json:"args"`
		Env  []string `json:"env"`
	}{os.Args[1:], os.Environ()})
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

	out, err := os.ReadFile(filepath.Join(dir, "stdout.txt"))
	if err != nil && !os.IsNotExist(err) {
		fail(err)
	}
	if _, err := os.Stdout.Write(out); err != nil {
		fail(err)
	}
	errOut, err := os.ReadFile(filepath.Join(dir, "stderr.txt"))
	if err != nil && !os.IsNotExist(err) {
		fail(err)
	}
	if _, err := os.Stderr.Write(errOut); err != nil {
		fail(err)
	}

	code := 0
	if b, err := os.ReadFile(filepath.Join(dir, "exit.txt")); err == nil {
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
