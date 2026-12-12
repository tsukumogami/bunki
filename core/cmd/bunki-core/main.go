// Command bunki-core serves the bunki page on loopback. It lists the tasks
// niwa knows about and shows each one's conversation, reading what niwa and
// the harness already record. It never writes a file and never starts any
// program but niwa.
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
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/tasks/listing"
	"github.com/tsukumogami/bunki/core/internal/tasks/records"
	"github.com/tsukumogami/bunki/core/internal/transcript"
	"github.com/tsukumogami/bunki/ui"
)

// DefaultPort is the port bunki-core listens on unless told otherwise.
const DefaultPort = 7471

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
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

	ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		fmt.Fprintf(stderr, "bunki-core: can't listen on 127.0.0.1 port %d: %v\n", *port, err)
		return 1
	}
	addr := ln.Addr().String()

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

	// Requests and task-list reads run under the run context, so a niwa run
	// in flight is cancelled, with its process group, the moment the core is
	// told to stop.
	srv := newServer(addr, roots).HTTPServer(ctx)

	fmt.Fprintf(stdout, "http://%s/\n", addr)
	fmt.Fprintln(stdout, "Any local user on this machine can read this page; don't run bunki-core on a shared machine.")

	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()

	select {
	case err := <-served:
		fmt.Fprintf(stderr, "bunki-core: %v\n", err)
		return 1
	case <-ctx.Done():
	}

	// The desktop app waits longer than this for bunki-core to exit before
	// killing it (STOP_TIMEOUT_MS in desktop/src/main/core.ts); change both
	// together.
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintf(stderr, "bunki-core: shutting down: %v\n", err)
		return 1
	}
	return 0
}

// newServer wires the real sources: niwa's listing, falling back to niwa's
// session records under the named roots when niwa has no listing.
func newServer(addr string, roots []string) *api.Server {
	src := listing.Source{Run: niwarun.Sessions, Fallback: records.Source{}}
	return api.New(addr, roots, src, transcript.NewSource(), ui.Page())
}
