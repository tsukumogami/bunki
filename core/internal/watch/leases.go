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
// nothing but the lease's own end sets off no mode read. The lease is in the
// mode file, so to a look a renewal is a change like any other. The lease's
// first take and its release still are.
func (l *Loop) Leases(k Leaser) Leaser { return leases{k, l} }

type leases struct {
	Leaser
	l *Loop
}

func (w leases) Lease(ctx context.Context, id niwarun.SessionID, h kotorun.Holder) (kotorun.Result, error) {
	s, kept, path := w.l.renewing(id.Arg())
	if s == nil {
		return w.Leaser.Lease(ctx, id, h)
	}
	var next waits.Mode
	var file fs.FileInfo
	renewed := false
	defer func() { w.l.renewed(s, renewed, next, file) }()

	res, err := w.Leaser.Lease(ctx, id, h)
	end := w.l.now()
	// koto's answer tells of all that decides the mode, so a write that no look
	// has seen yet shows in it too.
	next, ok := waits.ModeOf(res, err)
	if !ok || !next.Renews(kept, h) {
		return res, err
	}
	// A file dated after koto had ended holds more than its answer. One that
	// something else wrote between koto's own write and its end isn't told
	// apart: the next renewal's answer, or the release, tells of that.
	file, ok = w.l.glance(path)
	renewed = ok && file != nil && !file.ModTime().After(end)
	return res, err
}

// renewing is told that a lease on the session is about to be taken. When the
// Loop holds a mode for it that no sign has moved, it returns the stop, that
// mode and its file's path, and leaves the file's looks to the renewal until
// renewed is called.
func (l *Loop) renewing(session string) (*stop, waits.Mode, string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.kotoLate() {
		return nil, waits.Mode{}, ""
	}
	for _, s := range l.koto.stops {
		if s.id.Arg() != session || !s.named {
			continue
		}
		if !s.known || !s.filed || s.mode.due || s.mode.failed || s.mode.run != nil {
			return nil, waits.Mode{}, ""
		}
		s.renewing++
		return s, s.value, l.koto.modeFile(s.id, s.anchor)
	}
	return nil, waits.Mode{}, ""
}

// renewed is told how the renewal of the lease on s ended. With ok set, value
// and file take the place of what the Loop held; else the next look finds the
// file moved.
func (l *Loop) renewed(s *stop, ok bool, value waits.Mode, file fs.FileInfo) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s.renewing--
	s.renewals++
	if ok && s.known && !s.mode.due && s.mode.run == nil {
		s.value, s.file = value, file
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
