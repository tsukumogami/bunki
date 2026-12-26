package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// listingExitRuns is how many times TestEndToEndExitWithStdinEndsTheListingNiwa
// stops bunki-core. One stop often misses the race it checks: before the
// shutdown waited for the listing read, 10 of 40 stops left niwa running
// with bunki-core on one scheduler thread on a Mac, and a loaded runner
// differs. The 40 stops take about 16 seconds.
const listingExitRuns = 40

// TestEndToEndExitWithStdinEndsTheListingNiwa is bunki#59: the desktop app
// killed outright, so bunki-core's stdin closes while a task-list read's
// niwa hangs and no page request is open (the page went with the app). The
// read runs apart from any request, so nothing kept the shutdown open long
// enough for the cancelled read's kill to be sent, and bunki-core could exit
// with niwa still running. It runs the built binary with GOMAXPROCS=1, as on
// a loaded runner, and requires, every time, that niwa is gone by the time
// bunki-core has exited: not ending a moment later, gone.
func TestEndToEndExitWithStdinEndsTheListingNiwa(t *testing.T) {
	bin := os.Getenv("BUNKI_CORE_BIN")
	if bin == "" {
		t.Skip("set BUNKI_CORE_BIN to a built bunki-core to run the end-to-end test")
	}
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	hang := filepath.Join(l.NiwaDir, "sessions.sleep.txt")
	listings := func() []fixture.Call {
		data, err := os.ReadFile(l.CallsLog())
		if err != nil {
			return nil
		}
		var calls []fixture.Call
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var c fixture.Call
			if json.Unmarshal([]byte(line), &c) == nil && c.Pid > 0 && len(c.Args) > 0 && c.Args[0] == "sessions" {
				calls = append(calls, c)
			}
		}
		return calls
	}

	var left []int
	for run := 0; run < listingExitRuns; run++ {
		// bunki-core lists sessions as it starts, and the first list request
		// below must be answered; neither may hang.
		if err := os.Remove(hang); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		cmd := exec.Command(bin, "--port", "0", "--data-dir", filepath.Join(l.Root, "data"), "--exit-with-stdin")
		cmd.Env = []string{"HOME=" + l.Home, "CLAUDE_CONFIG_DIR=" + l.ClaudeHome, "PATH=" + l.NiwaDir, "GOMAXPROCS=1"}
		ownSession(t, cmd)
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		exited := make(chan error, 1)
		go func() { exited <- cmd.Wait() }()
		link := readLines(t, stdout, 1)[0]
		base, code, _ := strings.Cut(link, "#")
		status, body := do(t, "POST", base+"api/session", `{"code":"`+code+`"}`, map[string]string{"Origin": strings.TrimSuffix(base, "/")})
		var session struct{ Credential string }
		if err := json.Unmarshal(body, &session); status != 200 || err != nil || session.Credential == "" {
			t.Fatalf("exchange = %d %s", status, body)
		}

		// bunki-core lists the sessions by itself as it starts. This request
		// joins that listing or comes after it, so none is under way once it's
		// answered.
		if status, body := do(t, "GET", base+"api/tasks?recent=1", "", map[string]string{guard.CredentialHeader: session.Credential}); status != 200 {
			t.Fatalf("the first list = %d %s", status, body)
		}

		// A task-list read whose niwa hangs, then the request that started
		// it given up, so no request holds the shutdown open.
		before := len(listings())
		if err := os.WriteFile(hang, []byte("60\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		asked := make(chan struct{})
		go func() {
			defer close(asked)
			req, err := http.NewRequest("GET", base+"api/tasks", nil)
			if err != nil {
				return
			}
			req.Header.Set(guard.CredentialHeader, session.Credential)
			if resp, err := (&http.Client{Timeout: 300 * time.Millisecond}).Do(req); err == nil {
				_ = resp.Body.Close()
			}
		}()
		niwaPid := 0
		for deadline := time.Now().Add(10 * time.Second); niwaPid == 0 && time.Now().Before(deadline); {
			if calls := listings(); len(calls) > before {
				niwaPid = calls[len(calls)-1].Pid
			}
			time.Sleep(10 * time.Millisecond)
		}
		if niwaPid == 0 {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			t.Fatalf("run %d: the hanging listing niwa never started", run+1)
		}
		<-asked
		time.Sleep(50 * time.Millisecond)

		if err := stdin.Close(); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-exited:
			if err != nil {
				t.Fatalf("run %d: bunki-core exited with %v after stdin closed", run+1, err)
			}
		case <-time.After(api.ShutdownLimit + time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			t.Fatalf("run %d: bunki-core still running %v after stdin closed", run+1, api.ShutdownLimit+time.Second)
		}
		if err := syscall.Kill(niwaPid, 0); !errors.Is(err, syscall.ESRCH) {
			left = append(left, niwaPid)
			_ = syscall.Kill(-niwaPid, syscall.SIGKILL)
		}
	}
	if len(left) > 0 {
		t.Fatalf("the listing niwa is still running as bunki-core exits after its stdin closed, in %d of %d runs (pids %v)", len(left), listingExitRuns, left)
	}
}
