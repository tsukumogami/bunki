// Package makes owns the one background run of `niwa workspace make --json`
// or `niwa workspace retry --json` bunki-core may have at a time. The run
// reads niwa's lines as they arrive, keeps the state the page polls in
// memory, and keeps a record of the make in the data directory
// (core/internal/appdata), so a make bunki didn't see finish never reads as
// finished. A make that ends with a repository not cloned keeps its record
// until a retry clones every repository or the person dismisses it.
package makes

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/wstrust"
)

// Dir is the data directory's subdirectory that holds one record per make.
const Dir = "makes"

// The longest a run may take. Past it bunki ends niwa, and the run reads as
// an answer bunki couldn't read, not as cut off: bunki didn't end, the run
// did.
const (
	MakeLimit  = 60 * time.Minute
	RetryLimit = 30 * time.Minute
)

// The sentences the page shows for bunki's own refusals and for an answer it
// couldn't read.
const (
	BusySentence        = "A workspace is already being made. Wait for it to finish."
	RecordSentence      = "bunki can't keep a record of this make, so it won't start it."
	UnreadableSentence  = "bunki couldn't read niwa's answer. The workspace may be partly made."
	NotFinishedSentence = "niwa made the workspace, but not every repository was cloned."
	NotStartedSentence  = "bunki couldn't start niwa for this make, so nothing was made. Check that the folder's parent exists."

	RetryRecordSentence     = "bunki couldn't save its record of this workspace, so nothing was started."
	RetryNotStartedSentence = "bunki couldn't start niwa for this retry, so nothing was cloned. Check that the workspace's folder exists."
	DismissRecordSentence   = "bunki couldn't remove its record of this workspace."

	// CutOffSentence is a run that ended without niwa's answer because bunki
	// ended: quit while it ran, or found its record still running at start.
	CutOffSentence = "bunki ended before this run finished. The workspace may be partly made."
	// The sentences for what a make the person asked to trust did to the
	// workspace's config (see core/internal/wstrust).
	TrustAddedSentence   = "bunki added [claude] trust_instances = true to this workspace's configuration, so Claude Code trusts each folder niwa makes for a session here."
	TrustPresentSentence = "This workspace's configuration already has a [claude] setting, so bunki left it as it is. If a session here is refused with \"Workspace not trusted\", set trust_instances = true under [claude] in .niwa/workspace.toml in the workspace's folder."
	TrustFailedSentence  = "bunki couldn't turn on trust in this workspace's configuration, so Claude Code may refuse to start a session here. To allow it, add [claude] trust_instances = true to .niwa/workspace.toml in the workspace's folder."
	// The sentences for what a make the person asked to run skills did to
	// the workspace's config: the same write as trust's, so the same three
	// outcomes.
	PluginAddedSentence   = "bunki added shirabe to [claude] plugins in this workspace's configuration, so each session here can run its skills."
	PluginPresentSentence = "This workspace's configuration already has a [claude] setting, so bunki left it as it is and didn't add shirabe. To run skills here, add the installed shirabe to plugins under [claude] in .niwa/workspace.toml in the workspace's folder."
	PluginFailedSentence  = "bunki couldn't add shirabe to this workspace's configuration, so its sessions can't run skills. To allow them, add the installed shirabe to plugins under [claude] in .niwa/workspace.toml in the workspace's folder."
	// FullSentence refuses a make while bunki keeps as many records as it
	// reads.
	FullSentence = "bunki already keeps 100 records of workspaces that aren't finished. Dismiss some before making another."
)

// The reason words bunki gives an ended run that niwa gave none for.
const (
	ReasonNotCloned  = "not-cloned"
	ReasonNotStarted = "not-started"
	// ReasonCutOff is an unreadable run bunki ended itself, or found still
	// running at start.
	ReasonCutOff = "cut-off"
)

// The results of an ended run.
const (
	Finished    = "finished"
	NotFinished = "not-finished"
	Refused     = "refused"
	Unreadable  = "unreadable"
)

// The run kinds a record's running field names.
const (
	KindMake  = "make"
	KindRetry = "retry"
)

// A record's no_retry words. NoRetryInstanceUnknown is set once niwa has
// refused a retry because it has no instance record: no later retry can do
// better. NoRetryNotListed is a make cut off before niwa's repos line, so
// there's no repository name to retry. NoRetryUnreadable is a record bunki
// couldn't read back.
const (
	NoRetryInstanceUnknown = "instance-unknown"
	NoRetryNotListed       = refusal.NoRetryNotListed
	NoRetryUnreadable      = refusal.NoRetryUnreadable
)

// The states of a step and of a repository.
const (
	StepRunning = "running"
	StepDone    = "done"
	StepFailed  = "failed"

	RepoWaiting = "waiting"
	RepoCloning = "cloning"
	RepoCloned  = "cloned"
	RepoFailed  = "failed"
	RepoUnknown = "unknown"
	// RepoNotTried is a repository a retry's answer says it didn't try and
	// that still isn't cloned.
	RepoNotTried = "not-tried"
)

// maxDetail is the most of one niwa detail kept, in bytes, so twenty
// repositories' details can't push a record past what bunki reads back.
const maxDetail = 512

// maxRecord is the most of one record file Load reads, in bytes.
const maxRecord = 256 << 10

// MaxRecords is the most record files Load reads; past it the rest are
// listed as unreadable, and a new make is refused while this many exist.
const MaxRecords = 100

// Errors Start, Retry and Dismiss return.
var (
	ErrBusy = errors.New("a workspace is already being made")
	// ErrStopping comes before ErrBusy: once bunki quits, waiting for a live
	// run to finish doesn't help.
	ErrStopping = errors.New("bunki is quitting")
	ErrRecord   = errors.New("can't write the make's record")
	ErrUnknown  = errors.New("no record has that id")
	ErrRepo     = errors.New("the record doesn't list that repository")
	ErrNoRetry  = errors.New("the record can't be retried")
	ErrCloned   = errors.New("the repository is already cloned")
	ErrFull     = errors.New("bunki keeps as many records as it reads")
)

// Niwa runs the make and the retry. niwarun.Runner is the real one.
type Niwa interface {
	Make(ctx context.Context, grace time.Duration, name niwarun.WorkspaceName, folder niwarun.Folder, repos niwarun.RepoLines) (<-chan niwarun.Line, func() niwarun.StreamResult)
	Retry(ctx context.Context, grace time.Duration, folder niwarun.Folder, instance niwarun.WorkspaceName, repo niwarun.RepoName) (<-chan niwarun.Line, func() niwarun.StreamResult)
}

// Request is one make to start, every part validated. Trust says the
// person asked bunki to turn on niwa's instance trust in the workspace's
// config once the make has written it (see core/internal/wstrust). Skills
// says the person asked bunki to enable the installed shirabe there too,
// and Plugin is its key, the zero Plugin when no shirabe is installed.
type Request struct {
	Name   niwarun.WorkspaceName
	Folder niwarun.Folder
	Repos  niwarun.RepoLines
	Trust  bool
	Skills bool
	Plugin wstrust.Plugin
}

// Step is one of niwa's steps and its state.
type Step struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// Repo is one repository and its state; reason and detail are niwa's, for a
// repository that failed. Sentence is bunki's sentence for a failed
// repository's clone reason; it's filled only on what State serves, never
// written to a record.
type Repo struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Reason   string `json:"reason"`
	Detail   string `json:"detail"`
	Sentence string `json:"sentence,omitempty"`
}

// Run is the make or retry in progress, as the page draws it. Steps and
// Repos are empty, never nil, before niwa's first line of a make; a retry
// starts with the record's repositories. Repo is the repository a retry
// clones. Cleaning says bunki has told niwa to end, at the run's time limit
// or because bunki is quitting, and niwa hasn't ended yet.
type Run struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Folder string `json:"folder"`
	Listed bool   `json:"listed"`
	Repo   string `json:"repo,omitempty"`
	Steps  []Step `json:"steps"`
	Repos  []Repo `json:"repos"`

	Cleaning bool `json:"cleaning,omitempty"`
}

// Last is the answer of the most recent run that ended. It's kept in memory
// until the next run starts, so the page can show a refusal or go back to
// the new-task box after the record is gone. Repos is each repository's
// state at the end, so the page can say which weren't cloned and why; it's
// empty, never nil.
type Last struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Repo     string `json:"repo,omitempty"`
	Result   string `json:"result"`
	Reason   string `json:"reason"`
	Sentence string `json:"sentence"`
	Detail   string `json:"detail"`
	Name     string `json:"name"`
	Folder   string `json:"folder"`
	Repos    []Repo `json:"repos"`
	// Trust is what a make the person asked to trust did to the workspace's
	// config: added, present or failed, or "" when it wasn't asked or the
	// make made no config to write. TrustSentence says it.
	Trust         string `json:"trust,omitempty"`
	TrustSentence string `json:"trust_sentence,omitempty"`
	// Plugin is, the same way, what a make the person asked to run skills
	// did to the config; PluginSentence says it.
	Plugin         string `json:"plugin,omitempty"`
	PluginSentence string `json:"plugin_sentence,omitempty"`
}

// State is what GET /api/makes serves: the run in progress and the last
// ended run's answer, either nil, and every kept record, sorted by id.
type State struct {
	Current *Run
	Last    *Last
	Records []Kept
}

// Kept is one record as the page draws it: a make that hasn't finished,
// with each repository's state, whether a run of it is live (running and
// retry_repo), why it can't be retried, if it can't (no_retry and its
// sentence), and the answer of its last ended run. The repository lines are
// served only for a make cut off before niwa named the repositories, so the
// page can list them. A record bunki couldn't read is served by its file
// name, unreadable, with no_retry unreadable and nothing else.
type Kept struct {
	ID              string   `json:"id"`
	Unreadable      bool     `json:"unreadable,omitempty"`
	File            string   `json:"file,omitempty"`
	Lines           []string `json:"lines,omitempty"`
	Name            string   `json:"name"`
	Folder          string   `json:"folder"`
	Listed          bool     `json:"listed"`
	Repos           []Repo   `json:"repos"`
	Running         string   `json:"running"`
	RetryRepo       string   `json:"retry_repo"`
	NoRetry         string   `json:"no_retry"`
	NoRetrySentence string   `json:"no_retry_sentence"`
	Last            KeptLast `json:"last"`
}

// KeptLast is a kept record's last ended run: its result, reason, bunki's
// sentence for them, niwa's detail and, for a retry, the repository. Trust,
// Plugin and their sentences are as Last's, for the make.
type KeptLast struct {
	Result         string `json:"result"`
	Reason         string `json:"reason"`
	Sentence       string `json:"sentence"`
	Detail         string `json:"detail"`
	Repo           string `json:"repo"`
	Trust          string `json:"trust,omitempty"`
	TrustSentence  string `json:"trust_sentence,omitempty"`
	Plugin         string `json:"plugin,omitempty"`
	PluginSentence string `json:"plugin_sentence,omitempty"`
}

// RecordLast is the ended run's answer as a record keeps it.
type RecordLast struct {
	Result string `json:"result"`
	Reason string `json:"reason"`
	Detail string `json:"detail"`
	Repo   string `json:"repo"`
	Trust  string `json:"trust,omitempty"`
	Plugin string `json:"plugin,omitempty"`
}

// Record is a make's file, makes/<id>.json.
type Record struct {
	V         int        `json:"v"`
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Folder    string     `json:"folder"`
	Lines     []string   `json:"lines"`
	Listed    bool       `json:"listed"`
	Repos     []Repo     `json:"repos"`
	Steps     []Step     `json:"steps"`
	Running   string     `json:"running"`
	RetryRepo string     `json:"retry_repo"`
	NoRetry   string     `json:"no_retry"`
	Last      RecordLast `json:"last"`
	Created   string     `json:"created"`
	Updated   string     `json:"updated"`
}

// Manager holds the run slot. Its zero value isn't usable; use New.
type Manager struct {
	ctx  context.Context
	dir  *appdata.Dir
	niwa Niwa
	now  func() time.Time
	// grace is the longest niwa's process group gets between SIGTERM and
	// SIGKILL when a run is ended; SIGKILL goes sooner once niwa's output
	// ends.
	grace time.Duration

	// mu guards run, records, last and every write of a record, so two
	// requests can't both claim the slot.
	mu   sync.Mutex
	run  *run
	last *Last
	// records holds every record that has a file, by id, the live one
	// included.
	records map[string]*run
	// unread holds the record files Load couldn't read, or didn't read past
	// MaxRecords, by id: the file name.
	unread map[string]string
	group  sync.WaitGroup
	// makeLimit and retryLimit are MakeLimit and RetryLimit; tests shorten
	// them.
	makeLimit, retryLimit time.Duration
}

// run is a record: the make, and the retries of it that follow.
type run struct {
	Run
	lines   []string
	created string
	// wroteLines is set once the record holds the repository lines, at
	// niwa's first progress line.
	wroteLines bool
	// progressed is set at the run's first progress line; a run that ends
	// without one and with niwa never started ran nothing.
	progressed bool
	// running is the record's running field: the kind of the live run, or
	// "" between runs.
	running string
	// told is closed once the live run is told to end: its time limit has
	// passed or bunki is quitting.
	told <-chan struct{}
	// retryRepo is the repository a live retry clones.
	retryRepo string
	// noRetry is why the record can't be retried, or "".
	noRetry string
	// ended is the last run's answer once it has ended, for a record kept
	// after the end.
	ended *RecordLast
	// trust says the person asked for instance trust; only a make's
	// end reads it.
	trust bool
	// skills says the person asked for the installed shirabe, and plugin
	// is its key, the zero Plugin when none is installed; only a make's end
	// reads them.
	skills bool
	plugin wstrust.Plugin
}

// New returns a manager whose runs write their records in dir and run niwa
// under ctx: ending ctx ends a make in progress, and the run reads as cut
// off. A make also ends after MakeLimit and a retry after RetryLimit. An
// ended run's niwa gets SIGTERM, then SIGKILL at most grace later, sooner
// once its output ends; bunki-core passes api.MakeGrace.
func New(ctx context.Context, dir *appdata.Dir, niwa Niwa, grace time.Duration) *Manager {
	return &Manager{
		ctx: ctx, dir: dir, niwa: niwa, now: time.Now, grace: grace, records: map[string]*run{}, unread: map[string]string{},
		makeLimit: MakeLimit, retryLimit: RetryLimit,
	}
}

// idRe is a record id: 16 lowercase hex characters.
var idRe = regexp.MustCompile(`^[0-9a-f]{16}$`)

// Load reads the records under makes/ into the manager and recovers the
// ones bunki didn't see finish. Call it once, before serving. A missing
// makes/ holds no records. Only files named <id>.json count, and at most
// MaxRecords of them are read. A record that can't be read, is over 256 KiB,
// doesn't decode, has an id other than its file name, or whose name,
// folder, lines or repository names don't parse as the routes' validated
// types is kept as unreadable and left as it is, as is every file past
// MaxRecords. A record still saying a make or retry is running was cut off:
// it gets the cut-off rule (see cutOff) and is written back before Load
// returns. A write that fails is returned, and the record still reads as
// cut off until bunki ends.
func (m *Manager) Load() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	names, err := m.dir.List(Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, name := range names {
		id, ok := strings.CutSuffix(name, ".json")
		if !ok || !idRe.MatchString(id) {
			continue
		}
		if len(m.records)+len(m.unread) >= MaxRecords {
			m.unread[id] = name
			continue
		}
		data, err := m.dir.ReadFile(Dir+"/"+name, maxRecord)
		if err != nil {
			m.unread[id] = name
			continue
		}
		r, ok := parseRecord(id, data)
		if !ok {
			m.unread[id] = name
			continue
		}
		m.records[id] = r
		if r.running != "" {
			r.ended = &RecordLast{Result: Unreadable, Reason: ReasonCutOff, Repo: r.retryRepo}
			r.cutOff()
			if err := m.write(r); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// cutOff applies the rule for a run bunki ended before niwa answered,
// whether bunki cancelled it (watch) or bunki itself ended and the run is
// recovered at the next start (Load): nothing runs, every repository still
// waiting or cloning is unknown, and a record niwa never listed the
// repositories of can't be retried. A run niwa ended doesn't get it.
func (r *run) cutOff() {
	r.unknown()
	r.running, r.retryRepo = "", ""
	if !r.Listed && r.noRetry == "" {
		r.noRetry = NoRetryNotListed
	}
}

// parseRecord decodes a record file and checks every value that could reach
// niwa again.
func parseRecord(id string, data []byte) (*run, bool) {
	var rec Record
	if err := json.Unmarshal(data, &rec); err != nil || rec.ID != id {
		return nil, false
	}
	if _, err := niwarun.NewWorkspaceName(rec.Name); err != nil {
		return nil, false
	}
	if _, err := niwarun.NewFolder(rec.Folder); err != nil {
		return nil, false
	}
	if len(rec.Lines) > 0 {
		if _, err := niwarun.NewRepoLines(rec.Lines); err != nil {
			return nil, false
		}
	}
	repos := make([]Repo, 0, len(rec.Repos))
	for _, repo := range rec.Repos {
		if _, err := niwarun.NewRepoName(repo.Name); err != nil {
			return nil, false
		}
		repo.Detail = cut(repo.Detail)
		repo.Sentence = ""
		repos = append(repos, repo)
	}
	steps := []Step{}
	for _, st := range rec.Steps {
		if plain(st.Name) {
			steps = append(steps, st)
		}
	}
	last := rec.Last
	r := &run{
		Run: Run{
			ID: id, Kind: KindMake, Name: rec.Name, Folder: rec.Folder, Listed: rec.Listed,
			Steps: steps, Repos: repos,
		},
		lines:      append([]string{}, rec.Lines...),
		created:    rec.Created,
		wroteLines: true,
		running:    rec.Running,
		retryRepo:  rec.RetryRepo,
		noRetry:    rec.NoRetry,
		ended:      &last,
	}
	return r, true
}

// Start claims the run slot, writes the make's record, starts niwa and
// returns the record's id. It returns ErrStopping or ErrBusy when no run can
// start (free), ErrFull when bunki keeps MaxRecords records and ErrRecord when
// the record can't be written; in each case niwa isn't run.
func (m *Manager) Start(req Request) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.free(); err != nil {
		return "", err
	}
	if len(m.records)+len(m.unread) >= MaxRecords {
		return "", ErrFull
	}
	id, err := newID()
	if err != nil {
		return "", ErrRecord
	}
	r := &run{
		Run: Run{
			ID: id, Kind: KindMake, Name: req.Name.Arg(), Folder: req.Folder.Arg(),
			Steps: []Step{}, Repos: []Repo{},
		},
		lines:   req.Repos.Lines(),
		created: m.stamp(),
		trust:   req.Trust,
		skills:  req.Skills,
		plugin:  req.Plugin,
	}
	if err := m.dir.MakeDir(Dir); err != nil {
		return "", ErrRecord
	}
	// The record is written before niwa starts, without the repository
	// lines: a make niwa refuses before any work never puts them on disk.
	r.running = KindMake
	if err := m.write(r); err != nil {
		return "", ErrRecord
	}
	m.records[id] = r
	m.run = r
	m.last = nil
	runCtx, cancel := context.WithTimeout(m.ctx, m.makeLimit)
	r.told = runCtx.Done()
	lines, wait := m.niwa.Make(runCtx, m.grace, req.Name, req.Folder, req.Repos)
	m.group.Add(1)
	go func() {
		defer m.group.Done()
		defer cancel()
		m.watch(r, lines, wait, runCtx)
	}()
	return id, nil
}

// free is nil when a run can start, ErrStopping once bunki is quitting, and
// ErrBusy while a run holds the slot. So once bunki-core has been told to stop
// and State shows no run, none follows. The caller holds m.mu.
func (m *Manager) free() error {
	if m.ctx.Err() != nil {
		return ErrStopping
	}
	if m.run != nil {
		return ErrBusy
	}
	return nil
}

// Retry claims the run slot for a retry of repo in the record id, writes
// the record with running retry, starts niwa and returns nil. It returns
// ErrStopping or ErrBusy when no run can start (free), ErrUnknown when no
// record has that id, ErrNoRetry when the record can't be retried or couldn't
// be read, ErrRepo when the record doesn't list repo, ErrCloned when repo is
// cloned, and ErrRecord when the record can't be written; in each case niwa isn't run and nothing changes.
func (m *Manager) Retry(id, repo string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.free(); err != nil {
		return err
	}
	if _, ok := m.unread[id]; ok {
		return ErrNoRetry
	}
	r, ok := m.records[id]
	if !ok {
		return ErrUnknown
	}
	// A record no retry can work for refuses every repository, listed or
	// not: a make cut off before niwa listed them has none.
	if r.noRetry != "" {
		return ErrNoRetry
	}
	state, ok := "", false
	for _, rp := range r.Repos {
		if rp.Name == repo {
			state, ok = rp.State, true
			break
		}
	}
	if !ok {
		return ErrRepo
	}
	if state == RepoCloned {
		return ErrCloned
	}
	folder, err := niwarun.NewFolder(r.Folder)
	if err != nil {
		return ErrRecord
	}
	name, err := niwarun.NewWorkspaceName(r.Name)
	if err != nil {
		return ErrRecord
	}
	repoName, err := niwarun.NewRepoName(repo)
	if err != nil {
		return ErrRepo
	}
	// The record says running retry before niwa starts; when it can't, the
	// record and the run stay as they were.
	next := *r
	next.running, next.retryRepo = KindRetry, repo
	if err := m.write(&next); err != nil {
		return ErrRecord
	}
	r.running, r.retryRepo = KindRetry, repo
	r.Kind, r.Repo = KindRetry, repo
	r.Steps = []Step{}
	r.progressed = false
	m.run = r
	m.last = nil
	runCtx, cancel := context.WithTimeout(m.ctx, m.retryLimit)
	r.told = runCtx.Done()
	lines, wait := m.niwa.Retry(runCtx, m.grace, folder, name, repoName)
	m.group.Add(1)
	go func() {
		defer m.group.Done()
		defer cancel()
		m.watch(r, lines, wait, runCtx)
	}()
	return nil
}

// Dismiss removes the record id, a readable one or one bunki couldn't read.
// It returns ErrBusy while any run is live, ErrUnknown when no record has
// that id and ErrRecord when the file can't be removed.
func (m *Manager) Dismiss(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.run != nil {
		return ErrBusy
	}
	if name, ok := m.unread[id]; ok {
		if err := m.dir.Remove(Dir + "/" + name); err != nil {
			return ErrRecord
		}
		delete(m.unread, id)
		return nil
	}
	r, ok := m.records[id]
	if !ok {
		return ErrUnknown
	}
	if err := m.dir.Remove(r.file()); err != nil {
		return ErrRecord
	}
	delete(m.records, id)
	return nil
}

// State returns a copy of the run in progress, the last ended run and every
// kept record, each failed repository with its clone sentence.
func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := State{Records: []Kept{}}
	if m.run != nil {
		cur := m.run.Run
		cur.Steps = append([]Step{}, cur.Steps...)
		cur.Repos = withSentences(cur.Repos)
		select {
		case <-m.run.told:
			cur.Cleaning = true
		default:
		}
		st.Current = &cur
	}
	if m.last != nil {
		last := *m.last
		last.Repos = withSentences(last.Repos)
		st.Last = &last
	}
	for _, r := range m.records {
		st.Records = append(st.Records, r.kept())
	}
	for id, name := range m.unread {
		st.Records = append(st.Records, Kept{
			ID: id, Unreadable: true, File: name, Repos: []Repo{},
			NoRetry: NoRetryUnreadable, NoRetrySentence: refusal.NoRetrySentence(NoRetryUnreadable),
		})
	}
	slices.SortFunc(st.Records, func(a, b Kept) int { return strings.Compare(a.ID, b.ID) })
	return st
}

// kept is r as State serves it.
func (r *run) kept() Kept {
	k := Kept{
		ID: r.ID, Name: r.Name, Folder: r.Folder, Listed: r.Listed,
		Repos: withSentences(r.Repos), Running: r.running, RetryRepo: r.retryRepo,
		NoRetry: r.noRetry,
	}
	if r.noRetry != "" {
		k.NoRetrySentence = refusal.NoRetrySentence(r.noRetry)
	}
	if r.noRetry == NoRetryNotListed && len(r.Repos) == 0 && len(r.lines) > 0 {
		k.Lines = append([]string{}, r.lines...)
	}
	if r.ended != nil {
		e := r.ended
		k.Last = KeptLast{
			Result: e.Result, Reason: e.Reason, Detail: e.Detail, Repo: e.Repo, Sentence: lastSentence(e),
			Trust: e.Trust, TrustSentence: trustSentence(e.Trust),
			Plugin: e.Plugin, PluginSentence: pluginSentence(e.Plugin),
		}
	}
	return k
}

// lastSentence is the sentence for a kept record's last ended run. A make's
// refusal deletes its record, so a refusal kept is a retry's.
func lastSentence(e *RecordLast) string {
	switch e.Result {
	case NotFinished:
		return NotFinishedSentence
	case Unreadable:
		if e.Reason == ReasonCutOff {
			return CutOffSentence
		}
		return UnreadableSentence
	case Refused:
		if e.Reason == ReasonNotStarted {
			return RetryNotStartedSentence
		}
		return refusal.RetrySentence(e.Reason)
	}
	return ""
}

// trustSentence is the sentence for a make's trust outcome, or "" for none.
func trustSentence(outcome string) string {
	switch wstrust.Outcome(outcome) {
	case wstrust.Added:
		return TrustAddedSentence
	case wstrust.Present:
		return TrustPresentSentence
	case wstrust.Failed:
		return TrustFailedSentence
	}
	return ""
}

// pluginSentence is the sentence for a make's plugin outcome, or "" for none.
func pluginSentence(outcome string) string {
	switch wstrust.Outcome(outcome) {
	case wstrust.Added:
		return PluginAddedSentence
	case wstrust.Present:
		return PluginPresentSentence
	case wstrust.Failed:
		return PluginFailedSentence
	}
	return ""
}

// withSentences copies repos, giving each failed repository the sentence
// for its clone reason.
func withSentences(repos []Repo) []Repo {
	out := make([]Repo, 0, len(repos))
	for _, rp := range repos {
		rp.Sentence = ""
		if rp.State == RepoFailed {
			rp.Sentence = refusal.CloneSentence(rp.Reason)
		}
		out = append(out, rp)
	}
	return out
}

// Wait blocks until a run in progress has ended and written its record.
// Call it after ending the manager's context and before closing the data
// directory.
func (m *Manager) Wait() {
	m.group.Wait()
}

// watch reads niwa's lines into the run and ends it once niwa is done.
// runCtx is the run's own context: past its deadline, with the manager's
// context still live, the run hit its time limit.
func (m *Manager) watch(r *run, lines <-chan niwarun.Line, wait func() niwarun.StreamResult, runCtx context.Context) {
	var answer *answer
	bad := false
	for line := range lines {
		ev, ok := decode(line)
		if !ok {
			bad = true
			continue
		}
		answer = nil
		if ev.isAnswer() {
			answer = &ev.answer
			continue
		}
		m.mu.Lock()
		if write := r.apply(ev); write {
			// A failed write leaves the last record on disk; the run goes
			// on, and its end tries again.
			_ = m.write(r)
		}
		m.mu.Unlock()
	}
	res := wait()
	limited := m.ctx.Err() == nil && errors.Is(runCtx.Err(), context.DeadlineExceeded)

	m.mu.Lock()
	defer m.mu.Unlock()
	last := r.end(answer, bad, res, limited)
	if r.Kind == KindMake && (r.trust || r.skills) && (last.Result == Finished || last.Result == NotFinished) {
		// niwa answered with the workspace made, so its config is on disk.
		// One append writes both settings, so each asked for takes its
		// outcome; skills asked for with no shirabe installed fail alone. A
		// failed write changes nothing else about the make.
		settings := wstrust.Settings{Trust: r.trust}
		if r.skills {
			settings.Plugin = r.plugin
		}
		outcome := wstrust.Failed
		if settings.Asked() {
			outcome, _ = wstrust.Add(r.Folder, settings)
		}
		if r.trust {
			last.Trust, last.TrustSentence = string(outcome), trustSentence(string(outcome))
		}
		if r.skills {
			plugin := outcome
			if settings.Plugin == (wstrust.Plugin{}) {
				plugin = wstrust.Failed
			}
			last.Plugin, last.PluginSentence = string(plugin), pluginSentence(string(plugin))
		}
	}
	// A finished run, and a make niwa refused, leave no record; anything
	// else keeps it, with the run's answer, for a retry or a dismiss.
	if last.Result == Finished || last.Result == Refused && r.Kind == KindMake {
		_ = m.dir.Remove(r.file())
		delete(m.records, r.ID)
	} else {
		// The lines reach the disk only once niwa printed a progress line
		// (see wroteLines), so a make niwa printed nothing for keeps none.
		// A retry keeps what the make did to the config, so the record
		// still says it.
		trust, plugin := last.Trust, last.Plugin
		if r.Kind == KindRetry && r.ended != nil {
			trust, plugin = r.ended.Trust, r.ended.Plugin
		}
		r.ended = &RecordLast{Result: last.Result, Reason: last.Reason, Detail: last.Detail, Repo: r.Repo, Trust: trust, Plugin: plugin}
		if last.Reason == ReasonCutOff {
			// bunki cancelled the run itself, as a graceful quit does: the
			// same rule as a run recovered after a restart.
			r.cutOff()
		} else {
			// niwa ended the run, so its answer, whatever it was, stands:
			// the not-listed word would blame bunki for niwa's failure.
			r.running, r.retryRepo = "", ""
		}
		_ = m.write(r)
	}
	m.last = &last
	m.run = nil
}

// write writes r's record.
func (m *Manager) write(r *run) error {
	rec := Record{
		V: 1, ID: r.ID, Name: r.Name, Folder: r.Folder, Lines: []string{},
		Listed: r.Listed, Repos: r.Repos, Steps: r.Steps, Running: r.running,
		RetryRepo: r.retryRepo, NoRetry: r.noRetry,
		Created: r.created, Updated: m.stamp(),
	}
	if r.wroteLines {
		rec.Lines = r.lines
	}
	if r.ended != nil {
		rec.Last = *r.ended
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return m.dir.WriteFile(r.file(), data)
}

func (m *Manager) stamp() string { return m.now().UTC().Format(time.RFC3339) }

// file is r's record's name in the data directory.
func (r *run) file() string { return Dir + "/" + r.ID + ".json" }

// newID is 16 random lowercase hex characters.
func newID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
