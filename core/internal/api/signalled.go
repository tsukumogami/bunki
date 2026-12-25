package api

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/signals"
	"github.com/tsukumogami/bunki/core/internal/steps"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/waits"
)

// followable gives each kind of koto read what it needs to have its answers
// stand between changes. They don't until the signal is being followed.
func (s *Server) followable() {
	now := func() time.Time { return s.now() }
	touched := func() { s.touched.Add(1) }

	s.needReads.now, s.needReads.overrun = now, touched
	s.needReads.readable = func(a needs.Answer) bool { return a.Status != pagedata.NeedsUnreadable }

	s.waitReads.now, s.waitReads.overrun = now, touched
	s.waitReads.readable = func(a waits.Answer) bool { return a.Status() != pagedata.WaitUnreadable }
	s.waitReads.until = func(a waits.Answer) time.Time { return a.Until(now()) }

	s.modeReads.now, s.modeReads.overrun = now, touched
	s.modeReads.readable = func(a waits.ModeAnswer) bool { return a.Status != pagedata.ModeUnreadable }
	s.modeReads.until = func(a waits.ModeAnswer) time.Time { return a.Until }

	// A step isn't counted for the page: it's asked for with each refresh.
	s.stepReads.now = now
	s.stepReads.readable = func(a steps.Answer) bool { return a.Status != pagedata.StepsUnreadable }
}

// FollowSignals follows koto's change signal at path until ctx ends. While it's
// followed, and after it's lost, what koto answered stands until a change
// touches it or SlowCheck has passed. A koto that writes no signal is asked on
// the page's own timers, as before there was one.
func (s *Server) FollowSignals(ctx context.Context, path string) {
	s.signals.Path = path
	s.signals.Changed = s.signalled
	s.signals.Run(ctx)
}

// readsOutOfDate says since when and why the signal can't be followed, nil
// while it can or never could.
func (s *Server) readsOutOfDate() *store.OutOfDate {
	state, since, reason := s.signals.State()
	if state != signals.Lost {
		return nil
	}
	return &store.OutOfDate{Since: since.UTC().Format(time.RFC3339), Reason: reason}
}

// signalled lets go of the answers changes touch, and has the page ask again
// when there were any. all is a change of everything.
func (s *Server) signalled(changes []signals.Change, all bool) {
	s.needReads.follow(true)
	s.waitReads.follow(true)
	s.modeReads.follow(true)
	s.stepReads.follow(true)
	if all {
		s.touchAll()
		return
	}
	n := 0
	for _, c := range changes {
		ids := harnessIDs(c.Anchors)
		if c.Kind == signals.Need || c.Kind == signals.Tree {
			n += s.touchNeeds(c)
		}
		n += s.waitReads.touch(func(key string, a *waits.Answer) bool { return touchesWait(c, ids, key, a) })
		if c.Kind == signals.Mode {
			n += s.modeReads.touch(func(key string, _ *waits.ModeAnswer) bool {
				h, _, _ := strings.Cut(key, "\x00")
				return len(ids) == 0 || slices.Contains(ids, h)
			})
		}
		if c.Kind == signals.Run || c.Kind == signals.Tree {
			// The line names no folder, so any folder's step may have moved.
			s.stepReads.touch(func(string, *steps.Answer) bool { return true })
		}
	}
	if n > 0 {
		s.touched.Add(1)
	}
}

func (s *Server) touchAll() {
	s.needReads.touch(func(string, *needs.Answer) bool { return true })
	s.waitReads.touch(func(string, *waits.Answer) bool { return true })
	s.modeReads.touch(func(string, *waits.ModeAnswer) bool { return true })
	s.stepReads.touch(func(string, *steps.Answer) bool { return true })
	s.touched.Add(1)
}

// touchNeeds lets go of the needs answers c could have changed: those of every
// tree its session is in, and those that hold a need of the session it's aimed
// at. When neither names a tree, it's all of them.
func (s *Server) touchNeeds(c signals.Change) int {
	var above []string
	known := len(c.Anchors) > 0
	for _, a := range c.Anchors {
		var up []string
		for _, id := range kotorun.AnchorSessions(a) {
			up = append(up, s.watch.Above(id)...)
		}
		// An anchor niwa doesn't list may be in any tree.
		known = known && len(up) > 0
		above = append(above, up...)
	}
	aimed := false
	n := s.needReads.touch(func(key string, a *needs.Answer) bool {
		if c.Target != "" && a != nil && slices.ContainsFunc(a.Needs, func(n pagedata.Need) bool {
			return strings.HasPrefix(n.Identity, c.Target+"/")
		}) {
			aimed = true
			return true
		}
		if c.Target != "" && a == nil {
			return true
		}
		return slices.ContainsFunc(kotorun.AnchorSessions(key), func(id string) bool { return slices.Contains(above, id) })
	})
	if !known && !aimed {
		n += s.needReads.touch(func(string, *needs.Answer) bool { return true })
	}
	return n
}

// touchesWait says whether c could change the wait answer a kept under key,
// where a is nil for a read under way.
func touchesWait(c signals.Change, ids []string, key string, a *waits.Answer) bool {
	if name, ok := raiserOf(key); ok {
		if name == c.Session {
			return true
		}
	} else if slices.Contains(ids, key) {
		return true
	}
	if len(ids) == 0 && (a == nil || c.Kind != signals.Run) {
		return true
	}
	if a == nil {
		return c.Kind == signals.Need
	}
	return a.Names(c.Session) || c.Kind == signals.Need && a.HoldsNeeds()
}

// harnessIDs are the harness sessions the anchors are for.
func harnessIDs(anchors []string) []string {
	var out []string
	for _, a := range anchors {
		out = append(out, kotorun.AnchorSessions(a)...)
	}
	return out
}
