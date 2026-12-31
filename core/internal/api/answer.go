package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/kotostore"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// AnswerLookSlots is how many looks at whether a need can be answered may run
// koto at once. One that finds them taken waits for as long as its request does:
// the page looks when a card comes, so many may ask together.
const AnswerLookSlots = 2

// maxPressBody is the most bytes a press may post. It names one option's key.
const maxPressBody = 1 << 10

// Answerer runs koto for a person's answer: the listing that finds the asking
// session's instance, what stands on the need, and the answer itself.
// kotorun.Runner is the real one.
type Answerer interface {
	needs.Historian
	List(ctx context.Context, dir kotorun.Dir) (kotorun.Result, error)
	AnswerNeed(ctx context.Context, s kotostore.Settings, dir kotorun.Dir, o kotorun.Option, n kotorun.SessionName, d kotorun.Decision) (kotorun.Result, error)
}

// SetAnswers has the server hand koto a person's answer to a need. Without it
// no need can be answered from the page. Call it before any request is served.
func (s *Server) SetAnswers(koto Answerer) {
	s.answers = koto
}

// askedNeed is the need a request's path names, as the page was given it.
type askedNeed struct {
	id     kotorun.NeedID
	raiser kotorun.SessionName
	need   pagedata.Need
	// task is the listed session under whose tree the need is, and listed every
	// listed one.
	task   tasks.Task
	listed []tasks.Task
}

// findNeed finds the need a request's path names, in the last needs answer for
// the tree of the session it names. The names in the path are only compared:
// what koto is given comes from koto's own answer. It answers 404 itself when
// there's none.
func (s *Server) findNeed(w http.ResponseWriter, r *http.Request) (askedNeed, bool) {
	task, listed, ok := s.findIn(w, r, s.recentRead(r.Context()))
	if !ok {
		return askedNeed{}, false
	}
	a := askedNeed{task: task, listed: listed}
	if anchor, _, run := needs.AnchorOf(task); run && s.answers != nil {
		a.id, a.raiser, a.need, ok = s.contents.ask(anchor.Arg(), r.PathValue("session")+"/"+r.PathValue("decision"))
		if ok {
			return a, true
		}
	}
	http.Error(w, "no such open question", http.StatusNotFound)
	return askedNeed{}, false
}

// lookAnswer answers whether bunki can hand koto an answer to a need: whether it
// finds the asking session's instance and, in it, the settings koto needs, and
// whether koto says that the need waits on the owner and is one that checks where
// an answer belongs. The settings are dropped at once, and the page keeps only the
// yes or no. A press looks again. A run of koto that couldn't be started, failed, was
// stopped or gave an answer that can't be read is never a no: the look then answers
// 503, so that the page can ask again.
func (s *Server) lookAnswer(w http.ResponseWriter, r *http.Request) {
	a, ok := s.findNeed(w, r)
	if !ok {
		return
	}
	select {
	case s.answerLooks <- struct{}{}:
		defer func() { <-s.answerLooks }()
	case <-r.Context().Done():
		return
	}
	_, _, ok, read := s.answerSettings(r.Context(), a)
	if ok {
		now := needs.Stands(r.Context(), s.answers, a.id)
		ok, read = now.Answerable(), now.Read
	}
	if !read {
		busy(w)
		return
	}
	writeJSON(w, pagedata.NeedAnswer{Schema: pagedata.NeedAnswerSchema, Buttons: ok})
}

// pressAnswer records a person's answer to a need. The body names the option by
// its key. The need is read right before, and nothing is sent when it's no
// longer open, its settings can't be used, or a read of either failed. The run goes on when the page goes
// away, since koto may be writing. 400 is a body out of shape, 404 a need or an
// option that isn't there, and 409 another press under way for the same need;
// everything after that is a 200 whose document says what came of it, but for the
// 503 of a bunki-core that is shutting down, which starts no run. None of these
// but the 200 comes after anything was sent.
//
// This is the one function that may answer a need (core/tools/readonlycheck).
func (s *Server) pressAnswer(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Choice string `json:"choice"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPressBody)).Decode(&body) != nil || body.Choice == "" {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	a, ok := s.findNeed(w, r)
	if !ok {
		return
	}
	option, label, ok := needs.Chosen(a.need, body.Choice)
	if !ok {
		http.Error(w, "no such answer to that question", http.StatusNotFound)
		return
	}
	if !s.beginAnswer(a.id.Arg()) {
		writeStatus(w, http.StatusConflict, map[string]string{"reason": "answering"})
		return
	}
	defer s.endAnswer(a.id.Arg())
	ctx, end, ok := s.runs.begin()
	if !ok {
		busy(w)
		return
	}
	defer end()

	if out, open := notOpen(needs.Stands(ctx, s.answers, a.id)); !open {
		writeJSON(w, out)
		return
	}
	settings, dir, ok, read := s.answerSettings(ctx, a)
	if !read {
		writeJSON(w, notChecked())
		return
	}
	if !ok {
		writeJSON(w, needs.Answered(pagedata.AnswerNotRecorded, pagedata.AnswerSettings))
		return
	}
	res, err := s.answers.AnswerNeed(ctx, settings, dir, option, a.raiser, kotorun.DecisionOf(a.id))
	writeJSON(w, needs.Settle(label, a.raiser.Arg(), res, err, func() needs.Standing { return needs.Stands(ctx, s.answers, a.id) }))
}

// notChecked is what a press says when a read before it failed, of the need or of
// koto's listing. Nothing was sent, so a press may be made again, though nobody knows
// whether the need can be answered then: the next press reads both first too.
func notChecked() pagedata.NeedAnswered {
	out := needs.Answered(pagedata.AnswerNotRecorded, pagedata.AnswerNotChecked)
	out.TryAgain = true
	return out
}

// notOpen is what a press says when the read before it doesn't find a need the
// owner may answer, and whether it does.
func notOpen(before needs.Standing) (out pagedata.NeedAnswered, open bool) {
	switch {
	case !before.Read:
		return notChecked(), false
	case before.Answerable():
		return pagedata.NeedAnswered{}, true
	case before.Open && !before.Owner:
		return needs.Answered(pagedata.AnswerNotRecorded, pagedata.AnswerPassedOn), false
	case before.Open:
		return needs.Answered(pagedata.AnswerNotRecorded, pagedata.AnswerUpdateKoto), false
	case before.Answered:
		out = needs.Answered(pagedata.AnswerAnswered, "")
		out.Answer = before.Text
		return out, false
	}
	return needs.Answered(pagedata.AnswerAnswered, pagedata.AnswerClosed), false
}

// beginAnswer notes that a press runs for the need, unless one does already.
func (s *Server) beginAnswer(identity string) bool {
	s.answerMu.Lock()
	defer s.answerMu.Unlock()
	if s.answering[identity] {
		return false
	}
	s.answering[identity] = true
	return true
}

func (s *Server) endAnswer(identity string) {
	s.answerMu.Lock()
	defer s.answerMu.Unlock()
	delete(s.answering, identity)
}

// answerSettings are the store settings of the session that raised a need, from
// its own instance, and that instance's folder with every link followed. ok is
// false when the instance can't be told for sure or its settings can't be used, and
// read when that's only because koto's listing couldn't be read.
func (s *Server) answerSettings(ctx context.Context, a askedNeed) (settings kotostore.Settings, dir kotorun.Dir, ok, read bool) {
	folder, read := s.askersInstance(ctx, a)
	dir, err := kotorun.NewDir(folder)
	if err != nil {
		return kotostore.Settings{}, kotorun.Dir{}, false, read
	}
	settings, err = kotostore.Read(folder)
	return settings, dir, err == nil, true
}

// askersInstance is the folder of the instance the session that raised a need
// runs in, with every link followed, or empty when it can't be told. A session
// niwa lists is known by the session id in its anchor's name. Any other is a
// workflow, which koto's listing of the instance of the tree's own session has to
// name once, in a folder inside one listed instance only. read is false when that
// listing couldn't be read, so that another one may tell.
func (s *Server) askersInstance(ctx context.Context, a askedNeed) (folder string, read bool) {
	name := a.raiser.Arg()
	if name == "" {
		return "", true
	}
	if id := needs.RaiserTask(name, a.listed); id != "" {
		for _, t := range a.listed {
			if t.Entry.ID == id {
				return resolved(t.Session.InstancePath), true
			}
		}
		return "", true
	}
	if len(kotorun.AnchorSessions(name)) > 0 {
		return "", true
	}
	dir, err := kotorun.NewDir(resolved(a.task.Session.InstancePath))
	if err != nil {
		return "", true
	}
	res, err := s.answers.List(ctx, dir)
	if err != nil || res.ExitCode != 0 || !needs.ListingRead(res.Stdout) {
		return "", false
	}
	ran := resolved(needs.RanIn(res.Stdout, name))
	found := ""
	for _, t := range a.listed {
		folder := resolved(t.Session.InstancePath)
		if folder == "" || folder == found || (ran != folder && !strings.HasPrefix(ran, folder+"/")) {
			continue
		}
		if found != "" {
			return "", true
		}
		found = folder
	}
	return found, true
}

// resolved is path with every link followed, or empty for no path and one that
// isn't there.
func resolved(path string) string {
	if path == "" {
		return ""
	}
	p, err := fsread.Resolve(path)
	if err != nil {
		return ""
	}
	return p
}
