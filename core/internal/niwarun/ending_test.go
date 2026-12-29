package niwarun

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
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

// testGrace is the grace these tests give a streaming run, shorter than the
// api.MakeGrace bunki-core passes so they don't take as long.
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
		// start is how the script sets its SIGTERM handling and starts its
		// child. A handler is set after the child has started: a child forked
		// with one set loses a SIGTERM that lands before its exec. An ignored
		// SIGTERM is set first, for the child to ignore it too. The handler
		// mustn't kill the child: the first case is what catches a run that
		// signals niwa and not its group.
		start string
		// term is whether niwa prints "term" on SIGTERM.
		term bool
		// min and max bound how long the run takes to end after its cancel.
		min, max time.Duration
	}{
		{"a niwa that ends on SIGTERM", "sleep 60 &\ntrap 'echo term; exit 143' TERM", true, 0, testGrace / 2},
		{"a niwa that ignores SIGTERM", "trap '' TERM\nsleep 60 &", false, testGrace - 100*time.Millisecond, testGrace + KillWait + 500*time.Millisecond},
	}
	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			pids := filepath.Join(t.TempDir(), "pids")
			// The loop isn't a wait: a SIGTERM that lands around one can go untaken or crash the shell.
			// It's counted so a niwa nobody stops ends by itself, after a minute or so.
			dir := fakeNiwa(t, c.start+"\necho '{}'\necho \"$$ $!\" > '"+pids+"'\ni=0; while [ $i -lt 1200 ]; do /bin/sleep 0.05; i=$((i+1)); done\n")
			name, f, repos := mustMake(t, "acme", filepath.Join(t.TempDir(), "acme"), "r")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			lines, wait := Runner{SearchPath: []string{dir, "/bin", "/usr/bin"}}.Make(ctx, testGrace, name, f, repos)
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
// leftoverWait and KillWait, however long the grace is.
func TestEndingNiwaThatEndedOnItsOwn(t *testing.T) {
	pids := filepath.Join(t.TempDir(), "pids")
	dir := fakeNiwa(t, "echo '{}'\nsleep 60 &\necho \"$$ $!\" > '"+pids+"'\nexit 0\n")
	name, f, repos := mustMake(t, "acme", filepath.Join(t.TempDir(), "acme"), "r")
	began := time.Now()
	got, res := collect(Runner{SearchPath: []string{dir, "/bin", "/usr/bin"}}.Make(context.Background(), 10*testGrace, name, f, repos))
	t.Cleanup(func() { _ = syscall.Kill(pidsOf(t, pids)[1], syscall.SIGKILL) })
	if took := time.Since(began); took > leftoverWait+KillWait+time.Second {
		t.Fatalf("the run took %s with a child holding the output", took)
	}
	if len(got) != 1 || res.Cancelled || res.Err != nil || res.ExitCode != 0 {
		t.Fatalf("lines %q, result %+v; want one line and exit 0", got, res)
	}
}

// lateEnv names, for the test binary TestEndingNiwaLate runs again, the
// folder of its fake niwa. holdEnv is set when that run holds the scheduler.
const (
	lateEnv = "BUNKI_LATE_KILL_NIWA"
	holdEnv = "BUNKI_LATE_KILL_HOLD"
)

// lateHold is how long a held run stops the scheduler: longer than
// testGrace and KillWait together, so a wait bounded by both is over the
// moment it's let go, while a grace that starts only then still has all of
// testGrace to run.
const lateHold = 3 * time.Second

// lateContext runs hold once, in a goroutine of its own, the first time Err
// is asked for after the context ended. A run asks right after it sends
// SIGTERM, on the goroutine that sent it. With one scheduler thread the
// newest goroutine runs next, so hold runs ahead of any goroutine the cancel
// started before that. The race detector's build makes that a coin toss for
// each new goroutine, so Err starts 64 of them, and the first to run holds.
type lateContext struct {
	context.Context
	asked, held sync.Once
	hold        func()
}

func (c *lateContext) Err() error {
	err := c.Context.Err()
	if err != nil {
		c.asked.Do(func() {
			for range 64 {
				go c.held.Do(c.hold)
			}
		})
	}
	return err
}

// TestEndingNiwaLate: a child of niwa that ignores SIGTERM ends with the
// run, even when whatever the cancel started is served later than the grace
// and KillWait together. The held case forces that order: the test runs its
// own binary again with one scheduler thread and no preemption, and
// lateContext holds that thread in a system call, which costs no processor
// time. The other case is the same run with nothing held.
func TestEndingNiwaLate(t *testing.T) {
	if dir := os.Getenv(lateEnv); dir != "" {
		lateRun(t, dir, os.Getenv(holdEnv) != "")
		return
	}
	cases := []struct{ what, hold, pids, dir string }{{what: "served at once"}, {what: "held", hold: "1"}}
	// Both niwas are written before either case starts a process. A process
	// started while a niwa is being written holds it open for writing until it
	// runs its own program, and Linux refuses to start the niwa meanwhile, with
	// "text file busy".
	for i := range cases {
		c := &cases[i]
		c.pids = filepath.Join(t.TempDir(), "pids")
		c.dir = fakeNiwa(t, "trap '' TERM\n/bin/sleep 60 &\necho \"$$ $!\" > '"+c.pids+"'\necho '{}'\nwait\n")
	}
	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			t.Parallel()
			again := exec.Command(os.Args[0], "-test.run=^TestEndingNiwaLate$", "-test.v=false")
			again.Env = append(os.Environ(), lateEnv+"="+c.dir, holdEnv+"="+c.hold, "GOMAXPROCS=1", "GODEBUG=asyncpreemptoff=1")
			out, err := again.CombinedOutput()
			ids := pidsOf(t, c.pids)
			t.Cleanup(func() {
				for _, pid := range ids {
					if !ended(pid) {
						_ = syscall.Kill(pid, syscall.SIGKILL)
					}
				}
			})
			if err != nil || !strings.Contains(string(out), "cancelled: true") {
				t.Fatalf("the run in its own process: %v\n%s", err, out)
			}
			for deadline := time.Now().Add(5 * time.Second); !ended(ids[1]); time.Sleep(20 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatalf("niwa's child, process %d, keeps running after the run ended", ids[1])
				}
			}
			waitEnded(t, ids[:1], time.Second)
		})
	}
}

// lateRun cancels a make on the fake niwa in dir, with the scheduler held
// from the cancel on if hold is set, and prints how the run ended.
func lateRun(t *testing.T, dir string, hold bool) {
	name, f, repos := mustMake(t, "acme", filepath.Join(t.TempDir(), "acme"), "r")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	held := make(chan struct{})
	if hold {
		ctx = &lateContext{Context: ctx, hold: holdScheduler(t, held)}
	} else {
		close(held)
	}
	lines, wait := Runner{SearchPath: []string{dir, "/bin", "/usr/bin"}}.Make(ctx, testGrace, name, f, repos)
	if l := <-lines; string(l) != "{}" {
		t.Fatalf("first line %q", l)
	}
	cancel()
	for l := range lines {
		t.Fatalf("niwa printed %q after the cancel", l)
	}
	// The run's output is over and wait hasn't asked the context yet, so
	// only the cancel can have started the hold.
	select {
	case <-held:
	default:
		t.Fatal("nothing was held: the run no longer asks its context for the error right after it sends SIGTERM, so this test doesn't force the order it's for")
	}
	fmt.Printf("cancelled: %v\n", wait().Cancelled)
}

// holdScheduler returns a function that blocks for lateHold and then closes
// held. It waits in raw system calls, which don't tell the scheduler that
// they block, for a process that sleeps, so the scheduler thread it runs on
// serves nothing else.
func holdScheduler(t *testing.T, held chan struct{}) func() {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	sleeper := exec.Command("/bin/sh", "-c", "read x; exec /bin/sleep "+strconv.Itoa(int(lateHold/time.Second)))
	sleeper.Stdin = r
	if err := sleeper.Start(); err != nil {
		t.Fatal(err)
	}
	fd, pid, line := w.Fd(), uintptr(sleeper.Process.Pid), []byte("\n")
	return func() {
		defer runtime.KeepAlive(w) // Collected, w would close fd and start the sleep early.
		_, _, _ = syscall.RawSyscall(syscall.SYS_WRITE, fd, uintptr(unsafe.Pointer(&line[0])), 1)
		_, _, _ = syscall.RawSyscall6(syscall.SYS_WAIT4, pid, 0, 0, 0, 0, 0)
		close(held)
	}
}
