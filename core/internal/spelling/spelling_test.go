package spelling

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// linked makes a folder and a link to it, below a folder of their own, and
// returns the link, the folder with every link in it resolved, and that folder
// above the link.
func linked(t *testing.T) (link, folder, above string) {
	t.Helper()
	dir := t.TempDir()
	above = filepath.Join(dir, "above")
	folder = filepath.Join(dir, "folder")
	for _, d := range []string{above, folder} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	link = filepath.Join(above, "link")
	if err := os.Symlink(folder, link); err != nil {
		t.Fatal(err)
	}
	folder, err := filepath.EvalSymlinks(folder)
	if err != nil {
		t.Fatal(err)
	}
	return link, folder, above
}

// shut keeps anything from looking into dir until the test ends.
func shut(t *testing.T, dir string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root can search any folder")
	}
	if err := os.Chmod(dir, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
}

func TestEverySpellingSettlesOnTheFolder(t *testing.T) {
	link, folder, _ := linked(t)
	for i, got := range New().All([]string{link, link + "/", folder, folder + "/."}) {
		if got != (Settled{Folder: folder, Known: true}) {
			t.Errorf("spelling %d settles on %+v, want %s", i, got, folder)
		}
	}
}

// While a link can't be followed, it stands for the folder it led to, and so
// does the way niwa spells it then: with the folders above it resolved.
func TestALinkThatCantBeFollowed(t *testing.T) {
	link, folder, above := linked(t)
	resolvedAbove, err := filepath.EvalSymlinks(above)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	other, never := filepath.Join(dir, "other"), filepath.Join(dir, "never")
	for _, l := range []string{other, never} {
		if err := os.Symlink(above, l); err != nil {
			t.Fatal(err)
		}
	}
	s := New()
	s.One(link)
	s.One(filepath.Join(other, "link"))
	shut(t, above)
	// The last wasn't given before the link broke.
	for _, path := range []string{link, filepath.Join(other, "link"), filepath.Join(resolvedAbove, "link"), filepath.Join(never, "link")} {
		got := s.One(path)
		if got.Folder != folder || !got.Known || got.Err == nil {
			t.Errorf("%s settles on %+v, want %s, known, with an error", path, got, folder)
		}
	}
	want := filepath.Join(resolvedAbove, "link")
	if got := New().One(link); got.Folder != want || got.Known || got.Err == nil {
		t.Errorf("a link never followed settles on %+v, want %s, not known, with an error", got, want)
	}
}

// A disk that hangs holds its caller for the wait and no longer, and holds one
// look, however often it's asked. The answer that comes late is still taken, and
// none sent before it can come after it.
func TestADiskThatHangs(t *testing.T) {
	s := New()
	s.wait = time.Minute
	sent := make(chan chan string, 10)
	s.resolve = func(string) (string, error) {
		answer := make(chan string)
		sent <- answer
		return <-answer, nil
	}
	first := make(chan Settled)
	go func() { first <- s.One("/link") }()
	(<-sent) <- "/old"
	<-first
	s.wait = 20 * time.Millisecond

	for range 3 {
		if got := s.One("/link"); got != (Settled{Folder: "/old", Known: true, Err: ErrNoAnswer}) {
			t.Fatalf("while the disk hangs, the link settles on %+v, want where it led before", got)
		}
	}
	if got := s.One("/never"); got.Folder != "/never" || got.Known || !errors.Is(got.Err, ErrNoAnswer) {
		t.Errorf("a path never followed settles on %+v, want the path itself", got)
	}
	hung := <-sent
	<-sent // the look at /never
	if n := len(sent); n != 0 {
		t.Fatalf("%d more looks were sent at a disk that hangs, want none", n)
	}
	hung <- "/new"
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		s.mu.Lock()
		folder := s.places["/link"].folder
		s.mu.Unlock()
		if folder == "/new" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the late answer wasn't taken: the link still leads to %s", folder)
		}
	}
}

// A path that hangs doesn't take the answers of the paths asked with it.
func TestOnePathHangs(t *testing.T) {
	s := New()
	s.wait = 50 * time.Millisecond
	hang := make(chan struct{})
	defer close(hang)
	s.resolve = func(path string) (string, error) {
		if path == "/hung" {
			<-hang
		}
		return path, nil
	}
	paths := []string{"/hung"}
	for i := range 30 {
		paths = append(paths, fmt.Sprintf("/ok%d", i))
	}
	for i, got := range s.All(paths)[1:] {
		if got.Err != nil || !got.Known {
			t.Errorf("%s settles on %+v beside a path that hangs, want its own answer", paths[i+1], got)
		}
	}
}

// Of two readings of niwa's list, the one begun last says what niwa lists,
// whichever ends last.
func TestAnOlderReadingEndsLast(t *testing.T) {
	link, folder, _ := linked(t)
	s := New()
	dropped := filepath.Dir(link)
	older, newer := s.Read(), s.Read()
	newer.Listed([]string{link})
	newer.End()
	older.Listed([]string{dropped})
	older.End()
	if got, ok := s.Workspace(context.Background(), link); got != folder || !ok {
		t.Errorf("the link leads to %q, %v, want %s: an older reading took the newer one's place", got, ok, folder)
	}
	if _, ok := s.Workspace(context.Background(), dropped); ok {
		t.Error("a workspace only the older reading held is still listed")
	}
}

// A window isn't sent on to a path bunki could follow only partway: once the
// link works again, no list of niwa's would name it.
func TestAWorkspaceBunkiCouldntFollow(t *testing.T) {
	_, folder, above := linked(t)
	outer := filepath.Join(filepath.Dir(above), "outer")
	if err := os.Symlink(above, outer); err != nil {
		t.Fatal(err)
	}
	inner := filepath.Join(above, "link")
	if err := os.Remove(inner); err != nil {
		t.Fatal(err)
	}
	link, s := filepath.Join(outer, "link"), New()
	list := func() (string, bool) {
		reading := s.Read()
		reading.Listed([]string{link})
		reading.End()
		return s.Workspace(context.Background(), link)
	}
	if got, ok := list(); ok {
		t.Errorf("a link that leads nowhere is sent on to %q", got)
	}
	if err := os.Symlink(folder, inner); err != nil {
		t.Fatal(err)
	}
	if got, ok := list(); got != folder || !ok {
		t.Errorf("once the link works it leads to %q, %v, want %s", got, ok, folder)
	}
}

// Workspace knows only the workspaces in niwa's list, waits for the first one,
// and looks at nothing on disk.
func TestWorkspace(t *testing.T) {
	link, folder, _ := linked(t)
	s := New()
	if _, ok := s.Workspace(context.Background(), link); ok {
		t.Error("a workspace is listed before niwa was asked")
	}
	failed, reading := s.Read(), s.Read()
	type answer struct {
		folder string
		ok     bool
	}
	got := make(chan answer)
	go func() {
		folder, ok := s.Workspace(context.Background(), link)
		got <- answer{folder, ok}
	}()
	failed.End()
	select {
	case a := <-got:
		t.Fatalf("with a reading still under way the answer is %+v, want none yet", a)
	case <-time.After(50 * time.Millisecond):
	}
	reading.Listed([]string{link})
	reading.End()
	if a := <-got; a != (answer{folder, true}) {
		t.Errorf("after the first reading the answer is %+v, want %s", a, folder)
	}

	var looked []string
	s.resolve = func(path string) (string, error) {
		looked = append(looked, path)
		return path, nil
	}
	if _, ok := s.Workspace(context.Background(), filepath.Dir(link)); ok {
		t.Error("a folder niwa doesn't list counts as a workspace")
	}
	if !slices.Equal(looked, nil) {
		t.Errorf("asking about a workspace looked at %q", looked)
	}

	waiting := New()
	waiting.Read()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := waiting.Workspace(ctx, link); ok {
		t.Error("a request that ended was told of a workspace")
	}
}
