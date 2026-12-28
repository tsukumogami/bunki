package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/shown"
	"github.com/tsukumogami/bunki/core/internal/spelling"
)

// starter is a fake niwa for starting tasks. A dispatch waits on block when
// it's set, after closing entered.
type starter struct {
	mu         sync.Mutex
	workspaces []niwarun.Workspace
	wsErr      error
	answer     niwarun.Answer
	warnings   niwarun.Warnings
	dispatches []niwarun.DispatchRequest
	dirs       []string
	entered    chan struct{}
	block      chan struct{}
	listings   int
}

func (s *starter) Workspaces(context.Context) ([]niwarun.Workspace, error) {
	s.mu.Lock()
	s.listings++
	s.mu.Unlock()
	return s.workspaces, s.wsErr
}

func (s *starter) Dispatch(_ context.Context, dir string, req niwarun.DispatchRequest) niwarun.StartAnswer {
	s.mu.Lock()
	s.dispatches = append(s.dispatches, req)
	s.dirs = append(s.dirs, dir)
	s.mu.Unlock()
	if s.block != nil {
		close(s.entered)
		<-s.block
	}
	return niwarun.StartAnswer{Answer: s.answer, Warnings: s.warnings}
}

func startServer(st *starter, version niwarun.Version) *Server {
	srv := testServer(nil, &source{}, &conversations{}, nil)
	srv.SetStarting(Starting{Niwa: st, Version: version, HarnessHome: ""})
	return srv
}

func postStart(t *testing.T, srv *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	return send(t, srv.Handler(), "POST", "/api/tasks", body, map[string]string{"Origin": "http://" + addr})
}

func decodeStart(t *testing.T, rec *httptest.ResponseRecorder) StartResult {
	t.Helper()
	var res StartResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); rec.Code != 200 || err != nil {
		t.Fatalf("start = %d %s", rec.Code, rec.Body.String())
	}
	return res
}

func TestWorkspacesStates(t *testing.T) {
	ok := []niwarun.Workspace{{Name: "w", Root: "/w"}}
	for _, c := range []struct {
		what     string
		st       *starter
		version  niwarun.Version
		state    string
		sentence string
		rows     int
	}{
		{"ready", &starter{workspaces: ok}, niwarun.VersionReady, StateReady, "", 1},
		{"none", &starter{workspaces: []niwarun.Workspace{}}, niwarun.VersionReady, StateNone, NoWorkspaceSentence, 0},
		{"unreadable", &starter{wsErr: niwarun.ErrUnreadable}, niwarun.VersionReady, StateUnreadable, WorkspacesUnreadable, 0},
		{"gone since start", &starter{wsErr: niwarun.ErrNotFound}, niwarun.VersionReady, StateMissing, NiwaMissingSentence, 0},
		{"missing", &starter{workspaces: ok}, niwarun.VersionMissing, StateMissing, NiwaMissingSentence, 0},
		{"too old", &starter{workspaces: ok}, niwarun.VersionTooOld, StateTooOld, NiwaTooOldSentence, 0},
	} {
		t.Run(c.what, func(t *testing.T) {
			rec := get(t, startServer(c.st, c.version).Handler(), "GET", "/api/workspaces", nil)
			var doc Workspaces
			if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != 200 || err != nil {
				t.Fatalf("workspaces = %d %s", rec.Code, rec.Body.String())
			}
			if doc.Schema != "bunki.workspaces/v1" || doc.State != c.state || doc.Sentence != c.sentence || len(doc.Workspaces) != c.rows {
				t.Fatalf("workspaces = %+v, want state %s, sentence %q, %d rows", doc, c.state, c.sentence, c.rows)
			}
		})
	}
}

func TestRunAsWithoutARecordIsPlainOnly(t *testing.T) {
	rec := get(t, startServer(&starter{}, niwarun.VersionReady).Handler(), "GET", "/api/run-as", nil)
	var doc RunAsList
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != 200 || err != nil {
		t.Fatalf("run-as = %d %s", rec.Code, rec.Body.String())
	}
	if len(doc.Options) != 1 || doc.Options[0] != (RunAs{ID: "plain", Label: "Plain request"}) {
		t.Fatalf("run-as = %+v, want Plain request only", doc.Options)
	}
}

// Each run-as option says, always and as a boolean, whether a session run that
// way opens a pull request.
func TestRunAsSaysWhichKindsOpenAPullRequest(t *testing.T) {
	home := t.TempDir()
	install := filepath.Join(home, "shirabe")
	for _, name := range []string{"explore", "scope", "work-on", "work-on-later"} {
		dir := filepath.Join(install, "skills", name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("# skill\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	record, err := json.Marshal(map[string]any{"version": 2, "plugins": map[string]any{
		"shirabe@shirabe": []map[string]string{{"scope": "user", "version": "1.0.0", "installPath": install}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "plugins"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "plugins", "installed_plugins.json"), record, 0o600); err != nil {
		t.Fatal(err)
	}
	srv := testServer(nil, &source{}, &conversations{}, nil)
	srv.SetStarting(Starting{Niwa: &starter{}, Version: niwarun.VersionReady, HarnessHome: home})
	rec := get(t, srv.Handler(), "GET", "/api/run-as", nil)
	var doc struct {
		Options []map[string]any `json:"options"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != 200 || err != nil {
		t.Fatalf("run-as = %d %s", rec.Code, rec.Body.String())
	}
	want := map[string]bool{"plain": false, "shirabe:explore": false, "shirabe:scope": true, "shirabe:work-on": true, "shirabe:work-on-later": false}
	if len(doc.Options) != len(want) {
		t.Fatalf("run-as = %v, want %d options", doc.Options, len(want))
	}
	for _, o := range doc.Options {
		id, _ := o["id"].(string)
		opens, isBool := o["opensPullRequest"].(bool)
		if expected, listed := want[id]; !listed || !isBool || opens != expected {
			t.Errorf("option %v, want opensPullRequest %v", o, want[id])
		}
	}
}

func TestASecondStartIsRefusedWhileOneRuns(t *testing.T) {
	st := &starter{
		workspaces: []niwarun.Workspace{{Name: "w", Root: "/w"}},
		answer:     niwarun.Answer{Outcome: niwarun.Started, ID: "d1"},
		entered:    make(chan struct{}),
		block:      make(chan struct{}),
	}
	srv := startServer(st, niwarun.VersionReady)
	body := `{"workspace":"/w","run_as":"plain","text":"fix it"}`
	first := make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- postStart(t, srv, body) }()
	<-st.entered

	res := decodeStart(t, postStart(t, srv, body))
	if res.Result != "refused" || res.Sentence != "bunki is already starting a session." {
		t.Fatalf("the second start got %+v", res)
	}
	close(st.block)
	if res := decodeStart(t, <-first); res.Result != "started" || res.ID != "d1" {
		t.Fatalf("the first start got %+v", res)
	}
	if len(st.dispatches) != 1 || st.dirs[0] != "/w" {
		t.Fatalf("dispatches %d in %q, want one in /w", len(st.dispatches), st.dirs)
	}
	// Once the first is done, another may start.
	st.block = nil
	if res := decodeStart(t, postStart(t, srv, body)); res.Result != "started" {
		t.Fatalf("a start after the first got %+v", res)
	}
}

func TestStartRefusesBadRequestsWithoutDispatching(t *testing.T) {
	st := &starter{workspaces: []niwarun.Workspace{{Name: "w", Root: "/w"}}, answer: niwarun.Answer{Outcome: niwarun.Started}}
	srv := startServer(st, niwarun.VersionReady)
	for _, body := range []string{
		`not json`,
		`{"workspace":"/w","run_as":"plain","text":"   "}`,
		`{"workspace":"/w","run_as":"plain","text":"x","name":"-bad"}`,
		`{"workspace":"/w","run_as":"shirabe:work-on","text":"x"}`,
		`{"workspace":"/w","run_as":"","text":"x"}`,
	} {
		if rec := postStart(t, srv, body); rec.Code != 400 {
			t.Errorf("%s got %d, want 400", body, rec.Code)
		}
	}
	if res := decodeStart(t, postStart(t, srv, `{"workspace":"/other","run_as":"plain","text":"x"}`)); res.Result != "refused" || res.Sentence != WorkspaceGoneSentence {
		t.Errorf("an unlisted workspace got %+v", res)
	}
	st.wsErr = errors.New("boom")
	if res := decodeStart(t, postStart(t, srv, `{"workspace":"/w","run_as":"plain","text":"x"}`)); res.Result != "unreadable" {
		t.Errorf("an unreadable workspace list got %+v", res)
	}
	if len(st.dispatches) != 0 {
		t.Fatalf("%d dispatches ran", len(st.dispatches))
	}
}

func TestStartAnswersNiwasRefusal(t *testing.T) {
	st := &starter{
		workspaces: []niwarun.Workspace{{Name: "w", Root: "/w"}},
		answer:     niwarun.Answer{Outcome: niwarun.Refused, Reason: "made-up", Detail: "<b>x</b>"},
	}
	res := decodeStart(t, postStart(t, startServer(st, niwarun.VersionReady), `{"workspace":"/w","run_as":"plain","text":"x"}`))
	if res.Result != "refused" || res.Sentence != "niwa refused this request (reason: `made-up`)." || res.Detail != "<b>x</b>" {
		t.Fatalf("refusal = %+v", res)
	}
	st.answer = niwarun.Answer{Outcome: niwarun.Unreadable}
	res = decodeStart(t, postStart(t, startServer(st, niwarun.VersionReady), `{"workspace":"/w","run_as":"plain","text":"x"}`))
	if res.Result != "unreadable" || res.Sentence != UnreadableSentence {
		t.Fatalf("unreadable = %+v", res)
	}
}

func TestSkillPrompt(t *testing.T) {
	skill, err := niwarun.NewSkill("shirabe", "work-on")
	if err != nil {
		t.Fatal(err)
	}
	if got := SkillPrompt(skill, "fix it\nmore\n"); got != "/shirabe:work-on fix it\nmore\n" {
		t.Fatalf("SkillPrompt = %q", got)
	}
}

// A start's warnings reach the page as plain text, and a start without any
// answers as it did before there were warnings.
func TestStartCarriesNiwasWarnings(t *testing.T) {
	const body = `{"workspace":"/w","run_as":"plain","text":"x"}`
	st := &starter{
		workspaces: []niwarun.Workspace{{Name: "w", Root: "/w"}},
		answer:     niwarun.Answer{Outcome: niwarun.Started, ID: "d1"},
	}
	rec := postStart(t, startServer(st, niwarun.VersionReady), body)
	if got, want := strings.TrimSpace(rec.Body.String()), `{"result":"started","declined":[],"id":"d1"}`; got != want {
		t.Fatalf("a start with no warnings answers %s, want %s", got, want)
	}

	st.warnings = niwarun.Warnings{
		Lines:   []string{"niwa: warning: <b>x</b> \x1b[31mred \u202eback", "niwa: warning: " + strings.Repeat("\x01", 900)},
		LeftOut: 2,
	}
	res := decodeStart(t, postStart(t, startServer(st, niwarun.VersionReady), body))
	if len(res.Warnings) != 2 || res.WarningsLeftOut != 2 {
		t.Fatalf("start = %+v, want two warnings and two left out", res)
	}
	if want := `niwa: warning: <b>x</b> \u001b[31mred \u202eback`; res.Warnings[0] != want {
		t.Fatalf("warning = %q, want %q", res.Warnings[0], want)
	}
	if long := res.Warnings[1]; !strings.HasSuffix(long, "…") || len([]rune(long)) > shown.MaxText+1 {
		t.Fatalf("a long escaped warning came back as %d characters ending %q", len([]rune(long)), long[len(long)-8:])
	}
}

// A start whose warnings were cut short says so, also when none was read, and
// runs one dispatch only.
func TestStartSaysItsWarningsWereCutShort(t *testing.T) {
	st := &starter{
		workspaces: []niwarun.Workspace{{Name: "w", Root: "/w"}},
		answer:     niwarun.Answer{Outcome: niwarun.Started, ID: "d1"},
		warnings:   niwarun.Warnings{CutShort: true},
	}
	rec := postStart(t, startServer(st, niwarun.VersionReady), `{"workspace":"/w","run_as":"plain","text":"x"}`)
	if got, want := strings.TrimSpace(rec.Body.String()), `{"result":"started","declined":[],"id":"d1","warnings_cut_short":true}`; got != want {
		t.Fatalf("a start with its warnings cut short answers %s, want %s", got, want)
	}
	if len(st.dispatches) != 1 {
		t.Fatalf("%d dispatches, want 1", len(st.dispatches))
	}
}

// versionReader is a version reading that counts how often it was doubted.
type versionReader struct {
	niwarun.Version
	doubts int
	fresh  int
}

func (v *versionReader) Doubt() { v.doubts++ }

func (v *versionReader) ReadFresh() niwarun.Version {
	v.fresh++
	return v.Version
}

// A niwa call that fails as another version's would puts the version reading
// in doubt, and nothing is run a second time because of it.
func TestAFailedNiwaCallPutsTheVersionInDoubt(t *testing.T) {
	ok := []niwarun.Workspace{{Name: "w", Root: "/w"}}
	const body = `{"workspace":"/w","run_as":"plain","text":"x"}`
	get := func(t *testing.T, srv *Server) {
		if rec := send(t, srv.Handler(), "GET", "/api/workspaces", "", nil); rec.Code != 200 {
			t.Fatalf("workspaces = %d %s", rec.Code, rec.Body.String())
		}
	}
	start := func(t *testing.T, srv *Server) { decodeStart(t, postStart(t, srv, body)) }
	for _, c := range []struct {
		what                         string
		st                           *starter
		ask                          func(*testing.T, *Server)
		doubts, listings, dispatches int
	}{
		{"a listing", &starter{workspaces: ok}, get, 0, 1, 0},
		{"a listing that can't be read", &starter{wsErr: niwarun.ErrUnreadable}, get, 1, 1, 0},
		{"a niwa that's gone", &starter{wsErr: niwarun.ErrNotFound}, get, 0, 1, 0},
		{"a start", &starter{workspaces: ok, answer: niwarun.Answer{Outcome: niwarun.Started}}, start, 0, 1, 1},
		{"a start whose listing can't be read", &starter{wsErr: niwarun.ErrUnreadable}, start, 1, 1, 0},
		{"a start niwa doesn't take the words of", &starter{workspaces: ok, answer: niwarun.Answer{Outcome: niwarun.Refused, Reason: niwarun.ReasonUsage}}, start, 1, 1, 1},
		{"a start refused for the disk", &starter{workspaces: ok, answer: niwarun.Answer{Outcome: niwarun.Refused, Reason: "disk-floor"}}, start, 0, 1, 1},
	} {
		t.Run(c.what, func(t *testing.T) {
			v := &versionReader{Version: niwarun.VersionReady}
			srv := testServer(nil, &source{}, &conversations{}, nil)
			srv.SetStarting(Starting{Niwa: c.st, Version: v})
			c.ask(t, srv)
			if v.doubts != c.doubts || c.st.listings != c.listings || len(c.st.dispatches) != c.dispatches {
				t.Fatalf("%d doubts, %d listings, %d dispatches, want %d, %d, %d",
					v.doubts, c.st.listings, len(c.st.dispatches), c.doubts, c.listings, c.dispatches)
			}
		})
	}
}

// A niwa that gave the version probe no answer in time isn't asked for the
// workspaces too, which would hold the page as long again.
func TestANiwaThatGaveNoAnswerReadsUnreadable(t *testing.T) {
	st := &starter{}
	srv := startServer(st, niwarun.VersionUnread)
	rec := send(t, srv.Handler(), "GET", "/api/workspaces", "", nil)
	if !strings.Contains(rec.Body.String(), `"state":"unreadable"`) || !strings.Contains(rec.Body.String(), NiwaNoAnswer) || st.listings != 0 {
		t.Fatalf("workspaces = %s after %d listings, want unreadable, saying niwa didn't answer, after none", rec.Body.String(), st.listings)
	}
}

// changingVersion gives its readings in turn, the last one again and again.
type changingVersion struct{ readings []niwarun.Version }

func (v *changingVersion) Read() niwarun.Version {
	r := v.readings[0]
	if len(v.readings) > 1 {
		v.readings = v.readings[1:]
	}
	return r
}

func (*changingVersion) Doubt() {}

func (v *changingVersion) ReadFresh() niwarun.Version { return v.Read() }

// A make or a retry refused for the version isn't run by itself once a new
// reading says niwa is ready, and one asked for then runs once, whatever
// comes of it.
func TestAMakeAndARetryRunOnce(t *testing.T) {
	for _, failure := range []error{nil, errors.New("no record")} {
		m := &maker{err: failure, retryErr: failure}
		srv := makeServer(m, niwarun.VersionReady)
		srv.starting.Version = &changingVersion{readings: []niwarun.Version{niwarun.VersionTooOld, niwarun.VersionTooOld, niwarun.VersionReady}}
		body := goodMake(t)
		makeOne := func() { postMake(t, srv, body) }
		retryOne := func() {
			send(t, srv.Handler(), "POST", "/api/makes/0123456789abcdef/retry", `{"repo":"r"}`, acting)
		}
		makeOne()
		retryOne()
		if len(m.reqs) != 0 || len(m.retries) != 0 {
			t.Fatalf("with %v: %d makes and %d retries while niwa is too old, want none", failure, len(m.reqs), len(m.retries))
		}
		makeOne()
		retryOne()
		if len(m.reqs) != 1 || len(m.retries) != 1 {
			t.Fatalf("with %v: %d makes and %d retries, want one of each", failure, len(m.reqs), len(m.retries))
		}
	}
}

// The sentences for a niwa that's too old, or whose version can't be read, name
// the version needed, and those two and the one for a missing niwa give the
// app's own install command.
func TestNiwaSentencesSayHowToGetIt(t *testing.T) {
	app, err := os.ReadFile("../../../desktop/src/shared/toolcheck.ts")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`INSTALL_COMMANDS[^}]*?\bniwa: "([^"]+)"`).FindSubmatch(app)
	if m == nil {
		t.Fatal("no install command for niwa in toolcheck.ts")
	}
	if want := "bunki can't find niwa. To install or update it, run this in a terminal: " + string(m[1]); NiwaMissingSentence != want {
		t.Errorf("with niwa missing the sentence is %q, want %q", NiwaMissingSentence, want)
	}
	for _, s := range []string{NiwaTooOldSentence, NiwaUnknownSentence} {
		if !strings.Contains(s, "bunki needs niwa v"+niwarun.MinimumVersion+" or later. ") || !strings.HasSuffix(s, "run this in a terminal: "+string(m[1])) {
			t.Errorf("%q doesn't name the version needed and end with the app's command %q", s, m[1])
		}
	}
}

// linkedStarter is a starter whose niwa lists one workspace, registered through
// link, which is settled as niwarun.Workspaces does it. later, when it's set, is
// what happens between niwa's answer and the caller having it.
type linkedStarter struct {
	*starter
	folders *spelling.Settler
	link    string
	later   func()
}

func (s linkedStarter) Workspaces(context.Context) ([]niwarun.Workspace, error) {
	reading := s.folders.Read()
	defer reading.End()
	found := []niwarun.Workspace{{Name: "w", Root: reading.Listed([]string{s.link})[0].Folder}}
	if s.later != nil {
		s.later()
	}
	return found, nil
}

// linkedFolder makes a folder and a link to it, and returns both, the folder
// with every link in it resolved.
func linkedFolder(t *testing.T) (folder, link string) {
	t.Helper()
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link = filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(folder, link); err != nil {
		t.Fatal(err)
	}
	return folder, link
}

// slowFolders is a Settler whose disk answers no look before the channel is
// closed.
func slowFolders() (*spelling.Settler, chan struct{}) {
	folders, answers := spelling.New(), make(chan struct{})
	folders.Resolve = func(path string) (string, error) {
		<-answers
		return filepath.EvalSymlinks(path)
	}
	return folders, answers
}

func startIn(t *testing.T, srv *Server, workspace string) StartResult {
	t.Helper()
	return decodeStart(t, postStart(t, srv, `{"workspace":`+strconv.Quote(workspace)+`,"run_as":"plain","text":"fix it"}`))
}

// A disk that doesn't answer the first look at a link leaves its workspace
// listed by the link. A form opened then still names it that way once bunki
// knows the folder, and its start is taken, in the folder.
func TestStartNamesTheWorkspaceByItsLink(t *testing.T) {
	folder, link := linkedFolder(t)
	synctest.Test(t, func(t *testing.T) {
		folders, answers := slowFolders()
		st := linkedStarter{starter: &starter{answer: niwarun.Answer{Outcome: niwarun.Started, ID: "d1"}}, folders: folders, link: link}
		srv := startServer(st.starter, niwarun.VersionReady)
		srv.SetStarting(Starting{Niwa: st, Version: niwarun.VersionReady})
		srv.SetFolders(folders)
		root := func() string {
			t.Helper()
			var doc Workspaces
			rec := get(t, srv.Handler(), "GET", "/api/workspaces", nil)
			if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || len(doc.Workspaces) != 1 {
				t.Fatalf("workspaces = %d %s, want one", rec.Code, rec.Body.String())
			}
			return doc.Workspaces[0].Root
		}

		chosen := root()
		if chosen != link {
			t.Fatalf("while the disk doesn't answer, the workspace is given as %s, want the link %s", chosen, link)
		}
		close(answers)
		synctest.Wait()
		if now := root(); now != folder {
			t.Fatalf("once the disk answers, the workspace is given as %s, want the folder %s", now, folder)
		}

		if res := startIn(t, srv, chosen); res.Result != "started" {
			t.Errorf("a start in %s = %+v, want started", chosen, res)
		}
		// A folder niwa doesn't list is refused, a link or not.
		other := link + "-other"
		if err := os.Symlink(filepath.Dir(link), other); err != nil {
			t.Fatal(err)
		}
		for _, unlisted := range []string{other, filepath.Dir(link)} {
			if res := startIn(t, srv, unlisted); res.Result != "refused" || res.Sentence != WorkspaceGoneSentence {
				t.Errorf("a start in %s, which niwa doesn't list, = %+v, want refused", unlisted, res)
			}
		}
		if !slices.Equal(st.dirs, []string{folder}) {
			t.Errorf("niwa started sessions in %q, want one in %s", st.dirs, folder)
		}
	})
}

// While a start waits for niwa's list the disk may answer, and another window's
// reading of the list end first. The start's own list then still names the
// workspace by its link, and the page may have either spelling.
func TestStartWhileAnotherListLearnsTheFolder(t *testing.T) {
	folder, link := linkedFolder(t)
	for _, c := range []struct{ what, sent string }{{"the link", link}, {"the folder", folder}} {
		t.Run(c.what, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				folders, answers := slowFolders()
				st := linkedStarter{starter: &starter{answer: niwarun.Answer{Outcome: niwarun.Started, ID: "d1"}}, folders: folders, link: link}
				st.later = func() {
					close(answers)
					synctest.Wait()
					other := folders.Read()
					defer other.End()
					if got := other.Listed([]string{link})[0].Folder; got != folder {
						t.Fatalf("the other window's list names the workspace by %s, want the folder %s", got, folder)
					}
				}
				srv := startServer(st.starter, niwarun.VersionReady)
				srv.SetStarting(Starting{Niwa: st, Version: niwarun.VersionReady})
				srv.SetFolders(folders)
				if res := startIn(t, srv, c.sent); res.Result != "started" || len(st.dirs) != 1 {
					t.Errorf("a start in %s = %+v, from %q, want one started", c.sent, res, st.dirs)
				}
			})
		})
	}
}
