// Package hostlibtest holds an in-memory hostlib.Library for tests. It starts
// nothing and writes nothing: a test says which processes are alive, who else
// holds a lock and which calls fail.
package hostlibtest

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/tsukumogami/bunki/core/internal/hostlib"
)

// Fake stands in for niwa. It outlives any one user of it, as niwa's records
// do, so a test can end a manager and open another on the same Fake.
type Fake struct {
	mu        sync.Mutex
	admission hostlib.Admission
	fail      map[string]error
	calls     []string
	prepares  []hostlib.PrepareOptions
	resumes   []hostlib.Resume
	made      map[string]hostlib.PrepareOptions // by instance
	holds     []*hold
	locks     map[string]string // holder by instance
	kept      []hostlib.RemovalReason
	holder    hostlib.Holder
}

type hold struct {
	hostlib.Hold
	copyID string
}

var _ hostlib.Library = (*Fake)(nil)

// New returns a Fake that has admitted its caller and holds nothing.
func New() *Fake {
	return &Fake{
		admission: hostlib.Admission{Admitted: true},
		fail:      map[string]error{},
		made:      map[string]hostlib.PrepareOptions{},
		locks:     map[string]string{},
	}
}

// Fail makes the method named answer err, before it does anything, until it's
// called again with nil.
func (f *Fake) Fail(method string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail[method] = err
}

// SetAdmission sets what Admission answers.
func (f *Fake) SetAdmission(a hostlib.Admission) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.admission = a
}

// SetLive sets the process alive for a session, or none with nil.
func (f *Fake) SetLive(id hostlib.SessionID, p *hostlib.LiveProcess) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, h := range f.holds {
		if h.SessionID == id {
			h.Live = p
		}
	}
}

// AddHold adds a hold no Register made.
func (f *Fake) AddHold(copyID string, h hostlib.Hold) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.holds = append(f.holds, &hold{Hold: h, copyID: copyID})
}

// DropHold takes a session's hold away, as a removal at a terminal does.
func (f *Fake) DropHold(id hostlib.DispatchID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.drop(func(h *hold) bool { return h.DispatchID == id })
}

func (f *Fake) drop(match func(*hold) bool) {
	f.holds = slices.DeleteFunc(f.holds, match)
}

// Keep sets what a removal finds. With any, it refuses unless force overrides
// each one.
func (f *Fake) Keep(reasons ...hostlib.RemovalReason) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.kept = reasons
}

// Calls returns the methods called so far, in order.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// Prepares returns what Prepare was given, call by call.
func (f *Fake) Prepares() []hostlib.PrepareOptions {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.prepares)
}

// Resumes returns what ComposeResume was given, call by call.
func (f *Fake) Resumes() []hostlib.Resume {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.resumes)
}

// Ask puts niwa's question about a session to the holder being served.
func (f *Fake) Ask(ctx context.Context, id hostlib.DispatchID) (hostlib.HeldStatus, error) {
	f.mu.Lock()
	h := f.holder
	f.mu.Unlock()
	if h == nil {
		return hostlib.HeldStatus{}, fmt.Errorf("no holder answers")
	}
	return h.Held(ctx, id)
}

// enter records a call and answers the error it should fail with. The caller
// holds f.mu.
func (f *Fake) enter(ctx context.Context, method string) error {
	f.calls = append(f.calls, method)
	if err := f.fail[method]; err != nil {
		return err
	}
	return ctx.Err()
}

type lock struct {
	f        *Fake
	instance string
	once     sync.Once
}

func (l *lock) Release() error {
	l.once.Do(func() {
		l.f.mu.Lock()
		defer l.f.mu.Unlock()
		delete(l.f.locks, l.instance)
	})
	return nil
}

// Lock takes the instance's lock. A test holds one as someone else by calling
// it with another holder.
func (f *Fake) Lock(ctx context.Context, instance, holder string) (hostlib.Lock, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter(ctx, "Lock"); err != nil {
		return nil, err
	}
	if !validHolder(holder) {
		return nil, fmt.Errorf("%q can't name a lock's holder", holder)
	}
	if by, held := f.locks[instance]; held {
		return nil, &hostlib.Refusal{Reason: hostlib.ReasonLockHeld, LockHolder: by}
	}
	f.locks[instance] = holder
	return &lock{f: f, instance: instance}, nil
}

func validHolder(s string) bool {
	if len(s) < 1 || len(s) > 64 || strings.HasPrefix(s, "niwa") {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r > '~' })
}

// Authority answers a grant for a session this Fake holds.
func (f *Fake) Authority(ctx context.Context, instance string, id hostlib.SessionID) (hostlib.Authority, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter(ctx, "Authority"); err != nil {
		return hostlib.Authority{}, err
	}
	for _, h := range f.holds {
		if h.Instance == instance && h.SessionID == id {
			return hostlib.Authority{Level: "default"}, nil
		}
	}
	return hostlib.Authority{}, fmt.Errorf("no grant is recorded for this session")
}

// Admission answers what SetAdmission set.
func (f *Fake) Admission(ctx context.Context) (hostlib.Admission, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter(ctx, "Admission"); err != nil {
		return hostlib.Admission{}, err
	}
	return f.admission, nil
}

// Prepare names an instance under the workspace and makes no folder.
func (f *Fake) Prepare(ctx context.Context, o hostlib.PrepareOptions) (hostlib.Prepared, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter(ctx, "Prepare"); err != nil {
		return hostlib.Prepared{}, err
	}
	f.prepares = append(f.prepares, o)
	switch {
	case !f.admission.Admitted:
		return hostlib.Prepared{}, &hostlib.Refusal{Reason: hostlib.ReasonNotAdmitted, Detail: f.admission.Act}
	case !o.Authority.Default():
		return hostlib.Prepared{}, &hostlib.Refusal{Reason: hostlib.ReasonAuthorityUnsupported}
	}
	name := fmt.Sprintf("instance-%d", len(f.made)+1)
	p := hostlib.Prepared{Instance: filepath.Join(o.Workspace, name), Name: name}
	f.made[p.Instance] = o
	return p, nil
}

// Register adds a hold for a prepared instance.
func (f *Fake) Register(ctx context.Context, p hostlib.Prepared, r hostlib.Registration) (hostlib.Registered, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter(ctx, "Register"); err != nil {
		return hostlib.Registered{}, err
	}
	if _, ok := f.made[p.Instance]; !ok {
		return hostlib.Registered{}, fmt.Errorf("the instance wasn't prepared")
	}
	id := hostlib.DispatchID(fmt.Sprintf("00000000-0000-4000-8000-%012d", len(f.made)))
	f.holds = append(f.holds, &hold{copyID: r.CopyID, Hold: hostlib.Hold{DispatchID: id, SessionID: r.SessionID, Instance: p.Instance}})
	return hostlib.Registered{Prepared: p, SessionID: r.SessionID, DispatchID: id}, nil
}

// find returns the hold on an instance, or nil. The caller holds f.mu.
func (f *Fake) find(instance string, id hostlib.SessionID) *hold {
	for _, h := range f.holds {
		if h.Instance == instance && h.SessionID == id {
			return h
		}
	}
	return nil
}

func compose(h *hold, env hostlib.Hidden, message string, args ...string) hostlib.Launch {
	return hostlib.Launch{
		Dir:          h.Instance,
		Program:      "/fake/claude",
		Args:         append(args, string(h.SessionID)),
		Env:          append(slices.Clone(env), "OTEL_RESOURCE_ATTRIBUTES=niwa.dispatch.id="+string(h.DispatchID)),
		FirstMessage: message,
		DispatchID:   h.DispatchID,
	}
}

// ComposeLaunch composes a registered session's first start.
func (f *Fake) ComposeLaunch(ctx context.Context, r hostlib.Registered) (hostlib.Launch, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter(ctx, "ComposeLaunch"); err != nil {
		return hostlib.Launch{}, err
	}
	h := f.find(r.Instance, r.SessionID)
	if h == nil {
		return hostlib.Launch{}, fmt.Errorf("the session isn't registered")
	}
	o := f.made[r.Instance]
	return compose(h, o.Env, o.Message, "--session-id"), nil
}

// ComposeResume composes a later start.
func (f *Fake) ComposeResume(ctx context.Context, r hostlib.Resume) (hostlib.Launch, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter(ctx, "ComposeResume"); err != nil {
		return hostlib.Launch{}, err
	}
	f.resumes = append(f.resumes, r)
	h := f.find(r.Instance, r.SessionID)
	if h == nil {
		return hostlib.Launch{}, fmt.Errorf("the session isn't registered")
	}
	if r.NotStarted {
		return compose(h, r.Env, f.made[r.Instance].Message, "--session-id"), nil
	}
	return compose(h, r.Env, "", "--resume"), nil
}

// OwnHolds lists the holds registered under copyID.
func (f *Fake) OwnHolds(ctx context.Context, copyID string) ([]hostlib.Hold, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter(ctx, "OwnHolds"); err != nil {
		return nil, err
	}
	var out []hostlib.Hold
	for _, h := range f.holds {
		if h.copyID == copyID {
			out = append(out, h.Hold)
		}
	}
	return out, nil
}

// Remove judges with what Keep set, ends a live process through end, and
// removes the hold only when no process is left.
func (f *Fake) Remove(ctx context.Context, r hostlib.Removal, end func(context.Context) error) (hostlib.RemovalResult, error) {
	f.mu.Lock()
	if err := f.enter(ctx, "Remove"); err != nil {
		f.mu.Unlock()
		return hostlib.RemovalResult{}, err
	}
	h := f.find(r.Instance, r.SessionID)
	by, locked := f.locks[r.Instance]
	kept := slices.Clone(f.kept)
	live := h != nil && h.Live != nil
	f.mu.Unlock()

	switch {
	case h == nil:
		return hostlib.RemovalResult{}, fmt.Errorf("the session isn't registered")
	case locked:
		return hostlib.RemovalResult{}, &hostlib.Refusal{Reason: hostlib.ReasonLockHeld, LockHolder: by}
	case slices.ContainsFunc(kept, func(k hostlib.RemovalReason) bool {
		return !r.Force || k.ForceOverrides == nil || !*k.ForceOverrides
	}):
		return hostlib.RemovalResult{Answer: "kept", Reasons: kept}, nil
	}
	if live {
		if err := end(ctx); err != nil {
			return hostlib.RemovalResult{Answer: "kept", Reasons: []hostlib.RemovalReason{{Check: "process", Answer: "alive", Evidence: err.Error()}}}, nil
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if h.Live != nil {
		return hostlib.RemovalResult{Answer: "kept", Reasons: []hostlib.RemovalReason{{Check: "process", Answer: "alive"}}}, nil
	}
	f.drop(func(o *hold) bool { return o == h })
	return hostlib.RemovalResult{Answer: hostlib.Removed, Reasons: kept}, nil
}

// ServeHolder answers Ask with h until ctx ends.
func (f *Fake) ServeHolder(ctx context.Context, h hostlib.Holder) error {
	f.mu.Lock()
	if err := f.enter(ctx, "ServeHolder"); err != nil {
		f.mu.Unlock()
		return err
	}
	f.holder = h
	f.mu.Unlock()
	<-ctx.Done()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.holder = nil
	return nil
}
