package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// removal is what came of removing the session. It decides nothing about the
// steps: the record and the output say it, and the run passes without it.
type removal struct {
	clean bool // nothing of this run's is left in niwa
	fault fault
	words []string // niwa's reason words, when it refused
}

// recorded is the removal as the record's own line says it. The record is
// public, so of niwa's answer it holds the reason words alone, and this
// package's own sentence when there are none. name is what the session was
// dispatched as, for whoever looks for one that was left.
// scripts/check-window-record.sh takes these forms and no other.
func (r removal) recorded(name string) string {
	switch {
	case r.clean && r.fault == "":
		return "removed"
	case r.clean:
		return fmt.Sprintf("removed (%s)", r.fault)
	case len(r.words) > 0:
		return fmt.Sprintf("not removed, session %s (%s)", name, strings.Join(r.words, ", "))
	}
	return fmt.Sprintf("not removed, session %s (%s)", name, r.fault)
}

const (
	stillInUse     fault = "a program was still using the session's instance when the wait for it ended"
	stillUnchecked fault = "the workspace's check before a removal still kept the session when the wait for it ended"
	listUnseen     fault = "niwa removed the session, but bunki-core wasn't running to show its list"
)

// removalEnd is when the removal is cut off: early enough for bunki-core's last
// stop to be inside the run's limit too.
func (h *hand) removalEnd() time.Time { return h.from.Add(h.lim.total - h.lim.coreStop) }

// remove stops and removes this run's session, and no other: niwa stop and
// niwa cleanup get only the id this run's own dispatch returned, and with none
// neither runs. Before each it reads the session back from niwa and goes on
// only when the id and the name both match. A cleanup refused only because a
// program still uses the instance, or because the workspace's own check before a
// removal keeps it, is tried again for a while; nothing else is. Each try has
// niwa and that check look afresh, so nothing goes that niwa would keep.
// That niwa answers it removed the session isn't enough: gone looks. All this
// is niwa called directly, so it says nothing about bunki's own removal, and
// what comes of it doesn't decide whether the run passes. bunki-core is never
// started here, so with none running at the end bunki's list isn't looked at.
func (h *hand) remove(ctx context.Context) removal {
	if !h.dispatched {
		return removal{clean: true, fault: "not tried: no session was started"}
	}
	if h.session.id == "" {
		return h.nameless()
	}
	id := h.session.id
	h.say("removing session %s", id)
	sure := h.takeBack(ctx)
	h.countNext(ctx) // while a bunki-core still runs to show the conversation
	if !sure {
		// Running on, it could send that message once the session is stopped,
		// and niwa would wake the session for it.
		h.say("this run's bunki-core is stopped before the session is")
		h.notes = append(h.notes, "bunki may still have held a message for the session, so this run's bunki-core was stopped before the session was.")
		h.stopCore()
	}

	if listed, err := h.confirmed(ctx); err != nil {
		return h.leave(ctx, unlisted(err, "nothing was stopped"), refusal{}, false)
	} else if !listed {
		return h.leave(ctx, "niwa doesn't list a session with both the id and the name this run started, so nothing was stopped", refusal{}, false)
	}
	stopped, why, err := h.end(ctx, "stop", stopCommand(id))
	if err != nil || !stopped && why.Reason == "" {
		return h.leave(ctx, "niwa didn't answer that it stopped the session", refusal{}, false)
	}
	if !stopped {
		return h.leave(ctx, "niwa refused to stop the session", why, false)
	}

	// Only another try has to begin before giveUp. The first is always made.
	giveUp := h.clock.Now().Add(h.lim.retryFor)
	if last := h.removalEnd().Add(-h.lim.afterRetries); last.Before(giveUp) {
		giveUp = last
	}
	waited := false
	var before refusal // of the last cleanup
	var over fault     // what that one was still waiting for
	for {
		if listed, err := h.confirmed(ctx); err != nil {
			return h.leave(ctx, unlisted(err, "nothing was removed"), refusal{}, true)
		} else if !listed {
			return h.leave(ctx, "niwa no longer lists a session with both the id and the name this run started, so nothing more was tried", refusal{}, true)
		}
		// Reading the list can itself have taken what was left of the wait.
		if waited && !h.clock.Now().Before(giveUp) {
			return h.leave(ctx, over, before, true)
		}
		done, why, err := h.end(ctx, "cleanup", cleanupCommand(id))
		if err != nil || !done && why.Reason == "" {
			return h.leave(ctx, "niwa didn't answer that it removed the session", refusal{}, true)
		}
		if done {
			break
		}
		if why.Reason == cleanupIncomplete {
			return h.leave(ctx, h.incomplete(), why, true)
		}
		passes, inUse := why.passes()
		if !passes || !h.lim.repeat {
			return h.leave(ctx, "niwa refused to remove the session", why, true)
		}
		over = stillUnchecked
		note := "The removal had to wait for the workspace's own check before a removal."
		what := "the workspace's check before a removal kept the session"
		if inUse {
			over = stillInUse
			note = "The removal had to wait for a program that was still using the session's instance."
			what = "a program is still using the session's instance"
			if using := programs(why); using != "" {
				what += " (" + using + ")"
			}
		}
		if !h.clock.Now().Add(h.lim.retryEvery).Before(giveUp) {
			return h.leave(ctx, over, why, true)
		}
		before, waited = why, true
		if !slices.Contains(h.notes, note) { // once for each thing waited for
			h.notes = append(h.notes, note)
			h.say("%s: trying again for up to %s", what, giveUp.Sub(h.clock.Now()).Truncate(time.Second))
		}
		if h.clock.Sleep(ctx, h.lim.retryEvery) != nil {
			return h.leave(ctx, "the removal didn't finish in the time kept for it", why, true)
		}
	}
	h.say("niwa answered that it removed session %s", id)
	return h.gone(ctx)
}

// gone looks for what niwa answered it had removed: the session's id in niwa's
// own list, under whatever name, and the folder niwa named when it started the
// session. niwa answers only once it has deleted the folder and then the record
// its list is made from, so neither look waits for one that lags. Only a list
// that can't be read is read again. What still shows, or couldn't be looked
// for, may be left. Then bunki's list has to drop the session, which it can do
// a little later.
//
// All of it shares h.lim.drop, so that with the last cleanup, which took up to
// 20 seconds, it fits in h.lim.afterRetries.
func (h *hand) gone(ctx context.Context) removal {
	end := h.clock.Now().Add(h.lim.drop)
	var wrong []string
	rows, err := h.rows(ctx)
	switch {
	case errors.Is(err, errRefused):
		wrong = append(wrong, "it refused to list its sessions after that")
	case err != nil:
		wrong = append(wrong, "its list of sessions couldn't be read after that")
	case slices.ContainsFunc(rows, func(r row) bool { return r.Session.SessionID == h.session.id }):
		wrong = append(wrong, "its list still holds the session's id")
	default:
		h.say("niwa's list no longer holds the session's id")
	}
	if !filepath.IsAbs(h.session.path) {
		wrong = append(wrong, "it had named no absolute path for the session's folder, so that wasn't looked for")
	} else if _, err := os.Lstat(h.session.path); err == nil {
		wrong = append(wrong, "the folder it had named for the session is still there")
	} else if !errors.Is(err, fs.ErrNotExist) {
		wrong = append(wrong, "the folder it had named for the session couldn't be looked up")
	} else {
		h.say("the folder niwa had named for the session is gone")
	}
	if len(wrong) > 0 {
		return h.left(fault("niwa answered that it removed the session, but "+strings.Join(wrong, ", and ")), refusal{}, true)
	}
	if h.core == nil {
		// It isn't started again for this: it would send what it still holds,
		// and nothing may be sent once the session was stopped.
		return removal{clean: true, fault: listUnseen}
	}
	return removal{clean: true, fault: h.until(ctx, end.Sub(h.clock.Now()), "bunki's list still holds the session niwa removed", func() (bool, fault) {
		e, err := h.entry(ctx)
		return err == nil && e == nil, ""
	})}
}

// end runs c, the stop or the cleanup, as act does, and prints what niwa said
// when it didn't carry it out.
func (h *hand) end(ctx context.Context, verb string, c command) (bool, refusal, error) {
	var said tail
	n := h.niwa
	n.stderr = &said
	done, why, err := n.act(ctx, h.root, c)
	if !done {
		h.quote(verb, why.details, said.kept)
	}
	return done, why, err
}

// incomplete is the fault of a cleanup that began and didn't finish. That the
// session's folder is gone is said only once it was looked for, under the path
// niwa gave when it started the session, and wasn't there.
func (h *hand) incomplete() fault {
	if filepath.IsAbs(h.session.path) {
		if _, err := os.Lstat(h.session.path); errors.Is(err, fs.ErrNotExist) {
			return "niwa removed the session's folder but couldn't finish the removal"
		}
	}
	return "niwa couldn't finish removing the session"
}

// nameless is the removal after a dispatch that gave no id. A name alone
// doesn't say that a session is this run's, so nothing is stopped or removed,
// and what to look for is said instead.
func (h *hand) nameless() removal {
	h.say("niwa gave no session id, so this run stops and removes nothing")
	if h.refused {
		h.say("there should be no session: niwa answered that it started none")
	} else {
		h.say("a session may be left")
	}
	h.say("look in niwa sessions for a name that starts with %s, and remove that session by its id, in its workspace: niwa stop -- <id>, then niwa cleanup -- <id>",
		listedStart(h.name))
	if h.unnamed {
		h.say("if it isn't listed, Claude Code may still be running it where niwa can't stop it: end it by hand")
	}
	switch {
	case h.refused:
		return removal{fault: "niwa refused to start the session, so there was none to remove"}
	case h.unnamed:
		return removal{fault: "niwa started the session but couldn't say which it is, so this run couldn't remove it"}
	}
	return removal{fault: "niwa gave no id for the session, so none was removed and one may be left"}
}

// unlisted is why the removal stops when niwa's list didn't come, and so what
// wasn't done.
func unlisted(err error, undone string) fault {
	if errors.Is(err, errRefused) {
		return fault("niwa refused to list its sessions, so " + undone)
	}
	return fault("niwa's list of sessions couldn't be read, so " + undone)
}

// rows is niwa's list of sessions. One that can't be read is read again for a
// while, since giving up on it can leave the session running; an error means it
// never could be, or that niwa refused, which isn't asked again. Neither says
// anything about the session.
func (h *hand) rows(ctx context.Context) ([]row, error) {
	end := h.clock.Now().Add(h.lim.lookupIn)
	rows, err := h.niwa.sessions(ctx, h.root)
	for err != nil {
		if errors.Is(err, errRefused) || !h.clock.Now().Before(end) || h.clock.Sleep(ctx, h.lim.lookupEvery) != nil {
			return nil, err
		}
		rows, err = h.niwa.sessions(ctx, h.root)
	}
	return rows, nil
}

// confirmed reports whether niwa lists exactly one session under this run's
// id, and lists it under the name this run gave. An error is rows' own.
func (h *hand) confirmed(ctx context.Context) (bool, error) {
	rows, err := h.rows(ctx)
	if err != nil {
		return false, err
	}
	found, named := 0, 0
	for _, r := range rows {
		if r.Session.SessionID == h.session.id {
			found++
			if listedAs(h.name, r.Session.SessionName) {
				named++
			}
		}
	}
	return found == 1 && named == 1, nil
}

// leave gives up on the removal, over its time when that is over, since what
// was going on then was cut off.
func (h *hand) leave(ctx context.Context, why fault, r refusal, stopped bool) removal {
	if ctx.Err() != nil {
		why = "the removal didn't finish in the time kept for it"
	}
	return h.left(why, r, stopped)
}

// left tells the caller what may be left and what to do about it. It names the
// plain commands only: niwa's option that lets unpushed work go, and its advice
// to end a process, are for a person to weigh. They can show in what quote has
// printed, which says that they're niwa's words.
func (h *hand) left(why fault, r refusal, stopped bool) removal {
	// Not "wasn't removed": niwa may have removed it and not got to say so.
	h.say("couldn't confirm that session %s was removed: %s", h.session.id, why)
	words := r.reasons()
	if len(words) > 0 {
		h.say("in the way, in niwa's words: %s", strings.Join(words, ", "))
	}
	if using := programs(r); using != "" {
		h.say("still using its instance: %s", using)
	}
	if !stopped {
		h.say("in its workspace, run: niwa stop -- %s", h.session.id)
	}
	h.say("once nothing is in the way, run this in its workspace: niwa cleanup -- %s", h.session.id)
	return removal{fault: why, words: words}
}

// programs names the programs a refusal lists, without their arguments.
func programs(r refusal) string {
	var names []string
	for _, b := range r.Blockers {
		for _, p := range b.Processes {
			name := "a program niwa doesn't name"
			if words := strings.Fields(p.Command); len(words) > 0 {
				if base := path.Base(words[0]); programForm.MatchString(base) {
					name = base
				}
			}
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}
