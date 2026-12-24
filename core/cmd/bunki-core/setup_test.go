package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// setupCore is a bunki-core run in this process against the fixture with
// standard input a pipe the test holds. Unlike start, making one doesn't
// wait for the link, since with --setup-on-stdin the link waits for a line.
type setupCore struct {
	started
	w      *io.PipeWriter
	stdout *syncBuffer
	stderr *syncBuffer
	done   <-chan int
	began  time.Time
}

// startSetupCore runs bunki-core with path as PATH, a new data directory
// and args after the port and the data directory. It's stopped when the
// test ends.
func startSetupCore(t *testing.T, l fixture.Layout, path string, args ...string) *setupCore {
	t.Helper()
	t.Setenv("PATH", path)
	t.Setenv("HOME", l.Home)
	t.Setenv("CLAUDE_CONFIG_DIR", l.ClaudeHome)
	ctx, cancel := context.WithCancel(context.Background())
	r, w := io.Pipe()
	c := &setupCore{started: started{l: l}, w: w, stdout: &syncBuffer{}, stderr: &syncBuffer{}, began: time.Now()}
	done := make(chan int, 1)
	c.done = done
	args = append([]string{"--port", "0", "--data-dir", filepath.Join(t.TempDir(), "data")}, args...)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		done <- run(ctx, args, r, c.stdout, c.stderr)
	}()
	t.Cleanup(func() {
		cancel()
		<-finished
		// A write still waiting on the pipe is let go.
		_ = r.Close()
	})
	return c
}

// connect waits for the link and reads the address and the start code from
// it.
func (c *setupCore) connect(t *testing.T) {
	t.Helper()
	link := c.stdout.waitLines(t, 1)[0]
	if !linkRe.MatchString(link) {
		t.Fatalf("bunki-core printed %q, want http://127.0.0.1:<port>/#<code>", link)
	}
	base, code, _ := strings.Cut(link, "#")
	c.base, c.origin, c.code = base, strings.TrimSuffix(base, "/"), code
}

// write writes data to the core's standard input, and fails the test when
// the core doesn't read it.
func (c *setupCore) write(t *testing.T, data []byte) {
	t.Helper()
	wrote := make(chan error, 1)
	go func() {
		_, err := c.w.Write(data)
		wrote <- err
	}()
	select {
	case err := <-wrote:
		if err != nil {
			t.Fatalf("writing to standard input: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("bunki-core didn't read its standard input within 10 seconds")
	}
}

// line writes one line and returns once the core is done with it. A write
// to the pipe returns only when the core has read all of it, and the core
// reads again only when it has dealt with every whole line it holds, so an
// empty line written after it, which the core drops, returns once line has
// been applied or dropped.
func (c *setupCore) line(t *testing.T, line []byte) {
	t.Helper()
	c.write(t, append(append([]byte{}, line...), '\n'))
	c.write(t, []byte("\n"))
}

// workspacesBody reads the workspaces document and returns it with the body
// as it was sent.
func (c *setupCore) workspacesBody(t *testing.T, cred string) (api.Workspaces, string) {
	t.Helper()
	status, body := do(t, "GET", c.base+"api/workspaces", "", map[string]string{guard.CredentialHeader: cred})
	var doc api.Workspaces
	if err := json.Unmarshal(body, &doc); status != 200 || err != nil || doc.Schema != "bunki.workspaces/v1" {
		t.Fatalf("workspaces = %d %s", status, body)
	}
	return doc, string(body)
}

// setupDoc is a setup line holding items.
func setupDoc(t *testing.T, items ...api.SetupItem) []byte {
	t.Helper()
	if items == nil {
		items = []api.SetupItem{}
	}
	b, err := json.Marshal(map[string]any{"schema": "bunki-setup/1", "items": items})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// paddedLine is line with spaces before its closing brace, n bytes long.
func paddedLine(line []byte, n int) []byte {
	out := append([]byte{}, line[:len(line)-1]...)
	out = append(out, bytes.Repeat([]byte{' '}, n-1-len(out))...)
	return append(out, '}')
}

var signInFailing = api.SetupItem{
	ID:       "claude-sign-in",
	State:    "failing",
	Sentence: "Claude Code isn't signed in. Run claude auth login in a terminal, then press Check again.",
	Fix:      []string{"claude auth login"},
}

func TestSetupOnStdinNeedsExitWithStdin(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	var stdout, stderr bytes.Buffer
	line := append(setupDoc(t, signInFailing), '\n')
	code := run(context.Background(), []string{"--port", "0", "--data-dir", data, "--setup-on-stdin"}, bytes.NewReader(line), &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("printed %q, want no link", stdout.String())
	}
	msg := stderr.String()
	if strings.Count(msg, "\n") != 1 || !strings.HasSuffix(msg, "\n") || !strings.Contains(msg, "--setup-on-stdin") || !strings.Contains(msg, "--exit-with-stdin") {
		t.Fatalf("stderr %q, want one line naming both flags", msg)
	}
	if _, err := os.Lstat(data); !os.IsNotExist(err) {
		t.Fatal("a refused start created the data directory")
	}
}

// With the flag and no line, the core holds its link for the five seconds
// and then starts with no setup state. This runs the wait at its real
// length, so it takes five seconds.
func TestSetupWaitsFiveSecondsThenStartsWithout(t *testing.T) {
	if setupWait != 5*time.Second {
		t.Fatalf("setupWait is %v, want 5s", setupWait)
	}
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := startSetupCore(t, l, l.NiwaDir, "--exit-with-stdin", "--setup-on-stdin")

	// Four seconds in there's still no link, though the fake niwa answered
	// long since.
	time.Sleep(time.Until(c.began.Add(4 * time.Second)))
	if out := c.stdout.String(); out != "" {
		t.Fatalf("printed %q before the wait was over", out)
	}
	c.connect(t)
	if waited := time.Since(c.began); waited < 5*time.Second || waited > 9*time.Second {
		t.Fatalf("the link came after %v, want just over 5s", waited)
	}
	var notes []string
	for _, ln := range strings.Split(strings.TrimSuffix(c.stderr.String(), "\n"), "\n") {
		if strings.Contains(ln, "setup") {
			notes = append(notes, ln)
		}
	}
	if len(notes) != 1 || notes[0] != "bunki-core: no setup line arrived on standard input within 5s, so it starts with no setup state" {
		t.Fatalf("stderr says %q about setup, want the one line saying it started with no setup state", notes)
	}

	cred := c.exchange(t)
	doc, body := c.workspacesBody(t, cred)
	if doc.State != api.StateReady || len(doc.Setup) != 0 || !strings.Contains(body, `"setup":[]`) {
		t.Fatalf("workspaces = %s, want ready with an empty setup list", body)
	}
	if res := c.start(t, cred, startBody(t, l.Workspace, "plain", "fix it", "")); res.Result != "started" {
		t.Fatalf("start = %+v, want started: nothing refuses it for setup", res)
	}

	// A line that comes late still applies.
	c.line(t, setupDoc(t, signInFailing))
	if doc, _ := c.workspacesBody(t, cred); !reflect.DeepEqual(doc.Setup, []api.SetupItem{signInFailing}) {
		t.Fatalf("setup = %+v after a late line, want the item", doc.Setup)
	}
	if res := c.start(t, cred, startBody(t, l.Workspace, "plain", "fix it", "")); res.Reason != "setup-incomplete" {
		t.Fatalf("start after a late line = %+v, want setup-incomplete", res)
	}
}

// The line the desktop app writes as it starts the core is applied before
// the link is printed, so the first read of the workspace list carries it,
// and the core doesn't wait out its five seconds.
func TestSetupFirstLineComesBeforeTheLink(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := startSetupCore(t, l, l.NiwaDir, "--exit-with-stdin", "--setup-on-stdin")
	c.write(t, append(setupDoc(t, signInFailing), '\n'))
	c.connect(t)
	if waited := time.Since(c.began); waited > 4*time.Second {
		t.Fatalf("the link came after %v with the line written at once", waited)
	}
	cred := c.exchange(t)
	doc, _ := c.workspacesBody(t, cred)
	if doc.State != api.StateReady || !reflect.DeepEqual(doc.Setup, []api.SetupItem{signInFailing}) {
		t.Fatalf("the first workspaces read = %+v, want ready with the item", doc)
	}
	if strings.Contains(c.stderr.String(), "setup") {
		t.Fatalf("stderr %q, want nothing about setup", c.stderr.String())
	}
}

// Until the first line comes, no link is printed; the link follows the line.
func TestSetupLinkIsHeldForTheFirstLine(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := startSetupCore(t, l, l.NiwaDir, "--exit-with-stdin", "--setup-on-stdin")
	// Lines that aren't setup lines don't end the wait.
	c.line(t, []byte(`not json`))
	c.line(t, []byte(`{"schema":"bunki-setup/2","items":[]}`))
	time.Sleep(time.Until(c.began.Add(1500 * time.Millisecond)))
	if out := c.stdout.String(); out != "" {
		t.Fatalf("printed %q before any setup line", out)
	}
	unknown := api.SetupItem{ID: "claude", State: "unknown", Sentence: "bunki couldn't tell whether Claude Code is installed.", Fix: []string{}}
	c.line(t, setupDoc(t, unknown))
	c.connect(t)
	if waited := time.Since(c.began); waited > 4*time.Second {
		t.Fatalf("the link came %v in, want it right after the line", waited)
	}
	if strings.Contains(c.stderr.String(), "setup") {
		t.Fatalf("stderr %q, want nothing about setup", c.stderr.String())
	}
	// An unknown item is shown and refuses nothing.
	cred := c.exchange(t)
	doc, body := c.workspacesBody(t, cred)
	if !reflect.DeepEqual(doc.Setup, []api.SetupItem{unknown}) || !strings.Contains(body, `"fix":[]`) {
		t.Fatalf("workspaces = %s, want the unknown item with an empty fix list", body)
	}
	if res := c.start(t, cred, startBody(t, l.Workspace, "plain", "fix it", "")); res.Result != "started" {
		t.Fatalf("start with only an unknown item = %+v, want started", res)
	}
}

// Standard input closing during the wait stops the core as it does later,
// and no link is printed.
func TestSetupStdinClosedDuringTheWaitStopsTheCore(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := startSetupCore(t, l, l.NiwaDir, "--exit-with-stdin", "--setup-on-stdin")
	_ = c.w.Close()
	select {
	case code := <-c.done:
		if code != 0 {
			t.Fatalf("exit %d, stderr %q", code, c.stderr.String())
		}
	case <-time.After(4 * time.Second):
		t.Fatal("still running 4 seconds after standard input closed during the wait")
	}
	if out := c.stdout.String(); out != "" {
		t.Fatalf("printed %q, want no link", out)
	}
}

// After a valid line with a failing item, every line outside the limits is
// dropped whole: the workspace list and the refusal stay as they were. A
// valid line then replaces the state, a line with no items lifts the
// refusal, and closing standard input still stops the core.
func TestSetupLinesOverThePipe(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := startSetupCore(t, l, l.NiwaDir, "--exit-with-stdin", "--setup-on-stdin")
	sentence := `Claude Code isn't signed in. Run <b>"claude auth login"</b> & press 'Check again'.`
	first := api.SetupItem{ID: "claude-sign-in", State: "failing", Sentence: sentence, Fix: []string{"claude auth login"}}
	c.line(t, setupDoc(t, first))
	c.connect(t)
	cred := c.exchange(t)
	body := startBody(t, l.Workspace, "plain", "fix it", "")

	// check reads the workspace list and asks for a start, and wants the
	// items and, when sentence isn't empty, the setup refusal with it.
	check := func(t *testing.T, want []api.SetupItem, sentence string) {
		t.Helper()
		doc, raw := c.workspacesBody(t, cred)
		if doc.State != api.StateReady || !reflect.DeepEqual(doc.Setup, want) {
			t.Fatalf("workspaces = %s, want ready with setup %+v", raw, want)
		}
		res := c.start(t, cred, body)
		if res.Result != "refused" || res.Reason != "setup-incomplete" || res.Sentence != sentence || res.ID != "" {
			t.Fatalf("start = %+v, want refused, setup-incomplete, %q", res, sentence)
		}
		if n := len(dispatchCalls(t, l)); n != 0 {
			t.Fatalf("niwa ran %d dispatches for a setup refusal", n)
		}
	}
	check(t, []api.SetupItem{first}, sentence)

	item := func(id, state, sentence string, fix ...string) api.SetupItem {
		if fix == nil {
			fix = []string{}
		}
		return api.SetupItem{ID: id, State: state, Sentence: sentence, Fix: fix}
	}
	seven := make([]api.SetupItem, 7)
	for i := range seven {
		seven[i] = item("niwa", "unknown", "s")
	}
	for _, drop := range []struct {
		what string
		line []byte
	}{
		{"not JSON", []byte(`{"schema":"bunki-setup/1","items":[`)},
		{"another schema", []byte(`{"schema":"bunki-setup/2","items":[]}`)},
		{"a line over 64 KiB", paddedLine(setupDoc(t), 64<<10+1)},
		{"a line of a megabyte", paddedLine(setupDoc(t), 1<<20)},
		{"seven items", setupDoc(t, seven...)},
		{"an id twice", setupDoc(t, item("koto", "unknown", "s"), item("koto", "unknown", "s"))},
		{"an id outside the set", setupDoc(t, item("gh", "unknown", "s"))},
		{"a state other than failing or unknown", setupDoc(t, item("koto", "ok", "s"))},
		{"a 501-character sentence", setupDoc(t, item("koto", "unknown", strings.Repeat("é", 501)))},
		{"five fix lines", setupDoc(t, item("koto", "unknown", "s", "a", "b", "c", "d", "e"))},
		{"a 301-character fix line", setupDoc(t, item("koto", "unknown", "s", strings.Repeat("é", 301)))},
		{"an empty sentence", setupDoc(t, item("koto", "unknown", ""))},
		{"no items list", []byte(`{"schema":"bunki-setup/1"}`)},
	} {
		t.Run(drop.what, func(t *testing.T) {
			c.line(t, drop.line)
			check(t, []api.SetupItem{first}, sentence)
		})
	}

	// A valid line at every limit replaces the state: a line of exactly
	// 64 KiB, six items, a 500-character sentence, four fix lines of 300
	// characters.
	six := []api.SetupItem{
		item("koto", "unknown", "bunki couldn't tell whether koto is there."),
		item("niwa", "failing", strings.Repeat("é", 500), strings.Repeat("a", 300), strings.Repeat("é", 300), "c", "d"),
		item("shirabe", "failing", "s"),
		item("claude", "unknown", "s"),
		item("plugin", "unknown", "s"),
		item("claude-sign-in", "failing", "s"),
	}
	c.line(t, paddedLine(setupDoc(t, six...), 64<<10))
	check(t, six, strings.Repeat("é", 500))

	// A line with no items lifts the refusal.
	c.line(t, setupDoc(t))
	doc, raw := c.workspacesBody(t, cred)
	if len(doc.Setup) != 0 || !strings.Contains(raw, `"setup":[]`) {
		t.Fatalf("workspaces = %s after a line with no items, want \"setup\":[]", raw)
	}
	if res := c.start(t, cred, body); res.Result != "started" || res.ID != fixture.StartedID {
		t.Fatalf("start = %+v with nothing failing, want started", res)
	}
	if n := len(dispatchCalls(t, l)); n != 1 {
		t.Fatalf("niwa ran %d dispatches, want the one start", n)
	}

	// Closing standard input still stops the core.
	_ = c.w.Close()
	select {
	case code := <-c.done:
		if code != 0 {
			t.Fatalf("exit %d after stdin closed, stderr %q", code, c.stderr.String())
		}
	case <-time.After(api.ShutdownLimit):
		t.Fatalf("still running %v after stdin closed", api.ShutdownLimit)
	}
}

// Without --setup-on-stdin, what arrives on standard input is discarded
// even when it's a valid setup line.
func TestSetupLineIsDiscardedWithoutTheFlag(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := startSetupCore(t, l, l.NiwaDir, "--exit-with-stdin")
	c.connect(t)
	if waited := time.Since(c.began); waited > 4*time.Second {
		t.Fatalf("the link came after %v without the flag", waited)
	}
	c.line(t, setupDoc(t, signInFailing))
	cred := c.exchange(t)
	doc, raw := c.workspacesBody(t, cred)
	if doc.State != api.StateReady || len(doc.Setup) != 0 || !strings.Contains(raw, `"setup":[]`) {
		t.Fatalf("workspaces = %s, want ready with an empty setup list", raw)
	}
	if res := c.start(t, cred, startBody(t, l.Workspace, "plain", "fix it", "")); res.Result != "started" {
		t.Fatalf("start = %+v, want started", res)
	}
	if strings.Contains(c.stderr.String(), "setup") {
		t.Fatalf("stderr %q, want nothing about setup", c.stderr.String())
	}
}

// chunks is a reader that hands out its data a few bytes at a time and
// records the largest buffer it was asked to fill.
type chunks struct {
	data    io.Reader
	largest int
}

func (c *chunks) Read(p []byte) (int, error) {
	if len(p) > c.largest {
		c.largest = len(p)
	}
	return c.data.Read(p)
}

// The reader applies each valid line in order, drops the others, and reads
// a line of any length through a buffer of one line's size.
func TestSetupReaderSkipsLongLinesInBoundedMemory(t *testing.T) {
	valid := func(sentence string) []byte {
		return setupDoc(t, api.SetupItem{ID: "niwa", State: "failing", Sentence: sentence, Fix: []string{}})
	}
	var in bytes.Buffer
	in.Write(valid("one"))
	in.WriteString("\n")
	// 8 MiB with no newline, itself a valid document but for its length.
	in.Write(paddedLine(valid("too long"), 8<<20))
	in.WriteString("\n")
	in.Write(paddedLine(valid("at the limit"), api.MaxSetupLine))
	in.WriteString("\r\n\n")
	in.Write(paddedLine(valid("one over"), api.MaxSetupLine+1))
	in.WriteString("\n")
	in.Write(valid("two"))
	in.WriteString("\n")
	// What's left without a newline when input ends isn't a line.
	in.Write(valid("cut off"))

	src := &chunks{data: &in}
	var mu sync.Mutex
	var got []string
	readSetupLines(src, func(items []api.SetupItem) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, items[0].Sentence)
	})
	// The line at the limit is followed by a carriage return, which makes
	// it one byte over.
	if want := []string{"one", "two"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("applied %q, want %q", got, want)
	}
	if src.largest > api.MaxSetupLine+1 {
		t.Fatalf("the reader asked for %d bytes at once, more than one line and its newline", src.largest)
	}

	// The line at the limit, ended by a newline alone, is applied.
	got = nil
	readSetupLines(bytes.NewReader(append(paddedLine(valid("at the limit"), api.MaxSetupLine), '\n')), func(items []api.SetupItem) {
		got = append(got, items[0].Sentence)
	})
	if want := []string{"at the limit"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("applied %q, want %q", got, want)
	}
}

// The feed gives a sink attached late the latest line, and one attached
// early each line as it comes.
func TestSetupFeedHandsOnTheLatest(t *testing.T) {
	f := newSetupFeed()
	a := []api.SetupItem{{ID: "niwa", State: "failing", Sentence: "a", Fix: []string{}}}
	b := []api.SetupItem{{ID: "koto", State: "failing", Sentence: "b", Fix: []string{}}}
	select {
	case <-f.first:
		t.Fatal("first is closed before any line")
	default:
	}
	f.apply(a)
	f.apply(b)
	select {
	case <-f.first:
	default:
		t.Fatal("first isn't closed after a line")
	}
	var got [][]api.SetupItem
	f.attach(func(items []api.SetupItem) { got = append(got, items) })
	f.apply(a)
	if want := [][]api.SetupItem{b, a}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the sink got %+v, want %+v", got, want)
	}
}

// What "Check again" does to a running core: a second setup line with
// nothing in it turns a refused start into an accepted one, and one naming a
// tool turns it back, refused with that tool's own sentence.
func TestSetupSecondLineTurnsARefusedStartIntoAnAcceptedOne(t *testing.T) {
	l, err := fixture.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := startSetupCore(t, l, l.NiwaDir, "--exit-with-stdin", "--setup-on-stdin")
	c.line(t, setupDoc(t, signInFailing))
	c.connect(t)
	cred := c.exchange(t)
	body := startBody(t, l.Workspace, "plain", "fix it", "")
	if res := c.start(t, cred, body); res.Result != "refused" || res.Sentence != signInFailing.Sentence {
		t.Fatalf("start with the first line = %+v, want refused with its sentence", res)
	}

	c.line(t, setupDoc(t))
	if doc, raw := c.workspacesBody(t, cred); len(doc.Setup) != 0 || !strings.Contains(raw, `"setup":[]`) {
		t.Fatalf("workspaces after the second line = %s, want an empty setup list", raw)
	}
	if res := c.start(t, cred, body); res.Result != "started" {
		t.Fatalf("start after the second line = %+v, want started", res)
	}

	for _, id := range []string{"niwa", "koto", "shirabe", "claude", "plugin"} {
		item := api.SetupItem{ID: id, State: "failing", Sentence: "bunki can't find " + id + ". Install it, then press Check again.", Fix: []string{"install " + id}}
		c.line(t, setupDoc(t, item))
		if doc, raw := c.workspacesBody(t, cred); !reflect.DeepEqual(doc.Setup, []api.SetupItem{item}) {
			t.Fatalf("workspaces = %s, want the %s item", raw, id)
		}
		if res := c.start(t, cred, body); res.Result != "refused" || res.Reason != "setup-incomplete" || res.Sentence != item.Sentence {
			t.Fatalf("start with %s failing = %+v, want refused with its sentence", id, res)
		}
	}
}
