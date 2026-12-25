package makes

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// fakeNiwa hands each make a channel the test feeds and a result the test
// sets, and counts the makes.
type fakeNiwa struct {
	mu    sync.Mutex
	calls int
	lines chan niwarun.Line
	res   chan niwarun.StreamResult
	// onStart runs when a make starts, before it returns.
	onStart func()
	// retries are the retries started, one "folder instance repo" each.
	retries []string
}

// testGrace is the grace these tests give a run, shorter than the
// api.MakeGrace bunki-core passes so they don't take as long.
const testGrace = 2 * time.Second

func newFake() *fakeNiwa {
	return &fakeNiwa{lines: make(chan niwarun.Line, 64), res: make(chan niwarun.StreamResult, 1)}
}

func (f *fakeNiwa) Make(context.Context, time.Duration, niwarun.WorkspaceName, niwarun.Folder, niwarun.RepoLines) (<-chan niwarun.Line, func() niwarun.StreamResult) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	if f.onStart != nil {
		f.onStart()
	}
	return f.lines, func() niwarun.StreamResult { return <-f.res }
}

func (f *fakeNiwa) Retry(_ context.Context, _ time.Duration, folder niwarun.Folder, instance niwarun.WorkspaceName, repo niwarun.RepoName) (<-chan niwarun.Line, func() niwarun.StreamResult) {
	f.mu.Lock()
	f.calls++
	f.retries = append(f.retries, folder.Arg()+" "+instance.Arg()+" "+repo.Arg())
	f.mu.Unlock()
	return f.lines, func() niwarun.StreamResult { return <-f.res }
}

func (f *fakeNiwa) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// say feeds lines, then waits until the manager has read them.
func (f *fakeNiwa) say(t *testing.T, lines ...string) {
	t.Helper()
	for _, l := range lines {
		f.lines <- niwarun.Line(l)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(f.lines) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("the manager didn't read the lines")
		}
		time.Sleep(time.Millisecond)
	}
	// The line is read; give the manager the moment it takes to apply it.
	time.Sleep(20 * time.Millisecond)
}

// finish ends the stream with res and waits for the run to end.
func (f *fakeNiwa) finish(m *Manager, res niwarun.StreamResult) {
	close(f.lines)
	f.res <- res
	m.Wait()
}

func request(t *testing.T) Request {
	t.Helper()
	name, err := niwarun.NewWorkspaceName("acme")
	if err != nil {
		t.Fatal(err)
	}
	folder, err := niwarun.NewFolder("/w/acme")
	if err != nil {
		t.Fatal(err)
	}
	repos, err := niwarun.NewRepoLines([]string{"https://example.test/api.git", "https://example.test/web.git"})
	if err != nil {
		t.Fatal(err)
	}
	return Request{Name: name, Folder: folder, Repos: repos}
}

func openDir(t *testing.T) (*appdata.Dir, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data")
	d, err := appdata.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d, path
}

func readRecord(t *testing.T, path, id string) (Record, bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(path, Dir, id+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return Record{}, false
	}
	if err != nil {
		t.Fatal(err)
	}
	var rec Record
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	return rec, true
}

const (
	stepStarted  = `{"schema":"niwa.create.progress/v1","event":"step-started","step":"clone"}`
	stepFinished = `{"schema":"niwa.create.progress/v1","event":"step-finished","step":"clone","result":"ok"}`
	reposLine    = `{"schema":"niwa.create.progress/v1","event":"repos","repos":["api","web"]}`
	apiStarted   = `{"schema":"niwa.create.progress/v1","event":"repo-started","repo":"api"}`
	apiCloned    = `{"schema":"niwa.create.progress/v1","event":"repo-finished","repo":"api","outcome":"cloned"}`
	webFailed    = `{"schema":"niwa.create.progress/v1","event":"repo-finished","repo":"web","outcome":"failed","reason":"clone-failed","detail":"no such repository"}`
	bothCloned   = `{"schema":"niwa.workspace.make/v1","workspace":"acme","repos":[{"name":"api","outcome":"cloned"},{"name":"web","outcome":"cloned"}]}`
	webNotCloned = `{"schema":"niwa.workspace.make/v1","workspace":"acme","repos":[{"name":"api","outcome":"cloned"},{"name":"web","outcome":"failed","reason":"clone-failed","detail":"no such repository"}]}`
	refusedLine  = `{"schema":"niwa.refusal/v1","reason":"destination-exists","detail":"/w/acme exists"}`
)

func TestStartWritesTheRecordBeforeNiwaAndRemovesItWhenFinished(t *testing.T) {
	d, path := openDir(t)
	f := newFake()
	var id string
	f.onStart = func() {
		// The record is on disk, running, without the lines, before niwa.
		entries, err := os.ReadDir(filepath.Join(path, Dir))
		if err != nil || len(entries) != 1 {
			t.Errorf("at niwa's start the makes folder holds %v (%v), want one record", entries, err)
			return
		}
		data, _ := os.ReadFile(filepath.Join(path, Dir, entries[0].Name()))
		var rec Record
		_ = json.Unmarshal(data, &rec)
		if rec.Running != KindMake || len(rec.Lines) != 0 || rec.Name != "acme" || rec.Folder != "/w/acme" {
			t.Errorf("record at niwa's start = %+v", rec)
		}
		if info, err := entries[0].Info(); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("record mode %v %v, want 600", info, err)
		}
	}
	m := New(context.Background(), d, f, testGrace)
	id, err := m.Start(request(t))
	if err != nil || len(id) != 16 {
		t.Fatalf("Start = %q %v", id, err)
	}

	st := m.State()
	if st.Current == nil || st.Current.Name != "acme" || st.Current.Folder != "/w/acme" || st.Current.Steps == nil || len(st.Current.Steps) != 0 || st.Last != nil {
		t.Fatalf("state before niwa's first line = %+v", st)
	}

	f.say(t, stepStarted)
	// The write lands just after the line is applied; under load that can
	// take longer than say's pause.
	rec, ok := readRecord(t, path, id)
	for deadline := time.Now().Add(5 * time.Second); len(rec.Lines) == 0 && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
		rec, ok = readRecord(t, path, id)
	}
	if !ok || strings.Join(rec.Lines, " ") != "https://example.test/api.git https://example.test/web.git" || rec.Running != KindMake {
		t.Fatalf("record after the first line = %+v", rec)
	}
	f.say(t, reposLine, apiStarted)
	st = m.State()
	if got := st.Current.Repos; len(got) != 2 || got[0] != (Repo{Name: "api", State: RepoCloning}) || got[1] != (Repo{Name: "web", State: RepoWaiting}) || !st.Current.Listed {
		t.Fatalf("repos = %+v", st.Current)
	}
	if _, err := m.Start(request(t)); !errors.Is(err, ErrBusy) {
		t.Fatalf("a second Start = %v, want ErrBusy", err)
	}
	if f.count() != 1 {
		t.Fatalf("niwa ran %d makes, want 1", f.count())
	}
	f.say(t, apiCloned, stepFinished, bothCloned)
	f.finish(m, niwarun.StreamResult{})

	st = m.State()
	if st.Current != nil || st.Last == nil || st.Last.Result != Finished || st.Last.ID != id || st.Last.Folder != "/w/acme" {
		t.Fatalf("state after the make = %+v %+v", st.Current, st.Last)
	}
	if _, ok := readRecord(t, path, id); ok {
		t.Fatal("the record is still there after a finished make")
	}
}

func TestEndings(t *testing.T) {
	cases := []struct {
		what     string
		lines    []string
		res      niwarun.StreamResult
		result   string
		kept     bool
		web      string
		sentence string
	}{
		{"finished", []string{reposLine, bothCloned}, niwarun.StreamResult{}, Finished, false, RepoCloned, ""},
		{"a repository not cloned", []string{reposLine, webFailed, webNotCloned}, niwarun.StreamResult{ExitCode: 1}, NotFinished, true, RepoFailed, NotFinishedSentence},
		{"refused", []string{refusedLine}, niwarun.StreamResult{ExitCode: 2}, Refused, false, "", "niwa's"},
		{"no answer", []string{reposLine, apiStarted}, niwarun.StreamResult{ExitCode: 1}, Unreadable, true, RepoUnknown, UnreadableSentence},
		{"answer not last", []string{bothCloned, stepStarted}, niwarun.StreamResult{}, Unreadable, true, "", UnreadableSentence},
		{"a line that isn't JSON", []string{reposLine, "panic: oops", bothCloned}, niwarun.StreamResult{}, Unreadable, true, RepoUnknown, UnreadableSentence},
		{"cut", []string{reposLine, bothCloned}, niwarun.StreamResult{Cut: true}, Unreadable, true, RepoUnknown, UnreadableSentence},
		{"cancelled", []string{reposLine}, niwarun.StreamResult{Cancelled: true}, Unreadable, true, RepoUnknown, CutOffSentence},
		{"didn't start", nil, niwarun.StreamResult{Err: errors.New("no niwa")}, Refused, false, "", NotStartedSentence},
	}
	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			d, path := openDir(t)
			f := newFake()
			m := New(context.Background(), d, f, testGrace)
			id, err := m.Start(request(t))
			if err != nil {
				t.Fatal(err)
			}
			f.say(t, c.lines...)
			f.finish(m, c.res)
			last := m.State().Last
			if last == nil || last.Result != c.result || last.Sentence != c.sentence && c.what != "refused" {
				t.Fatalf("last = %+v, want %s with %q", last, c.result, c.sentence)
			}
			if c.what == "refused" && (last.Reason != "destination-exists" || last.Sentence == "" || last.Detail != "/w/acme exists") {
				t.Fatalf("refusal = %+v", last)
			}
			if last.Repos == nil {
				t.Fatal("last.Repos is nil, want a list")
			}
			for _, r := range last.Repos {
				if r.Name == "web" && r.State != c.web {
					t.Fatalf("last says web is %s, want %s", r.State, c.web)
				}
				if r.Name == "web" && r.State == RepoFailed && (r.Reason != "clone-failed" || r.Detail != "no such repository") {
					t.Fatalf("last's failed web = %+v", r)
				}
			}
			rec, ok := readRecord(t, path, id)
			if ok != c.kept {
				t.Fatalf("record kept %v, want %v", ok, c.kept)
			}
			if !ok {
				return
			}
			if rec.Running != "" || rec.Last.Result != c.result || len(rec.Lines) != 2 {
				t.Fatalf("kept record = %+v", rec)
			}
			for _, r := range rec.Repos {
				if r.Name == "web" && r.State != c.web {
					t.Fatalf("web is %s, want %s", r.State, c.web)
				}
			}
		})
	}
}

func TestStartWithNoRecordRunsNoNiwa(t *testing.T) {
	d, path := openDir(t)
	// A file where the makes folder goes: the record can't be written.
	if err := os.WriteFile(filepath.Join(path, Dir), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f := newFake()
	m := New(context.Background(), d, f, testGrace)
	if _, err := m.Start(request(t)); !errors.Is(err, ErrRecord) {
		t.Fatalf("Start = %v, want ErrRecord", err)
	}
	if f.count() != 0 || m.State().Current != nil {
		t.Fatalf("niwa ran %d makes, state %+v; want none", f.count(), m.State())
	}
}

func TestDecodeIgnoresWhatItDoesntKnow(t *testing.T) {
	r := &run{Run: Run{Steps: []Step{}, Repos: []Repo{}}}
	for _, l := range []string{
		`{"schema":"niwa.create.progress/v1","event":"something-new","x":1}`,
		`{"schema":"niwa.create.progress/v1","event":"step-started","step":"bad\u0007name"}`,
		`{"schema":"niwa.other/v1","event":"step-started","step":"x"}`,
	} {
		ev, ok := decode(niwarun.Line(l))
		if !ok {
			t.Fatalf("%s didn't decode", l)
		}
		r.apply(ev)
	}
	if len(r.Steps) != 0 || len(r.Repos) != 0 {
		t.Fatalf("unknown lines changed the run: %+v", r.Run)
	}
	if _, ok := decode(niwarun.Line(`{"event":"step-started"}`)); ok {
		t.Fatal("a line with no schema decoded")
	}
	long := strings.Repeat("é", maxDetail)
	if got := cut(long); len(got) > maxDetail || !strings.HasPrefix(long, got) || strings.ContainsRune(got, '�') {
		t.Fatalf("cut kept %d bytes", len(got))
	}
}
