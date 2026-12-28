package records

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// workspace makes a root holding the given session records, keyed by file
// name.
func workspace(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, ".niwa", "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func named(paths ...string) tasks.Roots {
	rs := tasks.Roots{Named: true}
	for _, p := range paths {
		rs.Usable = append(rs.Usable, tasks.Root{Path: p, Resolved: p})
	}
	return rs
}

func TestNoRootsNamesTheOption(t *testing.T) {
	r := Source{}.Sessions(context.Background(), tasks.Roots{})
	if r.Mode != tasks.ModeRecords || len(r.Sessions) != 0 || len(r.Problems) != 1 {
		t.Fatalf("got %+v", r)
	}
	if !strings.Contains(r.Problems[0].Error, "--workspace-root") {
		t.Fatalf("problem %+v doesn't name --workspace-root", r.Problems[0])
	}
}

// TestUnreadIsOnlyAReadCutShort shows the records read is marked unread when
// it stopped before every root was read, and not when no root was named or
// when every root was read, whatever that found.
func TestUnreadIsOnlyAReadCutShort(t *testing.T) {
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	r := Source{}.Sessions(ended, named(workspace(t, nil)))
	if !r.Unread || len(r.Problems) != 1 {
		t.Fatalf("a read cut short gave %+v, want Unread and one problem", r)
	}
	if r := (Source{}).Sessions(context.Background(), tasks.Roots{}); r.Unread {
		t.Fatalf("no roots named gave Unread: %+v", r)
	}
	missing := filepath.Join(t.TempDir(), "gone")
	if r := (Source{}).Sessions(context.Background(), named(workspace(t, nil), missing)); r.Unread {
		t.Fatalf("a read of every root gave Unread: %+v", r)
	}
}

// A workspace named through a link is read, and its sessions named, by the
// folder.
func TestReadsTheFolderALinkLedTo(t *testing.T) {
	root := workspace(t, map[string]string{
		"11111111-1111-4111-8111-111111111111.json": `{"session_id":"11111111-1111-4111-8111-111111111111",
			"instance_name":"alpha-1","instance_path":"/ws/alpha-1"}`,
	})
	r := Source{}.Sessions(context.Background(), tasks.Roots{Named: true, Usable: []tasks.Root{{Path: "/link", Resolved: root}}})
	if len(r.Sessions) != 1 || r.Sessions[0].WorkspaceRoot != root {
		t.Errorf("got %+v, want the one session, in %s", r, root)
	}
}

func TestReadsAndMapsRecords(t *testing.T) {
	root := workspace(t, map[string]string{
		"11111111-1111-4111-8111-111111111111.json": `{"session_id":"11111111-1111-4111-8111-111111111111",
			"instance_name":"alpha-1","instance_path":"/ws/alpha-1","transcript_path":"/t",
			"created":"2026-11-30T12:00:00.123456789+02:00","ephemeral":true,
			"session_name":"fix-report-export","dispatch_id":"dispatch-report","agent":"claude"}`,
		"22222222-2222-4222-8222-222222222222.json": `{"session_id":"22222222-2222-4222-8222-222222222222",
			"instance_path":"/ws/alpha-2","created":"0001-01-01T00:00:00Z"}`,
		"broken.json": `{"session_id":`,
		"notes.txt":   `{"session_id":"33333333-3333-4333-8333-333333333333","instance_path":"/ws/x"}`,
	})
	r := Source{}.Sessions(context.Background(), named(root))
	if len(r.Problems) != 0 {
		t.Fatalf("problems = %+v", r.Problems)
	}
	if len(r.Sessions) != 2 {
		t.Fatalf("got %d sessions, want the two parseable .json records: %+v", len(r.Sessions), r.Sessions)
	}
	a, b := r.Sessions[0], r.Sessions[1]
	if a.SessionID != "11111111-1111-4111-8111-111111111111" || a.DispatchID != "dispatch-report" ||
		a.SessionName != "fix-report-export" || a.InstanceName != "alpha-1" || a.InstancePath != "/ws/alpha-1" ||
		a.WorkspaceRoot != root || a.Agent != "claude" {
		t.Fatalf("first session = %+v", a)
	}
	if a.Created == nil || a.Created.Format("2006-01-02T15:04:05.999999999Z07:00") != "2026-11-30T10:00:00Z" {
		t.Fatalf("created = %v, want 2026-11-30T10:00:00Z (UTC, to the second)", a.Created)
	}
	if b.Agent != "claude" {
		t.Fatalf("an absent agent reads as claude, got %q", b.Agent)
	}
	if b.Created != nil {
		t.Fatalf("a zero creation time is untimed, got %v", b.Created)
	}
}

func TestMissingSessionsDirectoryIsNoSessions(t *testing.T) {
	root := t.TempDir()
	r := Source{}.Sessions(context.Background(), named(root))
	if len(r.Sessions) != 0 || len(r.Problems) != 0 {
		t.Fatalf("got %+v, want nothing", r)
	}
}

func TestUnreadableRootIsAProblemAndOthersStillCount(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a directory whatever its mode")
	}
	good := workspace(t, map[string]string{
		"s1.json": `{"session_id":"s1","instance_path":"/ws/i"}`,
	})
	bad := workspace(t, nil)
	sessions := filepath.Join(bad, ".niwa", "sessions")
	if err := os.Chmod(sessions, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sessions, 0o700) })

	r := Source{}.Sessions(context.Background(), named(good, bad))
	if len(r.Sessions) != 1 || r.Sessions[0].SessionID != "s1" {
		t.Fatalf("sessions = %+v, want the readable root's", r.Sessions)
	}
	if len(r.Problems) != 1 || r.Problems[0].Subject != bad || !r.Problems[0].Workspace ||
		!strings.Contains(r.Problems[0].Error, "unreadable") {
		t.Fatalf("problems = %+v, want one naming %s", r.Problems, bad)
	}
}

func TestOversizedRecordIsSkipped(t *testing.T) {
	big := `{"session_id":"s1","instance_path":"/ws/i","session_name":"` + strings.Repeat("x", MaxRecord) + `"}`
	root := workspace(t, map[string]string{"s1.json": big})
	r := Source{}.Sessions(context.Background(), named(root))
	if len(r.Sessions) != 0 || len(r.Problems) != 0 {
		t.Fatalf("got %+v, want the oversized record skipped", r)
	}
}
