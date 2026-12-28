package sessions

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/child"
)

// A session's workspace is still known after a restart, by its log's first line
// or, when the log or that line was lost, by its instance's folder: with it
// alone the page's words count.
func TestTheWorkspaceOutlivesARestart(t *testing.T) {
	for _, lost := range []string{"nothing", "the first line", "the log"} {
		w := newWorld(t)
		m := w.open()
		s := w.start()
		if err := m.Stop(t.Context(), s.ID); err != nil {
			t.Fatal(err)
		}
		switch lost {
		case "the first line":
			w.spoil(s.ID, func(lines [][]byte) [][]byte { return append([][]byte{overLong()}, lines[1:]...) })
		case "the log":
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
			t.Errorf("%s lost: a word for another workspace opened the conversation", lost)
		}
		w.says(task, "/work", true)
		eventually(t, "the card", func() bool { return w.requests.Card(task) != nil })
		if got := w.requests.ApplyAnswer(t.Context(), task, w.requests.Card(task).ID, true, ""); got != "" {
			t.Errorf("%s lost: the click gave %q", lost, got)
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

// The holder has a session as soon as niwa has it registered: a window that
// opens it then, before its process starts, counts.
func TestAWordBeforeTheProcessStarts(t *testing.T) {
	w := newWorld(t)
	owned := false
	w.after = func(step string) {
		if step != stepRegistered {
			return
		}
		held, err := w.lib.OwnHolds(t.Context(), w.m.copyID)
		if err != nil || len(held) != 1 {
			t.Errorf("niwa holds %v, %v", held, err)
			return
		}
		owned = w.requests.Owns(string(held[0].DispatchID))
	}
	w.open()
	w.start()
	if !owned {
		t.Error("the holder didn't have the session once it was registered")
	}
}

// The workspace the log names counts before the folder the instance is in.
func TestTheHolderGetsTheLogsWorkspace(t *testing.T) {
	w := newWorld(t)
	m := w.open()
	m.own(&session{history: history{dispatchID: "d", workspace: "/work", instance: "/elsewhere/instance-1"}}, nil)
	w.says("d", "/work", true)
	go w.requests.Answerer("d", nil)(t.Context(), child.Request{ID: "r", Tool: "Bash", Input: []byte(ls)})
	eventually(t, "the card", func() bool { return w.requests.Card("d") != nil })
}
