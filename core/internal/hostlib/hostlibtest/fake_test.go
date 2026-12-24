package hostlibtest

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/hostlib"
)

func refused(t *testing.T, err error, want hostlib.Reason) hostlib.Refusal {
	t.Helper()
	var r *hostlib.Refusal
	if !errors.As(err, &r) || r.Reason != want {
		t.Fatalf("err = %v, want a refusal with %s", err, want)
	}
	return *r
}

// register prepares and registers a session.
func register(t *testing.T, f *Fake, copyID string) hostlib.Registered {
	t.Helper()
	p, err := f.Prepare(t.Context(), hostlib.PrepareOptions{Workspace: "/work", Message: "hello", Env: []string{"A=1"}})
	if err != nil {
		t.Fatal(err)
	}
	r, err := f.Register(t.Context(), p, hostlib.Registration{SessionID: "s", Program: "bunki", CopyID: copyID})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestLockNeverWaitsAndNamesItsHolder(t *testing.T) {
	f := New()
	l, err := f.Lock(t.Context(), "/work/a", "bunki")
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Lock(t.Context(), "/work/a", "another")
	if r := refused(t, err, hostlib.ReasonLockHeld); r.LockHolder != "bunki" {
		t.Errorf("the refusal names %q", r.LockHolder)
	}
	_, err = f.Lock(t.Context(), "/work/a", "bunki")
	refused(t, err, hostlib.ReasonLockHeld)
	if err := errors.Join(l.Release(), l.Release()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Lock(t.Context(), "/work/a", "bunki"); err != nil {
		t.Fatalf("after the release: %v", err)
	}
	for _, name := range []string{"", "niwa", "niwa-x", "a\nb", "é"} {
		if _, err := f.Lock(t.Context(), "/work/b", name); err == nil {
			t.Errorf("the holder name %q was taken", name)
		}
	}
}

func TestPrepareRefusals(t *testing.T) {
	f := New()
	_, err := f.Prepare(t.Context(), hostlib.PrepareOptions{Authority: hostlib.AuthorityChoice{PassOn: true}})
	refused(t, err, hostlib.ReasonAuthorityUnsupported)
	f.SetAdmission(hostlib.Admission{Act: "run this"})
	_, err = f.Prepare(t.Context(), hostlib.PrepareOptions{})
	refused(t, err, hostlib.ReasonNotAdmitted)
}

func TestComposeCarriesTheDispatchID(t *testing.T) {
	f := New()
	r := register(t, f, "copy")
	if r.DispatchID == "" {
		t.Fatalf("the id %q isn't valid", r.DispatchID)
	}
	first, err := f.ComposeLaunch(t.Context(), r)
	if err != nil || first.DispatchID != r.DispatchID || first.FirstMessage != "hello" {
		t.Fatalf("launch = %+v, %v", first, err)
	}
	if !slices.Contains(first.Env, "OTEL_RESOURCE_ATTRIBUTES=niwa.dispatch.id="+string(r.DispatchID)) {
		t.Error("the environment doesn't name the session")
	}

	resume := func(notStarted bool, message string) (hostlib.Launch, error) {
		return f.ComposeResume(t.Context(), hostlib.Resume{Instance: r.Instance, SessionID: "s", NotStarted: notStarted, Message: message})
	}
	for _, message := range []string{"hello", ""} {
		l, err := resume(message != "", message)
		if err != nil || l.FirstMessage != message || l.StartID == first.StartID {
			t.Errorf("message %q: launch = %+v, %v", message, l, err)
		}
		if _, err := resume(message == "", message); err == nil {
			t.Errorf("not started %v was taken with the message %q", message == "", message)
		}
	}
	f.SetConversation("s")
	var refusal *hostlib.Refusal
	if _, err := resume(true, "hello"); !errors.As(err, &refusal) || refusal.Reason != hostlib.ReasonSessionStarted {
		t.Errorf("err = %v", err)
	}

	// A launch is good for one start.
	if err := f.ConfirmHooks(t.Context(), first); err != nil {
		t.Error(err)
	}
	if f.ConfirmHooks(t.Context(), first) == nil {
		t.Error("a launch was confirmed twice")
	}
}

func TestOwnHoldsListsOneCopys(t *testing.T) {
	f := New()
	r := register(t, f, "copy")
	register(t, f, "other")
	f.SetLive("s", &hostlib.LiveProcess{PID: 7})
	holds, err := f.OwnHolds(t.Context(), "copy")
	if err != nil || len(holds) != 1 || holds[0].DispatchID != r.DispatchID || holds[0].Live.PID != 7 {
		t.Fatalf("holds = %+v, %v", holds, err)
	}
}

func TestRemoveEndsTheProcessFirst(t *testing.T) {
	f := New()
	r := register(t, f, "copy")
	rm := hostlib.Removal{Instance: r.Instance, SessionID: "s"}
	f.SetLive("s", &hostlib.LiveProcess{PID: 7})

	// An end that didn't end it keeps the session.
	res, err := f.Remove(t.Context(), rm, func(context.Context) error { return nil })
	if err != nil || res.Answer == hostlib.Removed {
		t.Fatalf("removed with a live process: %+v, %v", res, err)
	}
	res, err = f.Remove(t.Context(), rm, func(context.Context) error { f.SetLive("s", nil); return nil })
	if err != nil || res.Answer != hostlib.Removed {
		t.Fatalf("result = %+v, %v", res, err)
	}
	if holds, _ := f.OwnHolds(t.Context(), "copy"); len(holds) != 0 {
		t.Fatalf("holds = %+v", holds)
	}
}

func TestForceOverridesOnlyWhatSaysSo(t *testing.T) {
	yes := true
	for _, c := range []struct {
		name  string
		over  *bool
		force bool
		want  bool
	}{{"unforced", &yes, false, false}, {"unsaid", nil, true, false}, {"forced", &yes, true, true}} {
		f := New()
		r := register(t, f, "copy")
		f.Keep(hostlib.RemovalReason{Check: "unpushed", Answer: "found", ForceOverrides: c.over})
		res, err := f.Remove(t.Context(), hostlib.Removal{Instance: r.Instance, SessionID: "s", Force: c.force}, nil)
		if err != nil || (res.Answer == hostlib.Removed) != c.want || len(res.Reasons) != 1 {
			t.Errorf("%s: %+v, %v", c.name, res, err)
		}
	}
}

type holder struct{}

func (holder) Held(_ context.Context, id hostlib.DispatchID) (hostlib.HeldStatus, error) {
	if id != "known" {
		return hostlib.HeldStatus{}, errors.New("unknown")
	}
	return hostlib.HeldStatus{}, nil
}

func TestAskReachesTheHolderWhileItsServed(t *testing.T) {
	f := New()
	if _, err := f.Ask(t.Context(), "known"); err == nil {
		t.Error("it answered with no holder")
	}
	ctx, stop := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() { served <- f.ServeHolder(ctx, holder{}) }()
	for !slices.Contains(f.Calls(), "ServeHolder") {
		time.Sleep(time.Millisecond)
	}
	if _, err := f.Ask(t.Context(), "known"); err != nil {
		t.Error(err)
	}
	if _, err := f.Ask(t.Context(), "other"); err == nil {
		t.Error("the holder's error was lost")
	}
	stop()
	if err := <-served; err != nil {
		t.Error(err)
	}
	if _, err := f.Ask(t.Context(), "known"); err == nil {
		t.Error("it answered after the holder stopped")
	}
}
