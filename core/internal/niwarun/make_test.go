package niwarun

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func mustMake(t *testing.T, name, folder string, repos ...string) (WorkspaceName, Folder, RepoLines) {
	t.Helper()
	n, err := NewWorkspaceName(name)
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewFolder(folder)
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRepoLines(repos)
	if err != nil {
		t.Fatal(err)
	}
	return n, f, r
}

// collect reads every line of a stream, then waits for its end.
func collect(lines <-chan Line, wait func() StreamResult) ([]string, StreamResult) {
	var got []string
	for l := range lines {
		got = append(got, string(l))
	}
	return got, wait()
}

func TestMakeValidators(t *testing.T) {
	for _, ok := range []string{"acme", "a", "a.b_c-1", strings.Repeat("a", 128)} {
		if _, err := NewWorkspaceName(ok); err != nil {
			t.Errorf("name %q refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "-x", ".git", ".niwa", "a/b", "a b", strings.Repeat("a", 129), "é"} {
		if _, err := NewWorkspaceName(bad); err == nil {
			t.Errorf("name %q accepted", bad)
		}
	}
	if f, err := NewFolder("/w/acme/"); err != nil || f.Arg() != "/w/acme" || f.Parent() != "/w" {
		t.Errorf("folder /w/acme/ = %q %q %v", f.Arg(), f.Parent(), err)
	}
	for _, bad := range []string{"", "acme", "./acme", "/", "/w/a\nb", "/w/a\x00b"} {
		if _, err := NewFolder(bad); err == nil {
			t.Errorf("folder %q accepted", bad)
		}
	}
	for _, ok := range []string{"https://example.test/api.git", "name=api,group=g,url=https://example.test/api.git", "host/owner/repo"} {
		if _, err := NewRepoLine(ok); err != nil {
			t.Errorf("repo line %q refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "-x", "--repo", " https://x", "https://x ", "a\tb", strings.Repeat("a", 2049)} {
		if _, err := NewRepoLine(bad); err == nil {
			t.Errorf("repo line %q accepted", bad)
		}
	}
	if _, err := NewRepoLines(nil); err == nil {
		t.Error("no repo lines accepted")
	}
	many := make([]string, MaxRepoLines+1)
	for i := range many {
		many[i] = "r"
	}
	if _, err := NewRepoLines(many); err == nil {
		t.Errorf("%d repo lines accepted", len(many))
	}
	if r, err := NewRepoLines(many[:MaxRepoLines]); err != nil || len(r.Lines()) != MaxRepoLines {
		t.Errorf("%d repo lines = %v", MaxRepoLines, err)
	}
}

func TestMakeRunsFromTheParentWithTheFixedShape(t *testing.T) {
	bin := recordingNiwa(t, "{\"a\":1}\n{\"b\":2}\n", 0)
	parent := t.TempDir()
	folder := filepath.Join(parent, "acme")
	name, f, repos := mustMake(t, "acme", folder, "https://example.test/api.git", "name=web,group=g,url=https://example.test/web.git")
	lines, wait := Runner{SearchPath: []string{"/bin", "/usr/bin", bin}}.Make(context.Background(), testGrace, name, f, repos)
	got, res := collect(lines, wait)
	if res != (StreamResult{}) {
		t.Fatalf("result %+v, want a clean exit", res)
	}
	if !slices.Equal(got, []string{`{"a":1}`, `{"b":2}`}) {
		t.Fatalf("lines %q", got)
	}
	want := []string{"workspace", "make", "--json", "--repo", "https://example.test/api.git", "--repo", "name=web,group=g,url=https://example.test/web.git", "acme", folder}
	if args := strings.Split(strings.TrimSuffix(readBeside(t, bin, "args"), "\n"), "\n"); !slices.Equal(args, want) {
		t.Fatalf("niwa saw %q, want %q", args, want)
	}
	if dir := strings.TrimSpace(readBeside(t, bin, "dir")); !sameDir(t, dir, parent) {
		t.Fatalf("niwa ran in %s, want %s", dir, parent)
	}
}

// TestMakeReadsAHostAsAWebAddress: niwa hands a line to git, which reads
// host/owner/repo as a local path. A make asks for it over https, unless
// something in the folder niwa runs from has the host's name.
func TestMakeReadsAHostAsAWebAddress(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"github.com/owner/repo.git", "https://github.com/owner/repo.git"},
		{"github.com/owner/repo", "https://github.com/owner/repo"},
		{"github.com/owner/.github", "https://github.com/owner/.github"},
		{"git.example.test/group/sub/repo.git", "https://git.example.test/group/sub/repo.git"},
		{"url=github.com/owner/repo.git", "url=https://github.com/owner/repo.git"},
		{"name=api,group=g,url=github.com/owner/repo.git", "name=api,group=g,url=https://github.com/owner/repo.git"},
		// Forms git reads already, and local paths, are left as they are.
		{"https://github.com/owner/repo.git", ""},
		{"http://github.com/owner/repo.git", ""},
		{"ssh://git@github.com/owner/repo.git", ""},
		{"file:///srv/github.com/owner/repo.git", ""},
		{"git@github.com:owner/repo.git", ""},
		{"github.com:owner/repo.git", ""},
		{"github.com:8443/owner/repo.git", ""},
		{"git@github.com/owner/repo.git", ""},
		{"name=api,url=git@github.com:owner/repo.git", ""},
		{"/srv/github.com/owner/repo.git", ""},
		{"./github.com/owner/repo.git", ""},
		{"../github.com/owner/repo.git", ""},
		{"~/github.com/owner/repo.git", ""},
		{"host/owner/repo", ""},
		{"vendor/github.com/owner/repo.git", ""},
		{"repo.git", ""},
		{"github.com/repo.git", ""},
		{"github.com/../owner/repo.git", ""},
		{"github.com//repo.git", ""},
		{".cache/owner/repo.git", ""},
		{"v1.2/owner/repo.git", ""},
		// Folders beside the one being made, named like a host.
		{"local.test/owner/repo.git", ""},
		{"local.test/owner/missing.git", ""},
		{"name=api,url=local.test/owner/repo.git", ""},
		{"linked.test/owner/repo.git", ""},
	} {
		t.Run(c.line, func(t *testing.T) {
			if c.want == "" {
				c.want = c.line
			}
			bin := recordingNiwa(t, "{}\n", 0)
			parent := t.TempDir()
			if err := os.MkdirAll(filepath.Join(parent, "local.test", "owner", "repo.git"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("nowhere", filepath.Join(parent, "linked.test")); err != nil {
				t.Fatal(err)
			}
			name, f, repos := mustMake(t, "acme", filepath.Join(parent, "acme"), c.line)
			_, res := collect(Runner{SearchPath: []string{"/bin", "/usr/bin", bin}}.Make(context.Background(), testGrace, name, f, repos))
			if res != (StreamResult{}) {
				t.Fatalf("result %+v, want a clean exit", res)
			}
			args := strings.Split(strings.TrimSuffix(readBeside(t, bin, "args"), "\n"), "\n")
			if len(args) != 7 || args[4] != c.want {
				t.Errorf("niwa saw %q, want the repository %q", args, c.want)
			}
			// The record a failed make keeps shows what the person typed.
			if got := repos.Lines(); len(got) != 1 || got[0] != c.line {
				t.Errorf("Lines = %q, want %q as typed", got, c.line)
			}
		})
	}
}

func TestMakeStreamEnds(t *testing.T) {
	name, f, repos := mustMake(t, "acme", filepath.Join(t.TempDir(), "acme"), "r")
	long := strings.Repeat("x", MaxLine+1)
	cases := []struct {
		what  string
		out   string
		code  int
		lines int
		cut   bool
	}{
		{"exit code", "{}\n", 3, 1, false},
		{"no newline at the end", "{}\n{\"half\"", 0, 1, true},
		{"a line over the limit", "{}\n" + long + "\n{}\n", 0, 1, true},
		{"a line at the limit", strings.Repeat("y", MaxLine) + "\n", 0, 1, false},
	}
	for _, c := range cases {
		bin := recordingNiwa(t, c.out, c.code)
		got, res := collect(Runner{SearchPath: []string{"/bin", "/usr/bin", bin}}.Make(context.Background(), testGrace, name, f, repos))
		if len(got) != c.lines || res.Cut != c.cut || res.ExitCode != c.code || res.Err != nil || res.Cancelled {
			t.Errorf("%s: %d lines, result %+v; want %d lines, cut %v, exit %d", c.what, len(got), res, c.lines, c.cut, c.code)
		}
	}
}

func TestMakeWithNoNiwaFailsToStart(t *testing.T) {
	name, f, repos := mustMake(t, "acme", filepath.Join(t.TempDir(), "acme"), "r")
	got, res := collect(Runner{SearchPath: []string{t.TempDir()}}.Make(context.Background(), testGrace, name, f, repos))
	if len(got) != 0 || res.Err == nil {
		t.Fatalf("no niwa gave %q %+v, want an error", got, res)
	}
	got, res = collect(Runner{SearchPath: []string{t.TempDir()}}.Make(context.Background(), testGrace, WorkspaceName{}, f, repos))
	if len(got) != 0 || res.Err == nil {
		t.Fatalf("an empty name gave %q %+v, want an error", got, res)
	}
}

func TestMakeCancelEndsTheProcessGroup(t *testing.T) {
	// The child sleep stands in for git: ending the make must end it too,
	// or the wait would hang on the pipe it holds open.
	dir := fakeNiwa(t, "echo '{}'\nsleep 60 &\nsleep 60\n")
	name, f, repos := mustMake(t, "acme", filepath.Join(t.TempDir(), "acme"), "r")
	ctx, cancel := context.WithCancel(context.Background())
	lines, wait := Runner{SearchPath: []string{"/bin", "/usr/bin", dir}}.Make(ctx, testGrace, name, f, repos)
	if l := <-lines; string(l) != "{}" {
		t.Fatalf("first line %q", l)
	}
	cancel()
	done := make(chan StreamResult, 1)
	go func() { done <- func() StreamResult { _, r := collect(lines, wait); return r }() }()
	select {
	case res := <-done:
		if !res.Cancelled {
			t.Fatalf("result %+v, want cancelled", res)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the make didn't end within 10 seconds of its cancel")
	}
}

func TestRepoName(t *testing.T) {
	for _, ok := range []string{"web", "a.b_c-1", strings.Repeat("a", 128)} {
		if n, err := NewRepoName(ok); err != nil || n.Arg() != ok {
			t.Errorf("repo name %q = %q %v", ok, n.Arg(), err)
		}
	}
	for _, bad := range []string{"", "-x", "--json", ".git", ".niwa", "a/b", "a b", "a\nb", strings.Repeat("a", 129)} {
		if _, err := NewRepoName(bad); err == nil {
			t.Errorf("repo name %q accepted", bad)
		}
	}
}

func TestRetryRunsFromTheFolderWithTheFixedShape(t *testing.T) {
	bin := recordingNiwa(t, "{\"a\":1}\n", 7)
	folder := t.TempDir()
	name, f, _ := mustMake(t, "acme", folder, "r")
	repo, err := NewRepoName("web")
	if err != nil {
		t.Fatal(err)
	}
	got, res := collect(Runner{SearchPath: []string{"/bin", "/usr/bin", bin}}.Retry(context.Background(), testGrace, f, name, repo))
	if !slices.Equal(got, []string{`{"a":1}`}) || res.ExitCode != 7 || res.Err != nil || res.Cut {
		t.Fatalf("lines %q, result %+v", got, res)
	}
	want := []string{"workspace", "retry", "--json", "acme", "web"}
	if args := strings.Split(strings.TrimSuffix(readBeside(t, bin, "args"), "\n"), "\n"); !slices.Equal(args, want) {
		t.Fatalf("niwa saw %q, want %q", args, want)
	}
	if dir := strings.TrimSpace(readBeside(t, bin, "dir")); !sameDir(t, dir, folder) {
		t.Fatalf("niwa ran in %s, want %s", dir, folder)
	}

	got, res = collect(Runner{SearchPath: []string{bin}}.Retry(context.Background(), testGrace, f, name, RepoName{}))
	if len(got) != 0 || res.Err == nil {
		t.Fatalf("an empty repository gave %q %+v, want an error", got, res)
	}
}
