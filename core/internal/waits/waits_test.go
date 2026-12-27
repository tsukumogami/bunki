package waits

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

const sessionID = "7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b"

// fake answers every read with res and err, counts the reads and notes
// the names the by-name reads were for.
type fake struct {
	res   kotorun.Result
	err   error
	reads int
	names []string
}

func (f *fake) WaitByHarness(_ context.Context, h kotorun.HarnessID) (kotorun.Result, error) {
	f.reads++
	return f.res, f.err
}

func (f *fake) WaitByName(_ context.Context, n kotorun.SessionName) (kotorun.Result, error) {
	f.reads++
	f.names = append(f.names, n.Arg())
	return f.res, f.err
}

func harness(t *testing.T) kotorun.HarnessID {
	t.Helper()
	id, err := niwarun.NewSessionID(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	return kotorun.HarnessIDFor(id)
}

const checksWait = `{"v":1,"session":"anchor-` + sessionID + `","armed":true,"reason":"koto",` +
	`"wait":{"id":"w1","source":"declared","recorded_at":"2026-12-17T20:40:00Z","harness_session":"` + sessionID + `",` +
	`"activity_hook":"seen","items":[{"kind":"checks","checks":["build","lint"],"met":"unknown"}],"ended_at":null,"ended_reason":null},` +
	`"needs":[]}`

func encode(t *testing.T, d pagedata.WaitDoc) string {
	t.Helper()
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRunAnswersOkWithTheWaitAsKotoGaveIt(t *testing.T) {
	got := encode(t, Run(context.Background(), &fake{res: kotorun.Result{Stdout: []byte(checksWait)}}, harness(t)).Doc(nil))
	want := `{"status":"ok","armed":true,"reason":"koto","wait":{"recorded_at":"2026-12-17T20:40:00Z","activity_hook":"seen",` +
		`"items":[{"kind":"checks","met":"unknown","checks":["build","lint"]}],"ended_at":null},"needs":[],"session":"anchor-` + sessionID + `"}`
	if got != want {
		t.Fatalf("doc = %s\nwant  %s", got, want)
	}
}

func TestRunMapsEachAnswerToItsStatus(t *testing.T) {
	inEffectUnseen := strings.Replace(checksWait, `"activity_hook":"seen"`, `"activity_hook":"unseen"`, 1)
	endedUnseen := strings.Replace(strings.Replace(inEffectUnseen, `"ended_at":null`, `"ended_at":"2026-12-17T21:00:00Z"`, 1), `"armed":true,"reason":"koto"`, `"armed":false,"reason":"none-declared"`, 1)
	cases := []struct {
		name string
		res  kotorun.Result
		err  error
		want string
	}{
		{"exit 2", kotorun.Result{ExitCode: 2}, nil, pagedata.WaitUpdateKoto},
		{"exit 1 no_anchor", kotorun.Result{ExitCode: 1, Stdout: []byte(`{"v":1,"error":{"code":"no_anchor"}}`)}, nil, pagedata.WaitUnreadable},
		{"exit 3", kotorun.Result{ExitCode: 3, Stdout: []byte(`{"v":1,"error":{"code":"store"}}`)}, nil, pagedata.WaitUnreadable},
		{"run error", kotorun.Result{}, kotorun.ErrAnswerTooLarge, pagedata.WaitUnreadable},
		{"killed", kotorun.Result{}, errors.New("killed at the time limit"), pagedata.WaitUnreadable},
		{"v 2", kotorun.Result{Stdout: []byte(strings.Replace(checksWait, `"v":1`, `"v":2`, 1))}, nil, pagedata.WaitUnreadable},
		{"v string", kotorun.Result{Stdout: []byte(strings.Replace(checksWait, `"v":1`, `"v":"1"`, 1))}, nil, pagedata.WaitUnreadable},
		{"unknown reason", kotorun.Result{Stdout: []byte(strings.Replace(checksWait, `"reason":"koto"`, `"reason":"sleeping"`, 1))}, nil, pagedata.WaitUnreadable},
		{"armed not boolean", kotorun.Result{Stdout: []byte(strings.Replace(checksWait, `"armed":true`, `"armed":"yes"`, 1))}, nil, pagedata.WaitUnreadable},
		{"error member", kotorun.Result{Stdout: []byte(strings.Replace(checksWait, `"needs":[]`, `"needs":[],"error":{}`, 1))}, nil, pagedata.WaitUnreadable},
		{"not an object", kotorun.Result{Stdout: []byte(`[]`)}, nil, pagedata.WaitUnreadable},
		{"bad met", kotorun.Result{Stdout: []byte(strings.Replace(checksWait, `"met":"unknown"`, `"met":"maybe"`, 1))}, nil, pagedata.WaitUnreadable},
		{"checks not a list", kotorun.Result{Stdout: []byte(strings.Replace(checksWait, `"checks":["build","lint"]`, `"checks":"build"`, 1))}, nil, pagedata.WaitUnreadable},
		{"no needs", kotorun.Result{Stdout: []byte(strings.Replace(checksWait, `,"needs":[]`, ``, 1))}, nil, pagedata.WaitUnreadable},
		{"in effect, hook unseen", kotorun.Result{Stdout: []byte(inEffectUnseen)}, nil, pagedata.WaitUnconfirmed},
		{"ended, hook unseen", kotorun.Result{Stdout: []byte(endedUnseen)}, nil, pagedata.WaitOK},
		{"in effect, hook host", kotorun.Result{Stdout: []byte(strings.Replace(checksWait, `"activity_hook":"seen"`, `"activity_hook":"host"`, 1))}, nil, pagedata.WaitOK},
		{"in effect, hook unknown", kotorun.Result{Stdout: []byte(strings.Replace(checksWait, `"activity_hook":"seen"`, `"activity_hook":"guessed"`, 1))}, nil, pagedata.WaitUnreadable},
		{"no wait", kotorun.Result{Stdout: []byte(`{"v":1,"session":null,"armed":false,"reason":"none-declared","wait":null,"needs":[]}`)}, nil, pagedata.WaitOK},
		{"unknown kind", kotorun.Result{Stdout: []byte(strings.Replace(checksWait, `"kind":"checks"`, `"kind":"weather"`, 1))}, nil, pagedata.WaitOK},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Run(context.Background(), &fake{res: c.res, err: c.err}, harness(t))
			if got.Status() != c.want {
				t.Fatalf("status = %q, want %q", got.Status(), c.want)
			}
			if c.want != pagedata.WaitOK {
				if doc := encode(t, got.Doc(nil)); doc != `{"status":"`+c.want+`"}` {
					t.Fatalf("doc = %s, want the status alone", doc)
				}
			}
			// The by-name form maps the same answer to the same document.
			k := &fake{res: c.res, err: c.err}
			byName := RunByName(context.Background(), k, raiser(t))
			if byName.Status() != c.want || encode(t, byName.Doc(nil)) != encode(t, got.Doc(nil)) {
				t.Fatalf("by name = %s, want %s as the harness form gave", encode(t, byName.Doc(nil)), encode(t, got.Doc(nil)))
			}
			if len(k.names) != 1 || k.names[0] != "anchor-"+sessionID {
				t.Fatalf("by-name reads = %q, want one of anchor-%s", k.names, sessionID)
			}
		})
	}
}

func raiser(t *testing.T) kotorun.SessionName {
	t.Helper()
	n, err := kotorun.NewSessionName("anchor-" + sessionID)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRunByNameOfTheZeroNameIsUnreadableWithoutKoto(t *testing.T) {
	k := &fake{res: kotorun.Result{Stdout: []byte(checksWait)}}
	if got := RunByName(context.Background(), k, kotorun.SessionName{}); got.Status() != pagedata.WaitUnreadable || k.reads != 0 {
		t.Fatalf("RunByName of the zero name = %q after %d reads, want unreadable and none", got.Status(), k.reads)
	}
}

func TestRunPassesKotosStringsThroughShown(t *testing.T) {
	answer := strings.Replace(checksWait, `["build","lint"]`, `["build\u202e","lint"]`, 1)
	doc := encode(t, Run(context.Background(), &fake{res: kotorun.Result{Stdout: []byte(answer)}}, harness(t)).Doc(nil))
	if !strings.Contains(doc, `"build\\u202e"`) {
		t.Fatalf("doc = %s, want U+202E shown as the escape \\u202e", doc)
	}
}

func TestDocMatchesASessionItemToItsListedTask(t *testing.T) {
	answer := strings.Replace(checksWait, `{"kind":"checks","checks":["build","lint"],"met":"unknown"}`,
		`{"kind":"session","sessions":["anchor-`+sessionID+`","other"],"met":false}`, 1)
	a := Run(context.Background(), &fake{res: kotorun.Result{Stdout: []byte(answer)}}, harness(t))
	listed := []tasks.Task{{Entry: pagedata.TaskEntry{ID: "t1"}, Session: tasks.Session{SessionID: sessionID}}}
	got := a.Doc(listed).Wait.Items[0].Sessions
	if len(got) != 2 || got[0] != (pagedata.WaitSession{Name: "anchor-" + sessionID, Task: "t1"}) || got[1] != (pagedata.WaitSession{Name: "other"}) {
		t.Fatalf("sessions = %+v", got)
	}
	if again := a.Doc(nil).Wait.Items[0].Sessions[0].Task; again != "" {
		t.Fatalf("a later document kept the earlier match %q", again)
	}
}

func TestHarnessOfRefusesWhatKotoCantBeGiven(t *testing.T) {
	for _, id := range []string{"", "a.b", "7f3c.2a10"} {
		if _, ok := HarnessOf(tasks.Task{Session: tasks.Session{SessionID: id}}); ok {
			t.Errorf("HarnessOf(%q) would run koto", id)
		}
	}
	if h, ok := HarnessOf(tasks.Task{Session: tasks.Session{SessionID: sessionID}}); !ok || h.Arg() != sessionID {
		t.Fatalf("HarnessOf(%q) = %q, %v", sessionID, h.Arg(), ok)
	}
}

func TestStoppedIsYourTurnOrWaiting(t *testing.T) {
	for _, m := range pagedata.Marks {
		want := m == pagedata.MarkYourTurn || m == pagedata.MarkWaiting
		if Stopped(m) != want {
			t.Errorf("Stopped(%q) = %v, want %v", m, !want, want)
		}
	}
}

// TestAnswerKeepsWhatItRestsOn checks what an answer says beside its document:
// the koto session, held to koto's form, the sessions and times a wait in effect
// waits for, and whether nothing will wake the session.
func TestAnswerKeepsWhatItRestsOn(t *testing.T) {
	const items = `[{"kind":"session","sessions":["anchor-a","b"],"met":false},{"kind":"time","at":"2026-12-24T20:40:12Z","met":false},
		{"kind":"time","at":"2026-12-24T20:41:12Z","met":true},{"kind":"time","at":"soon","met":false}]`
	of := func(session, armed, hook, ended string) Answer {
		k := &fake{res: kotorun.Result{Stdout: []byte(`{"v":1,"session":` + session + `,"armed":` + armed + `,"reason":"koto","wait":{"recorded_at":"x","activity_hook":"` +
			hook + `","items":` + items + `,"ended_at":` + ended + `},"needs":[]}`)}}
		return Run(context.Background(), k, harness(t))
	}
	due := []time.Time{time.Date(2026, 12, 24, 20, 40, 12, 0, time.UTC)}
	for _, c := range []struct {
		name    string
		a       Answer
		status  string
		names   []string
		due     []time.Time
		unarmed bool
	}{
		{"in effect", of(`"one"`, "true", "seen", "null"), pagedata.WaitOK, []string{"anchor-a", "b"}, due, false},
		{"not armed", of(`"one"`, "false", "seen", "null"), pagedata.WaitOK, []string{"anchor-a", "b"}, due, true},
		{"unconfirmed", of(`"one"`, "true", "unseen", "null"), pagedata.WaitUnconfirmed, []string{"anchor-a", "b"}, due, false},
		{"ended", of(`"one"`, "true", "seen", `"x"`), pagedata.WaitOK, nil, nil, true},
	} {
		if c.a.Status() != c.status || c.a.Session() != "one" || !slices.Equal(c.a.Names(), c.names) || !slices.Equal(c.a.Due(), c.due) || c.a.Unarmed() != c.unarmed {
			t.Errorf("%s: %s of %q, waiting for %q and %v, unarmed %v", c.name, c.a.Status(), c.a.Session(), c.a.Names(), c.a.Due(), c.a.Unarmed())
		}
	}
	for _, name := range []string{`null`, `""`, `"a/b"`, `"../a"`, `".."`, `"-a"`, `"9a"`, `"a b"`, `"a\n"`, `"a\u202e"`, `"` + strings.Repeat("a", kotorun.MaxSessionName+1) + `"`} {
		if got := of(name, "true", "seen", "null"); got.Status() != pagedata.WaitOK || got.Session() != "" {
			t.Errorf("the session %s is kept as %q, status %s", name, got.Session(), got.Status())
		}
	}
}
