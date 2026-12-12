package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/tsukumogami/bunki/core/internal/makes"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// makesSchema is the document GET /api/makes answers.
const makesSchema = "bunki.makes/v1"

// maxMakeBody bounds a make request's body.
const maxMakeBody = 64 << 10

// The reason words of bunki's own refusals of a make.
const (
	reasonAlreadyMaking    = "already-making"
	reasonRecordUnwritable = "record-unwritable"
)

// Maker runs makes. makes.Manager is the real one.
type Maker interface {
	Start(req makes.Request) (string, error)
	State() makes.State
}

// SetMakes lets the server make workspaces through m. Without it, the page
// is told no make is running and a make is refused as niwa missing.
func (s *Server) SetMakes(m Maker) {
	s.makes = m
}

// Makes is the document behind the make view: the make in progress and the
// last ended make, either null.
type Makes struct {
	Schema  string      `json:"schema"`
	Current *makes.Run  `json:"current"`
	Last    *makes.Last `json:"last"`
}

// MakeResult is the answer to a make request.
type MakeResult struct {
	Result   string `json:"result"`
	ID       string `json:"id,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Sentence string `json:"sentence,omitempty"`
}

func (s *Server) makesState(w http.ResponseWriter, r *http.Request) {
	doc := Makes{Schema: makesSchema}
	if s.makes != nil {
		st := s.makes.State()
		doc.Current, doc.Last = st.Current, st.Last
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
	case err != nil:
		writeJSON(w, MakeResult{Result: resultRefused, Reason: reasonRecordUnwritable, Sentence: makes.RecordSentence})
	default:
		writeJSON(w, MakeResult{Result: resultStarted, ID: id})
	}
}

// badField answers 400 naming the field a make request got wrong.
func badField(w http.ResponseWriter, field string, err error) {
	writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request", "field": field, "detail": err.Error()})
}
