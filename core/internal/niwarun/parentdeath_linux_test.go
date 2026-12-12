package niwarun

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// parentEnv makes the test binary the parent TestParentDeath kills: it
// starts a make on the fake niwa in the named directory, prints niwa's
// first line and waits to be killed.
const parentEnv = "BUNKI_PARENT_DEATH_NIWA"

// TestParentDeath: on Linux niwa is started with SIGKILL as its
// parent-death signal, so a bunki-core killed outright, with no cancel run,
// takes niwa with it.
func TestParentDeath(t *testing.T) {
	if dir := os.Getenv(parentEnv); dir != "" {
		name, f, repos := mustMake(t, "acme", filepath.Join(t.TempDir(), "acme"), "r")
		lines, _ := Runner{SearchPath: []string{"/bin", "/usr/bin", dir}}.Make(context.Background(), testGrace, name, f, repos)
		l := <-lines
		os.Stdout.Write(append(l, '\n'))
		time.Sleep(time.Minute)
		return
	}
	// niwa replaces itself with sleep, so its process id is the one that
	// must end; it ignores SIGTERM, so only the death signal can end it.
	dir := fakeNiwa(t, "trap '' TERM\necho \"$$\"\nexec sleep 60\n")
	parent := exec.Command(os.Args[0], "-test.run=^TestParentDeath$", "-test.v=false")
	parent.Env = append(os.Environ(), parentEnv+"="+dir)
	out, err := parent.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = parent.Process.Kill(); _ = parent.Wait() })
	first := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(out).ReadString('\n')
		first <- strings.TrimSpace(line)
	}()
	var pid int
	select {
	case s := <-first:
		if pid, err = strconv.Atoi(s); err != nil {
			t.Fatalf("the parent printed %q, want niwa's process id", s)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the parent didn't start niwa")
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	if ended(pid) {
		t.Fatal("niwa ended before its parent was killed")
	}
	if err := parent.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	_ = parent.Wait()
	waitEnded(t, []int{pid}, 5*time.Second)
}
