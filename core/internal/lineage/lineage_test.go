package lineage

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

const root = "/ws/alpha"

// listed is a task whose list id is id and whose niwa session id is session,
// under root.
func listed(id, session string) tasks.Task {
	return listedIn(root, id, session)
}

func listedIn(r, id, session string) tasks.Task {
	return tasks.Task{
		Entry:   pagedata.TaskEntry{ID: id, WorkspaceRoot: r},
		Session: tasks.Session{SessionID: session, WorkspaceRoot: r},
	}
}

var t0 = time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

// entry says session's parent is parent, written the given seconds after t0.
func entry(session, parent string, seconds int) Entry {
	return Entry{SessionID: session, ParentID: parent, WrittenAt: t0.Add(time.Duration(seconds) * time.Second)}
}

func links(pairs ...string) []pagedata.LineageLink {
	out := []pagedata.LineageLink{}
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, pagedata.LineageLink{ID: pairs[i], Parent: pairs[i+1]})
	}
	return out
}

func TestJoin(t *testing.T) {
	three := []tasks.Task{listed("a", "s-a"), listed("b", "s-b"), listed("c", "s-c")}
	cases := []struct {
		name    string
		entries []Entry
		listed  []tasks.Task
		want    []pagedata.LineageLink
	}{
		{
			name:    "a child is linked to its parent",
			entries: []Entry{entry("s-b", "s-a", 0)},
			listed:  three,
			want:    links("b", "a"),
		},
		{
			name:    "the later entry for a session gives its parent",
			entries: []Entry{entry("s-b", "s-a", 0), entry("s-b", "s-c", 5)},
			listed:  three,
			want:    links("b", "c"),
		},
		{
			name:    "the later entry wins when it's listed first",
			entries: []Entry{entry("s-b", "s-c", 5), entry("s-b", "s-a", 0)},
			listed:  three,
			want:    links("b", "c"),
		},
		{
			name:    "on a tie the entry listed first gives the parent",
			entries: []Entry{entry("s-b", "s-a", 3), entry("s-b", "s-c", 3)},
			listed:  three,
			want:    links("b", "a"),
		},
		{
			name:    "a link whose child isn't listed is dropped",
			entries: []Entry{entry("s-gone", "s-a", 0), entry("s-b", "s-a", 0)},
			listed:  three,
			want:    links("b", "a"),
		},
		{
			name:    "a link whose parent isn't listed is dropped",
			entries: []Entry{entry("s-b", "s-gone", 0), entry("s-c", "s-a", 0)},
			listed:  three,
			want:    links("c", "a"),
		},
		{
			name:    "a later entry naming an unlisted parent leaves the session unlinked",
			entries: []Entry{entry("s-b", "s-a", 0), entry("s-b", "s-gone", 5)},
			listed:  three,
			want:    links(),
		},
		{
			name:    "a session naming itself has no link",
			entries: []Entry{entry("s-a", "s-a", 0), entry("s-b", "s-c", 0)},
			listed:  three,
			want:    links("b", "c"),
		},
		{
			name:    "a loop of two has no links",
			entries: []Entry{entry("s-a", "s-b", 0), entry("s-b", "s-a", 0)},
			listed:  three,
			want:    links(),
		},
		{
			name:    "a loop of three has no links",
			entries: []Entry{entry("s-a", "s-b", 0), entry("s-b", "s-c", 0), entry("s-c", "s-a", 0)},
			listed:  three,
			want:    links(),
		},
		{
			name:    "a session leading into a loop keeps its link, and the chain ends there",
			entries: []Entry{entry("s-a", "s-b", 0), entry("s-b", "s-a", 0), entry("s-c", "s-a", 0)},
			listed:  three,
			want:    links("c", "a"),
		},
		{
			name:    "ids are the list's own: the dispatch id where the task has one",
			entries: []Entry{entry("7f3c2a10", "5b0e7f9c", 0)},
			listed:  []tasks.Task{listed("dispatch-child", "7f3c2a10"), listed("5b0e7f9c", "5b0e7f9c")},
			want:    links("dispatch-child", "5b0e7f9c"),
		},
		{
			name:    "a dispatch id in niwa's record matches nothing",
			entries: []Entry{entry("dispatch-child", "5b0e7f9c", 0)},
			listed:  []tasks.Task{listed("dispatch-child", "7f3c2a10"), listed("5b0e7f9c", "5b0e7f9c")},
			want:    links(),
		},
		{
			name:    "a parent listed under another workspace root isn't a parent here",
			entries: []Entry{entry("s-b", "s-a", 0)},
			listed:  []tasks.Task{listedIn("/ws/beta", "a", "s-a"), listed("b", "s-b")},
			want:    links(),
		},
		{
			name:    "links are sorted by child id",
			entries: []Entry{entry("s-c", "s-a", 0), entry("s-b", "s-a", 0)},
			listed:  three,
			want:    links("b", "a", "c", "a"),
		},
		{
			name:    "no entries give no links",
			entries: nil,
			listed:  three,
			want:    links(),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Join(c.entries, c.listed, root)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("Join gave %v, want %v", got, c.want)
			}
		})
	}
}

// TestJoinDeepChain is the depth rule: 50 sessions, each dispatched by the
// one before it, give 49 links and nothing is cut short.
func TestJoinDeepChain(t *testing.T) {
	var listedTasks []tasks.Task
	var entries []Entry
	for i := 0; i < 50; i++ {
		listedTasks = append(listedTasks, listed(fmt.Sprintf("t-%02d", i), fmt.Sprintf("s-%02d", i)))
		if i > 0 {
			entries = append(entries, entry(fmt.Sprintf("s-%02d", i), fmt.Sprintf("s-%02d", i-1), i))
		}
	}
	got := Join(entries, listedTasks, root)
	if len(got) != 49 {
		t.Fatalf("a chain of 50 gave %d links, want 49", len(got))
	}
	for i, l := range got {
		want := pagedata.LineageLink{ID: fmt.Sprintf("t-%02d", i+1), Parent: fmt.Sprintf("t-%02d", i)}
		if l != want {
			t.Fatalf("link %d is %v, want %v", i, l, want)
		}
	}
}

// TestJoinLongLoop holds the walk to its promise on a record built to make a
// reader spin: a loop as long as the list ends, with no links.
func TestJoinLongLoop(t *testing.T) {
	const n = 5000
	var listedTasks []tasks.Task
	var entries []Entry
	for i := 0; i < n; i++ {
		listedTasks = append(listedTasks, listed(fmt.Sprintf("t-%d", i), fmt.Sprintf("s-%d", i)))
		entries = append(entries, entry(fmt.Sprintf("s-%d", i), fmt.Sprintf("s-%d", (i+1)%n), 0))
	}
	if got := Join(entries, listedTasks, root); len(got) != 0 {
		t.Fatalf("a loop of %d gave %d links, want none", n, len(got))
	}
}

// document is a niwa.lineage.list/v1 document holding the given entries.
func document(entries ...string) []byte {
	return []byte(`{"schema":"niwa.lineage.list/v1","entries":[` + strings.Join(entries, ",") + `]}`)
}

// full is an entry as niwa writes it, with every field it carries.
func full(session, parent, source, writtenAt string) string {
	return fmt.Sprintf(`{"schema":"niwa.lineage/v1","dispatch_id":"d-%s","instance":"ws+x","agent":"claude","origin":"dispatch",`+
		`"written_at":%q,"session_id":%q,"parent_session":{"id":%q,"source":%q},`+
		`"parent_dispatch":{"id":"d-p","source":%q},"principal":"dev","purpose":"fix it"}`,
		session, writtenAt, session, parent, source, source)
}

// TestParseSources shows a link counts whatever niwa says its source is.
func TestParseSources(t *testing.T) {
	for _, source := range []string{"observed", "handed", "keyed", "unverified"} {
		t.Run(source, func(t *testing.T) {
			entries, err := Parse(document(full("s-b", "s-a", source, "2026-11-30T10:00:00Z")))
			if err != nil {
				t.Fatal(err)
			}
			got := Join(entries, []tasks.Task{listed("a", "s-a"), listed("b", "s-b")}, root)
			if want := links("b", "a"); !reflect.DeepEqual(got, want) {
				t.Fatalf("a link with source %s gave %v, want %v", source, got, want)
			}
		})
	}
}

func TestParse(t *testing.T) {
	entries, err := Parse(document(
		full("s-b", "s-a", "observed", "2026-11-30T10:00:05.5Z"),
		`{"dispatch_id":"d-broken","error":"unreadable entry"}`,
		`{"dispatch_id":"d-new","schema":"niwa.lineage/v9","known":false}`,
		`{"session_id":"s-root","written_at":"2026-11-30T10:00:00Z"}`,
		`{"session_id":"s-c","written_at":"not a time","parent_session":{"id":"s-a"}}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{
		{SessionID: "s-b", ParentID: "s-a", WrittenAt: time.Date(2026, 11, 30, 10, 0, 5, 500000000, time.UTC)},
		{SessionID: "s-c", ParentID: "s-a"},
	}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("Parse gave %+v, want %+v", entries, want)
	}

	empty, err := Parse(document())
	if err != nil || len(empty) != 0 {
		t.Fatalf("a document with no entries gave %v, %v; want no entries and no error", empty, err)
	}
}

func TestParseRefuses(t *testing.T) {
	cases := map[string]string{
		"nothing":             ``,
		"not JSON":            `lineage: 3 entries`,
		"another document":    `{"schema":"niwa.sessions/v1","sessions":[]}`,
		"a later version":     `{"schema":"niwa.lineage.list/v2","entries":[]}`,
		"no schema name":      `{"entries":[]}`,
		"entries of no shape": `{"schema":"niwa.lineage.list/v1","entries":"none"}`,
	}
	for name, out := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(out)); !errors.Is(err, ErrUnreadable) {
				t.Fatalf("Parse(%q) gave %v, want ErrUnreadable", out, err)
			}
		})
	}
}
