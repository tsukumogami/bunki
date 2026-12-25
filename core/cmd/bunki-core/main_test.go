package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/api"
	"github.com/tsukumogami/bunki/core/tools/offreal"
)

// writerEnv turns a test build of this package into a deliberately writing
// bunki-core: it writes a file into $HOME and then serves as usual. The
// sentinel-home check runs it to show that it catches a write.
const writerEnv = "BUNKI_CORE_AS_WRITER"

// writtenFile is the name the writing build gives the file it writes.
const writtenFile = "written-by-writer-build"

func TestMain(m *testing.M) {
	// A test build is what hook-path names when bunki-core runs in a test,
	// so it runs the hook as the real binary does.
	if len(os.Args) == 2 && os.Args[1] == "hook" {
		os.Exit(entry(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	if os.Getenv(writerEnv) == "1" || os.Getenv(coreEnv) == "1" {
		if err := setStandingTime(os.Getenv(standingEnv)); err != nil {
			fmt.Fprintf(os.Stderr, "test build: %v\n", err)
			os.Exit(2)
		}
		if v := os.Getenv(makeGraceEnv); v != "" {
			d, err := time.ParseDuration(v)
			if err != nil {
				fmt.Fprintf(os.Stderr, "test build: %s: %v\n", makeGraceEnv, err)
				os.Exit(2)
			}
			makeGrace = d
		}
		if os.Getenv(failServerEnv) == "1" {
			listening = func(ln net.Listener) {
				fail := make(chan os.Signal, 1)
				signal.Notify(fail, syscall.SIGUSR1)
				go func() {
					<-fail
					_ = ln.Close()
				}()
			}
		}
	}
	if os.Getenv(writerEnv) == "1" {
		if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), writtenFile), []byte("written\n"), 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "writer build: %v\n", err)
			os.Exit(1)
		}
		os.Exit(serve(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	if os.Getenv(coreEnv) == "1" {
		os.Exit(serve(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	os.Exit(offreal.Run(m.Run))
}

// coreEnv turns a test build of this package into bunki-core as main runs
// it, signals included, so a test can stop it the way the desktop app does.
const coreEnv = "BUNKI_CORE_AS_CORE"

// standingEnv, read only here, in a test build running as bunki-core,
// shortens the time a permission request is held to that many seconds, so
// the end-to-end tests can see a request stand too long. The release
// binary holds no code that reads it, which readonlycheck's test-env rule
// holds to.
const standingEnv = "BUNKI_TEST_STANDING_SECONDS"

// makeGraceEnv, read as standingEnv is, shortens how long a make or a retry
// gets to clean up to that Go duration, so a test of a niwa that never ends
// doesn't wait the whole of api.MakeGrace.
const makeGraceEnv = "BUNKI_TEST_MAKE_GRACE"

// failServerEnv, read as standingEnv is, makes SIGUSR1 close the listener
// under bunki-core's server, so the server fails while bunki-core runs.
const failServerEnv = "BUNKI_TEST_FAIL_SERVER"

// setStandingTime sets standingTime from v, a positive number of seconds;
// an empty v leaves it as it is.
func setStandingTime(v string) error {
	if v == "" {
		return nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return fmt.Errorf("%s=%q isn't a positive number of seconds", standingEnv, v)
	}
	standingTime = time.Duration(n) * time.Second
	return nil
}

// syncBuffer is a bytes.Buffer that run's goroutine and the test can share.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// waitLines waits for n complete lines and returns them.
func (b *syncBuffer) waitLines(t *testing.T, n int) []string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if lines := strings.Split(b.String(), "\n"); len(lines) > n {
			return lines[:n]
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("waited for %d lines, got %q", n, b.String())
	return nil
}

// ownMachine gives the test a home folder, a Claude folder and a PATH of its
// own, the PATH holding only a fake niwa that lists no sessions.
func ownMachine(t *testing.T) {
	t.Helper()
	niwa := niwaDir(t, buildFake(t), listingFor(t, nil), nil, 0)
	ownHome(t, t.TempDir())
	t.Setenv("PATH", niwa)
}

// ownHome gives the test an empty home folder of its own and claudeHome as its
// Claude folder. Build a fake before calling it: on macOS the go command's
// telemetry setting is in the home folder that this replaces.
func ownHome(t *testing.T, claudeHome string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", claudeHome)
}

func TestTakenPortExitsNamingThePort(t *testing.T) {
	ownMachine(t)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"--port", strconv.Itoa(port), "--data-dir", filepath.Join(t.TempDir(), "data")}, nil, &stdout, &stderr)
	if code == 0 {
		t.Fatal("run succeeded on a taken port")
	}
	if !strings.Contains(stderr.String(), strconv.Itoa(port)) {
		t.Fatalf("stderr %q doesn't name port %d", stderr.String(), port)
	}
	if stdout.Len() != 0 {
		t.Fatalf("printed %q before failing", stdout.String())
	}
}

func TestBadArguments(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	for _, args := range [][]string{
		{"--port", "70000", "--data-dir", data}, {"--port", "-1", "--data-dir", data}, {"extra", "--data-dir", data},
		{"--nope"}, {"--workspace-root", "", "--data-dir", data}, {"--port", "0"}, {"--port", "0", "--data-dir", ""},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(context.Background(), args, nil, &stdout, &stderr); code != 2 {
			t.Errorf("args %q: exit %d, want 2", args, code)
		}
	}
	if _, err := os.Lstat(data); !os.IsNotExist(err) {
		t.Fatal("a refused start created the data directory")
	}
}

func TestRefusesToStartWithoutADataDir(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"--port", "0"}, nil, &stdout, &stderr); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "--data-dir") || stdout.Len() != 0 {
		t.Fatalf("stdout %q, stderr %q: want only a message naming --data-dir", stdout.String(), stderr.String())
	}
}

func TestRefusesAnUnsafeDataDir(t *testing.T) {
	loose := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(loose, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(loose, 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"--port", "0", "--data-dir", loose}, nil, &stdout, &stderr); code == 0 {
		t.Fatal("started on a 0755 data directory")
	}
	if !strings.Contains(stderr.String(), loose) || stdout.Len() != 0 {
		t.Fatalf("stdout %q, stderr %q: want only a message naming %s", stdout.String(), stderr.String(), loose)
	}
}

func TestPrintsTheLinkOnlyThenStops(t *testing.T) {
	ownMachine(t)
	ctx, cancel := context.WithCancel(context.Background())
	var stdout, stderr syncBuffer
	data := filepath.Join(t.TempDir(), "data")
	done := make(chan int, 1)
	go func() { done <- run(ctx, []string{"--port", "0", "--data-dir", data}, nil, &stdout, &stderr) }()

	line := stdout.waitLines(t, 1)[0]
	if !linkRe.MatchString(line) {
		t.Fatalf("printed %q, want http://127.0.0.1:<port>/#<code>", line)
	}
	info, err := os.Lstat(data)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		t.Fatalf("data directory %v, %v: want a 0700 directory", info, err)
	}
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("exit %d after cancel, stderr %q", code, stderr.String())
	}
	if out := stdout.String(); out != line+"\n" || strings.Contains(out, "Any local user") {
		t.Fatalf("printed %q, want the link line alone", out)
	}
}

// linkRe is the one line bunki-core prints: its address with the start code
// as the fragment.
var linkRe = regexp.MustCompile(`^http://127\.0\.0\.1:\d+/#[A-Za-z0-9_-]{43}$`)

// startWithPipe runs the core on a free port, with a data directory of its
// own and stdin a pipe the test holds, and returns the pipe's writing end,
// the printed link and the exit code's channel.
func startWithPipe(t *testing.T, ctx context.Context, args ...string) (*io.PipeWriter, string, <-chan int) {
	t.Helper()
	r, w := io.Pipe()
	t.Cleanup(func() { _ = w.Close() })
	var stdout, stderr syncBuffer
	done := make(chan int, 1)
	args = append([]string{"--port", "0", "--data-dir", filepath.Join(t.TempDir(), "data")}, args...)
	go func() { done <- run(ctx, args, r, &stdout, &stderr) }()
	return w, stdout.waitLines(t, 1)[0], done
}

func TestExitWithStdinStopsWhenStdinCloses(t *testing.T) {
	ownMachine(t)
	w, _, done := startWithPipe(t, context.Background(), "--exit-with-stdin")
	if _, err := w.Write([]byte("anything written is ignored\n")); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-done:
		t.Fatalf("stopped with %d before stdin closed", code)
	case <-time.After(200 * time.Millisecond):
	}
	_ = w.Close()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit %d after stdin closed, want 0", code)
		}
	case <-time.After(api.ShutdownLimit):
		t.Fatalf("still running %v after stdin closed", api.ShutdownLimit)
	}
}

func TestWithoutExitWithStdinClosedStdinChangesNothing(t *testing.T) {
	ownMachine(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w, link, done := startWithPipe(t, ctx)
	_ = w.Close()
	select {
	case code := <-done:
		t.Fatalf("stopped with %d when stdin closed without --exit-with-stdin", code)
	case <-time.After(time.Second):
	}
	// The page itself needs no credential; the fragment never leaves the client.
	resp, err := http.Get(link)
	if err != nil {
		t.Fatalf("not serving after stdin closed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET / = %d after stdin closed", resp.StatusCode)
	}
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("exit %d after cancel", code)
	}
}
