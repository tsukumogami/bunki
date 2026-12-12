// Package makes owns the one background run of `niwa workspace make --json`
// bunki-core may have at a time. The run reads niwa's lines as they arrive,
// keeps the state the page polls in memory, and keeps a record of the make in
// the data directory (core/internal/appdata), so a make bunki didn't see
// finish never reads as finished.
package makes

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// Dir is the data directory's subdirectory that holds one record per make.
const Dir = "makes"

// The sentences the page shows for bunki's own refusals and for an answer it
// couldn't read.
const (
	BusySentence        = "A workspace is already being made. Wait for it to finish."
	RecordSentence      = "bunki can't keep a record of this make, so it won't start it."
	UnreadableSentence  = "bunki couldn't read niwa's answer. The workspace may be partly made."
	NotFinishedSentence = "niwa made the workspace, but not every repository was cloned."
	NotStartedSentence  = "bunki couldn't start niwa for this make, so nothing was made. Check that the folder's parent exists."
)

// The reason words bunki gives an ended run that niwa gave none for.
const (
	ReasonNotCloned  = "not-cloned"
	ReasonNotStarted = "not-started"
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
	KindMake = "make"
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
)

// maxDetail is the most of one niwa detail kept, in bytes, so twenty
// repositories' details can't push a record past what bunki reads back.
const maxDetail = 512

// Errors Start returns.
var (
	ErrBusy   = errors.New("a workspace is already being made")
	ErrRecord = errors.New("can't write the make's record")
)

// Niwa runs the make. niwarun.Runner is the real one.
type Niwa interface {
	Make(ctx context.Context, name niwarun.WorkspaceName, folder niwarun.Folder, repos niwarun.RepoLines) (<-chan niwarun.Line, func() niwarun.StreamResult)
}

// Request is one make to start, every part validated.
type Request struct {
	Name   niwarun.WorkspaceName
	Folder niwarun.Folder
	Repos  niwarun.RepoLines
}

// Step is one of niwa's steps and its state.
type Step struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// Repo is one repository and its state; reason and detail are niwa's, for a
// repository that failed.
type Repo struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Reason string `json:"reason"`
	Detail string `json:"detail"`
}

// Run is the make in progress, as the page draws it. Steps and Repos are
// empty, never nil, before niwa's first line.
type Run struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Folder string `json:"folder"`
	Listed bool   `json:"listed"`
	Steps  []Step `json:"steps"`
	Repos  []Repo `json:"repos"`
}

// Last is the answer of the most recent run that ended. It's kept in memory
// until the next run starts, so the page can show a refusal or go back to
// the new-task box after the record is gone. Repos is each repository's
// state at the end, so the page can say which weren't cloned and why; it's
// empty, never nil.
type Last struct {
	ID       string `json:"id"`
	Result   string `json:"result"`
	Reason   string `json:"reason"`
	Sentence string `json:"sentence"`
	Detail   string `json:"detail"`
	Name     string `json:"name"`
	Folder   string `json:"folder"`
	Repos    []Repo `json:"repos"`
}

// State is what GET /api/makes serves: the run in progress and the last
// ended run's answer, either nil.
type State struct {
	Current *Run
	Last    *Last
}

// RecordLast is the ended run's answer as a record keeps it.
type RecordLast struct {
	Result string `json:"result"`
	Reason string `json:"reason"`
	Detail string `json:"detail"`
	Repo   string `json:"repo"`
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

	// mu guards run, lines, last and every write of the record, so two
	// requests can't both claim the slot.
	mu    sync.Mutex
	run   *run
	last  *Last
	group sync.WaitGroup
}

// run is the make in progress.
type run struct {
	Run
	lines   []string
	created string
	// wroteLines is set once the record holds the repository lines, at
	// niwa's first progress line.
	wroteLines bool
	// ended is the run's answer once it has ended, for a record kept after
	// the end.
	ended *RecordLast
}

// New returns a manager whose runs write their records in dir and run niwa
// under ctx: ending ctx ends a make in progress.
func New(ctx context.Context, dir *appdata.Dir, niwa Niwa) *Manager {
	return &Manager{ctx: ctx, dir: dir, niwa: niwa, now: time.Now}
}

// Start claims the run slot, writes the make's record, starts niwa and
// returns the record's id. It returns ErrBusy when a run holds the slot and
// ErrRecord when the record can't be written; in both cases niwa isn't run.
func (m *Manager) Start(req Request) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.run != nil {
		return "", ErrBusy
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
	}
	if err := m.dir.MakeDir(Dir); err != nil {
		return "", ErrRecord
	}
	// The record is written before niwa starts, without the repository
	// lines: a make niwa refuses before any work never puts them on disk.
	if err := m.write(r, KindMake); err != nil {
		return "", ErrRecord
	}
	m.run = r
	m.last = nil
	lines, wait := m.niwa.Make(m.ctx, req.Name, req.Folder, req.Repos)
	m.group.Add(1)
	go func() {
		defer m.group.Done()
		m.watch(r, lines, wait)
	}()
	return id, nil
}

// State returns a copy of the run in progress and the last ended run.
func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	var st State
	if m.run != nil {
		cur := m.run.Run
		cur.Steps = append([]Step{}, cur.Steps...)
		cur.Repos = append([]Repo{}, cur.Repos...)
		st.Current = &cur
	}
	if m.last != nil {
		last := *m.last
		last.Repos = append([]Repo{}, last.Repos...)
		st.Last = &last
	}
	return st
}

// Wait blocks until a run in progress has ended and written its record.
// Call it after ending the manager's context and before closing the data
// directory.
func (m *Manager) Wait() {
	m.group.Wait()
}

// watch reads niwa's lines into the run and ends it once niwa is done.
func (m *Manager) watch(r *run, lines <-chan niwarun.Line, wait func() niwarun.StreamResult) {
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
			_ = m.write(r, KindMake)
		}
		m.mu.Unlock()
	}
	res := wait()

	m.mu.Lock()
	defer m.mu.Unlock()
	last := r.end(answer, bad, res)
	switch last.Result {
	case Finished, Refused:
		_ = m.dir.Remove(r.file())
	default:
		r.wroteLines = true
		r.ended = &RecordLast{Result: last.Result, Reason: last.Reason, Detail: last.Detail}
		_ = m.write(r, "")
	}
	m.last = &last
	m.run = nil
}

// write writes r's record with running set to kind.
func (m *Manager) write(r *run, kind string) error {
	rec := Record{
		V: 1, ID: r.ID, Name: r.Name, Folder: r.Folder, Lines: []string{},
		Listed: r.Listed, Repos: r.Repos, Steps: r.Steps, Running: kind,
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
