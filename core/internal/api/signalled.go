package api

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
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
	lost := func() bool {
		state, _, _ := s.signals.State()
		return state == signals.Lost
	}
	s.needReads.lost, s.waitReads.lost, s.modeReads.lost, s.stepReads.lost = lost, lost, lost, lost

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

// Locator asks koto where it writes its changes.
type Locator interface {
	Where(ctx context.Context) (kotorun.Result, error)
}

// FollowSignals follows koto's change signal, in the file koto says it writes,
// until ctx ends. While it's followed what koto answered stands until a change
// touches it or SlowCheck has passed, and once it's lost, for FailedCheck. A koto
// that writes no signal is asked on the page's own timers, as before there was
// one.
func (s *Server) FollowSignals(ctx context.Context, koto Locator) {
	s.signals.Find = func(ctx context.Context) string {
		res, err := koto.Where(ctx)
		if err != nil || res.ExitCode != 0 {
			return ""
		}
		return signals.PathIn(res.Stdout)
	}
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
		held := harnessIDs(c.Anchors)
		shown := append(harnessIDs(c.Above), held...)
		if c.Kinds.Question || c.Kinds.Session {
			n += s.needReads.touch(func(key string, a *needs.Answer) bool { return touchesNeeds(c, shown, key, a) })
		}
		n += s.waitReads.touch(func(key string, a *waits.Answer) bool { return touchesWait(c, held, key, a) })
		if c.Kinds.Mode || c.Kinds.Session {
			n += s.modeReads.touch(func(key string, _ *waits.ModeAnswer) bool {
				h, _, _ := strings.Cut(key, "\x00")
				return slices.Contains(held, h)
			})
		}
		if c.Kinds.Step || c.Kinds.Session {
			s.stepReads.touch(func(folder string, _ *steps.Answer) bool { return c.Dir == "" || sameFolder(folder, c.Dir) })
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

// touchesNeeds says whether c could change the needs answer a kept under the
// anchor key, where a is nil for a read under way: key is of a session c shows
// in, or a holds a need c answers.
func touchesNeeds(c signals.Change, shown []string, key string, a *needs.Answer) bool {
	if slices.ContainsFunc(kotorun.AnchorSessions(key), func(id string) bool { return slices.Contains(shown, id) }) {
		return true
	}
	if a == nil {
		return len(c.Raisers) > 0
	}
	return slices.ContainsFunc(a.Needs, func(n pagedata.Need) bool {
		raiser, _, _ := strings.Cut(n.Identity, "/")
		return slices.Contains(c.Raisers, raiser)
	})
}

// touchesWait says whether c could change the wait answer a kept under key,
// where a is nil for a read under way: key is the session or is held by its
// anchor, or the wait is for the session, or for a need.
func touchesWait(c signals.Change, held []string, key string, a *waits.Answer) bool {
	if name, ok := raiserOf(key); ok {
		if name == c.Session {
			return true
		}
	} else if slices.Contains(held, key) {
		return true
	}
	if a == nil {
		return c.Kinds.Question || c.Kinds.Session
	}
	return a.Names(c.Session) || c.Kinds.Question && a.HoldsNeeds()
}

// sameFolder says whether koto's name for a folder, which has no symlink in it,
// is the folder niwa calls folder.
func sameFolder(folder, koto string) bool {
	if folder == koto {
		return true
	}
	real, err := fsread.Resolve(folder)
	return err != nil || real == koto
}

// harnessIDs are the harness sessions the anchors are for.
func harnessIDs(anchors []string) []string {
	var out []string
	for _, a := range anchors {
		out = append(out, kotorun.AnchorSessions(a)...)
	}
	return out
}
