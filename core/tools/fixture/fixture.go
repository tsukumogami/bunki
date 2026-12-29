// Package fixture lays out the files the end-to-end test and the
// sentinel-home check run bunki-core against: a home directory, a harness
// home holding one session's record, its live process's status record and
// an installed-plugins record listing shirabe with a work-on skill, a
// workspace with one instance, a directory holding a fake niwa that reports that session and that workspace,
// answers the version probe as the lowest niwa bunki takes does, and starts a task, and a
// directory holding a fake koto that lists one running workflow in the
// instance. signs.go writes, when a test asks, the files niwa, koto and the
// harness change as a session moves, and gives either fake trouble.
//
// It's test tooling. It writes files and runs the go command, so nothing in
// bunki-core may import it, which the dependency allowlist checks.
package fixture

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// The session the fake niwa reports and the record describes.
const (
	SessionID  = "7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b"
	DispatchID = "dispatch-fix-report"
	TaskName   = "fix-report-export"
	Request    = "Fix the flaky report export and add a test that covers <b>empty</b> reports."

	// WorkspaceName is the workspace's registered name.
	WorkspaceName = "fixture"
	// StartedID is the dispatch id of the task the fake niwa starts.
	StartedID = "5b0e7f9c-1d2e-4f3a-8b4c-5d6e7f8a9b0c"
	// ShirabeVersion is the installed shirabe the plugins record lists.
	ShirabeVersion = "0.66.0"
	// FixturePID is the process id of the session's live process record.
	FixturePID = 4100
	// LineageGoneParent is the session the workspace's lineage record names
	// as the fixture session's parent. niwa doesn't list it.
	LineageGoneParent = "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"
)

// Layout is where Create put things.
type Layout struct {
	Root       string // the directory everything is under
	Home       string // HOME for bunki-core
	ClaudeHome string // CLAUDE_CONFIG_DIR for bunki-core
	Workspace  string // the workspace root the listing names
	Instance   string // the session's instance directory
	NiwaDir    string // holds the fake niwa; PATH's first entry
	KotoDir    string // holds the fake koto; PATH's second entry, when a test gives it
}

// The workflow the fake koto lists as running in the instance, the one row
// its answer holds that bunki-core keeps.
const (
	StepRunID        = "scope-report-export"
	StepRunState     = "hop_prd"
	StepLastActivity = "2026-12-13T14:27:37.960Z"
)

// KotoList is the fake koto's answer to `session list --execution-dir
// <instance>`, in koto's shape: the running root workflow bunki-core shows,
// beside a child of it, an anchor and a finished workflow it leaves out.
// The fixture writes no steps. answer, so the fake koto refuses `session
// list --steps --execution-dir <instance>` as koto 0.51.0 does, and every
// steps read runs both shapes.
const KotoList = `{"sessions":[` +
	`{"id":"` + StepRunID + `","state":"` + StepRunState + `","status":"running","kind":"workflow","parent_workflow":null,"finished_at":"` + StepLastActivity + `"},` +
	`{"id":"` + StepRunID + `.prd","state":"draft","status":"running","kind":"workflow","parent_workflow":"` + StepRunID + `","finished_at":"2026-12-13T14:28:00Z"},` +
	`{"id":"anchor-1","state":"held","status":"running","kind":"anchor","parent_workflow":null,"finished_at":"2026-12-13T14:29:00Z"},` +
	`{"id":"older-run","state":"done","status":"done","kind":"workflow","parent_workflow":null,"finished_at":"2026-12-13T14:30:00Z"}` +
	`],"excluded_remote_only":0}`

// The one open need the fake koto's needs answer holds waiting on the
// person, raised by the fixture session's own anchor.
const (
	NeedIdentity = "anchor-" + SessionID + "/202612130001"
	NeedQuestion = "Ship the report?"
	NeedAge      = 95
)

// NeedsAnswer is the fake koto's answer to `decisions open --person owner
// --at anchor-<session> --format v1`, in koto's shape: the open need
// bunki-core keeps, beside a settled one and one waiting on a session that
// it leaves out, with the anchor covered and nothing unread.
var NeedsAnswer = needsAnswer(true, true)

// NeedsCleared is NeedsAnswer once the person has answered the open need:
// the same tree, with the need gone and the other two items as they were.
var NeedsCleared = needsAnswer(false, true)

// NeedsOwnTree is NeedsAnswer as a koto released before it read an
// anchor's whole family answers it: the same items with no covered, which
// bunki-core reads as ok with family_unread set.
var NeedsOwnTree = needsAnswer(true, false)

// NeedsStoreUnreadable is koto's v1 refusal, printed with exit 3, when it
// can't read its decision store.
const NeedsStoreUnreadable = `{"v":1,"error":{"code":"store_unreadable","message":"the decision store can't be read"}}`

// NeedContent is what the fake koto holds beside the open need's question, in
// the form its raiser writes it: what's needed, the background, a command,
// two possible answers and what waits, with a key bunki-core doesn't read.
const NeedContent = `{"v":1,"needed":"Approve the report before it ships","label":"Report approval",` +
	`"question":"The report is ready.\n\nNobody has read the last page.\n\nShip the report?",` +
	`"context":"The report is ready.","problem":"Nobody has read the last page.","ask":"Ship the report?",` +
	`"command":"open report.pdf","options":[{"label":"Ship","reason":"It's due today."},{"label":"Hold","description":"Send it tomorrow."}],` +
	`"waiting":["The release"]}`

func needsAnswer(open, covered bool) string {
	tail := `],"unread":[],"limits":[]}`
	if covered {
		tail = `],"unread":[],"limits":[],"covered":["anchor-` + SessionID + `"]}`
	}
	items := ""
	if open {
		items = `{"identity":"` + NeedIdentity + `","question":"` + NeedQuestion + `","need_kind":"ask","options":[{"label":"Ship","meaning":"confirmed"},{"label":"Hold","meaning":"declined"}],` +
			`"raised_by":"anchor-` + SessionID + `","machine":"fixture","age_seconds":` + strconv.Itoa(NeedAge) + `,"waiting_on":"person:owner","kind":"open","raiser_ended":false,"key":null,"links":[],"anomalies":[]},`
	}
	return `{"v":1,"items":[` + items +
		`{"identity":"anchor-` + SessionID + `/202612120001","question":"Earlier?","need_kind":"ask","options":[],` +
		`"raised_by":"anchor-` + SessionID + `","machine":"fixture","age_seconds":900,"waiting_on":"person:owner","kind":"settled","raiser_ended":false,"key":null,"links":[],"anomalies":[]},` +
		`{"identity":"anchor-` + SessionID + `/202612130002","question":"Child?","need_kind":"ask","options":[],` +
		`"raised_by":"anchor-` + SessionID + `","machine":"fixture","age_seconds":10,"waiting_on":"session:anchor-` + SessionID + `.child","kind":"open","raiser_ended":false,"key":null,"links":[],"anomalies":[]}` +
		tail
}

// NeedsRaisedBy is koto's v1 ok needs answer under anchor holding one open
// ask waiting on the person for each of raisers, raised by it, in order:
// the answer that names raisers the raiser route may then read by name.
func NeedsRaisedBy(anchor string, raisers ...string) string {
	var items []string
	for i, r := range raisers {
		items = append(items, `{"identity":"`+anchor+`/2026121400`+fmt.Sprintf("%02d", i+1)+`","question":"Ship it?","need_kind":"ask","options":[],`+
			`"raised_by":"`+r+`","machine":"fixture","age_seconds":`+strconv.Itoa(60+i)+`,"waiting_on":"person:owner","kind":"open","raiser_ended":false,"key":null,"links":[],"anomalies":[]}`)
	}
	return `{"v":1,"items":[` + strings.Join(items, ",") + `],"unread":[],"limits":[],"covered":["` + anchor + `"]}`
}

// LeaseAnswer is the fake koto's answer to `session mode lease <session>
// --holder <holder> --for 120` and to its --release: an answer object,
// which bunki-core reads as the lease held, or as released. It isn't koto's
// v1 answer, so the fake adds no read_at to it; SetKotoMode sets one that is.
const LeaseAnswer = `{"session":"` + SessionID + `","mode":"interactive"}`

// SetLease makes every `session mode` command the fake koto in dir runs,
// the lease's take and its release, answer r from now on, through its
// session.mode.-prefixed files.
func SetLease(dir string, r NeedsReply) error {
	return writeReply(dir, "session.mode.", r)
}

// LaunchAnswer is the fake koto's answer to `session mode launch <session>
// --mode auto --by person --at <time> --label dispatch`: an answer object,
// the session now in auto mode. Like LeaseAnswer it isn't koto's v1 answer
// and gets no read_at.
const LaunchAnswer = `{"session":"` + SessionID + `","mode":"auto"}`

// SetLaunch makes every `session mode launch` the fake koto in dir runs
// answer r from now on, through its launch.-prefixed files.
func SetLaunch(dir string, r NeedsReply) error {
	return writeReply(dir, "launch.", r)
}

// NeedsReply is one answer of the fake koto's needs read: what it prints,
// the code it exits with and the seconds it waits first.
type NeedsReply struct {
	Stdout string
	Exit   int
	Sleep  float64
}

// SetNeeds makes every needs read the fake koto in dir runs answer r from
// now on, through its needs.-prefixed files.
func SetNeeds(dir string, r NeedsReply) error {
	return writeReply(dir, "needs.", r)
}

// SetNeedsAt makes the fake koto in dir answer the needs read of anchor
// with r from now on, from a folder of the anchor's own, needs-at/<anchor>.
func SetNeedsAt(dir, anchor string, r NeedsReply) error {
	own := filepath.Join(dir, "needs-at", anchor)
	if filepath.Base(anchor) != anchor || anchor == "" || anchor[0] == '.' {
		return fmt.Errorf("%q can't name a folder", anchor)
	}
	if err := os.MkdirAll(own, 0o700); err != nil {
		return err
	}
	return writeReply(own, "", r)
}

// writeReply writes r's files under prefix in dir, each through a
// temporary file and a rename so a koto run never reads one half written,
// and removes a file r leaves at its default.
func writeReply(dir, prefix string, r NeedsReply) error {
	files := map[string]string{"stdout.txt": "", "exit.txt": "", "sleep.txt": ""}
	if r.Stdout != "" {
		files["stdout.txt"] = r.Stdout + "\n"
	}
	if r.Exit != 0 {
		files["exit.txt"] = strconv.Itoa(r.Exit) + "\n"
	}
	if r.Sleep != 0 {
		files["sleep.txt"] = strconv.FormatFloat(r.Sleep, 'f', -1, 64) + "\n"
	}
	for name, content := range files {
		path := filepath.Join(dir, prefix+name)
		if content == "" {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
			continue
		}
		tmp := path + ".new"
		if err := os.WriteFile(tmp, []byte(content), 0o600); err != nil {
			return err
		}
		if err := os.Rename(tmp, path); err != nil {
			return err
		}
	}
	return nil
}

// SetContentAt makes the fake koto in dir answer the content read of the need
// identity with r from now on, from a folder of the need's own, content-at/
// and the identity with its slash written as a plus sign.
func SetContentAt(dir, identity string, r NeedsReply) error {
	key := strings.ReplaceAll(identity, "/", "+")
	if key == "" || key[0] == '.' {
		return fmt.Errorf("%q can't name a folder", identity)
	}
	own := filepath.Join(dir, "content-at", key)
	if err := os.MkdirAll(own, 0o700); err != nil {
		return err
	}
	return writeReply(own, "", r)
}

// ContentArgs are koto's arguments for the content read of the need identity.
func ContentArgs(identity string) []string {
	return []string{"decisions", "content", "read", "--", identity}
}

// HistoryOpen is koto's answer to `decisions history` for the fixture's open need,
// and AnswerTaken its answer to `decisions answer` once an answer is recorded.
const (
	HistoryOpen = `{"v":1,"identity":"` + NeedIdentity + `","question":"` + NeedQuestion + `","status":"open","open":true,"addressee":{"typed":true,"kind":"person","handle":"owner"},"answer":null,"unread":[]}`
	AnswerTaken = `{"v":1,"question":"` + NeedIdentity + `","status":"in-effect","settled_by":"person-program","program":"bunki"}`
)

// SetHistory makes every read of what stands on a question that the fake koto in
// dir runs answer r from now on.
func SetHistory(dir string, r NeedsReply) error { return writeReply(dir, "history.", r) }

// SetAnswer makes every answer to a question the fake koto in dir is given end as
// r from now on.
func SetAnswer(dir string, r NeedsReply) error { return writeReply(dir, "answer.", r) }

// HistoryArgs are koto's arguments for the read of what stands on the need
// identity.
func HistoryArgs(identity string) []string {
	return []string{"decisions", "history", "--", identity}
}

// AnswerArgs are koto's arguments for a person's answer to the need identity with
// the option label.
func AnswerArgs(identity, label string) []string {
	name, digits, _ := strings.Cut(identity, "/")
	return []string{"decisions", "answer", "--program", "bunki", "--by", "person:owner", "--option=" + label, "--", name, digits}
}

// storeSettings are the made-up store settings of the fixture's instance.
var storeSettings = map[string]string{
	"KOTO_SESSION_BACKEND":          "cloud",
	"KOTO_SESSION_CLOUD_ENDPOINT":   "https://store.invalid",
	"KOTO_SESSION_CLOUD_BUCKET":     "fixture-bucket",
	"KOTO_SESSION_CLOUD_REGION":     "fixture-region",
	"KOTO_SESSION_CLOUD_ACCESS_KEY": "fixture-access",
	"KOTO_SESSION_CLOUD_SECRET_KEY": "fixture-secret",
}

// StoreEnv is storeSettings as koto's answer gets them, sorted.
func StoreEnv() []string {
	var env []string
	for name, value := range storeSettings {
		env = append(env, name+"="+value)
	}
	slices.Sort(env)
	return env
}

// writeStoreSettings writes the settings file of the fixture's instance, as niwa
// leaves one: only its owner may read it.
func (l Layout) writeStoreSettings() error {
	data, err := json.Marshal(map[string]any{"env": storeSettings})
	if err != nil {
		return err
	}
	dir := filepath.Join(l.Instance, ".claude")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "settings.json"), data, 0o600)
}

// WithoutContentReads is calls less every content read. Those run in the
// background, apart from the reads a request makes, so they may land between
// any two others: a test of the others counts and orders these.
func WithoutContentReads(calls []Call) []Call {
	return slices.DeleteFunc(slices.Clone(calls), isContentRead)
}

func isContentRead(c Call) bool {
	return len(c.Args) == 5 && slices.Equal(c.Args[:4], ContentArgs("")[:4])
}

// NeedsArgs are koto's arguments for the fixture session's needs read.
func NeedsArgs() []string {
	return []string{"decisions", "open", "--person", "owner", "--at", "anchor-" + SessionID, "--format", "v1"}
}

// WaitChecks is koto's v1 wait read of the fixture session stopped on an
// armed checks wait: build and lint, neither settled, with the activity
// hook seen and no open need.
const WaitChecks = `{"v":1,"session":"anchor-` + SessionID + `","armed":true,"reason":"koto",` +
	`"wait":{"id":"w1","source":"koto","recorded_at":"2026-12-17T20:40:00Z",` +
	`"activity_hook":"seen","items":[{"kind":"checks","checks":["build","lint"],"met":"unknown"}],"ended_at":null},` +
	`"needs":[]}`

// WaitChecksHost is WaitChecks recorded with --ended-by-host: koto writes
// the activity hook as host, which reads as seen does.
const WaitChecksHost = `{"v":1,"session":"anchor-` + SessionID + `","armed":true,"reason":"koto",` +
	`"wait":{"id":"w1","source":"koto","recorded_at":"2026-12-17T20:40:00Z",` +
	`"activity_hook":"host","items":[{"kind":"checks","checks":["build","lint"],"met":"unknown"}],"ended_at":null},` +
	`"needs":[]}`

// NoWait is koto's v1 wait read of session, a koto name, stopped with no
// wait recorded: unarmed, nothing declared, no wait and no needs.
func NoWait(session string) string {
	return `{"v":1,"session":"` + session + `","armed":false,"reason":"none-declared","wait":null,"needs":[]}`
}

// WaitOn is koto's v1 wait read of session, a koto name, armed on a checks
// wait for deploy (the activity hook seen), and, when need isn't empty,
// holding up on that open need of its own: koto lists it among the
// session's needs as blocking.
func WaitOn(session, need string) string {
	needs := `[]`
	if need != "" {
		needs = `[{"identity":"` + need + `","need_kind":"ask","blocking":true}]`
	}
	return `{"v":1,"session":"` + session + `","armed":true,"reason":"koto",` +
		`"wait":{"id":"w-` + session + `","source":"koto","recorded_at":"2026-12-18T09:00:00Z",` +
		`"activity_hook":"seen","items":[{"kind":"checks","checks":["deploy"],"met":"unknown"}],"ended_at":null},` +
		`"needs":` + needs + `}`
}

// SetWait makes every wait read the fake koto in dir runs answer r from now
// on, through its wait.-prefixed files.
func SetWait(dir string, r NeedsReply) error {
	return writeReply(dir, "wait.", r)
}

// SetWaitAt makes the fake koto in dir answer the wait read of harness
// session id with r from now on, from a folder of the session's own,
// wait-at/<id>.
func SetWaitAt(dir, id string, r NeedsReply) error {
	if filepath.Base(id) != id || id == "" || id[0] == '.' {
		return fmt.Errorf("%q can't name a folder", id)
	}
	own := filepath.Join(dir, "wait-at", id)
	if err := os.MkdirAll(own, 0o700); err != nil {
		return err
	}
	return writeReply(own, "", r)
}

// WaitArgs are koto's arguments for the wait read of harness session id.
func WaitArgs(id string) []string {
	return []string{"wait", "show", "--harness-session", id, "--format", "v1"}
}

// SetRaiserWaitAt makes the fake koto in dir answer the by-name wait read
// of the session koto names name, a need's raiser, with r from now on, from
// wait-at/<name>: the fake koto reads both wait forms from the same
// folders, keyed by the value each form gives koto.
func SetRaiserWaitAt(dir, name string, r NeedsReply) error {
	return SetWaitAt(dir, name, r)
}

// RaiserWaitArgs are koto's arguments for the by-name wait read of the
// session koto names name.
func RaiserWaitArgs(name string) []string {
	return []string{"wait", "show", name, "--format", "v1"}
}

// The fake koto's mode read answers: koto 0.56.0's `session mode get` for
// a session it counts as interactive (here because it holds no mode for
// it) and for one it doesn't, and the usage refusal of a koto without the
// command. The fake adds read_at as it prints them; SetKotoMode in signs.go
// gives a mode answer with every field koto writes.
const (
	ModeInteractive    = `{"v":1,"session":"anchor-` + SessionID + `","interactive":true,"because":"no-record"}`
	ModeNotInteractive = `{"v":1,"session":"anchor-` + SessionID + `","interactive":false,"because":"record"}`
)

// ModeFailing is the reply of a koto without the mode read: nothing printed
// and exit 2.
var ModeFailing = NeedsReply{Exit: 2}

// SetMode makes every mode read the fake koto in dir runs answer r from now
// on, through its mode.-prefixed files.
func SetMode(dir string, r NeedsReply) error {
	return writeReply(dir, "mode.", r)
}

// SetModeInteractive, SetModeNotInteractive and SetModeFailing make every
// mode read answer interactive, not interactive, or as a koto without the
// mode read does.
func SetModeInteractive(dir string) error {
	return SetMode(dir, NeedsReply{Stdout: ModeInteractive})
}

// SetModeNotInteractive: see SetModeInteractive.
func SetModeNotInteractive(dir string) error {
	return SetMode(dir, NeedsReply{Stdout: ModeNotInteractive})
}

// SetModeFailing: see SetModeInteractive.
func SetModeFailing(dir string) error {
	return SetMode(dir, ModeFailing)
}

// SetModeAt makes the fake koto in dir answer the mode read of harness
// session id with r from now on, from a folder of the session's own,
// mode-at/<id>.
func SetModeAt(dir, id string, r NeedsReply) error {
	if filepath.Base(id) != id || id == "" || id[0] == '.' {
		return fmt.Errorf("%q can't name a folder", id)
	}
	own := filepath.Join(dir, "mode-at", id)
	if err := os.MkdirAll(own, 0o700); err != nil {
		return err
	}
	return writeReply(own, "", r)
}

// ModeArgs are koto's arguments for the mode read of harness session id.
func ModeArgs(id string) []string {
	return []string{"session", "mode", "get", id}
}

// Path is the PATH that finds both fakes, niwa's folder first.
func (l Layout) Path() string { return l.NiwaDir + string(os.PathListSeparator) + l.KotoDir }

// Watched names the directories bunki-core must leave untouched, keyed by a
// short label for reports.
func (l Layout) Watched() map[string]string {
	return map[string]string{
		"home":        l.Home,
		"claude-home": l.ClaudeHome,
		"workspace":   l.Workspace,
	}
}

// RepoRoot finds the module root by walking up from the working directory.
func RepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no go.mod above the working directory")
		}
		dir = parent
	}
}

// Create lays the fixture out under root and builds the fake niwa into it. The
// layout names root with its links resolved, as niwa and bunki name a workspace:
// macOS's own temporary folder is under a link.
func Create(root string) (Layout, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return Layout{}, err
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return Layout{}, err
	}
	l := Layout{
		Root:       root,
		Home:       filepath.Join(root, "home"),
		ClaudeHome: filepath.Join(root, "claude-home"),
		Workspace:  filepath.Join(root, "workspace"),
		NiwaDir:    filepath.Join(root, "bin"),
		KotoDir:    filepath.Join(root, "koto-bin"),
	}
	l.Instance = filepath.Join(l.Workspace, "inst-1")
	for _, dir := range []string{l.Home, l.ClaudeHome, l.Instance, l.NiwaDir, l.KotoDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return l, err
		}
	}
	if err := os.WriteFile(filepath.Join(l.Home, ".profile"), []byte("# fixture home\n"), 0o600); err != nil {
		return l, err
	}
	if err := os.WriteFile(filepath.Join(l.Instance, "README.md"), []byte("fixture instance\n"), 0o600); err != nil {
		return l, err
	}

	repo, err := RepoRoot()
	if err != nil {
		return l, err
	}
	record, err := os.ReadFile(filepath.Join(repo, "testdata", "harness", "record.jsonl"))
	if err != nil {
		return l, err
	}
	path := transcript.RecordPath(l.ClaudeHome, l.Instance, SessionID)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return l, err
	}
	if err := os.WriteFile(path, record, 0o600); err != nil {
		return l, err
	}

	listing, err := json.Marshal(sessionList(l))
	if err != nil {
		return l, err
	}
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "stdout.txt"), append(listing, '\n'), 0o600); err != nil {
		return l, err
	}
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "exit.txt"), []byte("0\n"), 0o600); err != nil {
		return l, err
	}

	answers := map[string]string{
		"retask.stdout.txt":    RetaskDelivered,
		"workspace.stdout.txt": WorkspaceList(l.Workspace),
		"version.txt":          NiwaVersion,
		"dispatch.stdout.txt":  DispatchStarted(l),
		// niwa removes the gone session and refuses to remove the fixture's
		// running one.
		"cleanup." + RemovedSessionID + ".stdout.txt": CleanupRemoved,
		"cleanup." + RefusedRemovalID + ".stdout.txt": CleanupRefused,
		"cleanup." + RefusedRemovalID + ".exit.txt":   "1",
	}
	stream, err := MakeStream()
	if err != nil {
		return l, err
	}
	// A make prints the recorded stream at once; a test that needs pauses
	// writes workspace.make.pauses.txt.
	if err := os.WriteFile(filepath.Join(l.NiwaDir, "workspace.make.stdout.txt"), stream, 0o600); err != nil {
		return l, err
	}
	for name, body := range answers {
		if err := os.WriteFile(filepath.Join(l.NiwaDir, name), []byte(body+"\n"), 0o600); err != nil {
			return l, err
		}
	}
	// The workspace's lineage record names the fixture session as started by
	// a session niwa no longer lists, so the listing reads and holds no link.
	if err := SetLineage(l.NiwaDir, l.Workspace, LineageAnswer{Stdout: LineageList(LineageEntry{Session: SessionID, Parent: LineageGoneParent})}); err != nil {
		return l, err
	}
	if err := installShirabe(l.ClaudeHome); err != nil {
		return l, err
	}
	// The session's process is live and idle, so reading the task list reads
	// a per-process record and the transcript's last turn-bearing line.
	if err := ProcessRecord(l.ClaudeHome, FixturePID, SessionID, "idle", nil); err != nil {
		return l, err
	}

	if err := BuildFakeNiwa(filepath.Join(l.NiwaDir, "niwa")); err != nil {
		return l, err
	}
	// The fake koto is the fake niwa under koto's name, in its own folder
	// with its own answers, logging to koto-calls.log.
	if err := os.WriteFile(filepath.Join(l.KotoDir, "stdout.txt"), []byte(KotoList+"\n"), 0o600); err != nil {
		return l, err
	}
	if err := os.WriteFile(filepath.Join(l.KotoDir, "needs.stdout.txt"), []byte(NeedsAnswer+"\n"), 0o600); err != nil {
		return l, err
	}
	if err := SetContentAt(l.KotoDir, NeedIdentity, NeedsReply{Stdout: NeedContent}); err != nil {
		return l, err
	}
	if err := SetHistory(l.KotoDir, NeedsReply{Stdout: HistoryOpen}); err != nil {
		return l, err
	}
	if err := SetAnswer(l.KotoDir, NeedsReply{Stdout: AnswerTaken}); err != nil {
		return l, err
	}
	if err := l.writeStoreSettings(); err != nil {
		return l, err
	}
	if err := SetLease(l.KotoDir, NeedsReply{Stdout: LeaseAnswer}); err != nil {
		return l, err
	}
	if err := SetLaunch(l.KotoDir, NeedsReply{Stdout: LaunchAnswer}); err != nil {
		return l, err
	}
	if err := BuildFakeNiwa(filepath.Join(l.KotoDir, "koto")); err != nil {
		return l, err
	}
	return l, nil
}

// BuildFakeNiwa builds core/tools/fakeniwa to the executable at path. The
// fake reads stdout.txt, stderr.txt and exit.txt from beside path.
func BuildFakeNiwa(path string) error {
	repo, err := RepoRoot()
	if err != nil {
		return err
	}
	build := exec.Command("go", "build", "-o", path, "./core/tools/fakeniwa")
	build.Dir = repo
	if out, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("building the fake niwa: %v\n%s", err, out)
	}
	return nil
}

// DataDir is the data directory the sentinel and the end-to-end test give
// bunki-core: under Root, outside every watched directory.
func (l Layout) DataDir() string { return filepath.Join(l.Root, "data") }

// MadeFolder is the folder the scripted make makes its workspace in: under
// Root, outside every watched directory.
func (l Layout) MadeFolder() string { return filepath.Join(l.Root, MakeWorkspaceName) }

// CallsLog is where the fake niwa logs each call.
func (l Layout) CallsLog() string { return filepath.Join(l.NiwaDir, "calls.log") }

// KotoLog is where the fake koto logs each call.
func (l Layout) KotoLog() string { return filepath.Join(l.KotoDir, "koto-calls.log") }

// RetaskDelivered is what the fixture's fake niwa prints for retask: a
// delivery with nothing declined.
const RetaskDelivered = `{"schema":"niwa.retask/v1","session":{"id":"` + SessionID + `"},"stopped_first":false,"open_ask":false,"declined":[],"names_lost":false}`

// The sessions the fixture's niwa answers a cleanup for: the gone session,
// which it removes, and the fixture's own running session, which it refuses
// to remove. A cleanup of any other id prints nothing, which bunki-core reads
// as unreadable.
const (
	RemovedSessionID = GoneSessionID
	RefusedRemovalID = SessionID
)

// CleanupRemoved is niwa's answer to a cleanup that removed its session.
const CleanupRemoved = `{"schema":"niwa.cleanup/v1","target":"` + RemovedSessionID + `","records":[{"kind":"claude-session","outcome":"already-gone"},{"kind":"instance","outcome":"removed"}]}`

// CleanupRefused is niwa's answer to a cleanup of a session that's still
// running.
const CleanupRefused = `{"schema":"niwa.refusal/v1","request":{},"reason":"session-running","detail":"session ` + RefusedRemovalID + ` is running"}`

// Answers to `niwa --version`, as niwa words them: from the lowest niwa bunki
// takes, from one that's too old, and from a development build, whose version
// bunki can't read.
const (
	NiwaVersion    = "niwa version " + niwarun.MinimumVersion
	OldNiwaVersion = "niwa version 0.70.0"
	DevNiwaVersion = "niwa version dev-1a2b3c4"
)

// SetNiwaVersion has the fake niwa answer `niwa --version` with answer.
func (l Layout) SetNiwaVersion(answer string) error {
	return os.WriteFile(filepath.Join(l.NiwaDir, "version.txt"), []byte(answer+"\n"), 0o600)
}

// WorkspaceList is the niwa.workspace.list/v1 document listing root, in state
// ok, under WorkspaceName.
func WorkspaceList(root string) string {
	doc, _ := json.Marshal(map[string]any{
		"schema": "niwa.workspace.list/v1",
		"workspaces": []map[string]any{
			{"name": WorkspaceName, "root": root, "state": "ok", "instances": 1, "repos": 1},
		},
	})
	return string(doc)
}

// DispatchStarted is the niwa.dispatch/v1 document for the task the fake
// niwa starts.
func DispatchStarted(l Layout) string {
	doc, _ := json.Marshal(map[string]any{
		"schema": "niwa.dispatch/v1",
		"session": map[string]any{
			"dispatch_id":    StartedID,
			"session_id":     "c4d5e6f7-0a1b-4c2d-9e3f-4a5b6c7d8e9f",
			"instance_name":  "inst-2",
			"instance_path":  filepath.Join(l.Workspace, "inst-2"),
			"workspace_root": l.Workspace,
			"agent":          "claude",
		},
	})
	return string(doc)
}

// installShirabe writes an installed-plugins record under the harness home
// listing one user-scope shirabe whose install holds a work-on skill, and the
// user settings that enable it, as Claude Code writes them for a user-scope
// install, so every workspace's sessions load it.
func installShirabe(claudeHome string) error {
	install := filepath.Join(claudeHome, "plugins", "cache", "shirabe", "shirabe", ShirabeVersion)
	skill := filepath.Join(install, "skills", "work-on")
	if err := os.MkdirAll(skill, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: work-on\n---\n"), 0o600); err != nil {
		return err
	}
	record, err := json.Marshal(map[string]any{
		"version": 2,
		"plugins": map[string]any{
			"shirabe@shirabe": []map[string]any{
				{"scope": "user", "version": ShirabeVersion, "installPath": install},
			},
		},
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(claudeHome, "plugins", "installed_plugins.json"), record, 0o600); err != nil {
		return err
	}
	settings, err := json.Marshal(map[string]any{"enabledPlugins": map[string]bool{"shirabe@shirabe": true}})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(claudeHome, "settings.json"), settings, 0o600)
}

// RetaskBusy is niwa's refusal of a retask to a session still in its turn.
const RetaskBusy = `{"schema":"niwa.refusal/v1","command":"retask","reason":"busy","detail":"the session is in a turn"}`

// TurnEnded is the transcript line the harness writes when a turn ends.
const TurnEnded = `{"type":"system","subtype":"turn_duration","sessionId":"` + SessionID + `","durationMs":2100}`

// EndTurn makes the fixture session's turn end: its transcript's last line
// is a turn_duration line and its process record is idle.
func EndTurn(l Layout) error {
	f, err := os.OpenFile(transcript.RecordPath(l.ClaudeHome, l.Instance, SessionID), os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(TurnEnded + "\n"); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return ProcessRecord(l.ClaudeHome, FixturePID, SessionID, "idle", nil)
}

// Call is one logged run of the fake niwa. Stdin is what it read from its
// standard input, given `--environment -`; At is when the run started. End
// is when a fake koto run ended after answering, and zero for a run that
// was killed first, one still running, and every fake niwa run. Kind is one
// of the Run constants, or "other".
type Call struct {
	Args  []string  `json:"args"`
	Kind  string    `json:"kind"`
	Env   []string  `json:"env"`
	Dir   string    `json:"dir"`
	Stdin string    `json:"stdin"`
	Pid   int       `json:"pid"`
	At    time.Time `json:"at"`
	End   time.Time `json:"end"`
}

// Ended reports whether the run logged its end, and how long it took.
func (c Call) Ended() (time.Duration, bool) {
	if c.End.IsZero() {
		return 0, false
	}
	return c.End.Sub(c.At), true
}

// LongItemText is the text of item i (counted from 1) of a conversation
// WriteLongConversation wrote with n items: "Item 0001 of 0500", with
// "(prompt)" or "(closing)" after it.
func LongItemText(i, n int) string {
	kind := "prompt"
	if i%2 == 0 {
		kind = "closing"
	}
	return fmt.Sprintf("Item %04d of %04d (%s)", i, n, kind)
}

// WriteLongConversation replaces the session's record with one that the
// page shows as exactly n conversation items, n even: n/2 turns, each a
// person's prompt followed by the assistant's closing message. Item i reads
// LongItemText(i, n).
func (l Layout) WriteLongConversation(n int) error {
	if n <= 0 || n%2 != 0 {
		return fmt.Errorf("a long conversation needs a positive, even item count, not %d", n)
	}
	type message struct {
		Role    string `json:"role"`
		Content any    `json:"content"`
	}
	type origin struct {
		Kind string `json:"kind"`
	}
	type line struct {
		Type        string  `json:"type"`
		UUID        string  `json:"uuid"`
		ParentUUID  *string `json:"parentUuid"`
		SessionID   string  `json:"sessionId"`
		Timestamp   string  `json:"timestamp"`
		IsSidechain bool    `json:"isSidechain"`
		Origin      *origin `json:"origin,omitempty"`
		Message     message `json:"message"`
	}
	start := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	var out []byte
	var parent *string
	for i := 1; i <= n; i++ {
		rec := line{
			UUID:       fmt.Sprintf("b0000000-0000-4000-8000-%012d", i),
			ParentUUID: parent,
			SessionID:  SessionID,
			Timestamp:  start.Add(time.Duration(i) * time.Second).Format("2006-01-02T15:04:05.000Z"),
		}
		if i%2 == 1 {
			rec.Type = "user"
			rec.Origin = &origin{Kind: "human"}
			rec.Message = message{Role: "user", Content: LongItemText(i, n)}
		} else {
			rec.Type = "assistant"
			rec.Message = message{Role: "assistant", Content: []map[string]string{{"type": "text", "text": LongItemText(i, n)}}}
		}
		b, err := json.Marshal(rec)
		if err != nil {
			return err
		}
		out = append(append(out, b...), '\n')
		id := rec.UUID
		parent = &id
	}
	path := transcript.RecordPath(l.ClaudeHome, l.Instance, SessionID)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, out, 0o600)
}

// Hang makes the fake niwa wait secs seconds before it answers any run but
// `niwa --version`; a RunProbe trouble makes that one wait.
func (l Layout) Hang(secs int) error {
	return os.WriteFile(filepath.Join(l.NiwaDir, "sleep.txt"), []byte(fmt.Sprintf("%d\n", secs)), 0o600)
}

// HangOn makes the fake niwa wait secs seconds before it answers a run of
// subcommand sub, such as dispatch or retask, and no other.
func (l Layout) HangOn(sub string, secs int) error {
	return os.WriteFile(filepath.Join(l.NiwaDir, sub+".sleep.txt"), []byte(fmt.Sprintf("%d\n", secs)), 0o600)
}

// sessionList is the niwa.session.list/v1 document reporting the fixture's
// one session.
func sessionList(l Layout) any {
	type session struct {
		DispatchID    string `json:"dispatch_id"`
		SessionID     string `json:"session_id"`
		ShortID       string `json:"short_id"`
		SessionName   string `json:"session_name"`
		InstanceName  string `json:"instance_name"`
		InstancePath  string `json:"instance_path"`
		WorkspaceRoot string `json:"workspace_root"`
		Agent         string `json:"agent"`
	}
	type row struct {
		Session     session `json:"session"`
		Exists      string  `json:"exists"`
		HasInstance bool    `json:"has_instance"`
		Created     string  `json:"created"`
	}
	type workspace struct {
		Root  string   `json:"root"`
		Names []string `json:"names"`
		State string   `json:"state"`
	}
	return struct {
		Schema     string      `json:"schema"`
		Workspaces []workspace `json:"workspaces"`
		Sessions   []row       `json:"sessions"`
	}{
		Schema:     "niwa.session.list/v1",
		Workspaces: []workspace{{Root: l.Workspace, Names: []string{"fixture"}, State: "ok"}},
		Sessions: []row{{
			Session: session{
				DispatchID:    DispatchID,
				SessionID:     SessionID,
				ShortID:       SessionID[:8],
				SessionName:   TaskName,
				InstanceName:  "inst-1",
				InstancePath:  l.Instance,
				WorkspaceRoot: l.Workspace,
				Agent:         "claude",
			},
			Exists:      "yes",
			HasInstance: true,
			Created:     "2026-11-30T10:00:00Z",
		}},
	}
}

// ProcessRecord writes the harness's per-process status record for process
// pid under claudeHome, as a live process keeps it in sessions/<pid>.json:
// the session it runs, its status (busy, idle, waiting or shell), what it
// waits for, and a few of the other fields the harness writes, which bunki
// ignores.
func ProcessRecord(claudeHome string, pid int, sessionID, status string, waitingFor any) error {
	dir := filepath.Join(claudeHome, "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	rec, err := processRecordBytes(pid, sessionID, status, waitingFor)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.json", pid)), rec, 0o600)
}

// processRecordPath is where the fixture's harness home keeps process pid's
// record.
func (l Layout) processRecordPath(pid int) string {
	return filepath.Join(l.ClaudeHome, "sessions", fmt.Sprintf("%d.json", pid))
}

// processRecordBytes is the record ProcessRecord writes.
func processRecordBytes(pid int, sessionID, status string, waitingFor any) ([]byte, error) {
	return json.Marshal(processRecord(pid, sessionID, status, waitingFor))
}

func processRecord(pid int, sessionID, status string, waitingFor any) map[string]any {
	return map[string]any{
		"pid":        pid,
		"sessionId":  sessionID,
		"status":     status,
		"waitingFor": waitingFor,
		"cwd":        "/somewhere",
		"kind":       "interactive",
		"startedAt":  1_800_000_000_000,
		"version":    "2.1.0",
	}
}

// Listed is one session a SessionListing reports.
type Listed struct {
	SessionID, Name, InstancePath string
	// DispatchID is left out when empty.
	DispatchID string
	// Exists is niwa's answer: yes, no or unknown.
	Exists string
	// WorkspaceRoot is the workspace the session is in; empty means the
	// fixture's own.
	WorkspaceRoot string
	// Mode and Activity are the row's members of those names, left out when
	// nil.
	Mode, Activity map[string]any
}

// SessionListing is the niwa.session.list/v1 document reporting sessions,
// each in the fixture's workspace unless it names another and each created a
// minute after the one before.
func SessionListing(l Layout, sessions ...Listed) ([]byte, error) {
	rows := []map[string]any{}
	workspaces := []map[string]any{{"root": l.Workspace, "names": []string{WorkspaceName}, "state": "ok"}}
	seen := map[string]bool{l.Workspace: true}
	for i, s := range sessions {
		root := s.WorkspaceRoot
		if root == "" {
			root = l.Workspace
		}
		if !seen[root] {
			seen[root] = true
			workspaces = append(workspaces, map[string]any{"root": root, "names": []string{filepath.Base(root)}, "state": "ok"})
		}
		row := map[string]any{
			"session": map[string]any{
				"session_id":     s.SessionID,
				"short_id":       s.SessionID[:8],
				"session_name":   s.Name,
				"instance_name":  filepath.Base(s.InstancePath),
				"instance_path":  s.InstancePath,
				"workspace_root": root,
				"agent":          "claude",
			},
			"exists":       s.Exists,
			"has_instance": true,
			"created":      fmt.Sprintf("2026-11-30T10:%02d:00Z", i),
		}
		if s.DispatchID != "" {
			row["session"].(map[string]any)["dispatch_id"] = s.DispatchID
		}
		if s.Mode != nil {
			row["mode"] = s.Mode
		}
		if s.Activity != nil {
			row["activity"] = s.Activity
		}
		rows = append(rows, row)
	}
	return json.Marshal(map[string]any{
		"schema":     "niwa.session.list/v1",
		"workspaces": workspaces,
		"sessions":   rows,
	})
}
