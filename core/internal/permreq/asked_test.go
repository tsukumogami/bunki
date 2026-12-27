package permreq

import (
	"encoding/json"
	"io"
	"net"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/hookclient"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

const twoAsked = `{"questions":[` +
	`{"question":"Which one?","header":"Pick","options":[{"label":"A","description":"a"},{"label":"B","description":"b"}],"multiSelect":false},` +
	`{"question":"Which too?","header":"More","options":[{"label":"C"},{"label":"D"}],"multiSelect":true}],"metadata":{"source":"x"}}`

// askTable raises input as a question of s1, whose conversation a page has open,
// waits for it to show and, for one that's held, reads the line that says so.
func askTable(t *testing.T, tb *Table, path, input string) (net.Conn, *pagedata.Question) {
	t.Helper()
	tb.Viewed("d1", "s1")
	conn := raise(t, path, "s1", hookclient.QuestionTool, input)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if q := tb.Question("d1"); q != nil {
			if q.AnswerInSession != pagedata.QuestionForRecord {
				saidHolding(t, conn)
			}
			return conn, q
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("no question for d1")
	return nil, nil
}

// saidHolding reads the first line the hook gets, and nothing after it.
func saidHolding(t *testing.T, conn net.Conn) {
	t.Helper()
	const want = `{"v":1,"decision":"holding"}` + "\n"
	got := make([]byte, len(want))
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != want {
		t.Fatalf("the hook was first sent %q (%v), want %q", got, err, want)
	}
}

// unanswered checks the hook got nothing more and the question stopped showing.
func unanswered(t *testing.T, tb *Table, conn net.Conn) {
	t.Helper()
	if line := readAnswer(t, conn); line != "" {
		t.Fatalf("the hook was sent %q, want nothing", line)
	}
	if q := tb.Question("d1"); q != nil {
		t.Fatalf("still shows %+v", q)
	}
}

func outcomes(tb *Table) []string {
	var out []string
	for _, l := range tb.Lines("d1") {
		out = append(out, l.Outcome)
	}
	return out
}

func TestQuestionAnswered(t *testing.T) {
	tb, path := table(t)
	conn, q := askTable(t, tb, path, twoAsked)
	if q.AnswerInSession != "" || len(q.Questions) != 2 || q.Questions[0].Text != "Which one?" || !q.Questions[1].Multiple || tb.Card("d1") != nil {
		t.Fatalf("shows %+v beside card %+v", q, tb.Card("d1"))
	}
	good := []Pick{{Question: 0, Options: []int{1}}, {Question: 1, Options: []int{0}, Text: "and mine"}}
	// None of these is the person's answer to this question, and each leaves
	// it waiting.
	for what, got := range map[string]string{
		"another task":  tb.AnswerQuestion("d2", q.ID, good),
		"another id":    tb.AnswerQuestion("d1", "x", good),
		"no picks":      tb.AnswerQuestion("d1", q.ID, nil),
		"no such place": tb.AnswerQuestion("d1", q.ID, []Pick{{Question: 0, Options: []int{2}}}),
		"an allow":      tb.ApplyAnswer("d1", q.ID, true, ""),
	} {
		want := AnswerNotChosen
		if what == "another task" || what == "another id" {
			want = AnswerEnded
		}
		if got != want {
			t.Errorf("%s = %q, want %q", what, got, want)
		}
	}
	if got := tb.AnswerQuestion("d1", q.ID, good); got != "" {
		t.Fatalf("the answer = %q", got)
	}
	var a hookclient.Answer
	if err := json.Unmarshal([]byte(readAnswer(t, conn)), &a); err != nil || a.Decision != hookclient.Allow {
		t.Fatalf("the hook got %+v (%v)", a, err)
	}
	var got, want map[string]any
	if err := json.Unmarshal(a.UpdatedInput, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(twoAsked), &want); err != nil {
		t.Fatal(err)
	}
	want["answers"] = map[string]any{"Which one?": "B", "Which too?": "C, and mine"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the changed input is %v, want %v", got, want)
	}
	if got := tb.AnswerQuestion("d1", q.ID, good); got != AnswerEnded {
		t.Fatalf("a second answer = %q", got)
	}
	ls := tb.Lines("d1")
	if len(ls) != 1 || ls[0].Outcome != pagedata.OutcomeAnswered || ls[0].Tool != hookclient.QuestionTool || ls[0].Text != "Which one?\nWhich too?" {
		t.Fatalf("lines %+v", ls)
	}
	// What it asked and when go with its line, which is placed by them.
	asked := tb.Asked("d1")[ls[0].ID]
	if asked.Input != transcript.InputDigest(json.RawMessage(twoAsked)) || asked.At.UTC().Format(time.RFC3339) != q.RaisedAt {
		t.Errorf("the line's request asked %+v, want the question's input, raised at %s", asked, q.RaisedAt)
	}
}

// Closing a question, leaving its conversation and holding it for its whole time
// each send the hook nothing and leave no line, so it stands in the terminal.
func TestQuestionLeftToTheTerminal(t *testing.T) {
	t.Run("closed", func(t *testing.T) {
		tb, path := table(t)
		conn, q := askTable(t, tb, path, twoAsked)
		if got := tb.ApplyAnswer("d1", q.ID, false, ""); got != "" {
			t.Fatalf("closing it = %q", got)
		}
		unanswered(t, tb, conn)
		if ls := outcomes(tb); ls != nil {
			t.Fatalf("lines %v", ls)
		}
	})
	t.Run("no longer open", func(t *testing.T) {
		tb, path := table(t)
		tb.viewedFor = time.Second
		conn, _ := askTable(t, tb, path, twoAsked)
		began := time.Now()
		for time.Since(began) < 1500*time.Millisecond {
			time.Sleep(50 * time.Millisecond)
			tb.Viewed("d1", "s1")
			if tb.Question("d1") == nil {
				t.Fatal("let go while the page still reads the conversation")
			}
		}
		unanswered(t, tb, conn)
		if ls := outcomes(tb); ls != nil {
			t.Fatalf("lines %v", ls)
		}
	})
	t.Run("held its whole time", func(t *testing.T) {
		tb, path := table(t)
		tb.questionTime = 200 * time.Millisecond
		conn, q := askTable(t, tb, path, twoAsked)
		if line := readAnswer(t, conn); line != "" {
			t.Fatalf("the hook was sent %q, want nothing", line)
		}
		if tb.Changes() != 2 {
			t.Fatalf("changes = %d, want 2", tb.Changes())
		}
		// The page still shows it, marked with why, and can't answer it.
		left := tb.Question("d1")
		if left == nil || left.ID != q.ID || left.AnswerInSession != pagedata.QuestionStoodTooLong {
			t.Fatalf("shows %+v, want it marked", left)
		}
		if got := tb.AnswerQuestion("d1", q.ID, []Pick{{Options: []int{0}}}); got != AnswerEnded {
			t.Fatalf("an answer = %q", got)
		}
		if ls := outcomes(tb); ls != nil || tb.HandOff("s1") != "" {
			t.Fatalf("lines %v, hand-off %q", ls, tb.HandOff("s1"))
		}
		// The session's next question takes its place.
		tb.questionTime = QuestionTime
		raise(t, path, "s1", hookclient.QuestionTool, twoAsked)
		waitChanges(t, tb, 4)
		if next := tb.Question("d1"); next == nil || next.ID == q.ID || next.AnswerInSession != "" {
			t.Fatalf("shows %+v, want the next question", next)
		}
	})
	t.Run("another conversation open", func(t *testing.T) {
		tb, path := table(t)
		tb.Viewed("d2", "s2")
		unanswered(t, tb, raise(t, path, "s1", hookclient.QuestionTool, twoAsked))
	})
	t.Run("one the page can't show", func(t *testing.T) {
		tb, path := table(t)
		tb.Viewed("d1", "s1")
		unanswered(t, tb, raise(t, path, "s1", hookclient.QuestionTool, `{"questions":[{"question":"Which?"}]}`))
	})
}

// A question meant for a record goes back to the terminal at once. The page
// still shows it, marked, and nothing sent for it is an answer.
func TestQuestionForARecord(t *testing.T) {
	for name, input := range map[string]string{
		"header":     `{"questions":[{"question":"Which one?","header":"#eb7685852ec","options":[{"label":"A"}]}]}`,
		"tag":        `{"questions":[{"question":"Which one? [need s-1/0123456789ab]","header":"Pick","options":[{"label":"A"}]}]}`,
		"option tag": `{"questions":[{"question":"Which one?","header":"Pick","options":[{"label":"A","description":"[need s-1/0123456789ab]"}]}]}`,
		"one of two": `{"questions":[{"question":"Mine?","options":[{"label":"A"}]},{"question":"Which one?","header":"#eb7685852ec","options":[{"label":"A"}]}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			tb, path := table(t)
			conn, _ := askTable(t, tb, path, input)
			if line := readAnswer(t, conn); line != "" {
				t.Fatalf("the hook was sent %q, want nothing", line)
			}
			q := tb.Question("d1")
			if q == nil || q.AnswerInSession != pagedata.QuestionForRecord {
				t.Fatalf("shows %+v, want it marked", q)
			}
			if got := tb.AnswerQuestion("d1", q.ID, []Pick{{Options: []int{0}}}); got != AnswerEnded {
				t.Fatalf("an answer = %q", got)
			}
			now := time.Now()
			tb.Observe("s1", now.Add(2*time.Second), false, true)
			tb.Observe("s1", now.Add(4*time.Second), false, true)
			if tb.Question("d1") != nil || outcomes(tb) != nil {
				t.Fatalf("after it ended in the session: %+v, lines %v", tb.Question("d1"), outcomes(tb))
			}
		})
	}
	for _, header := range []string{"Pick", "#1 choice", "# of days", "#236", "#eb7685852ec0", ""} {
		if forRecord([]question{{header: header, text: "What do you need?"}}) {
			t.Errorf("header %q reads as a record's", header)
		}
	}
}

// Two readings in a row out of waiting end a question; any waiting one, of
// whatever kind, starts the count again.
func TestQuestionEndedInSession(t *testing.T) {
	tb, path := table(t)
	conn, q := askTable(t, tb, path, twoAsked)
	now := time.Now()
	at := func(s int) time.Time { return now.Add(time.Duration(s) * time.Second) }
	tb.Observe("s1", at(0), false, true) // inside the gap
	tb.Observe("s1", at(2), false, true)
	if got := tb.AnswerQuestion("d1", q.ID, []Pick{{Options: []int{0}}}); got != AnswerEnded {
		t.Fatalf("an answer after it ended in the session = %q", got)
	}
	tb.Observe("s1", at(4), false, false)
	tb.Observe("s1", at(6), false, true)
	if tb.Question("d1") == nil {
		t.Fatal("closed though a waiting reading came between")
	}
	tb.Observe("s1", at(6), false, true) // inside the gap
	if tb.Question("d1") == nil {
		t.Fatal("closed by two readings at once")
	}
	tb.Observe("s1", at(8), false, true)
	unanswered(t, tb, conn)
	if ls := outcomes(tb); !reflect.DeepEqual(ls, []string{pagedata.OutcomeEndedInSession}) {
		t.Fatalf("lines %v", ls)
	}
}

// The hook going away ends its question.
func TestQuestionHookGone(t *testing.T) {
	tb, path := table(t)
	conn, _ := askTable(t, tb, path, twoAsked)
	_ = conn.Close()
	waitChanges(t, tb, 2)
	if ls := outcomes(tb); tb.Question("d1") != nil || !reflect.DeepEqual(ls, []string{pagedata.OutcomeEndedInSession}) {
		t.Fatalf("shows %+v, lines %v", tb.Question("d1"), ls)
	}
}

// A question and a permission request of one session don't touch each other.
func TestQuestionBesideRequest(t *testing.T) {
	tb, path := table(t)
	_, q := askTable(t, tb, path, twoAsked)
	perm := raise(t, path, "s1", "Bash", `{"command":"ls"}`)
	id := waitCard(t, tb, "d1")
	if got := tb.ApplyAnswer("d1", id, true, ""); got != "" {
		t.Fatalf("the allow = %q", got)
	}
	if line := readAnswer(t, perm); line != `{"v":1,"decision":"allow"}`+"\n" {
		t.Fatalf("the request's hook got %q", line)
	}
	if now := tb.Question("d1"); now == nil || now.ID != q.ID {
		t.Fatalf("shows %+v, want the first question still", now)
	}
}

// A session's newer question takes the older one's place, whose hook gets
// nothing. A click meant for the older one answers neither.
func TestQuestionReplaced(t *testing.T) {
	tb, path := table(t)
	first, old := askTable(t, tb, path, twoAsked)
	second := raise(t, path, "s1", hookclient.QuestionTool, `{"questions":[{"question":"And now?","options":[{"label":"A"}]}]}`)
	if line := readAnswer(t, first); line != "" {
		t.Fatalf("the older question's hook was sent %q", line)
	}
	waitChanges(t, tb, 3)
	q := tb.Question("d1")
	if q == nil || q.Questions[0].Text != "And now?" {
		t.Fatalf("shows %+v, want the newer question", q)
	}
	pick := []Pick{{Options: []int{0}}}
	if got := tb.AnswerQuestion("d1", old.ID, pick); got != AnswerEnded {
		t.Fatalf("an answer to the older one = %q", got)
	}
	if ls := outcomes(tb); ls != nil {
		t.Fatalf("lines %v, though nothing said the older one ended", ls)
	}
	saidHolding(t, second)
	if got := tb.AnswerQuestion("d1", q.ID, pick); got != "" || readAnswer(t, second) == "" {
		t.Fatalf("an answer to the newer one = %q", got)
	}
}

// One the page can't show clears the older one all the same.
func TestQuestionReplacedByOneNotShown(t *testing.T) {
	tb, path := table(t)
	first, _ := askTable(t, tb, path, twoAsked)
	second := raise(t, path, "s1", hookclient.QuestionTool, `{"questions":[]}`)
	if line := readAnswer(t, second); line != "" {
		t.Fatalf("the newer question's hook was sent %q", line)
	}
	unanswered(t, tb, first)
}

// An answer racing the end of the question's time has one winner: either the hook
// gets that one answer and the question is gone, or it gets nothing and the
// question shows as left to the session.
func TestQuestionAnswerRacesExpiry(t *testing.T) {
	tb, path := table(t)
	for i := range 200 {
		conn, q := askTable(t, tb, path, twoAsked)
		tb.mu.Lock()
		a := tb.asked["s1"]
		a.raised = a.raised.Add(-QuestionTime)
		tb.mu.Unlock()

		lines := len(tb.Lines("d1"))
		start := make(chan struct{})
		got := make(chan string, 1)
		expired := make(chan struct{})
		go func() {
			<-start
			got <- tb.AnswerQuestion("d1", q.ID, []Pick{{Options: []int{0}}})
		}()
		go func() {
			<-start
			tb.recheck(a)
			close(expired)
		}()
		close(start)
		outcome := <-got
		<-expired

		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		sent, err := io.ReadAll(conn)
		if err != nil {
			t.Fatal(err)
		}
		left, added := tb.Question("d1"), len(tb.Lines("d1"))-lines
		switch outcome {
		case "":
			if strings.Count(string(sent), "\n") != 1 || left != nil || added != 1 {
				t.Fatalf("round %d, answered: the hook was sent %q, shows %+v, %d lines", i, sent, left, added)
			}
		case AnswerEnded:
			if len(sent) != 0 || left == nil || left.AnswerInSession != pagedata.QuestionStoodTooLong || added != 0 {
				t.Fatalf("round %d, too late: the hook was sent %q, shows %+v, %d lines", i, sent, left, added)
			}
			tb.ApplyAnswer("d1", q.ID, false, "") // so the next round shows its own
		default:
			t.Fatalf("round %d: the answer = %q", i, outcome)
		}
	}
}

// bunki-core stopping sends a held question's hook nothing.
func TestQuestionAtStop(t *testing.T) {
	tb, path := table(t)
	conn, _ := askTable(t, tb, path, twoAsked)
	tb.closeAll()
	unanswered(t, tb, conn)
	if ls := outcomes(tb); ls != nil {
		t.Fatalf("lines %v", ls)
	}
}

// A hook that gave up before bunki-core got to its question, as one raised while
// bunki-core starts does, leaves nothing on the page.
func TestQuestionHookGoneFirst(t *testing.T) {
	tb, path := tableWrapped(t, 0, func(c net.Conn) net.Conn { return noWrite{c} })
	tb.Viewed("d1", "s1")
	unanswered(t, tb, raise(t, path, "s1", hookclient.QuestionTool, twoAsked))
	if ls := outcomes(tb); ls != nil {
		t.Fatalf("lines %v", ls)
	}
}

// An answer whose write fails is told as such and leaves no line.
func TestQuestionNotDelivered(t *testing.T) {
	tb, path := tableWrapped(t, 0, func(c net.Conn) net.Conn { return &oneWrite{Conn: c} })
	_, q := askTable(t, tb, path, twoAsked)
	if got := tb.AnswerQuestion("d1", q.ID, []Pick{{Options: []int{0}}}); got != AnswerNotDelivered {
		t.Fatalf("= %q, want not_delivered", got)
	}
	if ls := outcomes(tb); ls != nil {
		t.Fatalf("lines %v", ls)
	}
}

type noWrite struct{ net.Conn }

func (noWrite) Write([]byte) (int, error) { return 0, net.ErrClosed }

// oneWrite takes the first line and fails every later write.
type oneWrite struct {
	net.Conn
	wrote atomic.Bool
}

func (c *oneWrite) Write(b []byte) (int, error) {
	if c.wrote.Swap(true) {
		return 0, net.ErrClosed
	}
	return c.Conn.Write(b)
}

// Asking whether a question is shown doesn't count as handing it out, so no
// reading of the session's record counts for it yet.
func TestPendingQuestionIsNoShowing(t *testing.T) {
	tb, path := table(t)
	if got := tb.PendingQuestion("d1"); got != "" {
		t.Fatalf("with none asked it's %q", got)
	}
	tb.Viewed("d1", "s1")
	raise(t, path, "s1", hookclient.QuestionTool, twoAsked)
	id := ""
	for end := time.Now().Add(5 * time.Second); id == "" && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		id = tb.PendingQuestion("d1")
	}
	if id == "" || tb.PendingQuestion("d2") != "" {
		t.Fatalf("d1's question is %q and d2's %q, want one and none", id, tb.PendingQuestion("d2"))
	}
	if tb.Pending("d1") != "" {
		t.Error("the question counts as a permission request")
	}
	for k := range 4 {
		tb.Observe("s1", time.Now().Add(time.Duration(k+1)*2*ReadingGap), false, true)
	}
	if got := tb.PendingQuestion("d1"); got != id {
		t.Errorf("four readings later it's %q, want %q still", got, id)
	}
}
