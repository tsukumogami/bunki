package main

import (
	"go/ast"
	"go/token"
	"slices"
)

// indirect refuses the ways around the rules on what a runner starts. Those
// rules read a direct call of an exec function, a literal and a plain
// assignment; the same thing written another way, as a function value, a
// pointer to a field, a second name for a type or a name that hides another,
// would pass them unseen. It reads syntax only, so it holds the source to
// forms the other rules can read rather than following values.
func (c *fileChecker) indirect(file *ast.File) {
	for _, imp := range file.Imports {
		if imp.Name != nil && imp.Name.Name == "." {
			c.add(RuleDotImport, imp.Pos(), "a dot import hides which package a name is from")
		}
	}
	if !c.isRunner {
		return
	}
	for _, decl := range file.Decls {
		c.fn, c.fnDecl = "", nil
		if fd, ok := decl.(*ast.FuncDecl); ok {
			c.fn, c.fnDecl = fd.Name.Name, fd
			if fd.Recv == nil && fd.Name.Name == "append" {
				c.add(RuleRunnerArgs, fd.Pos(), "append may not be redefined")
			}
		}
		// A node is seen before what it holds, so it can mark the parts it
		// uses in the one way they may be.
		fine := map[ast.Node]bool{}
		ast.Inspect(decl, func(n ast.Node) bool {
			for _, id := range declaredNames(n) {
				switch id.Name {
				case "append", "string":
					c.add(RuleRunnerArgs, id.Pos(), id.Name+" may not be redefined")
				case "find":
					c.add(RuleCmdPath, id.Pos(), "only a function or a method may be named find")
				}
			}
			switch n := n.(type) {
			case *ast.CallExpr:
				c.indirectCall(n, fine)
				if c.fnDecl == nil && c.isExec(n.Fun, "Command", "CommandContext") {
					c.add(RuleRunnerCmd, n.Pos(), "a runner makes its command inside a function, never in a package variable another package could change")
				}
			case *ast.StarExpr:
				// The function that makes a command also runs it. A result,
				// a field or a parameter of this type would let another
				// package, which needs no import of os/exec to do it, change
				// the program and its arguments first.
				if c.isExec(n.X, "Cmd") {
					fine[n.X] = true
					c.add(RuleRunnerCmd, n.Pos(), "a runner may not name *exec.Cmd: its command stays in the function that makes it, so nothing else can change what it starts")
				}
			case *ast.SelectorExpr:
				if !fine[n] {
					c.indirectUse(n)
				}
			case *ast.UnaryExpr:
				if n.Op == token.AND {
					c.fieldSet(n.X, true)
				}
			case *ast.AssignStmt:
				for _, l := range n.Lhs {
					// assign and cmdPath read a plain x.f.
					_, plain := l.(*ast.SelectorExpr)
					c.fieldSet(l, !plain)
				}
			case *ast.RangeStmt:
				if n.Tok == token.ASSIGN {
					c.fieldSet(n.Key, true)
					c.fieldSet(n.Value, true)
				}
			case *ast.TypeSpec:
				if n.Name.Name == "invocation" {
					fine[n.Type] = true
				}
				c.derivedType(n)
			case *ast.StructType:
				if !fine[n] {
					c.fieldNames(n.Fields)
				}
			case *ast.InterfaceType:
				c.fieldNames(n.Methods)
			case *ast.ArrayType:
				c.manyInvocations(n.Elt)
			case *ast.MapType:
				c.manyInvocations(n.Key)
				c.manyInvocations(n.Value)
			}
			return true
		})
	}
}

// isExec reports whether e is one of os/exec's names.
func (c *fileChecker) isExec(e ast.Expr, names ...string) bool {
	p, name, ok := c.qualified(e)
	return ok && p == "os/exec" && slices.Contains(names, name)
}

// indirectCall marks what a call uses as it may, an exec function called by
// its own name, an invocation's args spread into it and a validated value's
// Args(), and refuses a conversion to a validated type.
func (c *fileChecker) indirectCall(call *ast.CallExpr, fine map[ast.Node]bool) {
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Args" {
		fine[sel] = true
	}
	if c.isExec(call.Fun, "Command", "CommandContext", "LookPath") {
		fine[call.Fun] = true
		if n := len(call.Args); n > 0 && call.Ellipsis.IsValid() {
			fine[call.Args[n-1]] = true
		}
	}
	if name, ctor, ok := c.validatedType(derefType(ast.Unparen(call.Fun))); ok {
		c.add(RuleValidatedLit, call.Pos(), "a "+name+" is converted from another value outside "+ctor+", so its value skips the check")
	}
}

// indirectUse refuses an exec function that isn't called where it is named,
// an exec.Cmd that isn't behind a pointer, which only exec.Command and
// exec.CommandContext give, and a list of arguments read anywhere but in the
// exec call: a second name for the list can change it.
func (c *fileChecker) indirectUse(sel *ast.SelectorExpr) {
	name := sel.Sel.Name
	switch {
	case c.isExec(sel, "Command", "CommandContext", "LookPath"):
		c.add(RuleProgramName, sel.Pos(), "exec."+name+" may only be called by that name, never kept as a value or put in parentheses")
	case c.isExec(sel, "Cmd"):
		c.add(RuleRunnerArgs, sel.Pos(), "an exec.Cmd is made only by exec.Command or exec.CommandContext")
	case (name == "args" || name == "Args") && !c.launchArgs(sel):
		c.add(RuleRunnerArgs, sel.Pos(), "a program's arguments are used only where an exec call spreads them")
	case c.validated[name] && !c.validatedMethod():
		c.add(RuleValidatedLit, sel.Pos(), "a validated type's list is read only by its own methods")
	}
}

// launchArgs reports whether sel is the Args of child's Launch, the caller's
// arguments before NewArgs has checked them: a field of the function's own
// Launch parameter or receiver, whose name nothing in the function hides.
func (c *fileChecker) launchArgs(sel *ast.SelectorExpr) bool {
	id, ok := sel.X.(*ast.Ident)
	if !ok || c.pkg != childPkg || c.fnDecl == nil || c.timesDeclared(id.Name) != 1 {
		return false
	}
	for _, l := range []*ast.FieldList{c.fnDecl.Recv, c.fnDecl.Type.Params} {
		if l == nil {
			continue
		}
		for _, f := range l.List {
			if c.typeName(f.Type) == "Launch" && slices.ContainsFunc(f.Names, func(n *ast.Ident) bool { return n.Name == id.Name }) {
				return true
			}
		}
	}
	return false
}

// validatedMethod reports whether the function is a method of a validated
// type.
func (c *fileChecker) validatedMethod() bool {
	if c.fnDecl == nil || c.fnDecl.Recv == nil {
		return false
	}
	_, _, ok := c.validatedType(derefType(c.fnDecl.Recv.List[0].Type))
	return ok
}

// fieldSet refuses e as the target of an assignment or of &. A validated
// type's field is never one. An exec.Cmd's Path and a folder aren't when
// unread, which says the rules on those don't read this form.
func (c *fileChecker) fieldSet(e ast.Expr, unread bool) {
	sel, ok := setField(e)
	if !ok {
		return
	}
	name := sel.Sel.Name
	_, field := c.validated[name]
	switch {
	case field:
		c.add(RuleValidatedLit, sel.Pos(), "a validated type's field is set only in the literal its constructor builds")
	case unread && name == "Path":
		c.add(RuleCmdPath, sel.Pos(), "an exec.Cmd's Path is set only by a plain assignment from the package's find()")
	case unread && c.dirRules() && (name == "dir" || name == "Dir"):
		c.add(RuleRunDir, sel.Pos(), "a folder to run in is set only in an invocation's literal, and by a plain assignment to an exec.Cmd's Dir")
	}
}

// setField returns the field e is, or is an element of.
func setField(e ast.Expr) (*ast.SelectorExpr, bool) {
	for {
		switch v := e.(type) {
		case *ast.SelectorExpr:
			return v, true
		case *ast.ParenExpr:
			e = v.X
		case *ast.IndexExpr:
			e = v.X
		case *ast.SliceExpr:
			e = v.X
		case *ast.StarExpr:
			e = v.X
		default:
			return nil, false
		}
	}
}

// derivedType refuses another name for, or a type made from, invocation or a
// validated type: a literal of that one isn't checked.
func (c *fileChecker) derivedType(spec *ast.TypeSpec) {
	typ := ast.Unparen(spec.Type)
	if id, ok := typ.(*ast.Ident); ok && id.Name == "invocation" {
		c.add(RuleRunnerArgs, spec.Pos(), "no type may be made from invocation")
	}
	if name, _, ok := c.validatedType(typ); ok {
		c.add(RuleValidatedLit, spec.Pos(), "no type may be made from "+name)
	}
}

// fieldNames refuses an args field in any type but invocation, whose spread
// into an exec call would pass for an invocation's, and a find that isn't
// this package's function or method.
func (c *fileChecker) fieldNames(l *ast.FieldList) {
	for _, f := range l.List {
		for _, id := range f.Names {
			switch id.Name {
			case "args":
				c.add(RuleRunnerArgs, id.Pos(), "only invocation may have an args field")
			case "find":
				c.add(RuleCmdPath, id.Pos(), "only a function or a method may be named find")
			}
		}
	}
}

// manyInvocations refuses a list or map of invocations, whose literals leave
// the type out.
func (c *fileChecker) manyInvocations(elt ast.Expr) {
	if id, ok := derefType(elt).(*ast.Ident); ok && id.Name == "invocation" {
		c.add(RuleRunnerArgs, elt.Pos(), "an invocation is written on its own, with its type")
	}
}

// declaredNames returns the names n itself declares: variables, constants,
// types, parameters and results, but not a function's own name or a field's.
func declaredNames(n ast.Node) []*ast.Ident {
	var out []*ast.Ident
	exprs := func(es ...ast.Expr) {
		for _, e := range es {
			if id, ok := e.(*ast.Ident); ok {
				out = append(out, id)
			}
		}
	}
	fields := func(ls ...*ast.FieldList) {
		for _, l := range ls {
			if l == nil {
				continue
			}
			for _, f := range l.List {
				out = append(out, f.Names...)
			}
		}
	}
	switch n := n.(type) {
	case *ast.AssignStmt:
		if n.Tok == token.DEFINE {
			exprs(n.Lhs...)
		}
	case *ast.RangeStmt:
		if n.Tok == token.DEFINE {
			exprs(n.Key, n.Value)
		}
	case *ast.ValueSpec:
		out = append(out, n.Names...)
	case *ast.TypeSpec:
		out = append(out, n.Name)
	case *ast.FuncDecl:
		fields(n.Recv, n.Type.Params, n.Type.Results)
	case *ast.FuncLit:
		fields(n.Type.Params, n.Type.Results)
	}
	return out
}

// timesDeclared counts the declarations of name in the function being
// checked, its parameters and closures included.
func (c *fileChecker) timesDeclared(name string) int {
	if c.fnDecl == nil {
		return 0
	}
	count := 0
	ast.Inspect(c.fnDecl, func(n ast.Node) bool {
		for _, id := range declaredNames(n) {
			if id.Name == name {
				count++
			}
		}
		return true
	})
	return count
}

// sources maps each variable of fn to the values it is given there, with nil
// for a value that can't be read: a parameter's, a range's, or whatever a
// pointer to it may set.
func sources(fn *ast.FuncDecl) map[string][]ast.Expr {
	from := map[string][]ast.Expr{}
	note := func(e, v ast.Expr) {
		if e == nil {
			return
		}
		if id, ok := ast.Unparen(e).(*ast.Ident); ok {
			from[id.Name] = append(from[id.Name], v)
		}
	}
	// value is what the i-th of n names is given.
	value := func(i, n int, rhs []ast.Expr) ast.Expr {
		switch {
		case len(rhs) == n:
			return rhs[i]
		case len(rhs) == 1 && i == 0:
			return rhs[0]
		}
		return nil
	}
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for i, l := range n.Lhs {
				note(l, value(i, len(n.Lhs), n.Rhs))
			}
		case *ast.ValueSpec:
			for i, id := range n.Names {
				note(id, value(i, len(n.Names), n.Values))
			}
		case *ast.RangeStmt:
			note(n.Key, nil)
			note(n.Value, nil)
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				note(n.X, nil)
			}
		case *ast.FuncDecl, *ast.FuncLit:
			for _, id := range declaredNames(n) {
				note(id, nil)
			}
		}
		return true
	})
	return from
}

// validatedFields returns the fields of p's validated types, each true when
// it is a list.
func validatedFields(p Package, names []string) map[string]bool {
	out := map[string]bool{}
	for _, spec := range typeSpecs(p, names) {
		st, ok := spec.Type.(*ast.StructType)
		if _, is := validatedTypes[p.ImportPath][spec.Name.Name]; !ok || !is {
			continue
		}
		for _, f := range st.Fields.List {
			_, list := f.Type.(*ast.ArrayType)
			for _, id := range f.Names {
				out[id.Name] = out[id.Name] || list
			}
		}
	}
	return out
}
