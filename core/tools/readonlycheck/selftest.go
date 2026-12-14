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
	{"a niwa argument from a variable", RuleNiwaArgs, source(runnerPkg, "argvar.go", `package niwarun
import ("context"; "os/exec")
func f(ctx context.Context, sub string) { _ = exec.CommandContext(ctx, "niwa", sub, "--json") }
`)},
	{"niwa arguments spread from a slice built anywhere", RuleNiwaArgs, source(runnerPkg, "argspread.go", `package niwarun
import ("context"; "os/exec")
func f(ctx context.Context, args []string) { _ = exec.CommandContext(ctx, "niwa", args...) }
`)},
	{"an invocation's args from a string", RuleNiwaArgs, source(runnerPkg, "argstring.go", `package niwarun
type invocation struct{ args []string }
func f(text string) invocation { return invocation{args: []string{"retask", "--json", "--", text}} }
`)},
	{"an invocation's args not a literal", RuleNiwaArgs, source(runnerPkg, "argslice.go", `package niwarun
type invocation struct{ args []string }
func f(a []string) invocation { return invocation{args: a} }
`)},
	{"an invocation's args grown after the literal", RuleNiwaArgs, source(runnerPkg, "argappend.go", `package niwarun
type invocation struct{ args []string }
func f(inv invocation, s string) { inv.args = append(inv.args, s) }
`)},
	{"an exec.Cmd's Args set directly", RuleNiwaArgs, source(runnerPkg, "cmdargs.go", `package niwarun
import ("context"; "os/exec")
func f(ctx context.Context, s string) { cmd := exec.CommandContext(ctx, "niwa"); cmd.Args = []string{"niwa", s} }
`)},
	{"a niwarun function that builds `workspace destroy` from constants", RuleNiwaShape, source(runnerPkg, "destroy.go", `package niwarun
const (subWorkspace = "workspace"; subDestroy = "destroy"; flagJSON = "--json")
type invocation struct{ args []string }
func f() invocation { return invocation{args: []string{subWorkspace, subDestroy, flagJSON}} }
`)},
	{"a niwarun function that builds `workspace retry` without --json from constants", RuleNiwaShape, source(runnerPkg, "retryplain.go", `package niwarun
const (subWorkspace = "workspace"; subRetry = "retry")
type invocation struct{ args []string }
type Value struct{ s string }
func (v Value) Arg() string { return v.s }
func f(inst, repo Value) invocation { return invocation{args: []string{subWorkspace, subRetry, inst.Arg(), repo.Arg()}} }
`)},
	{"a niwarun function that builds `lineage show` from constants", RuleNiwaShape, source(runnerPkg, "lineageshow.go", `package niwarun
const (subLineage = "lineage"; subShow = "show"; flagJSON = "--json")
type invocation struct{ args []string }
func f() invocation { return invocation{args: []string{subLineage, subShow, flagJSON}} }
`)},
	{"a niwarun function that builds `lineage list` without --json from constants", RuleNiwaShape, source(runnerPkg, "lineageplain.go", `package niwarun
const (subLineage = "lineage"; subList = "list")
type invocation struct{ args []string }
func f() invocation { return invocation{args: []string{subLineage, subList}} }
`)},
	{"a literal niwa call outside the allowed shapes", RuleNiwaShape, source(runnerPkg, "literalshape.go", `package niwarun
import ("context"; "os/exec")
func f(ctx context.Context) { _ = exec.CommandContext(ctx, "niwa", "workspace", "destroy", "--json") }
`)},
	{"an allowed command spread with a plain slice", RuleNiwaArgs, source(runnerPkg, "appendplain.go", `package niwarun
const (subWorkspace = "workspace"; subMake = "make"; flagJSON = "--json")
type invocation struct{ args []string }
func f(plain []string) invocation { return invocation{args: append([]string{subWorkspace, subMake, flagJSON}, plain...)} }
`)},
	{"an allowed command appended a variable", RuleNiwaArgs, source(runnerPkg, "appendvar.go", `package niwarun
const (subWorkspace = "workspace"; subMake = "make"; flagJSON = "--json")
type invocation struct{ args []string }
func f(s string) invocation { return invocation{args: append([]string{subWorkspace, subMake, flagJSON}, s)} }
`)},
	{"an allowed shape's words led by a validated value", RuleNiwaShape, source(runnerPkg, "ledbyvalue.go", `package niwarun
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
	{"a dial of the hook socket outside the hook", RuleNetworkClient, source(plantPkg, "hookdial.go", `package planted
import ("net"; "time")
func f() { _, _ = net.DialTimeout("unix", "hook.sock", time.Second) }
`)},
	{"a second dial of the hook socket in the hook", RuleHookDial, Package{ImportPath: hookPkg, Module: Module, GoFiles: []string{"a.go", "b.go"}, Sources: map[string][]byte{
		"a.go": []byte(`package hookclient
import ("net"; "time")
const socketName = "hook.sock"
func f() { _, _ = net.DialTimeout("unix", socketName, time.Second) }
`),
		"b.go": []byte(`package hookclient
import ("net"; "time")
func g() { _, _ = net.DialTimeout("unix", "hook.sock", time.Second) }
`)}}},
	{"a dial of another name in the hook", RuleHookDial, source(hookPkg, "otherdial.go", `package hookclient
import ("net"; "time")
func f() { _, _ = net.DialTimeout("unix", "/tmp/other.sock", time.Second) }
`)},
	{"a TCP dial in the hook", RuleNetworkClient, source(hookPkg, "tcpdial.go", `package hookclient
import ("net"; "time")
func f() { _, _ = net.DialTimeout("tcp", "127.0.0.1:7471", time.Second) }
`)},
	{"a unix listen outside the data directory", RuleUnixListen, source(plantPkg, "unixlisten.go", `package planted
import "net"
func f() { _, _ = net.Listen("unix", "/tmp/x.sock") }
`)},
	{"a listen on a network from a variable", RuleUnixListen, source(plantPkg, "listenvar.go", `package planted
import "net"
func f(network string) { _, _ = net.Listen(network, "/tmp/x.sock") }
`)},
	{"a net.ListenUnix", RuleUnixListen, source(appdataPkg, "listenunix.go", `package appdata
import "net"
func f() { _, _ = net.ListenUnix("unix", &net.UnixAddr{Name: "/tmp/x.sock", Net: "unix"}) }
`)},
	{"an answer to a permission request from the held loop", RulePermAnswer, source(Module+"/core/internal/held", "answer.go", `package held
type answerer interface{ ApplyAnswer(task, id string, allow bool) bool }
func f(a answerer) { _ = a.ApplyAnswer("t", "r", true) }
`)},
	{"an answer to a permission request from another api handler", RulePermAnswer, source(apiPkg, "answer.go", `package api
type answerer interface{ ApplyAnswer(task, id string, allow bool) bool }
func message(a answerer) { _ = a.ApplyAnswer("t", "r", false) }
`)},
	{"the dispatch shape without --permission-mode default", RuleNiwaShape, source(runnerPkg, "olddispatch.go", `package niwarun
type invocation struct{ args []string }
func f() invocation { return invocation{args: []string{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--environment", "-", "--", "x"}} }
`)},
	{"a read of a test-only environment variable", RuleTestEnv, source(plantPkg, "testenv.go", `package planted
import "os"
func f() string { return os.Getenv("BUNKI_TEST_STANDING_SECONDS") }
`)},
	{"a test-only environment variable named by a constant in main", RuleTestEnv, source(Module+"/core/cmd/bunki-core", "testenvmain.go", `package main
import "os"
const standingEnv = "BUNKI_TEST_STANDING_SECONDS"
func f() string { return os.Getenv(standingEnv) }
`)},
	{"a test-only environment variable in a raw string", RuleTestEnv, source(plantPkg, "testenvraw.go", "package planted\nimport \"os\"\nfunc f() (string, bool) { return os.LookupEnv(`BUNKI_TEST_ANYTHING`) }\n")},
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
	{"the runner's validated retask (control)", "", source(runnerPkg, "okretask.go", `package niwarun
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
	{"the runner's validated make (control)", "", source(runnerPkg, "okmake.go", `package niwarun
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
	{"the runner's validated retry (control)", "", source(runnerPkg, "okretry.go", `package niwarun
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
	{"the hook's one dial of the hook socket (control)", "", source(hookPkg, "okdial.go", `package hookclient
import ("net"; "time")
const socketName = "hook.sock"
func f() { _, _ = net.DialTimeout("unix", socketName, time.Second) }
`)},
	{"the data directory's unix listen (control)", "", source(appdataPkg, "oklisten.go", `package appdata
import "net"
func f(p string) { _, _ = net.Listen("unix", p) }
`)},
	{"the page server's TCP listen in main (control)", "", source(Module+"/core/cmd/bunki-core", "oktcp.go", `package main
import "net"
func f() { _, _ = net.Listen("tcp4", "127.0.0.1:7471") }
`)},
	{"the answer endpoint's handler answering a request (control)", "", source(apiPkg, "okanswer.go", `package api
type answerer interface{ ApplyAnswer(task, id string, allow bool) bool }
type Server struct{ requests answerer }
func (s *Server) answerRequest() { _ = s.requests.ApplyAnswer("t", "r", true) }
`)},
	{"the runner's dispatch (control)", "", source(runnerPkg, "okdispatch.go", `package niwarun
type invocation struct{ args []string }
func f() invocation { return invocation{args: []string{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--", "x"}} }
`)},
	{"another of bunki's environment variables (control)", "", source(Module+"/core/cmd/bunki-core", "okenv.go", `package main
const writerEnv = "BUNKI_CORE_AS_WRITER"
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
