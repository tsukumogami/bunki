package store

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// talk is a conversation in the given record from the given place, one item a
// text.
func talk(record string, start int64, texts ...string) Talk {
	out := Talk{Status: pagedata.StatusOK, Record: record, Start: &start}
	for i, text := range texts {
		at := start + int64(i)
		out.Items = append(out.Items, TalkItem{Item: pagedata.Item{ID: text, Text: text}, At: &at})
	}
	return out
}

// showing is the interest of one window on a workspace with a session open.
func showing(workspace, open string) Interest {
	return Interest{Windows: []Window{{Workspace: workspace, Open: open}}}
}

// next gives the reader's next line, which must be there already.
func next(t *testing.T, r *Reader) Line {
	t.Helper()
	line, news := r.take()
	if news != nil {
		t.Fatal("the reader has nothing to say")
	}
	if line.Kind != LineCommit {
		t.Fatalf("the reader gave a %q", line.Kind)
	}
	return line
}

// quiet fails unless the reader would wait.
func quiet(t *testing.T, r *Reader, why string) {
	t.Helper()
	if line, news := r.take(); news == nil {
		t.Errorf("%s, and the reader still says %+v", why, line)
	}
}

func puts(line Line) []Key  { return slices.Sorted(maps.Keys(line.Put)) }
func talks(line Line) []Key { return slices.Sorted(maps.Keys(line.Talks)) }

func texts(items []TalkItem) string {
	var out []string
	for _, item := range items {
		out = append(out, item.Text)
	}
	return strings.Join(out, " ")
}

// received is what a feed's other end holds: each line applied to the last.
type received struct {
	put   map[Key]Value
	talks map[Key]Talk
}

func (h *received) apply(t *testing.T, line Line) {
	t.Helper()
	if line.Whole {
		h.put, h.talks = map[Key]Value{}, map[Key]Talk{}
	}
	for _, k := range line.Drop {
		delete(h.put, k)
		delete(h.talks, k)
	}
	maps.Copy(h.put, line.Put)
	for k, tail := range line.Talks {
		held := h.talks[k].Items
		if tail.Keep > len(held) {
			t.Fatalf("%s keeps %d items of %d", k, tail.Keep, len(held))
		}
		whole := tail.Head
		whole.Items = append(slices.Clone(held[:tail.Keep]), tail.Items...)
		h.talks[k] = whole
	}
}

// matches fails unless what was received is what the store holds under keys.
func (h *received) matches(t *testing.T, s *Store, keys ...Key) {
	t.Helper()
	got := map[Key]any{}
	for k, v := range h.put {
		got[k] = v
	}
	for k, v := range h.talks {
		got[k] = v
	}
	want := map[Key]any{}
	for _, k := range keys {
		v, held := s.Get(k)
		if !held {
			t.Fatalf("the store has no %s", k)
		}
		want[k] = v
	}
	if a, b := encoded(t, got), encoded(t, want); a != b {
		t.Errorf("the reader's end holds\n%s\nand the store\n%s", a, b)
	}
}

func encoded(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The first line is whole and there at once, with an empty store too.
func TestFirstLineIsWhole(t *testing.T) {
	s := New()
	line, err := s.Reader(showing("/w", "")).Next(t.Context())
	if err != nil || !line.Whole || line.Seq != 0 || len(line.Put)+len(line.Talks)+len(line.Drop) != 0 {
		t.Errorf("an empty store's first line: %+v, %v", line, err)
	}
	commit(t, s, map[Key]Value{ListKey: List{}, TalkKey("a"): talk("r", 0, "p")})
	line = next(t, s.Reader(showing("/w", "a")))
	if !line.Whole || line.Seq != 1 || !slices.Equal(puts(line), []Key{ListKey}) || line.Talks[TalkKey("a")].Keep != 0 {
		t.Errorf("a later first line: %+v", line)
	}
}

// A reader waiting in Next gets a commit's three entries in one line, sleeps
// through one that changes nothing, and stops waiting with its context.
func TestWaitingReader(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New()
		r := s.Reader(showing("/w", "a"))
		next(t, r)
		ctx, cancel := context.WithCancel(t.Context())
		type answer struct {
			line Line
			err  error
		}
		got := make(chan answer, 1)
		wait := func() {
			go func() {
				line, err := r.Next(ctx)
				got <- answer{line, err}
			}()
			synctest.Wait()
			select {
			case a := <-got:
				t.Fatalf("the reader didn't wait: %+v", a)
			default:
			}
		}

		wait()
		three := map[Key]Value{
			ListKey:         List{Sessions: []string{"a"}},
			SessionKey("a"): session("a", "/w", "one"),
			TalkKey("a"):    talk("r", 0, "p"),
		}
		commit(t, s, three)
		synctest.Wait()
		a := <-got
		if a.err != nil || a.line.Whole || a.line.Seq != 1 ||
			!slices.Equal(puts(a.line), []Key{ListKey, SessionKey("a")}) || !slices.Equal(talks(a.line), []Key{TalkKey("a")}) {
			t.Errorf("the reader got %+v, %v", a.line, a.err)
		}

		wait()
		s.Commit(three, nil)
		s.Commit(map[Key]Value{SessionKey("b"): session("b", "/other", "")}, nil)
		synctest.Wait()
		if len(got) != 0 {
			t.Fatalf("the reader woke for nothing it's interested in: %+v", <-got)
		}
		cancel()
		if a := <-got; a.err != context.Canceled {
			t.Errorf("a reader whose context ended answered %+v", a)
		}
	})
}

// Commits and readers at once, for the race detector: every line has the
// entries of a commit all at one stage.
func TestNoPartOfACommit(t *testing.T) {
	const rounds, readers = 500, 4
	s := New()
	stage := func(n int) map[Key]Value {
		name := strconv.Itoa(n)
		return map[Key]Value{
			SessionKey("a"): session("a", "/w", name),
			SessionKey("b"): session("b", "/w", name),
			TalkKey("a"):    talk("r", 0, "first", name),
		}
	}
	commit(t, s, stage(0))
	var wg sync.WaitGroup
	for i := range readers {
		wg.Go(func() {
			r := s.Reader(showing("/w", "a"))
			for {
				line, err := r.Next(t.Context())
				if err != nil {
					t.Error(err)
					return
				}
				if len(line.Put) == 0 {
					continue
				}
				a, _ := line.Put[SessionKey("a")].(Session)
				b, _ := line.Put[SessionKey("b")].(Session)
				items := line.Talks[TalkKey("a")].Items
				if len(items) == 0 || a.Name != b.Name || items[len(items)-1].Text != a.Name {
					t.Errorf("reader %d saw part of a commit: %+v", i, line)
					return
				}
				if a.Name == strconv.Itoa(rounds) {
					return
				}
				// The same interest again, as a window's silence makes it.
				r.SetInterest(showing("/w", "a"))
			}
		})
	}
	for n := range rounds {
		commit(t, s, stage(n+1))
	}
	wg.Wait()
}

// A reader that misses 100 commits to one key gets the last value once, and
// holds no more for them, for keys that came and went either.
func TestReaderThatFellBehind(t *testing.T) {
	s := New()
	r := s.Reader(showing("/w", ""))
	commit(t, s, map[Key]Value{SessionKey("a"): session("a", "/w", "0"), SessionKey("b"): session("b", "/w", "0")})
	next(t, r)
	for n := range 100 {
		commit(t, s, map[Key]Value{SessionKey("a"): session("a", "/w", fmt.Sprint(n+1))})
		commit(t, s, map[Key]Value{SessionKey(fmt.Sprint(n)): session("", "/w", "")})
		commit(t, s, nil, SessionKey(fmt.Sprint(n)))
	}
	if len(r.sent) != 2 {
		t.Errorf("after 300 commits the reader holds %d keys, and was sent 2", len(r.sent))
	}
	line := next(t, r)
	if !slices.Equal(puts(line), []Key{SessionKey("a")}) || line.Put[SessionKey("a")].(Session).Name != "100" || len(line.Drop) != 0 {
		t.Errorf("the reader got %+v", line)
	}
	quiet(t, r, "the latest value was given")

	commit(t, s, nil, SessionKey("a"))
	if line := next(t, r); !slices.Equal(line.Drop, []Key{SessionKey("a")}) || len(line.Put) != 0 {
		t.Errorf("after a drop the reader got %+v", line)
	}
	if len(r.sent) != 1 {
		t.Errorf("the reader still holds %d keys, with one entry left", len(r.sent))
	}
}

// A conversation's tail starts at the first item that isn't what the reader
// was last sent, and put after the items kept it's the whole conversation.
func TestTail(t *testing.T) {
	k := TalkKey("a")
	from := func(record string, start, asked int64, texts ...string) Talk {
		out := talk(record, start, texts...)
		out.Asked = &asked
		return out
	}
	type change struct {
		put  Talk
		drop bool
	}
	first := talk("r", 10, "c", "d", "e")
	busy := talk("r", 10, "c", "d", "e")
	busy.Earlier = true
	cases := []struct {
		name    string
		changes []change
		keep    int
		items   string
	}{
		{"an item gained", []change{{put: talk("r", 10, "c", "d", "e", "f")}}, 3, "f"},
		{"a middle item changed", []change{{put: talk("r", 10, "c", "D", "e")}}, 1, "D e"},
		{"an item placed in the middle", []change{{put: talk("r", 10, "c", "x", "d", "e")}}, 1, "x d e"},
		{"the last item gone", []change{{put: talk("r", 10, "c", "d")}}, 2, ""},
		{"no item changed", []change{{put: busy}}, 3, ""},
		{"several commits missed", []change{{put: talk("r", 10, "c", "d", "E")}, {put: talk("r", 10, "c", "D", "E")}, {put: talk("r", 10, "c", "D", "E", "f")}}, 1, "D E f"},
		{"cut short and grown again", []change{{put: talk("r", 10, "c")}, {put: talk("r", 10, "c", "d", "e", "f")}}, 1, "d e f"},
		{"an earlier start", []change{{put: talk("r", 8, "a", "b", "c", "d", "e")}}, 0, "a b c d e"},
		{"an earlier start and as many items", []change{{put: Talk{Record: "r", Start: new(int64), Items: first.Items}}}, 0, "c d e"},
		{"an earlier start refused", []change{{put: from("r", 10, 0, "c", "d", "e")}}, 3, ""},
		{"no start after one", []change{{put: Talk{Record: "r", Items: first.Items}}}, 0, "c d e"},
		{"another record with the same items", []change{{put: talk("r2", 10, "c", "d", "e")}}, 0, "c d e"},
		{"dropped and made again", []change{{drop: true}, {put: talk("r", 10, "c", "d", "e")}}, 0, "c d e"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := New()
			commit(t, s, map[Key]Value{k: first})
			r := s.Reader(showing("/w", "a"))
			var end received
			end.apply(t, next(t, r))
			for _, change := range c.changes {
				if change.drop {
					commit(t, s, nil, k)
				} else {
					commit(t, s, map[Key]Value{k: change.put})
				}
			}
			line := next(t, r)
			tail := line.Talks[k]
			if tail.Keep != c.keep || texts(tail.Items) != c.items || line.Whole || len(line.Drop) != 0 {
				t.Errorf("kept %d and sent %q, want %d and %q; whole %v, dropped %q", tail.Keep, texts(tail.Items), c.keep, c.items, line.Whole, line.Drop)
			}
			if tail.Head.Items != nil || tail.Items == nil {
				t.Errorf("the head has %d items, and the tail's list is %v", len(tail.Head.Items), tail.Items)
			}
			end.apply(t, line)
			end.matches(t, s, k)
			if held, _ := s.Get(k); len(held.(Talk).Items) != tail.Keep+len(tail.Items) {
				t.Error("sending the conversation changed the one held")
			}
			quiet(t, r, "the tail was given")
		})
	}
}

// A window may ask for an earlier start, or name a start in a record that's
// been replaced. Neither sends a conversation again that the window has
// already. The earlier part comes once it's committed, and a window opened
// with a start in another record gets the conversation from the first item.
func TestStartsAskedFor(t *testing.T) {
	s := New()
	k := TalkKey("a")
	asking := func(record string, start int64) Interest {
		return Interest{Windows: []Window{{Workspace: "/w", Open: "a", Start: &start, Record: record}}}
	}
	commit(t, s, map[Key]Value{k: talk("new", 10, "c", "d")})

	r := s.Reader(asking("old", 10))
	line := next(t, r)
	if tail := line.Talks[k]; tail.Keep != 0 || texts(tail.Items) != "c d" || tail.Head.Record != "new" {
		t.Errorf("a window with a start in another record got %+v", tail)
	}
	r.SetInterest(asking("old", 0))
	quiet(t, r, "the window named another record's start again")

	r.SetInterest(asking("new", 0))
	quiet(t, r, "an earlier start isn't read yet")
	commit(t, s, map[Key]Value{k: talk("new", 0, "a", "b", "c", "d")})
	if tail := next(t, r).Talks[k]; tail.Keep != 0 || texts(tail.Items) != "a b c d" {
		t.Errorf("the earlier start brought %+v", tail)
	}
	commit(t, s, map[Key]Value{k: talk("new", 0, "a", "b", "c", "d", "e")})
	if tail := next(t, r).Talks[k]; tail.Keep != 4 || texts(tail.Items) != "e" {
		t.Errorf("the next item brought %+v", tail)
	}
}

// filled is a store with two workspaces, a tree in each.
func filled(t *testing.T) *Store {
	t.Helper()
	s := New()
	put := map[Key]Value{ListKey: List{Sessions: []string{"a", "b"}}}
	for id, root := range map[string]string{"a": "/w", "b": "/v"} {
		put[SessionKey(id)] = session(id, root, id)
		put[TalkKey(id)] = talk("r", 0, "p", "q")
		put[NeedsKey(id)] = Needs{Status: pagedata.NeedsOK}
		put[RaiserKey(id, "raiser")] = Raiser{}
		put[StepsKey(id)] = Steps{Status: pagedata.StepsNone}
		put[LineageKey(root)] = Lineage{Status: LineageRead}
	}
	commit(t, s, put)
	return s
}

// What a window shows decides what it's sent.
func TestCoverage(t *testing.T) {
	inWorkspace := func(id, root string) []Key {
		return []Key{LineageKey(root), ListKey, NeedsKey(id), RaiserKey(id, "raiser"), SessionKey(id)}
	}
	cases := []struct {
		name string
		in   Interest
		want []Key
	}{
		{"no window", Interest{}, nil},
		{"a window on no workspace", showing("", ""), []Key{ListKey}},
		{"a workspace", showing("/w", ""), inWorkspace("a", "/w")},
		{"a session open", showing("/w", "a"), append(inWorkspace("a", "/w"), StepsKey("a"), TalkKey("a"))},
		{"another workspace's session open", showing("/w", "b"), append(inWorkspace("a", "/w"), SessionKey("b"), StepsKey("b"), TalkKey("b"))},
		{"a silent window", Interest{Windows: []Window{{Workspace: "/v", Silent: 20}}}, inWorkspace("b", "/v")},
		{"two windows", Interest{Windows: []Window{{Workspace: "/w"}, {Workspace: "/v"}}}, append(inWorkspace("a", "/w"), LineageKey("/v"), NeedsKey("b"), RaiserKey("b", "raiser"), SessionKey("b"))},
	}
	for _, c := range cases {
		s := filled(t)
		line := next(t, s.Reader(c.in))
		got := append(puts(line), talks(line)...)
		slices.Sort(got)
		slices.Sort(c.want)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: sent %q, want %q", c.name, got, c.want)
		}
	}

	line := next(t, filled(t).Reader(showing("/w", "a")))
	sent := map[string]bool{}
	for _, k := range append(puts(line), talks(line)...) {
		kind, _ := k.split()
		sent[kind] = true
	}
	for _, v := range entryTypes {
		if !sent[kindOf(v)] {
			t.Errorf("a %T is never sent", v)
		}
	}
}

// Needs and raisers of a tree whose top session the store doesn't hold go to
// no window, one that shows no workspace included.
func TestNeedsWithoutTheirSession(t *testing.T) {
	s := New()
	commit(t, s, map[Key]Value{NeedsKey("a"): Needs{}, RaiserKey("a", "raiser"): Raiser{}})
	for _, workspace := range []string{"", "/w"} {
		if line := next(t, s.Reader(showing(workspace, ""))); len(line.Put) != 0 {
			t.Errorf("a window on workspace %q was sent %q", workspace, puts(line))
		}
	}
}

// An interest that covers more brings a whole line with the entries it newly
// covers, one that covers less a line that drops the rest, and one that
// covers the same nothing.
func TestInterestChanges(t *testing.T) {
	s := filled(t)
	r := s.Reader(showing("/w", ""))
	var end received
	end.apply(t, next(t, r))
	base := []Key{ListKey, SessionKey("a"), NeedsKey("a"), RaiserKey("a", "raiser"), LineageKey("/w")}
	end.matches(t, s, base...)

	r.SetInterest(showing("/w", "a"))
	line := next(t, r)
	if tail := line.Talks[TalkKey("a")]; !line.Whole || line.Put[StepsKey("a")] == nil || tail.Keep != 0 || len(tail.Items) != 2 {
		t.Errorf("opening a session brought %+v", line)
	}
	end.apply(t, line)
	end.matches(t, s, append(base, StepsKey("a"), TalkKey("a"))...)

	start := int64(0)
	r.SetInterest(Interest{Windows: []Window{{Workspace: "/w", Open: "a", Start: &start, Record: "r"}, {Workspace: "/w", Silent: 5}}})
	quiet(t, r, "the windows show the same")

	r.SetInterest(showing("/w", ""))
	line = next(t, r)
	if line.Whole || !slices.Equal(line.Drop, []Key{StepsKey("a"), TalkKey("a")}) || len(line.Put) != 0 {
		t.Errorf("closing the session brought %+v", line)
	}
	end.apply(t, line)
	end.matches(t, s, base...)

	// Opened again, and then left and opened once more before the reader
	// looked, it's all there.
	r.SetInterest(showing("/w", "a"))
	end.apply(t, next(t, r))
	r.SetInterest(showing("/w", ""))
	r.SetInterest(showing("/w", "a"))
	end.apply(t, next(t, r))
	end.matches(t, s, append(base, StepsKey("a"), TalkKey("a"))...)
}

// The reader is told which folder each window's workspace was settled to: on
// every whole line, and on another once it changed, with the entries that come or
// go for it.
func TestFoldersOfTheWindows(t *testing.T) {
	named := func(pairs ...string) Interest {
		var in Interest
		for i := 0; i < len(pairs); i += 2 {
			in.Windows = append(in.Windows, Window{Named: pairs[i], Workspace: pairs[i+1]})
		}
		return in
	}
	s := filled(t)
	r := s.Reader(named("/link", "/link", "/w", "/w", "", ""))
	want := func(line Line, whole bool, folders map[string]string) {
		t.Helper()
		if line.Whole != whole || !maps.Equal(line.Folders, folders) {
			t.Errorf("the line is %+v, want whole %t with the folders %v", line, whole, folders)
		}
	}
	want(next(t, r), true, map[string]string{"/link": "/link", "/w": "/w"})

	// Settled to a folder that another window shows already: no entry is new.
	settled := map[string]string{"/link": "/w", "/w": "/w"}
	r.SetInterest(named("/link", "/w", "/w", "/w"))
	line := next(t, r)
	want(line, false, settled)
	if len(line.Put)+len(line.Talks)+len(line.Drop) != 0 {
		t.Errorf("with the folder came %+v", line)
	}
	r.SetInterest(named("/link", "/w", "/w", "/w"))
	quiet(t, r, "the folders are the same")
	commit(t, s, map[Key]Value{SessionKey("a"): session("a", "/w", "renamed")})
	want(next(t, r), false, nil)

	// The link leads elsewhere, to entries not sent before.
	r.SetInterest(named("/link", "/v", "/w", "/w"))
	line = next(t, r)
	want(line, true, map[string]string{"/link": "/v", "/w": "/w"})
	if line.Put[SessionKey("b")] == nil {
		t.Errorf("the new folder brought %+v", line)
	}

	r.SetInterest(named("/w", "/w"))
	line = next(t, r)
	want(line, false, map[string]string{"/w": "/w"})
	if !slices.Contains(line.Drop, SessionKey("b")) {
		t.Errorf("the window that went brought %+v", line)
	}
	r.SetInterest(named("", ""))
	want(next(t, r), false, nil)

	// A whole line after one with folders has none when no window names one.
	r.SetInterest(named("/w", "/w"))
	want(next(t, r), true, map[string]string{"/w": "/w"})
	r.SetInterest(Interest{Windows: []Window{{Open: "b"}}})
	want(next(t, r), true, nil)
}

// A session opened before its conversation is read shows nothing new yet. The
// conversation comes as a commit like any other, from its first item.
func TestOpenedBeforeItsConversation(t *testing.T) {
	s := New()
	commit(t, s, map[Key]Value{SessionKey("a"): session("a", "/w", "a")})
	r := s.Reader(showing("/w", ""))
	next(t, r)
	r.SetInterest(showing("/w", "a"))
	quiet(t, r, "the conversation isn't read yet")
	commit(t, s, map[Key]Value{TalkKey("a"): talk("r", 0, "p", "q")})
	line := next(t, r)
	if tail := line.Talks[TalkKey("a")]; line.Whole || len(line.Put) != 0 || tail.Keep != 0 || texts(tail.Items) != "p q" {
		t.Errorf("the conversation came as %+v", line)
	}
}

// A new interest reaches a reader that's already waiting.
func TestInterestWakesAReader(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := filled(t)
		r := s.Reader(Interest{})
		next(t, r)
		got := make(chan Line, 1)
		go func() {
			line, err := r.Next(t.Context())
			if err != nil {
				t.Error(err)
			}
			got <- line
		}()
		synctest.Wait()
		r.SetInterest(showing("/v", ""))
		synctest.Wait()
		select {
		case line := <-got:
			if !line.Whole || line.Put[SessionKey("b")] == nil {
				t.Errorf("the new interest brought %+v", line)
			}
		default:
			t.Error("the reader still waits")
			// Lets it go, so the test ends.
			s.Commit(map[Key]Value{ListKey: List{}}, nil)
			<-got
		}
	})
}

// A session that moves to a workspace nobody shows goes from the windows with
// its tree's needs, and comes back with them.
func TestSessionChangesWorkspace(t *testing.T) {
	s := filled(t)
	r := s.Reader(showing("/w", ""))
	next(t, r)
	of := []Key{NeedsKey("a"), RaiserKey("a", "raiser"), SessionKey("a")}
	commit(t, s, map[Key]Value{SessionKey("a"): session("a", "/x", "a")})
	if line := next(t, r); !slices.Equal(line.Drop, of) || len(line.Put) != 0 {
		t.Errorf("the session left with %+v", line)
	}
	commit(t, s, map[Key]Value{SessionKey("a"): session("a", "/w", "a")})
	if line := next(t, r); !slices.Equal(puts(line), of) || len(line.Drop) != 0 {
		t.Errorf("the session came back with %+v", line)
	}
}
