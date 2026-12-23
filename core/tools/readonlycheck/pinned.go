package main

import (
	"crypto/sha256"
	"encoding/hex"
	"go/ast"
	"go/token"
	"go/types"
)

// The rules on syntax can be got around by code written to get around them: a
// shadowed name, a type parameter, an exec.Cmd filled in by a decoder. So
// child, which runs a program with a session's own arguments, is held another
// way. commandFile alone holds what it starts, and that file and the one that
// uses unsafe must be, byte for byte, the source whose digest is here. The
// compiler keeps the rest of the package away from them: with no os/exec
// import and no use of commandField it can't make an exec.Cmd or reach one.
//
// The other rules still read both files, so a new digest can't bring in
// another program or shape by oversight. Change a digest only with a review of
// the file it's for; the violation prints the new one.
//
// niwarun and kotorun aren't pinned. Their rules catch a mistake, not code
// that sets out to hide one.
var pinned = map[string]string{
	commandFile: "3303f4af2739ecd89bf76e832c98817ea98163f181031adb10303c53f91b24c1",
	sysctlFile:  "d3dd76aa0a7e74c9cbe25b63a1d3bdbd822cce2fa60c861eb507c7716b62d4f8",
}

const (
	commandFile  = "command.go"
	commandField = "cmd"
)

// pin checks one file of child against the rules above.
func (c *fileChecker) pin(name string, src []byte, file *ast.File) {
	if c.pkg != childPkg {
		return
	}
	if want, ok := pinned[name]; ok {
		sum := sha256.Sum256(src)
		if got := hex.EncodeToString(sum[:]); got != want {
			c.add(RulePinned, file.Pos(), "the file isn't the source that was reviewed; its SHA-256 is "+got)
		}
	}
	if name != commandFile {
		for _, imp := range file.Imports {
			if imp.Path.Value == `"os/exec"` || imp.Path.Value == "`os/exec`" {
				c.add(RuleExecImport, imp.Pos(), "only "+commandFile+" may import os/exec in "+childPkg)
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == commandField {
				c.add(RuleCommandField, id.Pos(), "only "+commandFile+" may name "+commandField+", which holds the program it started")
			}
			return true
		})
	}
	// A package's own nil, append or string would change what the pinned
	// files mean without changing them.
	hides := func(id *ast.Ident) {
		if types.Universe.Lookup(id.Name) != nil {
			c.add(RulePinned, id.Pos(), "a package-level "+id.Name+" hides the predeclared one from "+commandFile)
		}
	}
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				hides(d.Name)
			}
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				continue
			}
			for _, spec := range d.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					hides(spec.Name)
				case *ast.ValueSpec:
					for _, id := range spec.Names {
						hides(id)
					}
				}
			}
		}
	}
}
