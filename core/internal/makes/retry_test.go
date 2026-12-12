package makes

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/refusal"
)

const (
	webUnreachable  = `{"schema":"niwa.create.progress/v1","event":"repo-finished","repo":"web","outcome":"failed","reason":"unreachable","detail":"<b>not found</b>"}`
	webUnreachable2 = `{"schema":"niwa.workspace.make/v1","workspace":"acme","repos":[{"name":"api","outcome":"cloned"},{"name":"web","outcome":"failed","reason":"unreachable","detail":"<b>not found</b>"}]}`
	retryRepos      = `{"schema":"niwa.create.progress/v1","event":"repos","step":"clone","repos":["web"]}`
	retryStarted    = `{"schema":"niwa.create.progress/v1","event":"repo-started","step":"clone","repo":"web"}`
	retryCloned     = `{"schema":"niwa.create.progress/v1","event":"repo-finished","step":"clone","repo":"web","outcome":"cloned"}`
	retryDone       = `{"schema":"niwa.workspace.retry/v1","instance_name":"acme","repo":"web","repos":[{"name":"api","outcome":"cloned"},{"name":"web","outcome":"cloned"}]}`
	retryFailed     = `{"schema":"niwa.workspace.retry/v1","instance_name":"acme","repo":"web","repos":[{"name":"api","outcome":"cloned"},{"name":"web","outcome":"failed","reason":"network","detail":"reset"}]}`
)

func retryRefusal(reason string) string {
	return `{"schema":"niwa.refusal/v1","command":"workspace retry","reason":"` + reason + `","detail":"niwa's words"}`
}

// again gives the fake fresh channels for the next run.
func (f *fakeNiwa) again() {
	f.lines = make(chan niwarun.Line, 64)
	f.res = make(chan niwarun.StreamResult, 1)
}

func (f *fakeNiwa) retried() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.retries...)
}

// notFinished runs a make that ends with api cloned and web unreachable and
// returns the manager, its fake niwa, the data directory and the record id.
func notFinished(t *testing.T) (*Manager, *fakeNiwa, string, string) {
	t.Helper()
	d, path := openDir(t)
	f := newFake()
	m := New(context.Background(), d, f, testGrace)
	id, err := m.Start(request(t))
	if err != nil {
		t.Fatal(err)
	}
	f.say(t, reposLine, apiCloned, webUnreachable, webUnreachable2)
	f.finish(m, niwarun.StreamResult{ExitCode: 7})
	if last := m.State().Last; last == nil || last.Result != NotFinished || last.Kind != KindMake {
		t.Fatalf("make ended %+v, want not-finished", last)
	}
	f.again()
	return m, f, path, id
}

func repoState(repos []Repo, name string) Repo {
	for _, r := range repos {
		if r.Name == name {
			return r
		}
	}
	return Repo{}
}

func TestANotFinishedMakeIsKeptAndServed(t *testing.T) {
	m, _, path, id := notFinished(t)
	st := m.State()
	if len(st.Records) != 1 {
		t.Fatalf("records = %+v, want one", st.Records)
	}
	k := st.Records[0]
	if k.ID != id || k.Name != "acme" || k.Folder != "/w/acme" || !k.Listed || k.Running != "" || k.NoRetry != "" || k.Last.Result != NotFinished || k.Last.Sentence != NotFinishedSentence {
		t.Fatalf("kept = %+v", k)
	}
	web := repoState(k.Repos, "web")
	if web.State != RepoFailed || web.Reason != "unreachable" || web.Detail != "<b>not found</b>" || web.Sentence != refusal.CloneSentence("unreachable") {
		t.Fatalf("web = %+v", web)
	}
	if api := repoState(k.Repos, "api"); api.State != RepoCloned || api.Sentence != "" {
		t.Fatalf("api = %+v", api)
	}
	if web := repoState(st.Last.Repos, "web"); web.Sentence != refusal.CloneSentence("unreachable") {
		t.Fatalf("last's web = %+v", web)
	}
	// The sentence is only served, never written.
	rec, ok := readRecord(t, path, id)
	if !ok || repoState(rec.Repos, "web").Sentence != "" {
		t.Fatalf("record = %+v", rec)
	}
}

func TestRetryClonesAndRemovesTheRecord(t *testing.T) {
	m, f, path, id := notFinished(t)
	if err := m.Retry(id, "web"); err != nil {
		t.Fatalf("Retry = %v", err)
	}
	if got := f.retried(); !slices.Equal(got, []string{"/w/acme acme web"}) {
		t.Fatalf("retries %q", got)
	}
	rec, _ := readRecord(t, path, id)
	if rec.Running != KindRetry || rec.RetryRepo != "web" || len(rec.Lines) != 2 {
		t.Fatalf("record while retrying = %+v", rec)
	}
	st := m.State()
	if st.Current == nil || st.Current.Kind != KindRetry || st.Current.Repo != "web" || len(st.Current.Steps) != 0 || st.Last != nil {
		t.Fatalf("state while retrying = %+v", st)
	}
	if st.Records[0].Running != KindRetry || st.Records[0].RetryRepo != "web" {
		t.Fatalf("kept while retrying = %+v", st.Records[0])
	}
	if err := m.Dismiss(id); !errors.Is(err, ErrBusy) {
		t.Fatalf("Dismiss while retrying = %v, want ErrBusy", err)
	}
	if err := m.Retry(id, "web"); !errors.Is(err, ErrBusy) {
		t.Fatalf("a second Retry = %v, want ErrBusy", err)
	}

	// The retry's repos line names web alone: api stays cloned.
	f.say(t, stepStarted, retryRepos)
	st = m.State()
	if api, web := repoState(st.Current.Repos, "api"), repoState(st.Current.Repos, "web"); api.State != RepoCloned || web.State != RepoWaiting || len(st.Current.Repos) != 2 {
		t.Fatalf("repos after the retry's repos line = %+v", st.Current.Repos)
	}
	f.say(t, retryStarted, retryCloned, stepFinished, retryDone)
	f.finish(m, niwarun.StreamResult{})

	st = m.State()
	if st.Current != nil || st.Last == nil || st.Last.Result != Finished || st.Last.Kind != KindRetry || st.Last.Repo != "web" || len(st.Records) != 0 {
		t.Fatalf("state after the retry = %+v %+v", st.Last, st.Records)
	}
	if _, ok := readRecord(t, path, id); ok {
		t.Fatal("the record is still there after every repository cloned")
	}
}

func TestRetryEndings(t *testing.T) {
	cases := []struct {
		what     string
		lines    []string
		res      niwarun.StreamResult
		result   string
		reason   string
		sentence string
		web      string
		noRetry  string
		kept     bool
	}{
		{"failed again", []string{retryRepos, retryFailed}, niwarun.StreamResult{ExitCode: 7}, NotFinished, ReasonNotCloned, NotFinishedSentence, RepoFailed, "", true},
		{"repo-path-occupied", []string{retryRefusal("repo-path-occupied")}, niwarun.StreamResult{ExitCode: 1}, Refused, "repo-path-occupied", refusal.RetrySentence("repo-path-occupied"), RepoFailed, "", true},
		{"instance-unknown", []string{retryRefusal("instance-unknown")}, niwarun.StreamResult{ExitCode: 1}, Refused, "instance-unknown", refusal.RetrySentence("instance-unknown"), RepoFailed, NoRetryInstanceUnknown, true},
		{"repo-cloned", []string{retryRefusal("repo-cloned")}, niwarun.StreamResult{ExitCode: 1}, Finished, "repo-cloned", "", RepoCloned, "", false},
		{"didn't start", nil, niwarun.StreamResult{Err: errors.New("no folder")}, Refused, ReasonNotStarted, RetryNotStartedSentence, RepoFailed, "", true},
		{"no answer", []string{retryRepos, retryStarted}, niwarun.StreamResult{ExitCode: 1}, Unreadable, "", UnreadableSentence, RepoUnknown, "", true},
		{"a make's answer", []string{webUnreachable2}, niwarun.StreamResult{}, Unreadable, "", UnreadableSentence, RepoFailed, "", true},
	}
	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			m, f, path, id := notFinished(t)
			if err := m.Retry(id, "web"); err != nil {
				t.Fatal(err)
			}
			f.say(t, c.lines...)
			f.finish(m, c.res)
			st := m.State()
			last := st.Last
			if last == nil || last.Result != c.result || last.Reason != c.reason || last.Sentence != c.sentence || last.Repo != "web" {
				t.Fatalf("last = %+v, want %s %s %q", last, c.result, c.reason, c.sentence)
			}
			if web := repoState(last.Repos, "web"); web.State != c.web {
				t.Fatalf("web = %+v, want %s", web, c.web)
			}
			rec, ok := readRecord(t, path, id)
			if ok != c.kept || len(st.Records) != map[bool]int{true: 1, false: 0}[c.kept] {
				t.Fatalf("record kept %v, served %d; want %v", ok, len(st.Records), c.kept)
			}
			if !ok {
				return
			}
			if rec.Running != "" || rec.RetryRepo != "" || rec.NoRetry != c.noRetry || rec.Last.Result != c.result || rec.Last.Reason != c.reason || rec.Last.Repo != "web" || len(rec.Lines) != 2 {
				t.Fatalf("kept record = %+v", rec)
			}
			k := st.Records[0]
			if k.NoRetry != c.noRetry || k.Last.Sentence != c.sentence || k.Last.Repo != "web" {
				t.Fatalf("kept = %+v", k)
			}
			if c.noRetry != "" && k.NoRetrySentence != refusal.RetrySentence(c.noRetry) {
				t.Fatalf("no_retry_sentence = %q", k.NoRetrySentence)
			}
		})
	}
}

func TestRepoClonedLeavesTheRecordWhileAnotherIsMissing(t *testing.T) {
	d, path := openDir(t)
	f := newFake()
	m := New(context.Background(), d, f, testGrace)
	id, err := m.Start(request(t))
	if err != nil {
		t.Fatal(err)
	}
	bothFailed := `{"schema":"niwa.workspace.make/v1","repos":[{"name":"api","outcome":"failed","reason":"network"},{"name":"web","outcome":"failed","reason":"unreachable"}]}`
	f.say(t, reposLine, bothFailed)
	f.finish(m, niwarun.StreamResult{ExitCode: 7})
	f.again()
	if err := m.Retry(id, "web"); err != nil {
		t.Fatal(err)
	}
	f.say(t, retryRefusal("repo-cloned"))
	f.finish(m, niwarun.StreamResult{ExitCode: 1})
	if last := m.State().Last; last.Result != Refused || last.Reason != "repo-cloned" {
		t.Fatalf("last = %+v", last)
	}
	rec, ok := readRecord(t, path, id)
	if !ok || repoState(rec.Repos, "web").State != RepoCloned || repoState(rec.Repos, "api").State != RepoFailed {
		t.Fatalf("record = %+v", rec)
	}

	// A retry's answer marks a repository it didn't try not-tried.
	f.again()
	if err := m.Retry(id, "api"); err != nil {
		t.Fatal(err)
	}
	f.say(t, `{"schema":"niwa.workspace.retry/v1","repo":"api","repos":[{"name":"api","outcome":"failed","reason":"network"},{"name":"web","outcome":"not-tried"}]}`)
	f.finish(m, niwarun.StreamResult{ExitCode: 7})
	if rec, _ := readRecord(t, path, id); repoState(rec.Repos, "web").State != RepoNotTried {
		t.Fatalf("record = %+v, want web not-tried", rec)
	}
}

func TestRetryRefusesWithoutRunningNiwa(t *testing.T) {
	m, f, path, id := notFinished(t)
	for what, c := range map[string]struct {
		id, repo string
		err      error
	}{
		"unknown id":   {"0123456789abcdef", "web", ErrUnknown},
		"unknown repo": {id, "nope", ErrRepo},
		"cloned repo":  {id, "api", ErrCloned},
	} {
		if err := m.Retry(c.id, c.repo); !errors.Is(err, c.err) {
			t.Errorf("%s: Retry = %v, want %v", what, err, c.err)
		}
	}

	// A record that can't be rewritten: the makes folder is read-only, so
	// the temporary file WriteFile renames into place can't be made.
	before, _ := os.ReadFile(filepath.Join(path, Dir, id+".json"))
	if err := os.Chmod(filepath.Join(path, Dir), 0o500); err != nil {
		t.Fatal(err)
	}
	err := m.Retry(id, "web")
	if err := os.Chmod(filepath.Join(path, Dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(err, ErrRecord) {
		t.Fatalf("Retry with an unwritable record = %v, want ErrRecord", err)
	}
	after, _ := os.ReadFile(filepath.Join(path, Dir, id+".json"))
	if string(before) != string(after) {
		t.Fatalf("the record changed:\n%s\n%s", before, after)
	}
	st := m.State()
	if f.count() != 1 || len(f.retried()) != 0 || st.Current != nil || st.Records[0].Running != "" {
		t.Fatalf("niwa ran %d times (%q), state %+v; want only the make", f.count(), f.retried(), st)
	}

	// instance-unknown holds: no further retry.
	if err := m.Retry(id, "web"); err != nil {
		t.Fatal(err)
	}
	f.say(t, retryRefusal("instance-unknown"))
	f.finish(m, niwarun.StreamResult{ExitCode: 1})
	f.again()
	if err := m.Retry(id, "web"); !errors.Is(err, ErrNoRetry) {
		t.Fatalf("Retry after instance-unknown = %v, want ErrNoRetry", err)
	}
	if len(f.retried()) != 1 {
		t.Fatalf("retries %q, want one", f.retried())
	}
}

func TestDismiss(t *testing.T) {
	m, _, path, id := notFinished(t)
	if err := m.Dismiss("0123456789abcdef"); !errors.Is(err, ErrUnknown) {
		t.Fatalf("Dismiss of an unknown id = %v", err)
	}
	if err := m.Dismiss(id); err != nil {
		t.Fatalf("Dismiss = %v", err)
	}
	if _, ok := readRecord(t, path, id); ok || len(m.State().Records) != 0 {
		t.Fatal("the record is still there after a dismiss")
	}
	if err := m.Dismiss(id); !errors.Is(err, ErrUnknown) {
		t.Fatalf("a second Dismiss = %v, want ErrUnknown", err)
	}
}

func TestLoad(t *testing.T) {
	m, f, path, id := notFinished(t)
	if err := m.Retry(id, "web"); err != nil {
		t.Fatal(err)
	}
	f.say(t, retryRefusal("instance-unknown"))
	f.finish(m, niwarun.StreamResult{ExitCode: 1})
	want := m.State().Records

	// Records that don't read are listed as unreadable by their file name
	// and left as they are; a file not named for an id isn't a record.
	dir := filepath.Join(path, Dir)
	bad := map[string]string{
		"aaaaaaaaaaaaaaaa.json": `{"v":1,"id":"bbbbbbbbbbbbbbbb","name":"acme","folder":"/w/acme","repos":[]}`,
		"cccccccccccccccc.json": `{"v":1,"id":"cccccccccccccccc","name":"-acme","folder":"/w/acme","repos":[]}`,
		"dddddddddddddddd.json": `{"v":1,"id":"dddddddddddddddd","name":"acme","folder":"w/acme","repos":[]}`,
		"eeeeeeeeeeeeeeee.json": `{"v":1,"id":"eeeeeeeeeeeeeeee","name":"acme","folder":"/w/acme","repos":[{"name":"--x","state":"failed"}]}`,
		"ffffffffffffffff.json": `{"v":1,"id":"ffffffffffffffff","name":"acme","folder":"/w/acme","lines":["-x"],"repos":[]}`,
		"0000000000000000.json": `not json`,
		"NOTANID.json":          `{"v":1,"id":"NOTANID","name":"acme","folder":"/w/acme","repos":[]}`,
	}
	for name, data := range bad {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// A second manager on a fresh handle stands in for a restart.
	_ = m.dir.Close()
	d, err := appdata.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	f2 := newFake()
	m2 := New(context.Background(), d, f2, testGrace)
	if err := m2.Load(); err != nil {
		t.Fatal(err)
	}
	var got []Kept
	unread := map[string]bool{}
	for _, k := range m2.State().Records {
		if k.Unreadable {
			if k.File != k.ID+".json" || k.NoRetry != NoRetryUnreadable || k.NoRetrySentence != refusal.NoRetrySentence(NoRetryUnreadable) || k.Name != "" || len(k.Repos) != 0 {
				t.Errorf("unreadable entry = %+v", k)
			}
			unread[k.File] = true
			continue
		}
		got = append(got, k)
	}
	if len(unread) != len(bad)-1 || unread["NOTANID.json"] {
		t.Fatalf("unreadable %v, want every bad file named for an id", unread)
	}
	if len(got) != 1 || got[0].ID != want[0].ID || got[0].NoRetry != NoRetryInstanceUnknown || got[0].Last.Reason != "instance-unknown" || repoState(got[0].Repos, "web").Sentence != refusal.CloneSentence("unreachable") {
		t.Fatalf("loaded %+v, want %+v", got, want)
	}
	if err := m2.Retry(id, "web"); !errors.Is(err, ErrNoRetry) || f2.count() != 0 {
		t.Fatalf("Retry after the restart = %v with %d runs, want ErrNoRetry and none", err, f2.count())
	}
	for name, data := range bad {
		if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != data {
			t.Errorf("%s changed: %v", name, err)
		}
	}

	// No makes folder at all holds no records.
	d3, _ := openDir(t)
	m3 := New(context.Background(), d3, newFake(), testGrace)
	if err := m3.Load(); err != nil || len(m3.State().Records) != 0 {
		t.Fatalf("Load with no makes folder = %v %+v", err, m3.State().Records)
	}
}
