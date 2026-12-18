package marks

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// askRecord is a record whose last assistant line asks a question tagged
// with need.
func askRecord(session, need string) string {
	return `{"type":"user","sessionId":"` + session + `","message":{"content":"go"}}` + "\n" +
		`{"type":"assistant","sessionId":"` + session + `","message":{"content":[{"type":"tool_use","name":"AskUserQuestion","input":{"questions":[{"question":"Ship it? [need ` + need + `]","header":"Ship","options":[]}]}}]}}` + "\n"
}

func TestDialogNeedsOnlyForAQuestionWait(t *testing.T) {
	h := newHarness(t)
	instance := filepath.Join(t.TempDir(), "inst")
	src := transcript.Source{Home: h.home}

	sessions := map[string]string{
		"question":   `{"sessionId":"question","status":"waiting","waitingFor":"input needed"}`,
		"permission": `{"sessionId":"permission","status":"waiting","waitingFor":"permission prompt"}`,
		"dialog":     `{"sessionId":"dialog","status":"waiting","waitingFor":"worktree exit dialog"}`,
		"held":       `{"sessionId":"held","status":"waiting","waitingFor":"input needed"}`,
		"busy":       `{"sessionId":"busy","status":"busy","waitingFor":"input needed"}`,
		"idle":       `{"sessionId":"idle","status":"idle","waitingFor":"input needed"}`,
		"untagged":   `{"sessionId":"untagged","status":"waiting","waitingFor":"input needed"}`,
	}
	pid := 900
	var ts []tasks.Task
	for _, s := range []string{"question", "permission", "dialog", "held", "busy", "idle", "untagged", "stopped"} {
		if rec, ok := sessions[s]; ok {
			pid++
			h.write(t, fmt.Sprintf("%d.json", pid), rec)
		}
		path := transcript.RecordPath(h.home, instance, s)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		need := s + "/000000000001"
		body := askRecord(s, need)
		if s == "untagged" {
			body = askRecord(s, "not a tag")
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		task := listed("t-"+s, s)
		task.Session.InstancePath = instance
		ts = append(ts, task)
	}
	h.lines["idle"] = turnEnd

	m := h.marker()
	m.SetHeld(held("t-held"))
	var reads []string
	m.dialogTags = func(t tasks.Task) ([]string, error) {
		reads = append(reads, t.Session.SessionID)
		return src.DialogTags(t)
	}

	// Read and Marks, which the held loop, a send and a conversation's
	// notice use, read no record for tags.
	for _, r := range m.Read(ts) {
		if r.DialogNeeds != nil {
			t.Fatalf("Read gave dialog needs %q", r.DialogNeeds)
		}
	}
	m.Marks(ts)
	if len(reads) != 0 {
		t.Fatalf("Read and Marks read records %q for tags, want none", reads)
	}

	got := m.ReadWithTags(ts)
	if !slices.Equal(reads, []string{"question", "untagged"}) {
		t.Fatalf("records read for tags: %q, want only the two question waits", reads)
	}
	for i, task := range ts {
		s := task.Session.SessionID
		want := []string(nil)
		if s == "question" {
			want = []string{"question/000000000001"}
		}
		if !slices.Equal(got[i].DialogNeeds, want) {
			t.Errorf("%s (%s %+v): dialog needs %q, want %q", s, got[i].Mark, got[i].Wait, got[i].DialogNeeds, want)
		}
	}
	wantRead(t, "question", got[0], pagedata.MarkWaiting, pagedata.WaitQuestion, false)
	wantRead(t, "held", got[3], pagedata.MarkWaiting, pagedata.WaitPermission, true)
	wantRead(t, "stopped", got[7], pagedata.MarkNotRunning, "", false)

	t.Run("a tag read that fails", func(t *testing.T) {
		m := h.marker()
		m.dialogTags = func(tasks.Task) ([]string, error) { return []string{"x/000000000001"}, os.ErrPermission }
		if got := m.ReadWithTags(ts[:1]); got[0].DialogNeeds != nil {
			t.Fatalf("a failed read gave %q, want none", got[0].DialogNeeds)
		}
	})
}
