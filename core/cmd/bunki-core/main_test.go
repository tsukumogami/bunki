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
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// writerEnv turns a test build of this package into a deliberately writing
// bunki-core: it writes a file into $HOME and then serves as usual. The
// sentinel-home check runs it to show that it catches a write.
const writerEnv = "BUNKI_CORE_AS_WRITER"

// writtenFile is the name the writing build gives the file it writes.
const writtenFile = "written-by-writer-build"

func TestMain(m *testing.M) {
	if os.Getenv(writerEnv) == "1" {
		if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), writtenFile), []byte("written\n"), 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "writer build: %v\n", err)
			os.Exit(1)
		}
		os.Exit(runUntilInterrupt(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func runUntilInterrupt(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return run(ctx, args, os.Stdin, os.Stdout, os.Stderr)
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

func TestTakenPortExitsNamingThePort(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"--port", strconv.Itoa(port)}, nil, &stdout, &stderr)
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
	for _, args := range [][]string{{"--port", "70000"}, {"--port", "-1"}, {"extra"}, {"--nope"}, {"--workspace-root", ""}} {
		var stdout, stderr bytes.Buffer
		if code := run(context.Background(), args, nil, &stdout, &stderr); code != 2 {
			t.Errorf("args %q: exit %d, want 2", args, code)
		}
	}
}

func TestPrintsAddressAndWarningThenStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var stdout, stderr syncBuffer
	done := make(chan int, 1)
	go func() { done <- run(ctx, []string{"--port", "0"}, nil, &stdout, &stderr) }()

	lines := stdout.waitLines(t, 2)
	if !strings.HasPrefix(lines[0], "http://127.0.0.1:") || !strings.HasSuffix(lines[0], "/") {
		t.Fatalf("first line %q isn't the address", lines[0])
	}
	if !strings.Contains(lines[1], "Any local user") || !strings.Contains(lines[1], "shared machine") {
		t.Fatalf("second line %q isn't the warning", lines[1])
	}
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("exit %d after cancel, stderr %q", code, stderr.String())
	}
}

// startWithPipe runs the core on a free port with stdin a pipe the test
// holds, and returns the pipe's writing end, the address and the exit code's
// channel.
func startWithPipe(t *testing.T, ctx context.Context, args ...string) (*io.PipeWriter, string, <-chan int) {
	t.Helper()
	r, w := io.Pipe()
	t.Cleanup(func() { _ = w.Close() })
	var stdout, stderr syncBuffer
	done := make(chan int, 1)
	go func() { done <- run(ctx, append([]string{"--port", "0"}, args...), r, &stdout, &stderr) }()
	return w, stdout.waitLines(t, 1)[0], done
}

func TestExitWithStdinStopsWhenStdinCloses(t *testing.T) {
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
	case <-time.After(5 * time.Second):
		t.Fatal("still running 5 seconds after stdin closed")
	}
}

func TestWithoutExitWithStdinClosedStdinChangesNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w, addr, done := startWithPipe(t, ctx)
	_ = w.Close()
	select {
	case code := <-done:
		t.Fatalf("stopped with %d when stdin closed without --exit-with-stdin", code)
	case <-time.After(time.Second):
	}
	resp, err := http.Get(addr)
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
