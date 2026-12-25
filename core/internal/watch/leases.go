package watch

import (
	"context"
	"io/fs"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/waits"
)

// glanceWait is how long a lease renewal waits for a look at the mode file. A
// folder that doesn't answer mustn't keep the lease from being renewed.
const glanceWait = 250 * time.Millisecond

// Leaser takes and releases bunki's leases on a session's mode.
type Leaser interface {
	Lease(ctx context.Context, id niwarun.SessionID, h kotorun.Holder) (kotorun.Result, error)
	Release(ctx context.Context, id niwarun.SessionID, h kotorun.Holder) (kotorun.Result, error)
}

// Leases is k, with the Loop told of each renewal, so that one which changes
// nothing but the lease's own end is no sign: it sets off no mode read, and
// starts no failed read's tries over. The lease is in the mode file, so to a
// look a renewal is a change like any other. The lease's first take and its
// release still are.
func (l *Loop) Leases(k Leaser) Leaser { return leases{k, l} }

type leases struct {
	Leaser
	l *Loop
}

func (w leases) Lease(ctx context.Context, id niwarun.SessionID, h kotorun.Holder) (kotorun.Result, error) {
	r := &renewal{session: id.Arg(), holder: h}
	w.l.renewing(r)
	defer w.l.renewed(r)

	res, err := w.Leaser.Lease(ctx, id, h)
	end := w.l.now()
	r.mode, r.answered = waits.ModeOf(res, err)
	if len(r.stops) > 0 {
		// A file dated after koto had ended holds more than its answer, so it's
		// left for the next look to find.
		if file, ok := w.l.glance(r.path); ok && file != nil && !file.ModTime().After(end) {
			r.file = file
		}
	}
	return res, err
}

func (w leases) Release(ctx context.Context, id niwarun.SessionID, h kotorun.Holder) (kotorun.Result, error) {
	defer func() {
		w.l.mu.Lock()
		defer w.l.mu.Unlock()
		delete(w.l.koto.leased, id.Arg())
	}()
	return w.Leaser.Release(ctx, id, h)
}

// renewal is one lease being taken or renewed.
type renewal struct {
	session string
	holder  kotorun.Holder

	// stops are the session's, one for each of niwa's entries that names it,
	// and path is the mode file they were last found with.
	stops []*stop
	path  string

	// mode is what koto answered, once answered is set. file is the mode file
	// after that, nil when the renewal can't answer for what's in it.
	mode     waits.Mode
	answered bool
	file     fs.FileInfo
}

// renewing is told that a lease on r's session is about to be taken. The mode
// file is left to the renewal until renewed is called.
func (l *Loop) renewing(r *renewal) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.kotoLate() {
		return
	}
	for _, s := range l.koto.stops {
		if s.id.Arg() != r.session || !s.named || !s.filed {
			continue
		}
		path := l.koto.modeFile(s.id, s.anchor)
		if r.path == "" {
			r.path = path
		}
		if path == r.path {
			s.renewing++
			r.stops = append(r.stops, s)
		}
	}
}

// renewed is told that r ended. For each of the session's stops, either the file
// as r left it counts as seen, or the next look finds it moved, which is a sign.
//
// koto's answer tells of all that decides the mode. So a change that something
// else wrote before koto wrote the lease shows in the answer and becomes a sign,
// also when no look has seen it. One written between koto's own write and its end
// isn't told apart from the lease. While the read is failing, the next try by the
// clock reads that change, within 5 minutes unless very many reads wait for their
// turn. Otherwise the next renewal's answer or the release tells of it.
func (l *Loop) renewed(r *renewal) {
	l.mu.Lock()
	defer l.mu.Unlock()
	before := l.koto.leased[r.session]
	if r.answered && l.koto.leased != nil {
		l.koto.leased[r.session] = r.mode
	}
	for _, s := range r.stops {
		s.renewing--
		s.renewals++
		if r.file == nil {
			continue
		}
		switch {
		case s.mode.due:
			// The read that's owed begins after this, so it'll know of it all.
			s.file = r.file
		case s.mode.failed:
			// There may be no mode to compare with, so koto's answer to the
			// lease before this one stands in. A renewal that koto gave no
			// answer to is no sign either: a slow koto would have one each time.
			if r.answered && !r.mode.Renews(before, r.holder) {
				continue
			}
			s.file = r.file
			if s.mode.run != nil {
				// This try may have begun before a change that now counts as
				// seen, so its good answer isn't the last word.
				s.mode.run.again = true
			}
		case s.known && s.mode.run == nil && r.answered && r.mode.Renews(s.value, r.holder):
			s.value, s.file = r.mode, r.file
		}
	}
}

// glance looks at the file at path without waiting long for it, nil when it's
// missing. ok is false when it didn't answer, or others haven't.
func (l *Loop) glance(path string) (info fs.FileInfo, ok bool) {
	select {
	case l.koto.glances <- struct{}{}:
	default:
		return nil, false
	}
	found := make(chan fs.FileInfo, 1)
	go func() {
		defer func() { <-l.koto.glances }()
		found <- l.regular(path)
	}()
	t := time.NewTimer(l.GlanceWait)
	defer t.Stop()
	select {
	case info = <-found:
		return info, true
	case <-t.C:
		return nil, false
	}
}
