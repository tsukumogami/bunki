package main

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// test is one test as its source has it.
type test struct {
	source string
	// refused says why the test can't be a proof whatever runs it: it's
	// always skipped, or skips on something the source doesn't settle.
	refused string
	// needs are the environment variables without which the test skips.
	needs []string
}

// findGoTest finds the top-level test function called name in a Go file.
func findGoTest(src, name string) (test, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil {
		return test{}, fmt.Errorf("the test can't be found: its file doesn't parse as Go: %v", err)
	}
	var fn *ast.FuncDecl
	for _, d := range file.Decls {
		f, ok := d.(*ast.FuncDecl)
		if !ok || f.Recv != nil || f.Name.Name != name {
			continue
		}
		if fn != nil {
			return test{}, fmt.Errorf("the name matches more than one test in its file")
		}
		fn = f
	}
	if fn == nil || fn.Body == nil {
		return test{}, fmt.Errorf("the test can't be found: its file has no top-level function of that name%s", ifRenamed("name"))
	}
	found := test{source: src[fset.Position(fn.Pos()).Offset:fset.Position(fn.End()).Offset]}
	t, ok := testParam(fn)
	if !ok {
		found.refused = "go test doesn't run it: it isn't a func Test...(t *testing.T)"
		return found, nil
	}
	found.refused, found.needs = goSkips(fn.Body, t)
	return found, nil
}

// testParam is the name of a test function's one parameter. ok is false for
// a function go test wouldn't run.
func testParam(fn *ast.FuncDecl) (string, bool) {
	rest, ok := strings.CutPrefix(fn.Name.Name, "Test")
	if r, _ := utf8.DecodeRuneInString(rest); !ok || unicode.IsLower(r) {
		return "", false
	}
	params := fn.Type.Params.List
	if len(params) != 1 || len(params[0].Names) != 1 {
		return "", false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return "", false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return params[0].Names[0].Name, ok && sel.Sel.Name == "T"
}

// goSkips reads the skips a test makes itself. One inside a function literal,
// a subtest's among them, isn't counted: the test around it still runs. A
// helper the test calls isn't followed.
func goSkips(body *ast.BlockStmt, t string) (refused string, needs []string) {
	vars := map[string]string{} // a local variable to the environment variable it holds
	for _, s := range body.List {
		switch s := s.(type) {
		case *ast.AssignStmt:
			noteEnv(vars, s)
		case *ast.ExprStmt:
			if isSkip(s.X, t) {
				return "the test is always skipped", nil
			}
		case *ast.IfStmt:
			if !skips(s, t) {
				continue
			}
			if a, ok := s.Init.(*ast.AssignStmt); ok {
				noteEnv(vars, a)
			}
			name := unsetCondition(vars, s.Cond)
			if name == "" || (s.Else != nil && skips(s.Else, t)) {
				return conditionalSkip, nil
			}
			needs = append(needs, name)
			continue
		}
		if skips(s, t) {
			return conditionalSkip, nil
		}
	}
	return "", needs
}

const conditionalSkip = "the test is skipped on a condition the check can't settle: only an environment variable being unset is allowed"

// noteEnv records x := os.Getenv("X"), and forgets a variable given another
// value.
func noteEnv(vars map[string]string, s *ast.AssignStmt) {
	for i, l := range s.Lhs {
		id, ok := l.(*ast.Ident)
		if !ok {
			continue
		}
		delete(vars, id.Name)
		if len(s.Lhs) == len(s.Rhs) {
			if name := getenv(s.Rhs[i]); name != "" {
				vars[id.Name] = name
			}
		}
	}
}

// getenv is X for os.Getenv("X"), and empty for anything else.
func getenv(e ast.Expr) string {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return ""
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Getenv" {
		return ""
	}
	if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "os" {
		return ""
	}
	return stringLit(call.Args[0])
}

func stringLit(e ast.Expr) string {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		return ""
	}
	return s
}

// unsetCondition is the environment variable cond compares with "", as in
// bin == "" or os.Getenv("X") == "", and empty for any other condition.
func unsetCondition(vars map[string]string, cond ast.Expr) string {
	b, ok := cond.(*ast.BinaryExpr)
	if !ok || b.Op != token.EQL {
		return ""
	}
	if lit, ok := b.Y.(*ast.BasicLit); !ok || lit.Value != `""` {
		return ""
	}
	if id, ok := b.X.(*ast.Ident); ok {
		return vars[id.Name]
	}
	return getenv(b.X)
}

// skips reports whether n holds a skip of t outside any function literal.
func skips(n ast.Node, t string) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			found = found || isSkip(n, t)
		}
		return !found
	})
	return found
}

func isSkip(e ast.Expr, t string) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == t && (sel.Sel.Name == "Skip" || sel.Sel.Name == "Skipf" || sel.Sel.Name == "SkipNow")
}

// builtOnLinux reports whether go test on the core job's runner compiles the
// file: a _darwin_test.go, or one under //go:build windows, isn't.
func builtOnLinux(dir, name, src string, tags []string) bool {
	ctx := build.Default
	ctx.GOOS, ctx.GOARCH, ctx.CgoEnabled, ctx.BuildTags = "linux", "amd64", true, tags
	ctx.OpenFile = func(string) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(src)), nil }
	ok, err := ctx.MatchFile(dir, name)
	return ok && err == nil
}
