package wordcheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// coreSources reads every Go file bunki-core is built from: the packages
// under core/cmd and core/internal, tests left out. The tools under
// core/tools stand in for niwa and the harness, whose words aren't bunki's.
func coreSources(t *testing.T) map[string][]byte {
	t.Helper()
	sources := map[string][]byte{}
	for _, dir := range []string{"cmd", "internal"} {
		root := filepath.Join("..", "..", dir)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sources[filepath.ToSlash(path)] = src
			return nil
		})
		if err != nil {
			t.Fatalf("reading %s: %v", root, err)
		}
	}
	return sources
}

// TestCoreSaysSession is the check itself: no string literal of the core
// holds "task" outside the wire names.
func TestCoreSaysSession(t *testing.T) {
	sources := coreSources(t)
	// The lineage work's files are parsed with the rest, so the lineage
	// route's refusal bodies fall under the check.
	for _, want := range []string{
		"../../cmd/bunki-core/main.go",
		"../../internal/api/api.go",
		"../../internal/api/lineage.go",
		"../../internal/lineage/lineage.go",
		"../../internal/niwarun/lineage.go",
	} {
		if _, ok := sources[want]; !ok {
			t.Errorf("%s wasn't read; the check no longer covers it", want)
		}
	}
	for _, v := range Check(sources, WireNames) {
		t.Error(v)
	}
}

// TestEveryWireNameIsNeeded takes each wire name off the list in turn. The
// core's own source must then fail, which shows two things: the check reads
// the literal that name excuses, and the list holds nothing it could do
// without.
func TestEveryWireNameIsNeeded(t *testing.T) {
	sources := coreSources(t)
	for i, removed := range WireNames {
		names := append(append([]WireName{}, WireNames[:i]...), WireNames[i+1:]...)
		if len(Check(sources, names)) == 0 {
			t.Errorf("with the wire name %q removed the core still passes: the name isn't used, or the check doesn't see its literal", removed.Name)
		}
	}
}

// planted is one file with a violation in it, or with none.
type planted struct {
	name string
	src  string
	// want is the number of violations the file must give.
	want int
}

const header = "package planted\n\n"

var plantedFiles = []planted{
	{"a core sentence", header + `const Busy = "This task is busy."`, 1},
	{"upper case", header + `const Busy = "TASK refused"`, 1},
	{"mixed case", header + `const Busy = "No Tasks are listed."`, 1},
	{"a raw string", header + "const Busy = `the task\nis gone`", 1},
	{"inside a call", header + `import "errors"` + "\n\n" + `var errGone = errors.New("no task with that id is listed")`, 1},
	{"koto's value, whole", header + `const kindTask = "task"`, 0},
	{"koto's value inside a sentence", header + `const Busy = "a task"`, 1},
	{"koto's value in another case", header + `const Busy = "Task"`, 1},
	{"a field name used as a word", header + `const Busy = "tasks"`, 1},
	{"a tag that isn't the JSON name", header + "type T struct {\n\tA int `json:\"a\" note:\"task\"`\n}", 1},
	{"a JSON name that isn't on the list", header + "type T struct {\n\tA int `json:\"subtask\"`\n}", 1},
	{"a wire name run into a word", header + `const Busy = "retasking failed"`, 1},
	{"a wire name beside the word", header + `const Busy = "GET /api/tasks lists each task"`, 1},
	{"a file that doesn't parse", "package planted\n\nconst Busy = \"This task", 1},

	{"a route", header + `const Route = "GET /api/tasks/{id}/conversation"`, 0},
	{"the schema name", header + `const Schema = "bunki.task-list/v1"`, 0},
	{"niwa's command", header + `var args = []string{"retask", "--json"}`, 0},
	{"niwa's command in a sentence", header + `const Busy = "niwa retask didn't answer."`, 0},
	{"niwa's schema name", header + `const Schema = "niwa.retask/v1"`, 0},
	{"the harness's tag", header + `const Tag = "<task-notification>"`, 0},
	{"an import path", header + `import _ "github.com/tsukumogami/bunki/core/internal/tasks/listing"`, 0},
	{"the field names", header + "type T struct {\n\tA int `json:\"tasks\"`\n\tB int `json:\"task,omitempty\"`\n}", 0},
	{"a comment and an identifier", header + "// listTasks reads the task list.\nfunc listTasks() string { return \"session\" }", 0},
}

// TestPlantedViolations is the self-test: every planted violation is
// reported, and every planted wire name is let through.
func TestPlantedViolations(t *testing.T) {
	for _, p := range plantedFiles {
		got := Check(map[string][]byte{"planted.go": []byte(p.src)}, WireNames)
		if len(got) != p.want {
			t.Errorf("%s: %d violations, want %d: %q", p.name, len(got), p.want, got)
		}
	}
}

// TestPlantedWireNameRemoved shows the list is what lets a wire name
// through: with the name gone, the same literal is a violation.
func TestPlantedWireNameRemoved(t *testing.T) {
	src := map[string][]byte{"planted.go": []byte(header + `const Route = "/api/tasks"`)}
	if got := Check(src, WireNames); len(got) != 0 {
		t.Fatalf("the route is reported with the full list: %q", got)
	}
	var without []WireName
	for _, w := range WireNames {
		if w.Name != "/api/tasks" {
			without = append(without, w)
		}
	}
	if got := Check(src, without); len(got) != 1 {
		t.Errorf("the route gives %d violations with its wire name removed, want 1: %q", len(got), got)
	}
}
