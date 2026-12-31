// Command bunki-core serves the bunki page on loopback. It lists the tasks
// niwa knows about, shows each one's conversation, reading what niwa and the
// harness already record, starts tasks and sends them messages through niwa,
// and makes a niwa workspace when the person asks. It reads each task's
// running workflow step, and the steps the workflow entered, and the open
// needs of the session tree each task tops, through koto, and holds a koto
// lease on the session of the task the owner has open while the page says
// the owner is there (core/internal/presence).
// It writes files only under the data directory it's given
// (core/internal/appdata) and never starts any program
// but niwa (core/internal/niwarun) and koto, in its five shapes `koto
// session list --steps --execution-dir <folder>` and `koto session list
// --execution-dir <folder>`, each run from that folder, and `koto decisions
// open --person owner --at <anchor> --format v1`, `koto session mode lease
// <session id> --holder <holder> --for 120` and `koto session mode lease
// <session id> --holder <holder> --release`, each run from /
// (core/internal/kotorun), both found on the absolute entries of its PATH
// that exist as directories (core/internal/appenv).
//
// With --exit-with-stdin it stops when its standard input closes, and
// discards whatever arrives there. With --setup-on-stdin as well, it reads
// what arrives as lines instead: each is one JSON document saying what's
// failing in the person's setup (api.ParseSetup), which the workspace list
// then carries and a session start is refused over. bunki-core checks
// nothing of that itself and runs no program for it; the desktop app does
// the checking and writes the lines.
//
// Run as `bunki-core hook`, it's instead the permission hook of a task it
// started (core/internal/hookclient): it hands the harness's request to the
// running bunki-core over the hook socket in the data directory and prints
// the person's answer.
package main

import (
	"bufio"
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
	"strings"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/appenv"
	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/hookclient"
	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/makes"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/presence"
	"github.com/tsukumogami/bunki/core/internal/spelling"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/tasks/listing"
	"github.com/tsukumogami/bunki/core/internal/tasks/records"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/core/internal/watch"
	"github.com/tsukumogami/bunki/ui"
)

// DefaultPort is the port bunki-core listens on unless told otherwise.
const DefaultPort = 7471

func main() {
	// Before anything else, so no program bunki-core starts receives a
	// descriptor it inherited from the desktop app (bunki#73). A failure
	// leaves those descriptors as they came and bunki-core runs on.
	if err := niwarun.KeepInheritedFromChildren(); err != nil {
		fmt.Fprintf(os.Stderr, "bunki-core: can't mark inherited descriptors close-on-exec, so programs it starts may hold them: %v\n", err)
	}
	os.Exit(entry(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// entry runs the hook when the one argument is exactly `hook`, before any
// flag is parsed or the data directory is opened, so a hook never takes the
// directory's lock; otherwise it serves.
func entry(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "hook" {
		return hookclient.Run(stdin, stdout)
	}
	return serve(args, stdin, stdout, stderr)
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
// reaches end of file; with --setup-on-stdin as well, the lines read until
// then set the server's setup state. It returns the process exit code.
//
// It has no library to run sessions through, so bunki runs none itself: only a
// test calls runWith with one (ownsessions.go).
func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runWith(ctx, args, stdin, stdout, stderr, ownSessions{})
}

// runWith is run with own, which may let bunki run sessions itself.
func runWith(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, own ownSessions) int {
	flags := flag.NewFlagSet("bunki-core", flag.ContinueOnError)
	flags.SetOutput(stderr)
	port := flags.Int("port", DefaultPort, "loopback port to listen on (0 picks a free one)")
	exitWithStdin := flags.Bool("exit-with-stdin", false, "stop when standard input closes, as on an interrupt; "+
		"the desktop app holds a pipe open so bunki-core never outlives it. "+
		"What arrives is discarded unless --setup-on-stdin is given")
	setupOnStdin := flags.Bool("setup-on-stdin", false, "read standard input as lines, each one JSON document saying what's failing "+
		"in the person's setup, shown with the workspace list and refusing a session start; needs --exit-with-stdin")
	dataDir := flags.String("data-dir", "", "the `dir` bunki keeps its own files in, created owner-only if missing (required)")
	var roots []string
	flags.Func("workspace-root", "show only the sessions of the niwa workspace at `dir`; repeat for more than one. "+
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
	// The setup lines arrive on the pipe --exit-with-stdin watches, and the
	// end of that pipe has to stop the core whoever reads it, so the one
	// flag without the other is refused before anything is opened.
	if *setupOnStdin && !*exitWithStdin {
		fmt.Fprintln(stderr, "bunki-core: --setup-on-stdin needs --exit-with-stdin: the setup lines arrive on the standard input that flag watches")
		return 2
	}

	// The watch starts before the version probe and the held messages are
	// read, so a closed stdin cancels those too.
	ctx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	// With --setup-on-stdin the same watch reads setup lines. The server
	// they're for doesn't exist until the listener does, so the lines go to
	// a feed that keeps the latest and hands it on once the server is
	// attached. The time bunki-core waits for the first line is counted
	// from here, where the reading starts, and not from where the wait
	// sits further down, so the wait overlaps the version probe and the
	// rest of the start-up work: a start that takes longer than setupWait
	// anyway, as one with a slow niwa does, waits no longer for the line.
	var setup *setupFeed
	var setupDeadline <-chan time.Time
	if *setupOnStdin {
		setup = newSetupFeed()
		timer := time.NewTimer(setupWait)
		defer timer.Stop()
		setupDeadline = timer.C
	}
	if *exitWithStdin {
		go func() {
			// End of file, or a read error, means whoever held the other
			// end is gone. Until then what arrives is discarded, unless
			// it's read as setup lines.
			if setup != nil {
				readSetupLines(stdin, setup.apply)
			} else {
				_, _ = io.Copy(io.Discard, stdin)
			}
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

	niwa := niwarun.Runner{SearchPath: env.SearchPath, Folders: spelling.New()}
	// The plugin every task bunki starts carries, and the socket its hook
	// dials. Either failing leaves requests standing in each task's own
	// terminal, which the task list says; bunki-core runs on, and starts
	// tasks without the plugin, so niwa never sees a missing folder and no
	// task carries a hook with nothing to reach. A listener that did open
	// is still served, so tasks started earlier keep their cards.
	requestsInTerminal := false
	pluginErr := writePlugin(data)
	if pluginErr != nil {
		fmt.Fprintf(stderr, "bunki-core: can't write the permission hook's plugin, so requests stay in each session's terminal: %v\n", pluginErr)
		requestsInTerminal = true
	}
	hookLn, err := data.ListenHook()
	if err != nil {
		fmt.Fprintf(stderr, "bunki-core: can't listen for permission requests, so they stay in each session's terminal: %v\n", err)
		hookLn = nil
		requestsInTerminal = true
	}
	if !requestsInTerminal {
		niwa.PluginDir = filepath.Join(env.DataDir, appdata.PluginDir)
	}
	defer func() {
		if hookLn != nil {
			hookLn.Close()
		}
	}()
	// Whether niwa is there and new enough is read before the page is
	// offered, and again when the page asks and niwa may have changed
	// (niwarun.Versions). A missing or old niwa doesn't stop bunki-core; the
	// page says what's wrong and doesn't offer to start a task. A probe in
	// flight when bunki-core stops is killed with ctx, and waited for here,
	// so its niwa doesn't outlive bunki-core.
	versions := niwarun.NewVersions(ctx, niwa)
	defer func() {
		cancelRun()
		versions.Wait()
	}()
	versions.Read()

	// A window may have been saved under another spelling of its workspace's
	// folder than bunki goes by, and only this list tells which workspace that
	// is, so niwa is asked for it before the page is offered (api.index). The
	// reading begins here, ahead of Workspaces's own, so that a page asked for
	// before the goroutine runs waits for it too.
	named, asking := make(chan struct{}), niwa.Folders.Read()
	go func() {
		defer close(named)
		defer asking.End()
		_, _ = niwa.Workspaces(ctx)
	}()
	defer func() {
		cancelRun()
		<-named
	}()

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
	server, deliverer, marker := newServer(g, roots, niwa, versions, store)
	server.SetLog(stderr)
	if requestsInTerminal {
		server.SetRequestsInTerminal()
	}
	// The latest setup line read so far, if any, is applied here, and each
	// later one as it's read.
	if setup != nil {
		setup.attach(server.SetSetup)
	}
	// A make runs under ctx, so bunki ending ends niwa's make, which gets
	// SIGTERM and then SIGKILL at most api.MakeGrace later, sooner once its
	// output ends; Wait lets the run write its record, as cut off, before
	// the data directory is closed. The wait ends ctx first, so a return
	// before ctx has ended doesn't wait out a make. Ending niwa takes at most
	// api.MakeGrace and niwarun.KillWait, inside api.MakeShutdownLimit.
	maker := makes.New(ctx, data, niwa, makeGrace)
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

	// The sessions bunki runs itself are read back before anything asks the
	// server about a session. Their processes end with bunki-core, below. When
	// they can't be read, it can't tell them from niwa's, and a message to one
	// would have niwa start it a second time. So it goes on, but sends no message
	// and removes no session.
	manager, err := own.open(ctx, server, g, data, env, niwa, versions, stderr)
	if err != nil {
		server.SetOwnUnread()
		fmt.Fprintf(stderr, "bunki-core: can't open the sessions bunki runs itself, which it keeps in %s: %v. "+
			"It sends no message and removes no session until it can. Look at that folder, then start bunki again.\n", env.DataDir, err)
	}

	// Permission requests are held until the person answers, the hook goes
	// away, the standing time runs out, or bunki-core stops, which closes
	// every one unanswered before the data directory is closed.
	if hookLn != nil {
		// A request is matched in the last listing that worked when that has
		// the session, so a request is held, and its task marked Waiting,
		// without waiting for a whole niwa listing first (bunki#121). When
		// it doesn't, niwa may be starting the session just now, and the
		// request waits for a listing that has it (bunki#496).
		requests := permreq.New(server.AwaitSession, standingTime)
		// A card whose text names the data directory, in any spelling,
		// warns that it touches bunki's own files.
		requests.SetDataDir(dataDirSpellings(env.DataDir)...)
		holdRequests(server, marker, requests)
		serving, stopServing := context.WithCancel(ctx)
		requestsDone := make(chan struct{})
		// Serve owns the listener from here and closes it when it ends;
		// clearing hookLn keeps the deferred close above, which covers a
		// return before this point, from closing it a second time.
		ln := hookLn
		hookLn = nil
		go func() {
			defer close(requestsDone)
			requests.Serve(serving, ln)
		}()
		defer func() {
			stopServing()
			<-requestsDone
		}()
	}
	// Requests and task-list reads run under the run context, so a listing
	// niwa run in flight is cancelled, with its process group, the moment
	// the core is told to stop.
	srv := server.HTTPServer(ctx)

	// The watch loop looks for signs that the sessions changed and runs
	// niwa's listing and lineage reads on them, whether or not a page is
	// open. Its niwa runs are the server's reads, so the wait for those
	// covers them too.
	watching := make(chan struct{})
	go func() {
		defer close(watching)
		server.Watch(ctx)
	}()
	defer func() {
		cancelRun()
		<-watching
	}()

	// The delivery loop runs whether or not a page is open, and stops
	// before the data directory is closed. It stops ticking when ctx ends,
	// but a retask it has in flight runs under the server's runs, so
	// StopRuns below gives it RunGrace as it gives a send from the page.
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

	// The presence loop takes and releases koto leases as the page says the
	// owner is in a task or left it. When ctx ends it starts no take and
	// releases every lease it holds or has queued, side by side with the
	// server's drain, within presence.ShutdownBound and niwarun.KillWait,
	// which fit inside api.ShutdownLimit.
	present := presence.New(server.Leases(kotorun.Runner{SearchPath: niwa.SearchPath}), server.Tasks)
	server.SetPresence(present)
	presenceDone := make(chan struct{})
	go func() {
		defer close(presenceDone)
		present.Run(ctx)
	}()
	defer func() {
		cancelRun()
		<-presenceDone
	}()

	// With --setup-on-stdin the link is held back until the first setup
	// line is applied, so the first read of the workspace list already
	// carries it. The port is listening by now, but nothing gets past the
	// guard without the start code the link holds, so no request is
	// answered ahead of the line. The desktop app writes the line as it
	// starts bunki-core, so this rarely waits at all. The deadline was set
	// when the reading started, before the niwa runs above; those take up
	// to niwarun.ProbeTimeout and niwarun.WorkspacesTimeout, 20 seconds
	// together, and spelling.Wait, 2 more for the disk, and the wait adds
	// nothing to that: without a line the
	// link is printed setupWait after the reading started or when the
	// start-up work is done, whichever is later, inside the 25 seconds the
	// desktop app allows. A line that comes after the deadline still
	// applies. A standard input closed during the wait stops the core, and
	// then no link is printed.
	printLink := true
	if setup != nil {
		select {
		case <-setup.first:
		case <-ctx.Done():
			printLink = false
		case <-setupDeadline:
			// The deadline may have passed during the start-up work with
			// the line long since applied, and a select with both ready
			// picks either, so the line is looked for once more.
			select {
			case <-setup.first:
			default:
				fmt.Fprintf(stderr, "bunki-core: no setup line arrived on standard input within %v, so it starts with no setup state\n", setupWait)
			}
		}
	}
	if printLink {
		fmt.Fprintln(stdout, g.Link())
	}

	// The desktop app may be gone by the time bunki-core stops, and its end of
	// both pipes with it. A line written then, about a message that couldn't be
	// saved or a make's clean-up, would end bunki-core in the middle of its stop,
	// so it asks for niwarun.BrokenPipe. It does so before it takes any request,
	// since one can write such a line the moment ctx ends.
	signal.Notify(make(chan os.Signal, 1), niwarun.BrokenPipe)

	served := make(chan error, 1)
	listening(ln)
	go func() { served <- srv.Serve(ln) }()

	// A server that fails stops bunki-core the way being told to does, so
	// the desktop app hears of a make's clean-up on that path too. ctx ends
	// before the line below: niwa's grace then runs from the line on, and
	// the make ends inside api.MakeShutdownLimit of it.
	var failure error
	select {
	case failure = <-served:
		cancelRun()
	case <-ctx.Done():
	}

	// A make or a retry in flight may keep this stop going for up to
	// api.MakeShutdownLimit, so the desktop app is told to wait for it. The
	// data directory records the clean-up before the line is printed, so a
	// bunki-core started from then on says that this one is cleaning up, not
	// that it's in use.
	making := maker.State().Current != nil
	if failure != nil {
		fmt.Fprintf(stderr, "bunki-core: %v\n", failure)
	}
	if making {
		if err := data.Cleaning(); err != nil {
			fmt.Fprintf(stderr, "bunki-core: %v\n", err)
		}
		fmt.Fprintln(stdout, api.CleaningLine)
	}

	// The processes of the sessions bunki runs itself end meanwhile, and what
	// they never got is kept for the next start, so the data directory, closed
	// as run returns, has to stay open until Quit has. Quit needn't wait for the
	// sends and the delivery loop: a message that comes too late is kept waiting
	// (api's stoppedByQuit, and sessions.ReasonQuitting). It takes child.Grace
	// and child.DrainWait and a moment more, inside api.ShutdownLimit.
	sessionsEnded := make(chan struct{})
	go func() {
		defer close(sessionsEnded)
		if manager == nil {
			return
		}
		quitting, cancelQuit := context.WithTimeout(context.Background(), api.ShutdownLimit)
		defer cancelQuit()
		if err := manager.Quit(quitting); err != nil {
			fmt.Fprintf(stderr, "bunki-core: %v\n", err)
		}
	}()

	// The server drains while StopRuns gives a task start or a send in
	// flight, a held message's delivery among them, up to api.RunGrace to
	// finish, then kills what's left, so no niwa run outlives bunki-core.
	// It also ends koto's reads for the routes, and with them the watch loop's
	// of needs and steps, which are the same ones, and waits for them.
	// Closing stdin, SIGTERM and a failed server all end ctx, so all come
	// through here.
	// niwa's make was told to end when ctx ended, so it ends meanwhile. The
	// drain is bounded by api.ShutdownLimit; StopRuns by RunGrace and
	// niwarun.KillWait, which fit inside it, the wait for the task-list and
	// lineage reads and the loop's koto reads of waits and modes below by
	// KillWait too, and the make, waited for as run returns, by
	// api.MakeShutdownLimit.
	runsStopped := make(chan struct{})
	go func() {
		defer close(runsStopped)
		server.StopRuns(api.RunGrace)
	}()
	// The task-list and lineage reads, and the watch loop's koto reads of waits
	// and modes, ended with ctx, which kills each one's program, but that kill
	// is sent from os/exec's own goroutine; with no request open to hold the
	// drain, bunki-core could exit before it went out and leave niwa or koto
	// running (bunki#59). So the shutdown also waits for those reads. The
	// wait runs in a goroutine of its own so it overlaps the drain rather than
	// adding to it, and it has its own context so the drain's is left as it
	// is: each read ends within niwarun.KillWait of ctx ending, and the wait is
	// cut off at api.ShutdownLimit whatever happens, which it says.
	readsEnded := make(chan struct{})
	go func() {
		defer close(readsEnded)
		reads, cancelReads := context.WithTimeout(context.Background(), api.ShutdownLimit)
		defer cancelReads()
		if !server.WaitReads(reads) {
			fmt.Fprintf(stderr, "bunki-core: a niwa or koto read was still running %v after the stop\n", api.ShutdownLimit)
		}
	}()
	shutdown, cancel := context.WithTimeout(context.Background(), api.ShutdownLimit)
	defer cancel()
	err = srv.Shutdown(shutdown)
	<-runsStopped
	<-readsEnded
	<-sessionsEnded
	if failure != nil {
		// A drain that ran out of time isn't said: the desktop app shows the
		// last error line, and that would hide why the server failed. The
		// faults said above, which are rarer, still can.
		return 1
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintf(stderr, "bunki-core: shutting down: %v\n", err)
		return 1
	}
	return 0
}

// holdRequests has the server and its marker go by the request table.
func holdRequests(server *api.Server, marker *marks.Marker, requests *permreq.Table) {
	server.SetRequests(requests)
	// Each reading of a session's status record goes to the table. One
	// out of waiting that started since its request was handed back
	// forgets why it was. For a held request, only readings started since
	// its card was shown matter: one out of waiting marks it ended in the
	// session, a permission wait clears that, and two in a row with no
	// permission wait close the card. Observe says which ones count. One
	// that couldn't be read tells the table nothing.
	marker.SetObserve(marks.WhenRead(requests.Observe))
	// A request that waited for niwa to list its session may have been
	// answered in the terminal meanwhile, which its hook doesn't tell.
	requests.SetMovedOn(marker.MovedOn)
}

// newServer wires the real sources: niwa's listing, falling back to niwa's
// session records under the named roots when niwa has no listing, the
// harness's per-process status records for each task's mark, niwa retask
// for messages, held messages kept in store, and niwa dispatch, with the
// harness's installed-plugins record, for starting tasks. It also returns
// the loop that delivers held messages and the Marker; the task list and
// the loop share that one Marker, so a mark is worked out the same way for
// both.
func newServer(g *guard.Guard, roots []string, niwa niwarun.Runner, versions api.VersionReader, store *held.Store) (*api.Server, *held.Deliverer, *marks.Marker) {
	src := listing.Source{Run: niwa.Sessions, Fallback: records.Source{}, Folders: niwa.Folders}
	conv := transcript.NewSource()
	marker := marks.New(conv)
	srv := api.New(g, roots, src, conv, niwa, ui.Page())
	srv.SetFolders(niwa.Folders)
	srv.SetMarks(marker)
	srv.SetStatus(watch.Status{
		HomeErr:    conv.HomeErr,
		Mark:       marker.MarkRecords,
		LastLine:   conv.LastTurnLine,
		DialogTags: conv.DialogTags,
		LastPrompt: conv.LastPrompt,
	})
	// The marker asks the server, not the request table, for a held request:
	// the table is only made after this, if at all, and the server knows it by
	// then, as it does the holder of the sessions bunki runs itself. A held
	// request marks its task Waiting, in the list and for the delivery loop
	// alike. The loop asks for one again right before a send, since the mark
	// may be out of date by then.
	marker.SetHeld(srv.WaitsOnPerson)
	marker.SetPending(srv.PendingRequest)
	srv.SetLineage(niwa)
	srv.SetRemover(niwa)
	srv.SetHeld(store)
	srv.SetAgents(transcript.NewAgents(conv))
	srv.SetSteps(kotorun.Runner{SearchPath: niwa.SearchPath})
	srv.SetNeeds(kotorun.Runner{SearchPath: niwa.SearchPath})
	srv.SetContents(kotorun.Runner{SearchPath: niwa.SearchPath})
	srv.SetAnswers(kotorun.Runner{SearchPath: niwa.SearchPath})
	srv.SetWaits(kotorun.Runner{SearchPath: niwa.SearchPath})
	srv.SetModes(kotorun.Runner{SearchPath: niwa.SearchPath})
	// Without a home directory, the page leaves a new workspace's folder
	// for the person to fill.
	home, _ := os.UserHomeDir()
	srv.WatchKoto(home, niwa.SearchPath)
	srv.SetStarting(api.Starting{
		Niwa: niwa, Version: versions, HarnessHome: conv.Home, Home: home,
		NiwaConfig: niwarun.ConfigFile(os.Getenv("XDG_CONFIG_HOME"), home),
	})
	d := &held.Deliverer{
		Store: store,
		Niwa:  niwa,
		Tasks: srv.Tasks,
		Mark:  func(t tasks.Task) string { return marker.Marks([]tasks.Task{t})[0] },
		// The session may start waiting on a person while its mark is
		// worked out, so this is asked again right before a send.
		Waiting: marker.IsWaiting,
		// A session bunki runs itself is none of niwa's: its message goes
		// through the session manager, which the server asks.
		RunsItself: srv.RunsItself,
		Own:        srv,
		// Nor may one go to niwa for a session that is bunki's, or may be, but
		// that it can't reach.
		Kept: srv.KeptFromNiwa,
		// A delivery refused because the task can't take messages any more
		// takes the message box away, as a refused send does.
		Refused: srv.NoteRefusal,
		// One niwa took has the sessions listed again, as a message sent
		// from the page does.
		Sent: srv.NoteSent,
		// Each retask is counted in with the page's sends, so shutdown
		// gives it RunGrace before killing it, whether the window closed
		// or the app sent SIGTERM (bunki#22).
		Begin: srv.BeginRun,
	}
	return srv, d, marker
}

// setupWait is how long bunki-core started with --setup-on-stdin holds its
// link back for the first setup line, counted from when it starts reading
// standard input. A test may shorten it before calling run; nothing in the
// binary reads an environment variable for it.
var setupWait = 5 * time.Second

// setupFeed carries setup lines from the standard-input reader, which
// starts before the server exists, to the server. It keeps the latest
// items until a sink is attached, gives the sink those, and from then on
// gives it each line's items as they're read, in the order they came.
type setupFeed struct {
	// first is closed once the first valid line has been taken, and, when
	// a sink is attached by then, given to it.
	first chan struct{}

	// mu guards the rest, and is held while the sink runs, so two lines
	// can't reach the sink out of order and attach can't miss one.
	mu     sync.Mutex
	latest []api.SetupItem
	any    bool
	sink   func([]api.SetupItem)
}

func newSetupFeed() *setupFeed {
	return &setupFeed{first: make(chan struct{})}
}

// apply takes one valid line's items, replacing any taken before.
func (f *setupFeed) apply(items []api.SetupItem) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.latest = items
	if f.sink != nil {
		f.sink(items)
	}
	if !f.any {
		f.any = true
		close(f.first)
	}
}

// attach sets where the items go, and sends the latest there when a line
// has been taken already.
func (f *setupFeed) attach(sink func([]api.SetupItem)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sink = sink
	if f.any {
		sink(f.latest)
	}
}

// readSetupLines reads r as lines until end of input or a read error, and
// calls apply with the items of each valid setup line (api.ParseSetup); a
// line that isn't one is dropped. A line is ended by a newline, so what's
// left without one at the end of input is dropped too: it may be the cut
// start of a longer line.
//
// The buffer holds one line of api.MaxSetupLine bytes and its newline, and
// nothing more is ever kept: a longer line is read through that same buffer
// up to its newline and thrown away piece by piece, so whoever writes to
// standard input can't make bunki-core hold more than that.
func readSetupLines(r io.Reader, apply func([]api.SetupItem)) {
	br := bufio.NewReaderSize(r, api.MaxSetupLine+1)
	for {
		line, err := br.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			for errors.Is(err, bufio.ErrBufferFull) {
				_, err = br.ReadSlice('\n')
			}
			if err != nil {
				return
			}
			continue
		}
		if err != nil {
			return
		}
		if items, ok := api.ParseSetup(line[:len(line)-1]); ok {
			apply(items)
		}
	}
}

// dataDirSpellings are the ways a request might name the data directory
// dir: as given, with symlinks resolved, and under the home directory as
// ~/ or $HOME/.
func dataDirSpellings(dir string) []string {
	out := []string{dir}
	if real, err := fsread.Resolve(dir); err == nil && real != dir {
		out = append(out, real)
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return out
	}
	for _, d := range append([]string(nil), out...) {
		if rel, err := filepath.Rel(home, d); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			out = append(out, "~/"+rel, "$HOME/"+rel, "${HOME}/"+rel)
		}
	}
	return out
}

// standingTime is how long bunki-core holds a permission request before it
// leaves it to the session. A test build's TestMain may shorten it before
// serving; nothing in the binary reads an environment variable for it,
// which readonlycheck holds to.
var standingTime = permreq.StandingTime

// makeGrace is the longest niwa gets to clean up a make or a retry that is
// ended. A test build's TestMain may shorten it before serving, as it may
// standingTime.
var makeGrace = api.MakeGrace

// listening is given the listener just before bunki-core serves on it. It does
// nothing; a test build's TestMain may swap it, as it may makeGrace, to close
// the listener under the server.
var listening = func(net.Listener) {}

// writePlugin writes the hook's plugin, pointing it at this executable. A
// test may swap it for one that fails.
var writePlugin = func(data *appdata.Dir) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return data.WritePlugin(exe)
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
