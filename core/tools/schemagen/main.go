// Command schemagen writes the JSON Schema of the task list document,
// schema/bunki.task-list.v1.json, from the Go types bunki-core encodes it
// with, so the committed schema can't drift from what the core serves.
//
// Run it from the repository root. With -check it writes nothing: it exits 1
// and prints the schema it would write when the committed file differs.
//
// It's test tooling, outside bunki-core's binary, so it may write files.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// Path is where the task list schema lives, from the repository root.
const Path = "schema/bunki.task-list.v1.json"

// ID is the schema's $id.
const ID = "https://github.com/tsukumogami/bunki/schema/bunki.task-list.v1.json"

func main() {
	check := flag.Bool("check", false, "compare with the committed schema instead of writing it")
	flag.Parse()

	out, err := Generate()
	if err != nil {
		fmt.Fprintf(os.Stderr, "schemagen: %v\n", err)
		os.Exit(1)
	}
	if !*check {
		if err := os.WriteFile(Path, out, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "schemagen: %v\n", err)
			os.Exit(1)
		}
		return
	}
	committed, err := os.ReadFile(Path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "schemagen: %v\n", err)
		os.Exit(1)
	}
	if !bytes.Equal(committed, out) {
		fmt.Fprintf(os.Stderr, "schemagen: %s doesn't match the Go types; run `go run ./core/tools/schemagen` and commit the result. It should read:\n%s", Path, out)
		os.Exit(1)
	}
	fmt.Printf("%s matches the Go types\n", Path)
}

// overrides replace the generated schema of a field, keyed by
// "<Go type name>.<json name>", where the Go type alone doesn't say enough.
var overrides = map[string]map[string]any{
	"TaskList.schema": {"const": pagedata.TaskListSchema, "type": "string"},
	"TaskList.mode":   {"enum": []string{string(tasks.ModeListing), string(tasks.ModeRecords)}, "type": "string"},
}

var timePtr = reflect.TypeOf((*time.Time)(nil))

// Generate returns the schema text, indented by two spaces and ending in a
// newline. Keys come out sorted, so the text is stable.
func Generate() ([]byte, error) {
	s, err := object(reflect.TypeOf(pagedata.TaskList{}))
	if err != nil {
		return nil, err
	}
	s["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	s["$id"] = ID
	s["title"] = pagedata.TaskListSchema
	out, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// object describes a struct: every field is required unless it's omitempty,
// and no other property is allowed.
func object(t reflect.Type) (map[string]any, error) {
	props := map[string]any{}
	required := []string{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" || !f.IsExported() {
			continue
		}
		if name == "" {
			return nil, fmt.Errorf("%s.%s has no json name", t.Name(), f.Name)
		}
		if s, ok := overrides[t.Name()+"."+name]; ok {
			props[name] = s
		} else {
			s, err := value(f.Type)
			if err != nil {
				return nil, fmt.Errorf("%s.%s: %w", t.Name(), f.Name, err)
			}
			props[name] = s
		}
		if !strings.Contains(opts, "omitempty") {
			required = append(required, name)
		}
	}
	sort.Strings(required)
	return map[string]any{
		"additionalProperties": false,
		"properties":           props,
		"required":             required,
		"type":                 "object",
	}, nil
}

func value(t reflect.Type) (map[string]any, error) {
	if t == timePtr {
		return map[string]any{"format": "date-time", "type": []string{"string", "null"}}, nil
	}
	switch t.Kind() {
	case reflect.String:
		return map[string]any{"type": "string"}, nil
	case reflect.Bool:
		return map[string]any{"type": "boolean"}, nil
	case reflect.Slice:
		items, err := value(t.Elem())
		if err != nil {
			return nil, err
		}
		return map[string]any{"items": items, "type": "array"}, nil
	case reflect.Struct:
		return object(t)
	}
	return nil, fmt.Errorf("no schema for Go type %s", t)
}
