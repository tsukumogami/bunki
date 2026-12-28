package main

import (
	"context"
	"encoding/json"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/skills"
	"github.com/tsukumogami/bunki/core/tools/fixture"
)

// TestRefusedBeforeAnythingStarts gives each reason not to run: exit 2, a
// message that says what to put right, and nothing started.
func TestRefusedBeforeAnythingStarts(t *testing.T) {
	refused := `{"schema":"niwa.authority.check/v1","state":%q}`
	state := func(word string) string { return strings.Replace(refused, "%q", `"`+word+`"`, 1) }
	without := func(name string) func(*bench) {
		return func(b *bench) {
			bin := b.t.TempDir()
			for _, tool := range []string{"niwa", "koto", "git"} {
				if tool == name {
					continue
				}
				for _, dir := range filepath.SplitList(strings.TrimPrefix(b.environ[0], "PATH=")) {
					path := filepath.Join(dir, tool)
					if _, err := os.Stat(path); err == nil {
						if err := os.Symlink(path, filepath.Join(bin, tool)); err != nil {
							b.t.Fatal(err)
						}
						break
					}
				}
			}
			b.setenv("PATH", bin)
		}
	}
	for _, c := range []struct {
		name string
		set  func(*bench)
		says string
		asks bool // niwa authority check is run
	}{
		{"a change outside docs", func(b *bench) { b.write(filepath.Join(b.checkout, "go.mod"), "module other\n") }, "commit them or put them away", false},
		{"a new file outside docs", func(b *bench) { b.write(filepath.Join(b.checkout, "new.go"), "package x\n") }, "commit them or put them away", false},
		{"no caller's key", func(b *bench) { b.setenv(callerKey, "") }, callerKey + " isn't set", false},
		{"no niwa", without("niwa"), "niwa isn't on the search path", false},
		{"no koto", without("koto"), "koto isn't on the search path", false},
		{"no git", without("git"), "git isn't on the search path", false},
		{"no session id", func(b *bench) { b.setenv("CLAUDE_CODE_SESSION_ID", "") }, "CLAUDE_CODE_SESSION_ID is missing", false},
		{"a session id in capitals", func(b *bench) { b.setenv("CLAUDE_CODE_SESSION_ID", strings.ToUpper(caller)) }, "isn't a lower-case UUID", false},
		{"the wrong --instance", func(b *bench) {
			b.instance = b.t.TempDir()
			b.answer("authority.check.stdout.txt", state("not-dispatched"))
		}, "pass --instance with a folder in the session's own instance", true},
		{"a record niwa can't use", func(b *bench) { b.answer("authority.check.stdout.txt", state("record-unusable")) }, "run this from another dispatched session", true},
		{"a state it doesn't know", func(b *bench) { b.answer("authority.check.stdout.txt", state("other")) }, "a state this command doesn't know", true},
		{"a check that fails", func(b *bench) { b.answer("authority.check.exit.txt", "1") }, "niwa authority check didn't answer", true},
		{"an answer that isn't JSON", func(b *bench) { b.answer("authority.check.stdout.txt", "state: bound") }, "a form this command doesn't know", true},
		{"an answer of another schema", func(b *bench) {
			b.answer("authority.check.stdout.txt", `{"schema":"niwa.authority.check/v2","state":"bound"}`)
		}, "a form this command doesn't know", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBench(t)
			c.set(b)
			if code := b.run(context.Background()); code != 2 {
				t.Errorf("exit %d, want 2", code)
			}
			out := b.out.String()
			if !strings.Contains(out, c.says) || !strings.Contains(out, "nothing was started") {
				t.Errorf("it printed:\n%s\nwant it to say %q, and that nothing was started", out, c.says)
			}
			if strings.Contains(strings.ToLower(out), caller) || strings.Contains(out, "authority.check/") {
				t.Errorf("it printed the session's id or niwa's own answer:\n%s", out)
			}
			calls := b.calls()
			if c.asks {
				want := []string{"authority", "check", "--json", "--session", caller, "-C", b.instance}
				if len(calls) != 1 || !slices.Equal(calls[0].Args, want) {
					t.Errorf("niwa was run with %v, want %q alone", calls, want)
				}
			} else if len(calls) != 0 {
				t.Errorf("niwa was run with %v, want no run", calls)
			}
			// The next thing the run would do is build or start bunki-core,
			// and it says so.
			if strings.Contains(out, "bunki-core") {
				t.Errorf("it got as far as bunki-core:\n%s", out)
			}
			if b.record() != "" {
				t.Errorf("it wrote a record:\n%s", b.record())
			}
			if _, err := os.Stat(b.work); !os.IsNotExist(err) {
				t.Errorf("its folder is still there (%v)", err)
			}
		})
	}
}

// TestVersionsHaveToBeReleased refuses a run whose record couldn't name what
// was tried.
func TestVersionsHaveToBeReleased(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(*bench)
		says string
	}{
		{"a development niwa", func(b *bench) {
			if err := b.l.SetNiwaVersion(fixture.DevNiwaVersion); err != nil {
				b.t.Fatal(err)
			}
		}, "niwa --version doesn't name a released version"},
		{"a development koto", func(b *bench) {
			b.write(filepath.Join(b.l.KotoDir, "version.stdout.txt"), "koto 0.61.1-dev (5e9474c6)\n")
		}, "koto version doesn't name a released version"},
		{"no shirabe", func(b *bench) {
			b.write(filepath.Join(b.l.ClaudeHome, "plugins", "installed_plugins.json"), `{"version":2,"plugins":{}}`)
		}, "no shirabe is in Claude Code's record of installed plugins"},
		// bunki would offer the development one's skills, so the released one
		// beside it isn't what the run would try.
		{"a development shirabe beside a released one", func(b *bench) {
			b.write(filepath.Join(b.l.ClaudeHome, "plugins", "installed_plugins.json"), `{"version":2,"plugins":{"shirabe@one":[
				{"scope":"user","version":"0.70.0","installPath":"/p/0.70.0"},
				{"scope":"user","version":"0.71.0-dev","installPath":"/p/dev"}]}}`)
		}, "the shirabe bunki takes its skills from has no released version"},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBench(t)
			c.set(b)
			if code := b.run(context.Background()); code != 2 {
				t.Errorf("exit %d, want 2", code)
			}
			if out := b.out.String(); !strings.Contains(out, c.says) || !strings.Contains(out, "nothing was started") {
				t.Errorf("it printed:\n%s\nwant %q", out, c.says)
			}
			if len(b.verbs("dispatch", "retask", "stop", "cleanup")) != 0 || b.record() != "" {
				t.Errorf("it went on: %v\n%s", b.calls(), b.record())
			}
		})
	}
}

// TestShirabeIsBunkisChoice gives the command and bunki the same records. Each
// install has one skill of its own, so what bunki lists says which it took.
func TestShirabeIsBunkisChoice(t *testing.T) {
	for _, c := range []struct {
		name     string
		installs []install // each InstallPath is the name of its one skill
		want     string
	}{
		{"nothing installed", nil, ""},
		{"a development one at user scope", []install{{"user", "0.70.0", "released"}, {"user", "0.71.0-dev", "dev"}}, "dev"},
		{"user scope ahead of a higher version", []install{{"project", "0.80.0", "project"}, {"user", "0.9.0", "user"}}, "user"},
		{"a user one of no known form", []install{{"project", "0.80.0", "project"}, {"user", "main", "user"}}, "user"},
		{"ten above nine", []install{{"local", "0.9.0", "nine"}, {"project", "0.10.0", "ten"}}, "ten"},
		{"a form not known below the rest", []install{{"local", "1.0", "short"}, {"local", "0.0.1", "low"}}, "low"},
		{"a leading v", []install{{"local", "v0.10.0", "v"}, {"local", "0.9.0", "plain"}}, "v"},
		{"one version twice", []install{{"local", "0.9.0", "b"}, {"local", "0.9.0+x", "a"}}, "a"},
	} {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			installs := slices.Clone(c.installs)
			for i := range installs {
				name := installs[i].InstallPath
				installs[i].InstallPath = filepath.Join(home, name)
				skill := filepath.Join(home, name, "skills", name)
				if err := os.MkdirAll(skill, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("# skill\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			data, err := json.Marshal(map[string]any{"plugins": map[string][]install{
				"shirabe@one": installs,
				"other@one":   {{"user", "9.0.0", filepath.Join(home, "other")}},
			}})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(skills.RecordPath(home)), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(skills.RecordPath(home), data, 0o600); err != nil {
				t.Fatal(err)
			}
			ours := ""
			if path := shirabe(home).InstallPath; path != "" {
				ours = filepath.Base(path)
			}
			if bunkis := strings.Join(skills.List(home), " "); ours != c.want || bunkis != c.want {
				t.Errorf("this command takes %q and bunki %q, want %q", ours, bunkis, c.want)
			}
		})
	}
}

// TestStoppedBeforeTheDispatch gives the reasons that show up after the first
// checks: still exit 2, with niwa never asked to start a session.
func TestStoppedBeforeTheDispatch(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(*bench)
		says string
	}{
		{"a folder in no listed workspace", func(b *bench) { b.instance = b.t.TempDir() }, "no workspace niwa lists holds the folder"},
		{"a bunki-core that doesn't build", func(b *bench) {
			b.coreBin = ""
			// A stand-in, since the real go leaves a program of its own behind
			// that still writes to the test's home folder.
			bin := b.t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
				b.t.Fatal(err)
			}
			b.t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		}, "bunki-core didn't build: try go build"},
		// The bench names a bunki-core that isn't there.
		{"a bunki-core that doesn't start", func(*bench) {}, "bunki-core didn't start, so no session was started"},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBench(t)
			c.set(b)
			if code := b.run(context.Background()); code != 2 {
				t.Errorf("exit %d, want 2", code)
			}
			if out := b.out.String(); !strings.Contains(out, c.says) {
				t.Errorf("it printed:\n%s\nwant %q", out, c.says)
			}
			if len(b.verbs("dispatch", "retask", "stop", "cleanup")) != 0 || b.record() != "" {
				t.Errorf("it went on: %v\n%s", b.calls(), b.record())
			}
			if _, err := os.Stat(b.work); !os.IsNotExist(err) {
				t.Errorf("its folder is still there (%v)", err)
			}
		})
	}
}

// TestChecksThatHang ends a run whose checks don't come back, long before
// anything is started.
func TestChecksThatHang(t *testing.T) {
	b := newBench(t)
	clock := newHandClock()
	b.clock = clock
	b.answer("authority.check.sleep.txt", "600")
	code := make(chan int, 1)
	go func() { code <- b.run(context.Background()) }()
	waitFor(t, "niwa authority check", func() bool { return len(b.calls()) == 1 })
	clock.Advance(b.lim.prepare)
	if got := <-code; got != 2 {
		t.Errorf("exit %d, want 2", got)
	}
	if out := b.out.String(); !strings.Contains(out, "the checks and the build weren't over in 5m0s") || !strings.Contains(out, "nothing was started") {
		t.Errorf("it printed:\n%s", out)
	}
}

// TestStoppedAsTheStepsBegin gives a run a signal between bunki-core's start
// and the dispatch: no session is asked for, looked for or said to be left.
func TestStoppedAsTheStepsBegin(t *testing.T) {
	b := newBench(t)
	if err := b.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	h, err := newHand(b.tool)
	if err != nil {
		t.Fatal(err)
	}
	before := len(b.calls())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if code := h.carryOut(ctx); code != 2 {
		t.Errorf("exit %d, want 2", code)
	}
	if calls := b.calls()[before:]; len(calls) != 0 || b.record() != "" {
		t.Errorf("it went on: %v\n%s", calls, b.record())
	}
	out := b.out.String()
	if !strings.Contains(out, "the run was stopped before the session was started") || !strings.Contains(out, "no session was started") || !strings.Contains(out, "stopped by a signal, so no record was written") ||
		strings.Contains(out, "may still be") {
		t.Errorf("it printed:\n%s", out)
	}
}

// TestDispatchWithNoID takes a dispatch that gave no session's id through the
// removal. niwa lists one of the run's name each time, and it's neither stopped
// nor removed: a name doesn't say whose session it is. The run says what to
// look for, and repeats nothing niwa printed but its reasons.
func TestDispatchWithNoID(t *testing.T) {
	const (
		none    = "there should be no session: niwa answered that it started none"
		left    = "a session may be left"
		unknown = "Claude Code may still be running it where niwa can't stop it: end it by hand"
		stays   = "the session may still be there" // said only of a session whose id is known
	)
	for _, c := range []struct {
		name   string
		answer string
		says   []string
		never  []string
	}{
		{"refused", refusing("workspace-busy"),
			[]string{"niwa refused to start the session: workspace-busy\n", "so there was none to remove", none}, []string{left, unknown}},
		// niwa's word for any other error, some of which come after the launch.
		{"failed", refusing("failed"),
			[]string{"niwa failed while it was starting the session", "doesn't say whether it had started the session", left}, []string{"refused", none, unknown}},
		// This one always comes after the session was launched.
		{"launched but not known", refusing("session-unknown"),
			[]string{"niwa started the session but couldn't say which it is, so this run couldn't remove it", left, unknown}, []string{"refused", none}},
		{"an answer that can't be read", "advice niwa gives",
			[]string{"niwa didn't answer with a started session's id", "so none was removed and one may be left", left}, []string{"refused", none, unknown}},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBench(t)
			b.clock = newHandClock()
			if err := b.check(context.Background()); err != nil {
				t.Fatal(err)
			}
			h, err := newHand(b.tool)
			if err != nil {
				t.Fatal(err)
			}
			b.answer("dispatch.stdout.txt", c.answer)
			b.answer("dispatch.exit.txt", "1")
			b.list(listedName(h))
			b.out.forget()
			if code := h.carryOut(context.Background()); code != 2 || b.record() != "" {
				t.Errorf("exit %d, want 2 and no record; it wrote:\n%s", code, b.record())
			}
			if after := b.verbs("retask", "stop", "cleanup"); len(after) != 0 {
				t.Errorf("niwa was run with %v, want no command about a session this run has no id for", after)
			}
			out := b.out.String()
			for _, want := range append(c.says, "so no record was written", "a name that starts with "+listedStart(h.name)+",") {
				if !strings.Contains(out, want) {
					t.Errorf("it printed:\n%s\nwant %q", out, want)
				}
			}
			for _, never := range append(c.never, stays, "force", "niwa gives") {
				if strings.Contains(out, never) {
					t.Errorf("it printed %q:\n%s", never, out)
				}
			}
		})
	}
}

// TestDispatchIsToldToStop ends a dispatch in a way niwa can clean up after.
func TestDispatchIsToldToStop(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "niwa")
	script := "#!/bin/sh\ntrap ': >\"" + dir + "/cleaned\"; exit 130' TERM\n: >\"" + dir + "/up\"\nwhile :; do sleep 0.05; done\n"
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	there := func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, name))
		return err == nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ended := make(chan error, 1)
	go func() {
		_, _, err := newNiwa(path, []string{"HOME=" + dir}, []string{"/bin", "/usr/bin"}, "stand-in-key").call(ctx, dir, nil, dispatchCommand("a-name", "a prompt"))
		ended <- err
	}()
	waitFor(t, "the dispatch to run", func() bool { return there("up") })
	cancel()
	if err := <-ended; err == nil {
		t.Error("a dispatch that was cut short gave no error")
	}
	if !there("cleaned") {
		t.Error("the dispatch was ended with no chance to take back what it had made")
	}
}

// TestCallerKeyIsForNiwa keeps the caller's key out of what koto is given.
func TestCallerKeyIsForNiwa(t *testing.T) {
	n := newNiwa("niwa", []string{callerKey + "=stand-in-key", "HOME=/h"}, nil, "stand-in-key")
	key := func(kv string) bool { return strings.HasPrefix(kv, callerKey+"=") }
	if !slices.ContainsFunc(n.env, key) || slices.ContainsFunc(n.keyless, key) {
		t.Errorf("niwa is given %q, and koto %q", n.env, n.keyless)
	}
}

// TestDataFolderIsPrivate holds the mode of the folder this run's bunki-core
// keeps its credential and its socket in.
func TestDataFolderIsPrivate(t *testing.T) {
	h, err := newHand(newBench(t).tool)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(h.data)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		t.Errorf("the data folder is %v (%v), want a folder of mode 0700", info, err)
	}
}

// TestListIsCovered holds the steps to the "hand:" lines of the list.
func TestListIsCovered(t *testing.T) {
	root, err := fixture.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "docs", "window-list.md"))
	if err != nil {
		t.Fatal(err)
	}
	heading := regexp.MustCompile(`^### ([a-z0-9-]+)$`)
	id := ""
	var listed []string
	for _, line := range strings.Split(string(data), "\n") {
		if m := heading.FindStringSubmatch(line); m != nil {
			id = m[1]
		}
		if strings.HasPrefix(strings.TrimLeft(line, "- "), "hand:") {
			listed = append(listed, id)
		}
	}
	ours := covered()
	for _, id := range listed {
		if !slices.Contains(ours, id) {
			t.Errorf("docs/window-list.md has %q done by hand, and no step covers it", id)
		}
	}
	for _, id := range ours {
		if !slices.Contains(listed, id) {
			t.Errorf("a step covers %q, which docs/window-list.md doesn't have done by hand", id)
		}
	}

	// An entry two steps cover passes only when both did.
	const both = "answer-a-permission-request"
	for _, results := range []map[int]fault{{5: "no"}, {7: "no"}} {
		if entryFault(results, both) != "no" {
			t.Errorf("with %v, %s passed", results, both)
		}
	}
	if f := entryFault(map[int]fault{6: "no"}, both); f != "" {
		t.Errorf("%s failed over a step that doesn't cover it: %s", both, f)
	}
}

// TestOnlyTheCommandAskedFor gives the requests that may be allowed, and those
// that must not be.
func TestOnlyTheCommandAskedFor(t *testing.T) {
	const command = "/tmp/w/hold.sh 1"
	card := func(text string, change func(*pagedata.Card)) *pagedata.Card {
		c := &pagedata.Card{Tool: "Bash", Text: text}
		if change != nil {
			change(c)
		}
		return c
	}
	for text, want := range map[string]bool{
		command:                  true,
		"Command:\n$ " + command: true,
		"Command:\n$ " + command + "\n\nDescription: Hold on":                     true,
		"Command:\n$ " + command + "\n\nTimeout: 120000 ms\nDescription: Hold on": true,
		"Runs in the background: no\n\nCommand:\n$ " + command:                    true,
		"Runs in the background: yes\n\nCommand:\n$ " + command:                   false,
		"Runs outside the sandbox: yes\n\nCommand:\n$ " + command:                 false,
		"Command:\n$ " + command + "\n\nsomething: else":                          false,
		"Command:\n$ " + command + "\nrm -r x":                                    false,
		"Command:\n$ " + command + "0":                                            false,
		"Command:\n$ " + command + " && rm x":                                     false,
		"Command:\n$ " + command + "\n\nDescription: Hold on\nrm x":               false,
		"Command:\n$ rm x; " + command:                                            false,
		"Command:\n$ /tmp/w/hold.sh 2":                                            false,
		"echo " + command:                                                         false,
	} {
		if got := onlyAsks(card(text, nil), command); got != want {
			t.Errorf("a request reading %q: allowed %v, want %v", text, got, want)
		}
	}
	for name, change := range map[string]func(*pagedata.Card){
		"another tool":           func(c *pagedata.Card) { c.Tool = "Write" },
		"shortened":              func(c *pagedata.Card) { c.Shortened = true },
		"kept whole in a file":   func(c *pagedata.Card) { c.FullText = "x" },
		"about bunki's own data": func(c *pagedata.Card) { c.TouchesBunki = true },
	} {
		if onlyAsks(card(command, change), command) {
			t.Errorf("a request that is %s would be allowed", name)
		}
	}
	h := &hand{tool: &tool{}, script: "/tmp/w/hold.sh", asked: []int{1}, allowed: map[int]bool{}}
	if !h.known(card(command, nil)) || h.known(card("/tmp/w/hold.sh 2", nil)) {
		t.Error("only a command already asked for is one the run knows")
	}
	h.allowed[1] = true
	if h.known(card(command, nil)) {
		t.Error("a second request for a command already allowed is one the run knows")
	}
}

// refusing is niwa's refusal of a cleanup, blocked by each reason given.
func refusing(reason string, blockers ...string) string {
	var list []string
	for _, b := range blockers {
		processes := ""
		if b == instanceInUse {
			processes = `,"processes":[{"pid":4300,"command":"/opt/private/tools/node --token=secret"}]`
		}
		list = append(list, `{"reason":"`+b+`","detail":"advice niwa gives"`+processes+`}`)
	}
	return `{"schema":"niwa.refusal/v1","reason":"` + reason + `","detail":"--force would discard it","blockers":[` + strings.Join(list, ",") + `]}`
}

// TestPasses holds what a cleanup is run again after to two of niwa's reason
// words, and nothing beside them.
func TestPasses(t *testing.T) {
	for name, c := range map[string]struct {
		answer        string
		passes, inUse bool
	}{
		"a program":                            {refusing(instanceInUse, instanceInUse), true, true},
		"a program, with no blocker listed":    {refusing(instanceInUse), true, true},
		"the check":                            {refusing(removalGate, removalGate), true, false},
		"the check, with no blocker listed":    {refusing(removalGate), true, false},
		"both":                                 {refusing(removalGate, removalGate, instanceInUse), true, true},
		"both, the program first":              {refusing(instanceInUse, instanceInUse, removalGate), true, true},
		"both and unpushed work":               {refusing(removalGate, removalGate, instanceInUse, "unpushed-commits"), false, false},
		"unpushed work first":                  {refusing("unpushed-commits", removalGate), false, false},
		"another reason over the same blocker": {refusing("unpushed-commits", instanceInUse), false, false},
		"another reason alone":                 {refusing("unpushed-commits"), false, false},
		"a blocker with no reason":             {refusing(removalGate, removalGate, ""), false, false},
		"a blocker's reason in another form":   {refusing(removalGate, "Removal gate"), false, false},
	} {
		r, ok := refusalIn([]byte(c.answer))
		if !ok {
			t.Fatalf("%s: not a refusal: %s", name, c.answer)
		}
		if passes, inUse := r.passes(); passes != c.passes || inUse != c.inUse {
			t.Errorf("%s: passes %v, in use %v, want %v and %v", name, passes, inUse, c.passes, c.inUse)
		}
	}
}

// removeRecorded is h.remove, and holds what the record then says of it to the
// form the release's check reads that line by.
func removeRecorded(ctx context.Context, t *testing.T, h *hand) removal {
	t.Helper()
	root, err := fixture.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(filepath.Join(root, "scripts", "check-window-record.sh"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^removal_form="(.*)\\\$"$`).FindSubmatch(script)
	if m == nil {
		t.Fatal("scripts/check-window-record.sh has no removal_form")
	}
	id := regexp.MustCompile(`(?m)^session_form='(.*)'$`).FindSubmatch(script)
	if id == nil {
		t.Fatal("scripts/check-window-record.sh has no session_form")
	}
	r := h.remove(ctx)
	if line := r.recorded(h.name); !regexp.MustCompile(string(m[1]) + "$").MatchString(line) {
		t.Errorf("the release's check doesn't take %q", line)
	} else if regexp.MustCompile(string(id[1])).MatchString(line) {
		t.Errorf("the release's check takes %q for one with a session's full id in it", line)
	}
	return r
}

// TestRecordedRemoval holds the record's line on the removal to its words.
func TestRecordedRemoval(t *testing.T) {
	const name = namePrefix + "0123abcd"
	for _, c := range []struct {
		r    removal
		want string
	}{
		{removal{clean: true}, "removed"},
		{removal{clean: true, fault: listUnseen}, "removed (" + string(listUnseen) + ")"},
		{removal{fault: stillInUse, words: []string{removalGate, instanceInUse}}, "not removed, session " + name + " (removal-gate, instance-in-use)"},
		{removal{fault: "the removal didn't finish in the time kept for it"},
			"not removed, session " + name + " (the removal didn't finish in the time kept for it)"},
	} {
		if got := c.r.recorded(name); got != c.want {
			t.Errorf("%+v is recorded as %q, want %q", c.r, got, c.want)
		}
	}
}

// TestSessionName holds the name the session is dispatched as to one niwa takes
// whole. niwa makes a slug of it, which leaves lower-case letters, digits and
// single underscores between them as they are, and cuts that at 40 characters
// (Slug and MaxSlugRunes in niwa's internal/provision).
func TestSessionName(t *testing.T) {
	h, _ := newTalk(t)
	if !regexp.MustCompile(`^throwaway_dont_approve(_[a-z0-9]+)+_[0-9a-f]{8}$`).MatchString(h.name) {
		t.Errorf("the session is named %q, want throwaway_dont_approve_, what it's for and eight digits", h.name)
	}
	if len(h.name) > 40 {
		t.Errorf("the name %q has %d characters, and niwa cuts one at 40", h.name, len(h.name))
	}
}

// TestListedAs holds which names in niwa's list the removal takes for this run's
// session. A name isn't enough to remove one: the id has to be the run's too.
func TestListedAs(t *testing.T) {
	const listed = "throwaway_dont_approve_handrun_0123abcd"
	for _, name := range []string{namePrefix + "0123abcd", "throwaway-dont-approve-handrun-0123abcd"} {
		if !listedAs(name, listed+"-"+suffix) {
			t.Errorf("%s isn't found under %s", name, listed+"-"+suffix)
		}
		for what, other := range map[string]string{
			"other digits":                  "throwaway_dont_approve_handrun_0123abce-" + suffix,
			"another purpose":               "throwaway_dont_approve_held_0123abcd-" + suffix,
			"the name before this one":      "bunki_release_check_0123abcd-" + suffix,
			"a longer name":                 listed + "_more-" + suffix,
			"a longer name, with no break":  listed + "e-" + suffix,
			"a name with something ahead":   "my_" + listed + "-" + suffix,
			"a name niwa has shortened":     "throwaway_dont_approve_handrun_0123abc-" + suffix,
			"no suffix":                     listed,
			"an empty suffix":               listed + "-",
			"a suffix with a second hyphen": listed + "-more-" + suffix,
		} {
			if listedAs(name, other) {
				t.Errorf("%s: %s is taken for %s", what, other, name)
			}
		}
	}
}

// TestRemoval removes, or gives up on, a session already started.
func TestRemoval(t *testing.T) {
	started := func(t *testing.T) (*bench, *hand, *handClock) {
		t.Helper()
		b := newBench(t)
		clock := newHandClock()
		b.clock = clock
		if err := b.check(context.Background()); err != nil {
			t.Fatal(err)
		}
		h, err := newHand(b.tool)
		if err != nil {
			t.Fatal(err)
		}
		h.dispatched = true
		h.session = session{task: dispatchID, id: sessionID, path: b.instancePath()}
		b.list(listedName(h))
		b.out.forget()
		return b, h, clock
	}
	verbs := func(t *testing.T, b *bench, stops, cleanups int) {
		t.Helper()
		b.onlyOurs()
		if s, c := len(b.verbs("stop")), len(b.verbs("cleanup")); s != stops || c != cleanups {
			t.Errorf("niwa was asked to stop %d times and clean up %d times, want %d and %d", s, c, stops, cleanups)
		}
	}
	// left checks what is said of a session that stays: what is in the way and
	// the plain command. niwa's advice stands only in a line that says it's
	// niwa's, and the arguments of the programs its answer lists in none. That
	// holds for the answer alone: niwa's error text can name one with them.
	left := func(t *testing.T, b *bench, says ...string) {
		t.Helper()
		out := b.out.String()
		for _, want := range append(says, "couldn't confirm that session "+sessionID+" was removed: ", "niwa cleanup -- "+sessionID) {
			if !strings.Contains(out, want) {
				t.Errorf("it printed:\n%s\nwant %q", out, want)
			}
		}
		for _, never := range []string{"secret", "/opt/private", "4300"} {
			if strings.Contains(out, never) {
				t.Errorf("it printed %q:\n%s", never, out)
			}
		}
		for line := range strings.SplitSeq(out, "\n") {
			if strings.HasPrefix(line, "hand-run: niwa stop said: ") || strings.HasPrefix(line, "hand-run: niwa cleanup said: ") {
				continue
			}
			for _, never := range []string{"force", "kill", "advice"} {
				if strings.Contains(line, never) {
					t.Errorf("it printed %q as its own words: %s", never, line)
				}
			}
		}
	}
	// said are the lines that quote niwa on verb.
	said := func(b *bench, verb string) []string {
		var lines []string
		for line := range strings.SplitSeq(b.out.String(), "\n") {
			if words, ok := strings.CutPrefix(line, "hand-run: niwa "+verb+" said: "); ok {
				lines = append(lines, words)
			}
		}
		return lines
	}

	t.Run("a program that lets go", func(t *testing.T) {
		b, h, clock := started(t)
		b.answer("cleanup.stdout.txt", refusing(instanceInUse, instanceInUse))
		b.answer("cleanup.exit.txt", "1")
		clock.slept = func(n int) {
			if n == 3 {
				b.answer("cleanup.stdout.txt", `{"schema":"niwa.cleanup/v1"}`)
				b.answer("cleanup.exit.txt", "0")
			}
		}
		from := clock.Now()
		if r := removeRecorded(context.Background(), t, h); !r.clean {
			t.Errorf("not removed: %s\n%s", r.fault, b.out)
		}
		verbs(t, b, 1, 4)
		if took := clock.Now().Sub(from); took != 30*time.Second {
			t.Errorf("it tried again over %s, want three waits of 10 seconds", took)
		}
		// The session is read back before the stop and before each cleanup, and
		// looked for after the last.
		if read := len(b.verbs("sessions")); read != 6 {
			t.Errorf("niwa's list was read %d times, want 6", read)
		}
	})

	t.Run("a program that doesn't let go, with the repeat turned off", func(t *testing.T) {
		b, h, _ := started(t)
		h.lim.repeat = false
		b.answer("cleanup.stdout.txt", refusing(instanceInUse, instanceInUse))
		b.answer("cleanup.exit.txt", "1")
		if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != "niwa refused to remove the session" {
			t.Errorf("got %+v", r)
		}
		verbs(t, b, 1, 1)
		left(t, b, "in the way, in niwa's words: instance-in-use", "still using its instance: node")
	})

	t.Run("a program that doesn't", func(t *testing.T) {
		b, h, clock := started(t)
		b.answer("cleanup.stdout.txt", refusing(instanceInUse, instanceInUse))
		b.answer("cleanup.exit.txt", "1")
		from := clock.Now()
		r := removeRecorded(context.Background(), t, h)
		if r.clean || r.fault != "a program was still using the session's instance when the wait for it ended" {
			t.Errorf("got %+v", r)
		}
		// A try as the 13 minutes end would be one too late.
		if took := clock.Now().Sub(from); took != 13*time.Minute-10*time.Second {
			t.Errorf("it kept trying for %s, want the last try 10 seconds before 13 minutes", took)
		}
		left(t, b, "in the way, in niwa's words: instance-in-use", "still using its instance: node",
			"a program is still using the session's instance (node): trying again for up to 13m0s\n")
		verbs(t, b, 1, 78)
	})

	// The workspace's check, by itself and beside the program: each is waited
	// for, and told apart.
	const noteInUse = "The removal had to wait for a program that was still using the session's instance."
	const noteCheck = "The removal had to wait for the workspace's own check before a removal."
	for name, c := range map[string]struct {
		refusal string
		note    string
		says    string
		fault   fault // when it never passes
	}{
		"the check": {refusing(removalGate, removalGate), noteCheck,
			"the workspace's check before a removal kept the session: trying again", stillUnchecked},
		"both": {refusing(removalGate, removalGate, instanceInUse), noteInUse,
			"a program is still using the session's instance (node): trying again", stillInUse},
	} {
		t.Run(name+", until it passes", func(t *testing.T) {
			b, h, clock := started(t)
			b.answer("cleanup.stdout.txt", c.refusal)
			b.answer("cleanup.exit.txt", "1")
			clock.slept = func(n int) {
				if n == 3 {
					b.answer("cleanup.stdout.txt", `{"schema":"niwa.cleanup/v1"}`)
					b.answer("cleanup.exit.txt", "0")
				}
			}
			if r := removeRecorded(context.Background(), t, h); !r.clean {
				t.Errorf("not removed: %s\n%s", r.fault, b.out)
			}
			verbs(t, b, 1, 4)
			// Read back before the stop and before each cleanup, and looked for after.
			if read := len(b.verbs("sessions")); read != 6 {
				t.Errorf("niwa's list was read %d times, want 6", read)
			}
			if !slices.Equal(h.notes, []string{c.note}) || !strings.Contains(b.out.String(), c.says) {
				t.Errorf("the notes are %q, want %q; it printed:\n%s\nwant %q", h.notes, c.note, b.out, c.says)
			}
		})
		t.Run(name+", and it never passes", func(t *testing.T) {
			b, h, clock := started(t)
			b.answer("cleanup.stdout.txt", c.refusal)
			b.answer("cleanup.exit.txt", "1")
			from := clock.Now()
			if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != c.fault {
				t.Errorf("got %+v, want %q", r, c.fault)
			}
			if took := clock.Now().Sub(from); took != 13*time.Minute-10*time.Second {
				t.Errorf("it kept trying for %s, want the last try 10 seconds before 13 minutes", took)
			}
			verbs(t, b, 1, 78)
			left(t, b, "in the way, in niwa's words: removal-gate")
		})
	}

	// Another reason doesn't start the wait again, and the fault is the last one's.
	t.Run("a program, then the check, and neither passes", func(t *testing.T) {
		b, h, clock := started(t)
		b.answer("cleanup.stdout.txt", refusing(instanceInUse, instanceInUse))
		b.answer("cleanup.exit.txt", "1")
		clock.slept = func(n int) {
			if n == 40 {
				b.answer("cleanup.stdout.txt", refusing(removalGate, removalGate))
			}
		}
		from := clock.Now()
		if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != stillUnchecked {
			t.Errorf("got %+v, want %q", r, stillUnchecked)
		}
		if took := clock.Now().Sub(from); took != 13*time.Minute-10*time.Second {
			t.Errorf("it kept trying for %s, want the last try 10 seconds before 13 minutes", took)
		}
		verbs(t, b, 1, 78)
		left(t, b, "trying again for up to 13m0s\n", "trying again for up to 6m20s\n")
	})

	// What is in the way can change: each is noted once, and one that doesn't
	// pass by itself ends the wait there.
	t.Run("the check, then a program, then unpushed work", func(t *testing.T) {
		b, h, clock := started(t)
		b.answer("cleanup.stdout.txt", refusing(removalGate, removalGate))
		b.answer("cleanup.exit.txt", "1")
		clock.slept = func(n int) {
			switch n {
			case 2:
				b.answer("cleanup.stdout.txt", refusing(instanceInUse, instanceInUse))
			case 4:
				b.answer("cleanup.stdout.txt", refusing("unpushed-commits", "unpushed-commits"))
			}
		}
		if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != "niwa refused to remove the session" {
			t.Errorf("got %+v", r)
		}
		verbs(t, b, 1, 5)
		left(t, b, "in the way, in niwa's words: unpushed-commits")
		if !slices.Equal(h.notes, []string{noteCheck, noteInUse}) {
			t.Errorf("the notes are %q, want one on each", h.notes)
		}
	})

	t.Run("a program that lets go after nine minutes", func(t *testing.T) {
		b, h, clock := started(t)
		b.answer("cleanup.stdout.txt", refusing(instanceInUse, instanceInUse))
		b.answer("cleanup.exit.txt", "1")
		clock.slept = func(n int) {
			if n == 54 {
				b.answer("cleanup.stdout.txt", `{"schema":"niwa.cleanup/v1"}`)
				b.answer("cleanup.exit.txt", "0")
			}
		}
		from := clock.Now()
		if r := removeRecorded(context.Background(), t, h); !r.clean {
			t.Errorf("not removed: %s\n%s", r.fault, b.out)
		}
		if took := clock.Now().Sub(from); took != 9*time.Minute {
			t.Errorf("it was removed after %s, want nine minutes", took)
		}
		verbs(t, b, 1, 55)
	})

	// The wait is whole when the steps took all their time. One that begins a
	// minute later still is cut short: it ends at 23:40, a minute before the
	// removal is cut off. The last try is the last thing done.
	for _, c := range []struct {
		begins, last time.Duration
		tries        int
		wait         string
	}{
		{10 * time.Minute, 22*time.Minute + 50*time.Second, 78, "13m0s"},
		{11 * time.Minute, 23*time.Minute + 30*time.Second, 76, "12m40s"},
	} {
		t.Run("a program that doesn't, and a removal that begins at "+c.begins.String(), func(t *testing.T) {
			b, h, clock := started(t)
			b.answer("cleanup.stdout.txt", refusing(instanceInUse, instanceInUse))
			b.answer("cleanup.exit.txt", "1")
			clock.Advance(c.begins)
			if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != stillInUse {
				t.Errorf("got %+v", r)
			}
			if at := clock.Now().Sub(h.from); at != c.last {
				t.Errorf("the last cleanup began at %s, want %s", at, c.last)
			}
			verbs(t, b, 1, c.tries)
			left(t, b, "in the way, in niwa's words: instance-in-use", "trying again for up to "+c.wait+"\n")
		})
	}

	// With no time left for a wait, the cleanup is still tried once.
	t.Run("a removal that begins in the minute kept free", func(t *testing.T) {
		b, h, clock := started(t)
		b.answer("cleanup.stdout.txt", refusing(instanceInUse, instanceInUse))
		b.answer("cleanup.exit.txt", "1")
		clock.Advance(24 * time.Minute)
		if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != stillInUse {
			t.Errorf("got %+v", r)
		}
		verbs(t, b, 1, 1)
		if at := clock.Now().Sub(h.from); at != 24*time.Minute || strings.Contains(b.out.String(), "trying again") {
			t.Errorf("it ended at %s, want no wait; it printed:\n%s", at, b.out)
		}
	})

	// The list is read again five times after the 77th wait, up to the 13
	// minutes, so the cleanup that wait was for isn't tried.
	t.Run("a program that doesn't, and a list slow to come", func(t *testing.T) {
		b, h, clock := started(t)
		b.answer("cleanup.stdout.txt", refusing(instanceInUse, instanceInUse))
		b.answer("cleanup.exit.txt", "1")
		clock.slept = func(n int) {
			switch n {
			case 77:
				b.answer("stdout.txt", "advice niwa gives")
			case 82:
				b.list(listedName(h))
			}
		}
		from := clock.Now()
		if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != stillInUse {
			t.Errorf("got %+v", r)
		}
		if took := clock.Now().Sub(from); took != 13*time.Minute {
			t.Errorf("it kept trying for %s, want 13 minutes", took)
		}
		left(t, b, "in the way, in niwa's words: instance-in-use", "still using its instance: node")
		verbs(t, b, 1, 77)
	})

	for name, c := range map[string]struct {
		refusal string
		fault   fault
		says    string
	}{
		"unpushed work":                {refusing("unpushed-commits", "unpushed-commits"), "niwa refused to remove the session", "unpushed-commits"},
		"a program and something else": {refusing(instanceInUse, instanceInUse, "uncommitted-changes"), "niwa refused to remove the session", "instance-in-use, uncommitted-changes"},
		"the check, a program and something else": {refusing(removalGate, removalGate, instanceInUse, "uncommitted-changes"),
			"niwa refused to remove the session", "removal-gate, instance-in-use, uncommitted-changes"},
		"the check and a blocker with no reason": {refusing(removalGate, removalGate, ""), "niwa refused to remove the session", "removal-gate"},
		"an answer that can't be read":           {"advice niwa gives", "niwa didn't answer that it removed the session", ""},
		"a refusal of a form not known":          {`{"schema":"niwa.refusal/v2","reason":"instance-in-use"}`, "niwa didn't answer that it removed the session", ""},
	} {
		t.Run("not removed over "+name, func(t *testing.T) {
			b, h, _ := started(t)
			b.answer("cleanup.stdout.txt", c.refusal)
			b.answer("cleanup.exit.txt", "1")
			if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != c.fault {
				t.Errorf("got %+v, want %q", r, c.fault)
			}
			verbs(t, b, 1, 1)
			left(t, b, c.says)
		})
	}

	// Cleanup had begun to remove things, so it isn't tried again. The folder is
	// said to be gone only when it was looked for and wasn't there.
	const unfinished = `{"schema":"niwa.refusal/v1","reason":"cleanup-incomplete",` +
		`"detail":"cleanup stopped at the session-record: the command didn't succeed",` +
		`"records":[{"name":"instance","outcome":"removed"},{"name":"session-record","outcome":"failed","reason":"the command didn't succeed"},` +
		`{"name":"lineage","outcome":"kept","reason":"it's still needed"}]}`
	for name, c := range map[string]struct {
		set   func(*testing.T, *bench, *hand)
		fault fault
	}{
		"with the folder gone": {func(*testing.T, *bench, *hand) {}, "niwa removed the session's folder but couldn't finish the removal"},
		"with the folder there": {func(t *testing.T, b *bench, _ *hand) {
			if err := os.Mkdir(b.instancePath(), 0o700); err != nil {
				t.Fatal(err)
			}
		}, "niwa couldn't finish removing the session"},
		"with no folder named": {func(_ *testing.T, _ *bench, h *hand) { h.session.path = "" }, "niwa couldn't finish removing the session"},
	} {
		t.Run("a cleanup that doesn't finish, "+name, func(t *testing.T) {
			b, h, clock := started(t)
			c.set(t, b, h)
			b.answer("cleanup.stdout.txt", unfinished)
			b.answer("cleanup.stderr.txt", "niwa: warning: exited with status 1: what the command said\n")
			b.answer("cleanup.exit.txt", "1")
			from := clock.Now()
			if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != c.fault {
				t.Errorf("got %+v, want %q", r, c.fault)
			}
			if took := clock.Now().Sub(from); took != 0 {
				t.Errorf("it waited %s, want no second try", took)
			}
			verbs(t, b, 1, 1)
			left(t, b, "in the way, in niwa's words: cleanup-incomplete")
			want := []string{"cleanup stopped at the session-record: the command didn't succeed", "lineage: kept: it's still needed",
				"niwa: warning: exited with status 1: what the command said"}
			if got := said(b, "cleanup"); !slices.Equal(got, want) {
				t.Errorf("it quoted niwa with\n%q\nwant\n%q", got, want)
			}
		})
	}

	t.Run("a stop with error text, and an answer that can't be read", func(t *testing.T) {
		b, h, _ := started(t)
		b.answer("stop.stdout.txt", "not an answer")
		b.answer("stop.stderr.txt", "why it stopped\n")
		b.answer("sessions.stderr.txt", "of another command\n")
		if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != "niwa didn't answer that it stopped the session" {
			t.Errorf("got %+v", r)
		}
		if got := said(b, "stop"); !slices.Equal(got, []string{"why it stopped"}) || strings.Contains(b.out.String(), "of another command") {
			t.Errorf("it printed:\n%s\nwant the stop's error text and no other command's", b.out)
		}
	})
	t.Run("a removal that is carried out", func(t *testing.T) {
		b, h, _ := started(t)
		b.answer("stderr.txt", "said in passing\n")
		if r := removeRecorded(context.Background(), t, h); !r.clean || strings.Contains(b.out.String(), "said in passing") {
			t.Errorf("got %+v, and it printed:\n%s", r, b.out)
		}
	})

	// niwa says it removed the session, and what it had to remove is looked for.
	const but = "niwa answered that it removed the session, but "
	const listClear, folderGone = "niwa's list no longer holds the session's id\n", "the folder niwa had named for the session is gone\n"
	for name, c := range map[string]struct {
		set   func(*testing.T, *bench, *hand)
		fault fault
		seen  []string      // what was found to be as it should
		took  time.Duration // reading the list again
	}{
		"the id still listed": {func(_ *testing.T, b *bench, h *hand) {
			b.answer(afterCleanup, b.listDoc("ok", listedName(h)))
		}, but + "its list still holds the session's id", []string{folderGone}, 0},
		"the id listed under another name": {func(_ *testing.T, b *bench, _ *hand) {
			b.answer(afterCleanup, b.listDoc("ok", "another_session-"+suffix))
		}, but + "its list still holds the session's id", []string{folderGone}, 0},
		"a list that can't be read": {func(_ *testing.T, b *bench, _ *hand) {
			b.answer(afterCleanup, "advice niwa gives")
		}, but + "its list of sessions couldn't be read after that", []string{folderGone}, 10 * time.Second},
		"a workspace that can't be read": {func(_ *testing.T, b *bench, _ *hand) {
			b.answer(afterCleanup, b.listDoc("sessions-unreadable"))
		}, but + "its list of sessions couldn't be read after that", []string{folderGone}, 10 * time.Second},
		"a list it refuses": {func(_ *testing.T, b *bench, _ *hand) {
			b.answer(afterCleanup, refusing("not-allowed"))
		}, but + "it refused to list its sessions after that", []string{folderGone}, 0},
		"the folder still there": {func(_ *testing.T, b *bench, _ *hand) {
			b.write(filepath.Join(b.instancePath(), "file"), "x\n")
		}, but + "the folder it had named for the session is still there", []string{listClear}, 0},
		"no folder named": {func(_ *testing.T, _ *bench, h *hand) {
			h.session.path = ""
		}, but + "it had named no absolute path for the session's folder, so that wasn't looked for", []string{listClear}, 0},
		"a relative path named": {func(_ *testing.T, _ *bench, h *hand) {
			h.session.path = "inst-2"
		}, but + "it had named no absolute path for the session's folder, so that wasn't looked for", []string{listClear}, 0},
		"a folder that can't be looked up": {func(_ *testing.T, b *bench, h *hand) {
			file := filepath.Join(b.l.Root, "a-file")
			b.write(file, "x\n")
			h.session.path = filepath.Join(file, "inst-2")
		}, but + "the folder it had named for the session couldn't be looked up", []string{listClear}, 0},
		"both still there": {func(_ *testing.T, b *bench, h *hand) {
			b.answer(afterCleanup, b.listDoc("ok", listedName(h)))
			b.write(filepath.Join(b.instancePath(), "file"), "x\n")
		}, but + "its list still holds the session's id, and the folder it had named for the session is still there", nil, 0},
	} {
		t.Run("a removal niwa says it carried out, with "+name, func(t *testing.T) {
			b, h, clock := started(t)
			c.set(t, b, h)
			from := clock.Now()
			if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != c.fault {
				t.Errorf("got %+v, want %q", r, c.fault)
			}
			if took := clock.Now().Sub(from); took != c.took {
				t.Errorf("it looked again for %s, want %s", took, c.took)
			}
			verbs(t, b, 1, 1)
			left(t, b, c.seen...)
			for _, never := range []string{listClear, folderGone} {
				if !slices.Contains(c.seen, never) && strings.Contains(b.out.String(), never) {
					t.Errorf("it says %q:\n%s", never, b.out)
				}
			}
		})
	}

	// niwa's list, the folder and bunki's list have half a minute together.
	// With the 20 seconds a cleanup took, that fits in the minute kept free.
	t.Run("lists slow to come after the cleanup", func(t *testing.T) {
		b, h, clock := started(t)
		(&page{}).open(t, h) // a bunki that goes on listing the session
		h.session.path = b.instancePath()
		b.answer(afterCleanup, "advice niwa gives")
		clock.slept = func(n int) {
			if n == 4 {
				b.list("")
			}
		}
		from := clock.Now()
		if r := removeRecorded(context.Background(), t, h); !r.clean || r.fault != "bunki's list still holds the session niwa removed" {
			t.Errorf("got %+v, want the session removed and bunki's list still holding it", r)
		}
		if took := clock.Now().Sub(from); took != 30*time.Second || took+20*time.Second > defaults.afterRetries {
			t.Errorf("the looks took %s, want 30 seconds, which with a cleanup of 20 fit in %s", took, defaults.afterRetries)
		}
	})
	t.Run("the same words at each try", func(t *testing.T) {
		b, h, _ := started(t)
		b.answer("cleanup.stdout.txt", refusing(instanceInUse, instanceInUse))
		b.answer("cleanup.stderr.txt", "still in use\n")
		b.answer("cleanup.exit.txt", "1")
		removeRecorded(context.Background(), t, h)
		if got := said(b, "cleanup"); !slices.Contains(got, "still in use") || len(got) != len(slices.Compact(slices.Sorted(slices.Values(got)))) {
			t.Errorf("it quoted niwa with %q, want each line once", got)
		}
	})

	t.Run("a stop niwa refuses", func(t *testing.T) {
		b, h, _ := started(t)
		b.answer("stop.stdout.txt", refusing("session-unreadable"))
		b.answer("stop.exit.txt", "1")
		if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != "niwa refused to stop the session" {
			t.Errorf("got %+v", r)
		}
		verbs(t, b, 1, 0)
		left(t, b, "in the way, in niwa's words: session-unreadable", "niwa stop -- "+sessionID)
	})
	t.Run("a stop whose answer can't be read", func(t *testing.T) {
		b, h, _ := started(t)
		b.answer("stop.stdout.txt", "advice niwa gives")
		if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != "niwa didn't answer that it stopped the session" {
			t.Errorf("got %+v", r)
		}
		verbs(t, b, 1, 0)
		left(t, b, "niwa stop -- "+sessionID)
	})

	// A list that can't be read says nothing about the session, so it's read
	// again, and what is said then is that it couldn't be read.
	t.Run("a list that can't be read for a while", func(t *testing.T) {
		b, h, clock := started(t)
		b.answer("stdout.txt", "advice niwa gives")
		clock.slept = func(n int) {
			if n == 3 {
				b.list(listedName(h))
			}
		}
		if r := removeRecorded(context.Background(), t, h); !r.clean {
			t.Errorf("not removed: %s\n%s", r.fault, b.out)
		}
		verbs(t, b, 1, 1)
	})
	// niwa still answers then, with this workspace's sessions left out.
	t.Run("a workspace niwa can't read for a while", func(t *testing.T) {
		b, h, clock := started(t)
		b.unreadable()
		clock.slept = func(n int) {
			if n == 3 {
				b.list(listedName(h))
			}
		}
		if r := removeRecorded(context.Background(), t, h); !r.clean {
			t.Errorf("not removed: %s\n%s", r.fault, b.out)
		}
		verbs(t, b, 1, 1)
	})
	t.Run("a workspace niwa can't read", func(t *testing.T) {
		b, h, _ := started(t)
		b.unreadable()
		if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != "niwa's list of sessions couldn't be read, so nothing was stopped" {
			t.Errorf("got %+v", r)
		}
		verbs(t, b, 0, 0)
		left(t, b, "niwa stop -- "+sessionID)
	})
	t.Run("a list that can't be read before the stop", func(t *testing.T) {
		b, h, clock := started(t)
		b.answer("stdout.txt", "advice niwa gives")
		from := clock.Now()
		if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != "niwa's list of sessions couldn't be read, so nothing was stopped" {
			t.Errorf("got %+v", r)
		}
		verbs(t, b, 0, 0)
		left(t, b, "niwa stop -- "+sessionID)
		if took := clock.Now().Sub(from); took != 10*time.Second {
			t.Errorf("it read the list again for %s, want 10 seconds", took)
		}
	})
	t.Run("a list niwa refuses", func(t *testing.T) {
		b, h, _ := started(t)
		b.answer("stdout.txt", refusing("not-allowed"))
		b.answer("exit.txt", "1")
		if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != "niwa refused to list its sessions, so nothing was stopped" {
			t.Errorf("got %+v", r)
		}
		verbs(t, b, 0, 0)
		left(t, b, "niwa stop -- "+sessionID)
		if read := len(b.verbs("sessions")); read != 1 {
			t.Errorf("niwa was asked for its list %d times, want no second time after a refusal", read)
		}
	})
	for _, c := range []struct {
		name, answer string
		fault        fault
	}{
		{"can't be read", "advice niwa gives", "niwa's list of sessions couldn't be read, so nothing was removed"},
		{"niwa refuses", refusing("not-allowed"), "niwa refused to list its sessions, so nothing was removed"},
	} {
		t.Run("a list that "+c.name+" after the stop", func(t *testing.T) {
			b, h, _ := started(t)
			b.answer("stop.sleep.txt", "1")
			go func() {
				for len(b.verbs("stop")) == 0 {
					time.Sleep(5 * time.Millisecond)
				}
				b.answer("stdout.txt", c.answer)
			}()
			if r := removeRecorded(context.Background(), t, h); r.clean || r.fault != c.fault {
				t.Errorf("got %+v, want %q", r, c.fault)
			}
			verbs(t, b, 1, 0)
			left(t, b)
		})
	}
	t.Run("a removal whose time is over", func(t *testing.T) {
		b, h, _ := started(t)
		over, cancel := context.WithCancel(context.Background())
		cancel()
		if r := removeRecorded(over, t, h); r.clean || r.fault != "the removal didn't finish in the time kept for it" {
			t.Errorf("got %+v", r)
		}
		verbs(t, b, 0, 0)
		left(t, b, "niwa stop -- "+sessionID)
	})

	// The id and the name are read back before each verb.
	t.Run("the id under another name", func(t *testing.T) {
		b, h, _ := started(t)
		b.list("another_session-" + suffix)
		if r := removeRecorded(context.Background(), t, h); r.clean {
			t.Error("it says it removed a session of another name")
		}
		verbs(t, b, 0, 0)
	})
	t.Run("the name on another id", func(t *testing.T) {
		b, h, _ := started(t)
		b.setList([]map[string]any{b.listed(fixture.SessionID, "", listedName(h), b.l.Instance)})
		if r := removeRecorded(context.Background(), t, h); r.clean {
			t.Error("it says it removed another session")
		}
		verbs(t, b, 0, 0)
	})
	t.Run("the id and the name listed twice", func(t *testing.T) {
		b, h, _ := started(t)
		b.list(listedName(h), listedName(h))
		if r := removeRecorded(context.Background(), t, h); r.clean {
			t.Error("it says it removed a session niwa lists twice")
		}
		verbs(t, b, 0, 0)
	})
	t.Run("another name between the stop and the cleanup", func(t *testing.T) {
		b, h, _ := started(t)
		b.answer("stop.sleep.txt", "1")
		go func() {
			for len(b.verbs("stop")) == 0 {
				time.Sleep(5 * time.Millisecond)
			}
			b.list("another_session-" + suffix)
		}()
		if r := removeRecorded(context.Background(), t, h); r.clean {
			t.Error("it says it removed a session of another name")
		}
		verbs(t, b, 1, 0)
	})
}

// TestNiwasWordsAreHarmless holds what is printed of niwa's own text.
func TestNiwasWordsAreHarmless(t *testing.T) {
	const cut = "(what came before this is left out)"
	for _, c := range []struct {
		name, text string
		want       []string
	}{
		{"nothing", " \n\n", nil},
		{"plain lines", "one\r\n\n  two\tthree\n", []string{"one", "two three"}},
		{"the caller's key", "a stand-in-key b stand-in-key", []string{"a <the caller's key, not printed> b <the caller's key, not printed>"}},
		// Cut first, the end of the key would be left, and no longer be found.
		{"the caller's key where the text is cut", "start stand-in-key" + strings.Repeat("x", shownRunes-5),
			[]string{cut, "nted>" + strings.Repeat("x", shownRunes-5)}},
		{"characters a terminal acts on", "a\x1b[31mb\rc\a\u009bd\u202ee\u2028f\xffg", []string{"a?[31mb?c??d?e?f?g"}},
		{"a long line", "start" + strings.Repeat("é", shownRunes), []string{cut, strings.Repeat("é", shownRunes)}},
		{"many lines", "start\n" + strings.Repeat("x\n", shownLines), append([]string{cut}, slices.Repeat([]string{"x"}, shownLines)...)},
	} {
		if got := shown(c.text, "stand-in-key"); !slices.Equal(got, c.want) {
			t.Errorf("%s: it prints %q, want %q", c.name, got, c.want)
		}
	}

	var kept tail
	for range 3 {
		_, _ = kept.Write([]byte(strings.Repeat("x", keptBytes)))
	}
	_, _ = kept.Write([]byte("the end"))
	if len(kept.kept) != keptBytes || !strings.HasSuffix(string(kept.kept), "xthe end") {
		t.Errorf("it keeps %d bytes, want the last %d", len(kept.kept), keptBytes)
	}
}

// listedName is what niwa lists h's session as.
func listedName(h *hand) string { return strings.ReplaceAll(h.name, "-", "_") + "-" + suffix }

// TestParse holds the command line to its one form.
func TestParse(t *testing.T) {
	work, err := os.MkdirTemp("", workPrefix)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(work)
	made := []string{"--checkout", "/checkout", "--work", work}
	for _, c := range []struct {
		args     []string
		instance string // "" for a refusal
	}{
		{append(slices.Clone(made), "0.12.0"), "/checkout"},
		{append(slices.Clone(made), "0.12.0", "--instance", "/other"), "/other"},
		{append(slices.Clone(made), "--instance", "/other", "0.12.0-rc.1"), "/other"},
		{made, ""},
		{append(slices.Clone(made), "v0.12.0"), ""},
		{append(slices.Clone(made), "0.12.0", "0.13.0"), ""},
		{append(slices.Clone(made), "0.12.0", "--no"), ""},
		{[]string{"--checkout", "/checkout", "0.12.0"}, ""},
		{[]string{"--checkout", "/checkout", "--work", t.TempDir(), "0.12.0"}, ""},
	} {
		var got tool
		err := got.parse(c.args)
		// main removes the folder of a run it refuses, which it knows from work.
		if slices.Contains(c.args, work) && got.work != work {
			t.Errorf("%q leaves the wrapper's folder behind", c.args)
		}
		if (err == nil) != (c.instance != "") || err == nil && (got.instance != c.instance || got.checkout != "/checkout" || got.work != work) {
			t.Errorf("%q gave %+v, %v", c.args, got, err)
		}
	}
}

// TestSignals sends this process each signal that has to end the steps and let
// the removal run, twice, and a broken pipe, which has to end nothing.
func TestSignals(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		ctx := untilSignal()
		if err := syscall.Kill(os.Getpid(), syscall.SIGPIPE); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
			t.Errorf("a broken pipe ended the run before %v", sig)
		case <-time.After(50 * time.Millisecond):
		}
		// Each is waited for, or the second could end the next round's context.
		came := make(chan os.Signal, 2)
		signal.Notify(came, sig)
		for range 2 {
			if err := syscall.Kill(os.Getpid(), sig); err != nil {
				t.Fatal(err)
			}
			select {
			case <-came:
			case <-time.After(10 * time.Second):
				t.Fatalf("%v never came", sig)
			}
		}
		signal.Stop(came)
		select {
		case <-ctx.Done():
		case <-time.After(10 * time.Second):
			t.Errorf("%v didn't end the steps", sig)
		}
	}
}
