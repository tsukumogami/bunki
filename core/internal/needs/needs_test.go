package needs

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/shown"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// fakeKoto answers every read with res and err, and notes the anchors it
// was asked for.
type fakeKoto struct {
	res     kotorun.Result
	err     error
	anchors []string
}

func (k *fakeKoto) Needs(_ context.Context, a kotorun.Anchor) (kotorun.Result, error) {
	k.anchors = append(k.anchors, a.Arg())
	return k.res, k.err
}

const topSession = "7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b"

// top is the listed task whose tree is read.
var top = task("t-top", topSession)

func task(id, session string) tasks.Task {
	return tasks.Task{Entry: pagedata.TaskEntry{ID: id}, Session: tasks.Session{SessionID: session}}
}

// openNeed is one open ask waiting on the person, raised by the top
// session's anchor, as koto prints it.
const openNeed = `{"identity":"anchor-` + topSession + `/000000000001","question":"Ship it?","need_kind":"ask",` +
	`"options":[{"label":"Yes","meaning":"confirmed"},{"label":"No","meaning":"declined","description":"not yet"}],` +
	`"raised_by":"anchor-` + topSession + `","machine":"m1","age_seconds":42,"waiting_on":"person:owner","kind":"open",` +
	`"raiser_ended":false,"key":null,"links":[],"anomalies":[],"need":null,"recipient":null}`

func okAnswer(items ...string) string {
	return `{"v":1,"items":[` + strings.Join(items, ",") + `],"unread":[],"limits":[],"covered":["anchor-` + topSession + `"]}`
}

var shipIt = pagedata.Need{
	Identity:   "anchor-" + topSession + "/000000000001",
	NeedKind:   pagedata.NeedAsk,
	Text:       "Ship it?",
	NotifyText: "Ship it?",
	Choices: []pagedata.Choice{
		{Label: "Yes", Meaning: "confirmed", Stored: "Yes"},
		{Label: "No", Meaning: "declined", Stored: "No"},
	},
	RaisedBy:   pagedata.NeedRaiser{Name: "anchor-" + topSession, TaskID: "t-top"},
	AgeSeconds: 42,
	Content:    pagedata.NeedContent{Status: pagedata.ContentReading},
}

func read(t *testing.T, k *fakeKoto, listed ...tasks.Task) pagedata.Needs {
	t.Helper()
	doc := Read(context.Background(), k, top, append([]tasks.Task{top}, listed...))
	if doc.Schema != pagedata.NeedsSchema || doc.TaskID != "t-top" || doc.Needs == nil {
		t.Fatalf("Read = %+v, want the %s document of t-top with a needs list", doc, pagedata.NeedsSchema)
	}
	return doc
}

// TestReadMapsEachRowOfTheTable runs one fixture for each way koto can
// answer, in the order of the table in Run's doc.
func TestReadMapsEachRowOfTheTable(t *testing.T) {
	big := okAnswer(openNeed)
	for _, c := range []struct {
		name   string
		res    kotorun.Result
		err    error
		status string
		needs  []pagedata.Need
	}{
		{"exit 0 in shape with covered is ok with the needs", kotorun.Result{Stdout: []byte(okAnswer(openNeed))}, nil, pagedata.NeedsOK, []pagedata.Need{shipIt}},
		{"exit 2 is update_koto", kotorun.Result{ExitCode: 2}, nil, pagedata.NeedsUpdateKoto, nil},
		{"exit 1 unknown_session is ok with none", kotorun.Result{ExitCode: 1, Stdout: []byte(`{"v":1,"error":{"code":"unknown_session","message":"no session"}}`)}, nil, pagedata.NeedsOK, nil},
		{"exit 1 no_anchor is ok with none", kotorun.Result{ExitCode: 1, Stdout: []byte(`{"v":1,"error":{"code":"no_anchor","message":"no anchor"}}`)}, nil, pagedata.NeedsOK, nil},
		{"exit 3 is unreadable", kotorun.Result{ExitCode: 3, Stdout: []byte(`{"v":1,"error":{"code":"store_unreadable","message":"denied"}}`)}, nil, pagedata.NeedsUnreadable, nil},
		{"exit 1 with another code is unreadable", kotorun.Result{ExitCode: 1, Stdout: []byte(`{"v":1,"error":{"code":"bad_position","message":"?"}}`)}, nil, pagedata.NeedsUnreadable, nil},
		{"exit 1 with no refusal is unreadable", kotorun.Result{ExitCode: 1, Stdout: []byte("error: something\n")}, nil, pagedata.NeedsUnreadable, nil},
		{"another exit is unreadable", kotorun.Result{ExitCode: 4, Stdout: []byte(big)}, nil, pagedata.NeedsUnreadable, nil},
		{"the 3-second cut is unreadable", kotorun.Result{}, errors.New("koto didn't finish within 3s"), pagedata.NeedsUnreadable, nil},
		{"past the cap is unreadable", kotorun.Result{}, kotorun.ErrAnswerTooLarge, pagedata.NeedsUnreadable, nil},
		{"no koto is unreadable", kotorun.Result{}, kotorun.ErrNotFound, pagedata.NeedsUnreadable, nil},
		{"malformed JSON is unreadable", kotorun.Result{Stdout: []byte(`{"v":1,"items":[`)}, nil, pagedata.NeedsUnreadable, nil},
		{"an answer that isn't an object is unreadable", kotorun.Result{Stdout: []byte(`[]`)}, nil, pagedata.NeedsUnreadable, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			k := &fakeKoto{res: c.res, err: c.err}
			doc := read(t, k)
			want := c.needs
			if want == nil {
				want = []pagedata.Need{}
			}
			if doc.Status != c.status || !reflect.DeepEqual(doc.Needs, want) || doc.Unread || doc.FamilyUnread {
				t.Fatalf("Read = %+v, want %s with %+v", doc, c.status, want)
			}
			if len(k.anchors) != 1 || k.anchors[0] != "anchor-"+topSession {
				t.Fatalf("koto was asked for %q, want anchor-%s once", k.anchors, topSession)
			}
		})
	}

	// A koto released before it read an anchor's whole family answers in
	// shape with no covered: ok, its items kept and checked as any answer's
	// are, with family_unread set.
	for _, c := range []struct {
		name   string
		answer string
		needs  []pagedata.Need
	}{
		{"exit 0 without covered is ok with the needs and family_unread", `{"v":1,"items":[` + openNeed + `],"unread":[],"limits":[]}`, []pagedata.Need{shipIt}},
		{"exit 0 with a null covered is ok with family_unread", `{"v":1,"items":[],"unread":[],"limits":[],"covered":null}`, []pagedata.Need{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := read(t, &fakeKoto{res: kotorun.Result{Stdout: []byte(c.answer)}})
			if doc.Status != pagedata.NeedsOK || !doc.FamilyUnread || doc.Unread || !reflect.DeepEqual(doc.Needs, c.needs) {
				t.Fatalf("Read = %+v, want ok with %+v and family_unread", doc, c.needs)
			}
		})
	}
	t.Run("an answer without covered is still held to the shape", func(t *testing.T) {
		for _, answer := range []string{
			`{"items":[],"unread":[]}`,
			`{"v":1,"unread":[]}`,
			`{"v":1,"items":[]}`,
			`{"v":1,"items":[` + kotoItem(map[string]string{"identity": `"not an identity"`}) + `],"unread":[]}`,
		} {
			doc := read(t, &fakeKoto{res: kotorun.Result{Stdout: []byte(answer)}})
			if doc.Status != pagedata.NeedsUnreadable || doc.FamilyUnread {
				t.Fatalf("Read of %s = %+v, want unreadable without family_unread", answer, doc)
			}
		}
	})
	t.Run("family_unread is left out of the document when false", func(t *testing.T) {
		b, err := json.Marshal(read(t, &fakeKoto{res: kotorun.Result{Stdout: []byte(okAnswer(openNeed))}}))
		if err != nil || strings.Contains(string(b), "family_unread") {
			t.Fatalf("document %s (%v) names family_unread", b, err)
		}
	})

	t.Run("a task with no harness session id is ok with none, without koto", func(t *testing.T) {
		k := &fakeKoto{res: kotorun.Result{Stdout: []byte(okAnswer(openNeed))}}
		bare := task("t-bare", "")
		doc := Read(context.Background(), k, bare, []tasks.Task{bare})
		if doc.Status != pagedata.NeedsOK || len(doc.Needs) != 0 || doc.Needs == nil || doc.TaskID != "t-bare" {
			t.Fatalf("Read = %+v, want ok with an empty needs list", doc)
		}
		if len(k.anchors) != 0 {
			t.Fatalf("koto ran for %q", k.anchors)
		}
	})
	t.Run("a task whose session id can't be named to koto is unreadable, without koto", func(t *testing.T) {
		k := &fakeKoto{}
		odd := task("t-odd", "-rf")
		doc := Read(context.Background(), k, odd, []tasks.Task{odd})
		if doc.Status != pagedata.NeedsUnreadable || len(doc.Needs) != 0 || len(k.anchors) != 0 {
			t.Fatalf("Read = %+v after koto ran for %q, want unreadable without koto", doc, k.anchors)
		}
	})
}

// kotoItem is openNeed with fields replaced: each key is set to its raw JSON
// value, or left out when that is "".
func kotoItem(fields map[string]string) string {
	order := []string{"identity", "question", "need_kind", "options", "raised_by", "age_seconds", "waiting_on", "kind"}
	base := map[string]string{
		"identity":    `"anchor-` + topSession + `/000000000001"`,
		"question":    `"Ship it?"`,
		"need_kind":   `"ask"`,
		"options":     `[{"label":"Yes","meaning":"confirmed"},{"label":"No","meaning":"declined"}]`,
		"raised_by":   `"anchor-` + topSession + `"`,
		"age_seconds": `42`,
		"waiting_on":  `"person:owner"`,
		"kind":        `"open"`,
	}
	for k, v := range fields {
		base[k] = v
	}
	var parts []string
	for _, k := range order {
		if base[k] != "" {
			parts = append(parts, `"`+k+`":`+base[k])
		}
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func readItems(t *testing.T, unread string, items ...string) pagedata.Needs {
	t.Helper()
	answer := `{"v":1,"items":[` + strings.Join(items, ",") + `],"unread":` + unread + `,"limits":[],"covered":["anchor-` + topSession + `","anchor-` + topSession + `-s2"]}`
	return read(t, &fakeKoto{res: kotorun.Result{Stdout: []byte(answer)}})
}

func identities(doc pagedata.Needs) []string {
	ids := []string{}
	for _, n := range doc.Needs {
		ids = append(ids, n.Identity)
	}
	return ids
}

// Only needs waiting on the person that are open or carried are kept, in
// koto's order; settled ones, settled-on-intent among them, and those
// waiting on a session or another person are left out.
func TestReadKeepsOnlyOpenNeedsWaitingOnThePerson(t *testing.T) {
	doc := readItems(t, `[]`,
		kotoItem(map[string]string{"identity": `"s/000000000001"`}),
		kotoItem(map[string]string{"identity": `"s/000000000002"`, "kind": `"carried"`}),
		kotoItem(map[string]string{"identity": `"s/000000000003"`, "kind": `"settled"`}),
		kotoItem(map[string]string{"identity": `"s/000000000004"`, "kind": `"settled-on-intent"`}),
		kotoItem(map[string]string{"identity": `"s/000000000005"`, "kind": `null`}),
		kotoItem(map[string]string{"identity": `"s/000000000006"`, "waiting_on": `"session:anchor-x.child"`}),
		kotoItem(map[string]string{"identity": `"s/000000000007"`, "waiting_on": `"anchor:anchor-x"`}),
		kotoItem(map[string]string{"identity": `"s/000000000008"`, "waiting_on": `"person:someone"`}),
	)
	if want := []string{"s/000000000001", "s/000000000002"}; doc.Status != pagedata.NeedsOK || !reflect.DeepEqual(identities(doc), want) {
		t.Fatalf("Read kept %q (%s), want %q", identities(doc), doc.Status, want)
	}
}

// The document names each open question that waits on somebody else, and whom
// it waits on: a session by its own name or by its anchor's, matched to a
// listed task by the anchor's session id alone. None of them is a need, a
// raiser or an ask, so nothing counts them or reads what they say.
func TestReadNamesWhomAnotherQuestionWaitsOn(t *testing.T) {
	const child = "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"
	listed := task("t-child", child)
	listed.Entry.Name, listed.Session.SessionName = "worker", "worker"
	for _, c := range []struct {
		name, waitingOn, kind string
		want                  *pagedata.Addressee
	}{
		{"a session by its anchor's name", "session:anchor-" + child, "open", &pagedata.Addressee{Kind: "session", Name: "anchor-" + child, TaskID: "t-child"}},
		{"an anchor", "anchor:anchor-" + child, "open", &pagedata.Addressee{Kind: "session", Name: "anchor-" + child, TaskID: "t-child"}},
		{"a later anchor of a session", "anchor:anchor-" + child + "-s2", "open", &pagedata.Addressee{Kind: "session", Name: "anchor-" + child + "-s2", TaskID: "t-child"}},
		{"a question carried up to a session", "session:anchor-" + child, "carried", &pagedata.Addressee{Kind: "session", Name: "anchor-" + child, TaskID: "t-child"}},
		{"a session that isn't listed", "session:anchor-gone", "open", &pagedata.Addressee{Kind: "session", Name: "anchor-gone"}},
		{"a workflow run", "session:execute-it", "open", &pagedata.Addressee{Kind: "session", Name: "execute-it"}},
		{"a session koto names as a listed one is called", "session:worker", "open", &pagedata.Addressee{Kind: "session", Name: "worker"}},
		{"another person", "person:someone", "open", &pagedata.Addressee{Kind: "person", Name: "someone"}},
		{"a person named like an anchor", "person:anchor-" + child, "open", &pagedata.Addressee{Kind: "person", Name: "anchor-" + child}},
		{"a name with a hidden character", `session:anchor-a\u202eb`, "open", &pagedata.Addressee{Kind: "session"}},
		{"no name", "session:", "open", &pagedata.Addressee{Kind: "session"}},
		{"a kind of addressee bunki doesn't know", "team:ops", "open", &pagedata.Addressee{Kind: "unknown"}},
		{"nothing koto would write", "", "open", &pagedata.Addressee{Kind: "unknown"}},
		{"a settled question", "session:anchor-" + child, "settled-on-intent", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			item := kotoItem(map[string]string{"waiting_on": `"` + c.waitingOn + `"`, "kind": `"` + c.kind + `"`})
			a := Run(context.Background(), &fakeKoto{res: kotorun.Result{Stdout: []byte(okAnswer(item))}}, kotorun.Anchor{})
			doc := a.Doc("t-top", []tasks.Task{top, listed})
			var want []pagedata.Elsewhere
			if c.want != nil {
				want = []pagedata.Elsewhere{{Identity: "anchor-" + topSession + "/000000000001", WaitingOn: *c.want}}
			}
			if doc.Status != pagedata.NeedsOK || !reflect.DeepEqual(doc.Elsewhere, want) {
				t.Fatalf("Doc = %+v, want ok with elsewhere %+v", doc, want)
			}
			if len(doc.Needs) != 0 || len(a.Raisers) != 0 || len(a.Asks) != 0 {
				t.Fatalf("a question for somebody else gave needs %+v, raisers %v and asks %v", doc.Needs, a.Raisers, a.Asks)
			}
		})
	}
	b, err := json.Marshal(readItems(t, `[]`, kotoItem(nil)))
	if err != nil || strings.Contains(string(b), "elsewhere") || strings.Contains(string(b), "settled") {
		t.Fatalf("document %s (%v) names elsewhere or settled with nothing in it", b, err)
	}
}

// A question koto lists as settled waits on nobody, whomever it was for: the
// document names it as settled, and as nothing else. One of a kind bunki doesn't
// know isn't said to be settled.
func TestReadNamesSettledQuestions(t *testing.T) {
	for kind, settled := range map[string]bool{
		"settled": true, "settled-on-intent": true, "withdrawn": true, "moot": true,
		"open": false, "carried": false, "from-a-later-koto": false,
	} {
		for _, on := range []string{"person:owner", "session:anchor-x", "anchor:anchor-x"} {
			doc := readItems(t, `[]`, kotoItem(map[string]string{"kind": `"` + kind + `"`, "waiting_on": `"` + on + `"`}))
			if doc.Status != pagedata.NeedsOK || (len(doc.Settled) == 1) != settled {
				t.Errorf("%s for %s: settled is %q (%s), want it named %t", kind, on, doc.Settled, doc.Status, settled)
			}
			if settled && len(doc.Needs)+len(doc.Elsewhere) != 0 {
				t.Errorf("%s for %s still waits: needs %+v, elsewhere %+v", kind, on, doc.Needs, doc.Elsewhere)
			}
		}
	}
}

// A koto that doesn't say whom its questions wait on answers out of shape, so
// the page is told that they can't be read, and never that they're the
// person's.
func TestReadWithNoAddresseeIsUnreadable(t *testing.T) {
	for _, raw := range []string{"", `null`} {
		doc := readItems(t, `[]`, kotoItem(map[string]string{"waiting_on": raw}))
		if doc.Status != pagedata.NeedsUnreadable || len(doc.Needs) != 0 || len(doc.Elsewhere) != 0 {
			t.Fatalf("Read with waiting_on %q = %+v, want unreadable with nothing", raw, doc)
		}
	}
}

func TestReadNeedKinds(t *testing.T) {
	for _, c := range []struct{ raw, want string }{
		{`"ask"`, pagedata.NeedAsk},
		{`"action"`, pagedata.NeedAction},
		{`"check"`, pagedata.NeedCheck},
		{`"review"`, pagedata.NeedReview},
		{"", pagedata.NeedAsk},
		{`null`, pagedata.NeedAsk},
		{`"wish"`, pagedata.NeedAsk},
	} {
		doc := readItems(t, `[]`, kotoItem(map[string]string{"need_kind": c.raw}))
		if len(doc.Needs) != 1 || doc.Needs[0].NeedKind != c.want {
			t.Errorf("need_kind %s read as %+v, want %s", c.raw, doc.Needs, c.want)
		}
	}
}

func TestReadUnreadIsSetWhenKotosListIsNotEmpty(t *testing.T) {
	if doc := readItems(t, `[]`, kotoItem(nil)); doc.Unread {
		t.Fatal("unread set with koto's list empty")
	}
	doc := readItems(t, `[{"session":"anchor-x.child","reason":"io"}]`, kotoItem(nil))
	if !doc.Unread || doc.Status != pagedata.NeedsOK || len(doc.Needs) != 1 {
		t.Fatalf("Read = %+v, want ok and unread with the need", doc)
	}
	doc = readItems(t, `[{"session":"anchor-x.child"}]`)
	if !doc.Unread || len(doc.Needs) != 0 {
		t.Fatalf("Read = %+v, want unread with no needs", doc)
	}
}

// The question and each choice's label and meaning pass through shown:
// invisible characters become escapes and a long text is cut, the whole
// escaped text kept beside it.
func TestReadShowsTextAndChoicesThroughShown(t *testing.T) {
	long := strings.Repeat("a", shown.MaxText+5)
	doc := readItems(t, `[]`, kotoItem(map[string]string{
		"question": `"Approve\u202e this?` + long + `"`,
		"options":  `[{"label":"Yes\u200b","meaning":"` + long + `"}]`,
	}))
	if len(doc.Needs) != 1 {
		t.Fatalf("Read = %+v, want one need", doc)
	}
	n := doc.Needs[0]
	q := shown.Show("Approve\u202e this?" + long)
	if n.Text != q.Text || !n.Shortened || n.FullText != q.Full || !strings.Contains(n.Text, `\u202e`) {
		t.Fatalf("need text = %q shortened %v, want %q shortened", n.Text, n.Shortened, q.Text)
	}
	label, meaning := shown.Show("Yes\u200b"), shown.Show(long)
	want := []pagedata.Choice{{Label: label.Text, Meaning: meaning.Text, MeaningShortened: true, MeaningFullText: meaning.Full, Stored: "Yes\u200b"}}
	if !reflect.DeepEqual(n.Choices, want) || n.Choices[0].Label != `Yes\u200b` {
		t.Fatalf("choices = %+v, want %+v", n.Choices, want)
	}

	doc = readItems(t, `[]`, kotoItem(map[string]string{"question": `null`, "options": ""}))
	if len(doc.Needs) != 1 || doc.Needs[0].Text != "" || doc.Needs[0].Choices == nil || len(doc.Needs[0].Choices) != 0 {
		t.Fatalf("a need with no question or options = %+v, want empty text and no choices", doc.Needs)
	}
}

// A need's raiser maps to a listed task only by the session id in its
// anchor name: anchor-<id> and anchor-<id>-s<n> do; a lookalike, a display
// name and an anchor of a session nobody lists don't.
func TestRaiserMapsToAListedTaskByAnchorOnly(t *testing.T) {
	const child = "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"
	named := tasks.Task{Entry: pagedata.TaskEntry{ID: "t-named", Name: "anchor-" + child + "-x"}, Session: tasks.Session{SessionID: "other-session", SessionName: "anchor-" + child + "-x"}}
	listed := []tasks.Task{top, task("t-child", child), task("t-s", "abc-s2"), task("t-abc", "abc"), named, task("t-sh1", "shared"), task("t-sh2", "shared"), task("t-bad", "a b")}
	for _, c := range []struct{ raiser, want string }{
		{"anchor-" + child, "t-child"},
		{"anchor-" + child + "-s2", "t-child"},
		{"anchor-" + child + "-s10", "t-child"},
		{"anchor-" + topSession + "-s3", "t-top"},
		// The whole rest of the name as a session id wins over a later
		// anchor's reading of it.
		{"anchor-abc-s2", "t-s"},
		{"anchor-abc-s3", "t-abc"},
		// Lookalikes.
		{"anchor-" + child + "-s1", ""},
		{"anchor-" + child + "-s02", ""},
		{"anchor-" + child + "-s", ""},
		{"anchor-" + child + "-x", ""},
		{"anchor-" + child + ".child", ""},
		{"anchor-" + strings.ToUpper(child), ""},
		{"Anchor-" + child, ""},
		{"xanchor-" + child, ""},
		{child, ""},
		{"anchor-", ""},
		// A rest that can't be a session id, though a listed task has it for one.
		{"anchor-a b", ""},
		// A display name.
		{"t-child", ""},
		// A session id two listed tasks share.
		{"anchor-shared", ""},
		{"anchor-shared-s2", ""},
		// An anchor of a session nobody lists.
		{"anchor-9d8c7b6a-5f4e-4d3c-8b2a-1f0e9d8c7b6a", ""},
	} {
		doc := Answer{Status: pagedata.NeedsOK, Needs: []pagedata.Need{{Identity: "q", RaisedBy: pagedata.NeedRaiser{Name: c.raiser}}}}.Doc("t-top", listed)
		if got := doc.Needs[0].RaisedBy; got.Name != c.raiser || got.TaskID != c.want {
			t.Errorf("raiser %q mapped to %+v, want task %q", c.raiser, got, c.want)
		}
	}
}

// Doc gives each task its own copy: a raiser matched for one request isn't
// written into the shared answer.
func TestDocLeavesTheSharedAnswerAlone(t *testing.T) {
	a := Answer{Status: pagedata.NeedsOK, Needs: []pagedata.Need{{Identity: "q", RaisedBy: pagedata.NeedRaiser{Name: "anchor-" + topSession}, Choices: []pagedata.Choice{{Label: "a"}}}}}
	doc := a.Doc("t-top", []tasks.Task{top})
	doc.Needs[0].Choices[0].Label = "changed"
	if a.Needs[0].RaisedBy.TaskID != "" || a.Needs[0].Choices[0].Label != "a" {
		t.Fatalf("the shared answer changed: %+v", a.Needs[0])
	}
	if other := a.Doc("t-other", nil); other.Needs[0].RaisedBy.TaskID != "" {
		t.Fatalf("a document with no listed tasks mapped the raiser: %+v", other.Needs[0].RaisedBy)
	}
}

// A need that came, one that went and one that says something else have changed.
// One that's older, or elsewhere in the list, hasn't.
func TestChangedNeeds(t *testing.T) {
	need := func(identity, text string, age int) pagedata.Need {
		return pagedata.Need{Identity: identity, Text: text, AgeSeconds: age}
	}
	changed := Changed(
		[]pagedata.Need{need("goes", "a", 1), need("stays", "b", 1), need("says", "c", 1)},
		[]pagedata.Need{need("says", "d", 9), need("stays", "b", 9), need("comes", "e", 0)})
	var got []string
	for _, n := range changed {
		got = append(got, n.Identity+" "+n.Text)
	}
	if want := []string{"says d", "comes e", "goes a"}; !slices.Equal(got, want) {
		t.Errorf("the changed needs are %q, want %q", got, want)
	}
}

// Any part of a kept item the page shows that's missing or isn't koto's
// makes the answer unreadable, as does an answer out of shape; a dropped
// item needs only its identity, in koto's grammar, and waiting_on.
func TestReadOutOfShapeIsUnreadable(t *testing.T) {
	for name, items := range map[string][]string{
		"no identity":                     {kotoItem(map[string]string{"identity": ""})},
		"an empty identity":               {kotoItem(map[string]string{"identity": `""`})},
		"an identity with a control":      {kotoItem(map[string]string{"identity": `"q\n1"`})},
		"an identity with a bidi mark":    {kotoItem(map[string]string{"identity": `"q\u202e1"`})},
		"an identity past 200":            {kotoItem(map[string]string{"identity": `"` + strings.Repeat("q", 201) + `"`})},
		"an identity with no decision id": {kotoItem(map[string]string{"identity": `"anchor-x"`})},
		"an 11-digit decision id":         {kotoItem(map[string]string{"identity": `"anchor-x/00000000001"`})},
		"a decision id that isn't digits": {kotoItem(map[string]string{"identity": `"anchor-x/q00000000001"`})},
		"a raiser id past 128":            {kotoItem(map[string]string{"identity": `"` + strings.Repeat("a", 129) + `/000000000001"`})},
		"a raiser id starting with a dot": {kotoItem(map[string]string{"identity": `".x/000000000001"`})},
		"a dropped item off the grammar":  {kotoItem(map[string]string{"identity": `"q-dropped"`, "kind": `"settled"`})},
		"no waiting_on":                   {kotoItem(map[string]string{"waiting_on": ""})},
		"no raiser":                       {kotoItem(map[string]string{"raised_by": ""})},
		"a raiser with a control":         {kotoItem(map[string]string{"raised_by": `"anchor-x\u0007"`})},
		"no age":                          {kotoItem(map[string]string{"age_seconds": ""})},
		"a negative age":                  {kotoItem(map[string]string{"age_seconds": `-1`})},
		"an age that isn't a number":      {kotoItem(map[string]string{"age_seconds": `"42"`})},
		"a choice with no label":          {kotoItem(map[string]string{"options": `[{"meaning":"confirmed"}]`})},
		"a choice with no meaning":        {kotoItem(map[string]string{"options": `[{"label":"Yes"}]`})},
		"a question that's an object":     {kotoItem(map[string]string{"question": `{"text":"x"}`})},
		"a dropped item with no identity": {kotoItem(map[string]string{"identity": "", "waiting_on": `"session:x"`})},
	} {
		t.Run(name, func(t *testing.T) {
			doc := readItems(t, `[]`, append([]string{kotoItem(map[string]string{"identity": `"s/000000000099"`})}, items...)...)
			if doc.Status != pagedata.NeedsUnreadable || len(doc.Needs) != 0 {
				t.Fatalf("Read = %+v, want unreadable with no needs", doc)
			}
		})
	}
	for name, answer := range map[string]string{
		"no v":                      `{"items":[],"unread":[],"covered":[]}`,
		"v 2":                       `{"v":2,"items":[],"unread":[],"covered":[]}`,
		"no items":                  `{"v":1,"unread":[],"covered":[]}`,
		"items that aren't a list":  `{"v":1,"items":{},"unread":[],"covered":[]}`,
		"no unread":                 `{"v":1,"items":[],"covered":[]}`,
		"covered that isn't a list": `{"v":1,"items":[],"unread":[],"covered":"anchor-x"}`,
		"covered of numbers":        `{"v":1,"items":[],"unread":[],"covered":[1]}`,
	} {
		t.Run(name, func(t *testing.T) {
			doc := read(t, &fakeKoto{res: kotorun.Result{Stdout: []byte(answer)}})
			if doc.Status != pagedata.NeedsUnreadable {
				t.Fatalf("Read of %s = %+v, want unreadable", answer, doc)
			}
		})
	}
	t.Run("an empty covered list is in shape", func(t *testing.T) {
		doc := read(t, &fakeKoto{res: kotorun.Result{Stdout: []byte(`{"v":1,"items":[],"unread":[],"limits":[],"covered":[]}`)}})
		if doc.Status != pagedata.NeedsOK || len(doc.Needs) != 0 {
			t.Fatalf("Read = %+v, want ok with none", doc)
		}
	})
}

// unplain holds one character of each class shown.Plain refuses, the ones
// Show escapes beyond control and format characters included.
var unplain = map[string]string{
	"a control":                     "\u0007",
	"a bidirectional override":      "\u202e",
	"a zero-width space":            "\u200b",
	"a line separator":              "\u2028",
	"the replacement character":     "\ufffd",
	"a variation selector":          "\ufe0f",
	"a Hangul choseong filler":      "\u115f",
	"a Hangul jungseong filler":     "\u1160",
	"the Hangul filler":             "\u3164",
	"the halfwidth Hangul filler":   "\uffa0",
	"the combining grapheme joiner": "\u034f",
	"the braille blank":             "\u2800",
}

// An identity or raiser name holding any character the question text would
// show escaped makes the answer unreadable, since names are shown as they
// are.
func TestNamesMustBePlain(t *testing.T) {
	for class, r := range unplain {
		for _, field := range []string{"identity", "raised_by"} {
			t.Run(field+" with "+class, func(t *testing.T) {
				value := "anchor-" + topSession + r
				if field == "identity" {
					value += "/000000000001"
				}
				name, err := json.Marshal(value)
				if err != nil {
					t.Fatal(err)
				}
				doc := readItems(t, `[]`, kotoItem(map[string]string{field: string(name)}))
				if doc.Status != pagedata.NeedsUnreadable || len(doc.Needs) != 0 {
					t.Fatalf("Read = %+v, want unreadable with no needs", doc)
				}
			})
		}
	}
}

// raiserArgs is what Run recorded as an answer's raisers.
func raiserArgs(a Answer) []string {
	var out []string
	for _, n := range a.Raisers {
		out = append(out, n.Arg())
	}
	return out
}

// An ok answer records each shown need's raiser once, in koto's order, and
// only those: a need left out records nothing, and a raiser name outside
// koto's session-name form records nothing though its need is still shown.
func TestRunRecordsEachShownNeedsRaiserOnce(t *testing.T) {
	other := "anchor-" + topSession + "-s2"
	item := func(n int, raiser, waiting, kind string) string {
		return kotoItem(map[string]string{
			"identity":   `"anchor-` + topSession + `/00000000000` + string(rune('0'+n)) + `"`,
			"raised_by":  `"` + raiser + `"`,
			"waiting_on": `"` + waiting + `"`,
			"kind":       `"` + kind + `"`,
		})
	}
	answer := okAnswer(
		item(1, "anchor-"+topSession, "person:owner", "open"),
		item(2, other, "person:owner", "carried"),
		item(3, "anchor-"+topSession, "person:owner", "open"),
		item(4, "anchor-settled", "person:owner", "settled"),
		item(5, "anchor-elsewhere", "session:anchor-x", "open"),
		item(6, "9abc", "person:owner", "open"),
		item(7, "a b", "person:owner", "open"),
	)
	a := Run(context.Background(), &fakeKoto{res: kotorun.Result{Stdout: []byte(answer)}}, kotorun.Anchor{})
	if a.Status != pagedata.NeedsOK || len(a.Needs) != 5 {
		t.Fatalf("Run = %+v, want ok with five needs shown", a)
	}
	if got, want := raiserArgs(a), []string{"anchor-" + topSession, other}; !reflect.DeepEqual(got, want) {
		t.Fatalf("raisers = %q, want %q", got, want)
	}
	b, err := json.Marshal(a.Doc("t-top", nil))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "aisers") {
		t.Fatalf("the document carries the raiser names: %s", b)
	}
}

// A question that moves takes its raiser along: the raiser goes with the last
// need it raised, and comes back with one that comes to the person.
func TestMovedKeepsTheRaisersOfItsNeeds(t *testing.T) {
	read := func(on map[string]string) Answer {
		t.Helper()
		var items []string
		for _, raiser := range []string{"anchor-one", "anchor-two"} {
			if on[raiser] != "" {
				items = append(items, kotoItem(map[string]string{"identity": `"` + raiser + `/000000000001"`, "raised_by": `"` + raiser + `"`, "waiting_on": `"` + on[raiser] + `"`}))
			}
		}
		a := Run(context.Background(), &fakeKoto{res: kotorun.Result{Stdout: []byte(okAnswer(items...))}}, kotorun.Anchor{})
		if a.Status != pagedata.NeedsOK {
			t.Fatalf("Run = %+v, want ok", a)
		}
		return a
	}
	const me, session = "person:owner", "session:anchor-x"
	both := read(map[string]string{"anchor-one": me, "anchor-two": me})
	away := Moved(both, read(map[string]string{"anchor-one": session}))
	if got, want := raiserArgs(away), []string{"anchor-two"}; !reflect.DeepEqual(got, want) || len(away.Needs) != 1 || len(away.Elsewhere) != 1 {
		t.Fatalf("with one gone to a session, raisers = %q of %+v, want %q", got, away, want)
	}
	back := Moved(away, read(map[string]string{"anchor-one": me}))
	if got, want := raiserArgs(back), []string{"anchor-two", "anchor-one"}; !reflect.DeepEqual(got, want) || len(back.Needs) != 2 || len(back.Elsewhere) != 0 {
		t.Fatalf("with that one back, raisers = %q of %+v, want %q", got, back, want)
	}
}

// A read that isn't ok records no raiser, whatever koto printed.
func TestRunRecordsNoRaiserUnlessOk(t *testing.T) {
	for name, res := range map[string]kotorun.Result{
		"exit 3":          {ExitCode: 3, Stdout: []byte(okAnswer(openNeed))},
		"exit 2":          {ExitCode: 2, Stdout: []byte(okAnswer(openNeed))},
		"nothing yet":     {ExitCode: 1, Stdout: []byte(`{"v":1,"error":{"code":"no_anchor"}}`)},
		"out of shape":    {Stdout: []byte(okAnswer(openNeed, kotoItem(map[string]string{"age_seconds": `-1`})))},
		"v 2":             {Stdout: []byte(strings.Replace(okAnswer(openNeed), `"v":1`, `"v":2`, 1))},
		"no needs at all": {Stdout: []byte(okAnswer())},
	} {
		t.Run(name, func(t *testing.T) {
			if a := Run(context.Background(), &fakeKoto{res: res}, kotorun.Anchor{}); len(a.Raisers) != 0 {
				t.Fatalf("Run = %+v, want no raiser", a)
			}
		})
	}
	if a := Run(context.Background(), &fakeKoto{err: errors.New("killed")}, kotorun.Anchor{}); len(a.Raisers) != 0 {
		t.Fatalf("a failed run recorded raisers %q", raiserArgs(a))
	}
}
