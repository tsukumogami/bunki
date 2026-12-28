package main

import (
	"bufio"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// TestALostTextDoesntCutTheStop: with the desktop app gone, nobody reads
// bunki-core's standard error. At a stop with two messages on their way to niwa's
// sessions, the line saying that the first couldn't be saved doesn't end
// bunki-core, and the second is saved for the next start.
func TestALostTextDoesntCutTheStop(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	listSessions(t, l, []fixture.Listed{
		{SessionID: fixture.SessionID, Name: "heron-task", InstancePath: l.Instance, Exists: "yes"},
		{SessionID: egretSession, Name: "egret-task", InstancePath: l.Instance, Exists: "yes"},
	})
	// niwa answers heron, that the session is busy, only once the test says
	// so, and never answers egret, whose run lasts until bunki-core kills it
	// api.RunGrace into the stop.
	niwa := t.TempDir()
	at := func(name string) string { return filepath.Join(niwa, name) }
	script := `#!/bin/sh
if [ "$1" != "retask" ]; then exec '` + filepath.Join(l.NiwaDir, "niwa") + `' "$@"; fi
for text; do :; done
echo $$ > "` + niwa + `/$text.asked"
if [ "$text" = "heron" ]; then
  i=0; while [ ! -e "` + niwa + `/answer" ] && [ $i -lt 1200 ]; do /bin/sleep 0.02; i=$((i+1)); done
  echo '` + fixture.RetaskBusy + `'
  echo done > "` + niwa + `/heron.answered"
  exit 1
fi
exec /bin/sleep 60
`
	if err := os.WriteFile(at("niwa"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	// As in TestQuitWithItsOutputGone, but standard error's own pipe breaks.
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	c := coreProc{exited: make(chan error, 1), stderr: &syncBuffer{}, data: filepath.Join(t.TempDir(), "data")}
	c.cmd = exec.Command(os.Args[0], "--port", "0", "--data-dir", c.data)
	c.cmd.Env = append(os.Environ(), coreEnv+"=1", "PATH="+niwa, "HOME="+l.Home, "CLAUDE_CONFIG_DIR="+l.ClaudeHome, "GORACE=atexit_sleep_ms=0")
	c.cmd.Stdout, c.cmd.Stderr = w, errW
	ownSession(t, c.cmd)
	if err := c.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { c.exited <- c.cmd.Wait() }()
	t.Cleanup(func() {
		_ = c.cmd.Process.Kill()
		<-c.exited
	})
	_ = w.Close()
	_ = errW.Close()
	link, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	c.started = linked(l, link)
	cred := c.exchange(t)
	list := c.list(t, cred)
	heron, egret := byName(t, list, "heron-task").ID, byName(t, list, "egret-task").ID
	// A folder where heron's file goes keeps its text from being saved.
	if err := os.MkdirAll(filepath.Join(heldFile(c.data, heron), "x"), 0o700); err != nil {
		t.Fatal(err)
	}

	var sends sync.WaitGroup
	defer sends.Wait()
	for text, id := range map[string]string{"heron": heron, "egret": egret} {
		req, err := http.NewRequest("POST", c.base+"api/tasks/"+id+"/messages", strings.NewReader(`{"text":"`+text+`","mode":"now"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", c.origin)
		req.Header.Set(guard.CredentialHeader, cred)
		sends.Add(1)
		// What the page would hear isn't this test's subject.
		go func() {
			defer sends.Done()
			if resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req); err == nil {
				_ = resp.Body.Close()
			}
		}()
	}
	wait := func(what string, met func() bool) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); !met(); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("waited 20s for %s", what)
			}
		}
	}
	wait("niwa to have both messages", func() bool { return exists(at("heron.asked")) && exists(at("egret.asked")) })

	if err := errR.Close(); err != nil {
		t.Fatal(err)
	}
	c.stop(t)
	// The port closes only once the stop has begun, so heron's answer, and the
	// line about its text, come inside the stop.
	wait("bunki-core to stop listening", func() bool {
		conn, err := net.Dial("tcp", strings.TrimPrefix(c.origin, "http://"))
		if err == nil {
			_ = conn.Close()
		}
		return err != nil
	})
	if err := os.WriteFile(at("answer"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c.waitExit(t, 2*api.ShutdownLimit)

	if !exists(at("heron.answered")) {
		t.Error("niwa never answered heron, so nothing was written about its text")
	}
	if _, err := os.Stat(filepath.Join(heldFile(c.data, heron), "x")); err != nil {
		t.Errorf("heron's text could be saved after all: %v", err)
	}
	if !exists(heldFile(c.data, egret)) {
		t.Fatal("egret's text wasn't saved")
	}
	if m := readHeld(t, c.data, egret); m["text"] != "egret" || m["state"] != "returned" {
		t.Errorf("egret's saved message is %v, want its text handed back", m)
	}
}
