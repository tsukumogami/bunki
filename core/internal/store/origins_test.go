package store

import (
	"fmt"
	"go/ast"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// entryTypes has one of every type a key can hold. TestEntryTypesAreAll
// compares it with the package's source.
var entryTypes = []Value{List{}, Session{}, Talk{}, Needs{}, Raiser{}, Steps{}, Lineage{}}

// structsIn finds every struct type a value of the given types can hold,
// those of the package time aside, by the type's name.
func structsIn(t *testing.T, roots ...reflect.Type) map[string]reflect.Type {
	t.Helper()
	found := map[string]reflect.Type{}
	var walk func(reflect.Type)
	walk = func(typ reflect.Type) {
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array:
			walk(typ.Elem())
		case reflect.Map:
			walk(typ.Key())
			walk(typ.Elem())
		case reflect.Struct:
			if typ == reflect.TypeFor[time.Time]() {
				return
			}
			if other, seen := found[typ.Name()]; seen {
				if other != typ {
					t.Fatalf("%v and %v have one name, so the origins can't tell them apart", other, typ)
				}
				return
			}
			found[typ.Name()] = typ
			for i := range typ.NumField() {
				walk(typ.Field(i).Type)
			}
		}
	}
	for _, root := range roots {
		walk(root)
	}
	return found
}

// jsonFields are a struct's own fields by JSON name. A struct embedded with
// no name of its own isn't one: its type is walked for itself.
func jsonFields(typ reflect.Type) map[string]reflect.StructField {
	fields := map[string]reflect.StructField{}
	for i := range typ.NumField() {
		f := typ.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		switch {
		case name == "-", f.Anonymous && name == "":
		case name == "":
			fields[f.Name] = f
		default:
			fields[name] = f
		}
	}
	return fields
}

// checkOrigins lists what's wrong with a table of origins for the values of
// the given types.
func checkOrigins(t *testing.T, table []origin, roots ...reflect.Type) []string {
	t.Helper()
	structs := structsIn(t, roots...)
	seen := map[string]source{}
	var faults []string
	for _, row := range table {
		typ, ok := structs[row.Type]
		if !ok {
			faults = append(faults, row.Type+" is in no entry")
			continue
		}
		fields := jsonFields(typ)
		for _, name := range row.Fields {
			at := row.Type + "." + name
			if _, ok := fields[name]; !ok {
				faults = append(faults, at+" doesn't exist")
			}
			if first, twice := seen[at]; twice {
				faults = append(faults, fmt.Sprintf("%s has two origins, %s and %s", at, first, row.From))
			}
			seen[at] = row.From
		}
	}
	for name, typ := range structs {
		for field := range jsonFields(typ) {
			if seen[name+"."+field] == "" {
				faults = append(faults, name+"."+field+" has no origin")
			}
		}
	}
	slices.Sort(faults)
	return faults
}

func rootTypes() []reflect.Type {
	var roots []reflect.Type
	for _, v := range entryTypes {
		roots = append(roots, reflect.TypeOf(v))
	}
	return roots
}

// Every field of every entry type has one origin, and the table names no
// field that isn't there.
func TestOrigins(t *testing.T) {
	for _, fault := range checkOrigins(t, origins, rootTypes()...) {
		t.Error(fault)
	}
}

// The check itself finds each kind of fault.
func TestOriginsPlanted(t *testing.T) {
	type Inner struct {
		Deep string `json:"deep"`
	}
	type Planted struct {
		A     string  `json:"a"`
		Inner []Inner `json:"inner"`
	}
	cases := []struct {
		name  string
		table []origin
		want  []string
	}{
		{"complete", []origin{{"Planted", fromNiwa, []string{"a", "inner"}}, {"Inner", fromKoto, []string{"deep"}}}, nil},
		{"a field with none", []origin{{"Planted", fromNiwa, []string{"inner"}}, {"Inner", fromKoto, []string{"deep"}}}, []string{"Planted.a has no origin"}},
		{"a field inside a list with none", []origin{{"Planted", fromNiwa, []string{"a", "inner"}}}, []string{"Inner.deep has no origin"}},
		{"a field with two", []origin{{"Planted", fromNiwa, []string{"a", "inner"}}, {"Planted", fromKoto, []string{"a"}}, {"Inner", fromKoto, []string{"deep"}}}, []string{"Planted.a has two origins, niwa and koto"}},
		{"a field that's gone", []origin{{"Planted", fromNiwa, []string{"a", "b", "inner"}}, {"Inner", fromKoto, []string{"deep"}}}, []string{"Planted.b doesn't exist"}},
		{"a type that's gone", []origin{{"Planted", fromNiwa, []string{"a", "inner"}}, {"Inner", fromKoto, []string{"deep"}}, {"Old", fromKoto, []string{"a"}}}, []string{"Old is in no entry"}},
	}
	for _, c := range cases {
		if got := checkOrigins(t, c.table, reflect.TypeFor[Planted]()); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// entryTypes, which the other tests walk, has every type that is a Value.
func TestEntryTypesAreAll(t *testing.T) {
	var declared, listed []string
	for _, f := range sources(t) {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv != nil && fn.Name.Name == "value" {
				declared = append(declared, fmt.Sprint(fn.Recv.List[0].Type))
			}
		}
	}
	for _, v := range entryTypes {
		listed = append(listed, reflect.TypeOf(v).Name())
	}
	slices.Sort(declared)
	slices.Sort(listed)
	if !slices.Equal(declared, listed) {
		t.Errorf("the package's values are %q, and the tests walk %q", declared, listed)
	}
}

// The names koto may be run with stay in bunki-core: no entry can hold one of
// kotorun's types, a raiser's name as koto wrote it among them.
func TestNoEntryHoldsAKotoName(t *testing.T) {
	kotos := reflect.TypeFor[kotorun.SessionName]().PkgPath()
	in := func(roots ...reflect.Type) (names []string) {
		for name, typ := range structsIn(t, roots...) {
			if typ.PkgPath() == kotos {
				names = append(names, name)
			}
		}
		return names
	}
	if names := in(rootTypes()...); len(names) != 0 {
		t.Errorf("entries hold %q", names)
	}
	type planted struct{ By []kotorun.SessionName }
	if names := in(reflect.TypeFor[planted]()); !slices.Equal(names, []string{"SessionName"}) {
		t.Errorf("in an entry with such a name the walk finds %q", names)
	}
}

// A session has the task entry's fields as its own, its held message among
// them, and the message beside that one. No entry holds a task entry, or a held
// message in the form of the page's list.
func TestSessionDeclaresItsFields(t *testing.T) {
	session := jsonFields(reflect.TypeFor[Session]())
	if beside, ok := session["held_beside"]; !ok || beside.Type != reflect.TypeFor[*pagedata.Held]() {
		t.Errorf("a session's held_beside is %+v (there: %v), want a held message", beside, ok)
	}
	for name, want := range jsonFields(reflect.TypeFor[pagedata.TaskEntry]()) {
		got, ok := session[name]
		switch {
		case !ok:
			t.Errorf("a session has no %s of its own", name)
		case got.Type != want.Type || got.Tag != want.Tag:
			t.Errorf("a session's %s is a %v tagged %s, and the task entry's a %v tagged %s", name, got.Type, got.Tag, want.Type, want.Tag)
		}
	}
	for _, typ := range structsIn(t, rootTypes()...) {
		switch typ {
		case reflect.TypeFor[pagedata.TaskEntry](), reflect.TypeFor[pagedata.HeldTask]():
			t.Errorf("an entry holds a %v", typ)
		}
	}
}
