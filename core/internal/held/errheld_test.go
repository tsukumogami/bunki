package held

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// A held message niwa says it delivered is delivered, though something niwa
// left running holds its error output open for longer than bunki waits. Were
// it handed back, the person would send it again and the session would get it
// twice. The delivery goes through the real Runner, to a stand-in niwa.
func TestDeliveryWithErrorOutputHeldOpenIsDelivered(t *testing.T) {
	bin := t.TempDir()
	script := `#!/bin/sh
echo call >> "${0%/*}/calls"
printf '%s' '{"schema":"niwa.retask/v1"}'
sleep 5 </dev/null >/dev/null &
exit 0
`
	if err := os.WriteFile(filepath.Join(bin, "niwa"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	// The retask runs from the message's workspace, which has to exist.
	folder := t.TempDir()
	d, _ := openDir(t)
	c := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	s, err := load(d, func() ([]string, error) { return []string{folder}, nil }, c.now)
	if err != nil {
		t.Fatal(err)
	}
	to := task1
	to.Workspace = folder
	if _, err := s.Hold(to, "heron"); err != nil {
		t.Fatal(err)
	}
	dl := &Deliverer{
		Store: s, now: c.now,
		Niwa:  niwarun.Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}},
		Tasks: func(context.Context) ([]tasks.Task, bool) { return nil, true },
		Mark:  func(tasks.Task) string { return pagedata.MarkNotRunning },
	}
	for range 2 { // the second tick would send again what the first left waiting
		dl.tick(context.Background())
		dl.wg.Wait()
		c.add(time.Minute)
	}
	if got := s.All()["d1"]; got.State != pagedata.HeldDelivered {
		t.Fatalf("the message is %q with reason %q, want %q", got.State, got.Reason, pagedata.HeldDelivered)
	}
	calls, err := os.ReadFile(filepath.Join(bin, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	if string(calls) != "call\n" {
		t.Fatalf("niwa was run as %q, want one call", calls)
	}
}
