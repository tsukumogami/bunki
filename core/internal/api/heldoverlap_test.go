package api

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// These tests overlap two requests that read the session. The older one is
// held up in niwa's listing or in the read of the session's mark, a message is
// handed back, held or taken out, a newer request finishes, and only then does
// the older one go on.

// holdFirst holds up the first call that passes it.
type holdFirst struct {
	passed           atomic.Bool
	entered, release chan struct{}
}

func newHoldFirst() *holdFirst {
	return &holdFirst{entered: make(chan struct{}), release: make(chan struct{})}
}

func (h *holdFirst) pass() {
	if !h.passed.Swap(true) {
		close(h.entered)
		<-h.release
	}
}

// slowSource is source with its first listing held up.
type slowSource struct {
	source
	first *holdFirst
}

func (s *slowSource) Sessions(ctx context.Context, roots tasks.Roots) tasks.SourceResult {
	if s.first != nil {
		s.first.pass()
	}
	return s.source.Sessions(ctx, roots)
}

// slowMarker marks every session Working, its first read held up.
type slowMarker struct{ first *holdFirst }

func (m slowMarker) Read(ts []tasks.Task) []marks.Mark {
	if m.first != nil {
		m.first.pass()
	}
	return markedAs(pagedata.MarkWorking).Read(ts)
}

func (m slowMarker) ReadWithTags(ts []tasks.Task) []marks.Mark { return m.Read(ts) }

// words says which of the test's words body holds, in the order it has them.
func words(t *testing.T, body string) []string {
	t.Helper()
	at := map[int]string{}
	var places []int
	for _, w := range []string{"heron", "egret", "plover", "osprey"} {
		if n := strings.Count(body, w); n > 1 {
			t.Errorf("%q is there %d times: %s", w, n, body)
		}
		if i := strings.Index(body, w); i >= 0 {
			at[i] = w
			places = append(places, i)
		}
	}
	slices.Sort(places)
	var out []string
	for _, i := range places {
		out = append(out, at[i])
	}
	return out
}

func TestOverlappingRequestsLeaveHeldMessagesRight(t *testing.T) {
	const route = "/api/tasks/d1/"
	hold := func(text string) func(*testing.T, *Server) {
		return func(t *testing.T, srv *Server) {
			if rec := send(t, srv.Handler(), "POST", route+"messages", `{"text":"`+text+`","mode":"hold"}`, acting); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"held"`) {
				t.Errorf("holding %q answered %d %s", text, rec.Code, rec.Body.String())
			}
		}
	}
	// listed asks for the task list, which has to hold the words want.
	listed := func(want ...string) func(*testing.T, *Server) {
		return func(t *testing.T, srv *Server) {
			rec := send(t, srv.Handler(), "GET", "/api/tasks", "", nil)
			if got := words(t, rec.Body.String()); rec.Code != 200 || !slices.Equal(got, want) {
				t.Errorf("a task list answered %d with %q, want %q", rec.Code, got, want)
			}
		}
	}
	takeOut := func(t *testing.T, srv *Server) {
		if rec := send(t, srv.Handler(), "DELETE", route+"held", "", acting); rec.Code != 200 {
			t.Errorf("taking out answered %d %s", rec.Code, rec.Body.String())
		}
	}
	handBack := func(text string) func(*testing.T, *Server) {
		return func(t *testing.T, srv *Server) {
			srv.handBack(heldTask(tasks.Task{
				Entry:   pagedata.TaskEntry{ID: "d1", Name: "fix the report"},
				Session: tasks.Session{SessionID: "s1", WorkspaceRoot: "/ws"},
			}), text)
		}
	}

	cases := []struct {
		name string
		// before is done first, older is the request held up, and change is
		// done while it is.
		before []func(*testing.T, *Server)
		older  func(*testing.T, *Server)
		change []func(*testing.T, *Server)
		// kept are the words left, whatever slot they're in.
		kept []string
	}{
		{"a list, and the message is taken out",
			[]func(*testing.T, *Server){hold("heron")}, listed(),
			[]func(*testing.T, *Server){takeOut, listed()}, nil},
		{"a list, and a message is handed back",
			[]func(*testing.T, *Server){hold("heron")}, listed("heron", "egret"),
			[]func(*testing.T, *Server){handBack("egret"), listed("heron", "egret")}, []string{"heron", "egret"}},
		{"a list, and one is handed back and another held",
			[]func(*testing.T, *Server){hold("heron")}, listed("heron", "egret", "plover"),
			[]func(*testing.T, *Server){handBack("egret"), hold("plover"), listed("heron", "egret", "plover")}, []string{"heron", "egret", "plover"}},
		{"a hold, and the message is taken out",
			[]func(*testing.T, *Server){hold("heron")}, hold("osprey"),
			[]func(*testing.T, *Server){takeOut, listed()}, []string{"osprey"}},
		{"a hold, and a message is handed back",
			[]func(*testing.T, *Server){hold("heron")}, hold("osprey"),
			[]func(*testing.T, *Server){handBack("egret"), listed("heron", "egret")}, []string{"heron", "egret", "osprey"}},
		{"a hold, and one is handed back and another held",
			nil, hold("osprey"),
			[]func(*testing.T, *Server){handBack("egret"), hold("plover"), listed("egret", "plover")}, []string{"egret", "plover", "osprey"}},
	}
	for _, place := range []string{"listing", "mark"} {
		for _, c := range cases {
			t.Run(place+"/"+c.name, func(t *testing.T) {
				d, err := appdata.Open(filepath.Join(t.TempDir(), "data"))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { d.Close() })
				roots := func() ([]string, error) { return []string{"/ws"}, nil }
				st, err := held.Load(d, roots)
				if err != nil {
					t.Fatal(err)
				}
				// Two servers share the store, so what's done before isn't
				// what is held up.
				quick := testServer(nil, &source{}, &conversations{}, &messenger{answer: niwarun.Answer{Outcome: niwarun.Delivered}})
				quick.SetHeld(st)
				for _, f := range c.before {
					f(t, quick)
				}

				first := newHoldFirst()
				src := &slowSource{}
				marker := slowMarker{}
				if place == "listing" {
					src.first = first
				} else {
					marker.first = first
				}
				m := &messenger{}
				srv := testServer(nil, src, &conversations{}, m)
				srv.SetHeld(st)
				srv.SetMarks(marker)

				done := make(chan struct{})
				go func() {
					defer close(done)
					c.older(t, srv)
				}()
				<-first.entered
				// A message niwa took lets the next request start a listing
				// of its own instead of joining the one held up.
				srv.NoteSent()
				for _, f := range c.change {
					f(t, srv)
				}
				close(first.release)
				<-done

				answered := func(srv *Server) *httptest.ResponseRecorder {
					return send(t, srv.Handler(), "GET", "/api/tasks", "", nil)
				}
				if got := words(t, answered(srv).Body.String()); !slices.Equal(got, c.kept) {
					t.Errorf("the task list holds %q, want %q", got, c.kept)
				}
				var disk string
				if names, err := d.List(held.Dir); err != nil {
					t.Fatal(err)
				} else if len(names) != 0 {
					b, err := d.ReadFile(filepath.Join(held.Dir, "d1.json"), 1<<20)
					if err != nil {
						t.Fatal(err)
					}
					disk = string(b)
				}
				got, want := words(t, disk), slices.Clone(c.kept)
				slices.Sort(got)
				slices.Sort(want)
				if !slices.Equal(got, want) {
					t.Errorf("the file holds %q, want %q", got, want)
				}
				if len(m.calls) != 0 {
					t.Errorf("niwa was asked to send %q", m.calls)
				}
				again, err := held.Load(d, roots)
				if err != nil {
					t.Fatal(err)
				}
				after := testServer(nil, &source{}, &conversations{}, nil)
				after.SetHeld(again)
				if got := words(t, answered(after).Body.String()); !slices.Equal(got, c.kept) {
					t.Errorf("after a restart the task list holds %q, want %q", got, c.kept)
				}
			})
		}
	}
}
