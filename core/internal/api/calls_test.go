package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// called is a call of session, and its result, in the session's record.
func called(session, use, command, result string) string {
	return fmt.Sprintf(`{"type":"assistant","uuid":"l-%[2]s","sessionId":%[1]q,"message":{"content":[{"type":"tool_use","id":%[2]q,"name":"Bash","input":{"command":%[3]q,"description":"Say it"}}]}}`+"\n"+
		`{"type":"user","uuid":"r-%[2]s","sessionId":%[1]q,"message":{"content":[{"type":"tool_result","tool_use_id":%[2]q,"content":%[4]q}]}}`+"\n", session, use, command, result)
}

func (f *feeding) call(session, call string) pagedata.CallText {
	f.t.Helper()
	code, body := f.do("GET", "/api/tasks/"+session+"/calls/"+call, "")
	var doc pagedata.CallText
	if err := json.Unmarshal([]byte(body), &doc); code != 200 || err != nil {
		f.t.Fatalf("the call got %d %s", code, body)
	}
	if doc.Schema != pagedata.CallTextSchema || doc.Session != session || doc.Call != call {
		f.t.Errorf("asked for %s of %s, the answer is of %s of %s (%q)", call, session, doc.Call, doc.Session, doc.Schema)
	}
	return doc
}

func (f *feeding) wantCall(when, session, call, status, result string) {
	f.t.Helper()
	doc := f.call(session, call)
	got := ""
	if doc.Result != nil {
		got = doc.Result.Head
	}
	if doc.Status != status || got != result {
		f.t.Errorf("%s, the call is %q with the result %q, want %q with %q", when, doc.Status, got, status, result)
	}
}

// callsIn are the ids of the calls in a conversation's items.
func callsIn(items []pagedata.Item) (ids []string) {
	for _, it := range items {
		for _, c := range it.List {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

// A call's text is read for a conversation a route read just now, and for an open one,
// for its latest part and for an earlier one a page read, as long as the record is
// there.
func TestTheTextOfACall(t *testing.T) {
	w, f := reading(t, nil)
	text := prompted("s1", 0) + called("s1", "first", "echo 1", "one")
	for i := range 60 {
		text += prompted("s1", i+1)
	}
	w.appends("d1", "s1", text+called("s1", "last", "echo 2", "two"))

	read := func(query string) (doc pagedata.Conversation) {
		t.Helper()
		code, body := f.do("GET", "/api/tasks/d1/conversation"+query, "")
		if err := json.Unmarshal([]byte(body), &doc); code != 200 || err != nil {
			t.Fatalf("the conversation got %d %s", code, body)
		}
		return doc
	}
	latest := read("")
	last := callsIn(latest.Items)
	if len(last) != 1 {
		t.Fatalf("the latest part has the calls %q, want one", last)
	}
	f.wantCall("with no window on it", "d1", last[0], pagedata.CallTextOK, "two")
	f.wantCall("no read has found", "d1", "0123456789abcdef", pagedata.CallTextNotInRecord, "")

	s := f.feed(`[{"workspace":"/ws","open":"d1"}]`)
	s.talkOf("the conversation", "d1")
	f.wantCall("in the latest part", "d1", last[0], pagedata.CallTextOK, "two")

	whole := callsIn(read("?from=0&limit=500").Items)
	if len(whole) != 2 {
		t.Fatalf("the whole record has the calls %q, want two", whole)
	}
	f.wantCall("in an earlier part", "d1", whole[0], pagedata.CallTextOK, "one")
	f.wantCall("of no call", "d1", "0123456789abcdef", pagedata.CallTextNotInRecord, "")
	f.wantCall("in another session", "d2", whole[0], pagedata.CallTextRecordGone, "")

	// niwa no longer lists the session, and its record is still there.
	w.lists(listedAs("d2", "s2"))
	w.srv.watch.Sent()
	for !s.talkOf("the session to be off the list", "d1").Head.Unlisted {
	}
	f.wantCall("off the list", "d1", last[0], pagedata.CallTextOK, "two")
	if err := os.Remove(transcript.RecordPath(w.home, "/ws/d1", "s1")); err != nil {
		t.Fatal(err)
	}
	f.wantCall("with the record gone", "d1", last[0], pagedata.CallTextRecordGone, "")
}

// Nothing a call was given or answered is in a log line, an error, a file or a line
// of the stream, however its read ends. A command's description is its row's text, so
// the stream has that.
func TestACallsTextGoesNowhereElse(t *testing.T) {
	// All the test's files are here, those of bunki-core included. The name is short:
	// one of them is a socket, whose path macOS takes only up to 104 bytes, half of
	// which its own temporary folder's can be.
	files, err := os.MkdirTemp("", "c")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(files) })
	t.Setenv("TMPDIR", files)
	t.Setenv("GOTMPDIR", files) // t.TempDir goes by it first
	w, f := reading(t, nil)
	w.appends("d1", "s1", prompted("s1", 0)+strings.Replace(called("s1", "one", "echo planted", "planted"), "Say it", "described", 1))
	record := transcript.RecordPath(w.home, "/ws/d1", "s1")
	s := f.feed(`[{"workspace":"/ws","open":"d1"}]`)
	call := s.talkOf("the conversation", "d1").Items[1].List[0].ID
	if doc := f.call("d1", call); doc.Status != pagedata.CallTextOK || doc.Input.Parts[0].Text != "echo planted" || doc.Result.Head != "planted" {
		t.Fatalf("the call is %+v", doc)
	}

	whole, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	answers := ""
	for name, spoil := range map[string]func() error{
		"a line that isn't whole": func() error {
			return os.WriteFile(record, []byte(strings.ReplaceAll(string(whole), `"planted"`, `"planted`)), 0o600)
		},
		"another type for each field": func() error {
			return os.WriteFile(record, []byte(strings.NewReplacer(`"content":[`, `"content":["planted",`, `"uuid":"l-one"`, `"uuid":["planted"]`).Replace(string(whole))), 0o600)
		},
		"no right to read it": func() error {
			if err := os.WriteFile(record, whole, 0o600); err != nil {
				return err
			}
			return os.Chmod(record, 0)
		},
		"a folder in its place": func() error {
			if err := os.Remove(record); err != nil {
				return err
			}
			return os.Mkdir(record, 0o700)
		},
	} {
		if err := os.RemoveAll(record); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(record, whole, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := spoil(); err != nil {
			t.Fatal(err)
		}
		code, body := f.do("GET", "/api/tasks/d1/calls/"+call, "")
		var doc pagedata.CallText
		if err := json.Unmarshal([]byte(body), &doc); err != nil || code != 200 || doc.Status == pagedata.CallTextOK {
			t.Errorf("with %s, the call got %d %s", name, code, body)
		}
		if doc.Input == nil {
			answers += body
		}
	}
	for _, path := range []string{"/api/tasks/d1/calls/planted", "/api/tasks/d1/calls/" + call + "?agent=planted", "/api/tasks/planted/calls/" + call} {
		_, body := f.do("GET", path, "")
		answers += body
	}

	// Its result is in a file of its own, which can't be read.
	kept := filepath.Join(strings.TrimSuffix(record, ".jsonl"), "tool-results", "one.txt")
	if err := os.MkdirAll(filepath.Dir(kept), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kept, []byte("planted"), 0); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(record); err != nil {
		t.Fatal(err)
	}
	beside := fmt.Sprintf(`"toolUseResult":{"persistedOutputPath":%q,"persistedOutputSize":7},"uuid":"r-one"`, kept)
	if err := os.WriteFile(record, []byte(strings.Replace(string(whole), `"uuid":"r-one"`, beside, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if doc := f.call("d1", call); doc.Status != pagedata.CallTextOK || !doc.Result.RestGone {
		t.Errorf("with its file closed to bunki-core, the call is %+v", doc)
	}
	for _, path := range []string{record, filepath.Dir(kept)} {
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
	}

	if !strings.Contains(s.said(), "described") {
		t.Error("the stream hasn't the command's description")
	}
	for where, text := range map[string]string{"an answer that failed": answers, "the log": f.logged.String()} {
		if strings.Contains(text, "described") {
			t.Errorf("%s holds the command's description: %s", where, text)
		}
	}
	for where, text := range map[string]string{"an answer that failed": answers, "the log": f.logged.String(), "the stream": s.said()} {
		if strings.Contains(text, "planted") {
			t.Errorf("%s holds what was planted: %s", where, text)
		}
	}
	own := 0 // the files of bunki-core's data folder
	err = filepath.WalkDir(files, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		if filepath.Base(filepath.Dir(path)) == "data" {
			own++
		}
		b, err := os.ReadFile(path)
		if strings.Contains(string(b), "planted") || strings.Contains(string(b), "described") {
			t.Errorf("the file %s holds what was planted", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if own == 0 {
		t.Error("no file of bunki-core's was looked at")
	}
}

// slowCalls is a source whose reads of a call's text end when the test lets them.
type slowCalls struct {
	conversations
	reads atomic.Int32
	text  func(ctx context.Context) pagedata.CallText
}

func (s *slowCalls) CallText(ctx context.Context, t tasks.Task, p transcript.CallPlace) (pagedata.CallText, transcript.CallPlace) {
	s.reads.Add(1)
	doc := s.text(ctx)
	doc.Schema, doc.Session = pagedata.CallTextSchema, t.Entry.ID
	return doc, p
}

const aCall = "/api/tasks/d1/calls/0123456789abcdef"

func statusOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var doc pagedata.CallText
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != 200 || err != nil {
		t.Fatalf("the call got %d %s", rec.Code, rec.Body)
	}
	return doc.Status
}

// A read that doesn't end is answered as unreadable in time, and so are the
// requests behind it. The text is given once the record can be read.
func TestACallThatTakesTooLong(t *testing.T) {
	hold := make(chan struct{})
	conv := &slowCalls{text: func(context.Context) pagedata.CallText {
		<-hold
		return pagedata.CallText{Status: pagedata.CallTextOK}
	}}
	srv := testServer(nil, &source{}, conv, nil)
	if srv.callLimit != 10*time.Second {
		t.Errorf("a call's text may take %s, want 10 seconds", srv.callLimit)
	}
	srv.callLimit = 50 * time.Millisecond
	h := srv.Handler()
	for range 2 {
		if got := statusOf(t, get(t, h, "GET", aCall, nil)); got != pagedata.CallTextUnreadable {
			t.Errorf("a call that takes too long is %q, want unreadable", got)
		}
	}
	if n := conv.reads.Load(); n != 1 {
		t.Errorf("%d reads ran, want one at a time", n)
	}
	close(hold)
	srv.callLimit = time.Minute
	if got := statusOf(t, get(t, h, "GET", aCall, nil)); got != pagedata.CallTextOK {
		t.Errorf("once it can be read, the call is %q", got)
	}
}

func TestACallsReadThatPanics(t *testing.T) {
	conv := &slowCalls{text: func(context.Context) pagedata.CallText { panic("planted") }}
	h := testServer(nil, &source{}, conv, nil).Handler()
	for range 2 {
		rec := get(t, h, "GET", aCall, nil)
		if got := statusOf(t, rec); got != pagedata.CallTextUnreadable || strings.Contains(rec.Body.String(), "planted") {
			t.Errorf("a read that panics gives %s", rec.Body)
		}
	}
}

// A page that goes away ends the read.
func TestACallThatsDropped(t *testing.T) {
	started, ended := make(chan struct{}), make(chan struct{})
	conv := &slowCalls{text: func(ctx context.Context) pagedata.CallText {
		close(started)
		<-ctx.Done()
		close(ended)
		return pagedata.CallText{Status: pagedata.CallTextUnreadable}
	}}
	h := testServer(nil, &source{}, conv, nil).Handler()
	ctx, drop := context.WithCancel(t.Context())
	answer := serve(ctx, h, aCall)
	<-started
	drop()
	<-ended
	if rec := <-answer; rec.Body.Len() != 0 {
		t.Errorf("a dropped request is answered with %s", rec.Body)
	}
}

// Twenty requests for calls at once leave the conversation's own reads their places.
func TestCallsDontHoldConversationsUp(t *testing.T) {
	hold := make(chan struct{})
	conv := &slowCalls{text: func(context.Context) pagedata.CallText {
		<-hold
		return pagedata.CallText{Status: pagedata.CallTextOK}
	}}
	srv := testServer(nil, &source{}, conv, nil)
	h := srv.Handler()
	var waiting sync.WaitGroup
	var ok atomic.Int32
	for range 20 {
		answer := serve(t.Context(), h, aCall)
		waiting.Go(func() {
			if rec := <-answer; strings.Contains(rec.Body.String(), `"ok"`) {
				ok.Add(1)
			}
		})
	}
	(&watched{t: t}).until("a read to start", func() bool { return conv.reads.Load() == 1 })
	for range 5 {
		if rec := get(t, h, "GET", "/api/tasks/d1/conversation", nil); rec.Code != 200 {
			t.Fatalf("the conversation got %d %s", rec.Code, rec.Body)
		}
	}
	if n := conv.reads.Load(); n != 1 {
		t.Errorf("%d reads of calls run at once, want one", n)
	}
	close(hold)
	waiting.Wait()
	if n := ok.Load(); n != 20 {
		t.Errorf("%d of 20 requests got the text", n)
	}
}
