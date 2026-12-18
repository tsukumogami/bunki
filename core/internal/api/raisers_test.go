package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// clock is a settable time for the raiser-name map.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

func sessionNames(t *testing.T, names ...string) []kotorun.SessionName {
	t.Helper()
	var out []kotorun.SessionName
	for _, s := range names {
		n, err := kotorun.NewSessionName(s)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

// A name is found under the top that named it, by equality, until 10
// seconds after it was last named; naming it again starts the 10 seconds
// over, and another top never finds it.
func TestRaiserNamesExpireTenSecondsAfterLastNamed(t *testing.T) {
	c := &clock{at: time.Unix(1_800_000_000, 0)}
	m := newRaiserNames(c.now)
	m.record("t1", sessionNames(t, "anchor-a", "anchor-b"))
	if n, ok := m.lookup("t1", "anchor-a"); !ok || n.Arg() != "anchor-a" {
		t.Fatalf("lookup = %q, %v; want anchor-a", n.Arg(), ok)
	}
	for _, miss := range []struct{ top, name string }{{"t2", "anchor-a"}, {"t1", "anchor-c"}, {"t1", "ANCHOR-A"}, {"t1", "anchor-a "}, {"", "anchor-a"}} {
		if _, ok := m.lookup(miss.top, miss.name); ok {
			t.Errorf("lookup(%q, %q) found a name", miss.top, miss.name)
		}
	}
	c.add(6 * time.Second)
	m.record("t1", sessionNames(t, "anchor-b"))
	c.add(4*time.Second - time.Nanosecond)
	if _, ok := m.lookup("t1", "anchor-a"); !ok {
		t.Fatal("anchor-a expired before 10 seconds")
	}
	c.add(time.Nanosecond)
	if _, ok := m.lookup("t1", "anchor-a"); ok {
		t.Fatal("anchor-a was still found 10 seconds after it was last named")
	}
	if _, ok := m.lookup("t1", "anchor-b"); !ok {
		t.Fatal("anchor-b, named again 4 seconds ago, expired")
	}
	// A record prunes every entry past its time, under any top.
	c.add(10 * time.Second)
	m.record("t2", nil)
	if len(m.byTop) != 0 {
		t.Fatalf("the map kept %v after every name expired", m.byTop)
	}
}

// scriptedNeeds answers each anchor's needs read with the result set for it,
// and an empty ok answer for any other.
type scriptedNeeds struct {
	mu  sync.Mutex
	res map[string]kotorun.Result
}

func (k *scriptedNeeds) set(anchor string, res kotorun.Result) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.res[anchor] = res
}

func (k *scriptedNeeds) Needs(_ context.Context, a kotorun.Anchor) (kotorun.Result, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if r, ok := k.res[a.Arg()]; ok {
		return r, nil
	}
	return kotorun.Result{Stdout: []byte(raisedBy(a.Arg()))}, nil
}

// raisedBy is an ok needs answer under anchor with one open need raised by
// each of raisers.
func raisedBy(anchor string, raisers ...string) string {
	var items []string
	for i, r := range raisers {
		items = append(items, `{"identity":"`+anchor+`/00000000000`+string(rune('1'+i))+`","question":"Ship it?","raised_by":"`+r+
			`","age_seconds":7,"waiting_on":"person:owner","kind":"open"}`)
	}
	return `{"v":1,"items":[` + strings.Join(items, ",") + `],"unread":[],"limits":[],"covered":["` + anchor + `"]}`
}

// heldWaits stands in for koto's wait reads: each by-name read signals on
// started with its name and waits until that name's hold is released, then
// answers an ok wait with no wait in effect. It counts the reads per name
// and the most in flight at once. A harness read fails the test.
type heldWaits struct {
	t       *testing.T
	started chan string

	mu      sync.Mutex
	holds   map[string]chan struct{}
	calls   map[string]int
	running int
	most    int
}

func newHeldWaits(t *testing.T) *heldWaits {
	return &heldWaits{t: t, started: make(chan string, 16), holds: map[string]chan struct{}{}, calls: map[string]int{}}
}

func (k *heldWaits) hold(n string) chan struct{} {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.holds[n] == nil {
		k.holds[n] = make(chan struct{})
	}
	return k.holds[n]
}

func (k *heldWaits) release(n string) { close(k.hold(n)) }

func (k *heldWaits) callsFor(n string) int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.calls[n]
}

func (k *heldWaits) WaitByHarness(context.Context, kotorun.HarnessID) (kotorun.Result, error) {
	k.t.Error("the raiser route ran the harness wait read")
	return kotorun.Result{}, nil
}

func (k *heldWaits) WaitByName(ctx context.Context, sn kotorun.SessionName) (kotorun.Result, error) {
	n := sn.Arg()
	k.mu.Lock()
	k.calls[n]++
	k.running++
	k.most = max(k.most, k.running)
	k.mu.Unlock()
	defer func() {
		k.mu.Lock()
		k.running--
		k.mu.Unlock()
	}()
	hold := k.hold(n)
	k.started <- n
	select {
	case <-hold:
	case <-ctx.Done():
		return kotorun.Result{}, ctx.Err()
	}
	return kotorun.Result{Stdout: []byte(`{"v":1,"session":"` + n + `","armed":false,"reason":"none-declared","wait":null,` +
		`"needs":[{"identity":"anchor-s1/000000000001","need_kind":"ask","blocking":true}]}`)}, nil
}

// raisersServer serves tasks t1 (session s1) and t2 (session s2), reading
// needs through needsKoto and waits through waitsKoto, on clock c, and
// returns the handler and a channel that gets a value each time a request
// joins a wait read in flight.
func raisersServer(needsKoto *scriptedNeeds, waitsKoto *heldWaits, c *clock) (http.Handler, chan struct{}) {
	srv := testServer(nil, sessionSource{map[string]string{"t1": "s1", "t2": "s2"}}, &conversations{}, nil)
	srv.SetNeeds(needsKoto)
	srv.SetWaits(waitsKoto)
	srv.raisers = newRaiserNames(c.now)
	joined := make(chan struct{}, 16)
	srv.waitJoined = func() { joined <- struct{}{} }
	return srv.Handler(), joined
}

func raiserPath(top, name string) string {
	return "/api/tasks/" + top + "/raisers/" + name + "/wait"
}

// readNeeds reads a top's needs and checks the answer is ok or unreadable,
// as want says.
func readNeeds(t *testing.T, h http.Handler, top, want string) {
	t.Helper()
	if doc := needsDoc(t, get(t, h, "GET", "/api/tasks/"+top+"/needs", nil)); doc.Status != want {
		t.Fatalf("needs of %s = %+v, want %s", top, doc, want)
	}
}

// The route reads a raiser only by a name its top's last 10 seconds of ok
// needs reads gave, handing koto the stored name: a top niwa doesn't list,
// a name never named, one named under another top and one named over 10
// seconds ago are 404 with no koto, and a request without the credential
// is 403.
func TestRaiserRouteReadsOnlyNamesItsTopsNeedsGave(t *testing.T) {
	c := &clock{at: time.Unix(1_800_000_000, 0)}
	needsKoto := &scriptedNeeds{res: map[string]kotorun.Result{
		"anchor-s1": {Stdout: []byte(raisedBy("anchor-s1", "anchor-s1", "anchor-unlisted", "9not-a-name"))},
		"anchor-s2": {Stdout: []byte(raisedBy("anchor-s2", "anchor-s2"))},
	}}
	waitsKoto := newHeldWaits(t)
	h, _ := raisersServer(needsKoto, waitsKoto, c)

	if rec := get(t, h, "GET", raiserPath("t1", "anchor-unlisted"), nil); rec.Code != http.StatusNotFound {
		t.Fatalf("a raiser before any needs read = %d, want 404", rec.Code)
	}
	readNeeds(t, h, "t1", pagedata.NeedsOK)
	readNeeds(t, h, "t2", pagedata.NeedsOK)

	waitsKoto.release("anchor-unlisted")
	rec := get(t, h, "GET", raiserPath("t1", "anchor-unlisted"), nil)
	var doc pagedata.WaitDoc
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != 200 || err != nil || doc.Status != pagedata.WaitOK ||
		len(doc.Needs) != 1 || !doc.Needs[0].Blocking || doc.Session == nil || *doc.Session != "anchor-unlisted" {
		t.Fatalf("the unlisted raiser's wait = %d %s, want ok with koto's answer", rec.Code, rec.Body)
	}
	if n := waitsKoto.callsFor("anchor-unlisted"); n != 1 {
		t.Fatalf("koto read anchor-unlisted %d times, want once", n)
	}

	for _, miss := range []struct{ why, path string }{
		{"a name never named", raiserPath("t1", "anchor-never")},
		{"a name named under another top", raiserPath("t1", "anchor-s2")},
		{"a name outside koto's form", raiserPath("t1", "9not-a-name")},
		{"a top niwa doesn't list", raiserPath("not-listed", "anchor-s1")},
	} {
		if rec := get(t, h, "GET", miss.path, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", miss.why, rec.Code)
		}
	}
	if rec := get(t, h, "GET", raiserPath("t1", "anchor-s1"), map[string]string{guard.CredentialHeader: ""}); rec.Code != http.StatusForbidden {
		t.Errorf("a raiser read without the credential = %d, want 403", rec.Code)
	}
	for _, n := range []string{"anchor-never", "anchor-s2", "9not-a-name", "anchor-s1"} {
		if got := waitsKoto.callsFor(n); got != 0 {
			t.Errorf("koto read %s %d times, want none", n, got)
		}
	}

	// Ten seconds after it was last named, the name is gone.
	c.add(RaiserTTL)
	if rec := get(t, h, "GET", raiserPath("t1", "anchor-unlisted"), nil); rec.Code != http.StatusNotFound {
		t.Fatalf("a raiser named 10 seconds ago = %d, want 404", rec.Code)
	}
	if n := waitsKoto.callsFor("anchor-unlisted"); n != 1 {
		t.Fatalf("koto read an expired name; %d reads, want still one", n)
	}
}

// A needs read that fails records nothing: a name it printed isn't
// readable, and a name an earlier ok read gave stays only until its own 10
// seconds end.
func TestRaiserRouteFailedNeedsReadRecordsNothing(t *testing.T) {
	c := &clock{at: time.Unix(1_800_000_000, 0)}
	needsKoto := &scriptedNeeds{res: map[string]kotorun.Result{
		"anchor-s1": {ExitCode: 3, Stdout: []byte(raisedBy("anchor-s1", "anchor-failed"))},
	}}
	waitsKoto := newHeldWaits(t)
	h, _ := raisersServer(needsKoto, waitsKoto, c)
	readNeeds(t, h, "t1", pagedata.NeedsUnreadable)
	if rec := get(t, h, "GET", raiserPath("t1", "anchor-failed"), nil); rec.Code != http.StatusNotFound {
		t.Fatalf("a raiser only a failed needs read printed = %d, want 404", rec.Code)
	}

	needsKoto.set("anchor-s1", kotorun.Result{Stdout: []byte(raisedBy("anchor-s1", "anchor-earlier"))})
	readNeeds(t, h, "t1", pagedata.NeedsOK)
	c.add(5 * time.Second)
	needsKoto.set("anchor-s1", kotorun.Result{ExitCode: 3})
	readNeeds(t, h, "t1", pagedata.NeedsUnreadable)
	waitsKoto.release("anchor-earlier")
	if rec := get(t, h, "GET", raiserPath("t1", "anchor-earlier"), nil); rec.Code != 200 {
		t.Fatalf("a raiser an ok read named 5 seconds ago, after a failed read = %d, want 200", rec.Code)
	}
	c.add(5 * time.Second)
	if rec := get(t, h, "GET", raiserPath("t1", "anchor-earlier"), nil); rec.Code != http.StatusNotFound {
		t.Fatalf("a raiser last named by an ok read 10 seconds ago = %d, want 404: the failed read mustn't renew it", rec.Code)
	}
	if n := waitsKoto.callsFor("anchor-failed"); n != 0 {
		t.Fatalf("koto read a name only a failed needs read printed")
	}
}

// Requests for one top and name share one koto read, and the by-name reads
// take the four wait slots the harness reads take: with four names in
// flight a fifth is 503 at once, while a request joining a read in flight
// takes no slot.
func TestRaiserRouteSharesReadsAndWaitSlots(t *testing.T) {
	c := &clock{at: time.Unix(1_800_000_000, 0)}
	names := []string{"anchor-r1", "anchor-r2", "anchor-r3", "anchor-r4", "anchor-r5"}
	needsKoto := &scriptedNeeds{res: map[string]kotorun.Result{
		"anchor-s1": {Stdout: []byte(raisedBy("anchor-s1", names...))},
		"anchor-s2": {Stdout: []byte(raisedBy("anchor-s2", names[0]))},
	}}
	waitsKoto := newHeldWaits(t)
	h, joined := raisersServer(needsKoto, waitsKoto, c)
	readNeeds(t, h, "t1", pagedata.NeedsOK)
	readNeeds(t, h, "t2", pagedata.NeedsOK)

	first := serve(context.Background(), h, raiserPath("t1", names[0]))
	<-waitsKoto.started
	again := serve(context.Background(), h, raiserPath("t1", names[0]))
	third := serve(context.Background(), h, raiserPath("t1", names[0]))
	<-joined
	<-joined
	var held []chan *httptest.ResponseRecorder
	for _, n := range names[1:4] {
		held = append(held, serve(context.Background(), h, raiserPath("t1", n)))
		<-waitsKoto.started
	}
	began := time.Now()
	rec := <-serve(context.Background(), h, raiserPath("t1", names[4]))
	if rec.Code != http.StatusServiceUnavailable || time.Since(began) > 500*time.Millisecond {
		t.Fatalf("a fifth raiser with four reads in flight = %d after %s, want 503 at once", rec.Code, time.Since(began))
	}
	// The same name under another top is a read of its own, so it needs a
	// slot too.
	if rec := <-serve(context.Background(), h, raiserPath("t2", names[0])); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("the same name under another top with every slot held = %d, want 503", rec.Code)
	}

	for _, n := range names[:4] {
		waitsKoto.release(n)
	}
	for _, ch := range append([]chan *httptest.ResponseRecorder{first, again, third}, held...) {
		if rec := <-ch; rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), `{"status":"ok"`) {
			t.Fatalf("a held raiser read = %d %s, want ok", rec.Code, rec.Body)
		}
	}
	if n := waitsKoto.callsFor(names[0]); n != 1 {
		t.Fatalf("koto read %s %d times for three requests, want once", names[0], n)
	}
	if waitsKoto.most > WaitSlots {
		t.Fatalf("%d by-name reads ran at once, over the %d wait slots", waitsKoto.most, WaitSlots)
	}
	waitsKoto.release(names[4])
	if rec := get(t, h, "GET", raiserPath("t1", names[4]), nil); rec.Code != 200 {
		t.Fatalf("the fifth raiser once the slots were free = %d, want 200", rec.Code)
	}
}
