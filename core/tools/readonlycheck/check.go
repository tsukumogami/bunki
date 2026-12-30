package main

import (
	_ "embed"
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
	niwaPkg    = Module + "/core/internal/niwarun"
	kotoPkg    = Module + "/core/internal/kotorun"
	childPkg   = Module + "/core/internal/child"
	hostlibPkg = Module + "/core/internal/hostlib"
	readerPkg  = Module + "/core/internal/fsread"
	appdataPkg = Module + "/core/internal/appdata"
	wstrustPkg = Module + "/core/internal/wstrust"
	hookPkg    = Module + "/core/internal/hookclient"
	apiPkg     = Module + "/core/internal/api"
	needsPkg   = Module + "/core/internal/needs"
	permreqPkg = Module + "/core/internal/permreq"
	storePkg   = Module + "/core/internal/kotostore"
	toolsPkg   = Module + "/core/tools"
)

// Rule names, as printed in every violation.
const (
	RuleWriteCall      = "write-call"
	RuleNetworkClient  = "network-client"
	RuleOpenFlags      = "open-flags"
	RuleProgramName    = "program-name"
	RuleRunnerArgs     = "runner-args"
	RuleRunnerShape    = "runner-shape"
	RuleRunDir         = "run-dir"
	RuleCmdPath        = "cmd-path"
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
	RuleKotoBackend    = "koto-backend"
	RuleTrustWrite     = "trust-write"
	RuleValidatedLit   = "validated-literal"
	RuleCtorCaller     = "ctor-caller"
	RuleModuleImport   = "module-import"
	RuleTestProgram    = "test-program"
	RuleDotImport      = "dot-import"
	RulePinned         = "pinned-file"
	RuleUncheckedStart = "unchecked-start"
	RuleReflectImport  = "reflect-import"
	RuleRunnerCmd      = "runner-cmd"
	RuleByPerson       = "by-person"
	RuleStoreSettings  = "store-settings"
)

// niwaModule is niwa's Go module, the only one outside the standard library
// a package here may import, and only hostlibPkg may.
const niwaModule = "github.com/tsukumogami/niwa"

// modulesTxt lists the modules the binary may hold beside this one: niwa's
// and those niwa's packages bring with them.
//
//go:embed modules.txt
var modulesTxt string

// allowedModules reads a list of module paths, one a line; a line starting
// with # is a comment.
func allowedModules(list string) map[string]bool {
	mods := map[string]bool{}
	for line := range strings.Lines(list) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			mods[line] = true
		}
	}
	return mods
}

// The one file that may import unsafe, and the one system call it may make
// with it. macOS gives a process's arguments and executable only through
// sysctl with the process id in the name, which the standard library has no
// call for. The call's last two arguments are the new value to set and its
// size; both must be the literal 0, so it can only read.
const (
	sysctlFile   = "proc_darwin.go"
	sysctlNumber = "SYS___SYSCTL"
)

// testProgramField is the option that replaces the program child starts.
// Only a test file may set it.
const testProgramField = "testProgram"

// validatedTypes are the runners' validated argument types, each with the
// one function that may build one with a value: an Anchor, a Dir, a NeedID, a
// HarnessID, a SessionName, a SessionID or a Folder holds only what its
// constructor checked, so a literal with a value anywhere else would pass
// the shape and dir rules unchecked. An empty literal is the zero value,
// which every runner refuses or treats as nothing to run, and is allowed.
var validatedTypes = map[string]map[string]string{
	kotoPkg:  {"Anchor": "AnchorFor", "Dir": "NewDir", "NeedID": "NewNeedID", "HarnessID": "HarnessIDFor", "SessionName": "NewSessionName", "Holder": "HolderFor", "LaunchTime": "LaunchTimeOf", "Option": "NewOption", "Decision": "DecisionOf"},
	storePkg: {"Settings": "Read"},
	niwaPkg:  {"SessionID": "NewSessionID", "Folder": "NewFolder"},
	childPkg: {"Args": "NewArgs", "Program": "NewProgram"},
}

// ctorCallers names, per package, the constructors only one other package
// may call, and that package. kotorun.NewSessionName checks only a name's
// form, not whose it is, so the by-name wait read is held to names koto
// itself gave by letting only the needs parse, which builds them from a
// needs answer's raised_by, make one: a reference anywhere else, a call or
// a function value, and in kotorun itself outside the declaration, is
// refused. kotorun.NewNeedID is held the same way, to the identities of a
// needs answer, and kotorun.NewOption to the labels koto itself keeps for a
// need. Test files aren't in the binary, so they may build one.
var ctorCallers = map[string]map[string]string{
	kotoPkg: {"NewSessionName": needsPkg, "NewNeedID": needsPkg, "NewOption": needsPkg},
}

// The store settings an answer to a question runs with. storeFile is the one
// file that may name koto's session variables, storeNames the ones it may
// name, and storeEnvMethod the one way to take their values out, which only
// the exact shape with a store may do, in the one method needAnswerMethod.
// storeField is the field of a kotorun invocation that carries them, and
// storeRunner the one method of kotoRunner that reads it, to start koto.
// storeRead reads the settings of one session, for storeReader alone.
const (
	storeFile      = "settings.go"
	storeEnvMethod = "StoreEnv"
	storeField     = "store"
	storeValues    = "env"
	storeType      = "Settings"
	storeRunner    = "run"
	storeRead      = "Read"
	storeReader    = "answerSettings"
	kotoRunner     = "Runner"
	pageServer     = "Server"
)

var storeNames = []string{
	"KOTO_SESSION_BACKEND", "KOTO_SESSION_CLOUD_ENDPOINT", "KOTO_SESSION_CLOUD_BUCKET", "KOTO_SESSION_CLOUD_REGION",
	"KOTO_SESSION_CLOUD_PATH_STYLE", "KOTO_SESSION_CLOUD_ACCESS_KEY", "KOTO_SESSION_CLOUD_SECRET_KEY",
}

// environReads are os's reads of bunki-core's own environment, which the
// store settings' package may not make: a missing setting is never filled in.
var environReads = []string{"Getenv", "LookupEnv", "Environ", "ExpandEnv"}

// The one outbound connection bunki-core's binary makes: the permission
// hook's dial of the hook socket, by its fixed name, relative to the data
// directory the hook command changed to.
const (
	hookDialFunc    = "DialTimeout"
	hookDialNetwork = "unix"
	hookSocketName  = "hook.sock"
)

// answerMethods are the methods that answer a permission request or a question,
// and answerHandler the one function that may refer to them: the answer
// endpoint's handler in core/internal/api, which runs on a person's click.
var answerMethods = []string{"ApplyAnswer", "AnswerQuestion"}

const answerHandler = "answerRequest"

// needAnswerMethod is the method that answers a question koto holds, and
// needAnswerHandler the one function that may refer to it: the handler of a
// person's press in core/internal/api.
const (
	needAnswerMethod  = "AnswerNeed"
	needAnswerHandler = "pressAnswer"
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
	Imports    []string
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
		"Syscall", "Syscall6", "Syscall9", "RawSyscall", "RawSyscall6", "AllThreadsSyscall", "AllThreadsSyscall6"),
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
// standard library, this module and the modules in allowed only, from no
// standard package that starts programs but os/exec itself, and from no package
// under core/tools.
func CheckDeps(pkgs []Package, allowed map[string]bool) []Violation {
	var out []Violation
	for _, p := range pkgs {
		// Beside os and syscall, whose calls the source rules ban, a standard
		// package starts a program only through os/exec, as net/http/cgi does.
		if p.Standard && p.ImportPath != "os/exec" && slices.Contains(p.Imports, "os/exec") {
			out = append(out, Violation{RuleExecImport, p.ImportPath, "a standard package that can start a program is in the binary"})
		}
		switch {
		case p.Standard || allowed[p.Module]:
		case p.Module != Module:
			mod := p.Module
			if mod == "" {
				mod = "(no module)"
			}
			out = append(out, Violation{RuleModule, p.ImportPath,
				"module " + mod + " isn't on the allowlist (the standard library, " + Module + " and modules.txt)"})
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
		validated := validatedFields(p, names)
		dials := 0
		for _, name := range names {
			vs, n := checkFile(p.ImportPath, name, p.Sources[name], consts, validated)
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

// runner is one package allowed to start a program: the one program it may
// start and the command shapes it may run it with, as the leading constant
// words of an argument list. Every args value in the package, and every
// literal argument list an exec call there passes, must start with one of its
// shapes. With exact, the shape must be followed by exactly one validated
// value's Arg() and nothing else, and an args value must be one []string
// literal; otherwise the validated values that follow are held to their
// shape at run time by the strace test. exactShapes are checked before
// shapes; see exactShape. kotorun has exact and exact shapes only, so every
// koto run is one of them.
type runner struct {
	pkg         string
	program     string
	shapes      [][]string
	exact       bool
	exactShapes []exactShape
	// spread, when set, is the validated type that ends every command of the
	// runner: args is an append to a []string literal holding one of shapes
	// and nothing more, of the Args() of the function's unchanged parameter
	// of that type.
	spread string
}

// exactShape is a command a runner may run only one way: its words, then
// exactly one value, the Arg() of a parameter declared with the type named
// value, then, with value2 set, the constant words of mid and the Arg() of
// a parameter declared with the type named value2, then, with value3 set, the
// Arg() of a parameter declared with the type named value3, then the constant
// words of after and nothing else, in a keyed args: literal of an invocation
// (never appended to or spread). A type is named by its plain name in the
// runner's own package, or by its package path, a dot and its name in
// another, as niwaPkg + ".SessionID". Several shapes may share their words;
// an argument list passes when it has any one of them whole. The invocation's
// dir: is the Arg() of a parameter declared with the type named dir; with
// dirIsValue, the Arg() of the very parameter whose Arg() is the value, so
// the folder koto is told about and the one it runs in can't differ; or,
// with dirConst set, the package constant named dirConst, which must hold
// dirValue and not be shadowed in the function. No such parameter may
// be assigned, redeclared or have its address taken in the function,
// closures included. A runner with exact shapes also takes the dir rules of
// a runner with exact: an invocation's dir is set only in its literal and an
// exec.Cmd's Dir only from an invocation's dir. With store set, the literal's
// store: is the method StoreEnv of the function's unchanged parameter of the type
// named store; no other literal may set store:.
type exactShape struct {
	words      []string
	value      string
	mid        []string
	value2     string
	value3     string
	store      string
	after      []string
	dir        string
	dirIsValue bool
	dirConst   string
	dirValue   string
}

// runners are the packages that start programs. niwarun runs niwa in the
// designs' eight shapes, the dispatch in two forms, with --interactive and,
// for the auto launch, without it, and the one exact removal, `cleanup
// --json -- <session-id>` from the session's workspace root; kotorun runs
// koto in twelve exact shapes only, `session list --steps --execution-dir
// <folder>` and `session list --execution-dir <folder>`, each with <folder>
// a Dir parameter's Arg() and run from that same Arg(), the needs read,
// `decisions open --person owner --at <anchor> --format v1`, with <anchor>
// an Anchor parameter's Arg(), the content read, `decisions content read --
// <identity>`, with <identity> a NeedID parameter's Arg(), the wait read, `wait show --harness-session
// <id> --format v1`, and the mode read, `session mode get <id>`, each with
// <id> a HarnessID parameter's Arg(), the by-name wait read, `wait show
// <name> --format v1`, with <name> a SessionName parameter's Arg(), the
// presence lease's take and release, `session mode lease <session id>
// --holder <holder> --for 120` and `session mode lease <session id> --holder
// <holder> --release`, with <session id> a niwarun.SessionID parameter's
// Arg() and <holder> a Holder parameter's Arg(), and the auto launch,
// `session mode launch <session id> --mode auto --by person --at <time>
// --label dispatch`, with <time> a LaunchTime parameter's Arg(), each from
// RootDir, which is "/". The two wait reads share their leading words;
// exactShapeOf takes the longest match, so a harness-form call that is no
// shape whole is always held to the harness shape and a by-name call to its
// own, and neither can pass for the other with a flag added. The mode read
// takes nothing after the id: a --caller-* flag would have koto write a
// caller record. No other `session mode` command, a `set`, an `activity` or
// a launch in another mode, by another actor or under another label among
// them, is a shape. The last two are for a person's answer to a question: the
// read of what stands, `decisions history -- <identity>`, from RootDir, and the
// answer itself, `decisions answer --program bunki --by person:owner
// --option=<label> -- <session> <decision id>`, with an Option, a SessionName
// and a Decision parameter's Arg(), run from a Dir parameter's Arg(). The answer
// alone runs with the store settings of the session that asked
// (core/internal/kotostore); every other shape stays on the local store. child runs claude in one shape, the stream protocol's
// flags followed by a launch's checked arguments.
var runners = []runner{
	{pkg: niwaPkg, program: "niwa", shapes: [][]string{
		{"--version"},
		{"sessions", "--json"},
		{"workspace", "list", "--json"},
		{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default", "--environment", "-"},
		{"dispatch", "--detach", "--json", "--keep-alive=false", "--permission-mode", "default", "--environment", "-"},
		{"retask", "--json"},
		{"workspace", "make", "--json"},
		{"workspace", "retry", "--json"},
		{"lineage", "list", "--json"},
	}, exactShapes: []exactShape{
		{words: []string{"cleanup", "--json", "--"}, value: "SessionID", dir: "Folder"},
	}},
	{pkg: kotoPkg, program: "koto", exact: true, exactShapes: []exactShape{
		{words: []string{"session", "list", "--steps", "--execution-dir"}, value: "Dir", dirIsValue: true},
		{words: []string{"session", "list", "--execution-dir"}, value: "Dir", dirIsValue: true},
		{words: []string{"decisions", "open", "--person", "owner", "--at"}, value: "Anchor",
			after: []string{"--format", "v1"}, dirConst: "RootDir", dirValue: "/"},
		{words: []string{"decisions", "content", "read", "--"}, value: "NeedID",
			dirConst: "RootDir", dirValue: "/"},
		{words: []string{"wait", "show", "--harness-session"}, value: "HarnessID",
			after: []string{"--format", "v1"}, dirConst: "RootDir", dirValue: "/"},
		{words: []string{"wait", "show"}, value: "SessionName",
			after: []string{"--format", "v1"}, dirConst: "RootDir", dirValue: "/"},
		{words: []string{"session", "mode", "get"}, value: "HarnessID",
			dirConst: "RootDir", dirValue: "/"},
		{words: []string{"session", "mode", "lease"}, value: niwaPkg + ".SessionID",
			mid: []string{"--holder"}, value2: "Holder",
			after: []string{"--for", "120"}, dirConst: "RootDir", dirValue: "/"},
		{words: []string{"session", "mode", "lease"}, value: niwaPkg + ".SessionID",
			mid: []string{"--holder"}, value2: "Holder",
			after: []string{"--release"}, dirConst: "RootDir", dirValue: "/"},
		{words: []string{"session", "mode", "launch"}, value: niwaPkg + ".SessionID",
			mid: []string{"--mode", "auto", "--by", "person", "--at"}, value2: "LaunchTime",
			after: []string{"--label", "dispatch"}, dirConst: "RootDir", dirValue: "/"},
		{words: []string{"decisions", "history", "--"}, value: "NeedID",
			dirConst: "RootDir", dirValue: "/"},
		{words: []string{"decisions", "answer", "--program", "bunki", "--by", "person:owner"}, value: "Option",
			mid: []string{"--"}, value2: "SessionName", value3: "Decision",
			dir: "Dir", store: storePkg + ".Settings"},
	}},
	{pkg: childPkg, program: "claude", spread: "Args", shapes: [][]string{
		{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--permission-prompt-tool", "stdio"},
	}},
}

// runnerOf returns the runner pkg is, if it's one.
func runnerOf(pkg string) (runner, bool) {
	for _, r := range runners {
		if r.pkg == pkg {
			return r, true
		}
	}
	return runner{}, false
}

// typeSpecs returns the package-level types declared in p's files.
func typeSpecs(p Package, names []string) []*ast.TypeSpec {
	var specs []*ast.TypeSpec
	for _, name := range names {
		file, err := parser.ParseFile(token.NewFileSet(), name, p.Sources[name], 0)
		if err != nil {
			continue
		}
		for _, d := range file.Decls {
			gen, ok := d.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				specs = append(specs, spec.(*ast.TypeSpec))
			}
		}
	}
	return specs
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
func checkFile(pkgPath, name string, src []byte, consts map[string]string, validated map[string]bool) ([]Violation, int) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path.Join(pkgPath, name), src, parser.ParseComments)
	if err != nil {
		return []Violation{{RuleUnparsableFile, path.Join(pkgPath, name), err.Error()}}, 0
	}
	c := fileChecker{fset: fset, imports: map[string]string{}, pkg: pkgPath, consts: consts, validated: validated, allowed: map[token.Pos]bool{}, exactArg: map[*ast.CompositeLit]bool{}}
	c.runner, c.isRunner = runnerOf(pkgPath)
	c.mayUnsafe = pkgPath == childPkg && name == sysctlFile
	c.mayStoreNames = pkgPath == storePkg && name == storeFile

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
		case p == "unsafe" && c.mayUnsafe:
		case p == "unsafe" || p == "plugin":
			c.add(RuleUnsafeImport, imp.Pos(), "package "+p+" isn't allowed")
		case p == "reflect":
			c.add(RuleReflectImport, imp.Pos(), "reflect can make or change a value the other rules can't see")
		case p == "text/template" || p == "html/template":
			c.add(RuleReflectImport, imp.Pos(), p+" calls a method by a name in a string, which the other rules can't see")
		case p == "os/exec" && !c.isRunner:
			c.add(RuleExecImport, imp.Pos(), "os/exec is imported outside "+runnerPkgs())
		case (p == "syscall" || strings.HasPrefix(p, "golang.org/x/sys")) && !c.isRunner && pkgPath != readerPkg && pkgPath != appdataPkg:
			c.add(RuleSyscallImport, imp.Pos(), p+" is imported outside the runners, the file reader and the data directory")
		case p == niwaModule || strings.HasPrefix(p, niwaModule+"/"):
			if pkgPath != hostlibPkg {
				c.add(RuleModuleImport, imp.Pos(), "niwa's module is imported outside "+hostlibPkg)
			}
		case pkgPath == storePkg && strings.HasPrefix(p, Module+"/") && p != readerPkg:
			c.add(RuleStoreSettings, imp.Pos(), "the store settings' package may import only "+readerPkg+" from this module, so no other package's read of the environment fills one in")
		case !standardPath(p) && p != Module && !strings.HasPrefix(p, Module+"/"):
			c.add(RuleModuleImport, imp.Pos(), p+" is from a module no package here may import")
		}
	}

	for _, decl := range file.Decls {
		c.fn = ""
		c.fnDecl = nil
		if fd, ok := decl.(*ast.FuncDecl); ok {
			c.fn = fd.Name.Name
			c.fnDecl = fd
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			c.testProgram(n)
			c.byPerson(n)
			c.storeSettings(n)
			switch n := n.(type) {
			case *ast.SelectorExpr:
				c.selector(n)
				c.answer(n)
			case *ast.Ident:
				c.ownCtorCaller(n)
			case *ast.CallExpr:
				c.call(n)
			case *ast.KeyValueExpr:
				c.argsField(n)
				c.pathField(n)
			case *ast.CompositeLit:
				c.runDir(n)
				c.exactLit(n)
				c.validatedLit(n)
				c.unkeyedRun(n)
			case *ast.AssignStmt:
				c.assign(n)
			case *ast.BasicLit:
				c.testEnv(n)
				c.kotoBackend(n)
			case *ast.FuncDecl:
				c.cmdPath(n)
				c.findFunc(n)
			}
			return true
		})
	}
	c.indirect(file)
	c.pin(name, src, file)
	c.pinStore(name, src, file)
	return c.out, c.dials
}

type fileChecker struct {
	fset      *token.FileSet
	imports   map[string]string          // local name -> import path
	pkg       string                     // the file's import path
	consts    map[string]string          // the package's package-level constants and their string values
	validated map[string]bool            // the fields of the package's validated types, true for a list
	fn        string                     // the function declaration being checked; "" outside one
	fnDecl    *ast.FuncDecl              // that declaration; nil outside one
	exactArg  map[*ast.CompositeLit]bool // []string literals checked as an exact shape's keyed args: value
	allowed   map[token.Pos]bool         // selectors of the allowed hook dial, which the banned list doesn't report
	dials     int                        // allowed hook dials in the file
	runner    runner                     // the runner the file's package is, when isRunner
	isRunner  bool
	out       []Violation

	mayUnsafe bool          // the file is the one that may import unsafe
	sysctl    *ast.CallExpr // its one allowed system call, once seen

	mayStoreNames bool // the file is the one that may name koto's session variables
}

// runnerPkgs names the packages that may start a program.
func runnerPkgs() string {
	names := make([]string, len(runners))
	for i, r := range runners {
		names[i] = r.pkg
	}
	return strings.Join(names, ", ")
}

// standardPath reports whether an import path is the standard library's: its
// first element has no dot, which every module fetched from a host has.
func standardPath(p string) bool {
	first, _, _ := strings.Cut(p, "/")
	return !strings.Contains(first, ".")
}

// readsSysctl allows the one sysctl call of the file that may import unsafe:
// the first in the file, with the system call's own constant and nothing to
// set. A second one, or one of another form, stays banned.
func (c *fileChecker) readsSysctl(call *ast.CallExpr) {
	if !c.mayUnsafe || c.sysctl != nil || len(call.Args) != 7 {
		return
	}
	if p, name, ok := c.qualified(call.Args[0]); !ok || p != "syscall" || name != sysctlNumber {
		return
	}
	for _, a := range call.Args[5:] {
		if lit, ok := a.(*ast.BasicLit); !ok || lit.Value != "0" {
			return
		}
	}
	c.sysctl = call
	c.allowed[call.Fun.Pos()] = true
}

// testProgram refuses, in child, anything that sets the option replacing the
// program it starts. The check reads no test file, which is where the option
// is defined.
func (c *fileChecker) testProgram(n ast.Node) {
	if c.pkg != childPkg {
		return
	}
	isField := func(e ast.Expr) bool {
		sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
		return ok && sel.Sel.Name == testProgramField
	}
	bad := false
	switch n := n.(type) {
	case *ast.AssignStmt:
		bad = slices.ContainsFunc(n.Lhs, isField)
	case *ast.UnaryExpr:
		bad = n.Op == token.AND && isField(n.X)
	case *ast.KeyValueExpr:
		id, ok := n.Key.(*ast.Ident)
		bad = ok && id.Name == testProgramField
	case *ast.CompositeLit:
		if n.Type != nil && len(n.Elts) > 0 { // a list of options holds it too
			ast.Inspect(n.Type, func(t ast.Node) bool {
				id, ok := t.(*ast.Ident)
				bad = bad || ok && id.Name == "options"
				return true
			})
		}
	}
	if bad {
		c.add(RuleTestProgram, n.Pos(), "only a test file may replace the program "+childPkg+" starts")
	}
}

// The field of child.Answer that says a person gave the answer, and the type in
// permreq whose answerMethods alone may set it, since they run on a click.
const (
	answerType    = "Answer"
	byPersonField = "ByPerson"
	byPersonOwner = "Hosted"
)

// byPerson refuses anything else that sets that field: by name, or in a literal
// of the type, or of a list of them, whose fields aren't named. Another name
// for the type, or a named list or map of it, is refused too, since a literal
// of it couldn't be told.
func (c *fileChecker) byPerson(n ast.Node) {
	if c.pkg == permreqPkg && slices.Contains(answerMethods, c.fn) && receiver(c.fnDecl) == byPersonOwner {
		return
	}
	isField := func(e ast.Expr) bool {
		sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
		return ok && sel.Sel.Name == byPersonField
	}
	isAnswer := func(e ast.Node) bool {
		if id, ok := e.(*ast.Ident); ok {
			return c.pkg == childPkg && id.Name == answerType
		}
		x, ok := e.(ast.Expr)
		if !ok {
			return false
		}
		p, name, ok := c.qualified(x)
		return ok && p == childPkg && name == answerType
	}
	unnamed := func(lit *ast.CompositeLit) bool {
		return slices.ContainsFunc(lit.Elts, func(e ast.Expr) bool { _, ok := e.(*ast.KeyValueExpr); return !ok })
	}
	bad := false
	switch n := n.(type) {
	case *ast.AssignStmt:
		bad = slices.ContainsFunc(n.Lhs, isField)
	case *ast.RangeStmt:
		bad = n.Key != nil && isField(n.Key) || n.Value != nil && isField(n.Value)
	case *ast.UnaryExpr:
		bad = n.Op == token.AND && isField(n.X)
	case *ast.KeyValueExpr:
		id, ok := n.Key.(*ast.Ident)
		bad = ok && id.Name == byPersonField
	case *ast.TypeSpec:
		bad = isAnswer(element(n.Type))
	case *ast.CompositeLit:
		if n.Type == nil {
			return // read with the list it's in
		}
		if isAnswer(n.Type) {
			bad = unnamed(n)
			break
		}
		holds := false
		ast.Inspect(n.Type, func(t ast.Node) bool {
			holds = holds || t != nil && isAnswer(t)
			return !holds
		})
		if !holds {
			return
		}
		ast.Inspect(n, func(in ast.Node) bool {
			lit, ok := in.(*ast.CompositeLit)
			// A list's own elements have no names either; what they hold does.
			if ok && lit.Type == nil && unnamed(lit) && !slices.ContainsFunc(lit.Elts, func(e ast.Expr) bool { _, ok := e.(*ast.CompositeLit); return ok }) {
				bad = true
			}
			return !bad
		})
	}
	if bad {
		c.add(RuleByPerson, n.Pos(), "only "+byPersonOwner+"'s "+strings.Join(answerMethods, " and ")+" in "+permreqPkg+" may say an answer is a person's")
	}
}

// element is what a type holds once its lists, maps and pointers are taken off:
// the type a literal of it may leave out.
func element(t ast.Expr) ast.Expr {
	for {
		switch x := t.(type) {
		case *ast.ParenExpr:
			t = x.X
		case *ast.StarExpr:
			t = x.X
		case *ast.ArrayType:
			t = x.Elt
		case *ast.MapType:
			t = x.Value
		default:
			return t
		}
	}
}

// receiver is the name of the type a method belongs to, "" for a function.
func receiver(fd *ast.FuncDecl) string {
	if fd == nil || fd.Recv == nil || len(fd.Recv.List) != 1 {
		return ""
	}
	t := fd.Recv.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// unkeyedRun refuses, in a runner, an invocation whose fields
// aren't named, which argsField wouldn't see.
func (c *fileChecker) unkeyedRun(lit *ast.CompositeLit) {
	id, ok := lit.Type.(*ast.Ident)
	if !c.isRunner || !ok || id.Name != "invocation" {
		return
	}
	for _, el := range lit.Elts {
		if _, ok := el.(*ast.KeyValueExpr); !ok {
			c.add(RuleRunnerArgs, el.Pos(), "an invocation's fields must be named")
			return
		}
	}
}

// spreadArgs checks the args value of a runner with spread.
func (c *fileChecker) spreadArgs(e ast.Expr) {
	bad := func(rule string) {
		c.add(rule, e.Pos(), fmt.Sprintf("%s's arguments must be append([]string{%q}, x.Args()...), x the function's unchanged %s parameter",
			c.runner.program, strings.Join(c.runner.shapes[0], " "), c.runner.spread))
	}
	call, ok := e.(*ast.CallExpr)
	if !ok || !call.Ellipsis.IsValid() || len(call.Args) != 2 || !isArgsCall(call.Args[1]) {
		bad(RuleRunnerArgs)
		return
	}
	fn, isID := call.Fun.(*ast.Ident)
	from, isName := call.Args[1].(*ast.CallExpr).Fun.(*ast.SelectorExpr).X.(*ast.Ident)
	lit, isLit := call.Args[0].(*ast.CompositeLit)
	if !isID || fn.Name != "append" || !isName || !c.isParam(from.Name, c.runner.spread) || !isLit || !isStringSlice(lit.Type) {
		bad(RuleRunnerArgs)
		return
	}
	words := c.leadWords(lit.Elts)
	if len(words) != len(lit.Elts) || !slices.ContainsFunc(c.runner.shapes, func(s []string) bool { return slices.Equal(s, words) }) {
		bad(RuleRunnerShape)
	}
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

// kotoSessionPrefix starts the names of the variables that choose and
// configure koto's session backend; kotoLocalBackend is the one setting the
// source may name.
const (
	kotoSessionPrefix = "KOTO_SESSION_"
	kotoLocalBackend  = "KOTO_SESSION_BACKEND=local"
)

// kotoBackend reports a string literal naming a koto session variable
// anywhere but kotorun's KOTO_SESSION_BACKEND=local and the seven names of
// storeFile: every koto run but an answer reads only the local session store,
// so no cloud setting, credential or pass-through prefix of the core's own
// environment can reach it, and niwa gets none.
func (c *fileChecker) kotoBackend(lit *ast.BasicLit) {
	if lit.Kind != token.STRING {
		return
	}
	v, err := strconv.Unquote(lit.Value)
	if err != nil || !strings.HasPrefix(v, kotoSessionPrefix) {
		return
	}
	if c.pkg == kotoPkg && v == kotoLocalBackend || c.mayStoreNames && slices.Contains(storeNames, v) {
		return
	}
	c.add(RuleKotoBackend, lit.Pos(), fmt.Sprintf("%q names a koto session variable; only %s may set one, and only to %q, and only %s's %s may name the settings of an answer", v, kotoPkg, kotoLocalBackend, storePkg, storeFile))
}

// storeSettings holds the values of the store settings to the one koto run
// that may have them. One method reads them, for a person's look or press.
// Nothing takes them out of their type but the store: of the exact shape that
// has one, in the one method that runs it (storeOf allows that), nothing else
// sets or reads an invocation's store but the method that starts koto, and the
// settings' own package reads their values only in the method StoreEnv,
// calls none of os's reads of the environment and imports nothing else of this
// module but the file reader. Settings has the one field that rule names, so a
// value can't sit in another. That package is one file, held to its reviewed
// source as well (pinStore), so what these rules can't follow inside it can't
// change unseen.
func (c *fileChecker) storeSettings(n ast.Node) {
	const only = "the store settings are for the answer to a question alone; "
	isField := func(e ast.Expr) bool {
		sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
		return ok && sel.Sel.Name == storeField
	}
	isNil := func(e ast.Expr) bool {
		id, ok := ast.Unparen(e).(*ast.Ident)
		return ok && id.Name == "nil"
	}
	switch n := n.(type) {
	case *ast.TypeSpec:
		if c.pkg == storePkg && n.Name.Name == storeType && !onlyField(n, storeValues) {
			c.add(RuleStoreSettings, n.Pos(), only+storeType+" must be a struct whose one field is "+storeValues)
		}
	case *ast.BinaryExpr:
		// Whether there are values at all may be asked anywhere in the package.
		if n.Op == token.EQL || n.Op == token.NEQ {
			if sel, ok := ast.Unparen(n.X).(*ast.SelectorExpr); ok && sel.Sel.Name == storeValues && isNil(n.Y) {
				c.allowed[sel.Sel.Pos()] = true
			}
		}
	case *ast.SelectorExpr:
		if c.pkg == storePkg && n.Sel.Name == storeValues && (c.fn != storeEnvMethod || receiver(c.fnDecl) != storeType) && !c.allowed[n.Sel.Pos()] {
			c.add(RuleStoreSettings, n.Pos(), only+"only "+storeEnvMethod+" may read them from their type")
		}
		if n.Sel.Name == storeEnvMethod && !c.allowed[n.Pos()] {
			c.add(RuleStoreSettings, n.Pos(), only+storeEnvMethod+" may stand only as the store: of that koto run")
		}
		if c.pkg == kotoPkg && n.Sel.Name == storeField && !c.inKotoRunner(storeRunner) {
			c.add(RuleStoreSettings, n.Pos(), only+"only "+kotoRunner+"'s "+storeRunner+" may read an invocation's "+storeField)
		}
		if p, name, ok := c.qualified(n); ok && c.pkg == storePkg && p == "os" && slices.Contains(environReads, name) {
			c.add(RuleStoreSettings, n.Pos(), "a missing store setting is never filled in from bunki-core's own environment")
		}
		if p, name, ok := c.qualified(n); ok && p == storePkg && name == storeRead && (c.pkg != apiPkg || !c.inMethod(pageServer, storeReader)) {
			c.add(RuleStoreSettings, n.Pos(), only+"only "+apiPkg+"'s "+pageServer+"."+storeReader+" may read them")
		}
	case *ast.AssignStmt:
		if c.pkg == kotoPkg && slices.ContainsFunc(n.Lhs, isField) {
			c.add(RuleStoreSettings, n.Pos(), only+"an invocation's "+storeField+" is set only in its literal")
		}
	case *ast.RangeStmt:
		if c.pkg == kotoPkg && (isField(n.Key) || isField(n.Value)) {
			c.add(RuleStoreSettings, n.Pos(), only+"an invocation's "+storeField+" is set only in its literal")
		}
	case *ast.CallExpr:
		// An invocation written out as an argument of run is run there and kept nowhere.
		if sel, ok := n.Fun.(*ast.SelectorExpr); ok && c.pkg == kotoPkg && sel.Sel.Name == storeRunner {
			for _, arg := range n.Args {
				if lit, ok := arg.(*ast.CompositeLit); ok {
					c.allowed[lit.Pos()] = true
				}
			}
		}
	case *ast.UnaryExpr:
		if c.pkg == kotoPkg && n.Op == token.AND && isField(n.X) {
			c.add(RuleStoreSettings, n.Pos(), only+"an invocation's "+storeField+" is set only in its literal")
		}
	}
}

// inKotoRunner reports whether the checked code is in kotoRunner's method name.
func (c *fileChecker) inKotoRunner(name string) bool { return c.inMethod(kotoRunner, name) }

// inMethod reports whether the checked code is in the method name of the type typ.
func (c *fileChecker) inMethod(typ, name string) bool {
	return c.fn == name && receiver(c.fnDecl) == typ
}

// onlyField reports whether t is a struct with one field, called name.
func onlyField(t *ast.TypeSpec, name string) bool {
	st, ok := t.Type.(*ast.StructType)
	return ok && len(st.Fields.List) == 1 && len(st.Fields.List[0].Names) == 1 && st.Fields.List[0].Names[0].Name == name
}

// storeOf checks the store: of a runner's literal, whose args are of the exact
// shape es when shaped. A shape with a store must have it, the method StoreEnv
// of the function's unchanged parameter of its type, not called, and nothing else
// may. Only the method that answers a question may run that shape: a second one
// like it would be a second way to hand out the settings. It must write the
// literal as an argument of run, so it can't keep one for a later run.
func (c *fileChecker) storeOf(lit *ast.CompositeLit, store ast.Expr, es exactShape, shaped bool) {
	if !shaped || es.store == "" {
		if store != nil {
			c.add(RuleStoreSettings, store.Pos(), "only the answer to a question runs with the store settings; every other koto run stays on the local store")
		}
		return
	}
	if !c.inKotoRunner(needAnswerMethod) {
		c.add(RuleStoreSettings, lit.Pos(), fmt.Sprintf("%s command %q gets the store settings, so only %s's %s may run it", c.runner.program, strings.Join(es.words, " "), kotoRunner, needAnswerMethod))
		return
	}
	if !c.allowed[lit.Pos()] {
		c.add(RuleStoreSettings, lit.Pos(), fmt.Sprintf("%s command %q gets the store settings, so its invocation must stand as an argument of %s and be kept nowhere", c.runner.program, strings.Join(es.words, " "), storeRunner))
		return
	}
	if sel, ok := store.(*ast.SelectorExpr); ok && sel.Sel.Name == storeEnvMethod {
		if id, ok := sel.X.(*ast.Ident); ok && c.isParam(id.Name, es.store) {
			c.allowed[sel.Pos()] = true
			return
		}
	}
	c.add(RuleStoreSettings, lit.Pos(), fmt.Sprintf("%s command %q must have store: set to the method %s, not called, of the function's unchanged %s parameter", c.runner.program, strings.Join(es.words, " "), storeEnvMethod, shortType(es.store)))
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
	if caller, ok := ctorCallers[p][name]; ok && c.pkg != caller {
		c.add(RuleCtorCaller, sel.Pos(), p+"."+name+" may be called only from "+caller)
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
	if p == "unsafe" && c.mayUnsafe && (c.sysctl == nil || sel.Pos() < c.sysctl.Pos() || sel.End() > c.sysctl.End()) {
		c.add(RuleUnsafeImport, sel.Pos(), "unsafe may be used only in the arguments of the one sysctl call")
	}
	// The workspace-trust package may open one root, at a workspace's
	// folder, to append to the config niwa made there when the person asked
	// (core/internal/wstrust); it gets os.OpenRoot alone.
	if p == "os" && (name == "OpenRoot" || name == "Root" || name == "OpenInRoot") && c.pkg != appdataPkg &&
		(c.pkg != wstrustPkg || name != "OpenRoot") {
		c.add(RuleRootHandle, sel.Pos(), "os."+name+" gives a handle that can write; only "+appdataPkg+" may hold one, and "+wstrustPkg+" may open one with os.OpenRoot")
	}
}

// ownCtorCaller reports, in the package that declares a constructor of
// ctorCallers, any plain reference to it but its own declaration's name,
// so the declaring package can't build one from a value of its own either.
func (c *fileChecker) ownCtorCaller(id *ast.Ident) {
	caller, ok := ctorCallers[c.pkg][id.Name]
	if !ok || (c.fnDecl != nil && c.fnDecl.Recv == nil && c.fnDecl.Name == id) {
		return
	}
	c.add(RuleCtorCaller, id.Pos(), c.pkg+"."+id.Name+" may be called only from "+caller)
}

func (c *fileChecker) call(call *ast.CallExpr) {
	if c.pkg == wstrustPkg {
		c.trustWrite(call)
	}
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
		c.programArgs(call, 2)
	case p == "syscall" && name == "Syscall6":
		c.readsSysctl(call)
	case p == "net" && banned["net"][name] != "":
		c.dial(call, name)
	case p == "net" && name == "Listen":
		c.listen(call)
	case p == "net" && otherListens[name]:
		c.add(RuleUnixListen, call.Pos(), "net."+name+" isn't allowed; bunki-core listens only through net.Listen")
	}
	if p == "os/exec" && name == "Command" {
		c.programArgs(call, 1)
	}
}

// trustBlock is the one function of the workspace-trust package whose text
// may reach a workspace's config.
const trustBlock = "block"

// trustWrite holds what the workspace-trust package (core/internal/wstrust)
// writes into a workspace's config to its block: a write method called
// there (Write, WriteString, WriteAt, ReadFrom) must be WriteString of one
// call of block, whose last argument, the plugin key, is a validated value's
// Arg() and whose others are names or fields, never a call. Inside block no
// call is made at all, so its text is its own constants and its arguments.
// io's and fmt's writers aren't allowed in the package. So nothing but the
// block's constants and a checked plugin key reaches the file.
func (c *fileChecker) trustWrite(call *ast.CallExpr) {
	if c.fn == trustBlock {
		c.add(RuleTrustWrite, call.Pos(), wstrustPkg+"'s "+trustBlock+" may make no call; its text is its constants and its arguments")
		return
	}
	if p, name, ok := c.qualified(call.Fun); ok {
		if p == "io" && (name == "WriteString" || strings.HasPrefix(name, "Copy")) || p == "fmt" && strings.HasPrefix(name, "Fprint") {
			c.add(RuleTrustWrite, call.Pos(), p+"."+name+" writes text "+wstrustPkg+" may not; it writes only through WriteString("+trustBlock+"(...))")
		}
		return
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	switch sel.Sel.Name {
	case "Write", "WriteString", "WriteAt", "ReadFrom":
	default:
		return
	}
	if sel.Sel.Name == "WriteString" && len(call.Args) == 1 && c.blockCall(call.Args[0]) {
		return
	}
	c.add(RuleTrustWrite, call.Pos(), wstrustPkg+" may write a workspace's config only as WriteString("+trustBlock+"(...)), with the plugin key a validated value's Arg()")
}

// blockCall reports whether e is a call of block whose arguments are names
// or fields, the last a validated value's Arg().
func (c *fileChecker) blockCall(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	if id, ok := call.Fun.(*ast.Ident); !ok || id.Name != trustBlock || len(call.Args) == 0 {
		return false
	}
	last := len(call.Args) - 1
	for i, a := range call.Args {
		if i == last {
			arg, ok := a.(*ast.CallExpr)
			if !ok || len(arg.Args) != 0 {
				return false
			}
			if s, ok := arg.Fun.(*ast.SelectorExpr); !ok || s.Sel.Name != "Arg" {
				return false
			}
			continue
		}
		switch a.(type) {
		case *ast.Ident, *ast.SelectorExpr:
		default:
			return false
		}
	}
	return true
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

// answer reports a reference to a method that answers a permission request or
// a question anywhere but the answer endpoint's handler.
func (c *fileChecker) answer(sel *ast.SelectorExpr) {
	if sel.Sel.Name == needAnswerMethod && (c.pkg != apiPkg || !c.inMethod(pageServer, needAnswerHandler)) {
		c.add(RulePermAnswer, sel.Pos(), needAnswerMethod+" answers a question for the person; only "+apiPkg+"'s "+pageServer+"."+needAnswerHandler+" may call it")
	}
	if !slices.Contains(answerMethods, sel.Sel.Name) {
		return
	}
	if c.pkg == apiPkg && c.fn == answerHandler {
		return
	}
	c.add(RulePermAnswer, sel.Pos(), sel.Sel.Name+" answers a session's request; only "+apiPkg+"'s "+answerHandler+" may call it")
}

// programArgs checks the arguments an exec call passes its program, from
// index i on: each is a string literal, or the whole list is an
// invocation's args field spread with "...", which argsField holds to
// constants and validated values.
func (c *fileChecker) programArgs(call *ast.CallExpr, i int) {
	if len(call.Args) <= i {
		if c.isRunner {
			c.add(RuleRunnerArgs, call.Pos(), c.runner.program+" is started with no arguments, which is none of its shapes")
		}
		return
	}
	if call.Ellipsis.IsValid() {
		sel, ok := call.Args[len(call.Args)-1].(*ast.SelectorExpr)
		if len(call.Args) != i+1 || !ok || sel.Sel.Name != "args" {
			c.add(RuleRunnerArgs, call.Pos(), "a program's arguments must be string literals or an invocation's args spread alone")
		}
		return
	}
	if c.runner.spread != "" {
		c.add(RuleRunnerArgs, call.Pos(), c.runner.program+"'s arguments must be an invocation's args spread alone")
		return
	}
	for _, a := range call.Args[i:] {
		if lit, ok := a.(*ast.BasicLit); !ok || lit.Kind != token.STRING {
			c.add(RuleRunnerArgs, a.Pos(), "a program's arguments must be string literals or an invocation's args spread alone")
		}
	}
	c.shape(call.Pos(), call.Args[i:])
}

// argsField checks an args: field in a runner. Its value must be a
// []string literal whose elements are fixed arguments (see fixedArg), or,
// in a runner without exact shapes, an append to such a value of more fixed
// arguments or of one validated value's Args() spread. Its leading constant
// words must be one of the runner's shapes.
func (c *fileChecker) argsField(kv *ast.KeyValueExpr) {
	if !c.isRunner {
		return
	}
	if key, ok := kv.Key.(*ast.Ident); !ok || key.Name != "args" {
		return
	}
	if c.runner.spread != "" {
		c.spreadArgs(kv.Value)
		return
	}
	if _, isLit := kv.Value.(*ast.CompositeLit); c.runner.exact && !isLit {
		c.add(RuleRunnerArgs, kv.Value.Pos(), c.runner.program+"'s arguments must be one []string literal")
		return
	}
	lit, ok := c.argsValue(kv.Value)
	if !ok {
		return
	}
	c.shape(lit.Pos(), lit.Elts)
}

// argCall returns the receiver of e when e calls a no-argument Arg method
// on a plain name, as name.Arg() does.
func argCall(e ast.Expr) (string, bool) {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return "", false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Arg" {
		return "", false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", false
	}
	return id.Name, true
}

// runDir checks, in a runner with exact, a literal holding an args: or a
// dir: field: it must hold both, and dir must be the same value's Arg() as
// the one that ends args. A literal whose args are led by one of the
// runner's exact shapes is left to exactLit, which holds its dir to that
// shape's own rule; every koto run is one, so here that leaves a literal
// that sets dir with no args, or args led by no allowed shape.
func (c *fileChecker) runDir(lit *ast.CompositeLit) {
	if !c.isRunner || !c.runner.exact {
		return
	}
	var args, dir ast.Expr
	for _, el := range lit.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		switch key, _ := kv.Key.(*ast.Ident); {
		case key == nil:
		case key.Name == "args":
			args = kv.Value
		case key.Name == "dir":
			dir = kv.Value
		}
	}
	if args == nil && dir == nil {
		return
	}
	if a, ok := args.(*ast.CompositeLit); ok && isStringSlice(a.Type) {
		if _, ok := c.exactShapeOf(c.leadWords(a.Elts)); ok {
			return
		}
	}
	last := ""
	if a, ok := args.(*ast.CompositeLit); ok && len(a.Elts) > 0 {
		last, _ = argCall(a.Elts[len(a.Elts)-1])
	}
	d, ok := argCall(dir)
	if !ok || last == "" || d != last {
		c.add(RuleRunDir, lit.Pos(), "an invocation's dir must be the same validated value's Arg() that ends its args")
	}
}

// pathField refuses, in a runner, a Path: field in a literal: an exec.Cmd's
// Path is set only by assignment, from the package's own lookup.
func (c *fileChecker) pathField(kv *ast.KeyValueExpr) {
	if !c.isRunner {
		return
	}
	if key, ok := kv.Key.(*ast.Ident); ok && key.Name == "Path" {
		c.add(RuleCmdPath, kv.Pos(), "a Path field is set only by assignment from the package's find()")
	}
}

// cmdPath checks, in a runner, every assignment to a Path field in fn: the
// value must be a local variable whose only assignment in fn is the first
// result of the package's find(), as `path, err := r.find()` is, so what
// runs is what the lookup found.
func (c *fileChecker) cmdPath(fn *ast.FuncDecl) {
	if !c.isRunner || fn.Body == nil {
		return
	}
	from := sources(fn)
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for i, l := range as.Lhs {
			sel, ok := l.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Path" {
				continue
			}
			var v ast.Expr
			if i < len(as.Rhs) {
				v = as.Rhs[i]
			}
			id, ok := v.(*ast.Ident)
			if !ok || len(from[id.Name]) != 1 || !isFindCall(from[id.Name][0]) {
				c.add(RuleCmdPath, l.Pos(), "an exec.Cmd's Path must be a variable set only from the package's find()")
			}
		}
		return true
	})
}

// isFindCall reports whether e calls find with no arguments, as a function
// or a method.
func isFindCall(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return false
	}
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return f.Name == "find"
	case *ast.SelectorExpr:
		return f.Sel.Name == "find"
	}
	return false
}

// findFunc checks, in a runner, its find: the path it looks up is built
// with filepath.Join, every one of which ends in the literal name of the
// runner's program, and that path or "" is all it returns.
func (c *fileChecker) findFunc(fn *ast.FuncDecl) {
	if !c.isRunner || fn.Name.Name != "find" || fn.Body == nil {
		return
	}
	joins := 0
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		p, name, ok := c.qualified(call.Fun)
		if !ok || p != "path/filepath" || name != "Join" {
			return true
		}
		joins++
		var lit *ast.BasicLit
		if len(call.Args) > 0 {
			lit, _ = call.Args[len(call.Args)-1].(*ast.BasicLit)
		}
		if lit == nil || lit.Value != strconv.Quote(c.runner.program) {
			c.add(RuleCmdPath, call.Pos(), "find must look up the literal name "+strconv.Quote(c.runner.program))
		}
		return true
	})
	from := sources(fn)
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		ret, ok := n.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		if len(ret.Results) > 0 {
			e := ret.Results[0]
			if lit, ok := e.(*ast.BasicLit); ok && lit.Value == `""` {
				return true
			}
			if id, ok := e.(*ast.Ident); ok && len(from[id.Name]) == 1 {
				e = from[id.Name][0]
			}
			if call, ok := e.(*ast.CallExpr); ok {
				if p, name, ok := c.qualified(call.Fun); ok && p == "path/filepath" && name == "Join" {
					return true
				}
			}
		}
		c.add(RuleCmdPath, ret.Pos(), "find must return the path it joined, or none")
		return true
	})
	if joins == 0 {
		c.add(RuleCmdPath, fn.Pos(), "find must build its path with filepath.Join and the literal name "+strconv.Quote(c.runner.program))
	}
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
				c.add(RuleRunnerArgs, el.Pos(), "a program's argument must be a string literal, a package constant or a validated value's Arg()")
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
				c.add(RuleRunnerArgs, e.Pos(), "only a validated value's Args() may be spread into a program's arguments")
				return lit, false
			}
			return lit, ok
		}
		for _, el := range rest {
			if !c.fixedArg(el) {
				c.add(RuleRunnerArgs, el.Pos(), "a program's argument must be a string literal, a package constant or a validated value's Arg()")
				ok = false
			}
		}
		return lit, ok
	}
	c.add(RuleRunnerArgs, e.Pos(), "an invocation's args must be a []string literal, or an append to one of fixed arguments or a validated value's Args()")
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
// one of the runner's shapes; with exact shapes, that exactly one validated
// value's Arg() follows the shape and nothing else. Outside a runner no
// shape is allowed.
func (c *fileChecker) shape(pos token.Pos, elts []ast.Expr) {
	words := c.leadWords(elts)
	program := c.runner.program
	if !c.isRunner {
		program = "a program"
	}
	if shapes := c.exactShapesOf(words); len(shapes) > 0 {
		for _, es := range shapes {
			if c.hasExactShape(elts, es) {
				return
			}
		}
		var forms []string
		for _, es := range shapes {
			forms = append(forms, c.describeShape(es))
		}
		c.add(RuleRunnerShape, pos, fmt.Sprintf("%s command %q must be followed by exactly %s", program, strings.Join(shapes[0].words, " "), strings.Join(forms, ", or by ")))
		return
	}
	for _, s := range c.runner.shapes {
		if len(words) < len(s) || !slices.Equal(words[:len(s)], s) {
			continue
		}
		if !c.runner.exact {
			return
		}
		if len(elts) == len(s)+1 {
			if _, ok := argCall(elts[len(s)]); ok {
				return
			}
		}
		c.add(RuleRunnerShape, pos, fmt.Sprintf("%s command %q must be followed by exactly one validated value's Arg() and nothing else", program, strings.Join(s, " ")))
		return
	}
	c.add(RuleRunnerShape, pos, fmt.Sprintf("%s command %q isn't one of the allowed command shapes", program, strings.Join(words, " ")))
}

// leadWords returns the leading constant words of an argument list: the
// literals and package constants before the first other element.
func (c *fileChecker) leadWords(elts []ast.Expr) []string {
	var words []string
	for _, e := range elts {
		w, ok := c.constWord(e)
		if !ok {
			break
		}
		words = append(words, w)
	}
	return words
}

// exactShapeOf returns the runner's exact shape whose words lead words,
// the longest when more than one does, so a shorter shape listed first
// never captures a call of a longer one whatever the list's order. Among
// shapes of one length it keeps the first.
func (c *fileChecker) exactShapeOf(words []string) (exactShape, bool) {
	found, ok := exactShape{}, false
	for _, es := range c.exactShapesOf(words) {
		if !ok || len(es.words) > len(found.words) {
			found, ok = es, true
		}
	}
	return found, ok
}

// exactShapesOf returns every exact shape of the runner whose words lead
// words, in the runner's order.
func (c *fileChecker) exactShapesOf(words []string) []exactShape {
	if !c.isRunner {
		return nil
	}
	var out []exactShape
	for _, es := range c.runner.exactShapes {
		if len(words) >= len(es.words) && slices.Equal(words[:len(es.words)], es.words) {
			out = append(out, es)
		}
	}
	return out
}

// exactShapeFor returns the exact shape elts have whole, or, when they have
// none whole, the one exactShapeOf picks from the words that lead them.
func (c *fileChecker) exactShapeFor(elts []ast.Expr) (exactShape, bool) {
	shapes := c.exactShapesOf(c.leadWords(elts))
	for _, es := range shapes {
		if c.hasExactShape(elts, es) {
			return es, true
		}
	}
	return c.exactShapeOf(c.leadWords(elts))
}

// hasExactShape reports whether elts are es whole: its words, the Arg() of
// the function's unchanged parameter of its value type, with value2 its mid
// words and the Arg() of the unchanged parameter of its value2 type, with
// value3 that of its value3 type, then its after words and nothing else.
func (c *fileChecker) hasExactShape(elts []ast.Expr, es exactShape) bool {
	want := len(es.words) + 1 + len(es.after)
	if es.value2 != "" {
		want += len(es.mid) + 1
	}
	if es.value3 != "" {
		want++
	}
	if len(elts) != want {
		return false
	}
	i := len(es.words)
	if name, ok := argCall(elts[i]); !ok || !c.isParam(name, es.value) {
		return false
	}
	i++
	if es.value2 != "" {
		if !slices.Equal(c.leadWords(elts[i:i+len(es.mid)]), es.mid) {
			return false
		}
		i += len(es.mid)
		if name, ok := argCall(elts[i]); !ok || !c.isParam(name, es.value2) {
			return false
		}
		i++
	}
	if es.value3 != "" {
		if name, ok := argCall(elts[i]); !ok || !c.isParam(name, es.value3) {
			return false
		}
		i++
	}
	return slices.Equal(c.leadWords(elts[i:]), es.after) && len(elts[i:]) == len(es.after)
}

// describeShape says what follows es's words, for a finding.
func (c *fileChecker) describeShape(es exactShape) string {
	s := fmt.Sprintf("one Arg() of the function's unchanged %s parameter", shortType(es.value))
	if es.value2 != "" {
		s += fmt.Sprintf(", then %q and one Arg() of the function's unchanged %s parameter", strings.Join(es.mid, " "), shortType(es.value2))
	}
	if es.value3 != "" {
		s += fmt.Sprintf(", then one Arg() of the function's unchanged %s parameter", shortType(es.value3))
	}
	if len(es.after) > 0 {
		return s + fmt.Sprintf(", then %q and nothing else", strings.Join(es.after, " "))
	}
	return s + ", then nothing else"
}

// shortType is a type name as a finding says it: a qualified name's
// package path cut to its last element.
func shortType(typ string) string {
	if i := strings.LastIndex(typ, "/"); i >= 0 {
		return typ[i+1:]
	}
	return typ
}

// exactLit checks, in a runner with exact shapes, a composite literal. A
// literal with a keyed args: field whose value is a []string literal led by
// an exact shape's words must also set dir: to the Arg() of the function's
// unchanged parameter of the shape's dir type, or to the shape's unshadowed
// package constant holding its pinned folder. Any other []string literal led
// by those words, appended to, spread or in an unkeyed literal, is refused,
// so the shape can't be reached around those checks.
func (c *fileChecker) exactLit(lit *ast.CompositeLit) {
	if !c.isRunner || len(c.runner.exactShapes) == 0 {
		return
	}
	var args *ast.CompositeLit
	var dir, store ast.Expr
	for _, el := range lit.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		switch key, _ := kv.Key.(*ast.Ident); {
		case key == nil:
		case key.Name == "args":
			args, _ = kv.Value.(*ast.CompositeLit)
		case key.Name == "dir":
			dir = kv.Value
		case key.Name == storeField && c.pkg == kotoPkg:
			store = kv.Value
		}
	}
	if args == nil || !isStringSlice(args.Type) {
		c.storeOf(lit, store, exactShape{}, false)
	} else {
		es, ok := c.exactShapeFor(args.Elts)
		c.storeOf(lit, store, es, ok)
		if ok {
			c.exactArg[args] = true
			switch {
			case es.dirConst != "":
				if !c.isPinnedDir(dir, es) {
					c.add(RuleRunDir, lit.Pos(), fmt.Sprintf("%s command %q must run from dir: set to the package constant %s, %q", c.runner.program, strings.Join(es.words, " "), es.dirConst, es.dirValue))
				}
			case es.dirIsValue:
				value := ""
				if n := len(es.words); len(args.Elts) > n {
					value, _ = argCall(args.Elts[n])
				}
				if d, ok := argCall(dir); !ok || d != value || !c.isParam(d, es.value) {
					c.add(RuleRunDir, lit.Pos(), fmt.Sprintf("%s command %q must run from dir: set to the Arg() of the same unchanged %s parameter whose Arg() is its value", c.runner.program, strings.Join(es.words, " "), es.value))
				}
			default:
				if d, ok := argCall(dir); !ok || !c.isParam(d, es.dir) {
					c.add(RuleRunDir, lit.Pos(), fmt.Sprintf("%s command %q must run from dir: set to the Arg() of the function's unchanged %s parameter", c.runner.program, strings.Join(es.words, " "), es.dir))
				}
			}
		}
	}
	if !isStringSlice(lit.Type) || c.exactArg[lit] {
		return
	}
	if es, ok := c.exactShapeOf(c.leadWords(lit.Elts)); ok {
		c.add(RuleRunnerArgs, lit.Pos(), fmt.Sprintf("%s command %q must be the keyed args: value of an invocation literal itself, never appended to, spread or unkeyed", c.runner.program, strings.Join(es.words, " ")))
	}
}

// validatedType returns the validated type e names and the constructor
// that alone may build one with a value: the type's plain name inside its
// own package, or its qualified name in any other.
func (c *fileChecker) validatedType(e ast.Expr) (string, string, bool) {
	if id, ok := e.(*ast.Ident); ok {
		ctor, ok := validatedTypes[c.pkg][id.Name]
		return id.Name, ctor, ok
	}
	if p, name, ok := c.qualified(e); ok {
		ctor, ok := validatedTypes[p][name]
		return name, ctor, ok
	}
	return "", "", false
}

// validatedLit refuses a composite literal of a validated type that holds
// a value outside the type's own constructor, in its own package or any
// other, the elided literals in an array, slice or map of the type
// included.
func (c *fileChecker) validatedLit(lit *ast.CompositeLit) {
	check := func(l *ast.CompositeLit, typ ast.Expr) {
		name, ctor, ok := c.validatedType(typ)
		if !ok || len(l.Elts) == 0 || (c.fn == ctor && c.fnDecl != nil && c.fnDecl.Recv == nil && validatedTypes[c.pkg][name] == ctor) {
			return
		}
		c.add(RuleValidatedLit, l.Pos(), fmt.Sprintf("a %s literal with a value is built outside %s, so its value skips the check", name, ctor))
	}
	if lit.Type != nil {
		check(lit, lit.Type)
	}
	// elided checks an element whose type the container gives, written
	// with its type left out, as {"x"} or &{"x"}.
	elided := func(e, typ ast.Expr) {
		if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
			e = u.X
		}
		if inner, ok := e.(*ast.CompositeLit); ok && inner.Type == nil {
			check(inner, derefType(typ))
		}
	}
	for _, el := range lit.Elts {
		kv, isKV := el.(*ast.KeyValueExpr)
		switch t := lit.Type.(type) {
		case *ast.ArrayType:
			if isKV {
				el = kv.Value
			}
			elided(el, t.Elt)
		case *ast.MapType:
			if isKV {
				elided(kv.Key, t.Key)
				elided(kv.Value, t.Value)
			}
		}
	}
}

// derefType is typ without a leading pointer.
func derefType(typ ast.Expr) ast.Expr {
	if star, ok := typ.(*ast.StarExpr); ok {
		return star.X
	}
	return typ
}

// isPinnedDir reports whether dir is the plain name of the exact shape's
// package constant, holding its pinned folder, and no name declared in the
// function being checked, closures included, shadows it.
func (c *fileChecker) isPinnedDir(dir ast.Expr, es exactShape) bool {
	id, ok := dir.(*ast.Ident)
	if !ok || id.Name != es.dirConst || c.consts[es.dirConst] != es.dirValue || c.fnDecl == nil {
		return false
	}
	return c.timesDeclared(es.dirConst) == 0
}

// typeName names the type expression e as isParam's typ does: a plain
// name, or an imported type's package path, a dot and its name. Any other
// type, a pointer or a slice among them, has no name.
func (c *fileChecker) typeName(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	if p, name, ok := c.qualified(e); ok {
		return p + "." + name
	}
	return ""
}

// isParam reports whether name is a parameter of the function being checked,
// declared with the type typ, and never assigned, redeclared or has its
// address taken in the function's body, closures included. typ is a plain
// name for a type of the file's own package, or a package path, a dot and
// a name for an imported one, which the parameter names through the
// file's import of that path.
func (c *fileChecker) isParam(name, typ string) bool {
	fn := c.fnDecl
	if fn == nil || fn.Type.Params == nil || fn.Body == nil {
		return false
	}
	declared := false
	for _, f := range fn.Type.Params.List {
		if c.typeName(f.Type) != typ {
			continue
		}
		for _, n := range f.Names {
			if n.Name == name {
				declared = true
			}
		}
	}
	if !declared {
		return false
	}
	changed := false
	names := func(ids []*ast.Ident) {
		for _, id := range ids {
			if id.Name == name {
				changed = true
			}
		}
	}
	fields := func(l *ast.FieldList) {
		if l == nil {
			return
		}
		for _, f := range l.List {
			names(f.Names)
		}
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, l := range n.Lhs {
				if id := rootIdent(l); id != nil && id.Name == name {
					changed = true
				}
			}
		case *ast.IncDecStmt:
			if id := rootIdent(n.X); id != nil && id.Name == name {
				changed = true
			}
		case *ast.RangeStmt:
			for _, e := range []ast.Expr{n.Key, n.Value} {
				if id := rootIdent(e); id != nil && id.Name == name {
					changed = true
				}
			}
		case *ast.ValueSpec:
			names(n.Names)
		case *ast.FuncLit:
			fields(n.Type.Params)
			fields(n.Type.Results)
		case *ast.UnaryExpr:
			if id := rootIdent(n.X); n.Op == token.AND && id != nil && id.Name == name {
				changed = true
			}
		}
		return true
	})
	return !changed
}

// rootIdent returns the name an assignable expression starts from: x for x,
// x.f, x[i], *x and (x).
func rootIdent(e ast.Expr) *ast.Ident {
	for {
		switch v := e.(type) {
		case *ast.Ident:
			return v
		case *ast.SelectorExpr:
			e = v.X
		case *ast.IndexExpr:
			e = v.X
		case *ast.StarExpr:
			e = v.X
		case *ast.ParenExpr:
			e = v.X
		default:
			return nil
		}
	}
}

// constWord returns the value of a string literal or of a string package
// constant that no name in the function hides.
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
		return v, ok && v != "" && c.timesDeclared(e.Name) == 0
	}
	return "", false
}

// fixedArg reports whether e is a string literal, a package constant that no
// name in the function hides, or a call of a no-argument Arg method.
func (c *fileChecker) fixedArg(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.BasicLit:
		return e.Kind == token.STRING
	case *ast.Ident:
		_, ok := c.consts[e.Name]
		return ok && c.timesDeclared(e.Name) == 0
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

// assign refuses, in a runner, any assignment to an args field after the
// literal that set it, and to an exec.Cmd's Args. In a runner with exact
// shapes of either kind it also refuses an assignment to a dir field after the literal,
// and an exec.Cmd's Dir set from anything but an invocation's dir.
func (c *fileChecker) assign(as *ast.AssignStmt) {
	if !c.isRunner {
		return
	}
	for i, lhs := range as.Lhs {
		sel, ok := lhs.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		switch {
		case sel.Sel.Name == "args" || sel.Sel.Name == "Args":
			c.add(RuleRunnerArgs, lhs.Pos(), c.runner.program+"'s arguments are set once, in an args literal")
		case c.dirRules() && sel.Sel.Name == "dir":
			c.add(RuleRunDir, lhs.Pos(), "an invocation's dir is set once, in its literal")
		case c.dirRules() && sel.Sel.Name == "Dir":
			var v ast.Expr
			if i < len(as.Rhs) {
				v = as.Rhs[i]
			}
			if from, ok := v.(*ast.SelectorExpr); !ok || from.Sel.Name != "dir" {
				c.add(RuleRunDir, lhs.Pos(), "an exec.Cmd's Dir must be an invocation's dir")
			}
		}
	}
}

// dirRules reports whether the runner holds an invocation's dir to its
// literal and an exec.Cmd's Dir to an invocation's dir: one with exact
// shapes, of either kind, or with spread does.
func (c *fileChecker) dirRules() bool {
	return c.runner.spread != "" || c.runner.exact || len(c.runner.exactShapes) > 0
}

// program checks that argument i of an exec call is the literal name of
// the program the package's runner may start. Outside a runner no program
// may be started.
func (c *fileChecker) program(call *ast.CallExpr, i int) {
	if len(call.Args) <= i {
		c.add(RuleProgramName, call.Pos(), "exec call without a program name")
		return
	}
	if !c.isRunner {
		c.add(RuleProgramName, call.Pos(), "a program is started outside "+runnerPkgs())
		return
	}
	lit, ok := call.Args[i].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING || lit.Value != strconv.Quote(c.runner.program) {
		c.add(RuleProgramName, call.Pos(), fmt.Sprintf("the program must be the literal %q in %s", c.runner.program, c.pkg))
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
