// Package steps reads one task's workflow steps: the running root koto
// workflows of its instance folder, through `koto session list
// --execution-dir <folder>` (core/internal/kotorun). It starts no process
// and opens no file of its own; it decides what the page shows from the
// folder and koto's answer, and every way the read can fail becomes
// unreadable, so the page never shows a step that isn't from this read.
package steps

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// Lister runs koto's folder listing. kotorun.Runner is the real one.
type Lister interface {
	List(ctx context.Context, dir kotorun.Dir) (kotorun.Result, error)
}

// maxName is the longest id or state name shown. koto never writes longer
// names, so a longer one means the answer isn't koto's.
const maxName = 200

// Row statuses and kinds the rules below name.
const (
	rowRunning    = "running"
	rowUnreadable = "unreadable"
	kindAnchor    = "anchor"
	// stateOpen is the state shirabe gives its skill-session store rows,
	// which are koto sessions but not workflows a person follows. The
	// filter depends on that name: a store renamed by shirabe would show
	// up as a workflow, and the fixture test that pins this rule fails.
	stateOpen = "open"
)

// row is the part of one koto listing row the rules read. A field left out
// of the answer stays nil.
type row struct {
	ID             *string         `json:"id"`
	State          *string         `json:"state"`
	Status         *string         `json:"status"`
	Kind           *string         `json:"kind"`
	ParentWorkflow json.RawMessage `json:"parent_workflow"`
	FinishedAt     *string         `json:"finished_at"`
}

// listing is koto's answer: an object with a sessions array.
type listing struct {
	Sessions *[]row `json:"sessions"`
}

// Read answers the steps document for the task with id taskID, whose
// instance folder niwa reports as instancePath. No path, or a path that
// isn't a folder, gives none without running koto; a path that isn't clean
// gives unreadable without running koto. Otherwise koto's listing decides.
func Read(ctx context.Context, koto Lister, taskID, instancePath string) pagedata.Steps {
	doc := pagedata.Steps{Schema: pagedata.StepsSchema, TaskID: taskID, Status: pagedata.StepsUnreadable}
	if instancePath == "" {
		doc.Status = pagedata.StepsNone
		return doc
	}
	dir, err := kotorun.NewDir(instancePath)
	if err != nil {
		return doc
	}
	info, err := fsread.Stat(dir.Arg())
	if err != nil || !info.IsDir() {
		doc.Status = pagedata.StepsNone
		return doc
	}
	res, err := koto.List(ctx, dir)
	if err != nil || res.ExitCode != 0 {
		return doc
	}
	runs, ok := Runs(res.Stdout)
	if !ok {
		return doc
	}
	if len(runs) == 0 {
		doc.Status = pagedata.StepsNone
		return doc
	}
	doc.Status = pagedata.StepsRunning
	doc.Runs = runs
	return doc
}

// Runs reads koto's answer: the running root workflows, latest activity
// first and then by id, or false when the answer can't be trusted. A row is
// kept when its status is running, it has no parent workflow, its kind
// isn't anchor and its state isn't open. A kept row missing its id, state or
// time, a name koto wouldn't write, or a root, non-anchor row whose status
// is unreadable makes the whole answer unreadable.
func Runs(answer []byte) ([]pagedata.StepRun, bool) {
	var l listing
	if err := json.Unmarshal(answer, &l); err != nil || l.Sessions == nil {
		return nil, false
	}
	type kept struct {
		run pagedata.StepRun
		at  time.Time
	}
	var out []kept
	for _, r := range *l.Sessions {
		root := isNull(r.ParentWorkflow)
		anchor := r.Kind != nil && *r.Kind == kindAnchor
		if !root || anchor {
			continue
		}
		if r.Status != nil && *r.Status == rowUnreadable {
			return nil, false
		}
		if r.Status == nil || *r.Status != rowRunning || (r.State != nil && *r.State == stateOpen) {
			continue
		}
		if r.ID == nil || r.State == nil || r.FinishedAt == nil || !shownName(*r.ID) || !shownName(*r.State) {
			return nil, false
		}
		at, err := time.Parse(time.RFC3339Nano, *r.FinishedAt)
		if err != nil {
			return nil, false
		}
		out = append(out, kept{pagedata.StepRun{ID: *r.ID, State: *r.State, LastActivity: *r.FinishedAt}, at})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].at.Equal(out[j].at) {
			return out[i].at.After(out[j].at)
		}
		return out[i].run.ID < out[j].run.ID
	})
	runs := make([]pagedata.StepRun, 0, len(out))
	for _, k := range out {
		runs = append(runs, k.run)
	}
	return runs, true
}

// isNull reports whether a parent_workflow value is absent or null.
func isNull(raw json.RawMessage) bool {
	return len(raw) == 0 || strings.TrimSpace(string(raw)) == "null"
}

// shownName reports whether s may be shown as an id or a state: not empty,
// valid UTF-8, at most maxName characters, and holding no control or
// bidirectional-format character.
func shownName(s string) bool {
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxName {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)
	})
}
