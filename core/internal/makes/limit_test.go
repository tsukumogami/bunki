package makes

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// stuckNiwa writes a shell-script niwa that prints lines, then starts a
// child (standing in for git), writes its own and the child's process ids
// to pids and waits, ignoring SIGTERM, so only the SIGKILL that follows the
// grace ends it. It returns the runner and the pids file.
func stuckNiwa(t *testing.T, lines ...string) (niwarun.Runner, string) {
	t.Helper()
	dir := t.TempDir()
	pids := filepath.Join(dir, "pids")
	var script strings.Builder
	script.WriteString("#!/bin/sh\ntrap '' TERM\n")
	for _, l := range lines {
		script.WriteString("printf '%s\\n' '" + l + "'\n")
	}
	script.WriteString("sleep 60 &\necho \"$$ $!\" > '" + pids + "'\nwait\n")
	if err := os.WriteFile(filepath.Join(dir, "niwa"), []byte(script.String()), 0o755); err != nil {
		t.Fatal(err)
	}
	return niwarun.Runner{SearchPath: []string{"/bin", "/usr/bin", dir}}, pids
}

// readPids waits for the stuck niwa to write its and its child's ids.
func readPids(t *testing.T, path string) []int {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		b, err := os.ReadFile(path)
		if f := strings.Fields(string(b)); err == nil && len(f) == 2 {
			var out []int
			for _, s := range f {
				n, err := strconv.Atoi(s)
				if err != nil {
					t.Fatal(err)
				}
				out = append(out, n)
			}
			return out
		}
		if time.Now().After(deadline) {
			t.Fatal("the fake niwa didn't write its process ids")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// gone waits a few seconds for each process to end; a zombie left for its
// new parent to reap counts as ended.
func gone(t *testing.T, pids []int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for _, pid := range pids {
		for {
			err := syscall.Kill(pid, 0)
			if errors.Is(err, syscall.ESRCH) || zombie(pid) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("process %d is still running", pid)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
}

func zombie(pid int) bool {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	s := string(b)
	i := strings.LastIndexByte(s, ')')
	return i > 0 && i+2 < len(s) && s[i+2] == 'Z'
}

// limitedRequest is a make of api, web and docs into a folder that exists
// under the test's directory.
func limitedRequest(t *testing.T) Request {
	t.Helper()
	parent := t.TempDir()
	name, err := niwarun.NewWorkspaceName("acme")
	if err != nil {
		t.Fatal(err)
	}
	folder, err := niwarun.NewFolder(filepath.Join(parent, "acme"))
	if err != nil {
		t.Fatal(err)
	}
	repos, err := niwarun.NewRepoLines([]string{"https://example.test/api.git", "https://example.test/web.git", "https://example.test/docs.git"})
	if err != nil {
		t.Fatal(err)
	}
	return Request{Name: name, Folder: folder, Repos: repos}
}

const (
	reposThree   = `{"schema":"niwa.create.progress/v1","event":"repos","repos":["api","web","docs"]}`
	webCloned    = `{"schema":"niwa.create.progress/v1","event":"repo-finished","repo":"web","outcome":"cloned"}`
	docsFailed   = `{"schema":"niwa.create.progress/v1","event":"repo-finished","repo":"docs","outcome":"failed","reason":"clone-failed","detail":"no such repository"}`
	apiRetryList = `{"schema":"niwa.create.progress/v1","event":"repos","repos":["api"]}`
)

// TestMakeTimeLimit: a make still running at its limit is ended, its
// process group included, and reads as an answer bunki couldn't read, not
// as cut off. Repositories niwa reported keep their state; the rest are
// unknown.
func TestMakeTimeLimit(t *testing.T) {
	if MakeLimit != 60*time.Minute {
		t.Fatalf("MakeLimit = %s, want 60 minutes", MakeLimit)
	}
	niwa, pids := stuckNiwa(t, stepStarted, reposThree, webCloned, docsFailed, apiStarted)
	d, path := openDir(t)
	m := New(context.Background(), d, niwa, testGrace)
	m.makeLimit = 300 * time.Millisecond
	began := time.Now()
	id, err := m.Start(limitedRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	ids := readPids(t, pids)
	m.Wait()
	took := time.Since(began)
	if took > m.makeLimit+testGrace+niwarun.KillWait+time.Second {
		t.Errorf("the make ended %s after it started, past its limit and the grace", took)
	}
	gone(t, ids)

	last := m.State().Last
	if last == nil || last.Result != Unreadable || last.Sentence != UnreadableSentence || last.Reason == ReasonCutOff {
		t.Fatalf("last = %+v, want unreadable with the unreadable sentence", last)
	}
	rec, ok := readRecord(t, path, id)
	if !ok || rec.Running != "" || rec.Last.Result != Unreadable || rec.Last.Reason == ReasonCutOff || rec.NoRetry != "" {
		t.Fatalf("record = %+v, want kept, not running, unreadable and retryable", rec)
	}
	want := map[string]string{"api": RepoUnknown, "web": RepoCloned, "docs": RepoFailed}
	for name, state := range want {
		if got := repoState(rec.Repos, name).State; got != state {
			t.Errorf("%s is %q, want %q", name, got, state)
		}
	}
	if k := keptOf(t, m, id); k.Last.Sentence != UnreadableSentence {
		t.Errorf("kept record's sentence = %q, want the unreadable sentence", k.Last.Sentence)
	}
}

// TestRetryTimeLimit: a retry past its limit is ended the same way, and the
// other repositories keep their state.
func TestRetryTimeLimit(t *testing.T) {
	if RetryLimit != 30*time.Minute {
		t.Fatalf("RetryLimit = %s, want 30 minutes", RetryLimit)
	}
	req := limitedRequest(t)
	if err := os.Mkdir(req.Folder.Arg(), 0o700); err != nil {
		t.Fatal(err)
	}
	path := dataDir(t)
	plant(t, path, Record{
		V: 1, ID: idA, Name: req.Name.Arg(), Folder: req.Folder.Arg(), Lines: req.Repos.Lines(), Listed: true,
		Repos: []Repo{{Name: "api", State: RepoFailed, Reason: "clone-failed"}, {Name: "web", State: RepoCloned}, {Name: "docs", State: RepoFailed, Reason: "clone-failed"}},
		Last:  RecordLast{Result: NotFinished, Reason: ReasonNotCloned},
	})
	niwa, pids := stuckNiwa(t, apiRetryList, apiStarted)
	m, _ := loaded(t, path)
	m.niwa = niwa
	m.retryLimit = 300 * time.Millisecond
	if err := m.Retry(idA, "api"); err != nil {
		t.Fatal(err)
	}
	ids := readPids(t, pids)
	m.Wait()
	gone(t, ids)

	last := m.State().Last
	if last == nil || last.Result != Unreadable || last.Sentence != UnreadableSentence || last.Reason == ReasonCutOff || last.Kind != KindRetry {
		t.Fatalf("last = %+v, want an unreadable retry", last)
	}
	rec, ok := readRecord(t, path, idA)
	if !ok || rec.Running != "" || rec.RetryRepo != "" || rec.Last.Result != Unreadable || rec.Last.Reason == ReasonCutOff {
		t.Fatalf("record = %+v, want kept, not running, unreadable", rec)
	}
	want := map[string]string{"api": RepoUnknown, "web": RepoCloned, "docs": RepoFailed}
	for name, state := range want {
		if got := repoState(rec.Repos, name).State; got != state {
			t.Errorf("%s is %q, want %q", name, got, state)
		}
	}
}

// TestBunkiEndingIsCutOffNotTheLimit: with a limit still far off, bunki
// ending reads as cut off, as it did before the limits.
func TestBunkiEndingIsCutOffNotTheLimit(t *testing.T) {
	niwa, pids := stuckNiwa(t, stepStarted, reposThree, webCloned)
	d, path := openDir(t)
	ctx, cancel := context.WithCancel(context.Background())
	m := New(ctx, d, niwa, testGrace)
	id, err := m.Start(limitedRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	ids := readPids(t, pids)
	cancel()
	m.Wait()
	gone(t, ids)
	rec, ok := readRecord(t, path, id)
	if !ok || rec.Running != "" || rec.Last.Reason != ReasonCutOff {
		t.Fatalf("record = %+v, want cut off", rec)
	}
	if last := m.State().Last; last == nil || last.Sentence != CutOffSentence {
		t.Fatalf("last = %+v, want the cut-off sentence", last)
	}
}
