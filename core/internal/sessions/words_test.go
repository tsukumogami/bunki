package sessions

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A session's workspace is still known after a restart, by its log's first line
// or, when the log was lost, by its instance's folder: with it alone the page's
// words count.
func TestTheWorkspaceOutlivesARestart(t *testing.T) {
	for _, lost := range []bool{false, true} {
		w := newWorld(t)
		m := w.open()
		s := w.start()
		if err := m.Stop(t.Context(), s.ID); err != nil {
			t.Fatal(err)
		}
		if lost {
			if err := os.Remove(filepath.Join(w.path, logPath(s.ID))); err != nil {
				t.Fatal(err)
			}
		}
		m = w.restart()
		if err := m.Resume(t.Context(), s.ID); err != nil {
			t.Fatal(err)
		}
		task := string(s.DispatchID)
		w.says(task, "/elsewhere", true)
		a := w.procs.latest().ask(ls, nil)
		time.Sleep(20 * time.Millisecond)
		if w.requests.Card(task) != nil {
			t.Errorf("log lost %t: a word for another workspace opened the conversation", lost)
		}
		w.says(task, "/work", true)
		eventually(t, "the card", func() bool { return w.requests.Card(task) != nil })
		if got := w.requests.ApplyAnswer(task, w.requests.Card(task).ID, true, ""); got != "" {
			t.Errorf("log lost %t: the click gave %q", lost, got)
		}
		a.get(t)
	}
}

// The log names the workspace itself: an instance may one day be made
// elsewhere than in its workspace's folder.
func TestTheLogNamesTheWorkspace(t *testing.T) {
	line := `{"event":"prepared","session_id":"s","workspace":"/work","instance":"/elsewhere/instance-1"}` + "\n"
	h, _ := replay([]byte(line))
	if h.workspace != "/work" || h.instance != "/elsewhere/instance-1" {
		t.Errorf("read back %q and %q", h.workspace, h.instance)
	}
	w := newWorld(t)
	w.open()
	s := w.start()
	w.kill()
	if got := w.readLog(s.ID).history.workspace; got != "/work" {
		t.Errorf("the log of a start names %q", got)
	}
}
