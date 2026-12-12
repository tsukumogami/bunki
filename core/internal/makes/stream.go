package makes

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/refusal"
)

// Schemas of niwa's lines. Lines are read by schema, event name and reason
// word only; unknown events and fields are ignored, and niwa's text is kept
// to show, never parsed.
const (
	progressSchema = "niwa.create.progress/v1"
	makeSchema     = "niwa.workspace.make/v1"
	refusalSchema  = "niwa.refusal/v1"
)

// The progress events.
const (
	evStepStarted  = "step-started"
	evStepFinished = "step-finished"
	evRepos        = "repos"
	evRepoStarted  = "repo-started"
	evRepoFinished = "repo-finished"
)

// niwa's words for a step's result and a repository's outcome.
const (
	resultOK      = "ok"
	outcomeCloned = "cloned"
)

// answerRepo is one repository in niwa's answer.
type answerRepo struct {
	Name    string `json:"name"`
	Outcome string `json:"outcome"`
	Reason  string `json:"reason"`
	Detail  string `json:"detail"`
}

// answer is niwa's last line: a make document or a refusal.
type answer struct {
	schema string
	repos  []answerRepo
	reason string
	detail string
}

// event is one line of niwa's, decoded.
type event struct {
	schema  string
	name    string
	step    string
	result  string
	repos   []string
	repo    string
	outcome string
	reason  string
	detail  string
	answer  answer
}

func (e event) isAnswer() bool {
	return e.schema == makeSchema || e.schema == refusalSchema
}

// decode reads one line. A line that isn't a JSON object with a schema is
// not ok.
func decode(line niwarun.Line) (event, bool) {
	var raw struct {
		Schema  string          `json:"schema"`
		Event   string          `json:"event"`
		Step    string          `json:"step"`
		Result  string          `json:"result"`
		Repos   json.RawMessage `json:"repos"`
		Repo    string          `json:"repo"`
		Outcome string          `json:"outcome"`
		Reason  string          `json:"reason"`
		Detail  string          `json:"detail"`
	}
	if err := json.Unmarshal(line, &raw); err != nil || raw.Schema == "" {
		return event{}, false
	}
	ev := event{
		schema: raw.Schema, name: raw.Event, step: raw.Step, result: raw.Result,
		repo: raw.Repo, outcome: raw.Outcome, reason: raw.Reason, detail: cut(raw.Detail),
	}
	switch raw.Schema {
	case progressSchema:
		if raw.Event == evRepos && raw.Repos != nil {
			if err := json.Unmarshal(raw.Repos, &ev.repos); err != nil {
				return event{}, false
			}
		}
	case makeSchema:
		ev.answer.schema = makeSchema
		if raw.Repos != nil {
			if err := json.Unmarshal(raw.Repos, &ev.answer.repos); err != nil {
				return event{}, false
			}
		}
		for i := range ev.answer.repos {
			ev.answer.repos[i].Detail = cut(ev.answer.repos[i].Detail)
		}
	case refusalSchema:
		ev.answer = answer{schema: refusalSchema, reason: raw.Reason, detail: ev.detail}
	}
	return ev, true
}

// apply sets the run's state from one progress line and reports whether the
// record should be written now: on the first progress line, which adds the
// repository lines, on repos and on repo-finished.
func (r *run) apply(ev event) bool {
	if ev.schema != progressSchema {
		return false
	}
	write := false
	if !r.wroteLines {
		r.wroteLines = true
		write = true
	}
	switch ev.name {
	case evStepStarted:
		r.setStep(ev.step, StepRunning)
	case evStepFinished:
		state := StepDone
		if ev.result != resultOK {
			state = StepFailed
		}
		r.setStep(ev.step, state)
	case evRepos:
		r.Repos = r.Repos[:0]
		for _, name := range ev.repos {
			if plain(name) {
				r.Repos = append(r.Repos, Repo{Name: name, State: RepoWaiting})
			}
		}
		r.Listed = true
		write = true
	case evRepoStarted:
		r.setRepo(ev.repo, RepoCloning, "", "")
	case evRepoFinished:
		if ev.outcome == outcomeCloned {
			r.setRepo(ev.repo, RepoCloned, "", "")
		} else {
			r.setRepo(ev.repo, RepoFailed, ev.reason, ev.detail)
		}
		write = true
	}
	return write
}

func (r *run) setStep(name, state string) {
	if !plain(name) {
		return
	}
	for i := range r.Steps {
		if r.Steps[i].Name == name {
			r.Steps[i].State = state
			return
		}
	}
	r.Steps = append(r.Steps, Step{Name: name, State: state})
}

func (r *run) setRepo(name, state, reason, detail string) {
	if !plain(name) {
		return
	}
	for i := range r.Repos {
		if r.Repos[i].Name == name {
			r.Repos[i] = Repo{Name: name, State: state, Reason: reason, Detail: detail}
			return
		}
	}
	r.Repos = append(r.Repos, Repo{Name: name, State: state, Reason: reason, Detail: detail})
}

// end decides how the run ended. The answer counts only when it was niwa's
// last line, no line failed to decode, the output wasn't cut and the run
// wasn't ended by its context: a make document listing every repository
// cloned is finished, one with any not cloned is not finished, and a
// refusal is refused. Anything else is unreadable, and every repository
// still waiting or cloning becomes unknown. The answer carries each
// repository's state at the end.
func (r *run) end(a *answer, bad bool, res niwarun.StreamResult) Last {
	last := r.decide(a, bad, res)
	last.ID, last.Name, last.Folder = r.ID, r.Name, r.Folder
	last.Repos = append([]Repo{}, r.Repos...)
	return last
}

// decide is end's result, reason, sentence and detail. A niwa that never
// started printed nothing and made nothing, so that run reads as refused,
// like a refusal niwa gives before any work.
func (r *run) decide(a *answer, bad bool, res niwarun.StreamResult) Last {
	var last Last
	if res.Err != nil && a == nil && !bad && !r.wroteLines {
		last.Result, last.Reason, last.Sentence = Refused, ReasonNotStarted, NotStartedSentence
		return last
	}
	if a == nil || bad || res.Cut || res.Cancelled || res.Err != nil {
		r.unknown()
		last.Result, last.Sentence = Unreadable, UnreadableSentence
		return last
	}
	switch a.schema {
	case refusalSchema:
		last.Result, last.Reason, last.Sentence, last.Detail = Refused, a.reason, refusal.Sentence(a.reason), a.detail
		return last
	case makeSchema:
		for _, ar := range a.repos {
			if ar.Outcome == outcomeCloned {
				r.setRepo(ar.Name, RepoCloned, "", "")
			} else {
				r.setRepo(ar.Name, RepoFailed, ar.Reason, ar.Detail)
			}
		}
		last.Result = Finished
		for _, repo := range r.Repos {
			if repo.State != RepoCloned {
				last.Result = NotFinished
			}
		}
		if len(r.Repos) == 0 {
			last.Result = NotFinished
		}
		if last.Result == NotFinished {
			last.Reason, last.Sentence = ReasonNotCloned, NotFinishedSentence
		}
		return last
	}
	r.unknown()
	last.Result, last.Sentence = Unreadable, UnreadableSentence
	return last
}

// unknown marks every repository still waiting or cloning as unknown.
func (r *run) unknown() {
	for i := range r.Repos {
		if s := r.Repos[i].State; s == RepoWaiting || s == RepoCloning {
			r.Repos[i].State = RepoUnknown
		}
	}
}

// plain reports whether a step or repository name is something the page can
// show as it is: non-empty, at most 256 bytes and with no control character.
func plain(s string) bool {
	return s != "" && len(s) <= 256 && !strings.ContainsFunc(s, unicode.IsControl)
}

// cut keeps at most maxDetail bytes of s, without splitting a rune.
func cut(s string) string {
	if len(s) <= maxDetail {
		return s
	}
	s = s[:maxDetail]
	for len(s) > 0 {
		if r, size := utf8.DecodeLastRuneInString(s); r != utf8.RuneError || size != 1 {
			break
		}
		s = s[:len(s)-1]
	}
	return s
}
