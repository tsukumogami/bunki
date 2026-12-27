package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/makes"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// stuckPauses prints the recorded make up to web's clone at once, then
// holds api's clone for a minute.
const stuckPauses = "0s 0s 0s 0s 0s 0s 0s 0s 0s 60s"

// quitGrace is the make's grace in quitMidMake, in place of api.MakeGrace,
// and quitLimit the longest the stop may then take: what
// api.MakeShutdownLimit leaves beyond api.MakeGrace, beyond quitGrace.
// TestMakeStopLimits holds the real ones.
const (
	quitGrace = 2 * time.Second
	quitLimit = quitGrace + api.MakeShutdownLimit - api.MakeGrace
)

// TestQuitEndsTheMake: quitting bunki-core, by an interrupt or by the
// termination signal the desktop app sends, while niwa makes a workspace
// and ignores SIGTERM, ends niwa once its grace is up and writes the record
// back as cut off, all within quitLimit; the next start shows the cut-off
// view.
func TestQuitEndsTheMake(t *testing.T) {
	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) { quitMidMake(t, sig) })
	}
}

func quitMidMake(t *testing.T, sig os.Signal) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	niwaFile(t, l, "workspace.make.pauses.txt", stuckPauses)
	niwaFile(t, l, "workspace.make.ignore-term.txt", "")
	data := filepath.Join(t.TempDir(), "data")
	folder := filepath.Join(t.TempDir(), fixture.MakeWorkspaceName)

	// bunki-core as main runs it, in its own process, so the signal reaches
	// main's own handling.
	core := exec.Command(os.Args[0], "--port", "0", "--data-dir", data)
	// A race-detecting build sleeps a second at exit unless told not to;
	// that second isn't bunki-core's.
	core.Env = append(os.Environ(), coreEnv+"=1", "PATH="+l.NiwaDir, "HOME="+l.Home, "CLAUDE_CONFIG_DIR="+l.ClaudeHome, "GORACE=atexit_sleep_ms=0", makeGraceEnv+"="+quitGrace.String())
	var stdout, stderr syncBuffer
	core.Stdout, core.Stderr = &stdout, &stderr
	ownSession(t, core)
	if err := core.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- core.Wait() }()
	t.Cleanup(func() {
		_ = core.Process.Kill()
		<-exited
	})
	link := stdout.waitLines(t, 1)[0]
	if !linkRe.MatchString(link) {
		t.Fatalf("bunki-core printed %q", link)
	}
	base, code, _ := strings.Cut(link, "#")
	s := started{l: l, base: base, origin: strings.TrimSuffix(base, "/"), code: code}
	cred := s.exchange(t)

	body, err := json.Marshal(map[string]any{"name": fixture.MakeWorkspaceName, "folder": folder, "repos": []string{"https://example.test/api.git", "https://example.test/web.git"}})
	if err != nil {
		t.Fatal(err)
	}
	status, res, raw := s.postMake(t, map[string]string{guard.CredentialHeader: cred, "Origin": s.origin}, string(body))
	if status != 200 || res.ID == "" {
		t.Fatalf("make = %d %s", status, raw)
	}
	// Wait until web is cloned and api is cloning.
	deadline := time.Now().Add(20 * time.Second)
	for {
		doc := s.makes(t, cred)
		if doc.Current != nil && repoOf(doc.Current.Repos, "web").State == makes.RepoCloned && repoOf(doc.Current.Repos, "api").State == makes.RepoCloning {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the make didn't reach api's clone; last poll %+v", doc)
		}
		time.Sleep(50 * time.Millisecond)
	}
	calls := makeCalls(t, l)
	if len(calls) != 1 || calls[0].Pid == 0 {
		t.Fatalf("make calls %+v, want one with its process id", calls)
	}
	niwaPid := calls[0].Pid

	began := time.Now()
	if err := core.Process.Signal(sig); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-exited:
		exited <- err
		if err != nil {
			t.Fatalf("bunki-core exited with %v: %s", err, stderr.String())
		}
	case <-time.After(quitLimit):
		select {
		case err := <-exited:
			exited <- err
		case <-time.After(10 * time.Second):
		}
		t.Fatalf("bunki-core didn't exit within %s of %s; took %s: %s", quitLimit, sig, time.Since(began), stderr.String())
	}
	took := time.Since(began)
	if took < quitGrace-200*time.Millisecond {
		t.Errorf("bunki-core exited %s after %s, before the grace a niwa ignoring SIGTERM gets", took, sig)
	}
	if !procEnded(niwaPid) {
		t.Fatalf("niwa (%d) is still running after bunki-core exited", niwaPid)
	}

	// The record was written back as cut off before the data directory
	// closed.
	rec, ok := readMakeRecord(t, data, res.ID)
	if !ok || rec.Running != "" || rec.Last.Reason != makes.ReasonCutOff {
		t.Fatalf("record = %+v, want written back as cut off", rec)
	}
	if repoOf(rec.Repos, "web").State != makes.RepoCloned || repoOf(rec.Repos, "api").State != makes.RepoUnknown {
		t.Fatalf("record repos = %+v, want web cloned and api unknown", rec.Repos)
	}

	// The next start shows the cut-off view.
	next, _ := startIn(t, l, l.NiwaDir, data)
	k := keptOf(t, next.makes(t, next.exchange(t)), res.ID)
	if k.Running != "" || k.Last.Sentence != makes.CutOffSentence || repoOf(k.Repos, "api").State != makes.RepoUnknown {
		t.Fatalf("after a restart the make reads %+v, want cut off", k)
	}
}

// procEnded reports whether pid has ended: no such process, or a zombie
// left for its new parent to reap.
func procEnded(pid int) bool {
	if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
		return true
	}
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	st := string(b)
	i := strings.LastIndexByte(st, ')')
	return i > 0 && i+2 < len(st) && st[i+2] == 'Z'
}
