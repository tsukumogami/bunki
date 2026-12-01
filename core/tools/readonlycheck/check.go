package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Module is this repository's module path.
const Module = "github.com/tsukumogami/bunki"

// Package paths inside the module the rules single out.
const (
	runnerPkg = Module + "/core/internal/niwarun"
	readerPkg = Module + "/core/internal/fsread"
	toolsPkg  = Module + "/core/tools"
)

// Rule names, as printed in every violation.
const (
	RuleWriteCall      = "write-call"
	RuleNetworkClient  = "network-client"
	RuleOpenFlags      = "open-flags"
	RuleProgramName    = "program-name"
	RuleExecImport     = "exec-import"
	RuleSyscallImport  = "syscall-import"
	RuleUnsafeImport   = "unsafe-import"
	RuleCgo            = "cgo"
	RuleAssembly       = "assembly"
	RuleNolint         = "nolint"
	RuleLinkname       = "linkname"
	RuleModule         = "module-allowlist"
	RuleToolsInBinary  = "tools-in-binary"
	RuleUnparsableFile = "unparsable"
)

// Violation is one broken rule at one place.
type Violation struct {
	Rule string
	Pos  string
	Msg  string
}

func (v Violation) String() string { return fmt.Sprintf("%s: %s: %s", v.Pos, v.Rule, v.Msg) }

// Package is what the checks need to know about one package the binary is
// built from: what `go list -deps -json` reports, plus the source of its Go
// files.
type Package struct {
	ImportPath string
	Dir        string
	Standard   bool
	Module     string // module path; empty for the standard library
	GoFiles    []string
	CgoFiles   []string
	SFiles     []string
	Sources    map[string][]byte // file name -> source, for GoFiles and CgoFiles
}

// banned lists, per import path, the functions and variables bunki-core may
// never use, and the rule each breaks.
var banned = map[string]map[string]string{
	"os": set(RuleWriteCall,
		"Create", "CreateTemp", "WriteFile", "Mkdir", "MkdirAll", "MkdirTemp", "Remove", "RemoveAll",
		"Rename", "Link", "Symlink", "Chmod", "Chown", "Lchown", "Chtimes", "Truncate", "Setenv",
		"Unsetenv", "Clearenv", "Chdir", "StartProcess", "NewFile", "Pipe", "CopyFS"),
	"syscall": set(RuleWriteCall,
		"Exec", "ForkExec", "StartProcess", "Creat", "Unlink", "Unlinkat", "Rmdir", "Mkdir", "Mkdirat",
		"Rename", "Renameat", "Link", "Symlink", "Chmod", "Fchmod", "Chown", "Fchown", "Lchown",
		"Truncate", "Ftruncate", "Write", "Pwrite", "Setenv", "Unsetenv", "Clearenv", "Chdir",
		"Syscall", "Syscall6", "RawSyscall", "RawSyscall6"),
	"io/ioutil": set(RuleWriteCall, "WriteFile", "TempFile", "TempDir"),
	"net": set(RuleNetworkClient,
		"Dial", "DialTimeout", "DialTCP", "DialUDP", "DialIP", "DialUnix", "Dialer"),
	"net/http": set(RuleNetworkClient,
		"Get", "Head", "Post", "PostForm", "Client", "DefaultClient", "Transport", "DefaultTransport"),
}

// readOnlyFlags are the only flags an os.OpenFile call may combine.
var readOnlyFlags = map[string]bool{
	"os.O_RDONLY":         true,
	"syscall.O_RDONLY":    true,
	"syscall.O_NOFOLLOW":  true,
	"syscall.O_NONBLOCK":  true,
	"syscall.O_CLOEXEC":   true,
	"syscall.O_NOCTTY":    true,
	"syscall.O_DIRECTORY": true,
}

func set(rule string, names ...string) map[string]string {
	m := make(map[string]string, len(names))
	for _, n := range names {
		m[n] = rule
	}
	return m
}

// CheckDeps checks the module allowlist: the binary may be built from the
// standard library and this module only, and from no package under
// core/tools.
func CheckDeps(pkgs []Package) []Violation {
	var out []Violation
	for _, p := range pkgs {
		switch {
		case p.Standard:
		case p.Module != Module:
			mod := p.Module
			if mod == "" {
				mod = "(no module)"
			}
			out = append(out, Violation{RuleModule, p.ImportPath,
				"module " + mod + " isn't on the allowlist (the standard library and " + Module + ")"})
		case p.ImportPath == toolsPkg || strings.HasPrefix(p.ImportPath, toolsPkg+"/"):
			out = append(out, Violation{RuleToolsInBinary, p.ImportPath,
				"test tooling under core/tools is in the binary's dependencies"})
		}
	}
	return out
}

// CheckSources runs the source rules over this module's packages.
func CheckSources(pkgs []Package) []Violation {
	var out []Violation
	for _, p := range pkgs {
		if p.Standard || p.Module != Module {
			continue
		}
		for _, f := range p.CgoFiles {
			out = append(out, Violation{RuleCgo, p.ImportPath + "/" + f, "cgo files aren't allowed"})
		}
		for _, f := range p.SFiles {
			out = append(out, Violation{RuleAssembly, p.ImportPath + "/" + f, "assembly files aren't allowed"})
		}
		names := make([]string, 0, len(p.Sources))
		for name := range p.Sources {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			out = append(out, checkFile(p.ImportPath, name, p.Sources[name])...)
		}
	}
	return out
}

func checkFile(pkgPath, name string, src []byte) []Violation {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path.Join(pkgPath, name), src, parser.ParseComments)
	if err != nil {
		return []Violation{{RuleUnparsableFile, path.Join(pkgPath, name), err.Error()}}
	}
	c := fileChecker{fset: fset, imports: map[string]string{}}

	for _, group := range file.Comments {
		for _, cm := range group.List {
			text := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(cm.Text, "//"), "/*"))
			switch {
			case strings.HasPrefix(text, "nolint"):
				c.add(RuleNolint, cm.Pos(), "a //nolint comment would hide a lint finding")
			case strings.HasPrefix(cm.Text, "//go:linkname"):
				c.add(RuleLinkname, cm.Pos(), "//go:linkname reaches around the import rules")
			}
		}
	}

	for _, imp := range file.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		local := path.Base(p)
		if imp.Name != nil {
			local = imp.Name.Name
		}
		c.imports[local] = p
		switch {
		case p == "C":
			c.add(RuleCgo, imp.Pos(), `import "C" is cgo`)
		case p == "unsafe" || p == "plugin":
			c.add(RuleUnsafeImport, imp.Pos(), "package "+p+" isn't allowed")
		case p == "os/exec" && pkgPath != runnerPkg:
			c.add(RuleExecImport, imp.Pos(), "os/exec is imported outside "+runnerPkg)
		case (p == "syscall" || strings.HasPrefix(p, "golang.org/x/sys")) && pkgPath != runnerPkg && pkgPath != readerPkg:
			c.add(RuleSyscallImport, imp.Pos(), p+" is imported outside the runner and the file reader")
		}
	}

	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			c.selector(n)
		case *ast.CallExpr:
			c.call(n)
		}
		return true
	})
	return c.out
}

type fileChecker struct {
	fset    *token.FileSet
	imports map[string]string // local name -> import path
	out     []Violation
}

func (c *fileChecker) add(rule string, pos token.Pos, msg string) {
	p := c.fset.Position(pos)
	c.out = append(c.out, Violation{rule, fmt.Sprintf("%s:%d", p.Filename, p.Line), msg})
}

// qualified returns the import path and name of a pkg.Name expression.
func (c *fileChecker) qualified(e ast.Expr) (string, string, bool) {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return "", "", false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", "", false
	}
	p, ok := c.imports[id.Name]
	if !ok {
		return "", "", false
	}
	return p, sel.Sel.Name, true
}

func (c *fileChecker) selector(sel *ast.SelectorExpr) {
	p, name, ok := c.qualified(sel)
	if !ok {
		return
	}
	if rule, ok := banned[p][name]; ok {
		c.add(rule, sel.Pos(), p+"."+name+" is banned in bunki-core")
	}
}

func (c *fileChecker) call(call *ast.CallExpr) {
	p, name, ok := c.qualified(call.Fun)
	if !ok {
		return
	}
	switch {
	case p == "os" && name == "OpenFile":
		if len(call.Args) < 2 || !c.readOnly(call.Args[1]) {
			c.add(RuleOpenFlags, call.Pos(), "os.OpenFile flags must combine read-only constants only")
		}
	case p == "os/exec" && (name == "Command" || name == "LookPath"):
		c.program(call, 0)
	case p == "os/exec" && name == "CommandContext":
		c.program(call, 1)
	}
}

// program checks that argument i of an exec call is the literal "niwa".
func (c *fileChecker) program(call *ast.CallExpr, i int) {
	if len(call.Args) <= i {
		c.add(RuleProgramName, call.Pos(), "exec call without a program name")
		return
	}
	lit, ok := call.Args[i].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING || lit.Value != `"niwa"` {
		c.add(RuleProgramName, call.Pos(), "the program must be the literal \"niwa\"")
	}
}

// readOnly reports whether e is read-only flag constants joined by |.
func (c *fileChecker) readOnly(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return c.readOnly(e.X)
	case *ast.BinaryExpr:
		return e.Op == token.OR && c.readOnly(e.X) && c.readOnly(e.Y)
	default:
		p, name, ok := c.qualified(e)
		return ok && readOnlyFlags[path.Base(p)+"."+name]
	}
}
