package transcript

import (
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// messageLine is recordOf in the fixture session, as a line of agent message
// message, or of none when that's "".
func messageLine(message, typ, id, second, content string) string {
	l := strings.Replace(recordOf(typ, id, second, content), `"sessionId":"s"`, `"sessionId":"`+fixtureSession+`"`, 1)
	if message != "" {
		l = strings.Replace(l, `"message":{`, `"message":{"id":"`+message+`",`, 1)
	}
	return l + "\n"
}

func useOf(id string) string {
	return `[{"type":"tool_use","id":"` + id + `","name":"Bash","input":{"command":"` + id + `"}}]`
}

func resultOf(id, content string) string {
	return `[{"type":"tool_result","tool_use_id":"` + id + `","content":"` + content + `"}]`
}

const someText = `[{"type":"text","text":"More."}]`

// told writes each call as "<burst>/<its own id> <second made>-<second done>",
// with "?" for one it's unsure of.
func told(calls []Call) []string {
	out := []string{}
	for _, c := range calls {
		s := c.Burst + "/" + c.use + " "
		if !c.At.IsZero() {
			s += c.At.Format("5")
		}
		s += "-"
		if !c.Done.IsZero() {
			s += c.Done.Format("5")
		}
		if c.Unsure {
			s += "?"
		}
		out = append(out, s)
	}
	return out
}

// A window that opens in the middle of a turn also gives the calls before it
// that may still have waited where it starts, and what ends them.
func TestCallsBeforeTheWindow(t *testing.T) {
	prompt := messageLine("", "user", "p1", "0", `"Go."`)
	older := messageLine("m0", "assistant", "l0", "1", useOf("o"))
	a := messageLine("m1", "assistant", "l1", "2", useOf("a"))
	b := messageLine("m1", "assistant", "l2", "3", useOf("b"))
	aDone := messageLine("", "user", "r1", "4", resultOf("a", "ok"))
	cut := messageLine("m1", "assistant", "l3", "5", someText)
	c := messageLine("m1", "assistant", "l4", "6", useOf("c"))
	bDone := messageLine("", "user", "r2", "7", resultOf("b", "ok"))
	noID := func(l string) string {
		return strings.NewReplacer(`"id":"m0",`, "", `"id":"m1",`, "").Replace(l)
	}
	big := strings.Repeat("r", int(earlierCaps.MaxBytes))

	for name, tc := range map[string]struct {
		lines []string
		want  []string
	}{
		"the cut's own message":       {[]string{prompt, older, a, b, aDone, cut, c}, []string{"/a 2-4", "/b 3-", "l4/c 6-"}},
		"a result in the window":      {[]string{prompt, older, a, b, aDone, cut, c, bDone}, []string{"/a 2-4", "/b 3-7", "l4/c 6-"}},
		"an unknown command before":   {[]string{prompt, a, strings.Replace(messageLine("", "system", "u1", "3", `""`), `"type":"system"`, `"type":"system","subtype":"informational","content":"Unknown command: /no"`, 1), b, cut, c}, []string{"/b 3-", "l4/c 6-"}},
		"a record that names none":    {[]string{noID(prompt), noID(older), noID(a), noID(b), aDone, noID(cut), noID(c)}, []string{"/o 1-", "/a 2-4", "/b 3-", "l4/c 6-"}},
		"a turn before any prompt":    {[]string{noID(a), noID(cut), noID(c)}, []string{"/a 2-", "l4/c 6-"}},
		"a sidechain's call":          {[]string{prompt, strings.Replace(a, `"type":"assistant"`, `"type":"assistant","isSidechain":true`, 1), b, cut, c}, []string{"/b 3-", "l4/c 6-"}},
		"more than is read":           {[]string{prompt, a, messageLine("", "user", "r1", "4", resultOf("a", big)), b, cut, c}, []string{"/ -?", "/b 3-", "l4/c 6-"}},
		"an older message, past more": {[]string{prompt, messageLine("", "user", "r0", "1", resultOf("z", big)), older, a, cut, c}, []string{"/a 2-", "l4/c 6-"}},
	} {
		t.Run(name, func(t *testing.T) {
			src, task, path := setupBytes(t, []byte(strings.Join(tc.lines, "")))
			doc, calls := src.ConversationWithCalls(t.Context(), task, pagedata.ConversationWindow{Limit: 2})
			if len(doc.Items) == 0 || doc.Items[0].ID != "l3" {
				t.Fatalf("the window is %q, want one that starts at l3", brief(doc.Items))
			}
			if got := told(calls); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("calls %q, want %q", got, tc.want)
			}

			// Polls of that window keep them, and the next prompt ends them.
			polled := src
			polled.polls = newPollCache()
			from := pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: cursorOf(t, doc.Start)}
			if _, got := polled.ConversationWithCalls(t.Context(), task, from); !reflect.DeepEqual(got, calls) {
				t.Fatalf("the first poll gives calls %q, want %q", told(got), tc.want)
			}
			appendTo(t, path, []byte(messageLine("", "user", "p2", "9", `"Again."`)))
			_, got := polled.ConversationWithCalls(t.Context(), task, from)
			_, fresh := src.ConversationWithCalls(t.Context(), task, from)
			if !reflect.DeepEqual(got, fresh) {
				t.Fatalf("the next poll gives calls %q, a fresh read %q", told(got), told(fresh))
			}
			for _, c := range got {
				if c.Done.IsZero() {
					t.Fatalf("a call still waits after the next prompt: %q", told(got))
				}
			}
		})
	}
}

// A window that starts at a prompt has no call before it that could wait.
func TestNoCallsBeforeAPrompt(t *testing.T) {
	src, task, _ := setupBytes(t, []byte(
		messageLine("", "user", "p1", "0", `"Go."`)+
			messageLine("m1", "assistant", "l1", "1", useOf("a"))+
			messageLine("", "user", "p2", "2", `"Again."`)+
			messageLine("m1", "assistant", "l2", "3", useOf("b"))))
	_, calls := src.ConversationWithCalls(t.Context(), task, pagedata.ConversationWindow{Limit: 2})
	if got, want := told(calls), []string{"l2/b 3-"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("calls %q, want %q", got, want)
	}
}

// A window far into a long turn reads back over its own message, not over the
// turn: measured as the bytes this process reads, on Linux.
func TestCallsBeforeTheWindowReadLittle(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("reads are counted through /proc/self/io")
	}
	var b strings.Builder
	b.WriteString(messageLine("", "user", "p1", "0", `"Go."`))
	filler := strings.Repeat("r", 32<<10)
	for range 256 {
		b.WriteString(messageLine("m0", "assistant", "", "1", useOf("o")))
		b.WriteString(messageLine("", "user", "", "2", resultOf("o", filler)))
	}
	b.WriteString(messageLine("m1", "assistant", "l1", "3", useOf("a")))
	b.WriteString(messageLine("m1", "assistant", "l2", "4", someText))
	b.WriteString(messageLine("m1", "assistant", "l3", "5", useOf("b")))
	src, task, _ := setupBytes(t, []byte(b.String()))
	before, ok := readBytes(t)
	if !ok {
		t.Skip("/proc/self/io isn't readable here")
	}
	_, calls := src.ConversationWithCalls(t.Context(), task, pagedata.ConversationWindow{Limit: 2})
	after, _ := readBytes(t)
	if got, want := told(calls), []string{"/a 3-", "l3/b 5-"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("calls %q, want %q", got, want)
	}
	read := after - before
	t.Logf("a window in a turn of %d bytes read %d bytes", b.Len(), read)
	if read > 1<<20 {
		t.Fatalf("the window read %d bytes of a turn of %d", read, b.Len())
	}
}
