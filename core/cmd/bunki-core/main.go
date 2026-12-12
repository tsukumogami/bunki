// Command bunki-core serves the bunki page on loopback. It lists the tasks
// niwa knows about, shows each one's conversation, reading what niwa and the
// harness already record, starts tasks and sends them messages through niwa,
// and makes a niwa workspace when the person asks. It writes files only
// under the data directory it's given (core/internal/appdata) and never
// starts any program but niwa, found on the absolute entries of its PATH.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/appenv"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/makes"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/tasks/listing"
	"github.com/tsukumogami/bunki/core/internal/tasks/records"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/ui"
)

// DefaultPort is the port bunki-core listens on unless told otherwise.
const DefaultPort = 7471

// ShutdownLimit is the longest bunki-core takes to stop once told to. The
// HTTP server drains and, alongside it, StopRuns gives a task start or a send
// in flight api.RunGrace to finish, then niwarun.KillWait for niwarun to kill
// what's left and half a second for the answer to be recorded. A make or
// retry in flight is told to end at the same moment: niwa gets SIGTERM, then
// SIGKILL api.RunGrace later, then niwarun.KillWait for its process group to
// end, and the make's record is written back as cut off before the data
// directory is closed. It's a budget: the context below bounds only the
// server's drain, and the end-to-end test and TestQuitEndsTheMake check the
// whole stop against it. The desktop app waits longer than this for
// bunki-core to exit before killing it (STOP_TIMEOUT_MS in
// desktop/src/main/core.ts, copied as stopTimeout in e2e_test.go), and all
// of it fits inside the 5 seconds a quit has to end every bunki process;
// change them together.
const ShutdownLimit = 3 * time.Second

func main() {
	os.Exit(serve(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// serve runs bunki-core until an interrupt or the termination signal the
// desktop app sends, and returns the exit code.
func serve(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), niwarun.EndSignals...)
	defer stop()
	return run(ctx, args, stdin, stdout, stderr)
}

// run starts the server and blocks until ctx is done or the server fails.
// With --exit-with-stdin it also stops, as on an interrupt, when stdin
// reaches end of file. It returns the process exit code.
func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("bunki-core", flag.ContinueOnError)
	flags.SetOutput(stderr)
	port := flags.Int("port", DefaultPort, "loopback port to listen on (0 picks a free one)")
	exitWithStdin := flags.Bool("exit-with-stdin", false, "stop when standard input closes, as on an interrupt; "+
		"the desktop app holds a pipe open so bunki-core never outlives it")
	dataDir := flags.String("data-dir", "", "the `dir` bunki keeps its own files in, created owner-only if missing (required)")
	var roots []string
	flags.Func("workspace-root", "show only the tasks of the niwa workspace at `dir`; repeat for more than one. "+
		"A niwa without a session listing (niwa sessions --json) needs at least one", func(v string) error {
		if v == "" {
			return errors.New("the workspace root is empty")
		}
		abs, err := filepath.Abs(v)
		if err != nil {
			return err
		}
		roots = append(roots, abs)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "bunki-core: unexpected argument %q\n", flags.Arg(0))
		return 2
	}
	if *port < 0 || *port > 65535 {
		fmt.Fprintf(stderr, "bunki-core: port %d is out of range\n", *port)
		return 2
	}

	// The watch starts before the version probe and the held messages are
	// read, so a closed stdin cancels those too.
	ctx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	if *exitWithStdin {
		go func() {
			// Whatever arrives is discarded; end of file, or a read error,
			// means whoever held the other end is gone.
			_, _ = io.Copy(io.Discard, stdin)
			cancelRun()
		}()
	}

	env, err := appenv.Resolve(appenv.Options{DataDir: *dataDir, PATH: os.Getenv("PATH")})
	if errors.Is(err, appenv.ErrNoDataDir) {
		fmt.Fprintln(stderr, "bunki-core: --data-dir is required: name the directory bunki keeps its own files in")
		return 2
	}
	if err != nil {
		fmt.Fprintf(stderr, "bunki-core: %v\n", err)
		return 2
	}
	data, err := appdata.Open(env.DataDir)
	if err != nil {
		fmt.Fprintf(stderr, "bunki-core: %v\n", err)
		return 1
	}
	defer data.Close()

	niwa := niwarun.Runner{SearchPath: env.SearchPath}
	// Whether niwa is there and new enough is checked once, before the
	// page is offered. A missing or old niwa doesn't stop bunki-core; the
	// page says what's wrong and doesn't offer to start a task.
	version := niwa.Probe(ctx)

	// Held messages are read before the page is offered: a file left in
	// sending by a crash is handed back, and one bunki can't read is left
	// as it is and reported.
	store, err := held.Load(data, func() ([]string, error) { return workspaceRoots(ctx, niwa) })
	if err != nil {
		fmt.Fprintf(stderr, "bunki-core: can't read the held messages in %s: %v\n", env.DataDir, err)
		return 1
	}

	ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		fmt.Fprintf(stderr, "bunki-core: can't listen on 127.0.0.1 port %d: %v\n", *port, err)
		return 1
	}
	addr := ln.Addr().String()

	g, err := guard.New(addr)
	if err != nil {
		ln.Close()
		fmt.Fprintf(stderr, "bunki-core: can't make the start code: %v\n", err)
		return 1
	}
	server, deliverer := newServer(g, roots, niwa, version, store)
	// A make runs under ctx, so bunki ending ends niwa's make, which gets
	// SIGTERM and then SIGKILL api.RunGrace later; Wait lets the run write
	// its record, as cut off, before the data directory is closed. The wait
	// ends ctx first, so a return on a server failure doesn't wait out a
	// make. Ending niwa takes at most api.RunGrace and niwarun.KillWait,
	// inside ShutdownLimit.
	maker := makes.New(ctx, data, niwa, api.RunGrace)
	defer func() {
		cancelRun()
		maker.Wait()
	}()
	// The kept records of makes that didn't finish are read before the
	// page is offered, and one still running when bunki ended is written
	// back as cut off; one bunki can't read is left as it is.
	if err := maker.Load(); err != nil {
		fmt.Fprintf(stderr, "bunki-core: can't read or recover the make records in %s: %v\n", env.DataDir, err)
	}
	server.SetMakes(maker)
	// Requests and task-list reads run under the run context, so a listing
	// niwa run in flight is cancelled, with its process group, the moment
	// the core is told to stop.
	srv := server.HTTPServer(ctx)

	// The delivery loop runs whether or not a page is open, and stops
	// before the data directory is closed.
	delivering, stopDelivering := context.WithCancel(ctx)
	delivered := make(chan struct{})
	go func() {
		defer close(delivered)
		deliverer.Run(delivering)
	}()
	defer func() {
		stopDelivering()
		<-delivered
	}()

	fmt.Fprintln(stdout, g.Link())

	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()

	select {
	case err := <-served:
		fmt.Fprintf(stderr, "bunki-core: %v\n", err)
		server.StopRuns(api.RunGrace)
		return 1
	case <-ctx.Done():
	}

	// The server drains while StopRuns gives a task start or a send in
	// flight up to api.RunGrace to finish, then kills what's left, so no
	// niwa run outlives bunki-core. niwa's make was told to end when ctx
	// ended, so it ends meanwhile. The drain is bounded by ShutdownLimit;
	// StopRuns and the make by RunGrace and niwarun.KillWait, which fit
	// inside it.
	runsStopped := make(chan struct{})
	go func() {
		defer close(runsStopped)
		server.StopRuns(api.RunGrace)
	}()
	shutdown, cancel := context.WithTimeout(context.Background(), ShutdownLimit)
	defer cancel()
	err = srv.Shutdown(shutdown)
	<-runsStopped
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintf(stderr, "bunki-core: shutting down: %v\n", err)
		return 1
	}
	return 0
}

// newServer wires the real sources: niwa's listing, falling back to niwa's
// session records under the named roots when niwa has no listing, the
// harness's per-process status records for each task's mark, niwa retask
// for messages, held messages kept in store, and niwa dispatch, with the
// harness's installed-plugins record, for starting tasks. It also returns
// the loop that delivers held messages; the task list and the loop share
// one Marker, so a mark is worked out the same way for both.
func newServer(g *guard.Guard, roots []string, niwa niwarun.Runner, version niwarun.Version, store *held.Store) (*api.Server, *held.Deliverer) {
	src := listing.Source{Run: niwa.Sessions, Fallback: records.Source{}}
	conv := transcript.NewSource()
	marker := marks.New(conv)
	srv := api.New(g, roots, src, conv, niwa, ui.Page())
	srv.SetMarks(marker)
	srv.SetHeld(store)
	// Without a home directory, the page leaves a new workspace's folder
	// for the person to fill.
	home, _ := os.UserHomeDir()
	srv.SetStarting(api.Starting{Niwa: niwa, Version: version, HarnessHome: conv.Home, Home: home})
	d := &held.Deliverer{
		Store: store,
		Niwa:  niwa,
		Tasks: srv.Tasks,
		Mark:  func(t tasks.Task) string { return marker.Marks([]tasks.Task{t})[0] },
		// A delivery refused because the task can't take messages any more
		// takes the message box away, as a refused send does.
		Refused: srv.NoteRefusal,
	}
	return srv, d
}

// workspaceRoots are the roots of the workspaces niwa lists now.
func workspaceRoots(ctx context.Context, niwa niwarun.Runner) ([]string, error) {
	ws, err := niwa.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	roots := make([]string, 0, len(ws))
	for _, w := range ws {
		roots = append(roots, w.Root)
	}
	return roots, nil
}
