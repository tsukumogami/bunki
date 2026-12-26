package transcript

import (
	"reflect"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// An earlier window's calls, read again with what's past its end, have the
// results that came since, and after them the calls made while one of the
// window's own still waited.
func TestCallsWithLater(t *testing.T) {
	prompt := messageLine("", "user", "p1", "0", `"Go."`)
	a := messageLine("m1", "assistant", "l1", "1", useOf("a"))
	b := messageLine("m1", "assistant", "l2", "2", useOf("b"))
	cut := messageLine("m1", "assistant", "l3", "3", someText)
	c := messageLine("m1", "assistant", "l4", "4", useOf("c"))
	aDone := messageLine("", "user", "r1", "5", resultOf("a", "ok"))
	bDone := messageLine("", "user", "r2", "6", resultOf("b", "ok"))
	d := messageLine("m2", "assistant", "l5", "7", useOf("d"))
	next := messageLine("", "user", "p2", "8", `"Again."`)
	big := messageLine("", "user", "r3", "6", resultOf("c", strings.Repeat("r", int(laterCaps.MaxBytes))))
	sidechain := strings.Replace(c, `"type":"assistant"`, `"type":"assistant","isSidechain":true`, 1)

	for name, tc := range map[string]struct {
		past []string
		want []string
	}{
		"nothing more":                {nil, []string{"l1/a 1-", "l1/b 2-"}},
		"a call since":                {[]string{c}, []string{"l1/a 1-", "l1/b 2-", "/c 4-"}},
		"a result since":              {[]string{c, aDone}, []string{"l1/a 1-5", "l1/b 2-", "/c 4-"}},
		"both done, and a call after": {[]string{c, aDone, bDone, d}, []string{"l1/a 1-5", "l1/b 2-6", "/c 4-"}},
		"the next prompt":             {[]string{c, next, d}, []string{"l1/a 1-8", "l1/b 2-8", "/c 4-8"}},
		"a sidechain's call":          {[]string{sidechain}, []string{"l1/a 1-", "l1/b 2-"}},
		"more than is read":           {[]string{c, aDone, big, bDone, d}, []string{"l1/a 1-5", "l1/b 2-", "/c 4-", "/ 5-?"}},
		"more after both are done":    {[]string{c, aDone, bDone, big, d}, []string{"l1/a 1-5", "l1/b 2-6", "/c 4-"}},
	} {
		t.Run(name, func(t *testing.T) {
			src, task, _ := setupBytes(t, []byte(prompt+a+b+cut+strings.Join(tc.past, "")))
			before := pagedata.ConversationWindow{Mode: pagedata.WindowBefore, At: int64(len(prompt + a + b))}
			doc, calls := src.ConversationWithCalls(t.Context(), task, before)
			if got, want := told(calls), []string{"l1/a 1-", "l1/b 2-"}; !reflect.DeepEqual(got, want) {
				t.Fatalf("the window's calls are %q, want %q", got, want)
			}
			got, err := src.CallsWithLater(t.Context(), task, doc, calls)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(told(got), tc.want) {
				t.Fatalf("calls %q, want %q", told(got), tc.want)
			}
			if got, want := told(calls), []string{"l1/a 1-", "l1/b 2-"}; !reflect.DeepEqual(got, want) {
				t.Fatalf("the window's own calls became %q", got)
			}
		})
	}
}

// A record that's gone, or a window with no end, gives an error and no calls.
func TestCallsWithLaterOfNoRecord(t *testing.T) {
	src, task, _ := setupBytes(t, []byte(messageLine("", "user", "p1", "0", `"Go."`)+messageLine("m1", "assistant", "l1", "1", useOf("a"))))
	doc, calls := src.ConversationWithCalls(t.Context(), task, pagedata.ConversationWindow{})
	if _, err := src.CallsWithLater(t.Context(), task, pagedata.Conversation{}, calls); err == nil {
		t.Error("a window with no end gave calls")
	}
	task.Session.SessionID = "gone"
	if _, err := src.CallsWithLater(t.Context(), task, doc, calls); err == nil {
		t.Error("a record that isn't there gave calls")
	}
}

// The reads past a window's two ends aren't told of a line left out of the
// conversation, one longer than fsread.RecordCaps.MaxLine, which can hold a
// call. So such a line has to end them, for an Unsure call to stand for it: it
// has to be longer than all they may read. No shorter line may be skipped
// either, so one line may take all of the read.
func TestReadsPastAWindowEndAtALineLeftOut(t *testing.T) {
	for name, caps := range map[string]fsread.Caps{"earlierCaps": earlierCaps, "laterCaps": laterCaps} {
		if caps.MaxBytes >= int64(fsread.RecordCaps.MaxLine) {
			t.Errorf("%s reads %d bytes, want fewer than the %d a line of the record may have", name, caps.MaxBytes, fsread.RecordCaps.MaxLine)
		}
		if int64(caps.MaxLine) < caps.MaxBytes {
			t.Errorf("%s skips a line of more than %d bytes and reads on, up to %d", name, caps.MaxLine, caps.MaxBytes)
		}
	}
}
