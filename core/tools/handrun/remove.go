package main

import (
	"context"
	"path"
	"strings"
)

// removal is what came of removing the session.
type removal struct {
	clean bool // nothing of this run's is left in niwa
	fault fault
}

const stillInUse fault = "a program was still using the session's instance when the wait for it ended"

// remove stops and removes this run's session, and no other: before each verb
// it reads the session back from niwa and goes on only when the id and the
// name both match. A cleanup refused only because a program still uses the
// instance is tried again for a while; nothing else is.
func (h *hand) remove(ctx context.Context) removal {
	if !h.dispatched {
		return removal{clean: true, fault: "not tried: no session was started"}
	}
	if h.session.id == "" {
		switch found, none := h.find(ctx); {
		case found:
		case h.unnamed:
			h.say("Claude Code may still be running the session niwa started, and niwa can't stop it: end it by hand")
			return removal{fault: "niwa started the session but couldn't say which it is, so this run couldn't remove it"}
		case none && h.refused:
			return removal{fault: "niwa refused to start the session and lists none of its name, so there was nothing to remove"}
		case none:
			return removal{fault: "niwa lists no session of the name it was asked to start, so none was removed"}
		case h.refused:
			return removal{fault: "niwa refused to start the session, but its list doesn't settle whether one of its name is running"}
		default:
			return removal{fault: "niwa's list doesn't settle which session it started, if any, so none was removed"}
		}
	}
	id := h.session.id
	h.say("removing session %s", id)

	if listed, err := h.confirmed(ctx); err != nil {
		return h.leave(ctx, "niwa's list of sessions couldn't be read, so nothing was stopped", refusal{}, false)
	} else if !listed {
		return h.leave(ctx, "niwa doesn't list a session with both the id and the name this run started, so nothing was stopped", refusal{}, false)
	}
	stopped, why, err := h.niwa.act(ctx, h.root, "stop", id)
	if err != nil || !stopped && why.Reason == "" {
		return h.leave(ctx, "niwa didn't answer that it stopped the session", refusal{}, false)
	}
	if !stopped {
		return h.leave(ctx, "niwa refused to stop the session", why, false)
	}

	giveUp := h.clock.Now().Add(h.lim.retryFor)
	waited := false
	var before refusal // of the last cleanup
	for {
		if listed, err := h.confirmed(ctx); err != nil {
			return h.leave(ctx, "niwa's list of sessions couldn't be read, so nothing was removed", refusal{}, true)
		} else if !listed {
			return h.leave(ctx, "niwa no longer lists a session with both the id and the name this run started, so nothing more was tried", refusal{}, true)
		}
		// Reading the list can itself have taken what was left of the wait.
		if waited && !h.clock.Now().Before(giveUp) {
			return h.leave(ctx, stillInUse, before, true)
		}
		done, why, err := h.niwa.act(ctx, h.root, "cleanup", id)
		if err != nil || !done && why.Reason == "" {
			return h.leave(ctx, "niwa didn't answer that it removed the session", refusal{}, true)
		}
		if done {
			break
		}
		if !why.onlyInUse() {
			return h.leave(ctx, "niwa refused to remove the session", why, true)
		}
		if !h.clock.Now().Add(h.lim.retryEvery).Before(giveUp) {
			return h.leave(ctx, stillInUse, why, true)
		}
		before = why
		if !waited {
			waited = true
			h.notes = append(h.notes, "The removal had to wait for a program that was still using the session's instance.")
			h.say("a program is still using the session's instance (%s): trying again for up to %s", programs(why), h.lim.retryFor)
		}
		if h.clock.Sleep(ctx, h.lim.retryEvery) != nil {
			return h.leave(ctx, "the removal didn't finish in the time kept for it", why, true)
		}
	}
	h.say("niwa removed session %s", id)
	if h.core == nil && h.startCore(ctx) != nil {
		return removal{clean: true, fault: "niwa removed the session, but bunki-core wasn't running to show its list"}
	}
	return removal{clean: true, fault: h.until(ctx, h.lim.drop, "bunki's list still holds the session niwa removed", func() (bool, fault) {
		e, err := h.entry(ctx)
		return err == nil && e == nil, ""
	})}
}

// find looks up the session of a dispatch that gave no id, by the name it was
// given. Only a single match is taken. none means the last list niwa gave
// could be read and held no session of the name.
func (h *hand) find(ctx context.Context) (found, none bool) {
	end := h.clock.Now().Add(h.lim.lookupIn)
	for {
		rows, err := h.niwa.sessions(ctx, h.root)
		var match []row
		for _, r := range rows {
			if listedAs(h.name, r.Session.SessionName) {
				match = append(match, r)
			}
		}
		if len(match) == 1 && idForm.MatchString(match[0].Session.SessionID) {
			s := match[0].Session
			h.session = session{task: s.DispatchID, id: s.SessionID, path: s.InstancePath}
			if h.session.task == "" {
				h.session.task = s.SessionID
			}
			return true, false
		}
		if len(match) > 1 || !h.clock.Now().Before(end) || h.clock.Sleep(ctx, h.lim.lookupEvery) != nil {
			switch {
			case len(match) > 1:
				h.say("niwa lists more than one session named after %s, so none was touched", h.name)
			case err != nil:
				h.say("niwa's list of sessions can't be read, so a session named after %s may be running", h.name)
			case len(match) == 1:
				h.say("niwa lists a session named after %s with no id it can be removed by, so it may be running", h.name)
				return false, false
			default:
				none = true
				h.say("niwa lists no session named after %s", h.name)
				if h.refused {
					return false, true // remove says what niwa's answer means
				}
				h.say("one may still be running without being listed")
			}
			if h.unnamed {
				return false, none // and here, that niwa can't stop it
			}
			h.say("look for that name in niwa sessions, and remove the session by its id: niwa stop -- <id>, then niwa cleanup -- <id>")
			return false, none
		}
	}
}

// confirmed reports whether niwa lists exactly one session under this run's
// id, and lists it under the name this run gave. A list that can't be read is
// read again for a while, since giving up on it leaves the session running; an
// error means it never could be, which says nothing about the session.
func (h *hand) confirmed(ctx context.Context) (bool, error) {
	end := h.clock.Now().Add(h.lim.lookupIn)
	rows, err := h.niwa.sessions(ctx, h.root)
	for err != nil {
		if !h.clock.Now().Before(end) || h.clock.Sleep(ctx, h.lim.lookupEvery) != nil {
			return false, err
		}
		rows, err = h.niwa.sessions(ctx, h.root)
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

// leave gives up on the removal and tells the caller what is left to do. It
// names the plain commands only: niwa's option that lets unpushed work go, and
// its advice to end a process, are for a person to weigh.
func (h *hand) leave(ctx context.Context, why fault, r refusal, stopped bool) removal {
	if ctx.Err() != nil {
		why = "the removal didn't finish in the time kept for it"
	}
	// Not "wasn't removed": niwa may have removed it and not got to say so.
	h.say("couldn't confirm that session %s was removed: %s", h.session.id, why)
	if words := r.reasons(); len(words) > 0 {
		h.say("in the way, in niwa's words: %s", strings.Join(words, ", "))
	}
	if using := programs(r); using != "" {
		h.say("still using its instance: %s", using)
	}
	if !stopped {
		h.say("in its workspace, run: niwa stop -- %s", h.session.id)
	}
	h.say("once nothing is in the way, run this in its workspace: niwa cleanup -- %s", h.session.id)
	return removal{fault: why}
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
