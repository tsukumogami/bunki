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
	{"an exec (syscall.Exec) in the runner", RuleWriteCall, source(niwaPkg, "exec.go", `package niwarun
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
	{"a non-literal program name in the runner", RuleProgramName, source(niwaPkg, "prog.go", `package niwarun
import "os/exec"
func f(prog string) { _ = exec.Command(prog) }
`)},
	{"a program other than niwa in the runner", RuleProgramName, source(niwaPkg, "sh.go", `package niwarun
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
	{"a niwa argument from a variable", RuleRunnerArgs, source(niwaPkg, "argvar.go", `package niwarun
import ("context"; "os/exec")
func f(ctx context.Context, sub string) { _ = exec.CommandContext(ctx, "niwa", sub, "--json") }
`)},
	{"niwa arguments spread from a slice built anywhere", RuleRunnerArgs, source(niwaPkg, "argspread.go", `package niwarun
import ("context"; "os/exec")
func f(ctx context.Context, args []string) { _ = exec.CommandContext(ctx, "niwa", args...) }
`)},
	{"an invocation's args from a string", RuleRunnerArgs, source(niwaPkg, "argstring.go", `package niwarun
type invocation struct{ args []string }
func f(text string) invocation { return invocation{args: []string{"retask", "--json", "--", text}} }
`)},
	{"an invocation's args not a literal", RuleRunnerArgs, source(niwaPkg, "argslice.go", `package niwarun
type invocation struct{ args []string }
func f(a []string) invocation { return invocation{args: a} }
`)},
	{"an invocation's args grown after the literal", RuleRunnerArgs, source(niwaPkg, "argappend.go", `package niwarun
type invocation struct{ args []string }
func f(inv invocation, s string) { inv.args = append(inv.args, s) }
`)},
	{"an exec.Cmd's Args set directly", RuleRunnerArgs, source(niwaPkg, "cmdargs.go", `package niwarun
import ("context"; "os/exec")
func f(ctx context.Context, s string) { cmd := exec.CommandContext(ctx, "niwa"); cmd.Args = []string{"niwa", s} }
`)},
	{"a niwarun function that builds `workspace destroy` from constants", RuleRunnerShape, source(niwaPkg, "destroy.go", `package niwarun
const (subWorkspace = "workspace"; subDestroy = "destroy"; flagJSON = "--json")
type invocation struct{ args []string }
func f() invocation { return invocation{args: []string{subWorkspace, subDestroy, flagJSON}} }
`)},
	{"a niwarun function that builds `workspace retry` without --json from constants", RuleRunnerShape, source(niwaPkg, "retryplain.go", `package niwarun
const (subWorkspace = "workspace"; subRetry = "retry")
type invocation struct{ args []string }
type Value struct{ s string }
func (v Value) Arg() string { return v.s }
func f(inst, repo Value) invocation { return invocation{args: []string{subWorkspace, subRetry, inst.Arg(), repo.Arg()}} }
`)},
	{"a literal niwa call outside the allowed shapes", RuleRunnerShape, source(niwaPkg, "literalshape.go", `package niwarun
import ("context"; "os/exec")
func f(ctx context.Context) { _ = exec.CommandContext(ctx, "niwa", "workspace", "destroy", "--json") }
`)},
	{"an allowed command spread with a plain slice", RuleRunnerArgs, source(niwaPkg, "appendplain.go", `package niwarun
const (subWorkspace = "workspace"; subMake = "make"; flagJSON = "--json")
type invocation struct{ args []string }
func f(plain []string) invocation { return invocation{args: append([]string{subWorkspace, subMake, flagJSON}, plain...)} }
`)},
	{"an allowed command appended a variable", RuleRunnerArgs, source(niwaPkg, "appendvar.go", `package niwarun
const (subWorkspace = "workspace"; subMake = "make"; flagJSON = "--json")
type invocation struct{ args []string }
func f(s string) invocation { return invocation{args: append([]string{subWorkspace, subMake, flagJSON}, s)} }
`)},
	{"an allowed shape's words led by a validated value", RuleRunnerShape, source(niwaPkg, "ledbyvalue.go", `package niwarun
const (subMake = "make"; flagJSON = "--json")
type invocation struct{ args []string }
type Sub struct{ s string }
func (v Sub) Arg() string { return v.s }
func f(v Sub) invocation { return invocation{args: []string{v.Arg(), subMake, flagJSON}} }
`)},
	{"a writable root outside the data directory", RuleRootHandle, source(plantPkg, "root.go", `package planted
import "os"
func f() { _, _ = os.OpenRoot("/tmp") }
`)},
	{"a directory made outside the data directory", RuleWriteCall, source(plantPkg, "mkdir.go", `package planted
import "os"
func f() { _ = os.Mkdir("/tmp/x", 0o700) }
`)},
	{"a file removed in the data directory", RuleWriteCall, source(appdataPkg, "remove.go", `package appdata
import "os"
func f() { _ = os.Remove("/tmp/x") }
`)},
	{"a cgo file", RuleCgo, Package{ImportPath: plantPkg, Module: Module, CgoFiles: []string{"x.go"}, Sources: map[string][]byte{}}},
	{"an assembly file", RuleAssembly, Package{ImportPath: plantPkg, Module: Module, SFiles: []string{"x.s"}, Sources: map[string][]byte{}}},

	{"koto started from niwarun", RuleProgramName, source(niwaPkg, "koto.go", `package niwarun
import ("context"; "os/exec")
func f(ctx context.Context) { _ = exec.CommandContext(ctx, "koto", "session", "list", "--execution-dir", "/w") }
`)},
	{"niwa started from kotorun", RuleProgramName, source(kotoPkg, "niwa.go", `package kotorun
import ("context"; "os/exec")
func f(ctx context.Context) { _ = exec.CommandContext(ctx, "niwa", "sessions", "--json") }
`)},
	{"a kotorun function that builds `koto session delete` from constants", RuleRunnerShape, source(kotoPkg, "delete.go", `package kotorun
const (subSession = "session"; subDelete = "delete")
type invocation struct{ args []string; dir string }
type Dir struct{ s string }
func (d Dir) Arg() string { return d.s }
func f(d Dir) invocation { return invocation{args: []string{subSession, subDelete, d.Arg()}, dir: d.Arg()} }
`)},
	{"a kotorun function that builds `koto next` from constants", RuleRunnerShape, source(kotoPkg, "next.go", `package kotorun
const subNext = "next"
type invocation struct{ args []string; dir string }
type Dir struct{ s string }
func (d Dir) Arg() string { return d.s }
func f(d Dir) invocation { return invocation{args: []string{subNext, d.Arg()}, dir: d.Arg()} }
`)},
	{"an extra argument after the folder", RuleRunnerShape, source(kotoPkg, "extra.go", `package kotorun
const (subSession = "session"; subList = "list"; flagExecutionDir = "--execution-dir"; flagSteps = "--steps")
type invocation struct{ args []string; dir string }
type Dir struct{ s string }
func (d Dir) Arg() string { return d.s }
func f(d Dir) invocation { return invocation{args: []string{subSession, subList, flagExecutionDir, d.Arg(), flagSteps}, dir: d.Arg()} }
`)},
	{"--execution-dir given a plain string", RuleRunnerShape, source(kotoPkg, "plaindir.go", `package kotorun
const (subSession = "session"; subList = "list"; flagExecutionDir = "--execution-dir")
type invocation struct{ args []string; dir string }
func f() invocation { return invocation{args: []string{subSession, subList, flagExecutionDir, "/w"}, dir: "/w"} }
`)},
	{"a literal koto call with a plain folder", RuleRunnerShape, source(kotoPkg, "literalkoto.go", `package kotorun
import ("context"; "os/exec")
func f(ctx context.Context) { _ = exec.CommandContext(ctx, "koto", "session", "list", "--execution-dir", "/w") }
`)},
	{"koto's args grown with an append", RuleRunnerArgs, source(kotoPkg, "kotoappend.go", `package kotorun
const (subSession = "session"; subList = "list"; flagExecutionDir = "--execution-dir")
type invocation struct{ args []string; dir string }
type Dir struct{ s string }
func (d Dir) Arg() string { return d.s }
func f(d Dir) invocation { return invocation{args: append([]string{subSession, subList, flagExecutionDir}, d.Arg()), dir: d.Arg()} }
`)},
	{"a working folder taken from a different value than the argument", RuleRunDir, source(kotoPkg, "otherdir.go", `package kotorun
const (subSession = "session"; subList = "list"; flagExecutionDir = "--execution-dir")
type invocation struct{ args []string; dir string }
type Dir struct{ s string }
func (d Dir) Arg() string { return d.s }
func f(d, other Dir) invocation { return invocation{args: []string{subSession, subList, flagExecutionDir, d.Arg()}, dir: other.Arg()} }
`)},
	{"an invocation without a working folder", RuleRunDir, source(kotoPkg, "nodir.go", `package kotorun
const (subSession = "session"; subList = "list"; flagExecutionDir = "--execution-dir")
type invocation struct{ args []string; dir string }
type Dir struct{ s string }
func (d Dir) Arg() string { return d.s }
func f(d Dir) invocation { return invocation{args: []string{subSession, subList, flagExecutionDir, d.Arg()}} }
`)},
	{"an exec.Cmd's Dir set from anything but the invocation", RuleRunDir, source(kotoPkg, "cmddir.go", `package kotorun
import ("context"; "os/exec")
type invocation struct{ args []string; dir string }
func f(ctx context.Context, inv invocation, elsewhere string) { cmd := exec.CommandContext(ctx, "koto", inv.args...); cmd.Dir = elsewhere }
`)},
	{"koto's cmd.Path set from a variable", RuleCmdPath, source(kotoPkg, "pathvar.go", `package kotorun
import ("context"; "os/exec")
type invocation struct{ args []string; dir string }
func f(ctx context.Context, inv invocation, p string) { cmd := exec.CommandContext(ctx, "koto", inv.args...); cmd.Path = p }
`)},
	{"niwa's cmd.Path set from a variable", RuleCmdPath, source(niwaPkg, "pathvar.go", `package niwarun
import ("context"; "os/exec")
func f(ctx context.Context, p string) { cmd := exec.CommandContext(ctx, "niwa", "sessions", "--json"); cmd.Path = p }
`)},
	{"cmd.Path reassigned after find", RuleCmdPath, source(kotoPkg, "pathtwice.go", `package kotorun
import ("context"; "os/exec")
type Runner struct{}
func (Runner) find() (string, error) { return "", nil }
func f(ctx context.Context, r Runner, p string) { path, _ := r.find(); path = p; cmd := exec.CommandContext(ctx, "koto"); cmd.Path = path }
`)},
	{"a find that looks up another program", RuleCmdPath, source(kotoPkg, "findsh.go", `package kotorun
import "path/filepath"
type Runner struct{ SearchPath []string }
func (r Runner) find() (string, error) { return filepath.Join(r.SearchPath[0], "sh"), nil }
`)},
	{"niwa's find looking up koto", RuleCmdPath, source(niwaPkg, "findkoto.go", `package niwarun
import "path/filepath"
type Runner struct{ SearchPath []string }
func (r Runner) find() (string, error) { return filepath.Join(r.SearchPath[0], "koto"), nil }
`)},

	{"the runner's real niwa call (control)", "", source(niwaPkg, "ok.go", `package niwarun
import ("context"; "os/exec"; "syscall")
func f(ctx context.Context) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "niwa", "sessions", "--json")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}
`)},
	{"the runner's validated retask (control)", "", source(niwaPkg, "okretask.go", `package niwarun
import ("context"; "os/exec")
const sub = "retask"
type invocation struct{ args []string }
type Target struct{ s string }
func (t Target) Arg() string { return t.s }
func f(ctx context.Context, t Target) {
	inv := invocation{args: []string{sub, "--json", "--", t.Arg()}}
	_ = exec.CommandContext(ctx, "niwa", inv.args...)
}
`)},
	{"the runner's validated make (control)", "", source(niwaPkg, "okmake.go", `package niwarun
import ("context"; "os/exec")
const (subWorkspace = "workspace"; subMake = "make"; flagJSON = "--json"; flagRepo = "--repo")
type invocation struct{ args []string }
type Value struct{ s string }
func (v Value) Arg() string { return v.s }
type Lines struct{ v []Value }
func (l Lines) Args() []string { return []string{flagRepo, l.v[0].Arg()} }
func f(ctx context.Context, repos Lines, name, folder Value) {
	inv := invocation{args: append(append([]string{subWorkspace, subMake, flagJSON}, repos.Args()...), name.Arg(), folder.Arg())}
	_ = exec.CommandContext(ctx, "niwa", inv.args...)
}
`)},
	{"the runner's validated retry (control)", "", source(niwaPkg, "okretry.go", `package niwarun
import ("context"; "os/exec")
const (subWorkspace = "workspace"; subRetry = "retry"; flagJSON = "--json")
type invocation struct{ args []string }
type Value struct{ s string }
func (v Value) Arg() string { return v.s }
func f(ctx context.Context, inst, repo Value) {
	inv := invocation{args: []string{subWorkspace, subRetry, flagJSON, inst.Arg(), repo.Arg()}}
	_ = exec.CommandContext(ctx, "niwa", inv.args...)
}
`)},
	{"kotorun's real koto call (control)", "", source(kotoPkg, "ok.go", `package kotorun
import ("context"; "os/exec"; "path/filepath"; "syscall")
const (subSession = "session"; subList = "list"; flagExecutionDir = "--execution-dir")
type Dir struct{ s string }
func (d Dir) Arg() string { return d.s }
type invocation struct{ args []string; dir string }
type Runner struct{ SearchPath []string }
func (r Runner) List(ctx context.Context, dir Dir) error {
	return r.run(ctx, invocation{args: []string{subSession, subList, flagExecutionDir, dir.Arg()}, dir: dir.Arg()})
}
func (r Runner) run(ctx context.Context, inv invocation) error {
	path, err := r.find()
	if err != nil { return err }
	cmd := exec.CommandContext(ctx, "koto", inv.args...)
	cmd.Path = path
	cmd.Dir = inv.dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd.Run()
}
func (r Runner) find() (string, error) {
	for _, dir := range r.SearchPath {
		return filepath.Join(dir, "koto"), nil
	}
	return "", nil
}
`)},
	{"niwarun's real lookup (control)", "", source(niwaPkg, "okfind.go", `package niwarun
import ("context"; "os/exec"; "path/filepath")
type invocation struct{ args []string; dir string }
type Runner struct{ SearchPath []string }
func (r Runner) run(ctx context.Context, inv invocation) error {
	path, err := r.find()
	if err != nil { return err }
	cmd := exec.CommandContext(ctx, "niwa", inv.args...)
	cmd.Path = path
	cmd.Dir = inv.dir
	return cmd.Run()
}
func (r Runner) find() (string, error) {
	for _, dir := range r.SearchPath {
		return filepath.Join(dir, "niwa"), nil
	}
	return "", nil
}
`)},
	{"the data directory's own writes (control)", "", source(appdataPkg, "ok.go", `package appdata
import ("os"; "syscall")
func f(p string) error {
	if err := os.Mkdir(p, 0o700); err != nil { return err }
	if err := os.Chmod(p, 0o700); err != nil { return err }
	r, err := os.OpenRoot(p)
	if err != nil { return err }
	f, err := r.OpenFile("lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil { return err }
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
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
