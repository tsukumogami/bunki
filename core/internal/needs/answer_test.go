package needs

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

func choices(labels ...string) []pagedata.Choice {
	out := []pagedata.Choice{}
	for _, l := range labels {
		out = append(out, pagedata.Choice{Label: l, Meaning: "m", Stored: l})
	}
	return out
}

func options(labels ...string) []pagedata.ContentOption {
	var out []pagedata.ContentOption
	for _, l := range labels {
		out = append(out, pagedata.ContentOption{Label: pagedata.ShownText{Text: l}, Stored: l})
	}
	return out
}

// keyed are the labels of n's choices and of its content's options that have a
// key.
func keyed(n pagedata.Need) (choices, options string) {
	var c, o []string
	for _, x := range n.Choices {
		if x.Key != "" {
			c = append(c, x.Stored)
		}
	}
	for _, x := range n.Content.Options {
		if x.Key != "" {
			o = append(o, x.Stored)
		}
	}
	return strings.Join(c, ","), strings.Join(o, ",")
}

func TestOfferKeysOnlyWhatKotoTakesAndThePersonCanSee(t *testing.T) {
	read := func(os ...string) pagedata.NeedContent {
		return pagedata.NeedContent{Status: pagedata.ContentRead, Options: options(os...)}
	}
	none := pagedata.NeedContent{Status: pagedata.ContentNone}
	cut := choices("Yes", "No")
	cut[1].LabelShortened = true
	cutMeaning := choices("Yes", "No")
	cutMeaning[0].MeaningShortened = true
	withheld := read("Yes")
	withheld.CommandWithheld = true
	for _, c := range []struct {
		name             string
		need             pagedata.Need
		choices, options string
	}{
		{"koto's options", pagedata.Need{Choices: choices("Yes", "No"), Content: read()}, "Yes,No", ""},
		{"koto's options beside the content's", pagedata.Need{Choices: choices("Yes", "No"), Content: read("Yes", "Later")}, "Yes,No", "Yes"},
		{"the content's alone", pagedata.Need{Content: read("Done", "Can't do it", OwnWords)}, "", "Done,Can't do it"},
		{"the person's own words", pagedata.Need{Choices: choices("Yes", OwnWords), Content: read()}, "Yes", ""},
		{"no option at all", pagedata.Need{Content: read()}, "", ""},
		{"no content, all shown", pagedata.Need{Text: "Ship it?", Choices: choices("Yes", "No"), Content: none}, "Yes,No", ""},
		{"no content, no question", pagedata.Need{Text: " ", Choices: choices("Yes", "No"), Content: none}, "", ""},
		{"no content, a cut question", pagedata.Need{Text: "Ship", Shortened: true, Choices: choices("Yes", "No"), Content: none}, "", ""},
		{"no content, a cut option", pagedata.Need{Text: "Ship it?", Choices: cut, Content: none}, "", ""},
		{"no content, a cut meaning", pagedata.Need{Text: "Ship it?", Choices: cutMeaning, Content: none}, "", ""},
		{"a content not read yet", pagedata.Need{Text: "Ship it?", Choices: choices("Yes"), Content: pagedata.NeedContent{Status: pagedata.ContentReading}}, "", ""},
		{"a content that can't be read", pagedata.Need{Text: "Ship it?", Choices: choices("Yes"), Content: pagedata.NeedContent{Status: pagedata.ContentUnreadable}}, "", ""},
		{"a content that can't be shown", pagedata.Need{Text: "Ship it?", Choices: choices("Yes"), Content: pagedata.NeedContent{Status: pagedata.ContentNotShown}}, "", ""},
		{"a withheld command", pagedata.Need{Choices: choices("Yes"), Content: withheld}, "", ""},
		{"two options with one label", pagedata.Need{Choices: choices("Yes", "No", "Yes"), Content: read()}, "", ""},
		{"a label koto couldn't keep", pagedata.Need{Choices: choices("Yes", "a\x00b"), Content: read()}, "Yes", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := append([]pagedata.Choice{}, c.need.Choices...)
			got := Offer(c.need)
			gc, gOpts := keyed(got)
			if gc != c.choices || gOpts != c.options {
				t.Fatalf("keyed %q and %q, want %q and %q", gc, gOpts, c.choices, c.options)
			}
			if len(before) > 0 && !reflect.DeepEqual(before, c.need.Choices) {
				t.Fatal("Offer changed the need it was given")
			}
			for _, x := range got.Choices {
				if x.OwnWords != (x.Stored == OwnWords) {
					t.Errorf("%q: own words %v", x.Stored, x.OwnWords)
				}
				if o, label, ok := Chosen(got, x.Key); ok != (x.Key != "") || (ok && (label != x.Stored || o.Arg() != "--option="+x.Stored)) {
					t.Errorf("the key of %q names %q, %v", x.Stored, label, ok)
				}
			}
		})
	}
	n := Offer(pagedata.Need{Choices: choices("Yes"), Content: read()})
	for _, key := range []string{"", "Yes", n.Choices[0].Key + "0"} {
		if _, _, ok := Chosen(n, key); ok {
			t.Errorf("the key %q names an option", key)
		}
	}
}

// The label an answer gives back is koto's own, not the one the page shows.
func TestTheStoredLabelIsKotosOwn(t *testing.T) {
	const label = "Ship\u200b it"
	n, ok := need(item{Identity: ptr("a/000000000001"), RaisedBy: ptr("a"), AgeSeconds: new(int64), Options: &[]option{{Label: ptr(label), Meaning: ptr("m")}}})
	if !ok || n.Choices[0].Stored != label || n.Choices[0].Label == label {
		t.Fatalf("choice = %+v, want the stored label as it is and the shown one escaped", n.Choices)
	}
	c := parseContent([]byte(`{"question":"?","options":[{"label":"Ship\u200b it"}]}`))
	if len(c.Options) != 1 || c.Options[0].Stored != label {
		t.Fatalf("content = %+v, want the stored label as it is", c)
	}
}

func ptr(s string) *string { return &s }

// fakeHistory answers a history read with res and err.
type fakeHistory struct {
	res kotorun.Result
	err error
}

func (k fakeHistory) History(context.Context, kotorun.NeedID) (kotorun.Result, error) {
	return k.res, k.err
}

func TestStandsReadsOnlyAnAnswerAboutTheNeed(t *testing.T) {
	id, err := kotorun.NewNeedID("a/000000000001")
	if err != nil {
		t.Fatal(err)
	}
	shownAs := func(s string) *pagedata.ShownText { return &pagedata.ShownText{Text: s} }
	for _, c := range []struct {
		name string
		out  string
		exit int
		err  error
		want Standing
	}{
		{"open", `{"v":1,"identity":"a/000000000001","open":true,"answer":null,"addressee":{"typed":true,"kind":"person","handle":"owner"},"unread":[]}`, 0, nil, Standing{Read: true, Open: true, Owner: true, Checked: true}},
		{"open, with parts koto couldn't read", `{"v":1,"identity":"a/000000000001","open":true,"addressee":{"kind":"person","handle":"owner"},"unread":[{"part":"x"}]}`, 0, nil,
			Standing{Read: true, Open: true, Owner: true, Checked: true}},
		{"open on a koto before 0.64.0", `{"v":1,"identity":"a/000000000001","open":true,"addressee":{"kind":"person","handle":"owner"}}`, 0, nil, Standing{Read: true, Open: true, Owner: true}},
		{"waiting on another person", `{"v":1,"identity":"a/000000000001","open":true,"addressee":{"kind":"person","handle":"dana"},"unread":[]}`, 0, nil, Standing{Read: true, Open: true, Checked: true}},
		{"waiting on a session named owner", `{"v":1,"identity":"a/000000000001","open":true,"addressee":{"kind":"session","name":"owner"},"unread":[]}`, 0, nil, Standing{Read: true, Open: true, Checked: true}},
		{"waiting on nobody koto names", `{"v":1,"identity":"a/000000000001","open":true,"addressee":null,"unread":[]}`, 0, nil, Standing{Read: true, Open: true, Checked: true}},
		{"answered from the page", `{"v":1,"identity":"a/000000000001","open":false,"answer":{"option":"Yes","settled_by":"person-program","program":"bunki"}}`, 0, nil,
			Standing{Read: true, Answered: true, Option: "Yes", Text: shownAs("Yes"), Ours: true}},
		{"answered by another program", `{"v":1,"identity":"a/000000000001","open":false,"answer":{"option":"Yes","settled_by":"person-program","program":"other"}}`, 0, nil,
			Standing{Read: true, Answered: true, Option: "Yes", Text: shownAs("Yes")}},
		{"answered in koto itself, though it names bunki", `{"v":1,"identity":"a/000000000001","open":false,"answer":{"option":"Yes","settled_by":"person","program":"bunki"}}`, 0, nil,
			Standing{Read: true, Answered: true, Option: "Yes", Text: shownAs("Yes")}},
		{"answered in words", `{"v":1,"identity":"a/000000000001","open":false,"answer":{"option":null,"text":"Not yet","outcome":"settled"}}`, 0, nil,
			Standing{Read: true, Answered: true, Text: shownAs("Not yet")}},
		{"answered in words on two lines, one with a hidden character", `{"v":1,"identity":"a/000000000001","open":false,"answer":{"text":"Not\nyet\udb40\udc01"}}`, 0, nil,
			Standing{Read: true, Answered: true, Text: shownAs("Not\nyet\\U000e0001")}},
		{"withdrawn", `{"v":1,"identity":"a/000000000001","open":false,"answer":{"outcome":"withdrawn","text":null},"closed_by":null}`, 0, nil, Standing{Read: true}},
		{"moot", `{"v":1,"identity":"a/000000000001","open":false,"answer":null,"closed_by":{"kind":"moot"}}`, 0, nil, Standing{Read: true}},
		{"another need", `{"v":1,"identity":"a/000000000002","open":true}`, 0, nil, Standing{}},
		{"another version", `{"v":2,"identity":"a/000000000001","open":true}`, 0, nil, Standing{}},
		{"no word on open", `{"v":1,"identity":"a/000000000001"}`, 0, nil, Standing{}},
		{"no JSON", `open`, 0, nil, Standing{}},
		{"a refusal", `{"v":1,"identity":"a/000000000001","open":true,"code":"decision_not_found"}`, 2, nil, Standing{}},
		{"a run that failed", `{"v":1,"identity":"a/000000000001","open":true}`, 0, errors.New("stopped"), Standing{}},
	} {
		got := Stands(context.Background(), fakeHistory{kotorun.Result{Stdout: []byte(c.out), ExitCode: c.exit}, c.err}, id)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestSettle(t *testing.T) {
	open := Standing{Read: true, Open: true}
	ours := Standing{Read: true, Answered: true, Option: "Yes", Text: &pagedata.ShownText{Text: "Yes"}, Ours: true}
	other := Standing{Read: true, Answered: true, Option: "No", Text: &pagedata.ShownText{Text: "No"}, Ours: true}
	sameByHand := Standing{Read: true, Answered: true, Option: "Yes", Text: &pagedata.ShownText{Text: "Yes"}}
	closed := Standing{Read: true}
	unread := Standing{}
	stopped := errors.New("koto didn't finish within 45s")
	place := func(reason string) string {
		return `{"error":"Nothing was recorded.","code":"session_place_unread","session":"a","reason":"` + reason + `"}`
	}
	type want = pagedata.NeedAnswered
	no := func(reason string) want { return want{Result: pagedata.AnswerNotRecorded, Reason: reason} }
	again := func(reason string) want { w := no(reason); w.TryAgain = true; return w }
	stands := func(text string) want {
		w := no(pagedata.AnswerOther)
		w.Answer = &pagedata.ShownText{Text: text}
		return w
	}
	recorded, notKnown := want{Result: pagedata.AnswerRecorded}, want{Result: pagedata.AnswerNotKnown}
	seen := recorded
	seen.UploadUnknown = true
	uploadOwed := func(command string) want { w := no(pagedata.AnswerUploadOwed); w.Command = command; return w }
	mismatch := func(applied string) string {
		return `{"error":"store_mismatch: session 'a' belongs to the cloud store on bucket b, but this process resolved the local store; nothing was written.",` +
			`"code":"store_mismatch","applied":` + applied + `,"session":"a","recorded":{"kind":"cloud","bucket":"b"},"resolved":{"kind":"local"}}`
	}
	owed := func(command string) want { w := recorded; w.NotUploaded, w.Command = true, command; return w }
	copied := no(pagedata.AnswerCopiedHome)
	copied.Command = "koto session new-home-id"
	longer := no(pagedata.AnswerCopiedHome)
	longer.Command = "koto session new-home-id --x"
	elsewhere := no(pagedata.AnswerElsewhere)
	elsewhere.Machine = "desk"

	for _, c := range []struct {
		name      string
		out       string
		exit      int
		unwritten bool
		err       error
		now       Standing
		want      want
	}{
		{"exit 0", `{"v":1}`, 0, false, nil, unread, recorded},
		{"exit 0 with nothing printed", ``, 0, false, nil, unread, recorded},
		{"no koto", ``, 0, false, kotorun.ErrNotFound, open, no(pagedata.AnswerRefused)},
		{"koto that can't start", ``, 0, false, kotorun.ErrNotStarted, open, no(pagedata.AnswerRefused)},

		{"stopped, still open", ``, 0, false, stopped, open, notKnown},
		{"stopped, nothing read", ``, 0, false, stopped, unread, notKnown},
		{"stopped, recorded", ``, 0, false, stopped, ours, seen},
		{"stopped, another answer", ``, 0, false, stopped, other, stands("No")},
		{"stopped, the same answer by hand", ``, 0, false, stopped, sameByHand, stands("Yes")},
		{"stopped, closed", ``, 0, false, stopped, closed, no(pagedata.AnswerClosed)},
		{"ended with no word", `boom`, 101, false, nil, open, notKnown},
		{"ended saying nothing was written", `boom`, 101, true, nil, open, no(pagedata.AnswerRefused)},

		{"on another machine", `{"error":"x","code":"session_elsewhere","session":"a","machine":"desk"}`, 2, true, nil, open, elsewhere},
		{"on a machine without a name", `{"error":"x","code":"session_elsewhere","session":"a","machine":null}`, 2, true, nil, open, no(pagedata.AnswerElsewhere)},
		{"on a machine whose name can't be shown", `{"error":"x","code":"session_elsewhere","machine":"a\u202eb"}`, 2, true, nil, open, no(pagedata.AnswerElsewhere)},
		{"on a machine whose name holds a space that isn't one to a shell", `{"error":"x","code":"session_elsewhere","machine":"a\u00a0b"}`, 2, true, nil, open, no(pagedata.AnswerElsewhere)},
		{"on a machine whose name holds a private-use character", `{"error":"x","code":"session_elsewhere","machine":"a\ue000b"}`, 2, true, nil, open, no(pagedata.AnswerElsewhere)},
		{"unreachable", place("unreachable"), 3, true, nil, open, again(pagedata.AnswerUnreachable)},
		{"timeout", place("timeout"), 3, true, nil, open, again(pagedata.AnswerTimeout)},
		{"throttled", place("throttled"), 3, true, nil, open, again(pagedata.AnswerThrottled)},
		{"unreachable, nothing read", place("unreachable"), 3, true, nil, unread, no(pagedata.AnswerUnreachable)},
		{"unreachable, answered meanwhile", place("unreachable"), 3, true, nil, other, stands("No")},
		{"denied", place("denied"), 3, true, nil, open, no(pagedata.AnswerDenied)},
		{"unreadable", place("unreadable"), 3, true, nil, open, no(pagedata.AnswerUnreadable)},
		{"a reason bunki doesn't know", place("eclipse"), 3, true, nil, open, no(pagedata.AnswerUnreadable)},
		{"a copied home", "{\"error\":\"Run `koto session new-home-id` here\",\"code\":\"session_place_unread\",\"reason\":\"copied_home\"}", 3, true, nil, open, copied},
		{"a copied home with a longer command", "{\"error\":\"Run `koto session new-home-id --x`\",\"code\":\"session_place_unread\",\"reason\":\"copied_home\"}", 3, true, nil, open, longer},
		{"a copied home with a second command", "{\"error\":\"In `this home` run `koto session new-home-id`, then `koto next a`\",\"code\":\"session_place_unread\",\"reason\":\"copied_home\"}", 3, true, nil, open, copied},
		{"a copied home whose first command isn't plain", "{\"error\":\"Run `koto x; rm y`, then `koto next a`\",\"code\":\"session_place_unread\",\"reason\":\"copied_home\"}", 3, true, nil, open, no(pagedata.AnswerCopiedHome)},
		{"a copied home with no command", `{"error":"this home is a copy","code":"session_place_unread","reason":"copied_home"}`, 3, true, nil, open, no(pagedata.AnswerCopiedHome)},
		{"a copied home with a command that isn't plain", "{\"error\":\"Run `koto x; rm y` here\",\"code\":\"session_place_unread\",\"reason\":\"copied_home\"}", 3, true, nil, open, no(pagedata.AnswerCopiedHome)},

		{"recorded, not uploaded", `{"code":"push_owed","applied":true,"push_command":"koto session push a"}`, 3, false, nil, ours, owed("koto session push a")},
		{"recorded, not uploaded, no command", `{"code":"push_owed","applied":true,"push_command":null}`, 3, false, nil, ours, owed("")},
		{"recorded, not uploaded, a command that isn't plain", `{"code":"push_owed","applied":true,"push_command":"koto session push $(a)"}`, 3, false, nil, ours, owed("")},
		{"recorded, the stores differ", `{"code":"session_conflict","applied":true,"resolve_command":"koto session resolve a"}`, 3, false, nil, ours, owed("")},
		{"recorded, the store takes no upload from this koto", `{"code":"version_floor_unmet","applied":true,"error":"nothing reached the bucket"}`, 3, false, nil, ours, owed("")},
		{"the store takes no write from this koto", `{"code":"version_floor_unmet","applied":false,"error":"nothing was written"}`, 3, true, nil, open, no(pagedata.AnswerRefused)},
		{"applied, not seen here", `{"code":"push_owed","applied":true,"push_command":null}`, 3, false, nil, open, notKnown},
		{"applied, closed without an answer", `{"code":"push_owed","applied":true,"push_command":null}`, 3, false, nil, closed, notKnown},
		{"applied, another answer stands", `{"code":"push_owed","applied":true,"push_command":null}`, 3, false, nil, other, stands("No")},
		{"an earlier upload owed", `{"code":"push_owed","applied":false,"push_command":"koto session flush a"}`, 3, false, nil, open, uploadOwed("koto session flush a")},
		{"an earlier upload owed, nothing read", `{"code":"push_owed","applied":false,"push_command":null}`, 3, false, nil, unread, uploadOwed("")},
		{"earlier copies that differ", `{"code":"session_conflict","applied":false,"resolve_command":"koto session resolve a"}`, 3, false, nil, open, no(pagedata.AnswerRefused)},

		{"another store", mismatch("false"), 3, true, nil, open, no(pagedata.AnswerStoreMismatch)},
		{"another store, nothing read", mismatch("false"), 3, false, nil, unread, no(pagedata.AnswerStoreMismatch)},
		{"another store, answered meanwhile", mismatch("false"), 3, true, nil, other, stands("No")},
		{"another store, and koto says it applied it", mismatch("true"), 3, false, nil, open, notKnown},

		{"closed where the session is", `{"code":"invalid_decision","field":"id"}`, 2, false, nil, open, no(pagedata.AnswerNotTaken)},
		{"an option koto doesn't have", `{"code":"invalid_decision","field":"option"}`, 2, false, nil, open, no(pagedata.AnswerRefused)},
		{"a code bunki doesn't know", `{"code":"made_up_code"}`, 2, false, nil, open, no(pagedata.AnswerRefused)},
		{"a failed write, still open", `{"code":"decision_write_failed"}`, 3, false, nil, open, no(pagedata.AnswerRefused)},
		{"a failed write, nothing read", `{"code":"decision_write_failed"}`, 3, false, nil, unread, notKnown},
		{"a failed write that says so", `{"code":"decision_write_failed"}`, 3, true, nil, unread, no(pagedata.AnswerRefused)},
	} {
		t.Run(c.name, func(t *testing.T) {
			read := 0
			got := Settle("Yes", "a", kotorun.Result{Stdout: []byte(c.out), ExitCode: c.exit, Unwritten: c.unwritten}, c.err, func() Standing { read++; return c.now })
			c.want.Schema = pagedata.NeedAnsweredSchema
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("%+v, want %+v", got, c.want)
			}
			ran := !errors.Is(c.err, kotorun.ErrNotFound) && !errors.Is(c.err, kotorun.ErrNotStarted)
			if wantRead := ran && (c.err != nil || c.exit != 0); (read == 1) != wantRead || read > 1 {
				t.Errorf("the need was read %d times", read)
			}
		})
	}
}

func TestRanInTakesTheOneSessionByThatName(t *testing.T) {
	for _, c := range []struct{ name, listing, want string }{
		{"one", `{"sessions":[{"id":"b","execution_dir":"/x"},{"id":"a","execution_dir":"/w/a"}]}`, "/w/a"},
		{"none", `{"sessions":[{"id":"ab","execution_dir":"/x"}]}`, ""},
		{"two", `{"sessions":[{"id":"a","execution_dir":"/w/a"},{"id":"a","execution_dir":"/w/a"}]}`, ""},
		{"no folder", `{"sessions":[{"id":"a"}]}`, ""},
		{"a row without a name", `{"sessions":[{"id":"a","execution_dir":"/w/a"},{}]}`, ""},
		{"no listing", `{}`, ""},
		{"no JSON", `x`, ""},
	} {
		if got := RanIn([]byte(c.listing), "a"); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// The upload of the asking session's own record is shown for every name koto can
// give a session, one with a ~ in it included.
func TestTheAskersOwnUploadIsShown(t *testing.T) {
	const raiser = "anchor-top~2"
	if _, err := kotorun.NewSessionName(raiser); err != nil {
		t.Fatal("koto's name with a ~ isn't taken as a session's name")
	}
	for command, want := range map[string]string{
		"koto session flush " + raiser:         "koto session flush " + raiser,
		"koto session flush other~2":           "",
		"koto session flush " + raiser + "; x": "",
	} {
		res := kotorun.Result{Stdout: []byte(`{"code":"push_owed","applied":false,"push_command":"` + command + `"}`), ExitCode: 3}
		got := Settle("Yes", raiser, res, nil, func() Standing { return Standing{Read: true, Open: true} })
		if got.Reason != pagedata.AnswerUploadOwed || got.Command != want {
			t.Errorf("%q: %+v, want the command %q", command, got, want)
		}
	}
}
