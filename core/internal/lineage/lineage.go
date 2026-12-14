// Package lineage reads niwa's record of which session dispatched which, the
// niwa.lineage.list/v1 document `niwa lineage list --json` prints, and joins
// it to the sessions the task list shows. What comes out is a forest over
// listed sessions: each has at most one parent, also listed, and following
// parents always ends. The package opens no file and runs nothing.
package lineage

import (
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// listSchema is the only document Parse reads. A document under any other
// name, a later version included, is refused instead of guessed at.
const listSchema = "niwa.lineage.list/v1"

// ErrUnreadable is returned when niwa's output isn't a lineage document.
var ErrUnreadable = errors.New("bunki couldn't read niwa's lineage record")

// Entry is the part of one lineage entry the join uses: a session, when its
// entry was written, and the session it names as its parent. Both ids are
// niwa session ids, never dispatch ids.
type Entry struct {
	SessionID string
	WrittenAt time.Time
	ParentID  string
}

// Parse reads a niwa.lineage.list/v1 document. It keeps only the three
// fields of Entry, so nothing else in niwa's record (the source of a link,
// its principal, its purpose) can reach the page through the join. An entry
// niwa couldn't read, or one with no session or no parent, is left out; an
// entry whose time doesn't parse is kept with the zero time, which any dated
// entry for the same session beats. Entries stay in niwa's order, which
// Join's tie rule depends on.
func Parse(out []byte) ([]Entry, error) {
	var doc struct {
		Schema  string `json:"schema"`
		Entries []struct {
			SessionID     string `json:"session_id"`
			WrittenAt     string `json:"written_at"`
			ParentSession struct {
				ID string `json:"id"`
			} `json:"parent_session"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(out, &doc); err != nil || doc.Schema != listSchema {
		return nil, ErrUnreadable
	}
	entries := make([]Entry, 0, len(doc.Entries))
	for _, e := range doc.Entries {
		if e.SessionID == "" || e.ParentSession.ID == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, e.WrittenAt)
		if err != nil {
			at = time.Time{}
		}
		entries = append(entries, Entry{SessionID: e.SessionID, WrittenAt: at, ParentID: e.ParentSession.ID})
	}
	return entries, nil
}

// Join returns the links among the listed sessions of one workspace root,
// in the task list's own ids and sorted by child id.
//
// For each session the entry written last gives the parent, the first listed
// on a tie. A link counts only when its child and its parent are both
// sessions listed under root; niwa's ids are matched against the session id
// each listed task currently points at. A session on a loop, one naming
// itself included, gets no link, so a record built to send a reader round in
// circles can't. Sessions that lead into a loop keep their links: the loop's
// own sessions have none, so the chain still ends.
//
// The work is linear in the entries and the tasks and uses no recursion, so
// a chain as long as the list costs nothing extra.
func Join(entries []Entry, listed []tasks.Task, root string) []pagedata.LineageLink {
	// The task id each niwa session id is listed under, for this root only.
	ids := map[string]string{}
	for _, t := range listed {
		if t.Entry.WorkspaceRoot == root && t.Session.SessionID != "" {
			ids[t.Session.SessionID] = t.Entry.ID
		}
	}

	// The winning entry per session: the latest, the first listed on a tie.
	latest := map[string]Entry{}
	for _, e := range entries {
		if prev, seen := latest[e.SessionID]; !seen || e.WrittenAt.After(prev.WrittenAt) {
			latest[e.SessionID] = e
		}
	}

	// parent maps a listed child to its listed parent, in task ids.
	parent := map[string]string{}
	for session, e := range latest {
		child, ok := ids[session]
		if !ok {
			continue
		}
		p, ok := ids[e.ParentID]
		if !ok {
			continue
		}
		parent[child] = p
	}

	for _, id := range onLoops(parent) {
		delete(parent, id)
	}

	links := make([]pagedata.LineageLink, 0, len(parent))
	for child, p := range parent {
		links = append(links, pagedata.LineageLink{ID: child, Parent: p})
	}
	sort.Slice(links, func(i, j int) bool { return links[i].ID < links[j].ID })
	return links
}

// onLoops returns every id that sits on a loop of parent, where each id has
// at most one parent. It walks up from each id not yet settled, numbering
// the walk; meeting an id of the same walk means the ids from there to the
// end of the walk form a loop. Each id is visited once.
func onLoops(parent map[string]string) []string {
	walk := map[string]int{}
	var looped []string
	n := 0
	for start := range parent {
		if walk[start] != 0 {
			continue
		}
		n++
		var path []string
		at := start
		for {
			if walk[at] != 0 {
				if walk[at] == n {
					// at is on this walk: it and everything after it loops.
					for i := len(path) - 1; i >= 0; i-- {
						looped = append(looped, path[i])
						if path[i] == at {
							break
						}
					}
				}
				break
			}
			walk[at] = n
			path = append(path, at)
			next, ok := parent[at]
			if !ok {
				break
			}
			at = next
		}
	}
	return looped
}
