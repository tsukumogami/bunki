package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/hostlib/hostlibtest"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	sessionmgr "github.com/tsukumogami/bunki/core/internal/sessions"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// ownLibrary is niwa's fake, with launches of the scripted stand-in for Claude Code.
type ownLibrary struct {
	*hostlibtest.Fake
	claude string // the stand-in
	log    string // what it was started with and sent
	dir    string // where it starts, since the fake's instances are no folders
}

func (l ownLibrary) real(launch hostlib.Launch, err error) (hostlib.Launch, error) {
	launch.Program, launch.Dir = l.claude, l.dir
	if n := len(launch.Args); n > 0 {
		launch.Args = hostlib.Hidden{"--resume", launch.Args[n-1], "--fake-log", l.log}
	}
	return launch, err
}

func (l ownLibrary) ComposeLaunch(ctx context.Context, r hostlib.Registered) (hostlib.Launch, error) {
	return l.real(l.Fake.ComposeLaunch(ctx, r))
}

func (l ownLibrary) ComposeResume(ctx context.Context, r hostlib.Resume) (hostlib.Launch, error) {
	return l.real(l.Fake.ComposeResume(ctx, r))
}

// newOwnLibrary builds the stand-in, in a folder for the search path.
func newOwnLibrary(t *testing.T) ownLibrary {
	t.Helper()
	l := ownLibrary{Fake: hostlibtest.New(), claude: filepath.Join(t.TempDir(), "claude"), log: filepath.Join(t.TempDir(), "log"), dir: t.TempDir()}
	if out, err := exec.Command("go", "build", "-o", l.claude, "github.com/tsukumogami/bunki/core/tools/fakeclaude").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	return l
}

// startWithLibrary runs bunki-core with lib, and gives its session manager too.
func startWithLibrary(t *testing.T, l fixture.Layout, data string, lib ownLibrary) (started, sessionmgr.Manager, func()) {
	t.Helper()
	opened := make(chan sessionmgr.Manager, 1)
	path := l.NiwaDir + string(os.PathListSeparator) + filepath.Dir(lib.claude)
	s, stop := startOwn(t, l, path, data, func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
		return runWith(ctx, args, stdin, stdout, stderr, ownSessions{library: lib, opened: func(m sessionmgr.Manager) { opened <- m }})
	})
	return s, <-opened, stop
}

// The bunki-core that ships runs no session itself: it leaves none of the manager's
// files, and its list is niwa's. One given a library does leave them.
func TestRunOpensNoSessionManager(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	lib := newOwnLibrary(t) // before a start sets PATH, which building it needs
	for _, given := range []bool{false, true} {
		data := filepath.Join(t.TempDir(), "data")
		var s started
		var stop func()
		if given {
			s, _, stop = startWithLibrary(t, l, data, lib)
		} else {
			s, stop = startIn(t, l, l.NiwaDir, data)
		}
		s.taskID(t, s.exchange(t)) // the one session niwa lists
		stop()
		for _, name := range []string{appdata.CopyIDFile, "sessions"} {
			if _, err := os.Stat(filepath.Join(data, name)); (err == nil) != given {
				t.Errorf("with a library %v, %s: %v", given, name, err)
			}
		}
	}
}

// Without its own sessions read back bunki-core would take them for niwa's, so it
// doesn't start.
func TestRunStopsWithoutItsOwnSessions(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", l.NiwaDir)
	t.Setenv("HOME", l.Home)
	t.Setenv("CLAUDE_CONFIG_DIR", l.ClaudeHome)
	lib := hostlibtest.New()
	lib.Fail("OwnHolds", errors.New("the holds are damaged"))
	var stdout, stderr syncBuffer
	args := []string{"--port", "0", "--data-dir", filepath.Join(t.TempDir(), "data")}
	if code := runWith(t.Context(), args, nil, &stdout, &stderr, ownSessions{library: lib}); code != 1 || stdout.String() != "" ||
		!strings.Contains(stderr.String(), "can't open the sessions bunki runs itself: ") {
		t.Errorf("exit %d, printed %q and %q", code, stdout.String(), stderr.String())
	}
}

// A stop ends the process of a session bunki runs itself, and neither a message that
// waits for its turn to end nor one its process never read is lost: the first still
// waits at the next start, the second is back in the box.
func TestStopKeepsOwnSessionsMessages(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	lib := newOwnLibrary(t)
	for _, c := range []struct {
		name          string
		queued        bool // in the process, behind its turn, and not held by bunki
		state, reason string
	}{
		{"held", false, pagedata.HeldWaiting, ""},
		{"queued", true, pagedata.HeldReturned, refusal.OwnNotGot},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := filepath.Join(t.TempDir(), "data")
			lib := lib
			lib.Fake = hostlibtest.New()
			s, m, stop := startWithLibrary(t, l, data, lib)
			cred := s.exchange(t)
			own, err := m.Start(t.Context(), sessionmgr.StartRequest{Workspace: l.Workspace, Message: "long"})
			if err != nil {
				t.Fatal(err)
			}
			waitFor(t, "the session's turn", time.Now(), 20*time.Second, func() bool {
				got, ok := m.ByDispatch(own.DispatchID)
				return ok && got.State == sessionmgr.Running && got.Working
			})
			if c.queued {
				if err := m.Message(t.Context(), own.ID, "heron"); err != nil {
					t.Fatal(err)
				}
			} else {
				status, body := do(t, "POST", s.base+"api/tasks/"+string(own.DispatchID)+"/messages", `{"text":"heron","mode":"hold"}`,
					map[string]string{"Origin": s.origin, guard.CredentialHeader: cred})
				var answer struct{ Result string }
				if err := json.Unmarshal(body, &answer); status != 200 || err != nil || answer.Result != "held" {
					t.Fatalf("the message = %d %s, want it held", status, body)
				}
			}

			from := time.Now()
			stop()
			if took := time.Since(from); took > api.ShutdownLimit {
				t.Errorf("the stop took %v, longer than %v", took, api.ShutdownLimit)
			}
			if got, _ := m.ByDispatch(own.DispatchID); got.State == sessionmgr.Running {
				t.Errorf("the session is still %s", got.State)
			}
			dir, err := appdata.Open(data)
			if err != nil {
				t.Fatal(err)
			}
			defer dir.Close()
			store, err := held.Load(dir, func() ([]string, error) { return []string{l.Workspace}, nil })
			if err != nil {
				t.Fatal(err)
			}
			got := store.All()[string(own.DispatchID)]
			// The stop may come before bunki has seen the process read the first
			// message, which is then kept too, as one that may have arrived.
			if c.queued && got.Text == "long\n\nheron" && got.State == c.state && got.Reason == held.ReasonUnreadable {
				return
			}
			if got.Text != "heron" || got.State != c.state || got.Reason != c.reason {
				t.Errorf("the next start reads %+v, want it %s for %q", got, c.state, c.reason)
			}
		})
	}
}
