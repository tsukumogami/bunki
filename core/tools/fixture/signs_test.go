package fixture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// The two harness sessions of the recorded koto store, and its workflow.
const (
	recordedA        = "a1000000-0000-4000-8000-000000000001"
	recordedB        = "a2000000-0000-4000-8000-000000000002"
	recordedWorkflow = "report-check"
)

// unwritten are the files of the recorded store the fixture leaves out, each
// a file or, with a slash at its end, a folder: what koto keeps beside the
// sessions and the files bunki-core has no reason to look at.
var unwritten = []string{
	".path-index.jsonl",
	".path-index.lock",
	"anchor-" + recordedA + "-closed/",
	recordedWorkflow + "/ctx/koto/decisions/",
	recordedWorkflow + "/ctx/koto/packets/",
}

func recordedStore(t *testing.T) string {
	t.Helper()
	repo, err := RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(repo, "testdata", "koto", "store")
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// created is a fixture made under root, with the test's home folder and PATH
// its own from then on, so nothing the test runs finds the real ones. Making
// it builds the fakes, which needs the go command, so they're set after.
func created(t *testing.T, root string) Layout {
	t.Helper()
	l, err := Create(root)
	must(t, err)
	t.Setenv("HOME", l.Home)
	t.Setenv("CLAUDE_CONFIG_DIR", l.ClaudeHome)
	t.Setenv("PATH", l.Path())
	return l
}

// tellRecordedStory has the fixture write into l what the recorded koto run
// did: two sessions start, the first opens a workflow and waits on a need of
// it, was launched in auto mode, ends, starts again and is set interactive.
func tellRecordedStory(t *testing.T, l Layout) {
	t.Helper()
	must(t, l.OpenAnchor(recordedA, 1))
	must(t, l.OpenAnchor(recordedB, 1))
	must(t, l.WriteKotoMode(recordedA, 1, KotoMode{Record: LaunchedAuto(time.Now())}))
	must(t, l.OpenWorkflow(recordedA, recordedWorkflow))
	must(t, l.RecordWait(recordedA, recordedWorkflow, NeedItem(recordedWorkflow+"/000000000002")))
	must(t, l.OpenAnchor(recordedA, 2))
	must(t, l.WriteKotoMode(recordedA, 2, KotoMode{Record: setByHand("interactive")}))
}

func setByHand(mode string) *ModeRecord {
	return &ModeRecord{Mode: mode, Origin: "hand", SetBy: "person", Label: "desk", SetAt: signTime(time.Now())}
}

// The fixture's koto store has the recorded one's files, and each file the
// recorded one's shape, both ways: a file or a field either has alone fails.
func TestKotoStoreMatchesTheRecording(t *testing.T) {
	root := t.TempDir()
	l := Layout{Root: root, Home: filepath.Join(root, "home"), Instance: filepath.Join(root, "inst")}
	tellRecordedStory(t, l)
	recorded := filepath.Join(recordedStore(t), "sessions")
	for _, d := range compareStores(t, recorded, l.KotoStore()) {
		t.Error(d)
	}
	for _, left := range unwritten {
		if _, err := os.Stat(filepath.Join(recorded, left)); err != nil {
			t.Errorf("the recording no longer holds %s, which the fixture is said to leave out", left)
		}
	}
}

// Each way either store can drift is seen.
func TestStoreComparisonSeesDrift(t *testing.T) {
	anchorLog := filepath.Join("anchor-"+recordedA, "koto-anchor-"+recordedA+".state.jsonl")
	pointer := filepath.Join("anchor-"+recordedA, "ctx", "koto", "wait", "pointer")
	mode := filepath.Join("anchor-"+recordedA+"-s2", "ctx", "koto", "anchor", "mode")
	replace := func(file, old, new string) func(*testing.T, string) {
		return func(t *testing.T, store string) {
			path := filepath.Join(store, file)
			data, err := os.ReadFile(path)
			must(t, err)
			changed := bytes.Replace(data, []byte(old), []byte(new), 1)
			if bytes.Equal(data, changed) {
				t.Fatalf("%s holds no %q", file, old)
			}
			must(t, os.WriteFile(path, changed, 0o600))
		}
	}
	drifts := map[string]func(*testing.T, string){
		"a file gone":      func(t *testing.T, s string) { must(t, os.Remove(filepath.Join(s, pointer))) },
		"a file more":      func(t *testing.T, s string) { must(t, os.WriteFile(filepath.Join(s, pointer+"-2"), nil, 0o600)) },
		"a file moved":     func(t *testing.T, s string) { must(t, os.Rename(filepath.Join(s, mode), filepath.Join(s, mode+"s"))) },
		"a field renamed":  replace(pointer, `"seq"`, `"event"`),
		"a field's type":   replace(pointer, `"session":"report-check"`, `"session":7`),
		"a version":        replace(mode, `"v":1`, `"v":2`),
		"an event renamed": replace(anchorLog, `"anchor_started"`, `"anchor_opened"`),
		"an event more": func(t *testing.T, s string) {
			must(t, appendLine(filepath.Join(s, anchorLog), map[string]any{"seq": 6}))
		},
		"a time's form":   replace(mode, `Z"`, `+00:00"`),
		"a file not JSON": replace(pointer, `{`, ``),
		"a file now a link": func(t *testing.T, s string) {
			must(t, os.Remove(filepath.Join(s, pointer)))
			must(t, os.Symlink("x", filepath.Join(s, pointer)))
		},
		"a log's header key": replace(anchorLog, `"holds_recorded"`, `"holds_kept"`),
	}
	recorded := filepath.Join(recordedStore(t), "sessions")
	for name, drift := range drifts {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			l := Layout{Root: root, Home: filepath.Join(root, "home"), Instance: filepath.Join(root, "inst")}
			tellRecordedStory(t, l)
			copied := filepath.Join(root, "recorded")
			must(t, os.CopyFS(copied, os.DirFS(recorded)))
			if d := compareStores(t, copied, l.KotoStore()); len(d) > 0 {
				t.Fatalf("before the drift the stores differ: %q", d)
			}
			drift(t, copied)
			if len(compareStores(t, copied, l.KotoStore())) == 0 {
				t.Error("the recorded store drifted and nothing says so")
			}
			drift(t, l.KotoStore())
			if d := compareStores(t, recorded, l.KotoStore()); len(d) == 0 {
				t.Error("the fixture's store drifted and nothing says so")
			}
		})
	}
}

// compareStores says how the koto store written differs from recorded, by
// path and by each file's shape.
func compareStores(t *testing.T, recorded, written string) []string {
	t.Helper()
	want, got := storeShapes(t, recorded), storeShapes(t, written)
	maps.DeleteFunc(want, func(path, _ string) bool {
		return slices.ContainsFunc(unwritten, func(left string) bool {
			return path == left || strings.HasSuffix(left, "/") && strings.HasPrefix(path, left)
		})
	})
	var diffs []string
	for path, shape := range want {
		switch now, ok := got[path]; {
		case !ok:
			diffs = append(diffs, "koto writes "+path+" and the fixture doesn't")
		case now != shape:
			diffs = append(diffs, fmt.Sprintf("%s:\nkoto writes   %s\nthe fixture's %s", path, shape, now))
		}
	}
	for path := range got {
		if _, ok := want[path]; !ok {
			diffs = append(diffs, "the fixture writes "+path+" and koto doesn't")
		}
	}
	slices.Sort(diffs)
	return diffs
}

// storeShapes is the shape of every file under root, by its path there.
func storeShapes(t *testing.T, root string) map[string]string {
	t.Helper()
	shapes := map[string]string{}
	must(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			shapes[rel] = d.Type().String()
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		shapes[rel] = fileShape(data)
		return nil
	}))
	return shapes
}

// fileShape is the shape of a file's JSON values, one after the other: the
// lines of a log, or a document's one value.
func fileShape(data []byte) string {
	var shapes []string
	dec := json.NewDecoder(bytes.NewReader(data))
	for dec.More() {
		var v any
		if dec.Decode(&v) != nil {
			return "not JSON"
		}
		shapes = append(shapes, shapeOf("", v))
	}
	return strings.Join(shapes, "\n")
}

// saidAsIs are the fields whose value is part of a file's shape: versions
// and the words that say what kind of thing a value is.
var saidAsIs = []string{
	"v", "schema_version", "format_version", "type", "kind", "opened", "source", "via",
	"writer", "reason", "origin", "mode", "set_by", "because", "condition_type",
}

var stringShapes = []struct {
	name string
	re   *regexp.Regexp
}{
	{"time", regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z$`)},
	{"uuid", regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)},
	{"sha256", regexp.MustCompile(`^[0-9a-f]{64}$`)},
}

// shapeOf is v's shape: an object's keys with the shape of each value, a
// list's distinct shapes, a string's form and any other value's type.
func shapeOf(key string, v any) string {
	switch v := v.(type) {
	case map[string]any:
		var fields []string
		for _, k := range slices.Sorted(maps.Keys(v)) {
			fields = append(fields, k+":"+shapeOf(k, v[k]))
		}
		return "{" + strings.Join(fields, " ") + "}"
	case []any:
		var items []string
		for _, item := range v {
			items = append(items, shapeOf("", item))
		}
		slices.Sort(items)
		return "[" + strings.Join(slices.Compact(items), " ") + "]"
	case nil:
		return "null"
	}
	if slices.Contains(saidAsIs, key) {
		return fmt.Sprintf("%#v", v)
	}
	if s, ok := v.(string); ok {
		for _, form := range stringShapes {
			if form.re.MatchString(s) {
				return form.name
			}
		}
	}
	return fmt.Sprintf("%T", v)
}

// A log's events are numbered, and a manifest's entry is of the file beside
// it, as koto's are.
func TestKotoStoreHoldsTogether(t *testing.T) {
	root := t.TempDir()
	l := Layout{Root: root, Home: filepath.Join(root, "home"), Instance: filepath.Join(root, "inst")}
	tellRecordedStory(t, l)
	for _, name := range []string{AnchorName(recordedA, 1), AnchorName(recordedA, 2), AnchorName(recordedB, 1), recordedWorkflow} {
		for i, e := range readLog(t, l, name) {
			if e.Seq != i+1 {
				t.Errorf("%s's event %d is numbered %d", name, i+1, e.Seq)
			}
		}
		var manifest struct {
			Keys map[string]struct {
				Size int64 `json:"size"`
			} `json:"keys"`
		}
		readJSON(t, l.ContextFile(name, "manifest.json"), &manifest)
		if len(manifest.Keys) == 0 {
			t.Errorf("%s's manifest is empty", name)
		}
		for key, entry := range manifest.Keys {
			if info, err := os.Stat(l.ContextFile(name, key)); err != nil || info.Size() != entry.Size {
				t.Errorf("%s's %s isn't of the %d bytes its manifest says (%v)", name, key, entry.Size, err)
			}
		}
	}
	if err := l.OpenAnchor(recordedA, 1); err == nil {
		t.Error("an anchor was opened over one that's there")
	}
}

type loggedEvent struct {
	Seq     int             `json:"seq"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// readLog is the events of the koto session name's log, after its header.
func readLog(t *testing.T, l Layout, name string) []loggedEvent {
	t.Helper()
	data, err := os.ReadFile(l.SessionLog(name))
	must(t, err)
	var events []loggedEvent
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n")[1:] {
		var e loggedEvent
		must(t, json.Unmarshal([]byte(line), &e))
		events = append(events, e)
	}
	return events
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	must(t, err)
	must(t, json.Unmarshal(data, v))
}

// The recorded files hold only what the made-up run put there: no path but
// the made-up home's, no machine or session but the made-up ones, and no
// text that isn't koto's own or listed here.
func TestRecordingHoldsNothingReal(t *testing.T) {
	texts := []string{
		"", "0.61.1", "1.0", "/usr/bin:/bin",
		// The made-up template and need.
		"Checks a made-up report.", "The made-up report is written.", "It can ship now or wait.",
		"Ship", "Hold", "It reads well.", "It can wait.", "Ship the report?",
		"could not decide whether to ship", "the report ships unless the owner says otherwise",
		// koto's own templates for an anchor and its close.
		"An agent session's anchor. koto opens it with `koto session anchor open` and keeps it for as long as the agent session exists. It never finishes, and `koto next` refuses it.\n",
		"This session is koto's anchor for one agent session. Nothing ticks it.",
		"The record that an anchor's agent session was observed to end, written by `koto session anchor close`. Its only state is terminal, so it reads finished everywhere.\n",
		"This session records that an anchor's agent session ended.",
	}
	uuid := `[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}`
	anchor := `anchor-(` + recordedA + `|` + recordedB + `)(-s2|-closed)?`
	forms := regexp.MustCompile(`^(` + strings.Join([]string{
		`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z`,
		`(sha256:)?[0-9a-f]{64}(\.json)?`,
		uuid, `(` + uuid + `/)?\d{12}`, `\[need ` + uuid + `/\d{12}\]`, `w-[0-9a-f]{12}`,
		`/home/u(/work|/templates|/\.koto/sessions(/\.koto-staging-` + anchor + `-[0-9a-f]{8})?|/\.koto/cache/[0-9a-f]{64}\.json)?`,
		anchor, `koto/[a-z/-]*(` + anchor + `)?`, `key-(a|b|a2)`, `report-check(\.md)?`, `person:owner`, `bunki:0123456789abcdef`,
	}, "|") + `)$`)
	// The words koto's files use, and the fixture's one machine name.
	words := strings.Fields(`action agent anchor anchor-close ask auto built check closed confirmed context context_added decision
		declared declined desk dispatch done draft escalate escalated evidence_submitted fixture hand handed held-by instructions_delivered
		intent_updated interactive judgment koto koto-anchor koto-anchor-close launch lease local need no-record none new
		observed open ordinary owner person program ready record resume session settled startup successor transitioned undecided
		unknown unseen wait_recorded workflow_initialized anchor_started anchor_closed`)
	names := strings.Fields(`USER LOGNAME LANG LANGUAGE LC_ALL LC_CTYPE LC_COLLATE LC_MESSAGES LC_NUMERIC LC_TIME LC_MONETARY TZ
		TMPDIR TERM NO_COLOR CI XDG_CACHE_HOME XDG_DATA_HOME XDG_STATE_HOME XDG_RUNTIME_DIR SSL_CERT_FILE SSL_CERT_DIR
		SSH_AUTH_SOCK DBUS_SESSION_BUS_ADDRESS GH_TOKEN GITHUB_TOKEN GH_ENTERPRISE_TOKEN GITHUB_ENTERPRISE_TOKEN GH_HOST
		HTTP_PROXY http_proxy HTTPS_PROXY https_proxy NO_PROXY no_proxy ALL_PROXY all_proxy`)
	known := func(s string) bool {
		return slices.Contains(texts, s) || slices.Contains(words, s) || slices.Contains(names, s) || forms.MatchString(s)
	}
	key := regexp.MustCompile(`^([a-z_]+|koto/[a-z/-]+(` + anchor + `)?)$`)

	root, files := recordedStore(t), 0
	var check func(path, field string, v any)
	check = func(path, field string, v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, item := range v {
				if !key.MatchString(k) {
					t.Errorf("%s holds the key %q", path, k)
				}
				check(path, k, item)
			}
		case []any:
			for _, item := range v {
				check(path, field, item)
			}
		case string:
			ours := true
			switch field {
			case "machine":
				ours = v == "fixture"
			case "harness_session", "runner_id":
				ours = v == recordedA || v == recordedB
			}
			if !ours || !known(v) {
				t.Errorf("%s holds %s %q, which isn't known to be made up", path, field, v)
			}
		}
	}
	must(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == "README.txt" {
			return err
		}
		files++
		rel, _ := filepath.Rel(root, path)
		name := regexp.MustCompile(`^(sessions|answers)/([a-z0-9./_-]|` + anchor + `)*$`)
		if !name.MatchString(filepath.ToSlash(rel)) {
			t.Errorf("a recorded file is named %q", rel)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		for dec.More() {
			var v any
			if err := dec.Decode(&v); err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			check(rel, "", v)
		}
		return nil
	}))
	if files == 0 {
		t.Error("no recorded file was read")
	}
}

// taskOf is s as the listing gives it to the marker.
func taskOf(s Signed) tasks.Task {
	return tasks.Task{Session: tasks.Session{
		SessionID: s.ID, ShortID: s.ID[:8], InstancePath: s.Instance, WorkspaceRoot: s.Workspace, Agent: "claude", Exists: "yes",
	}}
}

// startedSession is the fixture's session, in a turn it has just started, and
// a read of its mark.
func startedSession(t *testing.T) (Signed, func() marks.Mark) {
	t.Helper()
	l := created(t, t.TempDir())
	s := l.Signed()
	must(t, s.StartTurn("Ship it when it's ready."))
	marker := marks.New(transcript.Source{Home: l.ClaudeHome})
	read := func() marks.Mark {
		return marker.ReadWithTags([]tasks.Task{taskOf(s)})[0]
	}
	if m := read(); m.Mark != pagedata.MarkWorking {
		t.Fatalf("a session in its turn is marked %q", m.Mark)
	}
	return s, read
}

func turnEnded(t *testing.T, s Signed) bool {
	t.Helper()
	line, err := transcript.Source{Home: s.ClaudeHome}.LastTurnLine(taskOf(s))
	must(t, err)
	return line.TurnEnded()
}

func TestStopAtTurnEnd(t *testing.T) {
	t.Run("the line at once", func(t *testing.T) {
		s, mark := startedSession(t)
		stop, err := s.StopAtTurnEnd(TurnEndLine{})
		must(t, err)
		if at, err := stop.Wait(); err != nil || at.IsZero() || !turnEnded(t, s) {
			t.Errorf("the turn-end line isn't there (%v, %v)", at, err)
		}
		if m := mark(); m.Mark != pagedata.MarkYourTurn {
			t.Errorf("the stopped session is marked %q", m.Mark)
		}
	})
	t.Run("the line late", func(t *testing.T) {
		s, mark := startedSession(t)
		const late = 2 * time.Second
		stop, err := s.StopAtTurnEnd(TurnEndLine{After: late})
		must(t, err)
		if turnEnded(t, s) {
			t.Fatal("the turn-end line is there at once")
		}
		if m := mark(); m.Mark != pagedata.MarkWorking {
			t.Errorf("before its turn-end line the session is marked %q", m.Mark)
		}
		at, err := stop.Wait()
		must(t, err)
		if took := at.Sub(stop.At); took < late || !turnEnded(t, s) {
			t.Errorf("the turn-end line came %s after the stop, want %s or a little more", took, late)
		}
		if m := mark(); m.Mark != pagedata.MarkYourTurn {
			t.Errorf("after its turn-end line the session is marked %q", m.Mark)
		}
	})
	t.Run("no line", func(t *testing.T) {
		s, _ := startedSession(t)
		stop, err := s.StopAtTurnEnd(TurnEndLine{Never: true})
		must(t, err)
		if at, err := stop.Wait(); err != nil || !at.IsZero() || turnEnded(t, s) {
			t.Errorf("a turn-end line is there (%v, %v)", at, err)
		}
		// The status record says when it went idle, which the 3-second rule
		// is worked out from.
		must(t, s.SetStatus("idle", nil, time.Now().Add(-marks.IdleSettle)))
		marker := marks.New(transcript.Source{Home: s.ClaudeHome})
		if m := marker.Read([]tasks.Task{taskOf(s)})[0]; m.Mark != pagedata.MarkYourTurn {
			t.Errorf("a session idle for %s is marked %q", marks.IdleSettle, m.Mark)
		}
	})
	t.Run("a late line cancelled", func(t *testing.T) {
		s, _ := startedSession(t)
		stop, err := s.StopAtTurnEnd(TurnEndLine{After: time.Hour})
		must(t, err)
		stop.Cancel()
		stop.Cancel()
		if at, err := stop.Wait(); err != nil || !at.IsZero() || turnEnded(t, s) {
			t.Errorf("a cancelled turn-end line is there (%v, %v)", at, err)
		}
	})
}

// At a koto question the turn is over, koto's store points at the wait, and
// the fake koto gives the need and the wait on it.
func TestStopAtKotoQuestion(t *testing.T) {
	s, mark := startedSession(t)
	stop, err := s.StopAtKotoQuestion(TurnEndLine{After: 2 * time.Second})
	must(t, err)
	if turnEnded(t, s) {
		t.Error("the late turn-end line is there at once")
	}
	if _, err := stop.Wait(); err != nil || !turnEnded(t, s) {
		t.Errorf("the turn-end line never came (%v)", err)
	}
	if m := mark(); m.Mark != pagedata.MarkYourTurn {
		t.Errorf("the stopped session is marked %q", m.Mark)
	}

	var pointer struct {
		Session string `json:"session"`
		Seq     int    `json:"seq"`
	}
	readJSON(t, s.ContextFile(AnchorName(s.ID, 1), PointerKey), &pointer)
	event := readLog(t, s.Layout, pointer.Session)[pointer.Seq-1]
	if event.Type != "wait_recorded" || !strings.Contains(string(event.Payload), s.Need()) {
		t.Errorf("the pointer leads to a %s event, %s", event.Type, event.Payload)
	}

	koto := filepath.Join(s.KotoDir, "koto")
	needs, _ := runFake(t, koto, "/", "", s.KotoLog(), NeedsArgs()...)
	if !strings.Contains(needs, `"identity":"`+s.Need()+`"`) {
		t.Errorf("koto's open needs don't hold %s: %s", s.Need(), needs)
	}
	wait, _ := runFake(t, koto, "/", "", s.KotoLog(), WaitArgs(s.ID)...)
	recorded, err := os.ReadFile(filepath.Join(recordedStore(t), "answers", "wait-show.json"))
	must(t, err)
	if got, want := fileShape([]byte(wait)), fileShape(recorded); got != want {
		t.Errorf("the wait's answer is\n%s\nand koto's\n%s", got, want)
	}

	// A second question goes on from the store that's there.
	must(t, s.StartTurn("Hold it."))
	_, err = s.StopAtKotoQuestion(TurnEndLine{})
	must(t, err)
	readJSON(t, s.ContextFile(AnchorName(s.ID, 1), PointerKey), &pointer)
	if again := readLog(t, s.Layout, pointer.Session)[pointer.Seq-1]; again.Seq <= event.Seq || again.Type != "wait_recorded" {
		t.Errorf("the second wait is event %d, a %s, after event %d", again.Seq, again.Type, event.Seq)
	}
}

// Another session's signs carry its own folder, and leave the fixture's own
// session as it was.
func TestAnotherSessionsSigns(t *testing.T) {
	own, ownMark := startedSession(t)
	other := own
	other.ID, other.PID = recordedB, FixturePID+1
	other.Instance = filepath.Join(own.Workspace, "inst-2")
	must(t, os.Mkdir(other.Instance, 0o700))

	must(t, other.WriteMapping("another"))
	must(t, other.StartTurn("Check it."))
	_, err := other.StopAtKotoQuestion(TurnEndLine{})
	must(t, err)
	must(t, other.OpenWorkflow(other.ID, recordedWorkflow))

	marker := marks.New(transcript.Source{Home: own.ClaudeHome})
	if m := marker.Read([]tasks.Task{taskOf(other)})[0]; m.Mark != pagedata.MarkYourTurn {
		t.Errorf("the other session, stopped, is marked %q", m.Mark)
	}
	if m := ownMark(); m.Mark != pagedata.MarkWorking {
		t.Errorf("the fixture's own session, in its turn, is marked %q", m.Mark)
	}
	anchor := AnchorName(other.ID, 1)
	for _, path := range []string{
		other.MappingPath(),
		other.SessionLog(anchor),
		other.SessionLog(recordedWorkflow),
		other.ContextFile(recordedWorkflow, "koto/links/held-by/"+anchor),
	} {
		data, err := os.ReadFile(path)
		must(t, err)
		if !bytes.Contains(data, []byte(`"`+other.Instance+`"`)) || bytes.Contains(data, []byte(own.Instance)) {
			t.Errorf("%s doesn't say the session's folder is %s:\n%s", path, other.Instance, data)
		}
	}
}

func TestStopAtHarnessDialogs(t *testing.T) {
	need := AnchorName(SessionID, 1) + "/202612140001"
	for name, c := range map[string]struct {
		stop  func(Signed) (*Stop, error)
		wait  string
		needs []string
	}{
		"a question":              {func(s Signed) (*Stop, error) { return s.StopAtQuestion() }, pagedata.WaitQuestion, nil},
		"a question about a need": {func(s Signed) (*Stop, error) { return s.StopAtQuestion(need) }, pagedata.WaitQuestion, []string{need}},
		"a permission request":    {func(s Signed) (*Stop, error) { return s.StopAtPermission("make lint") }, pagedata.WaitPermission, nil},
	} {
		t.Run(name, func(t *testing.T) {
			s, mark := startedSession(t)
			stop, err := c.stop(s)
			must(t, err)
			if at, err := stop.Wait(); err != nil || !at.IsZero() || turnEnded(t, s) {
				t.Errorf("a dialog in the turn wrote a turn-end line (%v, %v)", at, err)
			}
			m := mark()
			if m.Mark != pagedata.MarkWaiting || m.Wait == nil || m.Wait.Kind != c.wait {
				t.Errorf("the session is marked %q, waiting on %+v, want a %s", m.Mark, m.Wait, c.wait)
			}
			if !slices.Equal(m.DialogNeeds, c.needs) {
				t.Errorf("the dialog asks about %q, want %q", m.DialogNeeds, c.needs)
			}
		})
	}
}

// A job state of the fixture's is read as the harness's is.
func TestSetJob(t *testing.T) {
	s, mark := startedSession(t)
	_, err := s.StopAtTurnEnd(TurnEndLine{})
	must(t, err)
	must(t, s.SetJob(Job{Name: TaskName, State: "working", Tempo: "idle", Kinds: []string{"local_agent"}}))
	if m := mark(); m.Mark != pagedata.MarkWorking {
		t.Errorf("with an agent in flight the session is marked %q", m.Mark)
	}
	must(t, s.SetJob(Job{Name: TaskName, State: "done", Tempo: "idle"}))
	if m := mark(); m.Mark != pagedata.MarkYourTurn {
		t.Errorf("with nothing in flight the session is marked %q", m.Mark)
	}
}

// niwa's files are written where niwa keeps them, and none before a test
// asks.
func TestNiwaSigns(t *testing.T) {
	l := created(t, t.TempDir())
	s := l.Signed()
	entry := LineageEntry{Session: s.ID, Parent: LineageGoneParent}
	for _, c := range []struct {
		path, id string
		write    func() error
	}{
		{".niwa/sessions/" + s.ID + ".json", "session_id", func() error { return s.WriteMapping(TaskName) }},
		{".niwa-launch/" + DispatchID + ".json", "session_id", func() error { return s.WriteLaunch(DispatchID, TaskName) }},
		{".niwa-launch/session-state/" + s.ID + ".json", "session_id", func() error { return s.WriteSessionState("auto", time.Now()) }},
		{".niwa-lineage/" + DispatchID + ".json", "session_id", func() error { return WriteLineage(l.Workspace, DispatchID, entry) }},
	} {
		path := filepath.Join(l.Workspace, c.path)
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Create left something at %s (%v)", c.path, err)
		}
		must(t, c.write())
		var rec map[string]any
		readJSON(t, path, &rec)
		if rec[c.id] != s.ID {
			t.Errorf("%s is of session %v", c.path, rec[c.id])
		}
		first, err := os.Lstat(path)
		must(t, err)
		must(t, c.write())
		if again, err := os.Lstat(path); err != nil || os.SameFile(first, again) {
			t.Errorf("%s was written over in place, not replaced (%v)", c.path, err)
		}
	}
	for _, path := range []string{l.KotoStore(), s.JobPath()} {
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Create left something at %s (%v)", path, err)
		}
	}

	var listed struct {
		Entries []map[string]any `json:"entries"`
	}
	must(t, json.Unmarshal([]byte(LineageList(entry)), &listed))
	var rec map[string]any
	readJSON(t, filepath.Join(l.Workspace, ".niwa-lineage", DispatchID+".json"), &rec)
	listed.Entries[0]["dispatch_id"] = DispatchID
	if !reflect.DeepEqual(rec, listed.Entries[0]) {
		t.Errorf("the lineage record is %v and its listing's %v", rec, listed.Entries[0])
	}
}

// aRun is one run of a fake, by its kind and its arguments.
type aRun struct {
	kind string
	args []string
}

// fakes are the two fakes with one run of each kind bunki-core makes.
func fakes(l Layout) map[string]struct {
	path, log string
	trouble   func(string, Trouble) error
	runs      []aRun
} {
	type fake = struct {
		path, log string
		trouble   func(string, Trouble) error
		runs      []aRun
	}
	return map[string]fake{
		"niwa": {filepath.Join(l.NiwaDir, "niwa"), l.CallsLog(), l.TroubleNiwa, []aRun{
			{RunListing, []string{"sessions", "--json"}},
			{RunLineage, []string{"lineage", "list", "--json"}},
			{RunWorkspaces, []string{"workspace", "list", "--json"}},
			{RunDispatch, []string{"dispatch", "--detach", "--json", "x"}},
			{RunRetask, []string{"retask", "--json", "--", SessionID, "x"}},
			{RunCleanup, []string{"cleanup", "--json", "--", RemovedSessionID}},
			{RunMake, []string{"workspace", "make", "--json", "acme", "/x"}},
			{RunRetry, []string{"workspace", "retry", "--json", "acme", "web"}},
			{RunProbe, []string{"--version"}},
		}},
		"koto": {filepath.Join(l.KotoDir, "koto"), l.KotoLog(), l.TroubleKoto, []aRun{
			{RunSteps, []string{"session", "list", "--execution-dir", l.Instance}},
			{RunNeeds, NeedsArgs()},
			{RunContent, ContentArgs(NeedIdentity)},
			{RunHistory, HistoryArgs(NeedIdentity)},
			{RunAnswer, AnswerArgs(NeedIdentity, "Ship")},
			{RunWait, WaitArgs(SessionID)},
			{RunMode, ModeArgs(SessionID)},
			{RunLease, LeaseArgs(l.Workspace)},
			{RunRelease, ReleaseArgs(l.Workspace)},
			{RunLaunch, launchArgs},
		}},
	}
}

var launchArgs = []string{"session", "mode", "launch", SessionID, "--mode", "auto", "--by", "person", "--at", "2026-12-17T20:00:00.123Z", "--label", "dispatch"}

// ran is how a fake's run went. cut is set when it was killed.
type ran struct {
	out  string
	code int
	took time.Duration
	cut  bool
}

func run(l Layout, path string, args []string, limit time.Duration) ran {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = l.Workspace
	start := time.Now()
	out, _ := cmd.Output()
	return ran{string(out), cmd.ProcessState.ExitCode(), time.Since(start), ctx.Err() != nil}
}

// answerLimit is far longer than a fake takes to answer at once.
const answerLimit = 20 * time.Second

// Each trouble, set for one kind of run of one fake, is met by that run and
// by no other of either fake, and is gone once it's taken away.
func TestTrouble(t *testing.T) {
	l := created(t, t.TempDir())
	must(t, SetWait(l.KotoDir, NeedsReply{Stdout: WaitChecks}))
	must(t, SetModeInteractive(l.KotoDir))
	const late = 200 * time.Millisecond
	troubles := map[string]struct {
		set Trouble
		met func(calm, now ran) bool
	}{
		"fails":      {Trouble{Fail: true}, func(_, now ran) bool { return now.code == 1 && now.out == "" }},
		"unreadable": {Trouble{Unreadable: true}, func(_, now ran) bool { return now.code == 0 && now.out != "" && !json.Valid([]byte(now.out)) }},
		"late": {Trouble{Late: late}, func(calm, now ran) bool {
			return now.took >= late && now.code == calm.code && steady(now.out) == steady(calm.out)
		}},
		"late and fails": {Trouble{Late: late, Fail: true}, func(_, now ran) bool { return now.took >= late && now.code == 1 && now.out == "" }},
	}
	all := fakes(l)
	calm := map[string]ran{}
	for name, f := range all {
		for _, r := range f.runs {
			calm[name+r.kind] = run(l, f.path, r.args, answerLimit)
		}
	}
	same := func(a, b ran) bool { return a.code == b.code && steady(a.out) == steady(b.out) }
	for name, f := range all {
		for i, r := range f.runs {
			for what, c := range troubles {
				must(t, f.trouble(r.kind, c.set))
				if now := run(l, f.path, r.args, answerLimit); !c.met(calm[name+r.kind], now) {
					t.Errorf("%s's %s run, set to be %s: %+v", name, r.kind, what, now)
				}
				must(t, f.trouble(r.kind, Trouble{}))
			}
			// One trouble, met by none of the others: the next run of the
			// same fake and the first of the other stand for them.
			must(t, f.trouble(r.kind, Trouble{Fail: true}))
			for other, g := range all {
				next := g.runs[0]
				if other == name {
					next = f.runs[(i+1)%len(f.runs)]
				}
				if now := run(l, g.path, next.args, answerLimit); !same(now, calm[other+next.kind]) {
					t.Errorf("with %s's %s run failing, %s's %s run: %+v", name, r.kind, other, next.kind, now)
				}
			}
			must(t, f.trouble(r.kind, Trouble{}))
			if now := run(l, f.path, r.args, answerLimit); !same(now, calm[name+r.kind]) {
				t.Errorf("%s's %s run after its trouble: %+v", name, r.kind, now)
			}
		}
		must(t, f.trouble(EveryRun, Trouble{Fail: true}))
		for _, r := range f.runs {
			if now := run(l, f.path, r.args, answerLimit); now.code != 1 {
				t.Errorf("%s's %s run, with every run failing: %+v", name, r.kind, now)
			}
		}
		must(t, f.trouble(EveryRun, Trouble{}))
		if err := f.trouble("nothing", Trouble{Fail: true}); err == nil {
			t.Errorf("%s took trouble for a run it has no kind for", name)
		}
	}
}

// steady is a fake's answer without the time koto writes in it.
func steady(out string) string {
	return regexp.MustCompile(`"read_at":"[^"]*"`).ReplaceAllString(out, `"read_at":""`)
}

// A hung fake answers nothing until its trouble is taken away or changed,
// while the other fake answers, and ends once the fixture's folder is gone.
func TestHang(t *testing.T) {
	for _, name := range []string{"niwa", "koto"} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "fixture")
			l := created(t, root)
			all := fakes(l)
			f, other := all[name], all[map[string]string{"niwa": "koto", "koto": "niwa"}[name]]
			calm := run(l, f.path, f.runs[0].args, answerLimit)
			start := func() chan ran {
				done := make(chan ran, 1)
				go func() { done <- run(l, f.path, f.runs[0].args, answerLimit) }()
				return done
			}
			stillHangs := func(done chan ran) {
				t.Helper()
				select {
				case r := <-done:
					t.Fatalf("a hung run ended: %+v", r)
				case <-time.After(500 * time.Millisecond):
				}
			}

			must(t, f.trouble(f.runs[0].kind, Trouble{Hang: true}))
			if r := run(l, f.path, f.runs[0].args, 300*time.Millisecond); !r.cut || r.out != "" {
				t.Errorf("a hung run cut short: %+v", r)
			}
			done := start()
			stillHangs(done)
			if r := run(l, other.path, other.runs[0].args, answerLimit); r.cut || r.out == "" {
				t.Errorf("with %s hung, the other fake: %+v", name, r)
			}
			must(t, f.trouble(f.runs[0].kind, Trouble{}))
			if r := <-done; r.cut || r.code != calm.code || steady(r.out) != steady(calm.out) {
				t.Errorf("a run that hung for a while answered %+v, want %+v", r, calm)
			}

			must(t, f.trouble(f.runs[0].kind, Trouble{Hang: true}))
			done = start()
			stillHangs(done)
			must(t, f.trouble(f.runs[0].kind, Trouble{Fail: true}))
			if r := <-done; r.cut || r.code != 1 {
				t.Errorf("a hung run set to fail: %+v", r)
			}

			must(t, f.trouble(f.runs[0].kind, Trouble{Hang: true}))
			done = start()
			stillHangs(done)
			// The run may log its end while the folder goes, which fails the
			// removal, so the folder is removed again once the run is over.
			_ = os.RemoveAll(root)
			if r := <-done; r.cut {
				t.Error("a hung run outlived the fixture's folder")
			}
			must(t, os.RemoveAll(root))
		})
	}
}

func TestRunsByKind(t *testing.T) {
	l := created(t, t.TempDir())
	for name, f := range fakes(l) {
		counts := map[string]func() (map[string]int, error){"niwa": l.NiwaRuns, "koto": l.KotoRuns}[name]
		if none, err := counts(); err != nil || len(none) != 0 {
			t.Errorf("%s has run %v before any run (%v)", name, none, err)
		}
		want := map[string]int{"other": 1}
		run(l, f.path, []string{"help"}, answerLimit)
		for i, r := range f.runs {
			// The number of runs differs by kind, so one counted as another
			// shows. A run that fails counts too.
			for n := range i%3 + 1 {
				if n == 1 {
					must(t, f.trouble(r.kind, Trouble{Fail: true}))
				}
				run(l, f.path, r.args, answerLimit)
				want[r.kind]++
			}
			must(t, f.trouble(r.kind, Trouble{}))
		}
		if got, err := counts(); err != nil || !maps.Equal(got, want) {
			t.Errorf("%s's runs are %v, want %v (%v)", name, got, want, err)
		}
	}
}

// Every mode answer of the fixture's koto has the fields of koto's recorded
// one, and in read_at the time it was given: later than the run's start by
// as long as it was made to wait, and later in each renewal than in the one
// before.
func TestModeAnswersSayWhenTheyWereRead(t *testing.T) {
	l := created(t, t.TempDir())
	must(t, l.OpenAnchor(SessionID, 1))
	koto := filepath.Join(l.KotoDir, "koto")
	launched := KotoMode{Record: LaunchedAuto(time.Now())}
	leased := KotoMode{Record: launched.Record, Leases: []ModeLease{LeaseUntil("bunki:0123456789abcdef", time.Now().Add(2*time.Minute))}}
	const wait = 200 * time.Millisecond

	var last time.Time
	ask := func(name string, args []string) {
		t.Helper()
		out, call := runFake(t, koto, "/", "", l.KotoLog(), args...)
		recorded, err := os.ReadFile(filepath.Join(recordedStore(t), "answers", name+".json"))
		must(t, err)
		if got, want := fileShape([]byte(out)), fileShape(recorded); got != want {
			t.Errorf("%s: the fixture's koto answers\n%s\nand koto\n%s", name, got, want)
		}
		var answer struct {
			ReadAt time.Time `json:"read_at"`
		}
		must(t, json.Unmarshal([]byte(out), &answer))
		// read_at is cut to the millisecond.
		if early := call.At.Add(wait - time.Millisecond); answer.ReadAt.Before(early) || answer.ReadAt.After(call.End) {
			t.Errorf("%s was read at %s, want between %s and %s", name, answer.ReadAt, early, call.End)
		}
		if !answer.ReadAt.After(last) {
			t.Errorf("%s was read at %s, no later than the answer before it", name, answer.ReadAt)
		}
		last = answer.ReadAt
	}
	must(t, l.TroubleKoto(EveryRun, Trouble{Late: wait}))
	must(t, l.SetKotoMode(SessionID, 1, KotoMode{}))
	ask("mode-none", ModeArgs(SessionID))
	must(t, l.SetKotoMode(SessionID, 1, launched))
	ask("mode-launch", launchArgs)
	ask("mode-get", ModeArgs(SessionID))
	must(t, l.SetKotoMode(SessionID, 1, leased))
	ask("lease-take", LeaseArgs(l.Workspace))
	ask("lease-renew", LeaseArgs(l.Workspace))
	ask("lease-renew", LeaseArgs(l.Workspace))
	must(t, l.SetKotoMode(SessionID, 1, launched))
	ask("lease-release", ReleaseArgs(l.Workspace))
	must(t, l.SetKotoMode(SessionID, 1, KotoMode{Record: setByHand("interactive")}))
	ask("mode-hand", ModeArgs(SessionID))

	// The answers the other suites set say it too.
	must(t, SetModeAt(l.KotoDir, SessionID, NeedsReply{Stdout: ModeNotInteractive}))
	out, call := runFake(t, koto, "/", "", l.KotoLog(), ModeArgs(SessionID)...)
	var answer struct {
		ReadAt time.Time `json:"read_at"`
	}
	must(t, json.Unmarshal([]byte(out), &answer))
	if answer.ReadAt.Before(call.At) || answer.ReadAt.After(call.End) {
		t.Errorf("ModeNotInteractive was read at %s", answer.ReadAt)
	}
}

// The mode file holds the lease as koto's answer gives it. The recorded
// store's leases were released before it was kept, so the recorded answer is
// what the file is held to.
func TestModeFileHoldsTheLease(t *testing.T) {
	l := Layout{Home: t.TempDir()}
	lease := LeaseUntil("bunki:0123456789abcdef", time.Now())
	must(t, l.WriteKotoMode(recordedA, 1, KotoMode{Record: LaunchedAuto(time.Now()), Leases: []ModeLease{lease}}))
	var file, answer struct {
		Record any `json:"record"`
		Leases any `json:"leases"`
	}
	readJSON(t, l.ContextFile(AnchorName(recordedA, 1), ModeKey), &file)
	readJSON(t, filepath.Join(recordedStore(t), "answers", "lease-take.json"), &answer)
	if got, want := shapeOf("", file.Leases), shapeOf("", answer.Leases); got != want {
		t.Errorf("the mode file's leases are %s, and koto's %s", got, want)
	}
	if got, want := shapeOf("", file.Record), shapeOf("", answer.Record); got != want {
		t.Errorf("the mode file's record is %s, and koto's %s", got, want)
	}
}
