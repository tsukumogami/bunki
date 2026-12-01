package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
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
	return run(ctx, args, os.Stdout, os.Stderr)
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
	code := run(context.Background(), []string{"--port", strconv.Itoa(port)}, &stdout, &stderr)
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
		if code := run(context.Background(), args, &stdout, &stderr); code != 2 {
			t.Errorf("args %q: exit %d, want 2", args, code)
		}
	}
}

func TestPrintsAddressAndWarningThenStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var stdout, stderr syncBuffer
	done := make(chan int, 1)
	go func() { done <- run(ctx, []string{"--port", "0"}, &stdout, &stderr) }()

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
