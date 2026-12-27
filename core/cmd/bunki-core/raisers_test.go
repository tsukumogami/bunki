package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// The raisers the raiser fixtures' needs answers name: one that is a
// listed session's anchor and two no task lists.
const (
	raiserUnlisted = "anchor-raiser-unlisted"
	raiserOther    = "anchor-raiser-other-tree"
	raiserFailed   = "anchor-raiser-failed-read"
)

// raisersEnv is the wait fixtures with the fake koto's needs read answering
// per tree: the tree topped by waitStopped[0] names its own anchor, the
// listed session waitStopped[1]'s anchor and raiserUnlisted;
// waitStopped[2]'s names raiserOther; and waitStopped[3]'s read fails
// (exit 3) though it prints raiserFailed.
func newRaisersEnv(t *testing.T) waitsEnv {
	t.Helper()
	e := newWaitsEnv(t)
	set := func(name string, r fixture.NeedsReply) {
		if err := fixture.SetNeedsAt(e.l.KotoDir, "anchor-"+e.sid[name], r); err != nil {
			t.Fatal(err)
		}
	}
	a := "anchor-" + e.sid[waitStopped[0]]
	set(waitStopped[0], fixture.NeedsReply{Stdout: fixture.NeedsRaisedBy(a, a, "anchor-"+e.sid[waitStopped[1]], raiserUnlisted)})
	set(waitStopped[2], fixture.NeedsReply{Stdout: fixture.NeedsRaisedBy("anchor-"+e.sid[waitStopped[2]], raiserOther)})
	set(waitStopped[3], fixture.NeedsReply{Stdout: fixture.NeedsRaisedBy("anchor-"+e.sid[waitStopped[3]], raiserFailed), Exit: 3})
	return e
}

// needsOf reads a top's needs and returns its status.
func (e waitsEnv) needsOf(t *testing.T, name string) string {
	t.Helper()
	status, body := do(t, "GET", e.s.base+"api/tasks/"+e.ids[name]+"/needs", "", map[string]string{guard.CredentialHeader: e.cred})
	var doc pagedata.Needs
	if err := json.Unmarshal(body, &doc); status != 200 || err != nil {
		t.Fatalf("needs of %s = %d %s", name, status, body)
	}
	return doc.Status
}

// raiser reads a raiser's wait under a top with the given headers and
// returns the status, the body and the koto calls the request made.
func (e waitsEnv) raiser(t *testing.T, topID, raiser string, headers map[string]string) (int, string, []fixture.Call) {
	t.Helper()
	before := len(e.kotoCalls(t))
	status, body := do(t, "GET", e.s.base+"api/tasks/"+topID+"/raisers/"+raiser+"/wait", "", headers)
	return status, string(body), e.kotoCalls(t)[before:]
}

// TestRaiserRoute reads a need's raiser through the route against the fake
// koto: once its tree's needs read named it, the route answers the mapped
// wait document from one `wait show <name> --format v1` run from /, logged
// with the stored name; a top niwa doesn't list, a name never named, one
// named under another tree and one only a failed needs read printed are 404
// without koto, and a request without the credential is 403.
func TestRaiserRoute(t *testing.T) {
	e := newRaisersEnv(t)
	top := waitStopped[0]
	authed := map[string]string{guard.CredentialHeader: e.cred}

	t.Run("a raiser before its tree's needs read is 404", func(t *testing.T) {
		status, _, calls := e.raiser(t, e.ids[top], raiserUnlisted, authed)
		if status != http.StatusNotFound || len(calls) != 0 {
			t.Fatalf("raiser = %d with koto calls %+v, want 404 and no koto", status, calls)
		}
	})

	for _, name := range []string{top, waitStopped[2]} {
		if got := e.needsOf(t, name); got != pagedata.NeedsOK {
			t.Fatalf("needs of %s = %s, want ok", name, got)
		}
	}
	if got := e.needsOf(t, waitStopped[3]); got != pagedata.NeedsUnreadable {
		t.Fatalf("needs of %s = %s, want unreadable", waitStopped[3], got)
	}

	t.Run("an unlisted raiser named by the tree's needs is read by name", func(t *testing.T) {
		status, body, calls := e.raiser(t, e.ids[top], raiserUnlisted, authed)
		if status != 200 || !strings.HasPrefix(body, `{"status":"ok"`) {
			t.Fatalf("raiser = %d %s, want ok", status, body)
		}
		checkWaitSchema(t, []byte(body))
		if len(calls) != 1 || !slices.Equal(calls[0].Args, fixture.RaiserWaitArgs(raiserUnlisted)) || calls[0].Dir != "/" {
			t.Fatalf("koto calls = %+v, want one %q from /", calls, fixture.RaiserWaitArgs(raiserUnlisted))
		}
		var local bool
		for _, kv := range calls[0].Env {
			if strings.HasPrefix(kv, "KOTO_SESSION_") {
				if kv != "KOTO_SESSION_BACKEND=local" {
					t.Fatalf("koto got %s", kv)
				}
				local = true
			}
		}
		if !local {
			t.Fatal("koto didn't get KOTO_SESSION_BACKEND=local")
		}
	})

	t.Run("a listed raiser is answered from its own wait-at folder", func(t *testing.T) {
		listed := "anchor-" + e.sid[waitStopped[1]]
		own := strings.Replace(fixture.WaitChecks, `"session":"anchor-`+fixture.SessionID+`"`, `"session":"`+listed+`"`, 1)
		own = strings.Replace(own, `"needs":[]`, `"needs":[{"identity":"`+"anchor-"+e.sid[top]+`/202612140002","need_kind":"ask","blocking":true},`+
			`{"identity":"`+"anchor-"+e.sid[top]+`/202612140003","need_kind":"ask","blocking":false}]`, 1)
		if err := fixture.SetRaiserWaitAt(e.l.KotoDir, listed, fixture.NeedsReply{Stdout: own}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(filepath.Join(e.l.KotoDir, "wait-at")) })
		status, body, calls := e.raiser(t, e.ids[top], listed, authed)
		var doc pagedata.WaitDoc
		if err := json.Unmarshal([]byte(body), &doc); status != 200 || err != nil || doc.Session == nil || *doc.Session != listed ||
			len(doc.Needs) != 2 || !doc.Needs[0].Blocking || doc.Needs[1].Blocking {
			t.Fatalf("raiser = %d %s, want its own answer, blocking on the first need and not on the second", status, body)
		}
		checkWaitSchema(t, []byte(body))
		if len(calls) != 1 || !slices.Equal(calls[0].Args, fixture.RaiserWaitArgs(listed)) {
			t.Fatalf("koto calls = %+v, want one by-name read of %s", calls, listed)
		}
		// The harness read of another stopped session still gets the shared
		// wait. files.
		doc2, body2, _ := e.wait(t, waitStopped[4])
		if doc2["status"] != pagedata.WaitOK || !strings.Contains(body2, `"session":"anchor-`+fixture.SessionID+`"`) {
			t.Fatalf("wait of %s = %s, want the shared answer", waitStopped[4], body2)
		}
	})

	t.Run("koto's answer is mapped as the harness read's is", func(t *testing.T) {
		e.koto(t, "", 2, 0)
		status, body, calls := e.raiser(t, e.ids[top], raiserUnlisted, authed)
		if status != 200 || strings.TrimSpace(body) != `{"status":"update_koto"}` || len(calls) != 1 {
			t.Fatalf("raiser = %d %s after %d koto runs, want update_koto after one", status, body, len(calls))
		}
	})

	for _, c := range []struct {
		why, topID, raiser string
		headers            map[string]string
		want               int
	}{
		{"a name never named", e.ids[top], "anchor-raiser-never", authed, http.StatusNotFound},
		{"a name named under another tree", e.ids[top], raiserOther, authed, http.StatusNotFound},
		{"a name only a failed needs read printed", e.ids[waitStopped[3]], raiserFailed, authed, http.StatusNotFound},
		{"a top niwa doesn't list", "not-a-listed-task", raiserUnlisted, authed, http.StatusNotFound},
		{"a request without the credential", e.ids[top], raiserUnlisted, nil, http.StatusForbidden},
	} {
		t.Run(c.why, func(t *testing.T) {
			status, body, calls := e.raiser(t, c.topID, c.raiser, c.headers)
			if status != c.want || len(calls) != 0 {
				t.Fatalf("raiser = %d %s with koto calls %+v, want %d and no koto", status, body, calls, c.want)
			}
		})
	}

	t.Run("the other tree's own raiser is read under its own top", func(t *testing.T) {
		status, body, calls := e.raiser(t, e.ids[waitStopped[2]], raiserOther, authed)
		if status != 200 || len(calls) != 1 || !slices.Equal(calls[0].Args, fixture.RaiserWaitArgs(raiserOther)) {
			t.Fatalf("raiser = %d %s with koto calls %+v, want ok from one read", status, body, calls)
		}
	})
}

// fetchRaiser reads a raiser's wait without failing the test, so it can run
// beside other reads; the answer arrives on the channel.
func (e waitsEnv) fetchRaiser(topID, raiser string) chan waitFetched {
	out := make(chan waitFetched, 1)
	go func() {
		began := time.Now()
		req, err := http.NewRequestWithContext(context.Background(), "GET", e.s.base+"api/tasks/"+topID+"/raisers/"+raiser+"/wait", nil)
		if err != nil {
			out <- waitFetched{err: err}
			return
		}
		req.Header.Set(guard.CredentialHeader, e.cred)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			out <- waitFetched{err: err, took: time.Since(began)}
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		out <- waitFetched{status: resp.StatusCode, body: string(body), err: err, took: time.Since(began)}
	}()
	return out
}

// TestRaiserRouteSharesReads checks that requests for one top and name made
// while its koto read runs share it, and that by-name reads take the four
// wait slots harness reads take: with four in flight, a fifth raiser and a
// harness wait read both get 503 at once.
func TestRaiserRouteSharesReads(t *testing.T) {
	e := newWaitsEnv(t)
	top := waitStopped[0]
	anchor := "anchor-" + e.sid[top]
	raisers := []string{"raiser-1", "raiser-2", "raiser-3", "raiser-4", "raiser-5"}
	if err := fixture.SetNeedsAt(e.l.KotoDir, anchor, fixture.NeedsReply{Stdout: fixture.NeedsRaisedBy(anchor, raisers...)}); err != nil {
		t.Fatal(err)
	}
	// Re-read the needs before each part, so the names stay within their 10
	// seconds however long the parts take.
	named := func(t *testing.T) {
		t.Helper()
		if got := e.needsOf(t, top); got != pagedata.NeedsOK {
			t.Fatalf("needs = %s, want ok", got)
		}
	}

	t.Run("three requests for one top and name share one koto run", func(t *testing.T) {
		named(t)
		e.koto(t, fixture.WaitChecks+"\n", 0, 1)
		before := len(e.kotoCalls(t))
		a := e.fetchRaiser(e.ids[top], raisers[0])
		e.waitKotoCalls(t, before+1)
		b := e.fetchRaiser(e.ids[top], raisers[0])
		c := e.fetchRaiser(e.ids[top], raisers[0])
		for _, ch := range []chan waitFetched{a, b, c} {
			waitOK(t, <-ch, raisers[0])
		}
		calls := e.kotoCalls(t)[before:]
		if len(calls) != 1 || !slices.Equal(calls[0].Args, fixture.RaiserWaitArgs(raisers[0])) || calls[0].Dir != "/" {
			t.Fatalf("koto calls = %+v, want one by-name read from /", calls)
		}
	})

	t.Run("a fifth read gets 503 at once while four raisers hold the slots", func(t *testing.T) {
		named(t)
		e.koto(t, fixture.WaitChecks+"\n", 0, 2)
		before := len(e.kotoCalls(t))
		var held []chan waitFetched
		for _, r := range raisers[:4] {
			held = append(held, e.fetchRaiser(e.ids[top], r))
		}
		e.waitKotoCalls(t, before+4)
		f := <-e.fetchRaiser(e.ids[top], raisers[4])
		if f.err != nil || f.status != http.StatusServiceUnavailable || f.took > 500*time.Millisecond {
			t.Fatalf("the fifth raiser's wait = %d (%v) after %s, want 503 within 500ms", f.status, f.err, f.took)
		}
		h := <-e.fetchWait(e.ids[waitStopped[1]])
		if h.err != nil || h.status != http.StatusServiceUnavailable || h.took > 500*time.Millisecond {
			t.Fatalf("a harness wait read with four raisers in flight = %d (%v) after %s, want 503 within 500ms", h.status, h.err, h.took)
		}
		for i, ch := range held {
			waitOK(t, <-ch, raisers[i])
		}
		if n := len(e.kotoCalls(t)[before:]); n != 4 {
			t.Fatalf("koto ran %d times, want the four held reads only", n)
		}
		waitOK(t, <-e.fetchRaiser(e.ids[top], raisers[4]), raisers[4])
	})
}
