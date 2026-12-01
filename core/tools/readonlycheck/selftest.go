package main

import (
	"fmt"
	"strings"
)

// plant is one planted violation: a package holding it, and the rule that
// must report it. A plant with no rule is a control that must report
// nothing.
type plant struct {
	name string
	rule string
	pkg  Package
}

func source(importPath, file, src string) Package {
	return Package{
		ImportPath: importPath,
		Module:     Module,
		GoFiles:    []string{file},
		Sources:    map[string][]byte{file: []byte(src)},
	}
}

const plantPkg = Module + "/core/internal/planted"

var sourcePlants = []plant{
	{"a write call (os.WriteFile)", RuleWriteCall, source(plantPkg, "write.go", `package planted
import "os"
func f() { _ = os.WriteFile("x", nil, 0o600) }
`)},
	{"a create call (os.Create)", RuleWriteCall, source(plantPkg, "create.go", `package planted
import "os"
func f() { _, _ = os.Create("x") }
`)},
	{"a write call through a renamed import", RuleWriteCall, source(plantPkg, "alias.go", `package planted
import files "os"
func f() { _ = files.Remove("x") }
`)},
	{"a permission change (os.Chmod)", RuleWriteCall, source(plantPkg, "chmod.go", `package planted
import "os"
func f() { _ = os.Chmod("x", 0o777) }
`)},
	{"a symlink (os.Symlink)", RuleWriteCall, source(plantPkg, "symlink.go", `package planted
import "os"
func f() { _ = os.Symlink("a", "b") }
`)},
	{"a truncate (os.Truncate)", RuleWriteCall, source(plantPkg, "truncate.go", `package planted
import "os"
func f() { _ = os.Truncate("x", 0) }
`)},
	{"an environment change (os.Setenv)", RuleWriteCall, source(plantPkg, "setenv.go", `package planted
import "os"
func f() { _ = os.Setenv("A", "b") }
`)},
	{"a process start (os.StartProcess)", RuleWriteCall, source(plantPkg, "start.go", `package planted
import "os"
func f() { _, _ = os.StartProcess("/bin/sh", nil, nil) }
`)},
	{"an exec (syscall.Exec) in the runner", RuleWriteCall, source(runnerPkg, "exec.go", `package niwarun
import "syscall"
func f() { _ = syscall.Exec("/bin/sh", nil, nil) }
`)},
	{"os.OpenFile with write flags", RuleOpenFlags, source(readerPkg, "open.go", `package fsread
import "os"
func f() { _, _ = os.OpenFile("x", os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600) }
`)},
	{"os.OpenFile with flags from a variable", RuleOpenFlags, source(readerPkg, "openvar.go", `package fsread
import "os"
func f(flags int) { _, _ = os.OpenFile("x", flags, 0) }
`)},
	{"a non-literal program name in the runner", RuleProgramName, source(runnerPkg, "prog.go", `package niwarun
import "os/exec"
func f(prog string) { _ = exec.Command(prog) }
`)},
	{"a program other than niwa in the runner", RuleProgramName, source(runnerPkg, "sh.go", `package niwarun
import ("context"; "os/exec")
func f(ctx context.Context) { _ = exec.CommandContext(ctx, "sh", "-c", "true") }
`)},
	{"an os/exec import outside the runner", RuleExecImport, source(plantPkg, "importexec.go", `package planted
import "os/exec"
func f() { _ = exec.Command("niwa") }
`)},
	{"a syscall import outside the runner and reader", RuleSyscallImport, source(plantPkg, "importsyscall.go", `package planted
import "syscall"
func f() int { return syscall.Getpid() }
`)},
	{"an unsafe import", RuleUnsafeImport, source(plantPkg, "unsafe.go", `package planted
import "unsafe"
func f() uintptr { return unsafe.Sizeof(0) }
`)},
	{"a //nolint comment", RuleNolint, source(plantPkg, "nolint.go", `package planted
import "fmt"
func f() { fmt.Println("x") //nolint:forbidigo
}
`)},
	{`an import "C"`, RuleCgo, source(plantPkg, "cgo.go", `package planted
import "C"
func f() {}
`)},
	{"a //go:linkname", RuleLinkname, source(plantPkg, "linkname.go", `package planted
import _ "unsafe"
//go:linkname now runtime.nanotime
func now() int64
`)},
	{"an outbound connection (net.Dial)", RuleNetworkClient, source(plantPkg, "dial.go", `package planted
import "net"
func f() { _, _ = net.Dial("tcp", "example.com:80") }
`)},
	{"a dialer (net.Dialer)", RuleNetworkClient, source(plantPkg, "dialer.go", `package planted
import "net"
var d net.Dialer
`)},
	{"an HTTP request (http.Get)", RuleNetworkClient, source(plantPkg, "get.go", `package planted
import "net/http"
func f() { _, _ = http.Get("http://example.com") }
`)},
	{"an HTTP client (http.Client)", RuleNetworkClient, source(plantPkg, "client.go", `package planted
import "net/http"
var c = &http.Client{}
`)},
	{"the default HTTP client (http.DefaultClient)", RuleNetworkClient, source(plantPkg, "defaultclient.go", `package planted
import "net/http"
func f(r *http.Request) { _, _ = http.DefaultClient.Do(r) }
`)},
	{"a cgo file", RuleCgo, Package{ImportPath: plantPkg, Module: Module, CgoFiles: []string{"x.go"}, Sources: map[string][]byte{}}},
	{"an assembly file", RuleAssembly, Package{ImportPath: plantPkg, Module: Module, SFiles: []string{"x.s"}, Sources: map[string][]byte{}}},

	{"the runner's real niwa call (control)", "", source(runnerPkg, "ok.go", `package niwarun
import ("context"; "os/exec"; "syscall")
func f(ctx context.Context) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "niwa", "sessions", "--json")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}
`)},
	{"the reader's read-only open (control)", "", source(readerPkg, "ok.go", `package fsread
import ("os"; "syscall")
func f(p string) (*os.File, error) {
	return os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}
`)},
}

var depPlants = []struct {
	name   string
	rule   string
	golist string
}{
	{"a module outside the allowlist", RuleModule,
		`{"ImportPath":"example.com/evil/pkg","Dir":"/x","Module":{"Path":"example.com/evil"},"GoFiles":["a.go"]}`},
	{"golang.org/x/sys, which isn't on the allowlist either", RuleModule,
		`{"ImportPath":"golang.org/x/sys/unix","Dir":"/x","Module":{"Path":"golang.org/x/sys"},"GoFiles":["a.go"]}`},
	{"a core/tools package in the binary", RuleToolsInBinary,
		`{"ImportPath":"` + Module + `/core/tools/fixture","Dir":"/x","Module":{"Path":"` + Module + `"},"GoFiles":["a.go"]}`},
	{"the standard library (control)", "",
		`{"ImportPath":"net/http","Dir":"/x","Standard":true,"GoFiles":["a.go"]}`},
	{"vendored standard library code (control)", "",
		`{"ImportPath":"vendor/golang.org/x/net/http2/hpack","Dir":"/x","Standard":true,"GoFiles":["a.go"]}`},
	{"this module's own package (control)", "",
		`{"ImportPath":"` + Module + `/core/internal/api","Dir":"/x","Module":{"Path":"` + Module + `"},"GoFiles":["a.go"]}`},
}

func selfTestSources() ([]string, bool) {
	var lines []string
	failed := false
	for _, p := range sourcePlants {
		got := CheckSources([]Package{p.pkg})
		l, ok := judge(p.name, p.rule, got)
		lines = append(lines, l...)
		failed = failed || !ok
	}
	return lines, failed
}

func selfTestAllowlist() ([]string, bool) {
	var lines []string
	failed := false
	for _, p := range depPlants {
		pkgs, err := parseGoList(strings.NewReader(p.golist))
		if err != nil {
			lines = append(lines, fmt.Sprintf("FAIL: %s: the planted go list output didn't parse: %v", p.name, err))
			failed = true
			continue
		}
		l, ok := judge(p.name, p.rule, CheckDeps(pkgs))
		lines = append(lines, l...)
		failed = failed || !ok
	}
	return lines, failed
}

// judge compares what a check reported for one plant with what it should
// have reported.
func judge(name, rule string, got []Violation) ([]string, bool) {
	if rule == "" {
		if len(got) == 0 {
			return []string{"ok: " + name + " reported nothing"}, true
		}
		var lines []string
		for _, v := range got {
			lines = append(lines, fmt.Sprintf("FAIL: %s was reported: %s", name, v))
		}
		return lines, false
	}
	for _, v := range got {
		if v.Rule == rule {
			return []string{fmt.Sprintf("caught: %s (%s at %s)", name, rule, v.Pos)}, true
		}
	}
	return []string{fmt.Sprintf("FAIL: %s wasn't reported as %s (got %v)", name, rule, got)}, false
}
