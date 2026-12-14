package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Module is this repository's module path.
const Module = "github.com/tsukumogami/bunki"

// Package paths inside the module the rules single out.
const (
	runnerPkg  = Module + "/core/internal/niwarun"
	readerPkg  = Module + "/core/internal/fsread"
	appdataPkg = Module + "/core/internal/appdata"
	hookPkg    = Module + "/core/internal/hookclient"
	apiPkg     = Module + "/core/internal/api"
	toolsPkg   = Module + "/core/tools"
)

// Rule names, as printed in every violation.
const (
	RuleWriteCall      = "write-call"
	RuleNetworkClient  = "network-client"
	RuleOpenFlags      = "open-flags"
	RuleProgramName    = "program-name"
	RuleNiwaArgs       = "niwa-args"
	RuleNiwaShape      = "niwa-shape"
	RuleRootHandle     = "root-handle"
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
	RuleHookDial       = "hook-dial"
	RuleUnixListen     = "unix-listen"
	RulePermAnswer     = "perm-answer"
	RuleTestEnv        = "test-env"
)

// The one outbound connection bunki-core's binary makes: the permission
// hook's dial of the hook socket, by its fixed name, relative to the data
// directory the hook command changed to.
const (
	hookDialFunc    = "DialTimeout"
	hookDialNetwork = "unix"
	hookSocketName  = "hook.sock"
)

// answerMethod is the method that answers a permission request, and
// answerHandler the one function that may refer to it: the answer
// endpoint's handler in core/internal/api, which runs on a person's click.
const (
	answerMethod  = "ApplyAnswer"
	answerHandler = "answerRequest"
)

// tcpNetworks are the networks a listen outside the data-directory package
// may name: bunki-core's loopback page server.
var tcpNetworks = map[string]bool{"tcp": true, "tcp4": true, "tcp6": true}

// otherListens are the net functions that listen or wrap a listener in ways
// the listen rule can't see the network of; bunki-core uses none.
var otherListens = map[string]bool{
	"ListenUnix": true, "ListenUnixgram": true, "ListenPacket": true, "ListenConfig": true,
	"ListenTCP": true, "ListenUDP": true, "ListenIP": true, "ListenMulticastUDP": true,
	"FileListener": true, "FileConn": true, "FilePacketConn": true,
}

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

// appdataWrites are the write calls the data-directory package may make:
// creating its one directory and setting its mode. Every other write it makes
// goes through its os.Root handle.
var appdataWrites = map[string]bool{"os.Mkdir": true, "os.Chmod": true}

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
		consts := packageConsts(p, names)
		dials := 0
		for _, name := range names {
			vs, n := checkFile(p.ImportPath, name, p.Sources[name], consts)
			out = append(out, vs...)
			dials += n
		}
		if dials > 1 {
			out = append(out, Violation{RuleHookDial, p.ImportPath,
				fmt.Sprintf("%d dials of the hook socket; the hook makes one", dials)})
		}
	}
	return out
}

// allowedShapes are the niwa commands bunki-core may run, as the leading
// constant words of an argument list. Every args value in the runner, and
// every literal argument list an exec call passes niwa, must start with one
// of them. The validated values that follow are held to their shape at run
// time by the strace test.
var allowedShapes = [][]string{
	{"sessions", "--json"},
	{"workspace", "list", "--json"},
	{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default", "--environment", "-"},
	{"retask", "--json"},
	{"workspace", "make", "--json"},
	{"workspace", "retry", "--json"},
	{"lineage", "list", "--json"},
}

// packageConsts returns the package-level constants declared in p's files,
// each with its value when that's a string literal and "" otherwise.
func packageConsts(p Package, names []string) map[string]string {
	consts := map[string]string{}
	for _, name := range names {
		file, err := parser.ParseFile(token.NewFileSet(), name, p.Sources[name], 0)
		if err != nil {
			continue
		}
		for _, d := range file.Decls {
			gen, ok := d.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, id := range vs.Names {
					consts[id.Name] = ""
					if i < len(vs.Values) {
						if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
							if v, err := strconv.Unquote(lit.Value); err == nil {
								consts[id.Name] = v
							}
						}
					}
				}
			}
		}
	}
	return consts
}

// checkFile checks one file and returns its violations and how many
// allowed dials of the hook socket it makes.
func checkFile(pkgPath, name string, src []byte, consts map[string]string) ([]Violation, int) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path.Join(pkgPath, name), src, parser.ParseComments)
	if err != nil {
		return []Violation{{RuleUnparsableFile, path.Join(pkgPath, name), err.Error()}}, 0
	}
	c := fileChecker{fset: fset, imports: map[string]string{}, pkg: pkgPath, consts: consts, allowed: map[token.Pos]bool{}}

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
		case (p == "syscall" || strings.HasPrefix(p, "golang.org/x/sys")) && pkgPath != runnerPkg && pkgPath != readerPkg && pkgPath != appdataPkg:
			c.add(RuleSyscallImport, imp.Pos(), p+" is imported outside the runner, the file reader and the data directory")
		}
	}

	for _, decl := range file.Decls {
		c.fn = ""
		if fd, ok := decl.(*ast.FuncDecl); ok {
			c.fn = fd.Name.Name
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				c.selector(n)
				c.answer(n)
			case *ast.CallExpr:
				c.call(n)
			case *ast.KeyValueExpr:
				c.argsField(n)
			case *ast.AssignStmt:
				c.assign(n)
			case *ast.BasicLit:
				c.testEnv(n)
			}
			return true
		})
	}
	return c.out, c.dials
}

type fileChecker struct {
	fset    *token.FileSet
	imports map[string]string  // local name -> import path
	pkg     string             // the file's import path
	consts  map[string]string  // the package's package-level constants and their string values
	fn      string             // the function declaration being checked; "" outside one
	allowed map[token.Pos]bool // selectors of the allowed hook dial, which the banned list doesn't report
	dials   int                // allowed hook dials in the file
	out     []Violation
}

// testEnvPrefix starts the names of the environment variables only a test
// build of bunki-core reads, such as BUNKI_TEST_STANDING_SECONDS.
const testEnvPrefix = "BUNKI_TEST_"

// testEnv reports a string literal naming a test-only environment variable:
// only a test file, which the binary isn't built from, may read one, so the
// release binary can't be told to behave as a test build does.
func (c *fileChecker) testEnv(lit *ast.BasicLit) {
	if lit.Kind != token.STRING {
		return
	}
	v, err := strconv.Unquote(lit.Value)
	if err != nil || !strings.HasPrefix(v, testEnvPrefix) {
		return
	}
	c.add(RuleTestEnv, lit.Pos(), fmt.Sprintf("%q names a test-only environment variable; only a test file may read one", v))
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
		if c.pkg == appdataPkg && appdataWrites[p+"."+name] {
			return
		}
		if c.allowed[sel.Pos()] {
			return
		}
		c.add(rule, sel.Pos(), p+"."+name+" is banned in bunki-core")
	}
	if p == "os" && (name == "OpenRoot" || name == "Root" || name == "OpenInRoot") && c.pkg != appdataPkg {
		c.add(RuleRootHandle, sel.Pos(), "os."+name+" gives a handle that can write; only "+appdataPkg+" may hold one")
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
		c.niwaArgs(call, 2)
	case p == "net" && banned["net"][name] != "":
		c.dial(call, name)
	case p == "net" && name == "Listen":
		c.listen(call)
	case p == "net" && otherListens[name]:
		c.add(RuleUnixListen, call.Pos(), "net."+name+" isn't allowed; bunki-core listens only through net.Listen")
	}
	if p == "os/exec" && name == "Command" {
		c.niwaArgs(call, 1)
	}
}

// dial checks a net dial: the one allowed is the hook's
// net.DialTimeout("unix", "hook.sock", ...) in core/internal/hookclient.
// That one isn't reported as a network client; any other dial in the hook
// package is reported as a hook dial too.
func (c *fileChecker) dial(call *ast.CallExpr, name string) {
	if c.pkg != hookPkg {
		return
	}
	if name == hookDialFunc && len(call.Args) == 3 {
		network, okN := c.constWord(call.Args[0])
		addr, okA := c.constWord(call.Args[1])
		if okN && okA && network == hookDialNetwork && addr == hookSocketName {
			c.allowed[call.Fun.Pos()] = true
			c.dials++
			return
		}
	}
	c.add(RuleHookDial, call.Pos(), `the hook dials only net.DialTimeout("unix", "hook.sock", ...)`)
}

// listen checks a net.Listen: a TCP listen may be anywhere, and a unix
// listen only in the data-directory package, which binds the hook socket.
func (c *fileChecker) listen(call *ast.CallExpr) {
	if len(call.Args) < 1 {
		return
	}
	network, ok := c.constWord(call.Args[0])
	switch {
	case ok && tcpNetworks[network]:
	case ok && network == "unix" && c.pkg == appdataPkg:
	default:
		c.add(RuleUnixListen, call.Pos(), "only "+appdataPkg+" may listen on a unix socket, and nothing may listen on a network it can't name")
	}
}

// answer reports a reference to the method that answers a permission
// request anywhere but the answer endpoint's handler.
func (c *fileChecker) answer(sel *ast.SelectorExpr) {
	if sel.Sel.Name != answerMethod {
		return
	}
	if c.pkg == apiPkg && c.fn == answerHandler {
		return
	}
	c.add(RulePermAnswer, sel.Pos(), answerMethod+" answers a permission request; only "+apiPkg+"'s "+answerHandler+" may call it")
}

// niwaArgs checks the arguments an exec call passes niwa, from index i on:
// each is a string literal, or the whole list is an invocation's args field
// spread with "...", which argsField holds to constants and validated values.
func (c *fileChecker) niwaArgs(call *ast.CallExpr, i int) {
	if len(call.Args) <= i {
		return
	}
	if call.Ellipsis.IsValid() {
		sel, ok := call.Args[len(call.Args)-1].(*ast.SelectorExpr)
		if len(call.Args) != i+1 || !ok || sel.Sel.Name != "args" {
			c.add(RuleNiwaArgs, call.Pos(), "niwa's arguments must be string literals or an invocation's args spread alone")
		}
		return
	}
	for _, a := range call.Args[i:] {
		if lit, ok := a.(*ast.BasicLit); !ok || lit.Kind != token.STRING {
			c.add(RuleNiwaArgs, a.Pos(), "niwa's arguments must be string literals or an invocation's args spread alone")
		}
	}
	c.shape(call.Pos(), call.Args[i:])
}

// argsField checks an args: field in the runner. Its value must be a
// []string literal whose elements are fixed arguments (see fixedArg), or an
// append to such a value of more fixed arguments or of one validated value's
// Args() spread. Its leading constant words must be an allowed shape.
func (c *fileChecker) argsField(kv *ast.KeyValueExpr) {
	if c.pkg != runnerPkg {
		return
	}
	if key, ok := kv.Key.(*ast.Ident); !ok || key.Name != "args" {
		return
	}
	lit, ok := c.argsValue(kv.Value)
	if !ok {
		return
	}
	c.shape(lit.Pos(), lit.Elts)
}

// argsValue checks one args value and returns its innermost []string
// literal, the one that holds the command's leading words.
func (c *fileChecker) argsValue(e ast.Expr) (*ast.CompositeLit, bool) {
	switch e := e.(type) {
	case *ast.CompositeLit:
		if !isStringSlice(e.Type) {
			break
		}
		ok := true
		for _, el := range e.Elts {
			if !c.fixedArg(el) {
				c.add(RuleNiwaArgs, el.Pos(), "an argument to niwa must be a string literal, a package constant or a validated value's Arg()")
				ok = false
			}
		}
		return e, ok
	case *ast.CallExpr:
		if id, isIdent := e.Fun.(*ast.Ident); !isIdent || id.Name != "append" || len(e.Args) < 2 {
			break
		}
		lit, ok := c.argsValue(e.Args[0])
		if lit == nil {
			return nil, false
		}
		rest := e.Args[1:]
		if e.Ellipsis.IsValid() {
			if len(rest) != 1 || !isArgsCall(rest[0]) {
				c.add(RuleNiwaArgs, e.Pos(), "only a validated value's Args() may be spread into niwa's arguments")
				return lit, false
			}
			return lit, ok
		}
		for _, el := range rest {
			if !c.fixedArg(el) {
				c.add(RuleNiwaArgs, el.Pos(), "an argument to niwa must be a string literal, a package constant or a validated value's Arg()")
				ok = false
			}
		}
		return lit, ok
	}
	c.add(RuleNiwaArgs, e.Pos(), "an invocation's args must be a []string literal, or an append to one of fixed arguments or a validated value's Args()")
	return nil, false
}

// isArgsCall reports whether e calls a no-argument Args method.
func isArgsCall(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Args"
}

// shape checks that the leading constant words of an argument list, the
// literals and package constants before the first other element, start with
// one of allowedShapes.
func (c *fileChecker) shape(pos token.Pos, elts []ast.Expr) {
	var words []string
	for _, e := range elts {
		w, ok := c.constWord(e)
		if !ok {
			break
		}
		words = append(words, w)
	}
	for _, s := range allowedShapes {
		if len(words) >= len(s) && slices.Equal(words[:len(s)], s) {
			return
		}
	}
	c.add(RuleNiwaShape, pos, fmt.Sprintf("niwa command %q isn't one of the allowed command shapes", strings.Join(words, " ")))
}

// constWord returns the value of a string literal or a string package
// constant.
func (c *fileChecker) constWord(e ast.Expr) (string, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		if e.Kind != token.STRING {
			return "", false
		}
		v, err := strconv.Unquote(e.Value)
		return v, err == nil
	case *ast.Ident:
		v, ok := c.consts[e.Name]
		return v, ok && v != ""
	}
	return "", false
}

// fixedArg reports whether e is a string literal, a package constant or a
// call of a no-argument Arg method.
func (c *fileChecker) fixedArg(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.BasicLit:
		return e.Kind == token.STRING
	case *ast.Ident:
		_, ok := c.consts[e.Name]
		return ok
	case *ast.CallExpr:
		sel, ok := e.Fun.(*ast.SelectorExpr)
		return ok && sel.Sel.Name == "Arg" && len(e.Args) == 0
	}
	return false
}

func isStringSlice(e ast.Expr) bool {
	arr, ok := e.(*ast.ArrayType)
	if !ok || arr.Len != nil {
		return false
	}
	id, ok := arr.Elt.(*ast.Ident)
	return ok && id.Name == "string"
}

// assign refuses, in the runner, any assignment to an args field after the
// literal that set it, and to an exec.Cmd's Args.
func (c *fileChecker) assign(as *ast.AssignStmt) {
	if c.pkg != runnerPkg {
		return
	}
	for _, lhs := range as.Lhs {
		if sel, ok := lhs.(*ast.SelectorExpr); ok && (sel.Sel.Name == "args" || sel.Sel.Name == "Args") {
			c.add(RuleNiwaArgs, lhs.Pos(), "niwa's arguments are set once, in an args literal")
		}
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
