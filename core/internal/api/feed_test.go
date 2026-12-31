package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/spelling"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/internal/watch"
)

// feeding is a server on a real connection, since a feed is about one. No beat
// is due until the test says so.
type feeding struct {
	t      *testing.T
	srv    *Server
	http   *http.Server
	origin string
	client *http.Client
	stop   context.CancelFunc
	logged *logged

	mu  sync.Mutex
	due []context.CancelFunc
}

// logged is what was logged.
type logged struct {
	mu  sync.Mutex
	all bytes.Buffer
}

func (l *logged) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.all.Write(b)
}

func (l *logged) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.all.String()
}

func newFeeding(t *testing.T, srv *Server, change func(*feeding)) *feeding {
	t.Helper()
	f := &feeding{t: t, srv: srv, logged: &logged{}, client: &http.Client{Transport: &http.Transport{}}}
	srv.feeds.period = func(ctx context.Context) (context.Context, context.CancelFunc) {
		due, cancel := context.WithCancel(ctx)
		f.mu.Lock()
		f.due = append(f.due, cancel)
		f.mu.Unlock()
		return due, cancel
	}
	ctx, stop := context.WithCancel(context.Background())
	f.stop, f.http = stop, srv.HTTPServer(ctx)
	f.http.ErrorLog = log.New(f.logged, "", 0)
	if change != nil {
		change(f)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f.origin = "http://" + ln.Addr().String()
	served := make(chan struct{})
	go func() { defer close(served); _ = f.http.Serve(ln) }()
	t.Cleanup(func() {
		stop()
		f.client.CloseIdleConnections()
		_ = f.http.Close()
		<-served
	})
	return f
}

// quiet is a server whose watch loop doesn't run, so its store holds what the
// test puts there and nothing else.
func quiet(t *testing.T) *feeding {
	f := newFeeding(t, testServer(nil, &source{}, &conversations{}, nil), nil)
	f.commits(nil, store.ListKey)
	return f
}

// beat has every feed's next beat fall due.
func (f *feeding) beat() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, due := range f.due {
		due()
	}
	f.due = nil
}

func (f *feeding) request(ctx context.Context, method, path string, body io.Reader) *http.Request {
	f.t.Helper()
	req, err := http.NewRequestWithContext(ctx, method, f.origin+path, body)
	if err != nil {
		f.t.Fatal(err)
	}
	// The guard knows the server by the address the tests share.
	req.Host = addr
	req.Header.Set("Origin", "http://"+addr)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(guard.CredentialHeader, cred)
	return req
}

// do sends a request and returns its answer's status and body, all of it.
func (f *feeding) do(method, path, body string) (int, string) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(f.t.Context(), 20*time.Second)
	defer cancel()
	resp, err := f.client.Do(f.request(ctx, method, path, strings.NewReader(body)))
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		f.t.Fatal(err)
	}
	return resp.StatusCode, string(b)
}

func (f *feeding) open() int {
	f.srv.feeds.mu.Lock()
	defer f.srv.feeds.mu.Unlock()
	return len(f.srv.feeds.open)
}

func (f *feeding) until(what string, ok func() bool) {
	f.t.Helper()
	(&watched{t: f.t}).until(what, ok)
}

// told is one line as a window reads it.
type told struct {
	Kind    string                     `json:"kind"`
	Feed    string                     `json:"feed"`
	Seq     uint64                     `json:"seq"`
	Whole   bool                       `json:"whole"`
	Folders map[string]string          `json:"folders"`
	Put     map[string]json.RawMessage `json:"put"`
	Talks   map[string]store.Tail      `json:"talks"`
	Drop    []string                   `json:"drop"`
}

// stream is a feed as its page reads it.
type stream struct {
	f     *feeding
	id    string
	close func()
	lines chan told

	mu  sync.Mutex
	raw bytes.Buffer
}

// feed opens a feed and reads its hello.
func (f *feeding) feed(windows string) *stream {
	f.t.Helper()
	ctx, cancel := context.WithCancel(f.t.Context())
	resp, err := f.client.Do(f.request(ctx, "POST", "/api/feed", strings.NewReader(`{"windows":`+windows+`}`)))
	if err != nil {
		cancel()
		f.t.Fatal(err)
	}
	s := &stream{f: f, lines: make(chan told, 1000)}
	ended := make(chan struct{})
	s.close = sync.OnceFunc(func() { cancel(); <-ended })
	f.t.Cleanup(s.close)
	go func() {
		defer close(ended)
		defer close(s.lines)
		defer resp.Body.Close()
		in := bufio.NewReader(resp.Body)
		for {
			b, err := in.ReadBytes('\n')
			if err != nil {
				return
			}
			s.mu.Lock()
			s.raw.Write(b)
			s.mu.Unlock()
			var line told
			if err := json.Unmarshal(b, &line); err != nil {
				line = told{Kind: fmt.Sprintf("not a line (%v): %s", err, b)}
			}
			select {
			case s.lines <- line:
			case <-ctx.Done():
				return
			}
		}
	}()
	if resp.StatusCode != 200 {
		f.t.Fatalf("a feed got %d", resp.StatusCode)
	}
	hello := s.next("the hello")
	if hello.Kind != store.LineHello || len(hello.Feed) < 20 {
		f.t.Fatalf("a feed begins with %+v", hello)
	}
	s.id = hello.Feed
	return s
}

func (s *stream) next(what string) told {
	s.f.t.Helper()
	select {
	case line, ok := <-s.lines:
		if !ok {
			s.f.t.Fatalf("the feed ended before %s", what)
		}
		return line
	case <-time.After(20 * time.Second):
		s.f.t.Fatalf("waited 20 seconds for %s", what)
	}
	return told{}
}

// commit is the next line, which has to be a commit.
func (s *stream) commit(what string) told {
	s.f.t.Helper()
	line := s.next(what)
	if line.Kind != store.LineCommit {
		s.f.t.Fatalf("instead of %s came %+v", what, line)
	}
	return line
}

func (s *stream) ends(what string) {
	s.f.t.Helper()
	for end := time.After(20 * time.Second); ; {
		select {
		case _, ok := <-s.lines:
			if !ok {
				return
			}
		case <-end:
			s.f.t.Fatalf("20 seconds after %s the feed goes on", what)
		}
	}
}

func (s *stream) interest(windows string) {
	s.f.t.Helper()
	if code, body := s.f.do("PUT", "/api/feed/"+s.id+"/interest", `{"windows":`+windows+`}`); code != 204 || body != "" {
		s.f.t.Fatalf("an interest got %d %s", code, body)
	}
}

func (s *stream) said() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.raw.String()
}

func keysOf[V any](m map[string]V) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func (f *feeding) commits(put map[store.Key]store.Value, drop ...store.Key) {
	f.t.Helper()
	if _, changed := f.srv.store.Commit(put, drop); !changed {
		f.t.Fatal("a commit changed nothing")
	}
}

func (f *feeding) session(id, root, name string) {
	f.t.Helper()
	f.commits(map[store.Key]store.Value{store.SessionKey(id): store.Session{ID: id, Name: name, WorkspaceRoot: root}})
}

// talked is a conversation of the items named, from start in the record "r1".
func talked(start int64, texts ...string) store.Talk {
	t := store.Talk{Status: pagedata.StatusOK, Record: "r1", Start: &start}
	for _, text := range texts {
		t.Items = append(t.Items, store.TalkItem{Item: pagedata.Item{ID: "i-" + text[:1], Kind: pagedata.KindPrompt, Text: text}})
	}
	return t
}

func texts(items []store.TalkItem) []string {
	out := []string{}
	for _, it := range items {
		out = append(out, it.Text)
	}
	return out
}

// Neither of the feed's routes nor the refresh answers a request without the
// credential, or one from another page.
func TestFeedGuard(t *testing.T) {
	srv := testServer(nil, &source{}, &conversations{}, nil)
	h := srv.Handler()
	for _, r := range []struct{ method, path string }{
		{"POST", "/api/feed"}, {"PUT", "/api/feed/x/interest"}, {"POST", "/api/refresh"},
	} {
		for name, c := range map[string]struct {
			headers map[string]string
			reason  string
		}{
			"no credential":      {map[string]string{"Origin": "http://" + addr, guard.CredentialHeader: ""}, guard.ReasonCredential},
			"another credential": {map[string]string{"Origin": "http://" + addr, guard.CredentialHeader: "x"}, guard.ReasonCredential},
			"another origin":     {map[string]string{"Origin": "http://127.0.0.1:1"}, guard.ReasonOrigin},
			"no origin":          {nil, guard.ReasonOrigin},
			"another host":       {map[string]string{"Origin": "http://" + addr, "Host": "x"}, guard.ReasonHost},
		} {
			rec := send(t, h, r.method, r.path, `{"windows":[]}`, c.headers)
			if want := `{"reason":"` + c.reason + `"}`; rec.Code != 403 || strings.TrimSpace(rec.Body.String()) != want {
				t.Errorf("%s %s with %s got %d %s, want 403 %s", r.method, r.path, name, rec.Code, rec.Body, want)
			}
		}
	}
	if len(srv.feeds.open) != 0 {
		t.Error("a request that was refused opened a feed")
	}
}

// An interest names 20 windows and has 64 KiB at most, and there are 32 feeds
// at most. A place is there again once a feed has ended.
func TestFeedLimits(t *testing.T) {
	f := quiet(t)
	windows := func(n int) string {
		return `{"windows":[` + strings.TrimSuffix(strings.Repeat(`{"workspace":"/nowhere","open":"nobody"},`, n), ",") + `]}`
	}
	long := func(n int) string { return windows(1) + strings.Repeat(" ", n-len(windows(1))) }
	first := f.feed("[]")
	interest := "/api/feed/" + first.id + "/interest"
	for _, c := range []struct {
		name, body string
		want       int
	}{
		{"20 windows", windows(20), 204},
		{"21 windows", windows(21), 400},
		{"64 KiB", long(64 << 10), 204},
		{"a byte more", long(64<<10 + 1), 413},
		{"no body", "", 400},
		{"half a body", `{"windows":[`, 400},
		{"two bodies", `{"windows":[]}{"windows":[]}`, 400},
		{"no windows", `{}`, 400},
		{"windows that are null", `{"windows":null}`, 400},
		{"a start before the record", `{"windows":[{"open":"d1","start":-1,"record":"r"}]}`, 400},
		{"an answer yet to come", `{"windows":[{"open":"d1","silent":-1}]}`, 400},
		{"a silence longer than a number", `{"windows":[{"open":"d1","silent":99999999999999999999}]}`, 400},
	} {
		if code, body := f.do("PUT", interest, c.body); code != c.want {
			t.Errorf("an interest with %s got %d %s, want %d", c.name, code, body, c.want)
		}
		if c.want == 204 {
			continue
		}
		if code, body := f.do("POST", "/api/feed", c.body); code != c.want {
			t.Errorf("a feed with %s got %d %s, want %d", c.name, code, body, c.want)
		}
	}
	for f.open() < 32 {
		f.feed(`[{"workspace":"/nowhere","open":"nobody"}]`)
	}
	if code, body := f.do("POST", "/api/feed", windows(1)); code != 503 || !strings.Contains(body, reasonTooMany) {
		t.Errorf("a 33rd feed got %d %s, want 503", code, body)
	}
	first.close()
	f.until("the ended feed's place", func() bool { return f.open() == 31 })
	f.feed("[]")
	if code, _ := f.do("PUT", interest, windows(1)); code != 404 {
		t.Errorf("an interest for the ended feed got %d, want 404", code)
	}
}

// The bodies and answers the page counts on, as it writes and reads them.
func TestFeedRequests(t *testing.T) {
	const body = `{"windows":[{"workspace":"/ws","open":"d1","start":120,"record":"r1"},{"workspace":"/other","silent":12},{"workspace":""}]}`
	start := int64(120)
	want := store.Interest{Windows: []store.Window{
		{Workspace: "/ws", Open: "d1", Start: &start, Record: "r1"}, {Workspace: "/other", Silent: 12}, {},
	}}
	req, err := http.NewRequest("POST", "/api/feed", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := readInterest(nil, req); !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("the page's body reads as %+v, want %+v", got, want)
	}

	f := quiet(t)
	f.session("d1", "/ws", "one")
	f.session("d2", "/other", "two")
	s := f.feed(strings.TrimSuffix(strings.TrimPrefix(body, `{"windows":`), "}"))
	if line := s.commit("the first commit"); !line.Whole || !slices.Equal(keysOf(line.Put), []string{"session/d1", "session/d2"}) {
		t.Errorf("the first commit is %+v", line)
	}
	path := "/api/feed/" + s.id + "/interest"
	if code, answer := f.do("PUT", path, body); code != 204 || answer != "" {
		t.Errorf("an interest got %d %s, want 204 and nothing", code, answer)
	}
	s.close()
	f.until("the feed to end", func() bool { return f.open() == 0 })
	for _, p := range []string{path, "/api/feed/never/interest"} {
		if code, _ := f.do("PUT", p, body); code != 404 {
			t.Errorf("an interest for a feed that isn't there got %d, want 404", code)
		}
	}
	// The handler may have the feed in hand as it ends.
	ended := &feed{reader: f.srv.store.Reader(want)}
	f.srv.endFeed("x", ended)
	if f.srv.setInterest("x", ended, want) {
		t.Error("a feed that ended took an interest")
	}
}

// A feed's first commit is there at once and whole, with nothing in the store
// too. Then each line has what changed and no more.
func TestFeedStream(t *testing.T) {
	const x = "talk/x"
	open := func(t *testing.T, texts ...string) (*feeding, *stream) {
		f := quiet(t)
		f.session("x", "/ws", "one")
		f.commits(map[store.Key]store.Value{x: talked(0, texts...)})
		s := f.feed(`[{"workspace":"/ws","open":"x"}]`)
		if line := s.commit("the first commit"); !line.Whole || line.Talks[x].Keep != 0 || len(line.Talks[x].Items) != len(texts) || line.Put["session/x"] == nil {
			t.Fatalf("the first commit is %+v", line)
		}
		return f, s
	}
	wantTail := func(t *testing.T, line told, keep int, items ...string) {
		t.Helper()
		got, ok := line.Talks[x]
		if !ok || line.Whole || got.Keep != keep || !slices.Equal(texts(got.Items), items) || len(line.Put) != 0 || got.Head.Items != nil {
			t.Errorf("the line is %+v, want %d items kept and then %q alone", line, keep, items)
		}
	}

	t.Run("an empty store", func(t *testing.T) {
		f := quiet(t)
		s := f.feed(`[{"workspace":"/ws"}]`)
		if line := s.commit("the first commit"); !line.Whole || len(line.Put)+len(line.Talks)+len(line.Drop) != 0 {
			t.Errorf("the first commit of nothing is %+v", line)
		}
	})
	t.Run("an item more", func(t *testing.T) {
		f, s := open(t, "a", "b")
		f.commits(map[store.Key]store.Value{x: talked(0, "a", "b", "c")})
		wantTail(t, s.commit("the item"), 2, "c")
	})
	t.Run("a change in the middle", func(t *testing.T) {
		f, s := open(t, "a", "b", "c")
		f.commits(map[store.Key]store.Value{x: talked(0, "a", "b2", "c")})
		wantTail(t, s.commit("the change"), 1, "b2", "c")
		f.commits(map[store.Key]store.Value{x: talked(0, "a", "b2", "c", "d")})
		wantTail(t, s.commit("the next item"), 3, "d")
	})
	t.Run("a new whole commit", func(t *testing.T) {
		f, s := open(t, "a", "b")
		f.session("y", "/other", "two")
		s.interest(`[{"workspace":"/ws","open":"x"},{"workspace":"/other"}]`)
		line := s.commit("the whole commit")
		if !line.Whole || !slices.Equal(texts(line.Talks[x].Items), []string{"a", "b"}) || !slices.Equal(keysOf(line.Put), []string{"session/x", "session/y"}) {
			t.Errorf("the line is %+v, want everything", line)
		}
		f.commits(map[store.Key]store.Value{x: talked(0, "a", "b", "c")})
		wantTail(t, s.commit("the item after it"), 2, "c")
	})
	t.Run("an entry dropped and made again", func(t *testing.T) {
		f, s := open(t, "a", "b")
		f.commits(nil, x)
		if line := s.commit("the drop"); line.Whole || !slices.Equal(line.Drop, []string{x}) {
			t.Errorf("the line is %+v, want %s dropped", line, x)
		}
		f.commits(map[store.Key]store.Value{x: talked(0, "a", "b")})
		wantTail(t, s.commit("the entry made again"), 0, "a", "b")
	})
	t.Run("a reader that fell behind", func(t *testing.T) {
		// The feed is held as it encodes one line, while five commits pass.
		f := quiet(t)
		held, release := make(chan struct{}), make(chan struct{})
		encode := f.srv.feeds.encode
		f.srv.feeds.encode = func(l store.Line) ([]byte, error) {
			if v, ok := l.Put["session/x"]; ok && v.(store.Session).Name == "held" {
				close(held)
				<-release
			}
			return encode(l)
		}
		f.session("x", "/ws", "one")
		f.session("z", "/ws", "three")
		f.commits(map[store.Key]store.Value{x: talked(0, "a", "b")})
		s := f.feed(`[{"workspace":"/ws","open":"x"}]`)
		s.commit("the first commit")
		f.session("x", "/ws", "held")
		<-held
		f.session("x", "/ws", "four")
		f.commits(map[store.Key]store.Value{x: talked(0, "a", "b", "c")})
		f.commits(map[store.Key]store.Value{x: talked(0, "a", "b", "c", "d")})
		f.session("x", "/ws", "five")
		f.commits(nil, "session/z")
		close(release)
		s.commit("the held line")
		line := s.commit("all that passed")
		if line.Whole || !slices.Equal(line.Drop, []string{"session/z"}) || !strings.Contains(string(line.Put["session/x"]), "five") ||
			line.Talks[x].Keep != 2 || !slices.Equal(texts(line.Talks[x].Items), []string{"c", "d"}) {
			t.Errorf("the line is %+v, want the last of each, once", line)
		}
		f.session("y", "/ws", "six")
		if line := s.commit("the next change"); !slices.Equal(keysOf(line.Put), []string{"session/y"}) || len(line.Talks) != 0 {
			t.Errorf("the line after it is %+v, want y alone", line)
		}
	})
}

// prompts are the texts a person sent.
func prompts(items []store.TalkItem) []string {
	out := []string{}
	for _, it := range items {
		if it.Kind == pagedata.KindPrompt {
			out = append(out, it.Text)
		}
	}
	return out
}

// prompted is a person's message in a session's record, always as long.
func prompted(session string, n int) string {
	return fmt.Sprintf(`{"type":"user","uuid":"p%03d","sessionId":"%s","origin":{"kind":"human"},"message":{"content":"ask %03d"}}`+"\n", n, session, n)
}

// reading is a feeding whose watch loop runs and reads real records.
func reading(t *testing.T, before func(*watched)) (*watched, *feeding) {
	t.Helper()
	w := newWatched(t, func(w *watched) {
		w.srv.conversations = transcript.Source{Home: w.home}
		if before != nil {
			before(w)
		}
	})
	return w, newFeeding(t, w.srv, nil)
}

// appends writes to the end of a session's record.
func (w *watched) appends(id, session, text string) {
	w.t.Helper()
	path := transcript.RecordPath(w.home, "/ws/"+id, session)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		w.t.Fatal(err)
	}
	out, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		w.t.Fatal(err)
	}
	defer out.Close()
	if _, err := out.WriteString(text); err != nil {
		w.t.Fatal(err)
	}
}

// talkOf is the next line's part of a conversation, whatever else comes first.
func (s *stream) talkOf(what, id string) store.Tail {
	s.f.t.Helper()
	for {
		if tail, ok := s.commit(what).Talks["talk/"+id]; ok {
			return tail
		}
	}
}

// Two windows on one conversation get it from the earlier of their starts. A
// start in another record counts for nothing.
func TestFeedStarts(t *testing.T) {
	w, f := reading(t, nil)
	text := ""
	for i := range 60 {
		text += prompted("s1", i)
	}
	size := int64(len(prompted("s1", 0)))
	w.appends("d1", "s1", text)
	s := f.feed(`[{"workspace":"/ws","open":"d1"}]`)
	first := s.talkOf("the conversation", "d1")
	if first.Keep != 0 || first.Head.Record == "" || len(prompts(first.Items)) == 0 || *first.Head.Start <= 5*size {
		t.Fatalf("the conversation is %+v with %d items, want the end of the record", first.Head, len(first.Items))
	}

	other := fmt.Sprintf(`[{"workspace":"/ws","open":"d1"},{"workspace":"/ws","open":"d1","start":%d,"record":"another"}]`, 5*size)
	s.interest(other)
	w.appends("d1", "s1", prompted("s1", 60))
	if got := s.talkOf("an item more", "d1"); got.Keep == 0 || !slices.Equal(prompts(got.Items), []string{"ask 060"}) || *got.Head.Start != *first.Head.Start {
		t.Errorf("with a start in another record came %+v, %d kept and %q; want the one item more", got.Head, got.Keep, texts(got.Items))
	}

	s.interest(strings.Replace(other, "another", first.Head.Record, 1))
	got := s.talkOf("the earlier start", "d1")
	if got.Keep != 0 || len(prompts(got.Items)) != 56 || got.Items[0].Text != "ask 005" || *got.Head.Start != 5*size {
		t.Errorf("with an earlier start came %+v, %d kept and %d items; want all from the sixth", got.Head, got.Keep, len(got.Items))
	}
}

// Each of 20 windows on 20 conversations gets each change, in under 2 seconds.
func TestTwentyWindows(t *testing.T) {
	const n = 20
	w, f := reading(t, func(w *watched) {
		var all []tasks.Session
		for i := range n {
			id, s := fmt.Sprintf("d%d", i+1), fmt.Sprintf("s%d", i+1)
			all = append(all, listedAs(id, s))
			w.says(s, `"status":"busy"`)
			w.appends(id, s, prompted(s, 0))
		}
		w.lists(all...)
	})
	var windows []string
	for i := range n {
		windows = append(windows, fmt.Sprintf(`{"workspace":"/ws","open":"d%d"}`, i+1))
	}
	s := f.feed("[" + strings.Join(windows, ",") + "]")
	// gets reads on until each conversation holds want messages.
	held := map[string][]store.TalkItem{}
	gets := func(want int) {
		t.Helper()
		for done := false; !done; {
			line := s.commit("every conversation")
			if line.Whole {
				clear(held)
			}
			for k, tail := range line.Talks {
				if tail.Keep > len(held[k]) {
					t.Fatalf("%s keeps %d items of %d", k, tail.Keep, len(held[k]))
				}
				held[k] = append(slices.Clone(held[k][:tail.Keep]), tail.Items...)
			}
			done = len(held) == n
			for _, got := range held {
				done = done && len(prompts(got)) == want
			}
		}
	}
	gets(1)
	for round := range 3 {
		began := time.Now()
		for i := range n {
			w.appends(fmt.Sprintf("d%d", i+1), fmt.Sprintf("s%d", i+1), prompted(fmt.Sprintf("s%d", i+1), round+1))
		}
		gets(round + 2)
		if took := time.Since(began); took > 2*time.Second {
			t.Errorf("20 changes took %s to arrive, want at most 2 seconds", took)
		}
	}
}

// What an interest newly covers comes whole in the next line, also when the
// feed has long been sent other things, and what it no longer covers is dropped.
func TestInterestCoversMore(t *testing.T) {
	f := quiet(t)
	f.session("x", "/ws", "one")
	f.session("y", "/other", "two")
	f.commits(map[store.Key]store.Value{"talk/y": talked(0, "a", "b", "c")})
	s := f.feed(`[{"workspace":"/ws"}]`)
	if line := s.commit("the first commit"); !slices.Equal(keysOf(line.Put), []string{"session/x"}) || len(line.Talks) != 0 {
		t.Errorf("the first commit is %+v, want x alone", line)
	}
	s.interest(`[{"workspace":"/ws"},{"workspace":"/other","open":"y"}]`)
	line := s.commit("what's newly covered")
	if tail := line.Talks["talk/y"]; !line.Whole || !slices.Equal(keysOf(line.Put), []string{"session/x", "session/y"}) || tail.Keep != 0 || len(tail.Items) != 3 {
		t.Errorf("the line after the interest is %+v, want all of x and y", line)
	}
	s.interest(`[{"workspace":"/other"}]`)
	if line := s.commit("the drops"); line.Whole || !slices.Equal(line.Drop, []string{"session/x", "talk/y"}) || len(line.Put) != 0 {
		t.Errorf("the line after the smaller interest is %+v, want x and the conversation dropped", line)
	}
}

// A window that names its workspace by a link gets the sessions of the folder it
// leads to. One opened before niwa listed the workspace gets them at a beat after
// niwa has, and an interest sent later is settled too.
func TestFeedSettlesTheWorkspace(t *testing.T) {
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(folder, "link")
	if err := os.Symlink(folder, link); err != nil {
		t.Fatal(err)
	}
	folders := spelling.New()
	srv := testServer(nil, &source{}, &conversations{}, nil)
	srv.SetFolders(folders)
	f := newFeeding(t, srv, nil)
	f.commits(nil, store.ListKey)
	f.session("x", folder, "one")
	f.session("y", "/other", "two")
	linked := `[{"workspace":` + strconv.Quote(link) + `}]`

	s := f.feed(`[{"workspace":` + strconv.Quote(link) + `,"silent":5}]`)
	if line := s.commit("the first commit"); len(line.Put) != 0 || line.Folders[link] != link {
		t.Errorf("before niwa listed the workspace came %+v, want no session and the link as it is", line)
	}
	// The page said so 10 seconds ago.
	kept := srv.feeds.get(s.id)
	kept.mu.Lock()
	kept.at = kept.at.Add(-10 * time.Second)
	kept.mu.Unlock()
	r := folders.Read()
	r.Listed([]string{link})
	r.End()
	f.beat()
	if line := s.next("the beat"); line.Kind != store.LineBeat {
		t.Errorf("instead of the beat came %+v", line)
	}
	if line := s.commit("the workspace's session"); !slices.Equal(keysOf(line.Put), []string{"session/x"}) || line.Folders[link] != folder {
		t.Errorf("once niwa listed the workspace came %+v, want x and the link's folder", line)
	}
	kept.mu.Lock()
	if silent := kept.shown.Windows[0].Silent; silent < 15 {
		t.Errorf("a window silent for 5 seconds 10 seconds ago is told on as silent for %d", silent)
	}
	kept.mu.Unlock()
	// Two beats, so the first one's settling is over by the second.
	quietBeats := func(when string) {
		t.Helper()
		for range 2 {
			f.until("the next beat to be waited for", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.due) > 0 })
			f.beat()
			if line := s.next("a beat"); line.Kind != store.LineBeat {
				t.Errorf("%s came %+v, want beats alone", when, line)
			}
		}
	}
	quietBeats("with nothing new")
	s.interest(`[{"workspace":"/other"}]`)
	if line := s.commit("the other workspace"); !slices.Equal(keysOf(line.Put), []string{"session/y"}) {
		t.Errorf("the other workspace came as %+v", line)
	}
	quietBeats("after a changed interest")
	s.interest(linked)
	if line := s.commit("the first one again"); !slices.Equal(keysOf(line.Put), []string{"session/x"}) {
		t.Errorf("an interest with the link brought %+v, want x", line)
	}

	if line := f.feed(linked).commit("a new feed's first commit"); !slices.Equal(keysOf(line.Put), []string{"session/x"}) {
		t.Errorf("a feed opened with the link has %+v, want x", line)
	}
}

// A window loaded by a link while niwa gave no list isn't sent on to the folder,
// so its page has the link alone. Its sessions come under the folder, and the
// page compares the two as plain text, so the feed says where the link leads.
func TestAWindowLeftOnALink(t *testing.T) {
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(folder, "link")
	if err := os.Symlink(folder, link); err != nil {
		t.Fatal(err)
	}
	folders := spelling.New()
	srv := testServer(nil, &source{}, &conversations{}, nil)
	srv.SetFolders(folders)
	f := newFeeding(t, srv, nil)
	f.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	address := "/?workspace=" + url.QueryEscape(link)

	folders.Read().End() // niwa's first list failed.
	if code, _ := f.do("GET", address, ""); code != http.StatusOK {
		t.Fatalf("with no list from niwa the window got %d, want its page under the link", code)
	}
	r := folders.Read()
	r.Listed([]string{link})
	r.End()
	f.session("x", folder, "one")

	line := f.feed(`[{"workspace":` + strconv.Quote(link) + `}]`).commit("the first commit")
	var x store.Session
	if err := json.Unmarshal(line.Put["session/x"], &x); err != nil {
		t.Fatalf("the window's session came as %s: %v", line.Put["session/x"], err)
	}
	if x.WorkspaceRoot != folder {
		t.Errorf("the session's workspace is %q, want the folder %q", x.WorkspaceRoot, folder)
	}
	if got := line.Folders[link]; got != x.WorkspaceRoot {
		t.Errorf("the page knows its workspace as %q and its session's as %q, and the feed says the first is %q", link, x.WorkspaceRoot, got)
	}
	// Loaded now, it's sent on.
	if code, _ := f.do("GET", address, ""); code != http.StatusTemporaryRedirect {
		t.Errorf("once niwa gave its list the window got %d, want 307", code)
	}
}

// An interest sent as its feed ends is taken before the end or refused after it.
// One taken later would have its conversation count as open for good.
func TestInterestAsTheFeedEnds(t *testing.T) {
	began := time.Now()
	w, f := reading(t, func(w *watched) {
		// Eight times as fast, so what an ended feed had open soon goes.
		w.srv.now = func() time.Time { return began.Add(8 * time.Since(began)) }
		w.appends("d1", "s1", prompted("s1", 0))
	})
	for range 20 {
		s := f.feed(`[{"workspace":"/ws"}]`)
		s.interest(`[{"workspace":"/ws","open":"d1"}]`)
		w.until("the conversation", func() bool { _, held := w.srv.store.Get("talk/d1"); return held })
		go s.close()
		for code := 204; code != 404; {
			code, _ = f.do("PUT", "/api/feed/"+s.id+"/interest", `{"windows":[{"workspace":"/ws","open":"d1"}]}`)
			if code != 204 && code != 404 {
				t.Fatalf("an interest got %d as its feed ended, want 204 or 404", code)
			}
		}
	}
	f.until("every place to be free", func() bool { return f.open() == 0 })
	w.until("the conversation to go", func() bool {
		_, held := w.srv.store.Get("talk/d1")
		return !held
	})
}

// A beat comes when it's due, with nothing else to say and in the middle of one
// commit after another.
func TestFeedBeats(t *testing.T) {
	due, cancel := newFeeds().period(t.Context())
	defer cancel()
	if at, ok := due.Deadline(); !ok || time.Until(at) > 5*time.Second || time.Until(at) < 4*time.Second {
		t.Errorf("a beat is due in %s, want 5 seconds", time.Until(at))
	}

	f := quiet(t)
	s := f.feed(`[{"workspace":"/ws"}]`)
	s.commit("the first commit")
	for range 3 {
		f.beat()
		if line := s.next("a beat"); !reflect.DeepEqual(line, told{Kind: store.LineBeat}) {
			t.Errorf("with nothing to say came %+v, want a beat alone", line)
		}
		f.until("the next beat to be waited for", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.due) > 0 })
	}

	// Each line is encoded only once the next change is in the store, so there's
	// always one to send. The beat falls due while a commit is encoded.
	encode, n := f.srv.feeds.encode, 0
	busy := quiet(t)
	busy.srv.feeds.encode = func(l store.Line) ([]byte, error) {
		if l.Kind == store.LineCommit {
			n++
			busy.srv.store.Commit(map[store.Key]store.Value{"session/x": store.Session{ID: "x", WorkspaceRoot: "/ws", Name: fmt.Sprint(n)}}, nil)
			if n%5 == 0 {
				busy.beat()
			}
		}
		return encode(l)
	}
	s = busy.feed(`[{"workspace":"/ws"}]`)
	for range 3 {
		for i := range 5 {
			if line := s.next("a commit"); line.Kind != store.LineCommit {
				t.Fatalf("instead of commit %d since the last beat came %+v", i+1, line)
			}
		}
		if line := s.next("the beat"); line.Kind != store.LineBeat {
			t.Fatalf("with a beat due came %+v", line)
		}
	}
	s.close()
}

// A feed goes on past the server's limits on reading and writing, which hold for
// every other request as before.
func TestFeedOutlastsLimits(t *testing.T) {
	const limit = 200 * time.Millisecond
	f := newFeeding(t, testServer(nil, &source{}, &conversations{}, nil), func(f *feeding) {
		if f.http.ReadTimeout != 10*time.Second || f.http.WriteTimeout <= f.http.ReadTimeout {
			t.Errorf("the server's limits are %s to read and %s to write, want 10 seconds, and more than that", f.http.ReadTimeout, f.http.WriteTimeout)
		}
		// As on the real server, an answer has longer than a body.
		f.http.ReadTimeout, f.http.WriteTimeout, f.http.IdleTimeout = limit, 3*limit, limit
	})
	s := f.feed(`[{"workspace":"/ws"}]`)
	s.commit("the first commit")
	for i := range 3 {
		// The limits have to pass; there's no other sign of that.
		time.Sleep(4 * limit)
		f.session("x", "/ws", fmt.Sprint(i))
		s.commit("a change after the limits")
	}

	conn, err := net.Dial("tcp", strings.TrimPrefix(f.origin, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	if _, err := fmt.Fprintf(conn, "POST /api/feed HTTP/1.1\r\nHost: %s\r\nOrigin: http://%s\r\n%s: %s\r\nContent-Length: 14\r\n\r\n{\"wind", addr, addr, guard.CredentialHeader, cred); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("a body that stops halfway got %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Errorf("a body that stops halfway got %d, want 400 once the limit has passed", resp.StatusCode)
	}
	f.session("x", "/ws", "last")
	s.commit("a change after another request was cut off")
}

// big is a conversation no connection's buffers hold.
func big(mark string) store.Talk {
	t := talked(0, mark)
	for i := range 256 {
		t.Items = append(t.Items, store.TalkItem{Item: pagedata.Item{ID: fmt.Sprint(i), Kind: pagedata.KindPrompt, Text: mark + strings.Repeat("x", 64<<10)}})
	}
	return t
}

// bigWrites returns what waits until a feed is about to write a line with a big
// conversation. It's called before any feed is opened.
func (f *feeding) bigWrites() (wait func()) {
	encode, begun := f.srv.feeds.encode, make(chan struct{})
	begin := sync.OnceFunc(func() { close(begun) })
	f.srv.feeds.encode = func(l store.Line) ([]byte, error) {
		b, err := encode(l)
		if len(b) > 256*64<<10 {
			begin()
		}
		return b, err
	}
	return func() {
		f.t.Helper()
		select {
		case <-begun:
		case <-time.After(20 * time.Second):
			f.t.Fatal("waited 20 seconds for a big line")
		}
	}
}

// halfRead opens a feed whose page has read the answer's head and nothing since.
// No feed may be on its way out: the new one is known by there being one more.
// Its receive buffer is a small one, so that it's soon full.
func (f *feeding) halfRead(windows string) net.Conn {
	f.t.Helper()
	return f.unread(windows, 4<<10)
}

// unread is halfRead with a receive buffer of a size, or the system's own for 0.
// A reader that goes on needs that one: Linux let 8 KiB through a small one every
// 200 milliseconds, however fast it was read.
func (f *feeding) unread(windows string, buffer int) net.Conn {
	f.t.Helper()
	conn := f.dial(buffer)
	f.openOn(conn, windows)
	return conn
}

func (f *feeding) dial(buffer int) net.Conn {
	f.t.Helper()
	conn, err := net.Dial("tcp", strings.TrimPrefix(f.origin, "http://"))
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = conn.Close() })
	if buffer > 0 {
		if err := conn.(*net.TCPConn).SetReadBuffer(buffer); err != nil {
			f.t.Fatal(err)
		}
	}
	return conn
}

func (f *feeding) openOn(conn net.Conn, windows string) {
	f.t.Helper()
	before := f.open()
	if err := f.request(f.t.Context(), "POST", "/api/feed", strings.NewReader(`{"windows":`+windows+`}`)).Write(conn); err != nil {
		f.t.Fatal(err)
	}
	f.until("the feed to open", func() bool { return f.open() == before+1 })
}

// longTalk answers every conversation with a big one.
type longTalk struct{ conversations }

func (c *longTalk) ConversationWithCalls(ctx context.Context, t tasks.Task, w pagedata.ConversationWindow) (pagedata.Conversation, []transcript.Call) {
	doc, calls := c.conversations.ConversationWithCalls(ctx, t, w)
	for _, item := range big("a").Items {
		doc.Items = append(doc.Items, item.Item)
	}
	return doc, calls
}

// readLong reads a longTalk's answer over conn as fast as it comes, and leaves conn
// open for the next request.
func (f *feeding) readLong(conn net.Conn) {
	f.t.Helper()
	if err := f.request(f.t.Context(), "GET", "/api/tasks/d1/conversation", nil).Write(conn); err != nil {
		f.t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReaderSize(conn, 64<<10), nil)
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	if n, err := io.Copy(io.Discard, resp.Body); err != nil || resp.StatusCode != 200 || n < 256*64<<10 {
		f.t.Fatalf("a long conversation got %d with %d bytes: %v", resp.StatusCode, n, err)
	}
}

// A page that stops reading has its feed ended after 5 seconds, and holds up
// neither another feed, its own interest nor a new one. One that takes 512 KiB every
// 200 milliseconds gets a line that takes longer than that. Slower ones aren't
// promised their feed (bunki#444).
func TestStalledReader(t *testing.T) {
	if got := newFeeds().stall; got != 5*time.Second {
		t.Errorf("a reader is given %s, want 5 seconds", got)
	}

	// Here the reader that stopped is given an hour, so whatever it held up
	// would never come.
	f := quiet(t)
	f.srv.feeds.stall = time.Hour
	writing := f.bigWrites()
	f.session("x", "/ws", "one")
	other := f.feed(`[{"workspace":"/ws"}]`)
	other.commit("the first commit")
	f.halfRead(`[{"workspace":"/ws","open":"x"}]`)
	f.commits(map[store.Key]store.Value{"talk/x": big("a")})
	writing()
	for i := range 5 {
		f.session("x", "/ws", fmt.Sprint(i))
		other.commit("a change beside a reader that stopped")
		other.interest(`[{"workspace":"/ws"}]`)
	}
	f.feed("[]").close()
	f.until("the new feed to end and the stalled one to stay", func() bool { return f.open() == 2 })

	f = quiet(t)
	log.SetOutput(f.logged)
	defer log.SetOutput(os.Stderr)
	const stall = 5 * time.Second // Nothing here sets it: it's what a feed is served with.
	f.session("x", "/ws", "one")
	other = f.feed(`[{"workspace":"/ws"}]`)
	other.commit("the first commit")
	f.halfRead(`[{"workspace":"/ws","open":"x"}]`)
	began := time.Now()
	f.commits(map[store.Key]store.Value{"talk/x": big("a")})
	f.until("the stalled feed to end", func() bool { return f.open() == 1 })
	if took := time.Since(began); took < stall || took > 2*stall {
		t.Errorf("the stalled feed ended after %s, want %s and little more", took, stall)
	}
	if logs := f.logged.String(); logs != "" {
		t.Errorf("a write that failed was logged: %q", logs)
	}
	other.close()
	f.until("the other feed to end", func() bool { return f.open() == 0 })

	slow := f.unread(`[{"workspace":"/ws","open":"x"}]`, 0)
	_ = slow.SetReadDeadline(time.Now().Add(time.Minute))
	in := bufio.NewReaderSize(slow, 64<<10)
	resp, err := http.ReadResponse(in, nil)
	if err != nil {
		t.Fatal(err)
	}
	read, began := 0, time.Now()
	for piece := make([]byte, 512<<10); read < 256*64<<10; {
		n, err := io.ReadFull(resp.Body, piece)
		read += n
		if err != nil {
			t.Fatalf("a slow reader's feed ended after %d bytes and %s: %v", read, time.Since(began), err)
		}
		time.Sleep(200 * time.Millisecond) // This is what makes it slow.
	}
	if took := time.Since(began); took < stall {
		t.Errorf("the slow reader took %s, too little to tell anything", took)
	}
}

// Pages that ask for long conversations and never read them hold up no other read.
func TestUnreadAnswersHoldNoSlot(t *testing.T) {
	f := newFeeding(t, testServer(nil, &source{}, &longTalk{}, nil), nil)
	for range ConversationSlots {
		conn := f.dial(0)
		if err := f.request(t.Context(), "GET", "/api/tasks/d1/conversation", nil).Write(conn); err != nil {
			t.Fatal(err)
		}
		// Its first byte is there, so the answer is being written.
		if _, err := io.ReadFull(conn, make([]byte, 1)); err != nil {
			t.Fatal(err)
		}
	}
	f.readLong(f.dial(0))
}

// A stop doesn't wait for a feed, whether its page reads, has stopped reading,
// or is told of one change after another, nor for a look at the harness's
// folder that hangs.
func TestStopWithAHungLook(t *testing.T) {
	hung, looking := make(chan struct{}), make(chan struct{})
	defer close(hung)
	once := sync.OnceFunc(func() { close(looking) })
	srv := testServer(nil, &listing{}, &conversations{}, nil)
	srv.starting.HarnessHome = t.TempDir()
	srv.SetStatus(watch.Status{
		Mark: func([]tasks.Task, marks.Records, time.Time) []marks.Marked {
			once()
			<-hung
			return nil
		},
	})
	f := newFeeding(t, srv, nil)
	ctx, stopWatch := context.WithCancel(t.Context())
	defer stopWatch()
	watching := make(chan struct{})
	go func() { defer close(watching); srv.Watch(ctx) }()
	<-looking

	writing := f.bigWrites()
	f.session("x", "/ws", "one")
	reader := f.feed(`[{"workspace":"/ws"}]`)
	f.halfRead(`[{"workspace":"/ws","open":"x"}]`)
	f.commits(map[store.Key]store.Value{"talk/x": big("a")})
	changing := make(chan struct{})
	halt := make(chan struct{})
	go func() {
		defer close(changing)
		for i := 0; ; i++ {
			select {
			case <-halt:
				return
			default:
				srv.store.Commit(map[store.Key]store.Value{"session/x": store.Session{ID: "x", WorkspaceRoot: "/ws", Name: fmt.Sprint(i)}}, nil)
				time.Sleep(time.Millisecond)
			}
		}
	}()
	defer func() { close(halt); <-changing }()
	// The stalled write has to have begun. The buffers it fills show nothing, but
	// they're full by the time the other feed was told of a few changes.
	writing()
	for range 10 {
		reader.commit("a change beside a reader that stopped")
	}

	began := time.Now()
	stopWatch()
	f.stop()
	limit, cancel := context.WithTimeout(context.Background(), ShutdownLimit)
	defer cancel()
	if err := f.http.Shutdown(limit); err != nil {
		t.Errorf("the server's drain: %v", err)
	}
	<-watching
	if took := time.Since(began); took > ShutdownLimit {
		t.Errorf("the stop took %s, want at most %s", took, ShutdownLimit)
	}
	if n := f.open(); n != 0 {
		t.Errorf("%d feeds are open after the stop", n)
	}
}

// However a feed ends, its place is free, its windows no longer count, and
// neither what it was sent nor what's logged holds anything of the credential or
// of what a session said.
func TestFeedFails(t *testing.T) {
	const secret = "what a session said"
	for _, how := range []string{"a line that can't be encoded", "a panic", "a write that fails", "its page goes away"} {
		t.Run(how, func(t *testing.T) {
			began := time.Now()
			w, _ := reading(t, func(w *watched) {
				// Eight times as fast, so that 30 seconds pass in four.
				w.srv.now = func() time.Time { return began.Add(8 * time.Since(began)) }
				w.appends("d1", "s1", prompted("s1", 0))
			})
			f := newFeeding(t, w.srv, nil)
			log.SetOutput(f.logged)
			defer log.SetOutput(os.Stderr)
			encode := w.srv.feeds.encode
			w.srv.feeds.encode = func(l store.Line) ([]byte, error) {
				if v, ok := l.Put["session/x"]; ok && v.(store.Session).Name == how {
					switch how {
					case "a panic":
						panic("encoding fails")
					case "a line that can't be encoded":
						return nil, fmt.Errorf("%s %s", cred, secret)
					}
				}
				return encode(l)
			}
			s := f.feed(`[{"workspace":"/x","open":"d1"}]`)
			w.until("the conversation", func() bool { _, ok := w.srv.store.Get("talk/d1"); return ok })
			change := func() { f.session("x", "/x", how) }
			switch how {
			case "a write that fails":
				s.close()
				f.until("the first feed to end", func() bool { return f.open() == 0 })
				conn := f.halfRead(`[{"workspace":"/x","open":"d1"}]`)
				_ = conn.(*net.TCPConn).SetLinger(0)
				_ = conn.Close()
				change()
			case "its page goes away":
				s.close()
			default:
				change()
				s.ends(how)
			}
			f.until("the feed's place", func() bool { return f.open() == 0 })
			w.until("the conversation to be let go of", func() bool { _, ok := w.srv.store.Get("talk/d1"); return !ok })

			said, logs := s.said(), f.logged.String()
			for _, text := range []string{cred, secret} {
				if strings.Contains(said, text) || strings.Contains(logs, text) || strings.Contains(s.id, text) {
					t.Errorf("%q is in the feed, its id or the log:\n%s\n%s", text, said, logs)
				}
			}
			if quiet := strings.HasPrefix(how, "a write") || strings.HasPrefix(how, "its page"); quiet != (logs == "") {
				t.Errorf("%s logged %q", how, logs)
			}
			f.feed("[]")
		})
	}
}

// Refresh takes the page's body, with or without an open session, and answers at
// once with nothing, whatever niwa does: a listing comes through the feeds.
func TestRefreshRoute(t *testing.T) {
	src := &source{hold: make(chan struct{}), started: make(chan struct{}, 10)}
	f := newFeeding(t, testServer(nil, src, &conversations{}, nil), nil)
	s := f.feed(`[{"workspace":"/ws"}]`)
	s.commit("the first commit")
	for _, body := range []string{`{"workspace":"/ws","open":"d1"}`, `{"workspace":"/ws"}`, `{"workspace":"","open":""}`} {
		if code, answer := f.do("POST", "/api/refresh", body); code != 204 || answer != "" {
			t.Errorf("a refresh with %s got %d %s, want 204 and nothing", body, code, answer)
		}
	}
	select {
	case <-src.started:
	case <-time.After(20 * time.Second):
		t.Fatal("a refresh ran no listing in 20 seconds")
	}
	if calls, _, _ := src.stats(); calls != 1 {
		t.Errorf("three presses ran niwa's listing %d times, want once", calls)
	}
	close(src.hold)
	if line := s.commit("the listing"); !slices.Contains(keysOf(line.Put), "session/d1") {
		t.Errorf("the listing came as %+v", line)
	}
	for body, want := range map[string]int{"": 400, "{": 400, `{"workspace":1}`: 400, `{"workspace":"` + strings.Repeat("x", maxRefreshBody) + `"}`: 413} {
		if code, _ := f.do("POST", "/api/refresh", body); code != want {
			t.Errorf("a refresh with %.20q got %d, want %d", body, code, want)
		}
	}
}
