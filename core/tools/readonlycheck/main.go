// Command readonlycheck is two layers of bunki-core's read-only guard.
//
// The source check parses every Go file of this module that the bunki-core
// binary is built from, as `go list -deps` reports them, and fails on a call
// that writes, removes, renames, links or changes permissions, on an
// os.OpenFile whose flags aren't read-only constants, on an os.Root handle
// outside the data-directory package, on an exec call outside the three
// runners or with a program other than the runner's own literal ("niwa" in
// core/internal/niwarun, "koto" in core/internal/kotorun, "claude" in
// core/internal/child), on arguments that
// aren't built from string literals, package constants and validated values'
// Arg() (or the spread of RepoLines.Args()), on arguments whose leading words
// aren't one of the runner's shapes (for niwa: --version, sessions --json, workspace
// list --json, dispatch, retask --json, workspace make --json, workspace retry --json
// and lineage list --json; for koto only twelve exact shapes: session list
// --steps --execution-dir and session list --execution-dir, each followed
// by exactly one unchanged Dir parameter's Arg(), which must also be the
// run's working folder, and, each run from the pinned constant RootDir,
// "/", decisions open --person owner --at, followed by exactly one
// unchanged Anchor parameter's Arg() and then --format v1, decisions content
// read --, followed by exactly one unchanged NeedID parameter's Arg(), wait show
// --harness-session and session mode get, each followed by exactly one
// unchanged HarnessID parameter's Arg() (the wait read then --format v1),
// wait show followed by exactly one unchanged SessionName parameter's
// Arg() and then --format v1, session mode lease, followed by one
// unchanged niwarun.SessionID parameter's Arg(), --holder and one unchanged
// Holder parameter's Arg(), then either --for 120 or --release, and session
// mode launch, followed by one unchanged niwarun.SessionID parameter's
// Arg(), --mode auto --by person --at, one unchanged LaunchTime parameter's
// Arg() and --label dispatch, decisions history --, followed by exactly one
// unchanged NeedID parameter's Arg(), and, run from an unchanged Dir
// parameter's Arg(), a person's answer to a question: decisions answer
// --program bunki --by person:owner, followed by one unchanged Option
// parameter's Arg(), --, and the Arg() of one unchanged SessionName and one
// unchanged Decision parameter; for claude one shape, the stream protocol's
// flags and then the Args() of one unchanged Args parameter), on a literal
// of a runner's validated type (kotorun's Anchor, Dir, NeedID, HarnessID,
// SessionName, Holder, LaunchTime, Option and Decision, kotostore's Settings, niwarun's SessionID and Folder,
// child's Args and Program) holding a value outside the type's own
// constructor, on a reference to kotorun.NewSessionName, NewNeedID or NewOption outside
// core/internal/needs, on an
// exec.Cmd's Path set from anything but the runner's own
// lookup of its program, on an *exec.Cmd a runner names or keeps in a package
// variable, which another package could change, on an outbound network client, on os/exec, syscall, unsafe,
// plugin or cgo imports where they aren't allowed, on assembly, and on
// //nolint and //go:linkname comments, and on a string literal naming a
// test-only environment variable (BUNKI_TEST_...), which only a test build
// may read, and on a string literal naming a koto session variable
// (KOTO_SESSION_...) other than KOTO_SESSION_BACKEND=local in
// core/internal/kotorun, so koto reads only its local session store and no
// cloud setting of the core's own reaches it. That has one exception, for the
// answer to a question: core/internal/kotostore's settings.go may name the
// seven variables that say where a session's record is kept, which it reads from
// the settings file of the session that asked and never from bunki-core's own
// environment. Only core/internal/api's Server.answerSettings may have them read, and
// kotostore.Settings' StoreEnv, the one way to take the values out, may stand
// only as the store: of the answer's invocation, which only kotorun's
// Runner.AnswerNeed may build, as an argument of the run itself. No other koto run may be given one, and only the
// method that starts koto may read it. In kotostore itself only StoreEnv may read
// the values from their type, which has that one field, and the package may import
// only core/internal/fsread from this module. It is that one file, held to its
// digest in pinned.go, since no rule here follows the values inside it.
// The data-directory package
// (core/internal/appdata) is the one broad exception: it may create its
// directory and set its mode, and import syscall for its lock. The
// workspace-trust package (core/internal/wstrust) is the one narrow one: it
// may open an os.Root with os.OpenRoot, to append to the config of a
// workspace bunki made when the person asked, and nothing else; and what it
// appends is held to its block: one WriteString of a call of block, which
// makes no call, with the plugin key a validated value's Arg(), and no
// writer from io or fmt. unsafe has one exception: child's proc_darwin.go
// may use it in the arguments of one sysctl call that can only read, since
// macOS gives a process's arguments no other way. Only
// core/internal/hostlib may import niwa's Go module, and nothing may import
// another. And child's option that replaces the program it starts may be set
// only in a test file, which this check doesn't read. An answer to a permission
// request or a question may say that a person gave it (child.Answer's ByPerson)
// only in permreq's Hosted.ApplyAnswer and Hosted.AnswerQuestion, by name or in a
// literal without field names, and only the answer endpoint's handler may call
// either. Only the handler of a person's press on a question's option,
// core/internal/api's Server.pressAnswer, may call kotorun's AnswerNeed.
//
// child is held one way more, since rules on syntax can be got around by code
// written to: pinned.go holds the SHA-256 of its command.go, which alone may
// import os/exec and name runCommand, and of its proc_darwin.go. And no package
// may import reflect, or text/template and html/template, which call a method by
// a name in a string.
//
// The dependency allowlist fails when the binary is built from any package
// outside the standard library, this module and the modules listed in
// modules.txt, from a standard package that starts programs through os/exec, as
// net/http/cgi and go/build do, or from a package under core/tools.
//
// Both checks also read every package under core/internal the binary doesn't
// hold yet, so one is held to the rules before anything uses it.
// core/internal/lintfixture, which breaks them on purpose, is left out.
//
// Both read the files built for the system they run on. CI runs them on Linux
// amd64 and macOS arm64, so a file built only for Linux arm64 or macOS amd64,
// which bunki has none of, would be read by nobody here.
//
// Where this guard's job ends: it stops a change that starts a program in any
// ordinary way, and in the indirect ways listed here and in indirect.go and
// pinned.go. It can't stop code written to hide what it does, in child or
// anywhere else, and doesn't claim to; code review covers that. A new way past
// it that ordinary code could plausibly contain is a fault in the guard, and
// gets a rule and a plant.
//
// -self-test and -self-test-deps plant a violation of each rule in memory
// and pass only when every one is reported.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	selfTest := flag.Bool("self-test", false, "plant a violation of each source rule and check every one is reported")
	selfTestDeps := flag.Bool("self-test-deps", false, "plant allowlist violations and check every one is reported")
	tags := flag.String("tags", "embedui", "build tags the binary is built with")
	target := flag.String("pkg", "./core/cmd/bunki-core", "the binary's main package")
	flag.Parse()

	switch {
	case *selfTest:
		os.Exit(report(selfTestSources()))
	case *selfTestDeps:
		os.Exit(report(selfTestAllowlist()))
	}

	pkgs, err := goList(*target, *tags)
	if err != nil {
		fmt.Fprintf(os.Stderr, "readonlycheck: %v\n", err)
		os.Exit(1)
	}
	binary := len(pkgs)
	more, err := goList(internalPkgs, *tags)
	if err != nil {
		fmt.Fprintf(os.Stderr, "readonlycheck: %v\n", err)
		os.Exit(1)
	}
	have := map[string]bool{fixturePkg: true}
	for _, p := range pkgs {
		have[p.ImportPath] = true
	}
	for _, p := range more {
		if !have[p.ImportPath] {
			pkgs = append(pkgs, p)
		}
	}
	violations := append(CheckDeps(pkgs, allowedModules(modulesTxt)), CheckSources(pkgs)...)
	for _, v := range violations {
		fmt.Println(v)
	}
	if len(violations) > 0 {
		fmt.Printf("readonlycheck: %d violations\n", len(violations))
		os.Exit(1)
	}
	files, own := 0, 0
	for _, p := range pkgs {
		if p.Module == Module {
			own++
			files += len(p.Sources)
		}
	}
	fmt.Printf("readonlycheck: %d packages in the binary and %d more under core/internal and what they import, all on the allowlist; %d files in %d packages of this module, no violation\n",
		binary, len(pkgs)-binary, files, own)
}

// internalPkgs are the packages checked whether or not the binary holds
// them, but for fixturePkg, which breaks every rule on purpose.
const (
	internalPkgs = "./core/internal/..."
	fixturePkg   = Module + "/core/internal/lintfixture"
)

// report prints a self-test's results and returns the exit code.
func report(lines []string, failed bool) int {
	for _, l := range lines {
		fmt.Println(l)
	}
	if failed {
		fmt.Println("readonlycheck: self-test FAILED")
		return 1
	}
	fmt.Println("readonlycheck: self-test passed, every planted violation was caught")
	return 0
}

// goListPackage is the part of `go list -json` output the checks read.
type goListPackage struct {
	ImportPath string
	Dir        string
	Standard   bool
	Module     *struct{ Path string }
	Imports    []string
	GoFiles    []string
	CgoFiles   []string
	SFiles     []string
	Error      *struct{ Err string }
}

// goList runs `go list -deps -json` for the binary's main package and reads
// the source of every file this module contributes.
func goList(target, tags string) ([]Package, error) {
	cmd := exec.Command("go", "list", "-deps", "-json", "-tags", tags, target)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %v\n%s", err, stderr.String())
	}
	pkgs, err := parseGoList(bytes.NewReader(out))
	if err != nil {
		return nil, err
	}
	for i := range pkgs {
		p := &pkgs[i]
		if p.Module != Module {
			continue
		}
		for _, name := range append(append([]string{}, p.GoFiles...), p.CgoFiles...) {
			src, err := os.ReadFile(filepath.Join(p.Dir, name))
			if err != nil {
				return nil, err
			}
			p.Sources[name] = src
		}
	}
	return pkgs, nil
}

// parseGoList decodes the stream of JSON objects `go list -json` prints.
// Sources is left empty for goList to fill.
func parseGoList(r io.Reader) ([]Package, error) {
	dec := json.NewDecoder(r)
	var pkgs []Package
	for {
		var g goListPackage
		err := dec.Decode(&g)
		if errors.Is(err, io.EOF) {
			return pkgs, nil
		}
		if err != nil {
			return nil, err
		}
		if g.Error != nil {
			return nil, fmt.Errorf("go list: %s: %s", g.ImportPath, g.Error.Err)
		}
		p := Package{
			ImportPath: g.ImportPath,
			Dir:        g.Dir,
			Standard:   g.Standard,
			Imports:    g.Imports,
			GoFiles:    g.GoFiles,
			CgoFiles:   g.CgoFiles,
			SFiles:     g.SFiles,
			Sources:    map[string][]byte{},
		}
		if g.Module != nil {
			p.Module = g.Module.Path
		}
		pkgs = append(pkgs, p)
	}
}
