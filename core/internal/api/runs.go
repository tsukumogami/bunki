package api

import (
	"context"
	"sync"
	"time"
)

// RunGrace is how long StopRuns lets a task start's dispatch or a send's
// retask, from the page or from the held-message loop, go on once bunki-core
// is told to stop, before it cancels the run and niwarun kills niwa's
// process group. A make or a retry gets MakeGrace instead. ShutdownLimit,
// bunki-core's own limit, is longer, and the desktop app's STOP_TIMEOUT_MS in
// desktop/src/main/core.ts longer again, each counting on niwarun.KillWait
// for the kill; change them together, with stopTimeout in
// core/cmd/bunki-core/e2e_test.go. All of them together fit inside the 5
// seconds a quit has to end every bunki process, which is what sets this one:
// a dispatch with --detach or a retask normally answers well inside it, and
// nothing is lost to a run it cuts off, since a send cut off is kept as a
// returned held message and a start answers unreadable.
const RunGrace = 2 * time.Second

// MakeGrace is the longest a make or a retry gets between SIGTERM and
// SIGKILL, when it passes its time limit or bunki-core is told to stop. On
// SIGTERM niwa stops its clones and takes back what the run made, and ends by
// itself 10 seconds after the signal if that isn't done, so this is a little
// longer. SIGKILL goes sooner once niwa's output ends, so a niwa that is
// quick, or doesn't clean up, costs no wait.
const MakeGrace = 11 * time.Second

// MakeShutdownLimit is what ShutdownLimit is, for a stop with a make or a
// retry in flight: MakeGrace, niwarun.KillWait and half a second for the
// record. bunki-core prints CleaningLine at the start of such a stop, and
// only then does the desktop app wait this long (MAKE_STOP_TIMEOUT_MS in
// desktop/src/main/core.ts); change them together.
const MakeShutdownLimit = 12 * time.Second

// CleaningLine is what bunki-core prints on its standard output when it's
// told to stop, or its server fails, while a make or a retry runs. The desktop
// app waits for this exact line (CLEANING_LINE in desktop/src/main/core.ts).
const CleaningLine = "bunki-core: waiting for niwa to clean up"

// ShutdownLimit is the longest bunki-core takes to stop once told to. The
// HTTP server drains and, alongside it, StopRuns gives a task start or a send
// in flight RunGrace to finish, then niwarun.KillWait for niwarun to kill
// what's left and half a second for the answer to be recorded. A stop with a
// make or a retry in flight may take MakeShutdownLimit instead: niwa's
// process group is told to end at the same moment, with SIGTERM, then SIGKILL
// at most MakeGrace later, sooner once niwa's output ends. The run then waits
// for niwa itself, which SIGKILL has ended, and at most niwarun.KillWait more
// for the output, and the make's record is written back as cut off before the
// data directory is closed. A feed ends as the stop begins, and with it a write
// to a reader that takes nothing, so the drain waits for none. It's a budget:
// core/cmd/bunki-core/main.go bounds three parts of a stop with it: the server's
// drain, the end of the sessions bunki runs itself, and the wait for the reads,
// which are those of the task list and lineage and the watch loop's of koto's
// waits and modes. The end-to-end test and the sentinel check the whole stop
// against it. The desktop app waits longer than this for bunki-core to exit
// before killing it (STOP_TIMEOUT_MS in desktop/src/main/core.ts, copied as
// stopTimeout in core/cmd/bunki-core/e2e_test.go), and all of it fits inside
// the 5 seconds a quit has to end every bunki process; change them together.
const ShutdownLimit = 3 * time.Second

// runs tracks the niwa runs that start a task or send a message, a held
// message's delivery among them (see BeginRun). They run
// apart from the request that asked for them, so a page that goes away
// doesn't cut one short, but not apart from bunki-core: every one runs under
// one context that StopRuns cancels once the grace period is over. Each run
// keeps its own time limit from niwarun while bunki-core is up.
type runs struct {
	mu       sync.Mutex
	ctx      context.Context
	cancel   context.CancelFunc
	n        int
	stopping bool
	// idle is made by stop and closed when the last run ends.
	idle chan struct{}
}

// init makes the shared context on first use. The caller holds mu.
func (r *runs) init() {
	if r.ctx == nil {
		r.ctx, r.cancel = context.WithCancel(context.Background())
	}
}

// begin counts one run in and returns the context it runs under and the
// function that counts it out, which the caller calls once the run's answer
// is recorded. It returns false once bunki-core is stopping: no new run
// starts then.
func (r *runs) begin() (context.Context, func(), bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.init()
	if r.stopping {
		return nil, nil, false
	}
	r.n++
	var once sync.Once
	return r.ctx, func() { once.Do(r.end) }, true
}

// BeginRun counts in a niwa run that runs apart from any request, such as
// the retask the held-message loop sends, so that StopRuns treats it as it
// treats a send from the page: it returns the context the run runs under and
// the function that counts it out, which the caller calls once the run's
// answer is recorded. It returns false once bunki-core is stopping, and then
// the run mustn't start.
func (s *Server) BeginRun() (context.Context, func(), bool) {
	return s.runs.begin()
}

// isStopping reports whether stop has been called.
func (r *runs) isStopping() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stopping
}

func (r *runs) end() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.n--
	if r.n == 0 && r.idle != nil {
		close(r.idle)
		r.idle = nil
	}
}

// stop refuses new runs, waits up to grace for the runs in flight to end,
// then cancels those left and waits for them to end. A cancelled run ends
// within niwarun.KillWait after the kill, so stop returns at most about
// KillWait after grace.
func (r *runs) stop(grace time.Duration) {
	r.mu.Lock()
	r.init()
	r.stopping = true
	idle := make(chan struct{})
	if r.n == 0 {
		close(idle)
	} else {
		r.idle = idle
	}
	r.mu.Unlock()

	t := time.NewTimer(grace)
	defer t.Stop()
	select {
	case <-idle:
	case <-t.C:
	}
	r.cancel()
	<-idle
}

// StopRuns ends the task starts and sends in flight when bunki-core stops:
// it refuses new ones at once, gives those running up to grace to finish,
// then cancels the rest, which kills each one's niwa process group, and
// returns once every one has ended and its answer is recorded. A send cut
// off this way is handed back as a held message (see message). Alongside,
// it ends the steps, needs, content, wait and mode reads in flight, killing each one's koto,
// refuses new ones and waits for them to end. Call it once.
func (s *Server) StopRuns(grace time.Duration) {
	stepsDone := make(chan struct{})
	go func() {
		defer close(stepsDone)
		s.stepReads.stop()
	}()
	needsDone := make(chan struct{})
	go func() {
		defer close(needsDone)
		s.needReads.stop()
	}()
	waitsDone := make(chan struct{})
	go func() {
		defer close(waitsDone)
		s.waitReads.stop()
	}()
	modesDone := make(chan struct{})
	go func() {
		defer close(modesDone)
		s.modeReads.stop()
	}()
	contentsDone := make(chan struct{})
	go func() {
		defer close(contentsDone)
		s.contents.stop()
	}()
	s.runs.stop(grace)
	<-stepsDone
	<-needsDone
	<-contentsDone
	<-waitsDone
	<-modesDone
}
