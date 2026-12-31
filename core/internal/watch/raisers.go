package watch

import (
	"cmp"
	"context"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/lineage"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/waits"
)

// raiserOf names a raiser: the top of the tree that owns its need, by the page's
// id, and koto's name for the session. That name never leaves the Loop. An entry
// has the one the page may show.
type raiserOf struct {
	top  string
	name kotorun.SessionName
}

// raiser is a session that raised a need, whose wait is read by its name.
type raiser struct {
	raiserOf

	wait     reading
	answered bool
	answer   waits.Answer

	// old is the koto that was too old to read a wait by name, and tooOld is set
	// while no other has taken its place.
	tooOld bool
	old    fs.FileInfo

	// log is the session's koto log as the last look found it, once looked is
	// set.
	looked bool
	log    fs.FileInfo

	// rests is set while its session is listed and marked Unknown, and once koto
	// answered also while a held stop's own wait may turn out to be the same one.
	// What koto answered stands then, and no read starts.
	rests bool
}

// sign has r's wait read again. Whatever asks for it, a raiser goes after the
// stopped sessions, unless it has waited for its turn (startReads). While no read may start, one under way
// isn't let go of: another follows it once one may.
func (r *raiser) sign() {
	if r.rests {
		r.wait.due, r.wait.tries, r.wait.next = true, 0, time.Time{}
		return
	}
	r.wait.sign()
	r.wait.first = false
}

// refresh has r's wait read for a person who asked, in the same place as sign.
func (r *raiser) refresh() {
	r.wait.refresh()
	r.wait.first = false
}

// followRaisers brings the raisers in line with the needs, the marks and the
// waits. It starts no read. The Loop's lock is held.
func (l *Loop) followRaisers() {
	k := &l.koto
	stands := map[raiserOf]bool{}
	for _, trees := range k.needs.placed {
		listed, raisers := map[string][]pagedata.Need{}, map[string][]kotorun.SessionName{}
		for _, tree := range trees {
			if t := k.needs.trees[tree.Top]; t != nil {
				shows := t.shows()
				raisers[tree.Top] = shows.Raisers
				for _, need := range shows.Needs {
					need.RaisedBy.TaskID = needs.RaiserTask(need.RaisedBy.Name, l.known.tasks)
					listed[tree.Top] = append(listed[tree.Top], need)
				}
			}
		}
		owners := lineage.Owners(trees, listed)
		for _, tree := range trees {
			for _, need := range listed[tree.Top] {
				if owners[need.Identity] != tree.Top {
					continue
				}
				byName, by := l.byName(tree, need.RaisedBy), need.RaisedBy.TaskID
				// A look that failed says nothing of the session, so a raiser that's
				// there stays until a look says how the session is.
				unknown := by != "" && l.statuses[by].mark.Mark == pagedata.MarkUnknown
				for _, name := range raisers[tree.Top] {
					of := raiserOf{tree.Top, name}
					r := k.raisers[of]
					if name.Arg() != need.RaisedBy.Name || !byName && (!unknown || r == nil) {
						continue
					}
					stands[of] = true
					if r != nil {
						r.rests = unknown || r.answered && l.heldBack(tree, need.RaisedBy)
					}
				}
			}
		}
	}
	for of := range stands {
		if k.raisers[of] == nil {
			k.raisers[of] = &raiser{raiserOf: of, wait: reading{due: true}}
		}
	}
	for of, r := range k.raisers {
		if !stands[of] {
			r.wait.drop()
			delete(k.raisers, of)
		}
	}
}

// byName says whether the wait of by, who raised a need tree owns, is read by
// koto's name for it. It isn't for a listed session that can't be running, nor for
// one that's stopped in the same tree while its own wait is, or may yet turn out
// to be, of that very koto session. The page's raiserSource in ui/src/waits.ts has
// the same rule, and draws what the entries say, so while a stop is held it goes by
// the mark and the wait the session's entry still has. The Loop's lock is held.
func (l *Loop) byName(tree lineage.Tree, by pagedata.NeedRaiser) bool {
	if by.TaskID == "" {
		return true
	}
	mark := l.statuses[by.TaskID].mark.Mark
	switch mark {
	case "", pagedata.MarkNotRunning, pagedata.MarkUnknown, pagedata.MarkGone:
		return false
	}
	h := l.held(by.TaskID)
	if h != nil && h.marked {
		h = nil // The entry has the marker's mark.
	}
	if h != nil {
		mark = h.before.Mark
	}
	if !waits.Stopped(mark) || !slices.Contains(tree.Members, by.TaskID) {
		return true
	}
	if h != nil {
		own := h.before.WaitAnswer
		return own != nil && (own.Status != pagedata.WaitOK || own.Session == nil || *own.Session != by.Name)
	}
	return !l.mayCover(l.koto.stops[by.TaskID], by.Name)
}

// mayCover says whether the own wait of a stop is, or may yet turn out to be, of
// the koto session called name. The Loop's lock is held.
func (l *Loop) mayCover(s *stop, name string) bool {
	if s == nil || !s.named || l.koto.tooOld || s.wait.failed {
		return false // Its own wait can't be read.
	}
	return !s.answered || s.answer.Status() == pagedata.WaitOK && s.answer.Session() == name
}

// heldBack says whether by's entry still says Working though its stop is held, in
// the tree that owns its need, and its own wait may be the one its name would give.
// That wait is read for the stop, and shows with it. The Loop's lock is held.
func (l *Loop) heldBack(tree lineage.Tree, by pagedata.NeedRaiser) bool {
	h := l.held(by.TaskID)
	return h != nil && !h.marked && !waits.Stopped(h.before.Mark) && slices.Contains(tree.Members, by.TaskID) &&
		l.mayCover(l.koto.stops[by.TaskID], by.Name)
}

// askRaisers finds the signs that come with time, and says whether a read ran out
// of it. The Loop's lock is held.
func (l *Loop) askRaisers(now time.Time) (changed bool) {
	k := &l.koto
	for _, r := range k.raisers {
		if r.wait.run != nil && now.Sub(r.wait.run.at) >= limit {
			r.wait.drop()
			r.wait.took(now, false)
			changed = true
		}
		if r.answered && r.wait.moved(r.answer, k, now) {
			r.sign()
		}
	}
	return changed
}

// owedRaisers are the reads owed to raisers of needs some window shows, those that
// were read longest ago first. The Loop's lock is held.
func (l *Loop) owedRaisers(now time.Time) []owed {
	k := &l.koto
	var order []*raiser
	for _, r := range k.raisers {
		if r.wait.waits(now, k.needs.trees[r.top].shown && !r.tooOld && !r.rests) {
			order = append(order, r)
		}
	}
	slices.SortFunc(order, func(a, b *raiser) int {
		return cmp.Or(a.wait.ended.Compare(b.wait.ended), strings.Compare(a.name.Arg(), b.name.Arg()), strings.Compare(a.top, b.top))
	})
	out := make([]owed, len(order))
	for i, r := range order {
		out[i] = owed{reading: &r.wait, start: func() { l.readRaiser(r) }}
	}
	return out
}

func (l *Loop) readRaiser(r *raiser) {
	koto := l.koto.Koto
	l.startRead(&r.wait, waitRead, koto.WaitSlots, func(ctx context.Context) func() bool {
		program := koto.program()
		answer := waits.RunByName(ctx, koto.Waits, r.name)
		return func() bool {
			if answer.Status() == pagedata.WaitUnreadable {
				return false
			}
			// This koto may still be new enough to read the others' waits, so
			// l.koto.tooOld stays as it is.
			r.tooOld, r.old = answer.Status() == pagedata.WaitUpdateKoto, program
			r.wait.due = r.wait.due || r.tooOld // For when koto is another file.
			r.answered, r.answer = true, answer
			return true
		}
	})
}

// putRaisers puts an entry in put for each raiser whose wait was read. The Loop's
// lock is held.
func (l *Loop) putRaisers(put map[store.Key]store.Value) {
	late := l.kotoLate()
	for _, r := range l.koto.raisers {
		e := store.Raiser{Wait: pagedata.WaitDoc{Status: pagedata.WaitUnreadable}}
		switch {
		case late || r.wait.failed:
		case r.answered:
			e.Wait = r.answer.Doc(l.known.tasks)
		default:
			continue
		}
		put[store.RaiserKey(r.top, r.name.Arg())] = e
	}
}

// raiserLook is a raiser's log to look at, and then what was found. tooOld says
// that the koto on the search path is wanted too.
type raiserLook struct {
	raiser       *raiser
	name         string
	tooOld       bool
	log, program fs.FileInfo
}

// raiserLooks are the looks to take for the raisers. The Loop's lock is held.
func (l *Loop) raiserLooks() []raiserLook {
	looks := make([]raiserLook, 0, len(l.koto.raisers))
	for _, r := range l.koto.raisers {
		looks = append(looks, raiserLook{raiser: r, name: r.name.Arg(), tooOld: r.tooOld})
	}
	return looks
}

// lookRaisers takes looks. No file is opened.
func (l *Loop) lookRaisers(looks []raiserLook, koto Koto) {
	for i := range looks {
		look := &looks[i]
		if koto.Home != "" {
			look.log = l.regular(koto.logFile(look.name))
		}
		if look.tooOld {
			look.program = koto.program()
		}
	}
}

// logFile is the log of a koto session, whose name has koto's form for one.
func (k Koto) logFile(name string) string {
	return filepath.Join(k.session(name), "koto-"+name+".state.jsonl")
}

// found takes in a look: a log that moved is a sign, as it is for a stop.
func (r *raiser) found(look raiserLook) {
	if r.looked && !same(r.log, look.log) || !r.looked && r.wait.news(look.log) {
		r.sign()
	}
	r.looked, r.log = true, look.log
	if look.tooOld && !same(look.program, r.old) {
		r.tooOld = false
	}
}
