package child

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// orphan starts a scripted process and describes it as one left over.
func orphan(t *testing.T, flags ...string) (*process, Leftover) {
	t.Helper()
	c := begin(t, testLaunch(t, append(flags, "--fake-ignore-close")...), nil)
	send(t, c, "hello")
	wait(t, c, TurnEnded)
	info, err := readProc(c.cmd.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	return c, Leftover{PID: c.cmd.Process.Pid, Started: info.started, Program: scripted, Session: sessionID(t)}
}

func TestEndOrphan(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		flags    []string
		min, max time.Duration
	}{
		{"ends on SIGTERM", nil, 0, Grace},
		{"ignores SIGTERM", []string{"--fake-ignore-term"}, Grace, 2 * Grace},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, l := orphan(t, tc.flags...)
			began := time.Now()
			if err := EndOrphan(context.Background(), l); err != nil {
				t.Fatal(err)
			}
			if took := time.Since(began); took < tc.min || took > tc.max {
				t.Errorf("took %v, want %v to %v", took, tc.min, tc.max)
			}
			wait(t, c, Exited)
			gone(t, c)
			if err := EndOrphan(context.Background(), l); err != nil {
				t.Errorf("for a process that's gone it answers %v", err)
			}
		})
	}
}

func TestEndOrphanHurries(t *testing.T) {
	t.Parallel()
	_, l := orphan(t, "--fake-ignore-term")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	began := time.Now()
	if err := EndOrphan(ctx, l); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took > Grace {
		t.Errorf("took %v", took)
	}
}

// A real process that differs in one thing from the one described is left
// alone.
func TestEndOrphanLeavesOthersAlone(t *testing.T) {
	t.Parallel()
	c, l := orphan(t)
	// Another file of the same name and content.
	b, err := os.ReadFile(filepath.Join(scripted.folder, "claude"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(path, b, 0o700); err != nil {
		t.Fatal(err)
	}
	copied, err := NewProgram(path)
	if err != nil {
		t.Fatal(err)
	}
	other, err := niwarun.NewSessionID("6f1c2a34-0000-4000-8000-000000000220")
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Leftover){
		"another program":    func(l *Leftover) { l.Program = copied },
		"no program":         func(l *Leftover) { l.Program = Program{} },
		"another session":    func(l *Leftover) { l.Session = other },
		"no session":         func(l *Leftover) { l.Session = niwarun.SessionID{} },
		"another start time": func(l *Leftover) { l.Started++ },
		"process 0":          func(l *Leftover) { l.PID = 0 },
		"process 1":          func(l *Leftover) { l.PID = 1 },
		"a group":            func(l *Leftover) { l.PID = -l.PID },
	} {
		changed := l
		change(&changed)
		if err := EndOrphan(context.Background(), changed); !errors.Is(err, ErrNotConfirmed) {
			t.Errorf("%s: answers %v", name, err)
		}
	}
	send(t, c, "still there?")
	if ev := wait(t, c, TurnEnded); ev.Outcome != Finished {
		t.Errorf("the process answered %+v", ev)
	}
}

// Every check is made again before the second signal, and one that can't be
// made counts as failed.
func TestEndOrphanChecksBeforeEachSignal(t *testing.T) {
	t.Parallel()
	const pid = 1 << 30 // above any real process's id
	program := filepath.Join(scripted.folder, "claude")
	ok := procInfo{uid: os.Getuid(), started: 7, program: program, argv: []string{"claude", "--resume", testSession}}
	l := Leftover{PID: pid, Started: 7, Program: scripted, Session: sessionID(t)}
	term, both := []syscall.Signal{syscall.SIGTERM}, []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL}
	for _, tc := range []struct {
		name          string
		change        func(*procInfo)
		err           error // of the read
		first, second []syscall.Signal
		secondOK      bool // it answers nil when that is found only the second time
	}{
		{name: "another user", change: func(i *procInfo) { i.uid++ }, second: term},
		{name: "another program", change: func(i *procInfo) { i.program = "/bin/sh" }, second: term},
		{name: "an unknown program", change: func(i *procInfo) { i.program = "" }, second: term},
		{name: "another session", change: func(i *procInfo) { i.argv = []string{"claude", "--resume", "other"} }, second: term},
		{name: "the session outside a session flag", change: func(i *procInfo) { i.argv = []string{"claude", testSession} }, second: term},
		{name: "unreadable arguments", change: func(i *procInfo) { i.argv = nil }, second: term},
		{name: "unreadable", err: errors.New("no"), second: term},
		// Another start time the second time is another process: ours went.
		{name: "another start time", change: func(i *procInfo) { i.started++ }, second: term, secondOK: true},
	} {
		for _, at := range []int{1, 2} {
			var sent []syscall.Signal
			hurry, cancel := context.WithCancel(context.Background())
			cancel()
			read := func(int) (procInfo, error) {
				info := ok
				if at == 1 || len(sent) > 0 {
					if tc.err != nil {
						return procInfo{}, tc.err
					}
					tc.change(&info)
				}
				return info, nil
			}
			err := endOrphan(hurry, l, read, func(_ int, s syscall.Signal) error { sent = append(sent, s); return nil })
			want, wantOK := tc.first, false
			if at == 2 {
				want, wantOK = tc.second, tc.secondOK
			}
			if !slices.Equal(sent, want) {
				t.Errorf("%s at signal %d: sent %v, want %v", tc.name, at, sent, want)
			}
			if wantOK != (err == nil) || err != nil && !errors.Is(err, ErrNotConfirmed) {
				t.Errorf("%s at signal %d: answers %v", tc.name, at, err)
			}
		}
	}
	// The same process both times gets both signals.
	var sent []syscall.Signal
	hurry, cancel := context.WithCancel(context.Background())
	cancel()
	read := func(int) (procInfo, error) {
		if len(sent) == 2 {
			return procInfo{}, errNoProcess
		}
		return ok, nil
	}
	if err := endOrphan(hurry, l, read, func(_ int, s syscall.Signal) error { sent = append(sent, s); return nil }); err != nil || !slices.Equal(sent, both) {
		t.Errorf("sent %v and answered %v", sent, err)
	}
}

func TestReadProc(t *testing.T) {
	t.Parallel()
	info, err := readProc(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		t.Fatal(err)
	}
	if info.uid != os.Getuid() || info.started <= 0 || info.dead || !samePath(info.program, exe) || !slices.Equal(info.argv, os.Args) {
		t.Errorf("this process reads as %+v", info)
	}
	if _, err := readProc(1 << 30); !errors.Is(err, errNoProcess) {
		t.Errorf("no process reads as %v", err)
	}
}
