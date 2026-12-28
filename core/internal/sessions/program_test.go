package sessions

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// namedProcesses are fakeProcesses whose processes say which program they run.
// It keeps the leftovers it's asked to end.
type namedProcesses struct {
	*fakeProcesses
	program string
	left    []hostlib.LiveProcess
}

func (n *namedProcesses) Start(ctx context.Context, l hostlib.Launch, id hostlib.SessionID, answer child.Answerer) (Process, error) {
	p, err := n.fakeProcesses.Start(ctx, l, id, answer)
	if err != nil {
		return nil, err
	}
	return namedProcess{p, n.program}, nil
}

func (n *namedProcesses) EndOrphan(ctx context.Context, p hostlib.LiveProcess, id hostlib.SessionID) error {
	n.left = append(n.left, p)
	return n.fakeProcesses.EndOrphan(ctx, p, id)
}

type namedProcess struct {
	Process
	program string
}

func (p namedProcess) Live() hostlib.LiveProcess {
	live := p.Process.Live()
	live.Program = p.program
	return live
}

// openWith is open with processes other than the world's own.
func (w *world) openWith(procs Processes) *manager {
	w.t.Helper()
	dir, err := appdata.Open(w.path)
	if err != nil {
		w.t.Fatal(err)
	}
	m, err := open(w.t.Context(), Config{
		Dir: dir, Library: w.lib, Processes: procs, Requests: permreq.NewHosted(nil), Log: &w.own,
		CheckTools: func(context.Context) error { return nil },
		Env:        w.env, Credential: credential,
		NiwaPath: "/usr/bin/niwa", Shell: "/bin/zsh",
	}, w.every, w.after)
	if err != nil {
		w.t.Fatal(err)
	}
	w.dir, w.m = dir, m
	w.t.Cleanup(func() { m.cancel(); dir.Close() })
	return m
}

// A process an earlier bunki left is ended by the program the log has for it.
// A log from before bunki wrote the program has none, and opens all the same.
func TestTheLogNamesTheProgram(t *testing.T) {
	for name, program := range map[string]string{"a log with it": "/opt/claude", "an older log": ""} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			procs := &namedProcesses{fakeProcesses: w.procs, program: program}
			w.openWith(procs)
			s := w.start()
			data, err := os.ReadFile(filepath.Join(w.path, logPath(s.ID)))
			if err != nil {
				t.Fatal(err)
			}
			if has := strings.Contains(string(data), `"program"`); has != (program != "") {
				t.Fatalf("the log names a program: %v\n%s", has, data)
			}

			w.kill()
			m := w.openWith(procs)
			wantState(t, only(t, m), Stopped, WhyAppEnded)
			if want := []hostlib.LiveProcess{{PID: 1, Started: began, Program: program}}; !slices.Equal(procs.left, want) {
				t.Errorf("asked to end %+v, want %+v", procs.left, want)
			}
			if err := m.Resume(t.Context(), s.ID); err != nil {
				t.Errorf("the session doesn't resume: %v", err)
			}
		})
	}
}

// Whichever of the log and niwa names the program, it's kept.
func TestWithLiveKeepsTheProgram(t *testing.T) {
	bare := hostlib.LiveProcess{PID: 1, Started: 5}
	named := hostlib.LiveProcess{PID: 1, Started: 5, Program: "/opt/claude"}
	for _, c := range [][2]hostlib.LiveProcess{{named, bare}, {bare, named}} {
		if got := withLive([]hostlib.LiveProcess{c[0]}, &c[1]); !slices.Equal(got, []hostlib.LiveProcess{named}) {
			t.Errorf("%+v and %+v give %+v", c[0], c[1], got)
		}
	}
}
