// Command lintfixture shows the read-only lint rules failing on purpose. It
// runs golangci-lint over core/internal/lintfixture, which is built only with
// the lintfixture tag, and passes only when the run fails and forbidigo or
// depguard reports every line of the fixture marked "// want".
//
// Usage: go run ./core/tools/lintfixture <golangci-lint command...>
//
// The arguments are the command that runs golangci-lint, for example
// "golangci-lint"; lintfixture adds the run arguments.
package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	fixtureDir  = "core/internal/lintfixture"
	fixtureFile = "fixture.go"
)

var issue = regexp.MustCompile(`^(.*\.go):(\d+):(?:\d+:)? (.*) \((forbidigo|depguard)\)\s*$`)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: lintfixture <golangci-lint command...>")
		os.Exit(2)
	}
	args := append(append([]string{}, os.Args[2:]...),
		"run", "--build-tags", "lintfixture", "./"+fixtureDir+"/")
	cmd := exec.Command(os.Args[1], args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		fmt.Print(out.String())
		fail("golangci-lint passed on the fixture; the read-only rules didn't fire")
	case !errors.As(err, &exitErr):
		fail("couldn't run golangci-lint: " + err.Error())
	}

	reported := map[int][]string{}
	for _, line := range strings.Split(out.String(), "\n") {
		m := issue.FindStringSubmatch(line)
		if m == nil || filepath.Base(m[1]) != fixtureFile {
			continue
		}
		n, _ := strconv.Atoi(m[2])
		reported[n] = append(reported[n], m[4]+": "+m[3])
	}

	src, err := os.ReadFile(filepath.Join(fixtureDir, fixtureFile))
	if err != nil {
		fail(err.Error())
	}
	var missed, wants int
	s := bufio.NewScanner(bytes.NewReader(src))
	for n := 1; s.Scan(); n++ {
		code, marker, ok := strings.Cut(s.Text(), "// want")
		if !ok || strings.TrimSpace(marker) != "" {
			continue
		}
		wants++
		code = strings.TrimSpace(code)
		if msgs := reported[n]; len(msgs) > 0 {
			fmt.Printf("caught: line %d: %s\n    %s\n", n, code, msgs[0])
		} else {
			fmt.Printf("MISSED: line %d: %s\n", n, code)
			missed++
		}
	}
	if wants == 0 {
		fail("the fixture has no lines marked want")
	}
	if missed > 0 {
		fmt.Println("golangci-lint output:")
		fmt.Print(out.String())
		fail(fmt.Sprintf("%d of %d planted violations weren't reported", missed, wants))
	}
	fmt.Printf("lintfixture: all %d planted violations were reported\n", wants)
}

func fail(msg string) {
	fmt.Fprintf(os.Stderr, "lintfixture: %s\n", msg)
	os.Exit(1)
}
