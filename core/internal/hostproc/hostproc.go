// Package hostproc runs the processes of the session manager's sessions through
// core/internal/child. It turns a launch as niwa composed it into child's own,
// and child's events into the manager's.
//
// It asks niwa nothing: the manager alone calls niwa's library. And it adds
// nothing to a launch, so what a session may be given is settled by whoever
// made the launch's environment (Env) and by child's own check.
package hostproc

import (
	"context"
	"errors"
	"fmt"

	"github.com/tsukumogami/bunki/core/internal/child"
	"github.com/tsukumogami/bunki/core/internal/hostlib"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/sessions"
)

// Processes is the sessions.Processes that starts real processes.
type Processes struct {
	// Own is what no session may be given.
	Own child.Own
	// Claude is the absolute path of the claude on bunki's own search path, or
	// empty when there is none. It's used only to confirm a process that an
	// earlier bunki left and whose own program nothing names.
	Claude string
}

var _ sessions.Processes = Processes{}

// Start starts the process of session id. See sessions.Processes.
func (p Processes) Start(ctx context.Context, l hostlib.Launch, id hostlib.SessionID, answer child.Answerer) (sessions.Process, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	session, err := niwarun.NewSessionID(string(id))
	if err != nil {
		return nil, fmt.Errorf("start the session: %w", err)
	}
	program, err := child.NewProgram(l.Program)
	if err != nil {
		return nil, fmt.Errorf("start the session: %w", err)
	}
	c, err := child.Start(child.Launch{Folder: l.Dir, Program: program, Args: l.Args, Env: l.Env}, session, p.Own, answer)
	if err != nil {
		return nil, err
	}
	r := &process{Child: c, program: l.Program, events: make(chan sessions.Event)}
	go r.passOn()
	return r, nil
}

// EndOrphan ends a process an earlier bunki left. See sessions.Processes.
func (p Processes) EndOrphan(ctx context.Context, live hostlib.LiveProcess, id hostlib.SessionID) error {
	session, err := niwarun.NewSessionID(string(id))
	if err != nil {
		return err
	}
	path := live.Program
	if path == "" {
		path = p.Claude
	}
	// With no program at all, child still answers for a process that has gone,
	// and confirms none that hasn't.
	var program child.Program
	if path != "" {
		if program, err = child.NewProgram(path); err != nil {
			return err
		}
	}
	return child.EndOrphan(ctx, child.Leftover{PID: live.PID, Started: live.Started, Program: program, Session: session})
}

// process is a child.Child as the manager knows it.
type process struct {
	child.Child
	program string
	events  chan sessions.Event
}

func (p *process) Live() hostlib.LiveProcess {
	pid, started := p.Process()
	return hostlib.LiveProcess{PID: pid, Started: started, Program: p.program}
}

func (p *process) Events() <-chan sessions.Event { return p.events }

// passOn hands child's events to the manager until the last one. The manager
// hears of a request through its Answerer, so that event is left out.
func (p *process) passOn() {
	defer close(p.events)
	for e := range p.Child.Events() {
		switch e.Kind {
		case child.TurnStarted:
			p.events <- sessions.Event{Kind: sessions.TurnStarted, Turn: e.Turn}
		case child.TurnEnded:
			p.events <- sessions.Event{Kind: sessions.TurnEnded, Turn: e.Turn, Raised: e.Raised}
		case child.Exited:
			p.events <- sessions.Event{Kind: sessions.Exited, Why: why(e), Unsent: e.Unsent, Unsure: e.Unsure}
		case child.Requested:
		}
	}
}

// why is the reason of an exit as the log may hold it. child's own reason can be
// an error Claude Code printed, which could quote the conversation, so only
// bunki's own words are taken from it.
func why(e child.Event) string {
	if e.Reason == child.ReasonUnreadable {
		return e.Reason
	}
	return e.Status
}

// ErrCredential is Env's when it's given no credential to look for.
var ErrCredential = errors.New("the API's credential must be given, to keep it out of the session's environment")
