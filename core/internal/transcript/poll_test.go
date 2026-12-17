package transcript

import (
	"bytes"
	"os"
	"reflect"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// appendTo appends b to the file at path.
func appendTo(t *testing.T, path string, b []byte) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestPollAnswersWhatAFullReadDoes grows a record in pieces cut anywhere,
// in the middle of lines and of turns, and polls the latest window's start
// after each: a poll that reads on from the last one answers the same
// document as a read from the window's start.
func TestPollAnswersWhatAFullReadDoes(t *testing.T) {
	record := bigRecord(40)
	half := bytes.IndexByte(record[len(record)/2:], '\n') + len(record)/2 + 1
	src, task, path := setupBytes(t, record[:half])
	polled := src
	polled.polls = newPollCache()

	latest := src.Conversation(t.Context(), task, pagedata.ConversationWindow{Limit: 10})
	if latest.Status != pagedata.StatusOK || !latest.Earlier {
		t.Fatalf("latest window: status %s, earlier %v", latest.Status, latest.Earlier)
	}
	from := pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: cursorOf(t, latest.Start)}

	for at, step := half, 997; ; at += step {
		got := polled.Conversation(t.Context(), task, from)
		want := src.Conversation(t.Context(), task, from)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("poll at %d bytes of %d:\n got %+v\nwant %+v", at, len(record), got, want)
		}
		if got.Start != latest.Start {
			t.Fatalf("poll at %d bytes started at %s, want %s", at, got.Start, latest.Start)
		}
		if at >= len(record) {
			break
		}
		appendTo(t, path, record[at:min(at+step, len(record))])
	}
	if len(polled.polls.entries) != 1 {
		t.Fatalf("the cache keeps %d windows, want 1", len(polled.polls.entries))
	}
}

// TestPollReadsOnlyWhatWasWrittenSince shows a poll doesn't read again what
// the last one read: a line the last poll read, rewritten in place at the
// same length, still shows as it was, while a line appended since shows.
func TestPollReadsOnlyWhatWasWrittenSince(t *testing.T) {
	prompt := func(id, text string) string {
		return `{"type":"user","uuid":"` + id + `","sessionId":"` + fixtureSession + `","origin":{"kind":"human"},"message":{"content":"` + text + `"}}`
	}
	src, task, path := setupBytes(t, lines(prompt("p1", "first aaaa")))
	src.polls = newPollCache()
	from := pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: 0}
	if doc := src.Conversation(t.Context(), task, from); len(doc.Items) != 2 || doc.Items[0].Text != "first aaaa" {
		t.Fatalf("first poll: %+v", doc.Items)
	}

	if err := os.WriteFile(path, lines(prompt("p1", "first bbbb")), 0o600); err != nil {
		t.Fatal(err)
	}
	appendTo(t, path, lines(prompt("p2", "second")))
	doc := src.Conversation(t.Context(), task, from)
	var texts []string
	for _, it := range doc.Items {
		if it.Kind == pagedata.KindPrompt {
			texts = append(texts, it.Text)
		}
	}
	if !reflect.DeepEqual(texts, []string{"first aaaa", "second"}) {
		t.Fatalf("second poll's prompts = %q, want the first as the last poll read it and the appended one", texts)
	}
}

// TestPollReadsAgainARecordThatChanged: a record replaced by another file,
// or cut shorter than where the last poll stopped, is read from the
// window's start.
func TestPollReadsAgainARecordThatChanged(t *testing.T) {
	prompt := func(id, text string) string {
		return `{"type":"user","uuid":"` + id + `","sessionId":"` + fixtureSession + `","origin":{"kind":"human"},"message":{"content":"` + text + `"}}`
	}
	from := pagedata.ConversationWindow{Mode: pagedata.WindowFrom, At: 0}

	t.Run("replaced", func(t *testing.T) {
		src, task, path := setupBytes(t, lines(prompt("p1", "old"), prompt("p2", "old two")))
		src.polls = newPollCache()
		src.Conversation(t.Context(), task, from)
		next := path + ".new"
		if err := os.WriteFile(next, lines(prompt("q1", "new"), prompt("q2", "new two"), prompt("q3", "new three")), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(next, path); err != nil {
			t.Fatal(err)
		}
		got := src.Conversation(t.Context(), task, from)
		src.polls = nil
		want := src.Conversation(t.Context(), task, from)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("poll of a replaced record:\n got %+v\nwant %+v", got.Items, want.Items)
		}
	})

	t.Run("cut shorter", func(t *testing.T) {
		src, task, path := setupBytes(t, lines(prompt("p1", "one"), prompt("p2", "two")))
		src.polls = newPollCache()
		src.Conversation(t.Context(), task, from)
		if err := os.WriteFile(path, lines(prompt("p1", "x")), 0o600); err != nil {
			t.Fatal(err)
		}
		got := src.Conversation(t.Context(), task, from)
		if len(got.Items) != 2 || got.Items[0].Text != "x" {
			t.Fatalf("poll of a record cut shorter: %+v", got.Items)
		}
	})
}
