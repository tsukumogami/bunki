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
			// The fixture's answers its version itself, so another stands in
			// for it, ahead on the search path.
			bin := b.t.TempDir()
			path := filepath.Join(bin, "niwa")
			b.write(path, "#!/bin/sh\n[ \"$1\" = --version ] && { echo 'niwa dev'; exit; }\nexec '"+filepath.Join(b.l.NiwaDir, "niwa")+"' \"$@\"\n")
			if err := os.Chmod(path, 0o700); err != nil {
				b.t.Fatal(err)
			}
			b.setenv("PATH", bin+string(os.PathListSeparator)+strings.TrimPrefix(b.environ[0], "PATH="))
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
// removal. What is said of the session then comes from niwa's list, and from
// niwa's reasons, but nothing else niwa printed is repeated.
func TestDispatchWithNoID(t *testing.T) {
	const (
		inWords = "in its words: workspace-busy\n"
		nothing = "niwa refused to start the session and lists none of its name, so there was nothing to remove"
		unclear = "niwa refused to start the session, but its list doesn't settle whether one of its name is running"
		stays   = "the session may still be there" // said only of a session whose id is known
		advice  = "look for that name in niwa sessions"
		unknown = "Claude Code may still be running the session niwa started, and niwa can't stop it: end it by hand"
	)
	refused := refusing("workspace-busy")
	none := func(*bench, *hand) {}
	for _, c := range []struct {
		name     string
		answer   string
		list     func(*bench, *hand)
		says     []string
		never    []string
		removals int
	}{
		{"refused, and none of its name listed", refused, none,
			[]string{inWords, "niwa lists no session named after", nothing}, []string{unclear, stays, advice, unknown}, 0},
		{"refused, and a list that can't be read", refused, func(b *bench, _ *hand) { b.answer("stdout.txt", "advice niwa gives") },
			[]string{inWords, "may be running", unclear, advice}, []string{nothing, stays, unknown}, 0},
		{"refused, and its workspace can't be read", refused, func(b *bench, _ *hand) { b.unreadable() },
			[]string{inWords, "may be running", unclear, advice}, []string{nothing, stays, unknown}, 0},
		{"refused, and its workspace isn't in the answer", refused, func(b *bench, _ *hand) {
			b.answer("stdout.txt", `{"schema":"niwa.session.list/v1","sessions":[],"workspaces":[]}`)
		}, []string{inWords, "may be running", unclear, advice}, []string{nothing, stays, unknown}, 0},
		{"refused, and two of its name listed", refused, func(b *bench, h *hand) {
			b.setList([]map[string]any{b.listed(sessionID, "", listedName(h), b.instancePath()), b.listed(fixture.SessionID, "", listedName(h)+"x", b.l.Instance)})
		}, []string{inWords, "more than one session named after", unclear, advice}, []string{nothing, stays, unknown}, 0},
		{"refused, and one of its name listed with no id", refused, func(b *bench, h *hand) {
			b.setList([]map[string]any{b.listed("--all-of-them", "", listedName(h), b.instancePath())})
		}, []string{inWords, "with no id it can be removed by, so it may be running", unclear}, []string{nothing, stays, advice, unknown, "--all"}, 0},
		{"refused, and its session listed all the same", refused, func(b *bench, h *hand) { b.list(listedName(h)) },
			[]string{inWords, "niwa removed session " + sessionID}, []string{nothing, unclear, stays, advice, unknown}, 1},
		// niwa's word for any other error, some of which come after the launch.
		{"failed, and none of its name listed", refusing("failed"), none,
			[]string{"doesn't say whether it had started the session", "so none was removed", "one may still be running", advice}, []string{"refused", stays, unknown}, 0},
		{"failed, and its session listed all the same", refusing("failed"), func(b *bench, h *hand) { b.list(listedName(h)) },
			[]string{"niwa failed while it was starting the session", "niwa removed session " + sessionID}, []string{"refused", stays, advice, unknown}, 1},
		// This one always comes after the session was launched.
		{"launched but not known, and none of its name listed", refusing("session-unknown"), none,
			[]string{"niwa started the session but couldn't say which it is, so this run couldn't remove it", unknown}, []string{"refused", stays, advice}, 0},
		{"launched but not known, and a list that can't be read", refusing("session-unknown"), func(b *bench, _ *hand) { b.unreadable() },
			[]string{"niwa started the session but couldn't say which it is, so this run couldn't remove it", "can't be read", unknown}, []string{"refused", stays, advice}, 0},
		{"an answer that can't be read, and none of its name listed", "advice niwa gives", none,
			[]string{"niwa lists no session of the name it was asked to start, so none was removed", "one may still be running", advice}, []string{"refused", stays, unknown}, 0},
		{"an answer that can't be read, and a list that can't", "advice niwa gives", func(b *bench, _ *hand) { b.unreadable() },
			[]string{"niwa's list doesn't settle which session it started, if any, so none was removed", "may be running", advice}, []string{"refused", stays, unknown}, 0},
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
			c.list(b, h)
			if code := h.carryOut(context.Background()); code != 2 || b.record() != "" {
				t.Errorf("exit %d, want 2 and no record; it wrote:\n%s", code, b.record())
			}
			b.onlyOurs()
			if s, r := len(b.verbs("stop")), len(b.verbs("cleanup")); s != c.removals || r != c.removals {
				t.Errorf("niwa was asked to stop %d times and clean up %d times, want %d of each", s, r, c.removals)
			}
			out := b.out.String()
			for _, want := range append(c.says, "so no record was written") {
				if !strings.Contains(out, want) {
					t.Errorf("it printed:\n%s\nwant %q", out, want)
				}
			}
			for _, never := range append(c.never, "force", "niwa gives") {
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
		_, _, err := newNiwa(path, []string{"HOME=" + dir}, []string{"/bin", "/usr/bin"}, "stand-in-key").call(ctx, dir, nil, "dispatch")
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
	for _, results := range []map[int]fault{{3: "no"}, {5: "no"}} {
		if entryFault(results, both) != "no" {
			t.Errorf("with %v, %s passed", results, both)
		}
	}
	if f := entryFault(map[int]fault{4: "no"}, both); f != "" {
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
		return b, h, clock
	}
	verbs := func(t *testing.T, b *bench, stops, cleanups int) {
		t.Helper()
		b.onlyOurs()
		if s, c := len(b.verbs("stop")), len(b.verbs("cleanup")); s != stops || c != cleanups {
			t.Errorf("niwa was asked to stop %d times and clean up %d times, want %d and %d", s, c, stops, cleanups)
		}
	}
	// left checks what is said of a session that stays: what is in the way,
	// the plain command, and nothing niwa said beyond its reasons.
	left := func(t *testing.T, b *bench, says ...string) {
		t.Helper()
		out := b.out.String()
		for _, want := range append(says, "couldn't confirm that session "+sessionID+" was removed: ", "niwa cleanup -- "+sessionID) {
			if !strings.Contains(out, want) {
				t.Errorf("it printed:\n%s\nwant %q", out, want)
			}
		}
		for _, never := range []string{"force", "secret", "/opt/private", "4300", "kill", "advice"} {
			if strings.Contains(out, never) {
				t.Errorf("it printed %q:\n%s", never, out)
			}
		}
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
		if r := h.remove(context.Background()); !r.clean {
			t.Errorf("not removed: %s\n%s", r.fault, b.out)
		}
		verbs(t, b, 1, 4)
		if took := clock.Now().Sub(from); took != 30*time.Second {
			t.Errorf("it tried again over %s, want three waits of 10 seconds", took)
		}
	})

	t.Run("a program that doesn't", func(t *testing.T) {
		b, h, clock := started(t)
		b.answer("cleanup.stdout.txt", refusing(instanceInUse, instanceInUse))
		b.answer("cleanup.exit.txt", "1")
		from := clock.Now()
		r := h.remove(context.Background())
		if r.clean || r.fault != "a program was still using the session's instance when the wait for it ended" {
			t.Errorf("got %+v", r)
		}
		if took := clock.Now().Sub(from); took < 100*time.Second || took > 2*time.Minute {
			t.Errorf("it kept trying for %s, want about two minutes at most", took)
		}
		left(t, b, "in the way, in niwa's words: instance-in-use", "still using its instance: node")
		verbs(t, b, 1, len(b.verbs("cleanup")))
	})

	// The list is read again five times after the eleventh wait, up to the two
	// minutes, so the cleanup that wait was for isn't tried.
	t.Run("a program that doesn't, and a list slow to come", func(t *testing.T) {
		b, h, clock := started(t)
		b.answer("cleanup.stdout.txt", refusing(instanceInUse, instanceInUse))
		b.answer("cleanup.exit.txt", "1")
		clock.slept = func(n int) {
			switch n {
			case 11:
				b.answer("stdout.txt", "advice niwa gives")
			case 16:
				b.list(listedName(h))
			}
		}
		from := clock.Now()
		if r := h.remove(context.Background()); r.clean || r.fault != stillInUse {
			t.Errorf("got %+v", r)
		}
		if took := clock.Now().Sub(from); took != 2*time.Minute {
			t.Errorf("it kept trying for %s, want two minutes", took)
		}
		left(t, b, "in the way, in niwa's words: instance-in-use", "still using its instance: node")
		verbs(t, b, 1, 11)
	})

	for name, c := range map[string]struct {
		refusal string
		fault   fault
		says    string
	}{
		"unpushed work":                 {refusing("unpushed-commits", "unpushed-commits"), "niwa refused to remove the session", "unpushed-commits"},
		"a program and something else":  {refusing(instanceInUse, instanceInUse, "uncommitted-changes"), "niwa refused to remove the session", "instance-in-use, uncommitted-changes"},
		"an answer that can't be read":  {"advice niwa gives", "niwa didn't answer that it removed the session", ""},
		"a refusal of a form not known": {`{"schema":"niwa.refusal/v2","reason":"instance-in-use"}`, "niwa didn't answer that it removed the session", ""},
	} {
		t.Run("not removed over "+name, func(t *testing.T) {
			b, h, _ := started(t)
			b.answer("cleanup.stdout.txt", c.refusal)
			b.answer("cleanup.exit.txt", "1")
			if r := h.remove(context.Background()); r.clean || r.fault != c.fault {
				t.Errorf("got %+v, want %q", r, c.fault)
			}
			verbs(t, b, 1, 1)
			left(t, b, c.says)
		})
	}

	t.Run("a stop niwa refuses", func(t *testing.T) {
		b, h, _ := started(t)
		b.answer("stop.stdout.txt", refusing("session-unreadable"))
		b.answer("stop.exit.txt", "1")
		if r := h.remove(context.Background()); r.clean || r.fault != "niwa refused to stop the session" {
			t.Errorf("got %+v", r)
		}
		verbs(t, b, 1, 0)
		left(t, b, "in the way, in niwa's words: session-unreadable", "niwa stop -- "+sessionID)
	})
	t.Run("a stop whose answer can't be read", func(t *testing.T) {
		b, h, _ := started(t)
		b.answer("stop.stdout.txt", "advice niwa gives")
		if r := h.remove(context.Background()); r.clean || r.fault != "niwa didn't answer that it stopped the session" {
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
		if r := h.remove(context.Background()); !r.clean {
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
		if r := h.remove(context.Background()); !r.clean {
			t.Errorf("not removed: %s\n%s", r.fault, b.out)
		}
		verbs(t, b, 1, 1)
	})
	t.Run("a workspace niwa can't read", func(t *testing.T) {
		b, h, _ := started(t)
		b.unreadable()
		if r := h.remove(context.Background()); r.clean || r.fault != "niwa's list of sessions couldn't be read, so nothing was stopped" {
			t.Errorf("got %+v", r)
		}
		verbs(t, b, 0, 0)
		left(t, b, "niwa stop -- "+sessionID)
	})
	t.Run("a list that can't be read before the stop", func(t *testing.T) {
		b, h, clock := started(t)
		b.answer("stdout.txt", "advice niwa gives")
		from := clock.Now()
		if r := h.remove(context.Background()); r.clean || r.fault != "niwa's list of sessions couldn't be read, so nothing was stopped" {
			t.Errorf("got %+v", r)
		}
		verbs(t, b, 0, 0)
		left(t, b, "niwa stop -- "+sessionID)
		if took := clock.Now().Sub(from); took != 10*time.Second {
			t.Errorf("it read the list again for %s, want 10 seconds", took)
		}
	})
	t.Run("a list that can't be read after the stop", func(t *testing.T) {
		b, h, _ := started(t)
		b.answer("stop.sleep.txt", "1")
		go func() {
			for len(b.verbs("stop")) == 0 {
				time.Sleep(5 * time.Millisecond)
			}
			b.answer("stdout.txt", "advice niwa gives")
		}()
		if r := h.remove(context.Background()); r.clean || r.fault != "niwa's list of sessions couldn't be read, so nothing was removed" {
			t.Errorf("got %+v", r)
		}
		verbs(t, b, 1, 0)
		left(t, b)
	})

	// The id and the name are read back before each verb.
	t.Run("the id under another name", func(t *testing.T) {
		b, h, _ := started(t)
		b.list("another_session-" + suffix)
		if r := h.remove(context.Background()); r.clean {
			t.Error("it says it removed a session of another name")
		}
		verbs(t, b, 0, 0)
	})
	t.Run("the name on another id", func(t *testing.T) {
		b, h, _ := started(t)
		b.setList([]map[string]any{b.listed(fixture.SessionID, "", listedName(h), b.l.Instance)})
		if r := h.remove(context.Background()); r.clean {
			t.Error("it says it removed another session")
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
		if r := h.remove(context.Background()); r.clean {
			t.Error("it says it removed a session of another name")
		}
		verbs(t, b, 1, 0)
	})

	// A dispatch that never answered leaves only the name to go by.
	t.Run("found by its name", func(t *testing.T) {
		b, h, _ := started(t)
		h.session = session{}
		if r := h.remove(context.Background()); !r.clean {
			t.Errorf("not removed: %s\n%s", r.fault, b.out)
		}
		verbs(t, b, 1, 1)
	})
	t.Run("two of its name", func(t *testing.T) {
		b, h, _ := started(t)
		h.session = session{}
		b.setList([]map[string]any{b.listed(sessionID, "", listedName(h), b.instancePath()), b.listed(fixture.SessionID, "", listedName(h)+"x", b.l.Instance)})
		if r := h.remove(context.Background()); r.clean {
			t.Error("it says it removed one of two sessions it can't tell apart")
		}
		verbs(t, b, 0, 0)
		if out := b.out.String(); !strings.Contains(out, "more than one session named after "+h.name) {
			t.Errorf("it printed:\n%s", out)
		}
	})
	t.Run("none of its name", func(t *testing.T) {
		b, h, clock := started(t)
		h.session = session{}
		b.list("")
		from := clock.Now()
		if r := h.remove(context.Background()); r.clean {
			t.Error("it says nothing is left of a session it couldn't look for")
		}
		verbs(t, b, 0, 0)
		if took := clock.Now().Sub(from); took != 10*time.Second {
			t.Errorf("it looked for %s, want 10 seconds", took)
		}
		if out := b.out.String(); !strings.Contains(out, "niwa lists no session named after "+h.name) {
			t.Errorf("it printed:\n%s", out)
		}
	})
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
