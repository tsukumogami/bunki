package makes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/refusal"
)

// plant writes a record file into the data directory at path, as a bunki
// that ended mid-run would have left it.
func plant(t *testing.T, path string, rec Record) {
	t.Helper()
	data, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	plantBytes(t, path, rec.ID+".json", data)
}

func plantBytes(t *testing.T, path, name string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(path, Dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, Dir, name), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// loaded opens a manager on path, standing in for bunki's start, and loads.
func loaded(t *testing.T, path string) (*Manager, *fakeNiwa) {
	t.Helper()
	d, err := appdata.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	f := newFake()
	m := New(context.Background(), d, f, testGrace)
	if err := m.Load(); err != nil {
		t.Fatalf("Load = %v", err)
	}
	return m, f
}

func dataDir(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func keptOf(t *testing.T, m *Manager, id string) Kept {
	t.Helper()
	for _, k := range m.State().Records {
		if k.ID == id {
			return k
		}
	}
	t.Fatalf("no record %s in %+v", id, m.State().Records)
	return Kept{}
}

var (
	lines2 = []string{"https://example.test/api.git", "https://example.test/web.git"}
	idA    = "aaaaaaaaaaaaaaa1"
	idB    = "bbbbbbbbbbbbbbb2"
	idC    = "ccccccccccccccc3"
	idD    = "ddddddddddddddd4"
)

func TestLoadRecoversARunBunkiDidntSeeFinish(t *testing.T) {
	path := dataDir(t)
	plant(t, path, Record{V: 1, ID: idA, Name: "acme", Folder: "/w/acme", Lines: lines2, Listed: true, Running: KindMake,
		Repos: []Repo{{Name: "api", State: RepoCloned}, {Name: "web", State: RepoCloning}}})
	plant(t, path, Record{V: 1, ID: idB, Name: "beta", Folder: "/w/beta", Lines: lines2, Listed: true, Running: KindRetry, RetryRepo: "web",
		Repos: []Repo{{Name: "api", State: RepoFailed, Reason: "network"}, {Name: "web", State: RepoWaiting}, {Name: "doc", State: RepoCloned}}})
	plant(t, path, Record{V: 1, ID: idC, Name: "gamma", Folder: "/w/gamma", Lines: lines2, Running: KindMake, Repos: []Repo{}})
	plant(t, path, Record{V: 1, ID: idD, Name: "delta", Folder: "/w/delta", Running: KindMake, Repos: []Repo{}})

	m, f := loaded(t, path)

	a := keptOf(t, m, idA)
	if a.Running != "" || repoState(a.Repos, "web").State != RepoUnknown || repoState(a.Repos, "api").State != RepoCloned || a.NoRetry != "" {
		t.Fatalf("running make = %+v, want cut off with web unknown", a)
	}
	if a.Last.Result != Unreadable || a.Last.Reason != ReasonCutOff || a.Last.Sentence != CutOffSentence {
		t.Fatalf("running make's last = %+v, want cut off", a.Last)
	}
	b := keptOf(t, m, idB)
	if b.Running != "" || b.RetryRepo != "" || repoState(b.Repos, "web").State != RepoUnknown ||
		repoState(b.Repos, "api").State != RepoFailed || repoState(b.Repos, "doc").State != RepoCloned || b.Last.Repo != "web" {
		t.Fatalf("running retry = %+v, want web unknown and the others as they were", b)
	}
	c := keptOf(t, m, idC)
	notListed := refusal.NoRetrySentence(NoRetryNotListed)
	if c.NoRetry != NoRetryNotListed || c.NoRetrySentence != notListed || len(c.Repos) != 0 || strings.Join(c.Lines, " ") != strings.Join(lines2, " ") {
		t.Fatalf("not-listed make = %+v, want no_retry not-listed with its lines", c)
	}
	d := keptOf(t, m, idD)
	if d.NoRetry != NoRetryNotListed || len(d.Repos) != 0 || len(d.Lines) != 0 {
		t.Fatalf("make cut off before any line = %+v, want not-listed with no lines", d)
	}

	// Each recovered record is on disk before Load returns.
	for _, id := range []string{idA, idB, idC, idD} {
		rec, ok := readRecord(t, path, id)
		if !ok || rec.Running != "" || rec.Last.Reason != ReasonCutOff {
			t.Fatalf("record %s on disk = %+v, want recovered", id, rec)
		}
	}
	if rec, _ := readRecord(t, path, idC); rec.NoRetry != NoRetryNotListed {
		t.Fatalf("not-listed on disk = %+v", rec)
	}

	// Retry is offered for the unknown repository, and refused, with no
	// niwa, for the not-listed record.
	for _, id := range []string{idC, idD} {
		if err := m.Retry(id, "web"); !errors.Is(err, ErrNoRetry) {
			t.Fatalf("Retry of not-listed %s = %v, want ErrNoRetry", id, err)
		}
	}
	if f.count() != 0 {
		t.Fatalf("niwa ran %d times, want none", f.count())
	}
	if err := m.Retry(idA, "web"); err != nil {
		t.Fatalf("Retry of the unknown repository = %v", err)
	}
	f.say(t, retryRepos, retryStarted, retryCloned, retryDone)
	f.finish(m, niwarun.StreamResult{})
	if _, ok := readRecord(t, path, idA); ok {
		t.Fatal("the recovered record is still there after its retry cloned web")
	}

	// A second start finds nothing running and changes nothing.
	before, _ := os.ReadFile(filepath.Join(path, Dir, idC+".json"))
	_ = m.dir.Close()
	m2, _ := loaded(t, path)
	if c := keptOf(t, m2, idC); c.NoRetry != NoRetryNotListed {
		t.Fatalf("not-listed after a second start = %+v", c)
	}
	if after, _ := os.ReadFile(filepath.Join(path, Dir, idC+".json")); string(after) != string(before) {
		t.Fatalf("a second start rewrote a record nothing ran in:\n%s\n%s", before, after)
	}
}

func TestUnreadableRecordsShowByFileNameWithDismissOnly(t *testing.T) {
	path := dataDir(t)
	bad := map[string][]byte{
		"0000000000000001.json": []byte("not json"),
		"0000000000000002.json": []byte(`{"v":1,"id":"0000000000000009","name":"acme","folder":"/w/acme","repos":[]}`),
		"0000000000000003.json": []byte(`{"v":1,"id":"0000000000000003","name":"acme","folder":"w/acme","running":"make","repos":[]}`),
		"0000000000000004.json": []byte(`{"v":1,"id":"0000000000000004","name":"acme","folder":"/w/acme","detail":"` + strings.Repeat("x", 300<<10) + `"}`),
	}
	for name, data := range bad {
		plantBytes(t, path, name, data)
	}
	m, f := loaded(t, path)
	st := m.State()
	if len(st.Records) != len(bad) {
		t.Fatalf("records = %+v, want %d unreadable", st.Records, len(bad))
	}
	for _, k := range st.Records {
		if !k.Unreadable || k.File != k.ID+".json" || k.NoRetry != NoRetryUnreadable || k.NoRetrySentence != "bunki couldn't read its record of this workspace." {
			t.Fatalf("entry = %+v, want unreadable by file name", k)
		}
		if err := m.Retry(k.ID, "web"); !errors.Is(err, ErrNoRetry) {
			t.Fatalf("Retry of %s = %v, want ErrNoRetry", k.File, err)
		}
	}
	if f.count() != 0 {
		t.Fatalf("niwa ran %d times, want none", f.count())
	}
	for name, data := range bad {
		if b, err := os.ReadFile(filepath.Join(path, Dir, name)); err != nil || string(b) != string(data) {
			t.Fatalf("%s changed at start: %v", name, err)
		}
	}
	if err := m.Dismiss("0000000000000001"); err != nil {
		t.Fatalf("Dismiss = %v", err)
	}
	if _, err := os.Stat(filepath.Join(path, Dir, "0000000000000001.json")); !os.IsNotExist(err) {
		t.Fatalf("the dismissed file is still there: %v", err)
	}
	if len(m.State().Records) != len(bad)-1 {
		t.Fatalf("records after a dismiss = %+v", m.State().Records)
	}
}

func TestAtMostMaxRecordsAreRead(t *testing.T) {
	path := dataDir(t)
	for i := range MaxRecords + 1 {
		plant(t, path, Record{V: 1, ID: fmt.Sprintf("%016x", i+1), Name: "acme", Folder: "/w/acme", Listed: true,
			Repos: []Repo{{Name: "web", State: RepoFailed}}})
	}
	m, f := loaded(t, path)
	read, unread := 0, 0
	for _, k := range m.State().Records {
		if k.Unreadable {
			unread++
		} else {
			read++
		}
	}
	if read != MaxRecords || unread != 1 {
		t.Fatalf("read %d, unreadable %d; want %d and 1", read, unread, MaxRecords)
	}
	if _, err := m.Start(request(t)); !errors.Is(err, ErrFull) {
		t.Fatalf("Start with %d records = %v, want ErrFull", MaxRecords+1, err)
	}
	// One dismissed still leaves 100.
	if err := m.Dismiss(fmt.Sprintf("%016x", 1)); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start(request(t)); !errors.Is(err, ErrFull) {
		t.Fatalf("Start with %d records = %v, want ErrFull", MaxRecords, err)
	}
	if f.count() != 0 {
		t.Fatalf("niwa ran %d times, want none", f.count())
	}
	if err := m.Dismiss(fmt.Sprintf("%016x", 2)); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start(request(t)); err != nil {
		t.Fatalf("Start with %d records = %v", MaxRecords-1, err)
	}
}

func TestACancelledMakeIsCutOff(t *testing.T) {
	cases := []struct {
		what      string
		lines     []string
		wantLines int
	}{
		{"after the first line, before repos", []string{stepStarted}, 2},
		{"before any line", nil, 0},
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
			f.finish(m, niwarun.StreamResult{Cancelled: true, ExitCode: -1})
			rec, ok := readRecord(t, path, id)
			if !ok || rec.Running != "" || rec.NoRetry != NoRetryNotListed || rec.Listed || rec.Last.Reason != ReasonCutOff || len(rec.Lines) != c.wantLines {
				t.Fatalf("record = %+v, want cut off, not listed, %d lines", rec, c.wantLines)
			}
			if last := m.State().Last; last == nil || last.Sentence != CutOffSentence {
				t.Fatalf("last = %+v, want the cut-off sentence", last)
			}
			// After a restart it reads the same: not listed, no retry.
			_ = d.Close()
			m2, f2 := loaded(t, path)
			k := keptOf(t, m2, id)
			if k.NoRetry != NoRetryNotListed || k.Running != "" || k.Last.Sentence != CutOffSentence {
				t.Fatalf("after a restart = %+v", k)
			}
			if err := m2.Retry(id, "web"); !errors.Is(err, ErrNoRetry) || f2.count() != 0 {
				t.Fatalf("Retry = %v with %d runs, want ErrNoRetry and none", err, f2.count())
			}
		})
	}
}

func TestARefusedMakeLeavesNothingOnDisk(t *testing.T) {
	d, path := openDir(t)
	f := newFake()
	m := New(context.Background(), d, f, testGrace)
	if _, err := m.Start(request(t)); err != nil {
		t.Fatal(err)
	}
	f.say(t, refusedLine)
	f.finish(m, niwarun.StreamResult{ExitCode: 2})
	entries, err := os.ReadDir(filepath.Join(path, Dir))
	if err != nil || len(entries) != 0 {
		t.Fatalf("makes/ holds %v (%v), want nothing", entries, err)
	}
}

// A make niwa ended before its repos line, by failing or printing something
// bunki can't read, keeps niwa's answer: the cut-off rule and its not-listed
// word are only for a run bunki ended.
func TestAMakeNiwaEndedBeforeReposIsNotCutOff(t *testing.T) {
	cases := []struct {
		what  string
		lines []string
		res   niwarun.StreamResult
	}{
		{"niwa failed", []string{stepStarted}, niwarun.StreamResult{ExitCode: 1}},
		{"niwa printed junk", []string{stepStarted, "not json"}, niwarun.StreamResult{ExitCode: 0}},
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
			rec, ok := readRecord(t, path, id)
			if !ok || rec.Running != "" || rec.NoRetry == NoRetryNotListed || rec.Last.Reason == ReasonCutOff {
				t.Fatalf("record = %+v, want kept, not running, not cut off", rec)
			}
			if last := m.State().Last; last == nil || last.Sentence == CutOffSentence {
				t.Fatalf("last = %+v, want niwa's answer, not the cut-off sentence", last)
			}
		})
	}
}
