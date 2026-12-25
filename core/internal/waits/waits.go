// Package waits reads what a stopped session waits for: the wait koto holds
// for the harness session, through `koto wait show --harness-session <id>
// --format v1`, or for a need's raiser by the session name koto gave it,
// through `koto wait show <name> --format v1` (core/internal/kotorun). Both
// forms answer in the same v1 shape and are mapped by the same rules. It
// starts no process and opens no
// file of its own. It decides what the page gets from koto's exit code and
// answer, and maps every way the read can fail to a status of its own, so a
// wait that couldn't be read is never shown as none. Every string koto
// gives passes through core/internal/shown, and a session a wait names is
// matched to a listed task only by the session id in its anchor name
// (needs.RaiserTask), never by a name a session chose.
package waits

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/shown"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// Reader runs koto's wait read of one harness session, or of one session
// by its koto name. kotorun.Runner is the real one.
type Reader interface {
	WaitByHarness(ctx context.Context, h kotorun.HarnessID) (kotorun.Result, error)
	WaitByName(ctx context.Context, n kotorun.SessionName) (kotorun.Result, error)
}

// exitUsage is koto's exit code for a usage refusal, how a koto without the
// wait read answers it. Every other non-zero exit is unreadable: unlike the
// needs read, a refusal is never "nothing there".
const exitUsage = 2

// formatVersion is the v koto writes in a --format v1 answer, as the
// number's text, so 1.0 and 1e0 read as unreadable.
const formatVersion = "1"

// The item kinds whose target fields bunki reads. An item of any other kind
// is in shape and keeps only its kind and met.
const (
	kindChecks  = "checks"
	kindSession = "session"
	kindNeed    = "need"
	kindEvent   = "event"
	kindTime    = "time"
	kindTask    = "task"
)

// needIdentity is koto's grammar for a need's identity
// (pagedata.NeedIdentityPattern).
var needIdentity = regexp.MustCompile(pagedata.NeedIdentityPattern)

// Stopped reports whether bunki-core's mark for a session says it stopped:
// at its turn, or held by the harness on a question, dialog or permission.
// Only a stopped session's wait is read.
func Stopped(mark string) bool {
	return mark == pagedata.MarkYourTurn || mark == pagedata.MarkWaiting
}

// HarnessOf decides what it can of a read without koto, for a listed task:
// a task with no harness session id, or one koto's token rule refuses (an
// id with a '.', say), can't be named to koto, so it's unreadable, and koto
// mustn't run. Otherwise it returns the task's harness id and true, and Run
// decides.
func HarnessOf(task tasks.Task) (kotorun.HarnessID, bool) {
	id, err := niwarun.NewSessionID(task.Session.SessionID)
	if err != nil {
		return kotorun.HarnessID{}, false
	}
	h := kotorun.HarnessIDFor(id)
	return h, h.Arg() != ""
}

// Answer is what one read of a harness session found. Requests that share a
// read share one Answer, each getting its own document from Doc.
type Answer struct {
	doc pagedata.WaitDoc
}

// Status is the answer's status.
func (a Answer) Status() string { return a.doc.Status }

// Of is the answer that carries only status.
func Of(status string) Answer {
	return Answer{doc: pagedata.WaitDoc{Status: status}}
}

// Names reports whether the answer is about koto's session name, or waits on
// it.
func (a Answer) Names(session string) bool {
	if a.doc.Session != nil && *a.doc.Session == session {
		return true
	}
	if a.doc.Wait == nil {
		return false
	}
	return slices.ContainsFunc(a.doc.Wait.Items, func(it pagedata.WaitItem) bool {
		return slices.ContainsFunc(it.Sessions, func(s pagedata.WaitSession) bool { return s.Name == session })
	})
}

// HoldsNeeds reports whether the answer says anything of a need, one the
// session raised or one it waits on.
func (a Answer) HoldsNeeds() bool {
	return len(a.doc.Needs) > 0 || a.doc.Wait != nil &&
		slices.ContainsFunc(a.doc.Wait.Items, func(it pagedata.WaitItem) bool { return it.Kind == kindNeed })
}

// Until is when the answer stops being true with nothing written: the first
// time still to come that the wait names. Zero for none.
func (a Answer) Until(now time.Time) time.Time {
	var first time.Time
	if a.doc.Wait == nil {
		return first
	}
	for _, it := range a.doc.Wait.Items {
		if it.At == nil {
			continue
		}
		if at, err := time.Parse(time.RFC3339, *it.At); err == nil && at.After(now) && (first.IsZero() || at.Before(first)) {
			first = at
		}
	}
	return first
}

// Doc is the wait document, each session a session item names matched
// against the tasks listed now. The answer itself is left as it is, as
// other requests share it.
func (a Answer) Doc(listed []tasks.Task) pagedata.WaitDoc {
	d := a.doc
	if d.Status != pagedata.WaitOK {
		return pagedata.WaitDoc{Status: d.Status}
	}
	d.Needs = slices.Clone(d.Needs)
	if d.Wait != nil {
		w := *d.Wait
		w.Items = slices.Clone(w.Items)
		for i, it := range w.Items {
			if it.Sessions == nil {
				continue
			}
			ss := make([]pagedata.WaitSession, len(it.Sessions))
			for j, s := range it.Sessions {
				ss[j] = pagedata.WaitSession{Name: s.Name, Task: needs.RaiserTask(s.Name, listed)}
			}
			w.Items[i].Sessions = ss
		}
		d.Wait = &w
	}
	return d
}

// Run reads the wait of harness session h and answers from koto's exit code
// and answer:
//
//   - a run that failed, was cut at the time limit or printed past the cap:
//     unreadable;
//   - exit 2: update_koto;
//   - any other non-zero exit: unreadable;
//   - exit 0 with an answer out of shape: unreadable;
//   - exit 0, in shape, with a wait in effect whose activity hook koto never
//     saw: unconfirmed;
//   - exit 0, in shape, otherwise: ok, with what koto said.
//
// koto's stderr is never read; nothing is remembered between reads.
func Run(ctx context.Context, koto Reader, h kotorun.HarnessID) Answer {
	return answerOf(koto.WaitByHarness(ctx, h))
}

// RunByName reads the wait of the session koto names n, a need's raiser,
// and answers from koto's exit code and answer by Run's rules: the by-name
// form prints what the harness form does, so one mapping serves both and
// a raiser's answer can't mean something a harness answer doesn't. A zero n
// is unreadable without koto.
func RunByName(ctx context.Context, koto Reader, n kotorun.SessionName) Answer {
	if n.Arg() == "" {
		return Of(pagedata.WaitUnreadable)
	}
	return answerOf(koto.WaitByName(ctx, n))
}

// answerOf maps one wait run, of either form, as Run says.
func answerOf(res kotorun.Result, err error) Answer {
	if err != nil {
		return Of(pagedata.WaitUnreadable)
	}
	switch res.ExitCode {
	case 0:
		return parse(res.Stdout)
	case exitUsage:
		return Of(pagedata.WaitUpdateKoto)
	}
	return Of(pagedata.WaitUnreadable)
}

// answer is koto's answer under --format v1, each member kept raw so its
// shape can be checked.
type answer struct {
	V       json.RawMessage `json:"v"`
	Session json.RawMessage `json:"session"`
	Armed   json.RawMessage `json:"armed"`
	Reason  json.RawMessage `json:"reason"`
	Wait    json.RawMessage `json:"wait"`
	Needs   json.RawMessage `json:"needs"`
}

// wait is koto's wait, in effect or ended.
type wait struct {
	RecordedAt   *string            `json:"recorded_at"`
	ActivityHook *string            `json:"activity_hook"`
	Items        *[]json.RawMessage `json:"items"`
	EndedAt      json.RawMessage    `json:"ended_at"`
}

// item is the part of one koto item bunki reads.
type item struct {
	Kind     *string         `json:"kind"`
	Met      json.RawMessage `json:"met"`
	Note     json.RawMessage `json:"note"`
	Ref      json.RawMessage `json:"ref"`
	Checks   json.RawMessage `json:"checks"`
	Sessions json.RawMessage `json:"sessions"`
	Needs    json.RawMessage `json:"needs"`
	Event    json.RawMessage `json:"event"`
	At       json.RawMessage `json:"at"`
	Task     json.RawMessage `json:"task"`
}

// need is one open need koto says the session raised.
type need struct {
	Identity *string `json:"identity"`
	NeedKind *string `json:"need_kind"`
	Blocking *bool   `json:"blocking"`
}

// parse reads an exit-0 answer. It must be a JSON object with no error
// member, v the number 1, reason one of koto's, armed a boolean, session a
// string or null, wait null or a wait in shape, and needs a list of needs in
// shape; anything else is unreadable. Members bunki doesn't read are
// ignored.
func parse(stdout []byte) Answer {
	bad := Of(pagedata.WaitUnreadable)
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(stdout, &raw); err != nil || raw == nil {
		return bad
	}
	if _, ok := raw["error"]; ok {
		return bad
	}
	var a answer
	if err := json.Unmarshal(stdout, &a); err != nil {
		return bad
	}
	var v json.Number
	if !decodeNumber(a.V, &v) || v.String() != formatVersion {
		return bad
	}
	var reason string
	if !decodeString(a.Reason, &reason) || !slices.Contains(pagedata.WaitReasons, reason) {
		return bad
	}
	var armed bool
	if isNull(a.Armed) || json.Unmarshal(a.Armed, &armed) != nil {
		return bad
	}
	var session *string
	if _, ok := raw["session"]; !ok {
		return bad
	}
	if !isNull(a.Session) {
		var s string
		if !decodeString(a.Session, &s) {
			return bad
		}
		t := text(s)
		session = &t
	}
	if _, ok := raw["wait"]; !ok {
		return bad
	}
	var w *pagedata.WaitRecord
	unconfirmed := false
	if !isNull(a.Wait) {
		rec, inEffect, ok := parseWait(a.Wait)
		if !ok {
			return bad
		}
		w = &rec
		unconfirmed = inEffect && rec.ActivityHook == pagedata.HookUnseen
	}
	ns, ok := parseNeeds(a.Needs)
	if !ok {
		return bad
	}
	if unconfirmed {
		return Of(pagedata.WaitUnconfirmed)
	}
	return Answer{doc: pagedata.WaitDoc{Status: pagedata.WaitOK, Armed: &armed, Reason: reason, Wait: w, Needs: ns, Session: session}}
}

// parseWait reads koto's wait and says whether it's still in effect.
func parseWait(raw json.RawMessage) (pagedata.WaitRecord, bool, bool) {
	var w wait
	if json.Unmarshal(raw, &w) != nil || w.RecordedAt == nil || w.ActivityHook == nil || w.Items == nil {
		return pagedata.WaitRecord{}, false, false
	}
	if !slices.Contains(pagedata.WaitHooks, *w.ActivityHook) {
		return pagedata.WaitRecord{}, false, false
	}
	rec := pagedata.WaitRecord{RecordedAt: text(*w.RecordedAt), ActivityHook: *w.ActivityHook, Items: []pagedata.WaitItem{}}
	inEffect := isNull(w.EndedAt)
	if !inEffect {
		var at string
		if !decodeString(w.EndedAt, &at) {
			return pagedata.WaitRecord{}, false, false
		}
		at = text(at)
		rec.EndedAt = &at
	}
	for _, r := range *w.Items {
		it, ok := parseItem(r)
		if !ok {
			return pagedata.WaitRecord{}, false, false
		}
		rec.Items = append(rec.Items, it)
	}
	return rec, inEffect, true
}

// parseItem reads one item: an object with a string kind and a met of true,
// false or "unknown", and, for the kinds bunki knows, the target fields
// koto writes for them in shape. A note, when there, is a string.
func parseItem(raw json.RawMessage) (pagedata.WaitItem, bool) {
	var it item
	if json.Unmarshal(raw, &it) != nil || it.Kind == nil {
		return pagedata.WaitItem{}, false
	}
	out := pagedata.WaitItem{Kind: text(*it.Kind)}
	var met any
	if json.Unmarshal(it.Met, &met) != nil {
		return pagedata.WaitItem{}, false
	}
	switch m := met.(type) {
	case bool:
		out.Met = m
	case string:
		if m != pagedata.MetUnknown {
			return pagedata.WaitItem{}, false
		}
		out.Met = m
	default:
		return pagedata.WaitItem{}, false
	}
	if !isNull(it.Note) {
		var note string
		if !decodeString(it.Note, &note) {
			return pagedata.WaitItem{}, false
		}
		out.Note = text(note)
	}
	ok := true
	switch *it.Kind {
	case kindChecks:
		out.Ref, ok = optionalString(it.Ref)
		if ok {
			out.Checks, ok = stringList(it.Checks)
		}
	case kindSession:
		var names []string
		names, ok = stringList(it.Sessions)
		for _, n := range names {
			out.Sessions = append(out.Sessions, pagedata.WaitSession{Name: n})
		}
	case kindNeed:
		out.Needs, ok = stringList(it.Needs)
	case kindEvent:
		out.Event, ok = requiredString(it.Event)
	case kindTime:
		out.At, ok = requiredString(it.At)
	case kindTask:
		out.Task, ok = requiredString(it.Task)
	}
	return out, ok
}

// parseNeeds reads the needs list: each an identity in koto's grammar, a
// kind (one this version doesn't know read as an ask, as koto reads it) and
// whether it holds the session up.
func parseNeeds(raw json.RawMessage) ([]pagedata.WaitNeed, bool) {
	var ns []need
	if isNull(raw) || json.Unmarshal(raw, &ns) != nil {
		return nil, false
	}
	out := []pagedata.WaitNeed{}
	for _, n := range ns {
		if n.Identity == nil || n.NeedKind == nil || n.Blocking == nil || !needIdentity.MatchString(*n.Identity) {
			return nil, false
		}
		kind := pagedata.NeedAsk
		if slices.Contains(pagedata.NeedKinds, *n.NeedKind) {
			kind = *n.NeedKind
		}
		out = append(out, pagedata.WaitNeed{Identity: *n.Identity, NeedKind: kind, Blocking: *n.Blocking})
	}
	return out, true
}

// text is s as the page may show it: invisible and reordering characters
// as escapes, cut at shown.MaxText characters.
func text(s string) string {
	return shown.Show(s).Text
}

// stringList reads a required, non-null list of strings, each through text.
func stringList(raw json.RawMessage) ([]string, bool) {
	var ss []string
	if isNull(raw) || json.Unmarshal(raw, &ss) != nil {
		return nil, false
	}
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = text(s)
	}
	return out, true
}

// requiredString reads a string that must be there.
func requiredString(raw json.RawMessage) (*string, bool) {
	var s string
	if !decodeString(raw, &s) {
		return nil, false
	}
	t := text(s)
	return &t, true
}

// optionalString reads a string that may be left out or null.
func optionalString(raw json.RawMessage) (*string, bool) {
	if isNull(raw) {
		return nil, true
	}
	return requiredString(raw)
}

// decodeString reads raw as a JSON string, not null.
func decodeString(raw json.RawMessage, s *string) bool {
	return !isNull(raw) && json.Unmarshal(raw, s) == nil
}

// decodeNumber reads raw as a JSON number.
func decodeNumber(raw json.RawMessage, n *json.Number) bool {
	if isNull(raw) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return false
	}
	num, ok := v.(json.Number)
	if ok {
		*n = num
	}
	return ok
}

// isNull reports whether a raw value is absent or null.
func isNull(raw json.RawMessage) bool {
	return len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null"
}
