package niwarun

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
)

// pidsOf waits for a fake niwa to write its own and its child's process ids
// to path.
func pidsOf(t *testing.T, path string) []int {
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

// ended reports whether pid has ended: no such process, or a zombie left
// for its new parent to reap.
func ended(pid int) bool {
	if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
		return true
	}
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	s := string(b)
	i := strings.LastIndexByte(s, ')')
	return i > 0 && i+2 < len(s) && s[i+2] == 'Z'
}

// waitEnded fails unless each process ends within d.
func waitEnded(t *testing.T, pids []int, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	for _, pid := range pids {
		for !ended(pid) {
			if time.Now().After(deadline) {
				t.Fatalf("process %d is still running %s on", pid, d)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
}

// testGrace is the grace these tests give a streaming run: api.RunGrace, the
// one bunki-core passes, which niwarun can't import.
const testGrace = 2 * time.Second

// TestEndingNiwa: ending a run sends SIGTERM to niwa's process group first,
// and SIGKILL the grace later when niwa ignores it; either way niwa and the
// child it left in the group end, and the run's wait returns.
func TestEndingNiwa(t *testing.T) {
	if KillWait != 500*time.Millisecond {
		t.Fatalf("KillWait %s, want 500ms", KillWait)
	}
	cases := []struct {
		what string
		// trap is the script's SIGTERM handling.
		trap string
		// term is whether niwa prints "term" on SIGTERM.
		term bool
		// min and max bound how long the run takes to end after its cancel.
		min, max time.Duration
	}{
		{"a niwa that ends on SIGTERM", "trap 'echo term; exit 143' TERM", true, 0, testGrace / 2},
		{"a niwa that ignores SIGTERM", "trap '' TERM", false, testGrace - 100*time.Millisecond, testGrace + KillWait + 500*time.Millisecond},
	}
	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			pids := filepath.Join(t.TempDir(), "pids")
			dir := fakeNiwa(t, c.trap+"\necho '{}'\nsleep 60 &\necho \"$$ $!\" > '"+pids+"'\nwait\n")
			name, f, repos := mustMake(t, "acme", filepath.Join(t.TempDir(), "acme"), "r")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			lines, wait := Runner{SearchPath: []string{"/bin", "/usr/bin", dir}}.Make(ctx, testGrace, name, f, repos)
			if l := <-lines; string(l) != "{}" {
				t.Fatalf("first line %q", l)
			}
			ids := pidsOf(t, pids)
			began := time.Now()
			cancel()
			got, res := collect(lines, wait)
			took := time.Since(began)
			if !res.Cancelled || res.Err != nil {
				t.Fatalf("result %+v, want cancelled with no error", res)
			}
			if took < c.min || took > c.max {
				t.Fatalf("the run ended %s after its cancel, want between %s and %s", took, c.min, c.max)
			}
			if c.term != (len(got) == 1 && got[0] == "term") {
				t.Fatalf("niwa printed %q after the cancel; SIGTERM first: %v", got, c.term)
			}
			waitEnded(t, ids, time.Second)
		})
	}
}

// TestEndingNiwaThatEndedOnItsOwn: a niwa that ends by itself gets no
// signal, and a child it left holding the output doesn't hold the run past
// the grace and the wait.
func TestEndingNiwaThatEndedOnItsOwn(t *testing.T) {
	pids := filepath.Join(t.TempDir(), "pids")
	dir := fakeNiwa(t, "echo '{}'\nsleep 60 &\necho \"$$ $!\" > '"+pids+"'\nexit 0\n")
	name, f, repos := mustMake(t, "acme", filepath.Join(t.TempDir(), "acme"), "r")
	began := time.Now()
	got, res := collect(Runner{SearchPath: []string{"/bin", "/usr/bin", dir}}.Make(context.Background(), testGrace, name, f, repos))
	t.Cleanup(func() { _ = syscall.Kill(pidsOf(t, pids)[1], syscall.SIGKILL) })
	if took := time.Since(began); took > testGrace+KillWait+time.Second {
		t.Fatalf("the run took %s with a child holding the output", took)
	}
	if len(got) != 1 || res.Cancelled || res.Err != nil || res.ExitCode != 0 {
		t.Fatalf("lines %q, result %+v; want one line and exit 0", got, res)
	}
}
