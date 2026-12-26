package main

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

// setsArgs reports whether e, the left side of an assignment, is a command's
// arguments or one of them.
func setsArgs(e ast.Expr) bool {
	if at, ok := e.(*ast.IndexExpr); ok {
		e = at.X
	}
	of, ok := e.(*ast.SelectorExpr)
	return ok && of.Sel.Name == "args"
}

// TestCommands goes through every niwa command this program can run or ask its
// bunki-core to run. A new one, or a new option on one of these, fails here
// first: it needs the maintainer's go-ahead before it's added below.
func TestCommands(t *testing.T) {
	const id, text = sessionID, "PING1"
	known := map[string]struct {
		built    []command
		recorded []string
	}{
		"niwaVersionCommand": {[]command{niwaVersionCommand()}, []string{"niwa --version"}},
		"checkCommand": {[]command{checkCommand(caller, "/a/folder")},
			[]string{"niwa authority check --json --session <session id> -C <folder>"}},
		"workspacesCommand": {[]command{workspacesCommand()}, []string{"niwa workspace list --json"}},
		"sessionsCommand":   {[]command{sessionsCommand()}, []string{"niwa sessions --json"}},
		"coreCommands": {coreCommands(),
			[]string{"niwa sessions --json bunki-version-probe", "niwa sessions --json", "niwa workspace list --json", "niwa lineage list --json"}},
		"dispatchCommand": {[]command{dispatchCommand("a-name", "a prompt")},
			[]string{"niwa dispatch --detach --json --interactive --keep-alive=false --permission-mode default --environment - --model opus --name <session name> -- <first prompt>"}},
		"retaskCommand":    {[]command{retaskCommand(id, text)}, []string{"niwa retask --json -- <session id> PING1"}},
		"interruptCommand": {[]command{interruptCommand(id, text)}, []string{"niwa retask --json --interrupt -- <session id> PING1"}},
		"stopCommand":      {[]command{stopCommand(id)}, []string{"niwa stop --json -- <session id>"}},
		"cleanupCommand":   {[]command{cleanupCommand(id)}, []string{"niwa cleanup --json -- <session id>"}},
	}
	for name, k := range known {
		var got []string
		for _, c := range k.built {
			got = append(got, c.recorded())
			for _, arg := range c.args {
				for _, word := range []string{"force", "discard", "kill", "reap", "destroy"} {
					if strings.Contains(strings.ToLower(arg), word) {
						t.Errorf("%s has %q in it", name, arg)
					}
				}
			}
			if printed := c.String(); strings.Contains(printed, caller) {
				t.Errorf("%s prints the calling session's id", name)
			}
		}
		if !slices.Equal(got, k.recorded) {
			t.Errorf("%s gives\n%q\nwant\n%q", name, got, k.recorded)
		}
	}

	// Only commands.go builds one, and only in the functions above.
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	// These start a program: this run's bunki-core, go, git, niwa and koto.
	// The two that read a niwa command's arguments give them on unchanged.
	starts := map[string]int{}
	knownStarts := map[string]int{"startCore": 1, "build": 1, "checkCheckout": 1, "call": 1, "readVersions": 1}
	readsArgs := []string{"call", "act"}
	starters := []string{"exec.Command", "exec.CommandContext", "os.StartProcess", "syscall.Exec", "syscall.ForkExec", "syscall.StartProcess"}
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".go") || strings.HasSuffix(file.Name(), "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range parsed.Decls {
			name := ""
			if fn, ok := decl.(*ast.FuncDecl); ok {
				name = fn.Name.Name
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				if set, ok := n.(*ast.AssignStmt); ok && file.Name() != "commands.go" && slices.ContainsFunc(set.Lhs, setsArgs) {
					t.Errorf("%s changes a command's arguments in %q", file.Name(), name)
				}
				if of, ok := n.(*ast.SelectorExpr); ok {
					if of.Sel.Name == "args" && file.Name() != "commands.go" && !slices.Contains(readsArgs, name) {
						t.Errorf("%s uses a command's arguments in %q, which this test doesn't know", file.Name(), name)
					}
					if pkg, ok := of.X.(*ast.Ident); ok && slices.Contains(starters, pkg.Name+"."+of.Sel.Name) {
						starts[name]++
					}
				}
				made, ok := n.(*ast.CompositeLit)
				if !ok {
					return true
				}
				if of, ok := made.Type.(*ast.SelectorExpr); ok && of.Sel.Name == "Cmd" {
					starts[name]++
				}
				kind := made.Type
				if list, ok := kind.(*ast.ArrayType); ok {
					kind = list.Elt
				}
				if of, ok := kind.(*ast.Ident); ok && of.Name == "command" {
					found[name] = true
					if _, ok := known[name]; !ok || file.Name() != "commands.go" {
						t.Errorf("%s builds a niwa command in %q, which this test doesn't know", file.Name(), name)
					}
				}
				return true
			})
		}
	}
	if len(found) != len(known) {
		t.Errorf("commands are built in %v, want each of the %d functions this test knows", found, len(known))
	}

	if !maps.Equal(starts, knownStarts) {
		t.Errorf("programs are started in %v, want %v", starts, knownStarts)
	}

	// bunki's own code runs one of them, so what's printed for it is held to
	// what it runs.
	b := newBench(t)
	if err := b.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if runs := b.verbs("workspace"); len(runs) != 1 || !slices.Equal(runs[0].Args, workspacesCommand().args) {
		t.Errorf("niwa was run with %v, want %q once", runs, workspacesCommand().args)
	}
}

// TestCommandAsPrinted holds the line printed before a command runs: whole, in
// a form a shell takes, and shortened only where it says so.
func TestCommandAsPrinted(t *testing.T) {
	for _, c := range []struct {
		command command
		want    string
	}{
		{retaskCommand(sessionID, "RUN 1"), "niwa retask --json -- " + sessionID + " 'RUN 1'"},
		{retaskCommand(sessionID, "it's"), "niwa retask --json -- " + sessionID + ` 'it'\''s'`},
		{checkCommand(caller, "/a/folder"), "niwa authority check --json --session <the calling session's id, not printed> -C /a/folder"},
		{dispatchCommand("a-name", "a prompt"), "niwa dispatch --detach --json --interactive --keep-alive=false --permission-mode default " +
			"--environment - --model opus --name a-name -- <the first prompt, 8 characters, shortened here>"},
	} {
		if got := c.command.String(); got != c.want {
			t.Errorf("it prints\n%s\nwant\n%s", got, c.want)
		}
	}
}
