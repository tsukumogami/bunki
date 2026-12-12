package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"

	"github.com/tsukumogami/bunki/core/internal/makes"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/refusal"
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

// Makes is the document behind the make view: the make or retry in
// progress and the last ended run, either null, and every kept record of a
// make that didn't finish, never null.
type Makes struct {
	Schema  string       `json:"schema"`
	Current *makes.Run   `json:"current"`
	Last    *makes.Last  `json:"last"`
	Records []makes.Kept `json:"records"`
}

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
	writeJSON(w, doc)
}

// startMake checks a make request and starts the make. It answers at once;
// the page follows the make through GET /api/makes.
func (s *Server) startMake(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name   string   `json:"name"`
		Folder string   `json:"folder"`
		Repos  []string `json:"repos"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxMakeBody)).Decode(&body); err != nil {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	name, err := niwarun.NewWorkspaceName(body.Name)
	if err != nil {
		badField(w, "name", err)
		return
	}
	folder, err := niwarun.NewFolder(body.Folder)
	if err != nil {
		badField(w, "folder", err)
		return
	}
	repos, err := niwarun.NewRepoLines(body.Repos)
	if err != nil {
		badField(w, "repos", err)
		return
	}

	if state, sentence := s.notReady(); state != "" {
		writeJSON(w, MakeResult{Result: resultRefused, Reason: state, Sentence: sentence})
		return
	}
	if s.makes == nil {
		writeJSON(w, MakeResult{Result: resultRefused, Reason: StateMissing, Sentence: NiwaMissingSentence})
		return
	}
	id, err := s.makes.Start(makes.Request{Name: name, Folder: folder, Repos: repos})
	switch {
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

	if state, sentence := s.notReady(); state != "" {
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
