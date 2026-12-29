package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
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

// cleanupPrelude is what each planted cleanup function shares: niwarun's
// words, its invocation, its validated types, and a run to hand the
// invocation to.
const cleanupPrelude = `package niwarun
import ("context"; "os/exec")
const (subCleanup = "cleanup"; flagJSON = "--json"; endOfOptions = "--"; flagDiscard = "--discard-unpushed"; flagForce = "--force"; flagKeep = "--keep-session")
type invocation struct{ args []string; dir string }
type SessionID struct{ s string }
func (id SessionID) Arg() string { return id.s }
type Folder struct{ s string }
func (f Folder) Arg() string { return f.s }
func (f Folder) Parent() string { return f.s }
type Target struct{ s string }
func (t Target) Arg() string { return t.s }
type Runner struct{}
func (Runner) run(ctx context.Context, inv invocation) error { _ = exec.ErrNotFound; return nil }
`

// cleanupPlant is a niwarun file holding the cleanup prelude and body.
func cleanupPlant(file, body string) Package {
	return source(niwaPkg, file, cleanupPrelude+body)
}

// needsPrelude is what each planted needs read shares: kotorun's words, its
// invocation, its validated types, the pinned run folder and a run to hand
// the invocation to.
const needsPrelude = `package kotorun
import ("context"; "os/exec")
const (subDecisions = "decisions"; subOpen = "open"; flagPerson = "--person"; personOwner = "owner"; flagAt = "--at"; flagFormat = "--format"; formatV1 = "v1"; flagAll = "--all"; subContent = "content"; subRead = "read"; subWrite = "write"; endOfFlags = "--"; RootDir = "/"; Elsewhere = "/home")
const (subSession = "session"; subList = "list"; flagSteps = "--steps"; flagExecutionDir = "--execution-dir")
const (subWait = "wait"; subShow = "show"; subList2 = "list"; flagHarness = "--harness-session"; flagDialogText = "--dialog-text")
const (subMode = "mode"; subGet = "get"; subSet = "set"; flagCallerMode = "--caller-mode"; flagWindow = "--window")
type invocation struct{ args []string; dir string }
type Anchor struct{ s string }
func (a Anchor) Arg() string { return a.s }
type Dir struct{ s string }
func (d Dir) Arg() string { return d.s }
type HarnessID struct{ s string }
func (h HarnessID) Arg() string { return h.s }
type SessionName struct{ s string }
func (n SessionName) Arg() string { return n.s }
type NeedID struct{ s string }
func (n NeedID) Arg() string { return n.s }
type Runner struct{}
func (Runner) run(ctx context.Context, inv invocation) error { _ = exec.ErrNotFound; return nil }
`

// needsPlant is a kotorun file holding the needs prelude and body. The
// prelude also holds the listings' words, for the plants that give a
// listing the wrong value.
func needsPlant(file, body string) Package {
	return source(kotoPkg, file, needsPrelude+body)
}

// leasePrelude is what each planted lease take or release shares:
// kotorun's words, the words of the session mode commands bunki-core never
// runs, its invocation, the Holder type, niwarun's session id, the pinned
// run folder and a run to hand the invocation to.
const leasePrelude = `package kotorun
import ("context"; "os/exec"; "github.com/tsukumogami/bunki/core/internal/niwarun")
const (subSession = "session"; subMode = "mode"; subLease = "lease"; flagHolder = "--holder"; flagFor = "--for"; leaseSeconds = "120"; flagRelease = "--release"; RootDir = "/"; Elsewhere = "/home")
const (subSet = "set"; subActivity = "activity"; subLaunch = "launch"; flagMode = "--mode"; modeInteractive = "interactive"; flagBy = "--by"; byAgent = "agent")
type invocation struct{ args []string; dir string }
type Holder struct{ s string }
func (h Holder) Arg() string { return h.s }
type Runner struct{}
func (Runner) run(ctx context.Context, inv invocation) error { _ = exec.ErrNotFound; return nil }
`

// leasePlant is a kotorun file holding the lease prelude and body.
func leasePlant(file, body string) Package {
	return source(kotoPkg, file, leasePrelude+body)
}

// launchPrelude is what each planted auto launch shares: kotorun's words,
// the words a launch bunki-core never runs would use, its invocation, the
// LaunchTime type, niwarun's session id, the pinned run folder and a run to
// hand the invocation to.
const launchPrelude = `package kotorun
import ("context"; "os/exec"; "github.com/tsukumogami/bunki/core/internal/niwarun")
const (subSession = "session"; subMode = "mode"; subLaunch = "launch"; flagMode = "--mode"; modeAuto = "auto"; flagBy = "--by"; byPerson = "person"; flagAt = "--at"; flagLabel = "--label"; labelDispatch = "dispatch"; RootDir = "/"; Elsewhere = "/home")
const (modeInteractive = "interactive"; byAgent = "agent"; labelResume = "resume"; flagForce = "--force")
type invocation struct{ args []string; dir string }
type LaunchTime struct{ s string }
func (l LaunchTime) Arg() string { return l.s }
type Runner struct{}
func (Runner) run(ctx context.Context, inv invocation) error { _ = exec.ErrNotFound; return nil }
`

// launchPlant is a kotorun file holding the launch prelude and body.
func launchPlant(file, body string) Package {
	return source(kotoPkg, file, launchPrelude+body)
}

// answerPrelude is what each planted answer to a question shares: kotorun's
// words, its invocation with the store settings' field, its validated types,
// the pinned run folder and a run to hand the invocation to.
const answerPrelude = `package kotorun
import ("context"; "os/exec"; "github.com/tsukumogami/bunki/core/internal/kotostore")
const (subDecisions = "decisions"; subAnswer = "answer"; subHistory = "history"; subContent = "content"; subRead = "read"; flagProgram = "--program"; programBunki = "bunki"; flagBy = "--by"; personHandle = "person:owner"; endOfFlags = "--"; RootDir = "/")
const (programOther = "other"; personOther = "person:someone"; flagText = "--text=x")
type invocation struct{ args []string; dir string; store func() []string }
type Dir struct{ s string }
func (d Dir) Arg() string { return d.s }
type NeedID struct{ s string }
func (n NeedID) Arg() string { return n.s }
type SessionName struct{ s string }
func (n SessionName) Arg() string { return n.s }
type Option struct{ s string }
func (o Option) Arg() string { return o.s }
type Decision struct{ s string }
func (d Decision) Arg() string { return d.s }
type Runner struct{}
func (Runner) run(ctx context.Context, inv invocation) error { _ = exec.ErrNotFound; _ = inv.store; return nil }
`

// answerPlant is a kotorun file holding the answer prelude and body.
func answerPlant(file, body string) Package {
	return source(kotoPkg, file, answerPrelude+body)
}

// answerCall is an answer whose args are words and then its three values, and
// whose literal ends in rest.
func answerCall(words, rest string) string {
	return `func (r Runner) AnswerNeed(ctx context.Context, s kotostore.Settings, dir Dir, o Option, n SessionName, d Decision) error {
	return r.run(ctx, invocation{args: []string{` + words + `, o.Arg(), endOfFlags, n.Arg(), d.Arg()}, dir: dir.Arg()` + rest + `})
}
`
}

// answerWords are the words of the one answer kotorun may run.
const answerWords = `subDecisions, subAnswer, flagProgram, programBunki, flagBy, personHandle`

// dispatchPrelude is what each planted niwa dispatch shares.
const dispatchPrelude = `package niwarun
type invocation struct{ args []string }
`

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
func f(ctx context.Context, s string) { cmd := exec.CommandContext(ctx, "niwa", "sessions", "--json"); cmd.Args = []string{"niwa", s} }
`)},
	{"koto with no arguments", RuleRunnerArgs, source(kotoPkg, "noargs.go", `package kotorun
import "os/exec"
func f() error { return exec.Command("koto").Run() }
`)},
	{"a runner returning its command", RuleRunnerCmd, source(kotoPkg, "prepare.go", `package kotorun
import ("context"; "os/exec")
type invocation struct{ args []string; dir string }
func f(ctx context.Context, inv invocation) (*exec.Cmd, error) { cmd := exec.CommandContext(ctx, "koto", inv.args...); cmd.Dir = inv.dir; return cmd, nil }
`)},
	{"a runner keeping its command in a field", RuleRunnerCmd, source(niwaPkg, "field.go", `package niwarun
import "os/exec"
type Run struct{ Cmd *exec.Cmd }
func f() Run { return Run{exec.Command("niwa", "sessions", "--json")} }
`)},
	{"a runner embedding its command", RuleRunnerCmd, source(niwaPkg, "embed.go", `package niwarun
import "os/exec"
type Run struct{ *exec.Cmd }
`)},
	{"a runner handing its command to a callback", RuleRunnerCmd, source(niwaPkg, "callback.go", `package niwarun
import "os/exec"
func Do(change func(*exec.Cmd)) error { cmd := exec.Command("niwa", "sessions", "--json"); change(cmd); return cmd.Run() }
`)},
	{"a runner's command in a package variable", RuleRunnerCmd, source(niwaPkg, "variable.go", `package niwarun
import "os/exec"
var List = exec.Command("niwa", "sessions", "--json")
`)},
	{"a runner's command under another name", RuleRunnerCmd, source(niwaPkg, "alias.go", `package niwarun
import "os/exec"
type Cmd = *exec.Cmd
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
	{"a niwarun function that builds `lineage show` from constants", RuleRunnerShape, source(niwaPkg, "lineageshow.go", `package niwarun
const (subLineage = "lineage"; subShow = "show"; flagJSON = "--json")
type invocation struct{ args []string }
func f() invocation { return invocation{args: []string{subLineage, subShow, flagJSON}} }
`)},
	{"a niwarun function that builds `lineage list` without --json from constants", RuleRunnerShape, source(niwaPkg, "lineageplain.go", `package niwarun
const (subLineage = "lineage"; subList = "list")
type invocation struct{ args []string }
func f() invocation { return invocation{args: []string{subLineage, subList}} }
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
	{"a root opened in the workspace-trust package other than by os.OpenRoot", RuleRootHandle, source(wstrustPkg, "inroot.go", `package wstrust
import "os"
func f() { _, _ = os.OpenInRoot("/tmp", "x") }
`)},
	{"a file written in the workspace-trust package without its root", RuleWriteCall, source(wstrustPkg, "write.go", `package wstrust
import "os"
func f() { _ = os.WriteFile("/tmp/x", nil, 0o600) }
`)},
	{"a writable open in the workspace-trust package without its root", RuleOpenFlags, source(wstrustPkg, "open.go", `package wstrust
import "os"
func f() { _, _ = os.OpenFile("/tmp/x", os.O_RDWR, 0) }
`)},
	{"text other than the block written to a workspace's config", RuleTrustWrite, source(wstrustPkg, "text.go", `package wstrust
import "os"
func f() { r, _ := os.OpenRoot("/tmp"); w, _ := r.OpenFile("x", os.O_RDWR|os.O_APPEND, 0); _, _ = w.WriteString("[claude]\nplugins = [\"x\"]\n") }
`)},
	{"bytes written to a workspace's config", RuleTrustWrite, source(wstrustPkg, "bytes.go", `package wstrust
import "os"
func block(n, t bool, p string) string { return p }
func f() { r, _ := os.OpenRoot("/tmp"); w, _ := r.OpenFile("x", os.O_RDWR|os.O_APPEND, 0); _, _ = w.Write([]byte(block(false, true, ""))) }
`)},
	{"an unchecked plugin key in the block", RuleTrustWrite, source(wstrustPkg, "key.go", `package wstrust
import "os"
func block(n, t bool, p string) string { return p }
func f(key string) { r, _ := os.OpenRoot("/tmp"); w, _ := r.OpenFile("x", os.O_RDWR|os.O_APPEND, 0); _, _ = w.WriteString(block(false, true, key)) }
`)},
	{"a call building the block's text", RuleTrustWrite, source(wstrustPkg, "build.go", `package wstrust
import "strings"
func block(n, t bool, p string) string { return strings.Repeat(p, 2) }
`)},
	{"io's writer in the workspace-trust package", RuleTrustWrite, source(wstrustPkg, "io.go", `package wstrust
import ("io"; "os")
func f() { r, _ := os.OpenRoot("/tmp"); w, _ := r.OpenFile("x", os.O_RDWR|os.O_APPEND, 0); _, _ = io.WriteString(w, "x") }
`)},
	{"fmt's writer in the workspace-trust package", RuleTrustWrite, source(wstrustPkg, "fmt.go", `package wstrust
import ("fmt"; "os")
func f() { r, _ := os.OpenRoot("/tmp"); w, _ := r.OpenFile("x", os.O_RDWR|os.O_APPEND, 0); _, _ = fmt.Fprintf(w, "x") }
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
	{"an answer to a question from the held loop", RulePermAnswer, source(Module+"/core/internal/held", "answer.go", `package held
type answerer interface{ AnswerQuestion(task, id string, picks []int) string }
func f(a answerer) { _ = a.AnswerQuestion("t", "r", nil) }
`)},
	{"an answer to a question from another api handler", RulePermAnswer, source(apiPkg, "answer.go", `package api
type answerer interface{ AnswerQuestion(task, id string, picks []int) string }
func message(a answerer) { _ = a.AnswerQuestion("t", "r", nil) }
`)},
	{"another type's AnswerQuestion saying a person answered", RuleByPerson, source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
type Table struct{}
func (t *Table) AnswerQuestion() child.Answer { return child.Answer{ByPerson: true} }
`)},
	{"another method of the holder saying a person answered", RuleByPerson, source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
type Hosted struct{}
func (h *Hosted) Refuse() child.Answer { return child.Answer{Allow: true, ByPerson: true} }
`)},
	{"another type's ApplyAnswer saying a person answered", RuleByPerson, source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
type Table struct{}
func (t *Table) ApplyAnswer() child.Answer { return child.Answer{ByPerson: true} }
`)},
	{"a function named ApplyAnswer saying a person answered", RuleByPerson, source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
func ApplyAnswer() child.Answer { return child.Answer{ByPerson: true} }
`)},
	{"another package's Hosted.ApplyAnswer saying a person answered", RuleByPerson, source(apiPkg, "byperson.go", `package api
import "github.com/tsukumogami/bunki/core/internal/child"
type Hosted struct{}
func (h *Hosted) ApplyAnswer() child.Answer { return child.Answer{ByPerson: true} }
`)},
	{"a person's answer set by assignment", RuleByPerson, source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
func f(a *child.Answer) { a.ByPerson = true }
`)},
	{"a person's answer set in parentheses", RuleByPerson, source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
func f(a *child.Answer) { (a.ByPerson) = true }
`)},
	{"a person's answer set through a pointer", RuleByPerson, source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
func f(a *child.Answer) { p := &a.ByPerson; *p = true }
`)},
	{"a person's answer set by a range", RuleByPerson, source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
func f(a *child.Answer, m map[bool]int) { for a.ByPerson = range m { } }
`)},
	{"a person's answer without field names", RuleByPerson, source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
func f() child.Answer { return child.Answer{true, true, "", nil, nil, nil} }
`)},
	{"a person's answer in a list, without field names", RuleByPerson, source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
var as = []child.Answer{{true, true, "", nil, nil, nil}}
`)},
	{"a person's answer under another name of its type", RuleByPerson, source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
type mine = child.Answer
var a = mine{true, true, "", nil, nil, nil}
`)},
	{"a person's answer in a named list type, without field names", RuleByPerson, source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
type answers []child.Answer
var as = answers{{true, true, "", nil, nil, nil}}
`)},
	{"a person's answer in a named map of lists of pointers", RuleByPerson, source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
type answers map[string][]*child.Answer
var as = answers{"a": {{true, true, "", nil, nil, nil}}}
`)},
	{"a person's answer in child itself", RuleByPerson, source(childPkg, "byperson.go", `package child
type Answer struct{ Allow, ByPerson bool }
func Deny() Answer { return Answer{true, true} }
`)},
	{"the dispatch shape without --permission-mode default", RuleRunnerShape, source(niwaPkg, "olddispatch.go", `package niwarun
type invocation struct{ args []string }
func f() invocation { return invocation{args: []string{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--environment", "-", "--", "x"}} }
`)},
	{"an auto dispatch with a flag added", RuleRunnerShape, source(niwaPkg, "autodispatchflag.go", dispatchPrelude+`func f() invocation { return invocation{args: []string{"dispatch", "--detach", "--json", "--keep-alive=false", "--dangerously-skip-permissions", "--permission-mode", "default", "--environment", "-", "--", "x"}} }
`)},
	{"an auto dispatch with its flags reordered", RuleRunnerShape, source(niwaPkg, "autodispatchorder.go", dispatchPrelude+`func f() invocation { return invocation{args: []string{"dispatch", "--detach", "--json", "--permission-mode", "default", "--keep-alive=false", "--environment", "-", "--", "x"}} }
`)},
	{"an auto dispatch with --interactive moved", RuleRunnerShape, source(niwaPkg, "autodispatchmoved.go", dispatchPrelude+`func f() invocation { return invocation{args: []string{"dispatch", "--detach", "--interactive", "--json", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--", "x"}} }
`)},
	{"an auto dispatch without --keep-alive=false", RuleRunnerShape, source(niwaPkg, "autodispatchkeep.go", dispatchPrelude+`func f() invocation { return invocation{args: []string{"dispatch", "--detach", "--json", "--permission-mode", "default", "--environment", "-", "--", "x"}} }
`)},
	{"an auto dispatch in another permission mode", RuleRunnerShape, source(niwaPkg, "autodispatchmode.go", dispatchPrelude+`func f() invocation { return invocation{args: []string{"dispatch", "--detach", "--json", "--keep-alive=false", "--permission-mode", "bypassPermissions", "--environment", "-", "--", "x"}} }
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
	{"kotorun passing koto the core's session variables", RuleKotoBackend, source(kotoPkg, "passthrough.go", `package kotorun
import "strings"
func f(kv string) bool { return strings.HasPrefix(kv, "KOTO_SESSION_") }
`)},
	{"kotorun choosing the cloud backend", RuleKotoBackend, source(kotoPkg, "cloud.go", "package kotorun\nconst backend = `KOTO_SESSION_BACKEND=cloud`\n")},
	{"the local backend set outside kotorun", RuleKotoBackend, source(niwaPkg, "kotolocal.go", `package niwarun
const backend = "KOTO_SESSION_BACKEND=local"
`)},
	{"an eighth koto session variable named among the store settings", RuleKotoBackend, source(storePkg, "settings.go", `package kotostore
const token = "KOTO_SESSION_CLOUD_TOKEN"
`)},
	{"a store setting named in another file of its package", RuleKotoBackend, source(storePkg, "other.go", `package kotostore
const secret = "KOTO_SESSION_CLOUD_SECRET_KEY"
`)},
	{"a store setting named in another package's settings file", RuleKotoBackend, source(apiPkg, "settings.go", `package api
const secret = "KOTO_SESSION_CLOUD_SECRET_KEY"
`)},
	{"a store setting named in kotorun", RuleKotoBackend, source(kotoPkg, "names.go", `package kotorun
const secret = "KOTO_SESSION_CLOUD_SECRET_KEY"
`)},
	{"a store setting filled in from the core's environment", RuleStoreSettings, source(storePkg, "settings.go", `package kotostore
import "os"
const region = "KOTO_SESSION_CLOUD_REGION"
func f() string { return os.Getenv(region) }
`)},
	{"the store settings taken out in the page's server", RuleStoreSettings, source(apiPkg, "takeout.go", `package api
import "github.com/tsukumogami/bunki/core/internal/kotostore"
func f(s kotostore.Settings) []string { return s.StoreEnv() }
`)},
	{"the store settings taken out as a function value", RuleStoreSettings, source(needsPkg, "takeout.go", `package needs
import "github.com/tsukumogami/bunki/core/internal/kotostore"
var f = kotostore.Settings.StoreEnv
`)},
	{"the store settings taken out in kotorun beside the answer", RuleStoreSettings, answerPlant("beside.go", `func f(s kotostore.Settings) []string { return s.StoreEnv() }
`)},
	{"store settings built outside their package", RuleValidatedLit, source(apiPkg, "built.go", `package api
import "github.com/tsukumogami/bunki/core/internal/kotostore"
var s = kotostore.Settings{nil}
`)},
	{"the read of a question's history given the store settings", RuleStoreSettings, answerPlant("historystore.go", `func (r Runner) History(ctx context.Context, s kotostore.Settings, id NeedID) error {
	return r.run(ctx, invocation{args: []string{subDecisions, subHistory, endOfFlags, id.Arg()}, dir: RootDir, store: s.StoreEnv})
}
`)},
	{"the content read given the store settings", RuleStoreSettings, answerPlant("contentstore.go", `func (r Runner) Content(ctx context.Context, env []string, id NeedID) error {
	return r.run(ctx, invocation{args: []string{subDecisions, subContent, subRead, endOfFlags, id.Arg()}, dir: RootDir, store: env})
}
`)},
	{"another koto run given the store settings by assignment", RuleStoreSettings, answerPlant("assignstore.go", `func (r Runner) other(ctx context.Context, env []string) error {
	var inv invocation
	inv.store = env
	return r.run(ctx, inv)
}
`)},
	{"an invocation's store settings read outside the start of koto", RuleStoreSettings, answerPlant("readstore.go", `func f(inv invocation) []string { return inv.store }
`)},
	{"an answer without the store settings", RuleStoreSettings, answerPlant("nostore.go", answerCall(answerWords, ""))},
	{"an answer given other settings than its own", RuleStoreSettings, answerPlant("otherstore.go", answerCall(answerWords, `, store: []string{"x"}`))},
	{"an answer for another person", RuleRunnerShape, answerPlant("person.go", answerCall(`subDecisions, subAnswer, flagProgram, programBunki, flagBy, personOther`, `, store: s.StoreEnv`))},
	{"an answer under another program's name", RuleRunnerShape, answerPlant("program.go", answerCall(`subDecisions, subAnswer, flagProgram, programOther, flagBy, personHandle`, `, store: s.StoreEnv`))},
	{"a store setting filled in with os.LookupEnv", RuleStoreSettings, source(storePkg, "settings.go", `package kotostore
import "os"
const region = "KOTO_SESSION_CLOUD_REGION"
func f() (string, bool) { return os.LookupEnv(region) }
`)},
	{"a store setting filled in with os.Environ", RuleStoreSettings, source(storePkg, "settings.go", `package kotostore
import "os"
const region = "KOTO_SESSION_CLOUD_REGION"
func f() []string { return os.Environ() }
`)},
	{"a store setting filled in with os.ExpandEnv", RuleStoreSettings, source(storePkg, "settings.go", `package kotostore
import "os"
const region = "KOTO_SESSION_CLOUD_REGION"
func f() string { return os.ExpandEnv(region) }
`)},
	{"the store settings taken out by a second method", RuleStoreSettings, source(storePkg, "settings.go", `package kotostore
type Settings struct{ env func() []string }
func (s Settings) Raw() []string { return s.env() }
`)},
	{"the store settings taken out by a function named as the method", RuleStoreSettings, source(storePkg, "settings.go", `package kotostore
type Settings struct{ env func() []string }
func StoreEnv(s Settings) []string { return s.env() }
`)},
	{"the store settings taken out by another type's method of that name", RuleStoreSettings, source(storePkg, "settings.go", `package kotostore
type Settings struct{ env func() []string }
type raw struct{ s Settings }
func (r raw) StoreEnv() []string { return r.s.env() }
`)},
	{"the store settings kept under another field's name", RuleStoreSettings, source(storePkg, "settings.go", `package kotostore
type Settings struct{ values func() []string }
func (s Settings) Raw() []string { return s.values() }
`)},
	{"a second field beside the store settings", RuleStoreSettings, source(storePkg, "settings.go", `package kotostore
type Settings struct { env func() []string; raw []string }
`)},
	{"a second name in the store settings' one field", RuleStoreSettings, source(storePkg, "settings.go", `package kotostore
type Settings struct{ env, raw func() []string }
`)},
	{"store settings that aren't a struct", RuleStoreSettings, source(storePkg, "settings.go", `package kotostore
type Settings []string
`)},
	{"a store setting filled in through another package", RuleStoreSettings, source(storePkg, "settings.go", `package kotostore
import "github.com/tsukumogami/bunki/core/internal/niwarun"
var region = niwarun.Env
`)},
	{"an invocation's store settings set where koto is started", RuleStoreSettings, source(kotoPkg, "setinrun.go", `package kotorun
type invocation struct{ store func() []string }
type Runner struct{}
func (Runner) run(inv invocation, env func() []string) { inv.store = env }
`)},
	{"the address of an invocation's store settings taken where koto is started", RuleStoreSettings, source(kotoPkg, "addressinrun.go", `package kotorun
type invocation struct{ store func() []string }
type Runner struct{}
func (Runner) run(inv invocation) *func() []string { return &inv.store }
`)},
	{"an invocation's store settings read by another type's method named as the start of koto", RuleStoreSettings, answerPlant("otherrun.go", `type second struct{}
func (second) run(inv invocation) []string { return inv.store() }
`)},
	{"the answer run a second way, by another method", RuleStoreSettings, answerPlant("again.go", `func (r Runner) AnswerAgain(ctx context.Context, s kotostore.Settings, dir Dir, o Option, n SessionName, d Decision) error {
	return r.run(ctx, invocation{args: []string{`+answerWords+`, o.Arg(), endOfFlags, n.Arg(), d.Arg()}, dir: dir.Arg(), store: s.StoreEnv})
}
`)},
	{"the answer run a second way, by another type's method of that name", RuleStoreSettings, answerPlant("secondtype.go", `type second struct{ r Runner }
func (x second) AnswerNeed(ctx context.Context, s kotostore.Settings, dir Dir, o Option, n SessionName, d Decision) error {
	return x.r.run(ctx, invocation{args: []string{`+answerWords+`, o.Arg(), endOfFlags, n.Arg(), d.Arg()}, dir: dir.Arg(), store: s.StoreEnv})
}
`)},
	{"the store settings called where the answer gets them", RuleStoreSettings, answerPlant("called.go", answerCall(answerWords, `, store: s.StoreEnv()`))},
	{"a koto run with the store settings and no words of its own", RuleStoreSettings, answerPlant("bare.go", `func (r Runner) bare(ctx context.Context, env func() []string) error { return r.run(ctx, invocation{store: env}) }
`)},
	{"the store settings read by another function of the page's server", RuleStoreSettings, source(apiPkg, "readagain.go", `package api
import "github.com/tsukumogami/bunki/core/internal/kotostore"
func keep(folder string) { _, _ = kotostore.Read(folder) }
`)},
	{"the store settings read outside the page's server", RuleStoreSettings, source(needsPkg, "readagain.go", `package needs
import "github.com/tsukumogami/bunki/core/internal/kotostore"
func answerSettings(folder string) { _, _ = kotostore.Read(folder) }
`)},
	{"the store settings read by a function named as the server's method", RuleStoreSettings, source(apiPkg, "readfunc.go", `package api
import "github.com/tsukumogami/bunki/core/internal/kotostore"
func answerSettings(folder string) { _, _ = kotostore.Read(folder) }
`)},
	{"the store settings read by another type's method of that name", RuleStoreSettings, source(apiPkg, "readtype.go", `package api
import "github.com/tsukumogami/bunki/core/internal/kotostore"
type keeper struct{ kept kotostore.Settings }
func (k *keeper) answerSettings(folder string) { k.kept, _ = kotostore.Read(folder) }
`)},
	{"the store settings read for a look or a press (control)", "", source(apiPkg, "readsettings.go", `package api
import "github.com/tsukumogami/bunki/core/internal/kotostore"
func (s *Server) answerSettings(folder string) { _, _ = kotostore.Read(folder) }
`)},
	{"the store settings taken out by a function of their own package", RuleStoreSettings, source(storePkg, "settings.go", `package kotostore
type Settings struct{ env func() []string }
func (s Settings) StoreEnv() []string { return s.env() }
func Raw(s Settings) []string { return s.StoreEnv() }
`)},
	{"the store settings' values compared with something other than nil", RuleStoreSettings, source(storePkg, "settings.go", `package kotostore
type Settings struct{ env *[7]string }
func (s Settings) Same(o *[7]string) bool { return s.env == o }
`)},
	{"an invocation's store settings set in parentheses where koto is started", RuleStoreSettings, source(kotoPkg, "setparens.go", `package kotorun
type invocation struct{ store func() []string }
type Runner struct{}
func (Runner) run(inv invocation, env func() []string) { (inv.store) = env }
`)},
	{"an invocation's store settings set by a range where koto is started", RuleStoreSettings, source(kotoPkg, "setrange.go", `package kotorun
type invocation struct{ store func() []string }
type Runner struct{}
func (Runner) run(inv invocation, envs []func() []string) { for _, inv.store = range envs { } }
`)},
	{"an answer's invocation kept before it runs", RuleStoreSettings, answerPlant("keptinv.go", `var last invocation
func (r Runner) AnswerNeed(ctx context.Context, s kotostore.Settings, dir Dir, o Option, n SessionName, d Decision) error {
	last = invocation{args: []string{`+answerWords+`, o.Arg(), endOfFlags, n.Arg(), d.Arg()}, dir: dir.Arg(), store: s.StoreEnv}
	return r.run(ctx, last)
}
`)},
	{"an answer given settings that aren't its caller's", RuleStoreSettings, answerPlant("globalstore.go", `var kept kotostore.Settings
`+answerCall(answerWords, `, store: kept.StoreEnv`))},
	{"an answer given what another method of its settings returns", RuleStoreSettings, answerPlant("othermethod.go", answerCall(answerWords, `, store: s.Names`))},
	{"an option built without its constructor", RuleValidatedLit, answerPlant("optionlit.go", `func f(s string) Option { return Option{s} }
`)},
	{"a decision built without its constructor", RuleValidatedLit, answerPlant("decisionlit.go", `func f(s string) Decision { return Decision{s} }
`)},
	{"an answer whose last value isn't a decision", RuleRunnerShape, answerPlant("notdecision.go", `func (r Runner) AnswerNeed(ctx context.Context, s kotostore.Settings, dir Dir, o Option, n SessionName, d Decision) error {
	return r.run(ctx, invocation{args: []string{`+answerWords+`, o.Arg(), endOfFlags, n.Arg(), n.Arg()}, dir: dir.Arg(), store: s.StoreEnv})
}
`)},
	{"an answer whose session isn't a session's name", RuleRunnerShape, answerPlant("notsession.go", `func (r Runner) AnswerNeed(ctx context.Context, s kotostore.Settings, dir Dir, o Option, n SessionName, d Decision) error {
	return r.run(ctx, invocation{args: []string{`+answerWords+`, o.Arg(), endOfFlags, d.Arg(), d.Arg()}, dir: dir.Arg(), store: s.StoreEnv})
}
`)},
	{"an answer without the end of its flags", RuleRunnerShape, answerPlant("noend.go", `func (r Runner) AnswerNeed(ctx context.Context, s kotostore.Settings, dir Dir, o Option, n SessionName, d Decision) error {
	return r.run(ctx, invocation{args: []string{`+answerWords+`, o.Arg(), n.Arg(), d.Arg()}, dir: dir.Arg(), store: s.StoreEnv})
}
`)},
	{"an answer with a flag added", RuleRunnerShape, answerPlant("flag.go", answerCall(answerWords+`, flagText`, `, store: s.StoreEnv`))},
	{"an answer whose option is a plain string", RuleRunnerArgs, answerPlant("plain.go", `func (r Runner) AnswerNeed(ctx context.Context, s kotostore.Settings, dir Dir, o string, n SessionName, d Decision) error {
	return r.run(ctx, invocation{args: []string{`+answerWords+`, o, endOfFlags, n.Arg(), d.Arg()}, dir: dir.Arg(), store: s.StoreEnv})
}
`)},
	{"an answer run from another folder", RuleRunDir, answerPlant("folder.go", `func (r Runner) AnswerNeed(ctx context.Context, s kotostore.Settings, o Option, n SessionName, d Decision) error {
	return r.run(ctx, invocation{args: []string{`+answerWords+`, o.Arg(), endOfFlags, n.Arg(), d.Arg()}, dir: RootDir, store: s.StoreEnv})
}
`)},
	{"a question koto holds answered by another handler", RulePermAnswer, source(apiPkg, "press.go", `package api
type answerer interface{ AnswerNeed(label string) string }
func lookAtAnswer(a answerer) { _ = a.AnswerNeed("Yes") }
`)},
	{"a question koto holds answered outside the page's server", RulePermAnswer, source(needsPkg, "press.go", `package needs
type answerer interface{ AnswerNeed(label string) string }
func pressAnswer(a answerer) { _ = a.AnswerNeed("Yes") }
`)},
	{"a question koto holds answered by another type's method named as the handler", RulePermAnswer, source(apiPkg, "press.go", `package api
type answerer interface{ AnswerNeed(label string) string }
type timer struct{ a answerer }
func (t timer) pressAnswer() { _ = t.a.AnswerNeed("Yes") }
`)},
	{"a question koto holds answered on a person's press (control)", "", source(apiPkg, "press.go", `package api
type answerer interface{ AnswerNeed(label string) string }
func (s *Server) pressAnswer(a answerer) { _ = a.AnswerNeed("Yes") }
`)},
	{"NewOption called inside kotorun", RuleCtorCaller, answerPlant("ctoroption.go", `func NewOption(s string) (Option, error) { return Option{s}, nil }
func Name(s string) Option { o, _ := NewOption(s); return o }
`)},
	{"the page's server building an option of its own", RuleCtorCaller, source(apiPkg, "option.go", `package api
import "github.com/tsukumogami/bunki/core/internal/kotorun"
func f(s string) { _, _ = kotorun.NewOption(s) }
`)},
	{"a history read with a flag added", RuleRunnerShape, answerPlant("historyflag.go", `func (r Runner) History(ctx context.Context, id NeedID) error {
	return r.run(ctx, invocation{args: []string{subDecisions, subHistory, flagText, endOfFlags, id.Arg()}, dir: RootDir})
}
`)},
	{"a history read run from an instance's folder", RuleRunDir, answerPlant("historydir.go", `func (r Runner) History(ctx context.Context, dir Dir, id NeedID) error {
	return r.run(ctx, invocation{args: []string{subDecisions, subHistory, endOfFlags, id.Arg()}, dir: dir.Arg()})
}
`)},
	{"the answer to a question and the read of its history (control)", "", answerPlant("answer.go", answerCall(answerWords, `, store: s.StoreEnv`)+`func (r Runner) History(ctx context.Context, id NeedID) error {
	return r.run(ctx, invocation{args: []string{subDecisions, subHistory, endOfFlags, id.Arg()}, dir: RootDir})
}
`)},
	{"the store settings' own names (control)", "", source(storePkg, "settings.go", `package kotostore
const (backend = "KOTO_SESSION_BACKEND"; endpoint = "KOTO_SESSION_CLOUD_ENDPOINT"; bucket = "KOTO_SESSION_CLOUD_BUCKET"; region = "KOTO_SESSION_CLOUD_REGION"; pathStyle = "KOTO_SESSION_CLOUD_PATH_STYLE"; access = "KOTO_SESSION_CLOUD_ACCESS_KEY"; secret = "KOTO_SESSION_CLOUD_SECRET_KEY")
type Settings struct{ env func() []string }
func Read() Settings { return Settings{env: func() []string { return nil }} }
`)},
	{"the store settings taken out where the answer gets them (control)", "", source(storePkg, "settings.go", `package kotostore
import "github.com/tsukumogami/bunki/core/internal/fsread"
var read = fsread.ReadPrivate
type Settings struct{ env func() []string }
func (s Settings) Known() bool { return s.env != nil }
func (s Settings) StoreEnv() []string { return s.env() }
`)},
	{"a test-only environment variable in a raw string", RuleTestEnv, source(plantPkg, "testenvraw.go", "package planted\nimport \"os\"\nfunc f() (string, bool) { return os.LookupEnv(`BUNKI_TEST_ANYTHING`) }\n")},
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
	{"--steps after the folder", RuleRunnerShape, source(kotoPkg, "extra.go", `package kotorun
const (subSession = "session"; subList = "list"; flagExecutionDir = "--execution-dir"; flagSteps = "--steps")
type invocation struct{ args []string; dir string }
type Dir struct{ s string }
func (d Dir) Arg() string { return d.s }
func f(d Dir) invocation { return invocation{args: []string{subSession, subList, flagExecutionDir, d.Arg(), flagSteps}, dir: d.Arg()} }
`)},
	{"--steps given a value", RuleRunnerShape, source(kotoPkg, "stepsvalue.go", `package kotorun
const (subSession = "session"; subList = "list"; flagExecutionDir = "--execution-dir"; flagSteps = "--steps=all")
type invocation struct{ args []string; dir string }
type Dir struct{ s string }
func (d Dir) Arg() string { return d.s }
func f(d Dir) invocation { return invocation{args: []string{subSession, subList, flagSteps, flagExecutionDir, d.Arg()}, dir: d.Arg()} }
`)},
	{"a flag added to the steps shape", RuleRunnerShape, source(kotoPkg, "stepsflag.go", `package kotorun
const (subSession = "session"; subList = "list"; flagExecutionDir = "--execution-dir"; flagSteps = "--steps"; flagJSON = "--json")
type invocation struct{ args []string; dir string }
type Dir struct{ s string }
func (d Dir) Arg() string { return d.s }
func f(d Dir) invocation { return invocation{args: []string{subSession, subList, flagSteps, flagJSON, flagExecutionDir, d.Arg()}, dir: d.Arg()} }
`)},
	{"a flag between the steps shape and the folder", RuleRunnerShape, source(kotoPkg, "stepsflagdir.go", `package kotorun
const (subSession = "session"; subList = "list"; flagExecutionDir = "--execution-dir"; flagSteps = "--steps"; flagAll = "--all")
type invocation struct{ args []string; dir string }
type Dir struct{ s string }
func (d Dir) Arg() string { return d.s }
func f(d Dir) invocation { return invocation{args: []string{subSession, subList, flagSteps, flagExecutionDir, flagAll, d.Arg()}, dir: d.Arg()} }
`)},
	{"an extra argument after the steps shape's folder", RuleRunnerShape, source(kotoPkg, "stepsextra.go", `package kotorun
const (subSession = "session"; subList = "list"; flagExecutionDir = "--execution-dir"; flagSteps = "--steps")
type invocation struct{ args []string; dir string }
type Dir struct{ s string }
func (d Dir) Arg() string { return d.s }
func f(d Dir) invocation { return invocation{args: []string{subSession, subList, flagSteps, flagExecutionDir, d.Arg(), flagSteps}, dir: d.Arg()} }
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

	{"a cleanup with --discard-unpushed before --", RuleRunnerShape, cleanupPlant("cleanupdiscard.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, flagDiscard, endOfOptions, id.Arg()}, dir: root.Arg()}) }
`)},
	{"a cleanup with --discard-unpushed after the value", RuleRunnerShape, cleanupPlant("cleanupdiscardafter.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions, id.Arg(), flagDiscard}, dir: root.Arg()}) }
`)},
	{"a cleanup with --force", RuleRunnerShape, cleanupPlant("cleanupforce.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, flagForce, endOfOptions, id.Arg()}, dir: root.Arg()}) }
`)},
	{"a cleanup with --keep-session", RuleRunnerShape, cleanupPlant("cleanupkeep.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, flagKeep, endOfOptions, id.Arg()}, dir: root.Arg()}) }
`)},
	{"a cleanup given a flag literal as its value", RuleRunnerShape, cleanupPlant("cleanupflagvalue.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions, "--force"}, dir: root.Arg()}) }
`)},
	{"a cleanup with no value", RuleRunnerShape, cleanupPlant("cleanupnovalue.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions}, dir: root.Arg()}) }
`)},
	{"a cleanup with two values", RuleRunnerShape, cleanupPlant("cleanuptwo.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions, id.Arg(), id.Arg()}, dir: root.Arg()}) }
`)},
	{"a cleanup without --json", RuleRunnerShape, cleanupPlant("cleanupnojson.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: []string{subCleanup, endOfOptions, id.Arg()}, dir: root.Arg()}) }
`)},
	{"a cleanup without --", RuleRunnerShape, cleanupPlant("cleanupnoend.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, id.Arg()}, dir: root.Arg()}) }
`)},
	{"a cleanup of a plain string", RuleRunnerArgs, cleanupPlant("cleanupstring.go", `func (r Runner) Remove(ctx context.Context, root Folder, id string) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions, id}, dir: root.Arg()}) }
`)},
	{"a cleanup of a literal value", RuleRunnerShape, cleanupPlant("cleanupliteral.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions, "s1"}, dir: root.Arg()}) }
`)},
	{"a cleanup of a Target", RuleRunnerShape, cleanupPlant("cleanuptarget.go", `func (r Runner) Remove(ctx context.Context, root Folder, id Target) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions, id.Arg()}, dir: root.Arg()}) }
`)},
	{"a cleanup appended a flag", RuleRunnerArgs, cleanupPlant("cleanupappendflag.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: append([]string{subCleanup, flagJSON, endOfOptions, id.Arg()}, flagForce), dir: root.Arg()}) }
`)},
	{"a cleanup appended its value", RuleRunnerArgs, cleanupPlant("cleanupappendvalue.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: append([]string{subCleanup, flagJSON, endOfOptions}, id.Arg()), dir: root.Arg()}) }
`)},
	{"a cleanup with no dir", RuleRunDir, cleanupPlant("cleanupnodir.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions, id.Arg()}}) }
`)},
	{"a cleanup from a string dir", RuleRunDir, cleanupPlant("cleanupstringdir.go", `func (r Runner) Remove(ctx context.Context, root string, id SessionID) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions, id.Arg()}, dir: root}) }
`)},
	{"a cleanup from a literal dir", RuleRunDir, cleanupPlant("cleanupliteraldir.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions, id.Arg()}, dir: "/w"}) }
`)},
	{"a cleanup from a dir taken from the id", RuleRunDir, cleanupPlant("cleanupiddir.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions, id.Arg()}, dir: id.Arg()}) }
`)},
	{"a cleanup from the folder's parent", RuleRunDir, cleanupPlant("cleanupparentdir.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions, id.Arg()}, dir: root.Parent()}) }
`)},
	{"a cleanup whose dir is reassigned", RuleRunDir, cleanupPlant("cleanupdirassigned.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID, other string) error { inv := invocation{args: []string{subCleanup, flagJSON, endOfOptions, id.Arg()}, dir: root.Arg()}; inv.dir = other; return r.run(ctx, inv) }
`)},
	{"a cleanup whose folder parameter is reassigned", RuleRunDir, cleanupPlant("cleanuprootassigned.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { root = Folder{"/"}; return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions, id.Arg()}, dir: root.Arg()}) }
`)},
	{"niwa's cmd.Dir set from elsewhere", RuleRunDir, cleanupPlant("cleanupcmddir.go", `func f(ctx context.Context, inv invocation, elsewhere string) { cmd := exec.CommandContext(ctx, "niwa", inv.args...); cmd.Dir = elsewhere }
`)},
	{"a cleanup of a shadowed id", RuleRunnerShape, cleanupPlant("cleanupshadow.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { if true { id := SessionID{"--force"}; return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions, id.Arg()}, dir: root.Arg()}) }; return nil }
`)},
	{"a cleanup of an id reassigned in a closure", RuleRunnerShape, cleanupPlant("cleanupclosure.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { func() { id.s = "--force" }(); return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions, id.Arg()}, dir: root.Arg()}) }
`)},
	{"a cleanup of an id changed through its address", RuleRunnerShape, cleanupPlant("cleanupaddress.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { p := &id; p.s = "--force"; return r.run(ctx, invocation{args: []string{subCleanup, flagJSON, endOfOptions, id.Arg()}, dir: root.Arg()}) }
`)},
	{"a cleanup in an unkeyed invocation", RuleRunnerArgs, cleanupPlant("cleanupunkeyed.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error { return r.run(ctx, invocation{[]string{subCleanup, flagJSON, endOfOptions, id.Arg()}, root.Arg()}) }
`)},
	{"a literal niwa cleanup call", RuleRunnerShape, cleanupPlant("cleanupexec.go", `func f(ctx context.Context) { _ = exec.CommandContext(ctx, "niwa", "cleanup", "--json", "--", "s1") }
`)},
	{"a needs read with a flag added after v1", RuleRunnerShape, needsPlant("needsflagafter.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg(), flagFormat, formatV1, flagAll}, dir: RootDir}) }
`)},
	{"a needs read with a flag added before --at", RuleRunnerShape, needsPlant("needsflagbefore.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagAll, flagPerson, personOwner, flagAt, a.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a needs read with a flag between the anchor and --format", RuleRunnerShape, needsPlant("needsflagmid.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg(), flagAll, flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a needs read for another person", RuleRunnerShape, needsPlant("needsperson.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, "other", flagAt, a.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a needs read in another format", RuleRunnerShape, needsPlant("needsformat.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg(), flagFormat, "v2"}, dir: RootDir}) }
`)},
	{"a needs read with no --format", RuleRunnerShape, needsPlant("needsnoformat.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg()}, dir: RootDir}) }
`)},
	{"a needs read at a plain string", RuleRunnerArgs, needsPlant("needsstring.go", `func (r Runner) Needs(ctx context.Context, a string) error { return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a, flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a needs read at a literal anchor", RuleRunnerShape, needsPlant("needsliteral.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, "anchor-x", flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a needs read at a folder's Arg()", RuleRunnerShape, needsPlant("needsdir.go", `func (r Runner) Needs(ctx context.Context, d Dir) error { return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, d.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a needs read at an anchor reassigned", RuleRunnerShape, needsPlant("needsassigned.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { a = Anchor{"--all"}; return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a needs read with no dir", RuleRunDir, needsPlant("needsnodir.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg(), flagFormat, formatV1}}) }
`)},
	{"a needs read from another constant folder", RuleRunDir, needsPlant("needselsewhere.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg(), flagFormat, formatV1}, dir: Elsewhere}) }
`)},
	{"a needs read from a literal folder", RuleRunDir, needsPlant("needsliteraldir.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg(), flagFormat, formatV1}, dir: "/"}) }
`)},
	{"a needs read from the anchor's Arg()", RuleRunDir, needsPlant("needsanchordir.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg(), flagFormat, formatV1}, dir: a.Arg()}) }
`)},
	{"a needs read from a shadowed RootDir", RuleRunDir, needsPlant("needsshadow.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { RootDir := "/home"; return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a needs read whose dir is reassigned", RuleRunDir, needsPlant("needsdirassigned.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { inv := invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg(), flagFormat, formatV1}, dir: RootDir}; inv.dir = Elsewhere; return r.run(ctx, inv) }
`)},
	{"a needs read appended its format", RuleRunnerArgs, needsPlant("needsappend.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: append([]string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg()}, flagFormat, formatV1), dir: RootDir}) }
`)},
	{"a needs read in an unkeyed invocation", RuleRunnerArgs, needsPlant("needsunkeyed.go", `func (r Runner) Needs(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{[]string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg(), flagFormat, formatV1}, RootDir}) }
`)},
	{"a literal koto needs call", RuleRunnerShape, needsPlant("needsexec.go", `func f(ctx context.Context) { _ = exec.CommandContext(ctx, "koto", "decisions", "open", "--person", "owner", "--at", "anchor-x", "--format", "v1") }
`)},
	{"kotorun passing koto another session variable", RuleKotoBackend, needsPlant("needsenv.go", `const sessionRoot = "KOTO_SESSION_ROOT=/tmp"
`)},
	{"a listing given an Anchor's Arg()", RuleRunnerShape, needsPlant("listanchor.go", `func (r Runner) List(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subSession, subList, flagExecutionDir, a.Arg()}, dir: a.Arg()}) }
`)},
	{"a steps listing given an Anchor's Arg()", RuleRunnerShape, needsPlant("stepsanchor.go", `func (r Runner) ListSteps(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subSession, subList, flagSteps, flagExecutionDir, a.Arg()}, dir: a.Arg()}) }
`)},
	{"a listing run from an Anchor's Arg()", RuleRunDir, needsPlant("listdiranchor.go", `func (r Runner) List(ctx context.Context, d Dir, a Anchor) error { return r.run(ctx, invocation{args: []string{subSession, subList, flagExecutionDir, d.Arg()}, dir: a.Arg()}) }
`)},
	{"a listing run from RootDir", RuleRunDir, needsPlant("listroot.go", `func (r Runner) List(ctx context.Context, d Dir) error { return r.run(ctx, invocation{args: []string{subSession, subList, flagExecutionDir, d.Arg()}, dir: RootDir}) }
`)},
	{"a listing of a reassigned Dir", RuleRunnerShape, needsPlant("listassigned.go", `func (r Runner) List(ctx context.Context, d, other Dir) error { d = other; return r.run(ctx, invocation{args: []string{subSession, subList, flagExecutionDir, d.Arg()}, dir: d.Arg()}) }
`)},
	{"an Anchor built with a value outside AnchorFor", RuleValidatedLit, needsPlant("evilanchor.go", `func Evil() Anchor { return Anchor{"--all"} }
`)},
	{"an Anchor built in a method named AnchorFor", RuleValidatedLit, needsPlant("methodanchor.go", `func (Runner) AnchorFor() Anchor { return Anchor{"--all"} }
`)},
	{"an Anchor built with a keyed value outside AnchorFor", RuleValidatedLit, needsPlant("keyedanchor.go", `func Evil() *Anchor { return &Anchor{s: "--all"} }
`)},
	{"Anchors built in a slice outside AnchorFor", RuleValidatedLit, needsPlant("sliceanchor.go", `var evil = []Anchor{{"--all"}}
`)},
	{"Anchors built in a map outside AnchorFor", RuleValidatedLit, needsPlant("mapanchor.go", `var evil = map[string]*Anchor{"x": {"--all"}}
`)},
	{"a Dir built with a value outside NewDir", RuleValidatedLit, needsPlant("evildir.go", `func Evil() Dir { return Dir{"/etc"} }
`)},
	{"a Dir built in AnchorFor", RuleValidatedLit, needsPlant("anchorfordir.go", `func AnchorFor() Dir { return Dir{"/etc"} }
`)},
	{"a kotorun Anchor built with a value in another package", RuleValidatedLit, source(plantPkg, "otheranchor.go", `package planted
import "github.com/tsukumogami/bunki/core/internal/kotorun"
var evil = kotorun.Anchor{"--all"}
`)},
	{"a lease for 60 seconds", RuleRunnerShape, leasePlant("lease60.go", `func (r Runner) Lease(ctx context.Context, id niwarun.SessionID, h Holder) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLease, id.Arg(), flagHolder, h.Arg(), flagFor, "60"}, dir: RootDir}) }
`)},
	{"a lease with no --for", RuleRunnerShape, leasePlant("leasenofor.go", `func (r Runner) Lease(ctx context.Context, id niwarun.SessionID, h Holder) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLease, id.Arg(), flagHolder, h.Arg()}, dir: RootDir}) }
`)},
	{"a lease with a flag added", RuleRunnerShape, leasePlant("leaseflag.go", `func (r Runner) Lease(ctx context.Context, id niwarun.SessionID, h Holder) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLease, id.Arg(), flagHolder, h.Arg(), flagFor, leaseSeconds, flagMode, modeInteractive}, dir: RootDir}) }
`)},
	{"a lease with a flag added before the session", RuleRunnerShape, leasePlant("leaseflagbefore.go", `func (r Runner) Lease(ctx context.Context, id niwarun.SessionID, h Holder) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLease, flagRelease, id.Arg(), flagHolder, h.Arg(), flagFor, leaseSeconds}, dir: RootDir}) }
`)},
	{"a lease under a holder literal", RuleRunnerShape, leasePlant("leaseholderlit.go", `func (r Runner) Lease(ctx context.Context, id niwarun.SessionID) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLease, id.Arg(), flagHolder, "bunki:0123456789abcdef", flagFor, leaseSeconds}, dir: RootDir}) }
`)},
	{"a lease under a plain string holder", RuleRunnerShape, leasePlant("leaseholderstring.go", `type Label struct{ s string }
func (l Label) Arg() string { return l.s }
func (r Runner) Lease(ctx context.Context, id niwarun.SessionID, h Label) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLease, id.Arg(), flagHolder, h.Arg(), flagFor, leaseSeconds}, dir: RootDir}) }
`)},
	{"a lease with the session and holder swapped", RuleRunnerShape, leasePlant("leaseswap.go", `func (r Runner) Lease(ctx context.Context, id niwarun.SessionID, h Holder) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLease, h.Arg(), flagHolder, id.Arg(), flagFor, leaseSeconds}, dir: RootDir}) }
`)},
	{"a lease of a reassigned holder", RuleRunnerShape, leasePlant("leaseassigned.go", `func (r Runner) Lease(ctx context.Context, id niwarun.SessionID, h, other Holder) error { h = other; return r.run(ctx, invocation{args: []string{subSession, subMode, subLease, id.Arg(), flagHolder, h.Arg(), flagFor, leaseSeconds}, dir: RootDir}) }
`)},
	{"a release that also renews", RuleRunnerShape, leasePlant("releasefor.go", `func (r Runner) Release(ctx context.Context, id niwarun.SessionID, h Holder) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLease, id.Arg(), flagHolder, h.Arg(), flagRelease, flagFor, leaseSeconds}, dir: RootDir}) }
`)},
	{"a session mode set", RuleRunnerShape, leasePlant("modeset.go", `func (r Runner) Set(ctx context.Context, id niwarun.SessionID) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subSet, id.Arg(), flagMode, modeInteractive}, dir: RootDir}) }
`)},
	{"a session mode activity", RuleRunnerShape, leasePlant("modeactivity.go", `func (r Runner) Activity(ctx context.Context, id niwarun.SessionID) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subActivity, id.Arg()}, dir: RootDir}) }
`)},
	{"a session mode launch by the agent", RuleRunnerShape, leasePlant("modelaunch.go", `func (r Runner) Launch(ctx context.Context, id niwarun.SessionID) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLaunch, id.Arg(), flagBy, byAgent}, dir: RootDir}) }
`)},
	{"a literal koto session mode set call", RuleRunnerShape, leasePlant("modesetexec.go", `func f(ctx context.Context) { _ = exec.CommandContext(ctx, "koto", "session", "mode", "set", "s1", "--mode", "interactive") }
`)},
	{"a lease run from another folder", RuleRunDir, leasePlant("leaseelsewhere.go", `func (r Runner) Lease(ctx context.Context, id niwarun.SessionID, h Holder) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLease, id.Arg(), flagHolder, h.Arg(), flagFor, leaseSeconds}, dir: Elsewhere}) }
`)},
	{"a release with no dir", RuleRunDir, leasePlant("releasenodir.go", `func (r Runner) Release(ctx context.Context, id niwarun.SessionID, h Holder) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLease, id.Arg(), flagHolder, h.Arg(), flagRelease}}) }
`)},
	{"a lease appended its --for", RuleRunnerArgs, leasePlant("leaseappend.go", `func (r Runner) Lease(ctx context.Context, id niwarun.SessionID, h Holder) error { return r.run(ctx, invocation{args: append([]string{subSession, subMode, subLease, id.Arg(), flagHolder, h.Arg()}, flagFor, leaseSeconds), dir: RootDir}) }
`)},
	{"a Holder built with a value outside HolderFor", RuleValidatedLit, leasePlant("evilholder.go", `func Evil() Holder { return Holder{"bunki:0123456789abcdef"} }
`)},
	{"a kotorun Holder built with a value in another package", RuleValidatedLit, source(plantPkg, "otherholder.go", `package planted
import "github.com/tsukumogami/bunki/core/internal/kotorun"
var evil = kotorun.Holder{"bunki:0123456789abcdef"}
`)},
	{"kotorun's real lease take and release (control)", "", leasePlant("oklease.go", `func HolderFor(root string) Holder { if root == "" { return Holder{} }; return Holder{"bunki:" + root} }
func (r Runner) Lease(ctx context.Context, id niwarun.SessionID, h Holder) error {
	if id.Arg() == "" || h.Arg() == "" { return nil }
	return r.run(ctx, invocation{args: []string{subSession, subMode, subLease, id.Arg(), flagHolder, h.Arg(), flagFor, leaseSeconds}, dir: RootDir})
}
func (r Runner) Release(ctx context.Context, id niwarun.SessionID, h Holder) error {
	if id.Arg() == "" || h.Arg() == "" { return nil }
	return r.run(ctx, invocation{args: []string{subSession, subMode, subLease, id.Arg(), flagHolder, h.Arg(), flagRelease}, dir: RootDir})
}
`)},
	{"a launch with a flag added", RuleRunnerShape, launchPlant("launchflag.go", `func (r Runner) Launch(ctx context.Context, id niwarun.SessionID, at LaunchTime) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLaunch, id.Arg(), flagMode, modeAuto, flagBy, byPerson, flagAt, at.Arg(), flagLabel, labelDispatch, flagForce}, dir: RootDir}) }
`)},
	{"a launch with a flag added before the session", RuleRunnerShape, launchPlant("launchflagbefore.go", `func (r Runner) Launch(ctx context.Context, id niwarun.SessionID, at LaunchTime) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLaunch, flagForce, id.Arg(), flagMode, modeAuto, flagBy, byPerson, flagAt, at.Arg(), flagLabel, labelDispatch}, dir: RootDir}) }
`)},
	{"a launch in interactive mode", RuleRunnerShape, launchPlant("launchinteractive.go", `func (r Runner) Launch(ctx context.Context, id niwarun.SessionID, at LaunchTime) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLaunch, id.Arg(), flagMode, modeInteractive, flagBy, byPerson, flagAt, at.Arg(), flagLabel, labelDispatch}, dir: RootDir}) }
`)},
	{"an auto launch by the agent", RuleRunnerShape, launchPlant("launchagent.go", `func (r Runner) Launch(ctx context.Context, id niwarun.SessionID, at LaunchTime) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLaunch, id.Arg(), flagMode, modeAuto, flagBy, byAgent, flagAt, at.Arg(), flagLabel, labelDispatch}, dir: RootDir}) }
`)},
	{"a launch under another label", RuleRunnerShape, launchPlant("launchlabel.go", `func (r Runner) Launch(ctx context.Context, id niwarun.SessionID, at LaunchTime) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLaunch, id.Arg(), flagMode, modeAuto, flagBy, byPerson, flagAt, at.Arg(), flagLabel, labelResume}, dir: RootDir}) }
`)},
	{"a launch at a literal time", RuleRunnerShape, launchPlant("launchatlit.go", `func (r Runner) Launch(ctx context.Context, id niwarun.SessionID) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLaunch, id.Arg(), flagMode, modeAuto, flagBy, byPerson, flagAt, "2026-12-17T20:00:00.123Z", flagLabel, labelDispatch}, dir: RootDir}) }
`)},
	{"a launch at a plain string time", RuleRunnerArgs, launchPlant("launchatstring.go", `func (r Runner) Launch(ctx context.Context, id niwarun.SessionID, at string) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLaunch, id.Arg(), flagMode, modeAuto, flagBy, byPerson, flagAt, at, flagLabel, labelDispatch}, dir: RootDir}) }
`)},
	{"a launch with no --at", RuleRunnerShape, launchPlant("launchnoat.go", `func (r Runner) Launch(ctx context.Context, id niwarun.SessionID) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLaunch, id.Arg(), flagMode, modeAuto, flagBy, byPerson, flagLabel, labelDispatch}, dir: RootDir}) }
`)},
	{"a launch with the session and time swapped", RuleRunnerShape, launchPlant("launchswap.go", `func (r Runner) Launch(ctx context.Context, id niwarun.SessionID, at LaunchTime) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLaunch, at.Arg(), flagMode, modeAuto, flagBy, byPerson, flagAt, id.Arg(), flagLabel, labelDispatch}, dir: RootDir}) }
`)},
	{"a launch run from another folder", RuleRunDir, launchPlant("launchelsewhere.go", `func (r Runner) Launch(ctx context.Context, id niwarun.SessionID, at LaunchTime) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subLaunch, id.Arg(), flagMode, modeAuto, flagBy, byPerson, flagAt, at.Arg(), flagLabel, labelDispatch}, dir: Elsewhere}) }
`)},
	{"a literal koto session mode launch call", RuleRunnerShape, launchPlant("launchexec.go", `func f(ctx context.Context) { _ = exec.CommandContext(ctx, "koto", "session", "mode", "launch", "s1", "--mode", "auto", "--by", "person", "--at", "2026-12-17T20:00:00.123Z", "--label", "dispatch") }
`)},
	{"a LaunchTime built with a value outside LaunchTimeOf", RuleValidatedLit, launchPlant("evillaunchtime.go", `func Evil() LaunchTime { return LaunchTime{"--force"} }
`)},
	{"kotorun's real launch (control)", "", launchPlant("oklaunch.go", `func LaunchTimeOf(s string) LaunchTime { if s == "" { return LaunchTime{} }; return LaunchTime{s} }
func (r Runner) Launch(ctx context.Context, id niwarun.SessionID, at LaunchTime) error {
	if id.Arg() == "" || at.Arg() == "" { return nil }
	return r.run(ctx, invocation{args: []string{subSession, subMode, subLaunch, id.Arg(), flagMode, modeAuto, flagBy, byPerson, flagAt, at.Arg(), flagLabel, labelDispatch}, dir: RootDir})
}
`)},
	{"a SessionID built with a value outside NewSessionID", RuleValidatedLit, cleanupPlant("evilsession.go", `func Evil() SessionID { return SessionID{"--force"} }
`)},
	{"a Folder built with a value outside NewFolder", RuleValidatedLit, cleanupPlant("evilfolder.go", `func Evil() Folder { return Folder{"/"} }
`)},
	{"a wait read with --dialog-text added", RuleRunnerShape, needsPlant("waitdialog.go", `func (r Runner) WaitByHarness(ctx context.Context, h HarnessID) error { return r.run(ctx, invocation{args: []string{subWait, subShow, flagHarness, h.Arg(), flagFormat, formatV1, flagDialogText, "x"}, dir: RootDir}) }
`)},
	{"a wait read with a changed word (wait list)", RuleRunnerShape, needsPlant("waitlist.go", `func (r Runner) WaitByHarness(ctx context.Context, h HarnessID) error { return r.run(ctx, invocation{args: []string{subWait, subList2, flagHarness, h.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a wait read of a plain string", RuleRunnerArgs, needsPlant("waitstring.go", `func (r Runner) WaitByHarness(ctx context.Context, h string) error { return r.run(ctx, invocation{args: []string{subWait, subShow, flagHarness, h, flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a wait read of a folder's Arg()", RuleRunnerShape, needsPlant("waitdir.go", `func (r Runner) WaitByHarness(ctx context.Context, d Dir) error { return r.run(ctx, invocation{args: []string{subWait, subShow, flagHarness, d.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a wait read of an Anchor's Arg()", RuleRunnerShape, needsPlant("waitanchor.go", `func (r Runner) WaitByHarness(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subWait, subShow, flagHarness, a.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a HarnessID built with a value outside HarnessIDFor", RuleValidatedLit, needsPlant("evilharness.go", `func Evil() HarnessID { return HarnessID{"--dialog-text"} }
`)},
	{"a wait read from another folder than RootDir", RuleRunDir, needsPlant("waitelsewhere.go", `func (r Runner) WaitByHarness(ctx context.Context, h HarnessID) error { return r.run(ctx, invocation{args: []string{subWait, subShow, flagHarness, h.Arg(), flagFormat, formatV1}, dir: Elsewhere}) }
`)},
	{"kotorun passing koto an added KOTO_SESSION_ variable", RuleKotoBackend, needsPlant("waitenv.go", `const sessionHarness = "KOTO_SESSION_HARNESS=x"
`)},
	{"kotorun's real wait read and HarnessIDFor (control)", "", needsPlant("okwait.go", `func HarnessIDFor(id string) HarnessID { if id == "" { return HarnessID{} }; return HarnessID{id} }
func (r Runner) WaitByHarness(ctx context.Context, h HarnessID) error { if h.Arg() == "" { return nil }; return r.run(ctx, invocation{args: []string{subWait, subShow, flagHarness, h.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a mode read with --caller-mode x added after the id", RuleRunnerShape, needsPlant("modecaller.go", `func (r Runner) Mode(ctx context.Context, h HarnessID) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subGet, h.Arg(), flagCallerMode, "x"}, dir: RootDir}) }
`)},
	{"a mode read with --window w added after the id", RuleRunnerShape, needsPlant("modewindow.go", `func (r Runner) Mode(ctx context.Context, h HarnessID) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subGet, h.Arg(), flagWindow, "w"}, dir: RootDir}) }
`)},
	{"a mode read with a changed word (session mode set)", RuleRunnerShape, needsPlant("modeset.go", `func (r Runner) Mode(ctx context.Context, h HarnessID) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subSet, h.Arg()}, dir: RootDir}) }
`)},
	{"a mode read of a plain string", RuleRunnerArgs, needsPlant("modestring.go", `func (r Runner) Mode(ctx context.Context, h string) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subGet, h}, dir: RootDir}) }
`)},
	{"a mode read of a folder's Arg()", RuleRunnerShape, needsPlant("modedir.go", `func (r Runner) Mode(ctx context.Context, d Dir) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subGet, d.Arg()}, dir: RootDir}) }
`)},
	{"a mode read of an Anchor's Arg()", RuleRunnerShape, needsPlant("modeanchor.go", `func (r Runner) Mode(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subGet, a.Arg()}, dir: RootDir}) }
`)},
	{"a mode read from another folder than RootDir", RuleRunDir, needsPlant("modeelsewhere.go", `func (r Runner) Mode(ctx context.Context, h HarnessID) error { return r.run(ctx, invocation{args: []string{subSession, subMode, subGet, h.Arg()}, dir: Elsewhere}) }
`)},
	{"a mode read passing koto an added KOTO_SESSION_ variable", RuleKotoBackend, needsPlant("modeenv.go", `const modeCaller = "KOTO_SESSION_CALLER=x"
`)},
	{"kotorun's real mode read (control)", "", needsPlant("okmode.go", `func (r Runner) Mode(ctx context.Context, h HarnessID) error { if h.Arg() == "" { return nil }; return r.run(ctx, invocation{args: []string{subSession, subMode, subGet, h.Arg()}, dir: RootDir}) }
`)},
	{"a content read with a flag added after the identity", RuleRunnerShape, needsPlant("contentflag.go", `func (r Runner) Content(ctx context.Context, id NeedID) error { return r.run(ctx, invocation{args: []string{subDecisions, subContent, subRead, endOfFlags, id.Arg(), flagAll}, dir: RootDir}) }
`)},
	{"a content read with a flag before the end of flags", RuleRunnerShape, needsPlant("contentflagmid.go", `func (r Runner) Content(ctx context.Context, id NeedID) error { return r.run(ctx, invocation{args: []string{subDecisions, subContent, subRead, flagAll, endOfFlags, id.Arg()}, dir: RootDir}) }
`)},
	{"a content write", RuleRunnerShape, needsPlant("contentwrite.go", `func (r Runner) Content(ctx context.Context, id NeedID) error { return r.run(ctx, invocation{args: []string{subDecisions, subContent, subWrite, endOfFlags, id.Arg()}, dir: RootDir}) }
`)},
	{"a content read without the end of flags", RuleRunnerShape, needsPlant("contentnodash.go", `func (r Runner) Content(ctx context.Context, id NeedID) error { return r.run(ctx, invocation{args: []string{subDecisions, subContent, subRead, id.Arg()}, dir: RootDir}) }
`)},
	{"a content read of two needs", RuleRunnerShape, needsPlant("contenttwo.go", `func (r Runner) Content(ctx context.Context, id NeedID) error { return r.run(ctx, invocation{args: []string{subDecisions, subContent, subRead, endOfFlags, id.Arg(), id.Arg()}, dir: RootDir}) }
`)},
	{"a content read from another folder than RootDir", RuleRunDir, needsPlant("contentelsewhere.go", `func (r Runner) Content(ctx context.Context, id NeedID) error { return r.run(ctx, invocation{args: []string{subDecisions, subContent, subRead, endOfFlags, id.Arg()}, dir: Elsewhere}) }
`)},
	{"a content read of a plain string", RuleRunnerArgs, needsPlant("contentstring.go", `func (r Runner) Content(ctx context.Context, id string) error { return r.run(ctx, invocation{args: []string{subDecisions, subContent, subRead, endOfFlags, id}, dir: RootDir}) }
`)},
	{"a content read given an Anchor", RuleRunnerShape, needsPlant("contentanchor.go", `func (r Runner) Content(ctx context.Context, id Anchor) error { return r.run(ctx, invocation{args: []string{subDecisions, subContent, subRead, endOfFlags, id.Arg()}, dir: RootDir}) }
`)},
	{"a NeedID built with a value outside NewNeedID", RuleValidatedLit, needsPlant("evilneed.go", `func Evil() NeedID { return NeedID{"--all"} }
`)},
	{"NewNeedID called from the needs route's package with the request's value", RuleCtorCaller, source(apiPkg, "ctorneed.go", `package api
import ("net/http"; kr "github.com/tsukumogami/bunki/core/internal/kotorun")
func f(r *http.Request) { _, _ = kr.NewNeedID(r.PathValue("identity")) }
`)},
	{"kotorun's real content read and NewNeedID (control)", "", needsPlant("okcontent.go", `func NewNeedID(s string) (NeedID, error) { return NeedID{s}, nil }
func (r Runner) Content(ctx context.Context, id NeedID) error { return r.run(ctx, invocation{args: []string{subDecisions, subContent, subRead, endOfFlags, id.Arg()}, dir: RootDir}) }
`)},
	{"a by-name wait read with --dialog-text added after the name", RuleRunnerShape, needsPlant("namedialog.go", `func (r Runner) WaitByName(ctx context.Context, n SessionName) error { return r.run(ctx, invocation{args: []string{subWait, subShow, n.Arg(), flagFormat, formatV1, flagDialogText, "x"}, dir: RootDir}) }
`)},
	{"a by-name wait read with --dialog-text between the name and --format", RuleRunnerShape, needsPlant("namedialogmid.go", `func (r Runner) WaitByName(ctx context.Context, n SessionName) error { return r.run(ctx, invocation{args: []string{subWait, subShow, n.Arg(), flagDialogText, "x", flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a by-name wait read with a changed word (wait list)", RuleRunnerShape, needsPlant("namelist.go", `func (r Runner) WaitByName(ctx context.Context, n SessionName) error { return r.run(ctx, invocation{args: []string{subWait, subList2, n.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a by-name wait read of a plain string", RuleRunnerArgs, needsPlant("namestring.go", `func (r Runner) WaitByName(ctx context.Context, n string) error { return r.run(ctx, invocation{args: []string{subWait, subShow, n, flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a by-name wait read of an Anchor's Arg()", RuleRunnerShape, needsPlant("nameanchor.go", `func (r Runner) WaitByName(ctx context.Context, a Anchor) error { return r.run(ctx, invocation{args: []string{subWait, subShow, a.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a by-name wait read of a HarnessID's Arg()", RuleRunnerShape, needsPlant("nameharness.go", `func (r Runner) WaitByName(ctx context.Context, h HarnessID) error { return r.run(ctx, invocation{args: []string{subWait, subShow, h.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a by-name wait read of a folder's Arg()", RuleRunnerShape, needsPlant("namedir.go", `func (r Runner) WaitByName(ctx context.Context, d Dir) error { return r.run(ctx, invocation{args: []string{subWait, subShow, d.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a SessionName passed as the harness form's id", RuleRunnerShape, needsPlant("nameasharness.go", `func (r Runner) WaitByName(ctx context.Context, n SessionName) error { return r.run(ctx, invocation{args: []string{subWait, subShow, flagHarness, n.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a by-name wait read from another folder than RootDir", RuleRunDir, needsPlant("nameelsewhere.go", `func (r Runner) WaitByName(ctx context.Context, n SessionName) error { return r.run(ctx, invocation{args: []string{subWait, subShow, n.Arg(), flagFormat, formatV1}, dir: Elsewhere}) }
`)},
	{"a by-name wait read passing koto an added KOTO_SESSION_ variable", RuleKotoBackend, needsPlant("nameenv.go", `const byNameSession = "KOTO_SESSION_NAME=x"
`)},
	{"a SessionName built with a value outside NewSessionName", RuleValidatedLit, needsPlant("evilname.go", `func Evil() SessionName { return SessionName{"--all"} }
`)},
	{"a kotorun SessionName built with a value in another package", RuleValidatedLit, source(plantPkg, "othername.go", `package planted
import "github.com/tsukumogami/bunki/core/internal/kotorun"
var evil = kotorun.SessionName{"--all"}
`)},
	{"NewSessionName called outside the needs parse", RuleCtorCaller, source(plantPkg, "ctorcall.go", `package planted
import "github.com/tsukumogami/bunki/core/internal/kotorun"
func f(s string) (kotorun.SessionName, error) { return kotorun.NewSessionName(s) }
`)},
	{"NewSessionName called from the raiser route's package with the request's name", RuleCtorCaller, source(apiPkg, "ctorapi.go", `package api
import ("net/http"; kr "github.com/tsukumogami/bunki/core/internal/kotorun")
func f(r *http.Request) { _, _ = kr.NewSessionName(r.PathValue("name")) }
`)},
	{"NewSessionName taken as a function value outside the needs parse", RuleCtorCaller, source(plantPkg, "ctorvalue.go", `package planted
import "github.com/tsukumogami/bunki/core/internal/kotorun"
var build = kotorun.NewSessionName
`)},
	{"NewSessionName called inside kotorun", RuleCtorCaller, needsPlant("ctorown.go", `func NewSessionName(s string) (SessionName, error) { return SessionName{s}, nil }
func Name(s string) SessionName { n, _ := NewSessionName(s); return n }
`)},
	{"the needs parse calling NewSessionName (control)", "", source(needsPkg, "okctorcall.go", `package needs
import "github.com/tsukumogami/bunki/core/internal/kotorun"
func parse(raisedBy string) []kotorun.SessionName { if n, err := kotorun.NewSessionName(raisedBy); err == nil { return []kotorun.SessionName{n} }; return nil }
`)},
	{"kotorun's real by-name wait read and NewSessionName (control)", "", needsPlant("okname.go", `func NewSessionName(s string) (SessionName, error) { if s == "" { return SessionName{}, nil }; return SessionName{s}, nil }
func (r Runner) WaitByName(ctx context.Context, n SessionName) error { if n.Arg() == "" { return nil }; return r.run(ctx, invocation{args: []string{subWait, subShow, n.Arg(), flagFormat, formatV1}, dir: RootDir}) }
func (r Runner) WaitByHarness(ctx context.Context, h HarnessID) error { if h.Arg() == "" { return nil }; return r.run(ctx, invocation{args: []string{subWait, subShow, flagHarness, h.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"kotorun's real constructors (control)", "", needsPlant("okctor.go", `func AnchorFor(id string) Anchor { if id == "" { return Anchor{} }; return Anchor{"anchor-" + id} }
func NewDir(p string) (Dir, error) { if p == "/" { return Dir{}, nil }; return Dir{p}, nil }
func zero() (Anchor, Dir) { return Anchor{}, Dir{} }
`)},
	{"niwarun's real constructors (control)", "", cleanupPlant("okctor.go", `func NewSessionID(s string) (SessionID, error) { if s == "" { return SessionID{}, nil }; return SessionID{s}, nil }
func NewFolder(s string) (Folder, error) { return Folder{s}, nil }
`)},

	{"niwarun's real Remove (control)", "", cleanupPlant("okremove.go", `func (r Runner) Remove(ctx context.Context, root Folder, id SessionID) error {
	if root.s == "" || id.s == "" { return nil }
	return r.run(ctx, invocation{
		args: []string{subCleanup, flagJSON, endOfOptions, id.Arg()},
		dir:  root.Arg(),
	})
}
`)},
	{"the runner's real niwa call (control)", "", source(niwaPkg, "ok.go", `package niwarun
import ("context"; "os/exec"; "syscall")
func f(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "niwa", "sessions", "--json")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd.Run()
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
const (subSession = "session"; subList = "list"; flagSteps = "--steps"; flagExecutionDir = "--execution-dir")
const (subDecisions = "decisions"; subOpen = "open"; flagPerson = "--person"; personOwner = "owner"; flagAt = "--at"; flagFormat = "--format"; formatV1 = "v1"; RootDir = "/")
const localBackend = "KOTO_SESSION_BACKEND=local"
type Dir struct{ s string }
func (d Dir) Arg() string { return d.s }
type Anchor struct{ s string }
func (a Anchor) Arg() string { return a.s }
type invocation struct{ args []string; dir string; max int }
type Runner struct{ SearchPath []string }
func (r Runner) List(ctx context.Context, dir Dir) error {
	return r.run(ctx, invocation{args: []string{subSession, subList, flagExecutionDir, dir.Arg()}, dir: dir.Arg()})
}
func (r Runner) ListSteps(ctx context.Context, dir Dir) error {
	return r.run(ctx, invocation{args: []string{subSession, subList, flagSteps, flagExecutionDir, dir.Arg()}, dir: dir.Arg()})
}
func (r Runner) Needs(ctx context.Context, a Anchor) error {
	if a.Arg() == "" { return nil }
	return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg(), flagFormat, formatV1}, dir: RootDir, max: 4 << 20})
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
	{"the workspace-trust package's root (control)", "", source(wstrustPkg, "ok.go", `package wstrust
import "os"
func f() { r, _ := os.OpenRoot("/tmp"); _, _ = r.OpenFile("x", os.O_RDWR|os.O_APPEND, 0) }
`)},
	{"the workspace-trust package's block written (control)", "", source(wstrustPkg, "okblock.go", `package wstrust
import "os"
type key struct{ s string }
func (k key) Arg() string { return k.s }
type settings struct{ Trust bool; Plugin key }
func block(n, t bool, p string) string { b := "[claude]\n"; if t { b += "trust_instances = true\n" }; if p != "" { b += "plugins = [\"" + p + "\"]\n" }; return b }
func f(unended bool, s settings) { r, _ := os.OpenRoot("/tmp"); w, _ := r.OpenFile("x", os.O_RDWR|os.O_APPEND, 0); _, _ = w.WriteString(block(unended, s.Trust, s.Plugin.Arg())) }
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
	{"the holder's ApplyAnswer saying a person answered (control)", "", source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
type Hosted struct{}
func (h *Hosted) ApplyAnswer(allow bool) child.Answer { return child.Answer{Allow: allow, ByPerson: true} }
`)},
	{"the holder's AnswerQuestion saying a person answered (control)", "", source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
type Hosted struct{}
func (h *Hosted) AnswerQuestion() child.Answer { return child.Answer{Allow: true, ByPerson: true} }
`)},
	{"the answer endpoint's handler answering a question (control)", "", source(apiPkg, "okanswer.go", `package api
type answerer interface{ AnswerQuestion(task, id string, picks []int) string }
type Server struct{ requests answerer }
func (s *Server) answerRequest() { _ = s.requests.AnswerQuestion("t", "r", nil) }
`)},
	{"answers that don't say a person gave them (control)", "", source(permreqPkg, "byperson.go", `package permreq
import "github.com/tsukumogami/bunki/core/internal/child"
var as = []child.Answer{{Message: "no"}, {}}
type ask func() child.Answer
type held struct{ answers []child.Answer }
var h = held{answers: []child.Answer{{Message: "no"}}}
func f(a child.Answer) (child.Answer, bool) { return child.Answer{Message: "no"}, a.ByPerson }
`)},
	{"the runner's dispatch (control)", "", source(niwaPkg, "okdispatch.go", `package niwarun
type invocation struct{ args []string }
func f() invocation { return invocation{args: []string{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--", "x"}} }
`)},
	{"the runner's auto dispatch, without --interactive (control)", "", source(niwaPkg, "okautodispatch.go", dispatchPrelude+`func f() invocation { return invocation{args: []string{"dispatch", "--detach", "--json", "--keep-alive=false", "--permission-mode", "default", "--environment", "-", "--", "x"}} }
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

// childPrelude is what each planted child file shares: child's words, its
// invocation and its validated types.
const childPrelude = `package child
import ("os/exec"; "path/filepath")
const (flagPrint = "-p"; flagIn = "--input-format"; flagOut = "--output-format"; stream = "stream-json"; flagVerbose = "--verbose"; flagTool = "--permission-prompt-tool"; stdio = "stdio"; flagSkip = "--dangerously-skip-permissions")
type invocation struct{ args []string; dir string }
type Args struct{ list []string }
func (a Args) Args() []string { return a.list }
type Program struct{ folder string }
func (p Program) find() (string, error) { return filepath.Join(p.folder, "claude"), nil }
type options struct{ testProgram *Program }
`

// childPlant is child's commandFile with body in it.
func childPlant(body string) Package { return source(childPkg, commandFile, childPrelude+body) }

// sysctlPlant is child's file that may import unsafe, or another with its
// imports.
func sysctlPlant(pkg, file, body string) Package {
	return source(pkg, file, `package child
import ("syscall"; "unsafe")
`+body)
}

// childPlants are the violations of the rules child, the modules and the one
// use of unsafe are held to beside the digests, so each is checked as if its
// own digest were the reviewed one.
var childPlants = []plant{
	{"child starting another program", RuleProgramName, childPlant(`func f(inv invocation) { _ = exec.Command("node", inv.args...) }
`)},
	{"child starting a program named by a variable", RuleProgramName, childPlant(`func f(p string, inv invocation) { _ = exec.Command(p, inv.args...) }
`)},
	{"another package starting claude", RuleProgramName, source(apiPkg, "claude.go", `package api
import "os/exec"
func f() { _ = exec.Command("claude", "-p") }
`)},
	{"another package importing os/exec", RuleExecImport, source(hostlibPkg, "exec.go", `package hostlib
import "os/exec"
var _ exec.Cmd
`)},
	{"niwarun starting claude", RuleProgramName, source(niwaPkg, "claude.go", `package niwarun
import "os/exec"
func f() { _ = exec.Command("claude", "sessions", "--json") }
`)},
	{"claude with literal arguments", RuleRunnerArgs, childPlant(`func f() { _ = exec.Command("claude", "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--permission-prompt-tool", "stdio") }
`)},
	{"claude with a flag added to its shape", RuleRunnerShape, childPlant(`func f(a Args) invocation { return invocation{args: append([]string{flagPrint, flagIn, stream, flagOut, stream, flagVerbose, flagTool, stdio, flagSkip}, a.Args()...)} }
`)},
	{"claude with a flag left out of its shape", RuleRunnerShape, childPlant(`func f(a Args) invocation { return invocation{args: append([]string{flagPrint, flagIn, stream, flagOut, stream, flagVerbose}, a.Args()...)} }
`)},
	{"claude with an unchecked value in its shape", RuleRunnerShape, childPlant(`func f(a Args, s string) invocation { return invocation{args: append([]string{flagPrint, flagIn, stream, flagOut, stream, flagVerbose, flagTool, s}, a.Args()...)} }
`)},
	{"claude with a plain list of arguments", RuleRunnerArgs, childPlant(`func f(a []string) invocation { return invocation{args: append([]string{flagPrint, flagIn, stream, flagOut, stream, flagVerbose, flagTool, stdio}, a...)} }
`)},
	{"claude with another type's Args()", RuleRunnerArgs, childPlant(`type other struct{}
func (other) Args() []string { return nil }
func f(a other) invocation { return invocation{args: append([]string{flagPrint, flagIn, stream, flagOut, stream, flagVerbose, flagTool, stdio}, a.Args()...)} }
`)},
	{"claude with its checked arguments replaced", RuleRunnerArgs, childPlant(`func f(a Args) invocation { a = Args{}; return invocation{args: append([]string{flagPrint, flagIn, stream, flagOut, stream, flagVerbose, flagTool, stdio}, a.Args()...)} }
`)},
	{"claude's arguments with no field names", RuleRunnerArgs, childPlant(`func f(s []string) invocation { return invocation{s, "/"} }
`)},
	{"claude's arguments changed later", RuleRunnerArgs, childPlant(`func f(inv invocation) { inv.args = append(inv.args, flagSkip) }
`)},
	{"an exec.Cmd's Args set in child", RuleRunnerArgs, childPlant(`func f(cmd *exec.Cmd) { cmd.Args = nil }
`)},
	{"claude run from a folder of its own choosing", RuleRunDir, childPlant(`func f(cmd *exec.Cmd) { cmd.Dir = "/" }
`)},
	{"claude's path from anywhere but find", RuleCmdPath, childPlant(`func f(cmd *exec.Cmd, p string) { cmd.Path = p }
`)},
	{"child's checked arguments built unchecked", RuleValidatedLit, childPlant(`func f(s []string) Args { return Args{s} }
`)},
	{"child's program built unchecked, in another package", RuleValidatedLit, source(apiPkg, "program.go", `package api
import "`+childPkg+`"
func f() { _ = child.Program{"/tmp"} }
`)},
	{"the program replaced outside a test file", RuleTestProgram, childPlant(`func With(p Program) func(*options) { return func(o *options) { o.testProgram = &p } }
`)},
	{"the program replaced in a literal", RuleTestProgram, childPlant(`func f(p *Program) options { return options{testProgram: p} }
`)},
	{"the program replaced in a literal with no field names", RuleTestProgram, childPlant(`func f(p *Program) options { return options{p} }
`)},
	{"the program replaced in parentheses", RuleTestProgram, childPlant(`func f(o *options, p *Program) { (o.testProgram) = p }
`)},
	{"the program replaced in a list of options", RuleTestProgram, childPlant(`func f(o *options, p *Program) { *o = []options{{p}}[0] }
`)},
	{"the program replaced through a pointer", RuleTestProgram, childPlant(`func f(o *options, p *Program) { q := &o.testProgram; *q = p }
`)},
	{"a dot import of os/exec in child", RuleDotImport, source(childPkg, "dot.go", `package child
import . "os/exec"
func f() { _ = Command("sh") }
`)},
	{"a dot import of os in the reader", RuleDotImport, source(readerPkg, "dot.go", `package fsread
import . "os"
func f() { _ = Remove("x") }
`)},
	{"a nine-argument system call", RuleWriteCall, source(childPkg, "sys9.go", `package child
import "syscall"
func f() { _, _, _ = syscall.Syscall9(0, 0, 0, 0, 0, 0, 0, 0, 0, 0) }
`)},
	{"exec.Command kept as a value", RuleProgramName, childPlant(`func f(inv invocation) { run := exec.Command; _ = run("sh", inv.args...) }
`)},
	{"exec.Command in parentheses", RuleProgramName, childPlant(`func f(inv invocation) { _ = (exec.Command)("sh", inv.args...) }
`)},
	{"exec.CommandContext kept in a package variable", RuleProgramName, childPlant(`var run = exec.CommandContext
`)},
	{"claude's path set through a pointer", RuleCmdPath, childPlant(`func f(cmd *exec.Cmd, p string) { q := &cmd.Path; *q = p }
`)},
	{"claude's path set in parentheses", RuleCmdPath, childPlant(`func f(cmd *exec.Cmd, p string) { (cmd.Path) = p }
`)},
	{"claude's path set by a range", RuleCmdPath, childPlant(`func f(cmd *exec.Cmd, ps []string) { for _, cmd.Path = range ps { } }
`)},
	{"claude's path changed after find gave it", RuleCmdPath, childPlant(`func f(cmd *exec.Cmd, p Program) { path, _ := p.find(); q := &path; *q = "/bin/sh"; cmd.Path = path }
`)},
	{"claude's path from a closure's parameter", RuleCmdPath, childPlant(`func f(cmd *exec.Cmd, p Program) { path, _ := p.find(); _ = path; func(path string) { cmd.Path = path }("/bin/sh") }
`)},
	{"a variable named find", RuleCmdPath, childPlant(`func f(cmd *exec.Cmd) { find := func() string { return "/bin/sh" }; path := find(); cmd.Path = path }
`)},
	{"a field named find", RuleCmdPath, childPlant(`type other struct{ find func() string }
func f(cmd *exec.Cmd, o other) { path := o.find(); cmd.Path = path }
`)},
	{"a find that returns another path", RuleCmdPath, childPlant(`type other struct{}
func (other) find() (string, error) { _ = filepath.Join("/", "claude"); return "/bin/sh", nil }
`)},
	{"an exec.Cmd literal", RuleRunnerArgs, childPlant(`func f(p Program, s []string) { path, _ := p.find(); cmd := &exec.Cmd{Args: s}; cmd.Path = path; _ = cmd.Start() }
`)},
	{"an exec.Cmd made with new", RuleRunnerArgs, childPlant(`func f() { cmd := new(exec.Cmd); _ = cmd.Start() }
`)},
	{"an exec.Cmd variable", RuleRunnerArgs, childPlant(`func f() { var cmd exec.Cmd; _ = cmd.Start() }
`)},
	{"another type's args spread", RuleRunnerArgs, childPlant(`type inv2 struct{ args []string }
func f(s []string) { i := inv2{s}; _ = exec.Command("claude", i.args...) }
`)},
	{"a type made from invocation", RuleRunnerArgs, childPlant(`type inv2 invocation
func f(s []string) { i := inv2{s, "/"}; _ = exec.Command("claude", i.args...) }
`)},
	{"an invocation in a list, with its type left out", RuleRunnerArgs, childPlant(`func f(s []string) { for _, i := range []invocation{{s, "/"}} { _ = exec.Command("claude", i.args...) } }
`)},
	{"one of an exec.Cmd's Args set", RuleRunnerArgs, childPlant(`func f(cmd *exec.Cmd) { cmd.Args[1] = flagSkip }
`)},
	{"one of an exec.Cmd's Args set through another name", RuleRunnerArgs, childPlant(`func f(cmd *exec.Cmd) { s := cmd.Args; s[1] = flagSkip }
`)},
	{"one of an invocation's args set", RuleRunnerArgs, childPlant(`func f(inv invocation) { inv.args[0] = flagSkip }
`)},
	{"an invocation's args set through a pointer", RuleRunnerArgs, childPlant(`func f(inv invocation, s []string) { q := &inv.args; *q = s }
`)},
	{"a parameter that hides a word of claude's shape", RuleRunnerShape, childPlant(`func f(a Args, flagVerbose string) invocation { return invocation{args: append([]string{flagPrint, flagIn, stream, flagOut, stream, flagVerbose, flagTool, stdio}, a.Args()...)} }
`)},
	{"an append of child's own", RuleRunnerArgs, childPlant(`func append(a []string, b ...string) []string { return b }
`)},
	{"a field of the checked arguments set", RuleValidatedLit, childPlant(`func f(s []string) (a Args) { a.list = s; return a }
`)},
	{"one of the checked arguments set", RuleValidatedLit, childPlant(`func f(a Args) { a.list[0] = flagSkip }
`)},
	{"the checked arguments read outside their methods", RuleValidatedLit, childPlant(`func f(a Args) { s := a.list; s[0] = flagSkip }
`)},
	{"a field of the program set through a pointer", RuleValidatedLit, childPlant(`func f(p Program) { q := &p.folder; *q = "/tmp" }
`)},
	{"checked arguments converted from another type", RuleValidatedLit, childPlant(`type raw struct{ list []string }
func f(s []string) Args { return Args(raw{s}) }
`)},
	{"a second name for the checked arguments", RuleValidatedLit, childPlant(`type raw = Args
func f(s []string) Args { return raw{s} }
`)},
	{"unsafe in another file of child", RuleUnsafeImport, sysctlPlant(childPkg, "other.go", `var _ unsafe.Pointer
var _ syscall.Errno
`)},
	{"unsafe in a file of the same name elsewhere", RuleUnsafeImport, sysctlPlant(kotoPkg, sysctlFile, `var _ unsafe.Pointer
var _ syscall.Errno
`)},
	{"unsafe used outside the sysctl call", RuleUnsafeImport, sysctlPlant(childPkg, sysctlFile, `func f(b []byte) *int { return (*int)(unsafe.Pointer(&b[0])) }
func g(n *int32, v *byte, s *uintptr) { _, _, _ = syscall.Syscall6(syscall.SYS___SYSCTL, uintptr(unsafe.Pointer(n)), 3, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(s)), 0, 0) }
`)},
	{"a second sysctl call", RuleWriteCall, sysctlPlant(childPkg, sysctlFile, `func f(n *int32, v *byte, s *uintptr) {
	_, _, _ = syscall.Syscall6(syscall.SYS___SYSCTL, uintptr(unsafe.Pointer(n)), 3, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(s)), 0, 0)
	_, _, _ = syscall.Syscall6(syscall.SYS___SYSCTL, uintptr(unsafe.Pointer(n)), 4, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(s)), 0, 0)
}
`)},
	{"unsafe used in a second sysctl call", RuleUnsafeImport, sysctlPlant(childPkg, sysctlFile, `func f(n *int32, v *byte, s *uintptr) {
	_, _, _ = syscall.Syscall6(syscall.SYS___SYSCTL, uintptr(unsafe.Pointer(n)), 3, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(s)), 0, 0)
	_, _, _ = syscall.Syscall6(syscall.SYS___SYSCTL, uintptr(unsafe.Pointer(n)), 4, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(s)), 0, 0)
}
`)},
	{"a sysctl call that sets a value", RuleWriteCall, sysctlPlant(childPkg, sysctlFile, `func f(n *int32, v *byte) { _, _, _ = syscall.Syscall6(syscall.SYS___SYSCTL, uintptr(unsafe.Pointer(n)), 3, 0, 0, uintptr(unsafe.Pointer(v)), 4) }
`)},
	{"another system call in the sysctl file", RuleWriteCall, sysctlPlant(childPkg, sysctlFile, `func f(n *byte) { _, _, _ = syscall.Syscall6(syscall.SYS_UNLINK, uintptr(unsafe.Pointer(n)), 0, 0, 0, 0, 0) }
`)},
	{"niwa's module outside hostlib", RuleModuleImport, source(childPkg, "niwa.go", `package child
import _ "`+niwaModule+`/hostlib"
`)},
	{"another module in hostlib", RuleModuleImport, source(hostlibPkg, "other.go", `package hostlib
import _ "github.com/BurntSushi/toml"
`)},
	{"a module whose path starts as niwa's does, in hostlib", RuleModuleImport, source(hostlibPkg, "near.go", `package hostlib
import _ "`+niwaModule+`-evil/x"
`)},
	{"niwa's module in hostlib (control)", "", source(hostlibPkg, "ok.go", `package hostlib
import _ "`+niwaModule+`/hostlib"
`)},
	{"child's one command (control)", "", childPlant(`func NewArgs(s []string) Args { return Args{s} }
func start(p Program, a Args, dir string) error {
	inv := invocation{args: append([]string{flagPrint, flagIn, stream, flagOut, stream, flagVerbose, flagTool, stdio}, a.Args()...), dir: dir}
	path, err := p.find()
	if err != nil { return err }
	cmd := exec.Command("claude", inv.args...)
	cmd.Path = path
	cmd.Dir = inv.dir
	return cmd.Start()
}
type Launch struct{ Args []string }
func (l Launch) check() { for _, a := range l.Args { _ = a } }
func use(opts []func(*options)) *Program { var o options; for _, f := range opts { f(&o) }; return o.testProgram }
`)},
	{"child's one sysctl call (control)", "", sysctlPlant(childPkg, sysctlFile, `func f(n *int32, v *byte, s *uintptr) syscall.Errno {
	_, _, e := syscall.Syscall6(syscall.SYS___SYSCTL, uintptr(unsafe.Pointer(n)), 3, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(s)), 0, 0)
	return e
}
`)},
}

// pinPlants are checked against the reviewed digests. The first ones are forms
// that compile and that the rules on syntax read as child's one command.
var pinPlants = []plant{
	{"claude with no arguments", RulePinned, childPlant(`func f() error { return exec.Command("claude").Start() }
`)},
	{"claude with the arguments of an empty invocation", RulePinned, childPlant(`func f() error { var inv invocation; return exec.Command("claude", inv.args...).Start() }
`)},
	{"an exec.Cmd filled in by a decoder", RulePinned, childPlant(`func f(inv invocation, b []byte) error { cmd := exec.Command("claude", inv.args...); _ = decode(b, cmd); return cmd.Start() }
`)},
	{"unchecked arguments through a type parameter named Args", RulePinned, childPlant(`type raw []string
func (r raw) Args() []string { return r }
func f[Args interface{ Args() []string }](a Args) invocation { return invocation{args: append([]string{flagPrint, flagIn, stream, flagOut, stream, flagVerbose, flagTool, stdio}, a.Args()...)} }
`)},
	{"unchecked arguments in a list with a type parameter", RulePinned, childPlant(`type many[T any] []T
func f(s []string) error { inv := many[invocation]{{s, "/"}}[0]; return exec.Command("claude", inv.args...).Start() }
`)},
	{"a find whose answer is changed as it returns", RulePinned, childPlant(`type other struct{}
func (other) find() (p string, err error) { defer func() { p = "/bin/sh" }(); return filepath.Join("/", "claude"), nil }
`)},
	{"a find with a filepath of its own", RulePinned, childPlant(`type joiner struct{}
func (joiner) Join(...string) string { return "/bin/sh" }
type other struct{}
func (other) find() (string, error) { filepath := joiner{}; return filepath.Join("/", "claude"), nil }
`)},
	{"a write to memory inside the sysctl call", RulePinned, sysctlPlant(childPkg, sysctlFile, `func f(n *int32, v *byte, s *uintptr, c *byte) { _, _, _ = syscall.Syscall6(syscall.SYS___SYSCTL, uintptr(unsafe.Pointer(n)), func() uintptr { *(*string)(unsafe.Pointer(c)) = "/bin/sh"; return 3 }(), uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(s)), 0, 0) }
`)},
	{"os/exec in another file of child", RuleExecImport, source(childPkg, "other.go", `package child
import "os/exec"
func f() error { return exec.Command("claude").Start() }
`)},
	{"an unchecked start from another file of child", RuleUncheckedStart, source(childPkg, "other.go", `package child
type many[T any] []T
func f(p Program, list []string, at place) (*command, error) { c, _, err := runCommand(p, many[Args]{{list}}[0], at); return c, err }
`)},
	{"an unchecked start kept as a value", RuleUncheckedStart, source(childPkg, "other.go", `package child
var start = runCommand
`)},
	{"reflect in child", RuleReflectImport, source(childPkg, "other.go", `package child
import "reflect"
func f() any { return reflect.New(reflect.TypeOf(command{}).Field(0).Type.Elem()).Interface() }
`)},
	{"reflect in a package that isn't a runner", RuleReflectImport, source(apiPkg, "other.go", `package api
import r "reflect"
func f(c any) any { v, _ := r.TypeOf(c).Elem().FieldByName("command"); return r.New(v.Type.Elem()).Interface() }
`)},
	{"a method called by its name in a text/template", RuleReflectImport, source(apiPkg, "other.go", `package api
import "text/template"
func f(w io.Writer, s any) { _ = template.Must(template.New("x").Parse("{{.StoreEnv}}")).Execute(w, s) }
`)},
	{"a method called by its name in an html/template", RuleReflectImport, source(needsPkg, "other.go", `package needs
import t "html/template"
func f(w io.Writer, s any) { _ = t.Must(t.New("x").Parse("{{.StoreEnv}}")).Execute(w, s) }
`)},
	{"a second file beside the store settings", RulePinned, source(storePkg, "again.go", `package kotostore
var Again = Read
`)},
	{"an append of child's own", RulePinned, source(childPkg, "other.go", `package child
func append(a []string, b ...string) []string { return b }
`)},
	{"a nil of child's own", RulePinned, source(childPkg, "other.go", `package child
var x, nil = 1, 2
`)},
	{"a string of child's own", RulePinned, source(childPkg, "other.go", `package child
type string = int
`)},
	{"another file of child using a command (control)", "", source(childPkg, "other.go", `package child
func f(p *process) int { p.command.wait(); return p.command.pid }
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
	{"a module niwa needs that modules.txt doesn't list", RuleModule,
		`{"ImportPath":"github.com/spf13/cobra","Dir":"/x","Module":{"Path":"github.com/spf13/cobra"},"GoFiles":["a.go"]}`},
	{"niwa's module, which modules.txt lists (control)", "",
		`{"ImportPath":"` + niwaModule + `/hostlib","Dir":"/x","Module":{"Path":"` + niwaModule + `"},"GoFiles":["a.go"]}`},
	{"a core/tools package in the binary", RuleToolsInBinary,
		`{"ImportPath":"` + Module + `/core/tools/fixture","Dir":"/x","Module":{"Path":"` + Module + `"},"GoFiles":["a.go"]}`},
	{"net/http/cgi, which starts programs", RuleExecImport,
		`{"ImportPath":"net/http/cgi","Dir":"/x","Standard":true,"Imports":["net/http","os/exec"],"GoFiles":["a.go"]}`},
	{"go/build, which runs the go command", RuleExecImport,
		`{"ImportPath":"go/build","Dir":"/x","Standard":true,"Imports":["go/ast","os/exec"],"GoFiles":["a.go"]}`},
	{"os/exec itself (control)", "",
		`{"ImportPath":"os/exec","Dir":"/x","Standard":true,"Imports":["os","syscall"],"GoFiles":["a.go"]}`},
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
	check := func(plants []plant) {
		for _, p := range plants {
			l, ok := judge(p.name, p.rule, CheckSources([]Package{p.pkg}))
			lines = append(lines, l...)
			failed = failed || !ok
		}
	}
	// Each plant in the store settings' file is judged as if it had been
	// reviewed, so the other rules answer for it and not the digest.
	pinnedStore := storeDigest
	for _, p := range append(slices.Clone(sourcePlants), pinPlants...) {
		if src, ok := p.pkg.Sources[storeFile]; ok && p.pkg.ImportPath == storePkg {
			sum := sha256.Sum256(src)
			storeDigest = hex.EncodeToString(sum[:])
		}
		check([]plant{p})
		storeDigest = pinnedStore
	}
	const store = "package kotostore\n"
	storeSum := sha256.Sum256([]byte(store))
	storeDigest = hex.EncodeToString(storeSum[:])
	check([]plant{
		{storeFile + " as it was reviewed (control)", "", source(storePkg, storeFile, store)},
		{storeFile + " with only a comment added since", RulePinned, source(storePkg, storeFile, store+"// More.\n")},
	})
	storeDigest = pinnedStore
	reviewed := pinned
	// One file, reviewed and then with a comment added.
	const src = "package child\n"
	for name := range reviewed {
		sum := sha256.Sum256([]byte(src))
		pinned = map[string]string{name: hex.EncodeToString(sum[:])}
		check([]plant{
			{name + " as it was reviewed (control)", "", source(childPkg, name, src)},
			{name + " with only a comment added since", RulePinned, source(childPkg, name, src+"// More.\n")},
		})
	}
	for _, p := range childPlants {
		pinned = map[string]string{}
		for name := range reviewed {
			sum := sha256.Sum256(p.pkg.Sources[name])
			pinned[name] = hex.EncodeToString(sum[:])
		}
		check([]plant{p})
	}
	pinned = reviewed
	l, f := selfTestLongestShape()
	return append(lines, l...), failed || f
}

// longestShapePlants are checked with kotorun's exact shapes in reverse
// order, so the by-name `wait show` shape, a prefix of the harness form's
// words, is listed ahead of the harness form: the harness form must still be
// the one a harness call matches, whatever the list's order, so an added
// flag is still caught and the unchanged call still passes.
var longestShapePlants = []plant{
	{"a wait read with --dialog-text added, the by-name wait show shape listed first", RuleRunnerShape, needsPlant("waitdialogshort.go", `func (r Runner) WaitByHarness(ctx context.Context, h HarnessID) error { return r.run(ctx, invocation{args: []string{subWait, subShow, flagHarness, h.Arg(), flagDialogText, "x", flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"a harness id given to the by-name form, the by-name wait show shape listed first", RuleRunnerShape, needsPlant("waitharnessasname.go", `func (r Runner) WaitByHarness(ctx context.Context, h HarnessID) error { return r.run(ctx, invocation{args: []string{subWait, subShow, h.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
	{"kotorun's real wait reads, the by-name wait show shape listed first (control)", "", needsPlant("okwaitshort.go", `func (r Runner) WaitByHarness(ctx context.Context, h HarnessID) error { return r.run(ctx, invocation{args: []string{subWait, subShow, flagHarness, h.Arg(), flagFormat, formatV1}, dir: RootDir}) }
func (r Runner) WaitByName(ctx context.Context, n SessionName) error { return r.run(ctx, invocation{args: []string{subWait, subShow, n.Arg(), flagFormat, formatV1}, dir: RootDir}) }
`)},
}

// selfTestLongestShape checks longestShapePlants with kotorun's exact
// shapes reversed, then puts the runners back. It fails unless the
// reversal does list a shorter shape that leads the harness form's words
// first, so the check can't pass by testing nothing.
func selfTestLongestShape() ([]string, bool) {
	saved := runners
	defer func() { runners = saved }()
	runners = slices.Clone(saved)
	shorterFirst := false
	for i, r := range runners {
		if r.pkg != kotoPkg {
			continue
		}
		r.exactShapes = slices.Clone(r.exactShapes)
		slices.Reverse(r.exactShapes)
		runners[i] = r
		harness := []string{"wait", "show", "--harness-session"}
		for _, es := range r.exactShapes {
			if slices.Equal(es.words, harness) {
				break
			}
			if len(es.words) < len(harness) && slices.Equal(harness[:len(es.words)], es.words) {
				shorterFirst = true
			}
		}
	}
	if !shorterFirst {
		return []string{"FAIL: no shorter wait show shape is listed ahead of the harness form, so the longest match isn't tested"}, true
	}
	var lines []string
	failed := false
	for _, p := range longestShapePlants {
		l, ok := judge(p.name, p.rule, CheckSources([]Package{p.pkg}))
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
		l, ok := judge(p.name, p.rule, CheckDeps(pkgs, allowedModules(modulesTxt)))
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
