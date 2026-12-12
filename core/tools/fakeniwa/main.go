// Command fakeniwa stands in for niwa in tests. Run as `fakeniwa --version`
// it prints "niwa 0.49.0", the lowest version the desktop app accepts, and
// exits 0 without logging, so the app's toolkit check adds no line to
// calls.log for tests that count niwa runs to see. Any other run appends one
// JSON line holding its arguments, environment and process id to calls.log
// beside its executable, waits the number of seconds in sleep.txt when that
// file is there, prints stdout.txt and stderr.txt from beside it to standard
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
	"time"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("niwa 0.49.0")
		return
	}

	exe, err := os.Executable()
	if err != nil {
		fail(err)
	}
	dir := filepath.Dir(exe)

	call, err := json.Marshal(struct {
		Args []string `json:"args"`
		Env  []string `json:"env"`
		Pid  int      `json:"pid"`
	}{os.Args[1:], os.Environ(), os.Getpid()})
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

	if b, err := os.ReadFile(filepath.Join(dir, "sleep.txt")); err == nil {
		secs, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil {
			fail(err)
		}
		time.Sleep(time.Duration(secs) * time.Second)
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
