package store

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// sources parses the package's files, tests left out.
func sources(t *testing.T) []*ast.File {
	t.Helper()
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		t.Fatal("no source was read")
	}
	return files
}

// commit commits and fails the test unless that changed something.
func commit(t *testing.T, s *Store, put map[Key]Value, drop ...Key) uint64 {
	t.Helper()
	seq, changed := s.Commit(put, drop)
	if !changed {
		t.Fatalf("a commit of %d entries and %d drops changed nothing", len(put), len(drop))
	}
	return seq
}

func session(id, workspace, name string) Session {
	return Session{ID: id, Name: name, WorkspaceRoot: workspace}
}

// The store holds what was last committed, numbers go up by one, and a commit
// that puts and drops one key puts it.
func TestCommitAndGet(t *testing.T) {
	s := New()
	if _, held := s.Get(ListKey); held {
		t.Fatal("an empty store holds a list")
	}
	if seq := commit(t, s, map[Key]Value{SessionKey("a"): session("a", "/w", "one"), SessionKey("b"): session("b", "/w", "two")}); seq != 1 {
		t.Fatalf("the first commit is number %d", seq)
	}
	if seq := commit(t, s, map[Key]Value{SessionKey("a"): session("a", "/w", "new")}, SessionKey("a"), SessionKey("b")); seq != 2 {
		t.Fatalf("the second commit is number %d", seq)
	}
	if v, _ := s.Get(SessionKey("a")); v == nil || v.(Session).Name != "new" {
		t.Errorf("the store holds %+v", v)
	}
	if v, held := s.Get(SessionKey("b")); held {
		t.Errorf("a dropped session is still there: %+v", v)
	}
}

// Values that encode to the bytes already held aren't a change, whatever they
// are in memory: no number, and nothing for a reader to wake on.
func TestEqualCommitIsNone(t *testing.T) {
	s := New()
	raised := func() *time.Time {
		at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		return &at
	}
	values := func() map[Key]Value {
		one := session("a", "/w", "one")
		one.Created = raised()
		// A wait that couldn't be read is sent as its status alone.
		one.WaitAnswer = &pagedata.WaitDoc{Status: pagedata.WaitUnreadable}
		return map[Key]Value{
			ListKey:         List{Sessions: []string{"a"}},
			SessionKey("a"): one,
			TalkKey("a"):    talk("r", 0, "p", "q"),
		}
	}
	first := commit(t, s, values())
	news := s.news

	again := values()
	one := again[SessionKey("a")].(Session)
	one.WaitAnswer.Reason = "left out of what's sent"
	if seq, changed := s.Commit(again, []Key{SessionKey("gone")}); changed || seq != first {
		t.Errorf("equal values made commit %d, changed %v, after commit %d", seq, changed, first)
	}
	if seq, changed := s.Commit(nil, nil); changed || seq != first {
		t.Errorf("an empty commit is %d, changed %v", seq, changed)
	}
	if s.news != news {
		t.Error("a commit that changed nothing woke the readers")
	}

	again[ListKey] = List{Sessions: []string{"a", "b"}}
	if seq := commit(t, s, again); seq != first+1 {
		t.Errorf("the next change is commit %d, after %d", seq, first)
	}
	if s.news == news {
		t.Error("a change didn't wake the readers")
	}
	if e := s.entries[SessionKey("a")]; e.seq != first {
		t.Errorf("an entry left as it was has number %d, not %d", e.seq, first)
	}
}

// A value under another kind's key, a pointer to one and one that can't be
// encoded are refused before anything is changed.
func TestCommitRefusesFaults(t *testing.T) {
	for name, put := range map[string]map[Key]Value{
		"another kind's key": {SessionKey("a"): List{}},
		"an unknown kind":    {"other/a": List{}},
		"a pointer":          {SessionKey("a"): &Session{}},
		"nothing":            {SessionKey("a"): nil},
		"nothing, no kind":   {"": nil},
		"can't be encoded":   {RaiserKey("a", "n"): Raiser{Wait: waitMet(func() {})}},
	} {
		t.Run(name, func(t *testing.T) {
			s := New()
			put[ListKey] = List{}
			defer func() {
				if recover() == nil {
					t.Error("the commit was taken")
				}
				if _, held := s.Get(ListKey); held {
					t.Error("part of the commit was taken")
				}
			}()
			s.Commit(put, nil)
		})
	}
}

// waitMet is a wait answer that waits for one item, with the given met.
func waitMet(met any) pagedata.WaitDoc {
	return pagedata.WaitDoc{Status: pagedata.WaitOK, Wait: &pagedata.WaitRecord{Items: []pagedata.WaitItem{{Met: met}}}}
}

// askingMet and askingContext are a caller's own code that uses the store,
// which would never return if the store called it with its lock held.
type askingMet struct{ s *Store }

func (m askingMet) MarshalJSON() ([]byte, error) {
	m.s.Get(ListKey)
	return []byte("true"), nil
}

type askingContext struct {
	context.Context
	s *Store
}

func (c askingContext) Done() <-chan struct{} {
	c.s.Get(ListKey)
	return c.Context.Done()
}

func (c askingContext) Err() error {
	c.s.Get(ListKey)
	return c.Context.Err()
}

func TestNothingOfACallersUnderTheLock(t *testing.T) {
	s := New()
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Commit(map[Key]Value{RaiserKey("a", "n"): Raiser{Wait: waitMet(askingMet{s})}}, nil)
		ctx, cancel := context.WithCancel(t.Context())
		r := s.Reader(Interest{})
		if _, err := r.Next(askingContext{ctx, s}); err != nil {
			t.Error(err)
		}
		time.AfterFunc(10*time.Millisecond, cancel)
		if _, err := r.Next(askingContext{ctx, s}); err != context.Canceled {
			t.Errorf("a reader whose context ended answered %v", err)
		}
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the store called its caller's code while it held its lock")
	}
}

// The package imports nothing that could open a file, start a process or dial,
// and of time it uses the type of a moment alone.
func TestMemoryOnly(t *testing.T) {
	allowed := []string{
		"bytes", "context", "encoding/json", "fmt", "slices", "strings", "sync", "time",
		"github.com/tsukumogami/bunki/core/internal/pagedata",
	}
	for _, f := range sources(t) {
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(allowed, path) || imp.Name != nil {
				t.Errorf("the package imports %s, which isn't known to be memory only", path)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == "time" && sel.Sel.Name != "Time" {
				t.Errorf("the package uses time.%s", sel.Sel.Name)
			}
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == "context" && sel.Sel.Name != "Context" {
				t.Errorf("the package uses context.%s, and a deadline reads the clock", sel.Sel.Name)
			}
			return true
		})
	}
}
