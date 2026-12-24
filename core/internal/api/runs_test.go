package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// hanging is a fake niwa whose dispatches and retasks close entered and then
// wait until release is closed, answering answer, or until their context
// ends, answering unreadable as niwarun does for a killed run.
type hanging struct {
	entered chan struct{}
	release chan struct{}
	answer  niwarun.Answer
}

func newHanging(answer niwarun.Answer) *hanging {
	return &hanging{entered: make(chan struct{}), release: make(chan struct{}), answer: answer}
}

func (h *hanging) wait(ctx context.Context) niwarun.Answer {
	close(h.entered)
	select {
	case <-h.release:
		return h.answer
	case <-ctx.Done():
		return niwarun.Answer{Outcome: niwarun.Unreadable}
	}
}

func (h *hanging) Workspaces(context.Context) ([]niwarun.Workspace, error) {
	return []niwarun.Workspace{{Name: "w", Root: "/w"}}, nil
}

func (h *hanging) Dispatch(ctx context.Context, _ string, _ niwarun.DispatchRequest) niwarun.StartAnswer {
	return niwarun.StartAnswer{Answer: h.wait(ctx)}
}

func (h *hanging) Retask(ctx context.Context, _ string, _ niwarun.Target, _ niwarun.Prompt) niwarun.Answer {
	return h.wait(ctx)
}

func (h *hanging) RetaskInterrupt(ctx context.Context, _ string, _ niwarun.Target, _ niwarun.Prompt) niwarun.Answer {
	return h.wait(ctx)
}

const startBody = `{"workspace":"/w","run_as":"plain","text":"fix it"}`

// stopRuns runs StopRuns(grace) and reports how long it took.
func stopRuns(srv *Server, grace time.Duration) time.Duration {
	began := time.Now()
	srv.StopRuns(grace)
	return time.Since(began)
}

// A start whose dispatch ends within the grace period isn't cut short, and
// StopRuns returns once it has.
func TestStopRunsLetsARunFinishWithinTheGrace(t *testing.T) {
	h := newHanging(niwarun.Answer{Outcome: niwarun.Started, ID: "d9"})
	srv := testServer(nil, &source{}, &conversations{}, h)
	srv.SetStarting(Starting{Niwa: h, Version: niwarun.VersionReady})
	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- postStart(t, srv, startBody) }()
	<-h.entered

	time.AfterFunc(100*time.Millisecond, func() { close(h.release) })
	if took := stopRuns(srv, 10*time.Second); took > 5*time.Second {
		t.Fatalf("StopRuns took %v for a run that ended after 100ms", took)
	}
	if res := decodeStart(t, <-answered); res.Result != "started" || res.ID != "d9" {
		t.Fatalf("the start got %+v, want started", res)
	}
}

// A start still running when the grace period ends is cancelled; it reads as
// unreadable, and starts asked for after StopRuns are refused without niwa.
func TestStopRunsCancelsARunLeftAfterTheGrace(t *testing.T) {
	h := newHanging(niwarun.Answer{Outcome: niwarun.Started, ID: "d9"})
	srv := testServer(nil, &source{}, &conversations{}, h)
	srv.SetStarting(Starting{Niwa: h, Version: niwarun.VersionReady})
	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- postStart(t, srv, startBody) }()
	<-h.entered

	grace := 200 * time.Millisecond
	took := stopRuns(srv, grace)
	if took < grace || took > grace+5*time.Second {
		t.Fatalf("StopRuns took %v with a grace of %v", took, grace)
	}
	if res := decodeStart(t, <-answered); res.Result != "unreadable" {
		t.Fatalf("the start cut short got %+v, want unreadable", res)
	}
	if res := decodeStart(t, postStart(t, srv, startBody)); res.Result != "refused" || res.Reason != "stopping" || res.Sentence != StoppingSentence {
		t.Fatalf("a start after StopRuns got %+v", res)
	}
}

func TestStopRunsWithNothingInFlightReturnsAtOnce(t *testing.T) {
	srv := testServer(nil, &source{}, &conversations{}, nil)
	if took := stopRuns(srv, 10*time.Second); took > time.Second {
		t.Fatalf("StopRuns took %v with no run in flight", took)
	}
}

// heldStoreServer makes a server for hanging h with a held store, for task d1
// of workspace /ws.
func heldStoreServer(t *testing.T, h *hanging) (*Server, *held.Store) {
	t.Helper()
	d, err := appdata.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := d.MakeDir(held.Dir); err != nil {
		t.Fatal(err)
	}
	st, err := held.Load(d, func() ([]string, error) { return []string{"/ws"}, nil })
	if err != nil {
		t.Fatal(err)
	}
	srv := testServer(nil, &source{}, &conversations{}, h)
	srv.SetHeld(st)
	return srv, st
}

// A send whose retask is cut short isn't lost: its text is handed back as a
// returned message, and a send asked for once bunki-core is stopping is held
// for the next start without niwa being asked.
func TestStopRunsHandsBackASendCutShort(t *testing.T) {
	own := map[string]string{"Origin": "http://" + addr}
	for _, mode := range []string{"now", "interrupt"} {
		t.Run(mode, func(t *testing.T) {
			h := newHanging(niwarun.Answer{Outcome: niwarun.Delivered})
			srv, st := heldStoreServer(t, h)
			hd := srv.Handler()
			answered := make(chan *httptest.ResponseRecorder, 1)
			go func() {
				answered <- send(t, hd, "POST", "/api/tasks/d1/messages", `{"text":"heron","mode":"`+mode+`"}`, own)
			}()
			<-h.entered

			stopRuns(srv, 100*time.Millisecond)
			var res ActResult
			if rec := <-answered; rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &res) != nil || res.Result != "unreadable" {
				t.Fatalf("the send cut short got %d %s", rec.Code, rec.Body.String())
			}
			m, ok := st.All()["d1"]
			if !ok || m.State != pagedata.HeldReturned || m.Reason != held.ReasonUnreadable || m.Text != "heron" {
				t.Fatalf("held after the cut = %+v %v, want heron returned as unreadable", m, ok)
			}

			// Once stopping, a send isn't asked of niwa but held.
			rec := send(t, hd, "POST", "/api/tasks/d1/messages", `{"text":"plover","mode":"`+mode+`"}`, own)
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &res) != nil || res.Result != "held" {
				t.Fatalf("a send while stopping got %d %s", rec.Code, rec.Body.String())
			}
			if m := st.All()["d1"]; m.Text != "heron\n\nplover" {
				t.Fatalf("held after the second send = %+v", m)
			}
		})
	}
}

// Without a held store, a send cut short reads as unreadable and nothing is
// kept.
func TestStopRunsWithoutAHeldStore(t *testing.T) {
	own := map[string]string{"Origin": "http://" + addr}
	h := newHanging(niwarun.Answer{Outcome: niwarun.Delivered})
	hd := testServer(nil, &source{}, &conversations{}, h)
	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		answered <- send(t, hd.Handler(), "POST", "/api/tasks/d1/messages", `{"text":"heron","mode":"now"}`, own)
	}()
	<-h.entered
	stopRuns(hd, 50*time.Millisecond)
	var res ActResult
	if rec := <-answered; json.Unmarshal(rec.Body.Bytes(), &res) != nil || res.Result != "unreadable" {
		t.Fatalf("the send cut short got %s", rec.Body.String())
	}
	rec := send(t, hd.Handler(), "POST", "/api/tasks/d1/messages", `{"text":"plover","mode":"now"}`, own)
	if json.Unmarshal(rec.Body.Bytes(), &res) != nil || res.Result != "unreadable" {
		t.Fatalf("a send while stopping got %s", rec.Body.String())
	}
}
