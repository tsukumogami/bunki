package makes

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// stuckNiwa writes a shell-script niwa that prints lines, then starts a
// child (standing in for git), writes its own and the child's process ids
// to pids and waits, ignoring SIGTERM, so only the SIGKILL that follows the
// grace ends it. Left alone it ends by itself when the child's 60 seconds
// are up, so a test that never ends it still stops. It returns the runner
// and the pids file.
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
	return niwarun.Runner{SearchPath: []string{dir, "/bin", "/usr/bin"}}, pids
}

// heldNiwa runs the stuck niwa, but passes the end of the run's context on
// to it only once the test has called release. The limit itself runs on the
// real clock, from before niwa starts, so on a slow machine it can pass
// before the script has set its trap or printed a line; holding its effect
// back until the test has seen both keeps that from changing the outcome. It
// also keeps what the manager gave the run, for checkLimit.
type heldNiwa struct {
	niwarun.Runner
	release func()

	released chan struct{}
	called   time.Time
	deadline time.Time
	limited  bool
	grace    time.Duration
	res      niwarun.StreamResult
}

func holdNiwa(r niwarun.Runner) *heldNiwa {
	h := &heldNiwa{Runner: r, released: make(chan struct{})}
	h.release = sync.OnceFunc(func() { close(h.released) })
	return h
}

func (h *heldNiwa) Make(ctx context.Context, grace time.Duration, name niwarun.WorkspaceName, folder niwarun.Folder, repos niwarun.RepoLines) (<-chan niwarun.Line, func() niwarun.StreamResult) {
	lines, wait := h.Runner.Make(h.hold(ctx, grace), grace, name, folder, repos)
	return lines, h.keep(wait)
}

func (h *heldNiwa) Retry(ctx context.Context, grace time.Duration, folder niwarun.Folder, instance niwarun.WorkspaceName, repo niwarun.RepoName) (<-chan niwarun.Line, func() niwarun.StreamResult) {
	lines, wait := h.Runner.Retry(h.hold(ctx, grace), grace, folder, instance, repo)
	return lines, h.keep(wait)
}

// hold returns a context that ends once ctx has ended and the test has
// called release. It carries no deadline of its own, and its error is always
// context.Canceled; niwarun looks only at whether the context has ended.
func (h *heldNiwa) hold(ctx context.Context, grace time.Duration) context.Context {
	h.called, h.grace = time.Now(), grace
	h.deadline, h.limited = ctx.Deadline()
	held, cancel := context.WithCancel(context.WithoutCancel(ctx))
	go func() {
		<-h.released
		<-ctx.Done()
		cancel()
	}()
	return held
}

func (h *heldNiwa) keep(wait func() niwarun.StreamResult) func() niwarun.StreamResult {
	return func() niwarun.StreamResult {
		h.res = wait()
		return h.res
	}
}

// checkLimit checks that the run was given its limit and the grace. before
// is a time read just before the run was started. The manager sets the
// deadline between before and its call of niwa, so the deadline lies between
// those two times plus the limit however long the machine took.
func (h *heldNiwa) checkLimit(t *testing.T, before time.Time, limit time.Duration) {
	t.Helper()
	if !h.limited {
		t.Fatal("the run has no time limit")
	}
	if h.deadline.Before(before.Add(limit)) || h.deadline.After(h.called.Add(limit)) {
		t.Fatalf("the run's deadline is %s after its start, want %s", h.deadline.Sub(before), limit)
	}
	if h.grace != testGrace {
		t.Fatalf("the run's grace is %s, want %s", h.grace, testGrace)
	}
}

// checkKilled checks that a signal ended niwa. One that nothing ended exits
// by itself, with a status, when its child's 60 seconds are up.
func (h *heldNiwa) checkKilled(t *testing.T) {
	t.Helper()
	if h.res.Err != nil || h.res.ExitCode != -1 {
		t.Errorf("niwa's result = %+v, want it ended by a signal", h.res)
	}
}

// waitRepos waits until the manager has applied niwa's lines: the live run
// lists want, each repository in its state. It has no time limit of its own,
// since a slow machine could reach any: the stuck niwa ends by itself, and a
// run that ended without getting there fails.
func waitRepos(t *testing.T, m *Manager, want map[string]string) {
	t.Helper()
	for {
		cur := m.State().Current
		if cur == nil {
			t.Fatalf("the run ended before its repositories read %v: %+v", want, m.State().Last)
		}
		got := map[string]string{}
		for _, r := range cur.Repos {
			got[r.Name] = r.State
		}
		if maps.Equal(got, want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// readPids waits for the stuck niwa to write its and its child's ids. Like
// waitRepos it gives up only when the run has ended.
func readPids(t *testing.T, m *Manager, path string) []int {
	t.Helper()
	for {
		// Read before the file, so ids written just before the run ended
		// are still seen.
		ended := m.State().Current == nil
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
		if ended {
			t.Fatal("the fake niwa ended without writing its process ids")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// gone waits for each process to end; a zombie left for its new parent to
// reap counts as ended. Call it once the run has ended. The 20 seconds count
// from there, after SIGKILL went to the whole group: a killed process only
// has to be scheduled once to end, while the child, if it was left out, would
// sleep on for most of its 60 seconds.
func gone(t *testing.T, pids []int) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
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
	stuck, pids := stuckNiwa(t, stepStarted, reposThree, webCloned, docsFailed, apiStarted)
	niwa := holdNiwa(stuck)
	d, path := openDir(t)
	m := New(context.Background(), d, niwa, testGrace)
	if m.makeLimit != MakeLimit {
		t.Fatalf("a new manager's make limit is %s, want %s", m.makeLimit, MakeLimit)
	}
	m.makeLimit = 300 * time.Millisecond
	t.Cleanup(func() { niwa.release(); m.Wait() })
	before := time.Now()
	id, err := m.Start(limitedRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	niwa.checkLimit(t, before, m.makeLimit)
	waitRepos(t, m, map[string]string{"api": RepoCloning, "web": RepoCloned, "docs": RepoFailed})
	ids := readPids(t, m, pids)
	niwa.release()
	m.Wait()
	niwa.checkKilled(t)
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
	stuck, pids := stuckNiwa(t, apiRetryList, apiStarted)
	niwa := holdNiwa(stuck)
	m, _ := loaded(t, path)
	m.niwa = niwa
	if m.retryLimit != RetryLimit {
		t.Fatalf("a new manager's retry limit is %s, want %s", m.retryLimit, RetryLimit)
	}
	m.retryLimit = 300 * time.Millisecond
	t.Cleanup(func() { niwa.release(); m.Wait() })
	before := time.Now()
	if err := m.Retry(idA, "api"); err != nil {
		t.Fatal(err)
	}
	niwa.checkLimit(t, before, m.retryLimit)
	waitRepos(t, m, map[string]string{"api": RepoCloning, "web": RepoCloned, "docs": RepoFailed})
	ids := readPids(t, m, pids)
	// Past its limit, and with niwa still there, it reads as cleaning up.
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if cur := m.State().Current; cur != nil && cur.Cleaning {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("a retry past its limit reads %+v, want it cleaning up", m.State().Current)
		}
	}
	niwa.release()
	m.Wait()
	niwa.checkKilled(t)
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
	ids := readPids(t, m, pids)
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
