package kotorun

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

func TestNewDirAcceptsOnlyCleanAbsolutePaths(t *testing.T) {
	for _, ok := range []string{"/w/inst-1", "/a", "/home/dev/ws/inst 2"} {
		d, err := NewDir(ok)
		if err != nil || d.Arg() != ok {
			t.Errorf("NewDir(%q) = %q, %v; want it accepted as it is", ok, d.Arg(), err)
		}
	}
	for _, bad := range []string{"", "/", "relative/x", "-x", "/a/../b", "/a/./b", "/a/", "//a", "/a//b", "/a\nb", "/a\x00b", "/a\tb"} {
		if _, err := NewDir(bad); err == nil {
			t.Errorf("NewDir(%q) was accepted", bad)
		}
	}
}

func TestEnvIsNiwasPlusTheLocalBackend(t *testing.T) {
	in := []string{
		"PATH=/bin",
		"HOME=/home/dev",
		"KOTO_SESSION_BACKEND=cloud",
		"KOTO_SESSION_CLOUD_SECRET_KEY=secret",
		"KOTO_OTHER=no",
		"ANTHROPIC_API_KEY=no",
		"LC_ALL=C",
	}
	got := Env(in, []string{"/opt/bin"})
	want := []string{"PATH=/opt/bin", "HOME=/home/dev", "LC_ALL=C", "KOTO_SESSION_BACKEND=local"}
	if !slices.Equal(got, want) {
		t.Fatalf("Env = %q, want %q", got, want)
	}
}

// fakeKoto writes a shell-script koto to a new directory and returns it.
func fakeKoto(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "koto"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func mustDir(t *testing.T, p string) Dir {
	t.Helper()
	d, err := NewDir(p)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// cleanTemp is a temporary folder named by a clean path with symlinks
// resolved, as niwa reports instance paths.
func cleanTemp(t *testing.T) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// testSession is the harness session id the needs read is run for.
const testSession = "7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b"

func mustSession(t *testing.T, id string) niwarun.SessionID {
	t.Helper()
	s, err := niwarun.NewSessionID(id)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// reads are the ways the package runs koto. Each is given a folder
// to run in, which only the listings use; words gives the arguments koto
// gets for that folder and dir the folder it runs from, and max is the
// read's answer cap.
var reads = []struct {
	name  string
	run   func(Runner, context.Context, Dir) (Result, error)
	words func(folder string) string
	dir   func(folder string) string
	max   int
}{
	{"List", Runner.List, func(f string) string { return "session|list|--execution-dir|" + f + "|" }, same, MaxAnswer},
	{"ListSteps", Runner.ListSteps, func(f string) string { return "session|list|--steps|--execution-dir|" + f + "|" }, same, MaxAnswer},
	{"Needs", func(r Runner, ctx context.Context, _ Dir) (Result, error) {
		id, _ := niwarun.NewSessionID(testSession)
		return r.Needs(ctx, AnchorFor(id))
	}, func(string) string {
		return "decisions|open|--person|owner|--at|anchor-" + testSession + "|--format|v1|"
	}, func(string) string { return "/" }, NeedsMaxAnswer},
	{"Content", func(r Runner, ctx context.Context, _ Dir) (Result, error) {
		id, _ := NewNeedID(testNeed)
		return r.Content(ctx, id)
	}, func(string) string {
		return "decisions|content|read|--|" + testNeed + "|"
	}, func(string) string { return "/" }, ContentMaxAnswer},
	{"History", func(r Runner, ctx context.Context, _ Dir) (Result, error) {
		id, _ := NewNeedID(testNeed)
		return r.History(ctx, id)
	}, func(string) string {
		return "decisions|history|--|" + testNeed + "|"
	}, func(string) string { return "/" }, HistoryMaxAnswer},
	{"WaitByHarness", func(r Runner, ctx context.Context, _ Dir) (Result, error) {
		id, _ := niwarun.NewSessionID(testSession)
		return r.WaitByHarness(ctx, HarnessIDFor(id))
	}, func(string) string {
		return "wait|show|--harness-session|" + testSession + "|--format|v1|"
	}, func(string) string { return "/" }, MaxAnswer},
	{"WaitByName", func(r Runner, ctx context.Context, _ Dir) (Result, error) {
		n, _ := NewSessionName(testRaiser)
		return r.WaitByName(ctx, n)
	}, func(string) string {
		return "wait|show|" + testRaiser + "|--format|v1|"
	}, func(string) string { return "/" }, MaxAnswer},
	{"Mode", func(r Runner, ctx context.Context, _ Dir) (Result, error) {
		id, _ := niwarun.NewSessionID(testSession)
		return r.Mode(ctx, HarnessIDFor(id))
	}, func(string) string {
		return "session|mode|get|" + testSession + "|"
	}, func(string) string { return "/" }, MaxAnswer},
	{"Lease", func(r Runner, ctx context.Context, _ Dir) (Result, error) {
		id, _ := niwarun.NewSessionID(testSession)
		return r.Lease(ctx, id, HolderFor(testRoot))
	}, func(string) string {
		return "session|mode|lease|" + testSession + "|--holder|" + testHolder + "|--for|120|"
	}, func(string) string { return "/" }, LeaseMaxAnswer},
	{"Release", func(r Runner, ctx context.Context, _ Dir) (Result, error) {
		id, _ := niwarun.NewSessionID(testSession)
		return r.Release(ctx, id, HolderFor(testRoot))
	}, func(string) string {
		return "session|mode|lease|" + testSession + "|--holder|" + testHolder + "|--release|"
	}, func(string) string { return "/" }, LeaseMaxAnswer},
	{"Launch", func(r Runner, ctx context.Context, _ Dir) (Result, error) {
		id, _ := niwarun.NewSessionID(testSession)
		return r.Launch(ctx, id, LaunchTimeOf(testLaunchAt))
	}, func(string) string {
		return "session|mode|launch|" + testSession + "|--mode|auto|--by|person|--at|" + testLaunchTime + "|--label|dispatch|"
	}, func(string) string { return "/" }, LeaseMaxAnswer},
}

// testLaunchAt is the moment the launch runs give, in a zone other than
// UTC, and testLaunchTime that moment as koto gets it.
var testLaunchAt = time.Date(2026, 12, 17, 15, 0, 0, 123456789, time.FixedZone("EST", -5*60*60))

const testLaunchTime = "2026-12-17T20:00:00.123Z"

// testRoot is the workspace root the lease runs hold under, and testHolder
// its holder: "bunki:" and the first 16 hex digits of SHA-256("/home/dev/ws").
const (
	testRoot   = "/home/dev/ws"
	testHolder = "bunki:225ddb44308fcb62"
)

// testNeed is the need the content read is run for. It starts with '-', which
// koto's grammar allows and only the "--" before it keeps from being a flag.
const testNeed = "-raiser/000000000012"

func same(folder string) string { return folder }

// testRaiser is the session name the by-name wait read is run for, as koto
// writes a raiser's anchor.
const testRaiser = "anchor-" + testSession

func TestEachReadRunsItsOneShapeFromItsFolder(t *testing.T) {
	for _, read := range reads {
		t.Run(read.name, func(t *testing.T) {
			folder := cleanTemp(t)
			bin := fakeKoto(t, "printf '%s|' \"$@\"; printf '%s|' \"$(pwd -P)\"; cat; exit 4\n")
			res, err := read.run(Runner{SearchPath: []string{bin, "/usr/bin", "/bin"}}, context.Background(), mustDir(t, folder))
			if err != nil {
				t.Fatal(err)
			}
			want := read.words(folder) + read.dir(folder) + "|"
			if string(res.Stdout) != want || res.ExitCode != 4 {
				t.Fatalf("koto printed %q and exited %d, want %q and 4", res.Stdout, res.ExitCode, want)
			}
		})
	}
}

func TestAnchorForIsAnchorAndTheSessionID(t *testing.T) {
	if got := AnchorFor(mustSession(t, testSession)).Arg(); got != "anchor-"+testSession {
		t.Fatalf("AnchorFor = %q, want anchor-%s", got, testSession)
	}
	if got := AnchorFor(niwarun.SessionID{}).Arg(); got != "" {
		t.Fatalf("AnchorFor of the zero session id = %q, want an empty anchor", got)
	}
}

// AnchorSessions reads back what AnchorFor names, and a later anchor's
// family, the whole rest first.
func TestAnchorSessionsReadsAnchorNamesBack(t *testing.T) {
	for name, want := range map[string][]string{
		AnchorFor(mustSession(t, testSession)).Arg(): {testSession},
		"anchor-" + testSession + "-s2":              {testSession + "-s2", testSession},
		"anchor-x-s10":                               {"x-s10", "x"},
		"anchor-x-s1":                                {"x-s1"},
		"anchor-x-s02":                               {"x-s02"},
		"anchor-":                                    nil,
		"anchor":                                     nil,
		testSession:                                  nil,
		"Anchor-x":                                   nil,
	} {
		if got := AnchorSessions(name); !slices.Equal(got, want) {
			t.Errorf("AnchorSessions(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestNeedsRefusesAnEmptyAnchorWithoutRunningKoto(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	bin := fakeKoto(t, "touch "+marker+"\n")
	_, err := Runner{SearchPath: []string{bin, "/usr/bin", "/bin"}}.Needs(context.Background(), Anchor{})
	if !errors.Is(err, ErrNoAnchor) {
		t.Fatalf("Needs of an empty anchor = %v, want ErrNoAnchor", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("koto ran for an empty anchor")
	}
}

func TestNewNeedIDTakesOnlyKotosGrammar(t *testing.T) {
	for _, good := range []string{testNeed, "anchor-" + testSession + "/000000000001", "~a.b_c/123456789012", strings.Repeat("a", 128) + "/000000000001"} {
		if id, err := NewNeedID(good); err != nil || id.Arg() != good {
			t.Errorf("NewNeedID(%q) = %q, %v; want it accepted unchanged", good, id.Arg(), err)
		}
	}
	for _, bad := range []string{"", "a", "a/1", "/000000000001", "a/0000000000001", "a/00000000000x", "../000000000001", "a/b/000000000001",
		"a b/000000000001", "a/000000000001\n", "a/000000000001 --person", strings.Repeat("a", 129) + "/000000000001"} {
		if id, err := NewNeedID(bad); err == nil || id.Arg() != "" {
			t.Errorf("NewNeedID(%q) = %q, %v; want it refused", bad, id.Arg(), err)
		}
	}
}

func TestContentRefusesAnEmptyNeedIDWithoutRunningKoto(t *testing.T) {
	ran := filepath.Join(t.TempDir(), "ran")
	r := Runner{SearchPath: []string{fakeKoto(t, "touch '"+ran+"'\n"), "/usr/bin", "/bin"}}
	if _, err := r.Content(context.Background(), NeedID{}); !errors.Is(err, ErrNoNeedID) {
		t.Fatalf("Content of no need = %v, want %v", err, ErrNoNeedID)
	}
	if _, err := os.Stat(ran); !os.IsNotExist(err) {
		t.Fatalf("koto was run for no need (%v)", err)
	}
}

// HarnessIDFor keeps only what koto's token rule takes, so a niwa session
// id koto would refuse never reaches it.
func TestHarnessIDForTakesOnlyKotosTokenRule(t *testing.T) {
	if got := HarnessIDFor(mustSession(t, testSession)).Arg(); got != testSession {
		t.Fatalf("HarnessIDFor(%q) = %q, want the id itself", testSession, got)
	}
	long128 := "a" + strings.Repeat("b", 127)
	if got := HarnessIDFor(mustSession(t, long128)).Arg(); got != long128 {
		t.Fatalf("HarnessIDFor of a 128-character id = %q, want the id itself", got)
	}
	for _, refused := range []string{"7f3c.2a10", "a.b"} {
		if got := HarnessIDFor(mustSession(t, refused)); got != (HarnessID{}) {
			t.Errorf("HarnessIDFor(%q) = %q, want the zero value", refused, got.Arg())
		}
	}
	// niwa's own check refuses these too, giving the zero SessionID; whatever
	// reaches HarnessIDFor from them must be the zero value.
	for _, refused := range []string{"-x", "_x", "a" + strings.Repeat("b", 128), "", "a b", "a/b"} {
		id, _ := niwarun.NewSessionID(refused)
		if got := HarnessIDFor(id); got != (HarnessID{}) {
			t.Errorf("HarnessIDFor(%q) = %q, want the zero value", refused, got.Arg())
		}
	}
}

func TestHolderForIsBunkiAndTheRootsHash(t *testing.T) {
	for _, root := range []string{testRoot, testRoot + "/", "/home/dev/./ws", "/home/dev/x/../ws"} {
		if got := HolderFor(root).Arg(); got != testHolder {
			t.Errorf("HolderFor(%q) = %q, want %q", root, got, testHolder)
		}
	}
	for _, bad := range []string{"", "ws", "./ws", "-x"} {
		if got := HolderFor(bad).Arg(); got != "" {
			t.Errorf("HolderFor(%q) = %q, want an empty holder", bad, got)
		}
	}
	if HolderFor("/home/dev/other").Arg() == testHolder {
		t.Error("two roots share a holder")
	}
}

func TestLeaseAndReleaseRefuseAnEmptyIDOrHolderWithoutRunningKoto(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	r := Runner{SearchPath: []string{fakeKoto(t, "touch "+marker+"\n"), "/usr/bin", "/bin"}}
	id, h := mustSession(t, testSession), HolderFor(testRoot)
	for name, run := range map[string]func() (Result, error){
		"lease without an id":      func() (Result, error) { return r.Lease(context.Background(), niwarun.SessionID{}, h) },
		"lease without a holder":   func() (Result, error) { return r.Lease(context.Background(), id, Holder{}) },
		"release without an id":    func() (Result, error) { return r.Release(context.Background(), niwarun.SessionID{}, h) },
		"release without a holder": func() (Result, error) { return r.Release(context.Background(), id, Holder{}) },
	} {
		if _, err := run(); !errors.Is(err, ErrNoLease) {
			t.Errorf("%s = %v, want ErrNoLease", name, err)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("koto ran with nothing to lease")
	}
}

func TestLaunchTimeOfIsUTCToTheMillisecond(t *testing.T) {
	for _, c := range []struct {
		at   time.Time
		want string
	}{
		{testLaunchAt, testLaunchTime},
		{time.Date(2026, 12, 17, 20, 0, 0, 0, time.UTC), "2026-12-17T20:00:00.000Z"},
		{time.Date(2026, 1, 2, 3, 4, 5, 999999999, time.UTC), "2026-01-02T03:04:05.999Z"},
	} {
		if got := LaunchTimeOf(c.at).Arg(); got != c.want {
			t.Errorf("LaunchTimeOf(%v) = %q, want %q", c.at, got, c.want)
		}
	}
	if got := LaunchTimeOf(time.Time{}).Arg(); got != "" {
		t.Errorf("LaunchTimeOf of the zero time = %q, want an empty launch time", got)
	}
}

func TestLaunchRefusesAnEmptyIDOrTimeWithoutRunningKoto(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	r := Runner{SearchPath: []string{fakeKoto(t, "touch "+marker+"\n"), "/usr/bin", "/bin"}}
	id, at := mustSession(t, testSession), LaunchTimeOf(testLaunchAt)
	for name, run := range map[string]func() (Result, error){
		"launch without an id":           func() (Result, error) { return r.Launch(context.Background(), niwarun.SessionID{}, at) },
		"launch without a time":          func() (Result, error) { return r.Launch(context.Background(), id, LaunchTime{}) },
		"launch at the zero time":        func() (Result, error) { return r.Launch(context.Background(), id, LaunchTimeOf(time.Time{})) },
		"launch without an id or a time": func() (Result, error) { return r.Launch(context.Background(), niwarun.SessionID{}, LaunchTime{}) },
	} {
		if _, err := run(); !errors.Is(err, ErrNoLaunch) {
			t.Errorf("%s = %v, want ErrNoLaunch", name, err)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("koto ran with nothing to launch")
	}
}

func TestLeaseOutcomeReadsKotosAnswer(t *testing.T) {
	for _, c := range []struct {
		name string
		res  Result
		err  error
		want string
	}{
		{"an answer object", Result{Stdout: []byte(`{"session":"s1","mode":"interactive","lease":{"holder":"bunki:x"}}` + "\n")}, nil, LeaseHeld},
		{"an empty answer object", Result{Stdout: []byte(`{}`)}, nil, LeaseHeld},
		{"no_anchor with exit 2", Result{Stdout: []byte(`{"error":{"code":"no_anchor","message":"no anchor yet"}}`), ExitCode: 2}, nil, LeasePending},
		{"no_anchor with exit 1", Result{Stdout: []byte(`{"error":{"code":"no_anchor"}}`), ExitCode: 1}, nil, LeaseFailed},
		{"another refusal with exit 2", Result{Stdout: []byte(`{"error":{"code":"in_session"}}`), ExitCode: 2}, nil, LeaseFailed},
		{"an answer object with a failing exit", Result{Stdout: []byte(`{"mode":"interactive"}`), ExitCode: 1}, nil, LeaseFailed},
		{"no output", Result{}, nil, LeaseFailed},
		{"null", Result{Stdout: []byte("null")}, nil, LeaseFailed},
		{"an array", Result{Stdout: []byte("[]")}, nil, LeaseFailed},
		{"text", Result{Stdout: []byte("leased\n")}, nil, LeaseFailed},
		{"koto missing", Result{}, ErrNotFound, LeaseFailed},
		{"a time-out", Result{}, errors.New("koto didn't finish"), LeaseFailed},
	} {
		if got := LeaseOutcome(c.res, c.err); got != c.want {
			t.Errorf("%s: LeaseOutcome = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestWaitByHarnessRefusesAnEmptyHarnessIDWithoutRunningKoto(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	bin := fakeKoto(t, "touch "+marker+"\n")
	_, err := Runner{SearchPath: []string{bin, "/usr/bin", "/bin"}}.WaitByHarness(context.Background(), HarnessID{})
	if !errors.Is(err, ErrNoHarness) {
		t.Fatalf("WaitByHarness of an empty harness id = %v, want ErrNoHarness", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("koto ran for an empty harness id")
	}
}

func TestModeRefusesAnEmptyHarnessIDWithoutRunningKoto(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	bin := fakeKoto(t, "touch "+marker+"\n")
	_, err := Runner{SearchPath: []string{bin, "/usr/bin", "/bin"}}.Mode(context.Background(), HarnessID{})
	if !errors.Is(err, ErrNoHarness) {
		t.Fatalf("Mode of an empty harness id = %v, want ErrNoHarness", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("koto ran for an empty harness id")
	}
}

func TestEachReadRunsKotoOnTheLocalBackend(t *testing.T) {
	t.Setenv("KOTO_SESSION_BACKEND", "cloud")
	t.Setenv("KOTO_SESSION_CANARY", "reaches-nobody")
	t.Setenv("BUNKI_CANARY", "reaches-nobody")
	// Started from a shell inside an agent session, bunki-core carries the
	// session's variables, which would have koto refuse a lease.
	t.Setenv("CLAUDE_CODE_SESSION_ID", "agent-session")
	t.Setenv("KOTO_ANCHOR", "anchor-agent-session")
	for _, read := range reads {
		t.Run(read.name, func(t *testing.T) {
			// Only the names are printed: a host's own settings can be credentials.
			bin := fakeKoto(t, "env | cut -d= -f1 | grep -E '^(KOTO_|BUNKI_|CLAUDE_CODE_)'; printf 'backend=%s\\n' \"$KOTO_SESSION_BACKEND\"\n")
			res, err := read.run(Runner{SearchPath: []string{bin, "/usr/bin", "/bin"}}, context.Background(), mustDir(t, cleanTemp(t)))
			if err != nil {
				t.Fatal(err)
			}
			if out := string(res.Stdout); out != "KOTO_SESSION_BACKEND\nbackend=local\n" {
				t.Fatalf("koto got the variables and backend %q, want only KOTO_SESSION_BACKEND, set to local", out)
			}
		})
	}
}

func TestEachReadFindsKotoOnlyOnAbsoluteEntries(t *testing.T) {
	for _, read := range reads {
		t.Run(read.name, func(t *testing.T) {
			folder := cleanTemp(t)
			marker := filepath.Join(t.TempDir(), "ran")
			// A koto in the working folder, and the folder named relatively, must
			// never run.
			if err := os.WriteFile(filepath.Join(folder, "koto"), []byte("#!/bin/sh\ntouch "+marker+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Chdir(folder)
			_, err := read.run(Runner{SearchPath: []string{".", "relative"}}, context.Background(), mustDir(t, folder))
			if !errors.Is(err, ErrNotFound) {
				t.Fatalf("%s = %v, want ErrNotFound", read.name, err)
			}
			if _, err := os.Stat(marker); err == nil {
				t.Fatal("the koto in the working folder ran")
			}
		})
	}
}

func TestEachReadKillsTheGroupAtTheTimeLimit(t *testing.T) {
	for _, read := range reads {
		t.Run(read.name, func(t *testing.T) {
			pidFile := filepath.Join(t.TempDir(), "pid")
			bin := fakeKoto(t, "trap '' TERM\nsleep 30 &\necho $! > "+pidFile+"\nwait\n")
			began := time.Now()
			ctx := context.Background()
			if read.name == "Needs" || read.name == "Content" || read.name == "History" {
				// Its own limit is too long to wait for, so ctx ends first; the
				// kill is the same.
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, Timeout)
				defer cancel()
			}
			_, err := read.run(Runner{SearchPath: []string{bin, "/usr/bin", "/bin"}}, ctx, mustDir(t, cleanTemp(t)))
			if err == nil {
				t.Fatal("a koto that never ends returned no error")
			}
			if took := time.Since(began); took > Timeout+2*time.Second {
				t.Fatalf("%s took %v, past its %v limit", read.name, took, Timeout)
			}
			b, err := os.ReadFile(pidFile)
			if err != nil {
				t.Fatal(err)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil {
				t.Fatal(err)
			}
			for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(20 * time.Millisecond) {
				if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("koto's child %d outlived the run", pid)
				}
			}
		})
	}
}

// Nobody reads what koto prints on standard error, so something koto left
// running that holds it open costs no answer. Held standard output may lack
// its end, so that run is still an error.
func TestEachReadKeepsItsAnswerWithErrorOutputHeldOpen(t *testing.T) {
	for _, read := range reads {
		run := func(t *testing.T, sleepOutput string) (Result, error) {
			bin := fakeKoto(t, "printf '{}'\nsleep 5 </dev/null "+sleepOutput+" &\nexit 0\n")
			return read.run(Runner{SearchPath: []string{bin, "/usr/bin", "/bin"}}, context.Background(), mustDir(t, cleanTemp(t)))
		}
		t.Run(read.name+", standard error held open", func(t *testing.T) {
			if res, err := run(t, ">/dev/null"); err != nil || string(res.Stdout) != "{}" || res.ExitCode != 0 {
				t.Fatalf("%s = %q, exit %d, %v; want the answer {}", read.name, res.Stdout, res.ExitCode, err)
			}
		})
		t.Run(read.name+", standard output held open", func(t *testing.T) {
			if res, err := run(t, "2>/dev/null"); !errors.Is(err, exec.ErrWaitDelay) || len(res.Stdout) != 0 {
				t.Fatalf("%s = %q, %v; want no output and %v", read.name, res.Stdout, err, exec.ErrWaitDelay)
			}
		})
	}
}

// A run is cut at its own limit, and only the needs read's and the content
// read's are longer than Timeout: koto answering just past it is an answer
// there.
func TestOnlyTheNeedsReadOutlivesTimeout(t *testing.T) {
	r := Runner{SearchPath: []string{fakeKoto(t, "sleep 30\n"), "/usr/bin", "/bin"}}
	began := time.Now()
	if _, err := r.run(context.Background(), invocation{dir: RootDir, max: MaxAnswer, cut: 50 * time.Millisecond}); err == nil || !strings.Contains(err.Error(), "50ms") {
		t.Fatalf("a run past its limit = %v, want an error naming the limit", err)
	}
	if took := time.Since(began); took >= Timeout {
		t.Fatalf("the run took %s, past its own limit", took)
	}

	id := mustSession(t, testSession)
	r.SearchPath[0] = fakeKoto(t, "sleep 3.3\necho late\n")
	if res, err := r.Needs(context.Background(), AnchorFor(id)); err != nil || string(res.Stdout) != "late\n" {
		t.Fatalf("a needs read past Timeout = %q, %v; want its answer", res.Stdout, err)
	}
	need, err := NewNeedID(testNeed)
	if err != nil {
		t.Fatal(err)
	}
	if res, err := r.Content(context.Background(), need); err != nil || string(res.Stdout) != "late\n" {
		t.Fatalf("a content read past Timeout = %q, %v; want its answer", res.Stdout, err)
	}
	if NeedsTimeout <= Timeout {
		t.Fatalf("NeedsTimeout is %s, want it over %s", NeedsTimeout, Timeout)
	}
}

func TestEachReadRefusesAnAnswerOverItsCap(t *testing.T) {
	for _, read := range reads {
		t.Run(read.name, func(t *testing.T) {
			bin := fakeKoto(t, "head -c "+strconv.Itoa(read.max+1)+" /dev/zero\n")
			_, err := read.run(Runner{SearchPath: []string{bin, "/usr/bin", "/bin"}}, context.Background(), mustDir(t, cleanTemp(t)))
			if !errors.Is(err, ErrAnswerTooLarge) {
				t.Fatalf("%s = %v, want ErrAnswerTooLarge", read.name, err)
			}
		})
	}
}

// Each read keeps an answer of exactly its cap.
func TestEachReadKeepsAnAnswerAtItsCap(t *testing.T) {
	for _, read := range reads {
		t.Run(read.name, func(t *testing.T) {
			bin := fakeKoto(t, "head -c "+strconv.Itoa(read.max)+" /dev/zero\n")
			res, err := read.run(Runner{SearchPath: []string{bin, "/usr/bin", "/bin"}}, context.Background(), mustDir(t, cleanTemp(t)))
			if err != nil || len(res.Stdout) != read.max {
				t.Fatalf("%s kept %d bytes (%v), want all %d", read.name, len(res.Stdout), err, read.max)
			}
		})
	}
}

// NewSessionName takes exactly koto's session-name grammar up to 256
// bytes, so a name can't read as a flag, name a path or hold the ':' the
// page's raiser key splits at.
func TestNewSessionNameTakesOnlyKotosGrammar(t *testing.T) {
	long256 := "a" + strings.Repeat("b", 255)
	for _, ok := range []string{"anchor-x", testRaiser, "a.b~c_d-e", "Z", long256} {
		n, err := NewSessionName(ok)
		if err != nil || n.Arg() != ok {
			t.Errorf("NewSessionName(%q) = %q, %v; want it accepted as it is", ok, n.Arg(), err)
		}
	}
	for _, bad := range []string{"", "-x", "1x", ".x", "_x", "~x", "a/b", "a b", "a:b", "a\nb", "a\x00b", "a\tb", "caf\u00e9", "a" + strings.Repeat("b", 256), "--format"} {
		if n, err := NewSessionName(bad); err == nil || n != (SessionName{}) {
			t.Errorf("NewSessionName(%q) = %q, %v; want it refused with the zero value", bad, n.Arg(), err)
		}
	}
}

func TestWaitByNameRefusesAnEmptySessionNameWithoutRunningKoto(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	bin := fakeKoto(t, "touch "+marker+"\n")
	_, err := Runner{SearchPath: []string{bin, "/usr/bin", "/bin"}}.WaitByName(context.Background(), SessionName{})
	if !errors.Is(err, ErrNoSessionName) {
		t.Fatalf("WaitByName of an empty session name = %v, want ErrNoSessionName", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("koto ran for an empty session name")
	}
}
