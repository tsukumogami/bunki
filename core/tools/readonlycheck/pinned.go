package main

import (
	"crypto/sha256"
	"encoding/hex"
	"go/ast"
	"go/token"
	"go/types"
)

// child runs a program with a session's own arguments, and the rules on syntax
// can miss an indirect way to change which: a shadowed name, a type parameter,
// an exec.Cmd filled in by a decoder. So commandFile alone holds what child
// starts, and that file and the one that uses unsafe must be, byte for byte,
// the source whose digest is here. The rest of the package has no os/exec, no
// exec.Cmd to reach and no call of uncheckedStart, and no package has reflect.
//
// The other rules still read both files, so a new digest can't bring in
// another program or shape by oversight. Change a digest only after a careful
// review of what the changed file can start; the violation says how.
//
// niwarun and kotorun aren't pinned, and the package comment says where all of
// this ends.
var pinned = map[string]string{
	commandFile: "f6270ad3932e17830cd2e5176cfce4cfe66c6db9f966a1287ce3221ed323c98d",
	sysctlFile:  "163f5066d86157436efceb26cfd7e98865e68df70246cf001b352572ba0d7826",
}

// storeDigest is the SHA-256 of kotostore's settings.go, the one file of that
// package. Its Read and pick hold a session's settings before they are in their
// type, where no rule on syntax can follow them, and what another function, file
// or exported name there could hand on is as hard to see. So the file is pinned
// like child's, and a second one refused. Change the digest only after reading
// where every value goes.
var storeDigest = "64d5f15a43110ce448af8d7a3dadaaa0792559b5ff54c3f746f0096c71fb622a"

// pinStore holds the store settings' package to its one reviewed file.
func (c *fileChecker) pinStore(name string, src []byte, file *ast.File) {
	if c.pkg != storePkg {
		return
	}
	if name != storeFile {
		c.add(RulePinned, file.Pos(), storePkg+" may hold "+storeFile+" and no other file, since only that one is reviewed byte for byte")
		return
	}
	sum := sha256.Sum256(src)
	if got := hex.EncodeToString(sum[:]); got != storeDigest {
		c.add(RulePinned, file.Pos(), name+" changed since it was reviewed. Read with care where the change lets a session's store settings go, then set storeDigest in core/tools/readonlycheck/pinned.go to "+got)
	}
}

const (
	commandFile    = "command.go"
	uncheckedStart = "runCommand"
)

// pin checks one file of child against the rules above.
func (c *fileChecker) pin(name string, src []byte, file *ast.File) {
	if c.pkg != childPkg {
		return
	}
	if want, ok := pinned[name]; ok {
		sum := sha256.Sum256(src)
		if got := hex.EncodeToString(sum[:]); got != want {
			c.add(RulePinned, file.Pos(), name+" changed since it was reviewed. Review with care what the change lets "+childPkg+" start or read, then set its digest in core/tools/readonlycheck/pinned.go to "+got)
		}
	}
	if name != commandFile {
		for _, imp := range file.Imports {
			if imp.Path.Value == `"os/exec"` || imp.Path.Value == "`os/exec`" {
				c.add(RuleExecImport, imp.Pos(), "only "+commandFile+" may import os/exec in "+childPkg)
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == uncheckedStart {
				c.add(RuleUncheckedStart, id.Pos(), "only "+commandFile+" may name "+uncheckedStart+", which starts a program with arguments it doesn't check")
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
