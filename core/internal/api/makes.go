package api

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"

	"github.com/tsukumogami/bunki/core/internal/makes"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/skills"
	"github.com/tsukumogami/bunki/core/internal/wstrust"
)

// makesSchema is the document GET /api/makes answers.
const makesSchema = "bunki.makes/v1"

// maxMakeBody bounds a make request's body.
const maxMakeBody = 64 << 10

// The reason words of bunki's own refusals of a make.
const (
	reasonAlreadyMaking    = "already-making"
	reasonRecordUnwritable = "record-unwritable"
	reasonTooManyRecords   = "too-many-records"
	reasonUnknownMake      = "unknown-make"
	reasonRepoCloned       = "repo-cloned"
	resultDismissed        = "dismissed"
)

// idRe is a make record's id: 16 lowercase hex characters.
var idRe = regexp.MustCompile(`^[0-9a-f]{16}$`)

// Maker runs makes and retries and keeps their records. makes.Manager is
// the real one.
type Maker interface {
	Start(req makes.Request) (string, error)
	Retry(id, repo string) error
	Dismiss(id string) error
	State() makes.State
}

// SetMakes lets the server make workspaces through m. Without it, the page
// is told no make is running and a make is refused as niwa missing.
func (s *Server) SetMakes(m Maker) {
	s.makes = m
}

// Makes is the document behind the make view: the folder a new workspace's
// folder goes in by default, the make or retry in progress and the last
// ended run, either null, and every kept record of a make that didn't
// finish, never null.
type Makes struct {
	Schema        string       `json:"schema"`
	DefaultParent string       `json:"default_parent"`
	Current       *makes.Run   `json:"current"`
	Last          *makes.Last  `json:"last"`
	Records       []makes.Kept `json:"records"`
}

// FieldRefusal is the answer to a make request with a field at fault: the
// field, the line for a repository line, and the sentence shown next to it.
// niwa isn't run.
type FieldRefusal struct {
	Reason   string `json:"reason"`
	Field    string `json:"field"`
	Line     *int   `json:"line,omitempty"`
	Sentence string `json:"sentence"`
}

// The make form's fields, as a FieldRefusal names them.
const (
	FieldName   = "name"
	FieldRepos  = "repos"
	FieldFolder = "folder"
)

// MakeResult is the answer to a make request.
type MakeResult struct {
	Result   string `json:"result"`
	ID       string `json:"id,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Sentence string `json:"sentence,omitempty"`
}

func (s *Server) makesState(w http.ResponseWriter, r *http.Request) {
	doc := Makes{Schema: makesSchema, Records: []makes.Kept{}}
	if s.makes != nil {
		st := s.makes.State()
		doc.Current, doc.Last = st.Current, st.Last
		if st.Records != nil {
			doc.Records = st.Records
		}
	}
	parent, ok := s.defaultParent(r.Context(), doc.Current != nil)
	if !ok {
		// The request ended before niwa answered.
		return
	}
	doc.DefaultParent = parent
	writeJSON(w, doc)
}

// parentWait is how long the default folder's request waits for a look at the
// folders on disk. One on a volume that doesn't answer isn't offered.
const parentWait = 2 * time.Second

// defaultParent is the folder a new workspace's folder goes in by default:
// the parent shared by the most workspaces of niwa's last listing
// (watch.Loop.Workspaces), ties broken by byte order, else the home directory.
// The form asks once, so before the first listing has ended this waits for it,
// and is false when ctx ends first; after that it never waits for niwa. The
// listing may be older than what's on disk, so a parent that's no folder any
// more isn't offered, and a workspace made a moment ago counts once the listing
// its make sets off is in. While a run is live the last answer is given again,
// so the folder doesn't change under the form.
func (s *Server) defaultParent(ctx context.Context, live bool) (string, bool) {
	s.parentMu.Lock()
	s.parentAsks++
	ask := s.parentAsks
	if live && s.parent != "" {
		s.parentAsk = ask
		defer s.parentMu.Unlock()
		return s.parent, true
	}
	s.parentMu.Unlock()

	parent := s.starting.Home
	if state, _ := s.notReady(); state == "" {
		if !s.watch.FirstEnded(ctx) {
			return "", false
		}
		roots, _ := s.watch.Workspaces()
		parent = DefaultParent(s.inFolders(ctx, roots), parent)
		if ctx.Err() != nil {
			return "", false
		}
	}

	// A request that asked later may have been answered meanwhile, or a run
	// begun; their answer stands.
	s.parentMu.Lock()
	defer s.parentMu.Unlock()
	if s.parent == "" || !live && ask > s.parentAsk {
		s.parent = parent
	}
	s.parentAsk = max(s.parentAsk, ask)
	return s.parent, true
}

// inFolders are the roots whose parent is a folder, as far as a look at each
// tells inside parentWait and before ctx ends.
func (s *Server) inFolders(ctx context.Context, roots []string) []string {
	type look struct {
		parent string
		isDir  bool
	}
	isDir := map[string]bool{}
	for _, root := range roots {
		isDir[filepath.Dir(root)] = false
	}
	// There's room for every look, so one that ends late isn't held up.
	looks := make(chan look, len(isDir))
	for _, parent := range slices.Collect(maps.Keys(isDir)) {
		go func() {
			info, err := s.lookAt(parent)
			looks <- look{parent, err == nil && info.IsDir()}
		}()
	}
	late := time.NewTimer(parentWait)
	defer late.Stop()
	waiting := true
	for left := len(isDir); waiting && left > 0; left-- {
		select {
		case l := <-looks:
			isDir[l.parent] = l.isDir
		case <-late.C:
			waiting = false
		case <-ctx.Done():
			waiting = false
		}
	}
	return slices.DeleteFunc(roots, func(root string) bool { return !isDir[filepath.Dir(root)] })
}

// DefaultParent is the parent shared by the most of roots, the first in byte
// order on a tie, or home when there are none.
func DefaultParent(roots []string, home string) string {
	counts := map[string]int{}
	for _, root := range roots {
		counts[filepath.Dir(root)]++
	}
	if len(counts) == 0 {
		return home
	}
	best := ""
	for _, p := range slices.Sorted(maps.Keys(counts)) {
		if best == "" || counts[p] > counts[best] {
			best = p
		}
	}
	return best
}

// checkMake checks a make request's fields in the order the form shows
// them, without running niwa, and returns the first one at fault. A folder
// whose parent isn't a directory is refused here: bunki creates no
// directory, and niwa would.
func checkMake(name, folder string, lines []string) (niwarun.WorkspaceName, niwarun.Folder, niwarun.RepoLines, *FieldRefusal) {
	var (
		n niwarun.WorkspaceName
		f niwarun.Folder
		l niwarun.RepoLines
	)
	refuse := func(field, sentence string) *FieldRefusal {
		return &FieldRefusal{Reason: "bad-request", Field: field, Sentence: sentence}
	}
	if name == "" {
		return n, f, l, refuse(FieldName, refusal.FieldNameEmpty)
	}
	n, err := niwarun.NewWorkspaceName(name)
	if err != nil {
		return n, f, l, refuse(FieldName, refusal.FieldNameRule)
	}
	if len(lines) == 0 || len(lines) > niwarun.MaxRepoLines {
		return n, f, l, refuse(FieldRepos, refusal.FieldRepoCount)
	}
	for i, line := range lines {
		if _, err := niwarun.NewRepoLine(line); err != nil {
			fr := refuse(FieldRepos, refusal.FieldRepoLine)
			fr.Line = &i
			return n, f, l, fr
		}
	}
	if l, err = niwarun.NewRepoLines(lines); err != nil {
		return n, f, l, refuse(FieldRepos, refusal.FieldRepoCount)
	}
	if f, err = niwarun.NewFolder(folder); err != nil {
		return n, f, l, refuse(FieldFolder, refusal.FieldFolderAbs)
	}
	if info, err := fsread.Stat(f.Parent()); err != nil || !info.IsDir() {
		return n, f, l, refuse(FieldFolder, refusal.FieldFolderNoParent)
	}
	return n, f, l, nil
}

// makeNotReady is notReady for a make or a retry: a check of niwa's version
// that bunki's quit cut off can't be read, and the quit is then the reason.
func (s *Server) makeNotReady() (string, string) {
	state, sentence := s.notReady()
	if state == StateUnreadable && s.life != nil && s.life.Err() != nil {
		return reasonStopping, StoppingSentence
	}
	return state, sentence
}

// startMake checks a make request and starts the make. It answers at once;
// the page follows the make through GET /api/makes. A field at fault is
// answered 400 with its sentence (FieldRefusal), and niwa isn't run.
func (s *Server) startMake(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name   string   `json:"name"`
		Folder string   `json:"folder"`
		Repos  []string `json:"repos"`
		// Trust is the make form's trust box: true asks bunki to turn on
		// niwa's instance trust in the made workspace's config. Left out,
		// nothing is trusted.
		Trust bool `json:"trust"`
		// Skills is the make form's skills box: true asks bunki to enable
		// the installed shirabe in the made workspace's config, the one the
		// Run as list reads its skills from. Left out, none is enabled.
		Skills bool `json:"skills"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxMakeBody)).Decode(&body); err != nil {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	name, folder, repos, fr := checkMake(body.Name, body.Folder, body.Repos)
	if fr != nil {
		writeStatus(w, http.StatusBadRequest, fr)
		return
	}

	if state, sentence := s.makeNotReady(); state != "" {
		writeJSON(w, MakeResult{Result: resultRefused, Reason: state, Sentence: sentence})
		return
	}
	if s.makes == nil {
		writeJSON(w, MakeResult{Result: resultRefused, Reason: StateMissing, Sentence: NiwaMissingSentence})
		return
	}
	req := makes.Request{Name: name, Folder: folder, Repos: repos, Trust: body.Trust, Skills: body.Skills}
	if body.Skills {
		// A key that isn't installed or isn't one bunki writes leaves the
		// zero Plugin, and the make's last then says it failed.
		if key, ok := skills.Key(s.starting.HarnessHome); ok {
			req.Plugin, _ = wstrust.NewPlugin(key)
		}
	}
	id, err := s.makes.Start(req)
	switch {
	case errors.Is(err, makes.ErrStopping):
		writeJSON(w, MakeResult{Result: resultRefused, Reason: reasonStopping, Sentence: StoppingSentence})
	case errors.Is(err, makes.ErrBusy):
		writeJSON(w, MakeResult{Result: resultRefused, Reason: reasonAlreadyMaking, Sentence: makes.BusySentence})
	case errors.Is(err, makes.ErrFull):
		writeJSON(w, MakeResult{Result: resultRefused, Reason: reasonTooManyRecords, Sentence: makes.FullSentence})
	case err != nil:
		writeJSON(w, MakeResult{Result: resultRefused, Reason: reasonRecordUnwritable, Sentence: makes.RecordSentence})
	default:
		writeJSON(w, MakeResult{Result: resultStarted, ID: id})
	}
}

// retryMake checks a retry request and starts the retry of one repository
// of a kept record. It answers at once; the page follows the retry through
// GET /api/makes. Every answer but started runs no niwa.
func (s *Server) retryMake(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !idRe.MatchString(id) {
		badField(w, "id", errors.New("a make's id is 16 lowercase hex characters"))
		return
	}
	var body struct {
		Repo string `json:"repo"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxMakeBody)).Decode(&body); err != nil {
		badField(w, "repo", err)
		return
	}
	if _, err := niwarun.NewRepoName(body.Repo); err != nil {
		badField(w, "repo", err)
		return
	}

	if state, sentence := s.makeNotReady(); state != "" {
		writeJSON(w, MakeResult{Result: resultRefused, Reason: state, Sentence: sentence})
		return
	}
	if s.makes == nil {
		writeJSON(w, MakeResult{Result: resultRefused, Reason: StateMissing, Sentence: NiwaMissingSentence})
		return
	}
	err := s.makes.Retry(id, body.Repo)
	switch {
	case err == nil:
		writeJSON(w, MakeResult{Result: resultStarted, ID: id})
	case errors.Is(err, makes.ErrUnknown):
		writeStatus(w, http.StatusNotFound, map[string]string{"reason": reasonUnknownMake})
	case errors.Is(err, makes.ErrRepo):
		badField(w, "repo", err)
	case errors.Is(err, makes.ErrStopping):
		writeJSON(w, MakeResult{Result: resultRefused, Reason: reasonStopping, Sentence: StoppingSentence})
	case errors.Is(err, makes.ErrBusy):
		writeJSON(w, MakeResult{Result: resultRefused, Reason: reasonAlreadyMaking, Sentence: makes.BusySentence})
	case errors.Is(err, makes.ErrNoRetry):
		word := s.noRetry(id)
		writeJSON(w, MakeResult{Result: resultRefused, Reason: word, Sentence: refusal.NoRetrySentence(word)})
	case errors.Is(err, makes.ErrCloned):
		writeJSON(w, MakeResult{Result: resultRefused, Reason: reasonRepoCloned, Sentence: refusal.RetrySentence(reasonRepoCloned)})
	default:
		writeJSON(w, MakeResult{Result: resultRefused, Reason: reasonRecordUnwritable, Sentence: makes.RetryRecordSentence})
	}
}

// noRetry is the no_retry word of the kept record id.
func (s *Server) noRetry(id string) string {
	for _, k := range s.makes.State().Records {
		if k.ID == id && k.NoRetry != "" {
			return k.NoRetry
		}
	}
	return makes.NoRetryInstanceUnknown
}

// dismissMake removes a kept record. It's refused while a make or retry is
// live.
func (s *Server) dismissMake(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !idRe.MatchString(id) {
		badField(w, "id", errors.New("a make's id is 16 lowercase hex characters"))
		return
	}
	if s.makes == nil {
		writeStatus(w, http.StatusNotFound, map[string]string{"reason": reasonUnknownMake})
		return
	}
	err := s.makes.Dismiss(id)
	switch {
	case err == nil:
		writeJSON(w, MakeResult{Result: resultDismissed})
	case errors.Is(err, makes.ErrUnknown):
		writeStatus(w, http.StatusNotFound, map[string]string{"reason": reasonUnknownMake})
	case errors.Is(err, makes.ErrBusy):
		writeJSON(w, MakeResult{Result: resultRefused, Reason: reasonAlreadyMaking, Sentence: makes.BusySentence})
	default:
		writeJSON(w, MakeResult{Result: resultRefused, Reason: reasonRecordUnwritable, Sentence: makes.DismissRecordSentence})
	}
}

// badField answers 400 naming the field a make request got wrong.
func badField(w http.ResponseWriter, field string, err error) {
	writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request", "field": field, "detail": err.Error()})
}
