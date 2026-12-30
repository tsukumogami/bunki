// Package needs reads the open needs of the session tree a listed task tops:
// the questions waiting on the person anywhere under the task's koto anchor,
// through `koto decisions open --person owner --at anchor-<session id>
// --format v1` (core/internal/kotorun), and what each one says, through `koto
// decisions content read` (ReadContent). It starts no process and opens no
// file of its own. It decides what the page shows from koto's exit code and
// answer, and every way the read can fail becomes unreadable, so a tree
// whose needs couldn't be read is never shown as having none. The question
// text and each choice come from whichever session raised the need, so they
// pass through core/internal/shown, and a need's raiser is matched to a
// listed task only by the session id in its anchor name, never by a name a
// session chose.
//
// answer.go is the person's side of a need: which options the page may answer
// with (Offer), what stands on a need before and after a press (Stands, through
// `koto decisions history`), and what came of the press (Settle).
package needs

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/shown"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// Reader runs koto's read of one anchor's open needs. kotorun.Runner is the
// real one.
type Reader interface {
	Needs(ctx context.Context, a kotorun.Anchor) (kotorun.Result, error)
}

// koto's exit codes for the read that aren't unreadable outright: 1 is a
// refusal of the read's position, which may say the tree has nothing in
// koto yet, and 2 is a usage error, how a koto without the tree read
// answers its arguments. A store koto couldn't read exits 3, which is
// unreadable like any other code.
const (
	exitRefused = 1
	exitUsage   = 2
)

// The refusal codes that mean the tree has nothing in koto yet: the session
// never raised a need, so koto holds no session or anchor for it.
const (
	codeUnknownSession = "unknown_session"
	codeNoAnchor       = "no_anchor"
)

// formatVersion is the v koto writes in a --format v1 answer.
const formatVersion = 1

// owner is the waiting_on of a need waiting on the person.
const owner = kotorun.Person

// The lifecycle kinds of an item that still waits: raised and open, or
// carried up the tree. A settled one, settled-on-intent among them, is left
// out.
const (
	kindOpen    = "open"
	kindCarried = "carried"
)

// settledKinds are the lifecycle kinds of an item that waits on nobody any
// more. An item of a kind that's neither here nor above is left out as well,
// but isn't said to be settled.
var settledKinds = []string{"settled", "settled-on-intent", "withdrawn", "moot"}

// needIdentity is koto's grammar for a need's identity
// (pagedata.NeedIdentityPattern). An item whose identity doesn't match it
// makes the answer unreadable: the answer isn't koto's.
var needIdentity = regexp.MustCompile(pagedata.NeedIdentityPattern)

// maxName is the longest raiser name kept. koto never writes longer names,
// so a longer one means the answer isn't koto's.
const maxName = 200

// answer is koto's answer under --format v1. A field left out stays nil.
type answer struct {
	V       *int            `json:"v"`
	Items   *[]item         `json:"items"`
	Unread  *[]any          `json:"unread"`
	Covered json.RawMessage `json:"covered"`
}

// refusal is koto's answer when it refuses the read.
type refusal struct {
	V     *int `json:"v"`
	Error *struct {
		Code *string `json:"code"`
	} `json:"error"`
}

// item is the part of one koto item the rules read.
type item struct {
	Identity   *string   `json:"identity"`
	Question   *string   `json:"question"`
	NeedKind   *string   `json:"need_kind"`
	Options    *[]option `json:"options"`
	RaisedBy   *string   `json:"raised_by"`
	WaitingOn  *string   `json:"waiting_on"`
	Kind       *string   `json:"kind"`
	AgeSeconds *int64    `json:"age_seconds"`
}

// option is one of an item's choices.
type option struct {
	Label   *string `json:"label"`
	Meaning *string `json:"meaning"`
}

// Answer is what one read of an anchor found: a status, whether koto said
// part of the tree went unread, whether koto's answer left out the needs
// raised under the anchor's later anchors (FamilyUnread, see parse), and,
// with NeedsOK, the needs to show, each raiser named as koto named it.
// Tasks whose reads share an anchor share one Answer, each getting its own
// document from Doc.
type Answer struct {
	Status       string
	Unread       bool
	FamilyUnread bool
	Needs        []pagedata.Need
	// Elsewhere are the open questions that wait on somebody other than the
	// person, whose addressees Doc matches to the tasks listed.
	Elsewhere []pagedata.Elsewhere
	// Settled are the identities of the questions koto lists as settled.
	Settled []string
	// Raisers are the names of the sessions that raised Needs, each once,
	// in koto's order, built from koto's own raised_by: the only names the
	// raiser route may hand koto's by-name wait read
	// (core/internal/api/raisers.go). A raiser whose name isn't in koto's
	// session-name form gives none, so its needs get no stop mark rather
	// than a wrong one. They never reach the page: Doc leaves them out.
	Raisers []kotorun.SessionName
	// Asks are Needs as reads of their content and presses take them
	// (core/internal/api/contents.go). They never reach the page either.
	Asks []Ask
}

// Ask is one need whose content may be read and which may be answered: its
// identity as koto takes it, its age, the need itself, and the session that
// raised it, empty when its name isn't one koto takes.
type Ask struct {
	ID     kotorun.NeedID
	Age    time.Duration
	Need   pagedata.Need
	Raiser kotorun.SessionName
}

// Doc is the needs document of the task with id taskID, each need's raiser
// matched against the tasks listed now (see RaiserTask).
func (a Answer) Doc(taskID string, listed []tasks.Task) pagedata.Needs {
	doc := pagedata.Needs{Schema: pagedata.NeedsSchema, TaskID: taskID, Status: a.Status, Unread: a.Unread, FamilyUnread: a.FamilyUnread, Needs: []pagedata.Need{}}
	for _, n := range a.Needs {
		n.Choices = append([]pagedata.Choice{}, n.Choices...)
		n.RaisedBy.TaskID = RaiserTask(n.RaisedBy.Name, listed)
		doc.Needs = append(doc.Needs, n)
	}
	for _, q := range a.Elsewhere {
		q.WaitingOn.TaskID = AddresseeTask(q.WaitingOn, listed)
		doc.Elsewhere = append(doc.Elsewhere, q)
	}
	doc.Settled = slices.Clone(a.Settled)
	return doc
}

// AddresseeTask is the id of the listed task a question waits on, or "" when
// it waits on none of them. It goes by the anchor's session id, as RaiserTask
// does, so a person who is named like an anchor is no task.
func AddresseeTask(on pagedata.Addressee, listed []tasks.Task) string {
	if on.Kind != pagedata.AddresseeSession {
		return ""
	}
	return RaiserTask(on.Name, listed)
}

// Moved takes in what now, a later answer that may lack part of the tree,
// says for certain of before's questions: one that now waits on somebody else
// or is settled leaves before's needs, one that came to the person or is settled
// leaves its Elsewhere, and one that's open again its Settled. One that came to
// the person is among the needs then. What now merely leaves out stays, and a need
// that before had nowhere isn't added.
func Moved(before, now Answer) Answer {
	needs, raisers := []pagedata.Need{}, []kotorun.SessionName(nil)
	for _, n := range before.Needs {
		if !names(now.Elsewhere, n.Identity) && !slices.Contains(now.Settled, n.Identity) {
			needs = append(needs, n)
		}
	}
	for _, n := range now.Needs {
		if names(before.Elsewhere, n.Identity) || slices.Contains(before.Settled, n.Identity) {
			needs = append(needs, n)
		}
	}
	for _, r := range slices.Concat(before.Raisers, now.Raisers) {
		if !slices.Contains(raisers, r) && slices.ContainsFunc(needs, func(n pagedata.Need) bool { return n.RaisedBy.Name == r.Arg() }) {
			raisers = append(raisers, r)
		}
	}
	mine := func(identity string) bool {
		return slices.ContainsFunc(now.Needs, func(n pagedata.Need) bool { return n.Identity == identity })
	}
	elsewhere, settled := slices.Clone(now.Elsewhere), slices.Clone(now.Settled)
	for _, q := range before.Elsewhere {
		if !names(now.Elsewhere, q.Identity) && !mine(q.Identity) && !slices.Contains(now.Settled, q.Identity) {
			elsewhere = append(elsewhere, q)
		}
	}
	for _, identity := range before.Settled {
		if !names(now.Elsewhere, identity) && !mine(identity) && !slices.Contains(now.Settled, identity) {
			settled = append(settled, identity)
		}
	}
	before.Needs, before.Raisers, before.Elsewhere, before.Settled = needs, raisers, elsewhere, settled
	return before
}

// names says whether the question with this identity is among those that wait
// on somebody else.
func names(elsewhere []pagedata.Elsewhere, identity string) bool {
	return slices.ContainsFunc(elsewhere, func(q pagedata.Elsewhere) bool { return q.Identity == identity })
}

// Changed are the needs that came, went or say something else between two
// answers. How old a need is, and where it stands among the others, is no
// change.
func Changed(before, after []pagedata.Need) []pagedata.Need {
	was := map[string]pagedata.Need{}
	for _, n := range before {
		was[n.Identity] = n
	}
	var changed []pagedata.Need
	for _, n := range after {
		old, there := was[n.Identity]
		if !there || !same(old, n) {
			changed = append(changed, n)
		}
		delete(was, n.Identity)
	}
	for _, n := range before {
		if _, left := was[n.Identity]; left {
			changed = append(changed, n)
		}
	}
	return changed
}

// same says whether two needs are the same but for their ages. It goes by their
// JSON, so that no field a need is given later can be left out.
func same(a, b pagedata.Need) bool {
	a.AgeSeconds, b.AgeSeconds = 0, 0
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && bytes.Equal(x, y)
}

// AnchorOf decides what it can of a read without koto, for a listed task.
// A task with no harness session id has nothing in koto to read, and one
// whose id doesn't pass niwarun's check can't be named to koto; the first
// answers ok with no needs, the second unreadable. Either way it returns
// false, and koto mustn't run. Otherwise it returns the task's anchor and
// true, and Run decides.
func AnchorOf(task tasks.Task) (kotorun.Anchor, Answer, bool) {
	if task.Session.SessionID == "" {
		return kotorun.Anchor{}, Answer{Status: pagedata.NeedsOK}, false
	}
	id, err := niwarun.NewSessionID(task.Session.SessionID)
	if err != nil {
		return kotorun.Anchor{}, Answer{Status: pagedata.NeedsUnreadable}, false
	}
	return kotorun.AnchorFor(id), Answer{}, true
}

// Run reads the open needs under anchor a and answers from koto's exit code
// and answer:
//
//   - exit 0 with an answer in shape: ok, with the items waiting on the
//     person that are open or carried, and FamilyUnread set when the
//     answer carries no covered (see parse);
//   - exit 2: a koto that refuses the read's flags and can't read the tree
//     at all, update_koto;
//   - exit 1 refusing with unknown_session or no_anchor: ok with no needs;
//   - anything else, a run that failed, was cut at the time limit or printed
//     past the cap included: unreadable.
//
// koto's stderr is never read; nothing is remembered between reads.
func Run(ctx context.Context, koto Reader, a kotorun.Anchor) Answer {
	res, err := koto.Needs(ctx, a)
	if err != nil {
		return Answer{Status: pagedata.NeedsUnreadable}
	}
	switch {
	case res.ExitCode == 0:
		return parse(res.Stdout)
	case res.ExitCode == exitUsage:
		return Answer{Status: pagedata.NeedsUpdateKoto}
	case res.ExitCode == exitRefused && nothingYet(res.Stdout):
		return Answer{Status: pagedata.NeedsOK}
	}
	return Answer{Status: pagedata.NeedsUnreadable}
}

// Read answers the needs document of task, with raisers matched against
// listed: AnchorOf, then Run when AnchorOf says koto runs. The server
// shares one Run among the requests for an anchor instead
// (core/internal/api); Read is the same rules for one request.
func Read(ctx context.Context, koto Reader, task tasks.Task, listed []tasks.Task) pagedata.Needs {
	a, ans, run := AnchorOf(task)
	if run {
		ans = Run(ctx, koto, a)
	}
	return ans.Doc(task.Entry.ID, listed)
}

// nothingYet reports whether a refusal is koto saying it holds no session
// or anchor by that name.
func nothingYet(stdout []byte) bool {
	var r refusal
	if err := json.Unmarshal(stdout, &r); err != nil || r.V == nil || *r.V != formatVersion || r.Error == nil || r.Error.Code == nil {
		return false
	}
	return *r.Error.Code == codeUnknownSession || *r.Error.Code == codeNoAnchor
}

// parse reads an exit-0 answer. One that isn't a JSON object is
// unreadable, and every part the rules read must be in shape, or it's
// unreadable too. An answer in shape with no covered, or a null one, is
// from a koto released before it read an anchor's whole family: it still
// answers for the anchor's own tree but leaves out the needs raised under
// the family's later anchors (anchor-<id>-s2 and on), so it's ok with
// FamilyUnread set. A covered that's there must be a list of strings.
func parse(stdout []byte) Answer {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(stdout, &raw); err != nil || raw == nil {
		return Answer{Status: pagedata.NeedsUnreadable}
	}
	var a answer
	if err := json.Unmarshal(stdout, &a); err != nil {
		return Answer{Status: pagedata.NeedsUnreadable}
	}
	c, ok := raw["covered"]
	family := !ok || isNull(c)
	if !family {
		var covered []string
		if err := json.Unmarshal(a.Covered, &covered); err != nil || covered == nil {
			return Answer{Status: pagedata.NeedsUnreadable}
		}
	}
	if a.V == nil || *a.V != formatVersion || a.Items == nil || a.Unread == nil {
		return Answer{Status: pagedata.NeedsUnreadable}
	}
	out := Answer{Status: pagedata.NeedsOK, Unread: len(*a.Unread) > 0, FamilyUnread: family, Needs: []pagedata.Need{}}
	for _, it := range *a.Items {
		if it.Identity == nil || it.WaitingOn == nil || !needIdentity.MatchString(*it.Identity) {
			return Answer{Status: pagedata.NeedsUnreadable}
		}
		if it.Kind == nil || (*it.Kind != kindOpen && *it.Kind != kindCarried) {
			if it.Kind != nil && slices.Contains(settledKinds, *it.Kind) {
				out.Settled = append(out.Settled, *it.Identity)
			}
			continue
		}
		if *it.WaitingOn != owner {
			out.Elsewhere = append(out.Elsewhere, pagedata.Elsewhere{Identity: *it.Identity, WaitingOn: addressee(*it.WaitingOn)})
			continue
		}
		n, ok := need(it)
		if !ok {
			return Answer{Status: pagedata.NeedsUnreadable}
		}
		// This is the one place a NeedID is built, as below for a SessionName:
		// from the identity koto itself wrote for a need it says waits on the
		// person.
		id, err := kotorun.NewNeedID(*it.Identity)
		if err != nil {
			return Answer{Status: pagedata.NeedsUnreadable}
		}
		out.Needs = append(out.Needs, n)
		// This is the one place a SessionName is built (readonlycheck's
		// ctor-caller rule): from the raised_by koto itself wrote for a need
		// it says waits on the person, so a name the raiser route can read
		// is always one koto named as a raiser of this tree.
		sn, err := kotorun.NewSessionName(*it.RaisedBy)
		if err == nil && !slices.Contains(out.Raisers, sn) {
			out.Raisers = append(out.Raisers, sn)
		}
		out.Asks = append(out.Asks, Ask{ID: id, Age: time.Duration(*it.AgeSeconds) * time.Second, Need: n, Raiser: sn})
	}
	return out
}

// addressee is whom koto's waiting_on names when it isn't the person:
// session:<name> and anchor:<name> are both a session, person:<handle> is
// another person, and anything else can't be told. A name that couldn't be
// shown as it is is left out, so it matches no task either.
func addressee(waitingOn string) pagedata.Addressee {
	prefix, name, _ := strings.Cut(waitingOn, ":")
	kind := pagedata.AddresseeUnknown
	switch prefix {
	case "session", "anchor":
		kind = pagedata.AddresseeSession
	case "person":
		kind = pagedata.AddresseePerson
	}
	if kind == pagedata.AddresseeUnknown || !shownName(name) {
		name = ""
	}
	return pagedata.Addressee{Kind: kind, Name: name}
}

// need is a kept item as the page gets it, or false when it isn't koto's:
// raised_by must be there and a shown name, age_seconds there and not
// negative, and every choice must carry both its label and its meaning.
// The question and the options may be left out; a need without them shows
// an empty question and no choices.
func need(it item) (pagedata.Need, bool) {
	if it.RaisedBy == nil || !shownName(*it.RaisedBy) || it.AgeSeconds == nil || *it.AgeSeconds < 0 {
		return pagedata.Need{}, false
	}
	question := ""
	if it.Question != nil {
		question = *it.Question
	}
	text := shown.Show(question)
	n := pagedata.Need{
		Identity:   *it.Identity,
		NeedKind:   needKind(it.NeedKind),
		Text:       text.Text,
		Shortened:  text.Shortened,
		FullText:   text.Full,
		NotifyText: shown.Notify(question),
		Choices:    []pagedata.Choice{},
		RaisedBy:   pagedata.NeedRaiser{Name: *it.RaisedBy},
		AgeSeconds: int(*it.AgeSeconds),
		Content:    pagedata.NeedContent{Status: pagedata.ContentReading},
	}
	if it.Options != nil {
		for _, o := range *it.Options {
			if o.Label == nil || o.Meaning == nil {
				return pagedata.Need{}, false
			}
			label, meaning := shown.Show(*o.Label), shown.Show(*o.Meaning)
			n.Choices = append(n.Choices, pagedata.Choice{
				Label: label.Text, LabelShortened: label.Shortened, LabelFullText: label.Full,
				Meaning: meaning.Text, MeaningShortened: meaning.Shortened, MeaningFullText: meaning.Full,
				Stored: *o.Label,
			})
		}
	}
	return n, true
}

// needKind is the kind of need koto gave, or ask when it gave none or one
// this version doesn't know, as koto itself reads such a need.
func needKind(k *string) string {
	if k != nil {
		switch *k {
		case pagedata.NeedAction, pagedata.NeedCheck, pagedata.NeedReview:
			return *k
		}
	}
	return pagedata.NeedAsk
}

// RaiserTask is the id of the listed task a need's raiser is, or "" when
// it's none of them. A raiser named anchor-<id>, or anchor-<id>-s<n> for a
// later anchor of the same family, is the listed task whose harness session
// id is <id>, when just one listed task has it; kotorun.AnchorSessions reads
// the name, and a session id that is itself the whole rest of the name wins
// over one read as a later anchor's. Nothing else matches, a session's
// display name least of all, so a session can't borrow another's mark.
func RaiserTask(name string, listed []tasks.Task) string {
	for _, sid := range kotorun.AnchorSessions(name) {
		if id := taskWithSession(sid, listed); id != "" {
			return id
		}
	}
	return ""
}

// taskWithSession is the id of the one listed task whose harness session id
// is sid and passes niwarun's check, or "" when there's none, or more than
// one, so the match never depends on the order tasks are listed in.
func taskWithSession(sid string, listed []tasks.Task) string {
	if _, err := niwarun.NewSessionID(sid); err != nil {
		return ""
	}
	found := ""
	for _, t := range listed {
		if t.Session.SessionID != sid {
			continue
		}
		if found != "" {
			return ""
		}
		found = t.Entry.ID
	}
	return found
}

// isNull reports whether a raw value is absent or null.
func isNull(raw json.RawMessage) bool {
	return len(raw) == 0 || strings.TrimSpace(string(raw)) == "null"
}

// shownName reports whether s may be shown as a session name: not empty, valid UTF-8, at most maxName characters, and plain
// (shown.Plain), so it gets the same escaping rules as the question text.
func shownName(s string) bool {
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxName {
		return false
	}
	return shown.Plain(s)
}
