package niwarun

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/spelling"
)

// recordingNiwa writes a niwa that records its arguments one per line to
// args, its working directory to dir and its standard input to stdin, all
// beside it, then prints out and exits with code.
func recordingNiwa(t *testing.T, out string, code int) string {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "out"), []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `here=$(dirname "$0")
: > "$here/args"
for a in "$@"; do printf '%s\n' "$a" >> "$here/args"; done
pwd > "$here/dir"
cat > "$here/stdin"
cat "$here/out"
exit ` + string(rune('0'+code)) + "\n"
	if err := os.WriteFile(filepath.Join(bin, "niwa"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func readBeside(t *testing.T, bin, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bin, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func mustPrompt(t *testing.T, s string) Prompt {
	t.Helper()
	p, err := NewPrompt(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

const started = `{"schema":"niwa.dispatch/v1","session":{"dispatch_id":"5b0e7f9c-1d2e-4f3a-8b4c-5d6e7f8a9b0c","session_id":"s-1"}}`

func TestDispatchShapes(t *testing.T) {
	name, err := NewName("login fix")
	if err != nil {
		t.Fatal(err)
	}
	skill, err := NewSkill("shirabe", "work-on")
	if err != nil {
		t.Fatal(err)
	}
	head := []string{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false", "--permission-mode", "default", "--environment", "-"}
	// autoHead is head without --interactive, and nothing else changed.
	autoHead := []string{"dispatch", "--detach", "--json", "--keep-alive=false", "--permission-mode", "default", "--environment", "-"}
	for _, c := range []struct {
		what string
		req  DispatchRequest
		want []string
	}{
		{"plain", DispatchRequest{}, append(slices.Clone(head), "--", "fix it")},
		{"named", DispatchRequest{Name: name}, append(slices.Clone(head), "--name", "login fix", "--", "fix it")},
		{"skill", DispatchRequest{Skill: skill}, append(slices.Clone(head), "--skill", "shirabe:work-on", "--", "fix it")},
		{"both", DispatchRequest{Name: name, Skill: skill}, append(slices.Clone(head), "--name", "login fix", "--skill", "shirabe:work-on", "--", "fix it")},
		{"auto plain", DispatchRequest{Auto: true}, append(slices.Clone(autoHead), "--", "fix it")},
		{"auto named", DispatchRequest{Auto: true, Name: name}, append(slices.Clone(autoHead), "--name", "login fix", "--", "fix it")},
		{"auto skill", DispatchRequest{Auto: true, Skill: skill}, append(slices.Clone(autoHead), "--skill", "shirabe:work-on", "--", "fix it")},
		{"auto both", DispatchRequest{Auto: true, Name: name, Skill: skill}, append(slices.Clone(autoHead), "--name", "login fix", "--skill", "shirabe:work-on", "--", "fix it")},
	} {
		t.Run(c.what, func(t *testing.T) {
			bin := recordingNiwa(t, started, 0)
			ws := t.TempDir()
			r := Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}, PluginDir: "/data/plugin"}
			c.req.Prompt = mustPrompt(t, "fix it")
			a := r.Dispatch(context.Background(), ws, c.req)
			if a.Outcome != Started || a.ID != "5b0e7f9c-1d2e-4f3a-8b4c-5d6e7f8a9b0c" {
				t.Fatalf("Dispatch = %+v, want started with the dispatch id", a)
			}
			args := strings.Split(strings.TrimSuffix(readBeside(t, bin, "args"), "\n"), "\n")
			if !slices.Equal(args, c.want) {
				t.Fatalf("niwa saw %q, want %q", args, c.want)
			}
			if dir := strings.TrimSpace(readBeside(t, bin, "dir")); !sameDir(t, dir, ws) {
				t.Fatalf("niwa ran in %s, want the workspace folder %s", dir, ws)
			}
			var env struct {
				Path       []string `json:"path"`
				PluginDirs []string `json:"plugin_dirs"`
			}
			if err := json.Unmarshal([]byte(readBeside(t, bin, "stdin")), &env); err != nil || !slices.Equal(env.Path, r.SearchPath) ||
				!slices.Equal(env.PluginDirs, []string{"/data/plugin"}) {
				t.Fatalf("niwa read %q from stdin, want the search path and the plugin directory", readBeside(t, bin, "stdin"))
			}
		})
	}
}

// Without a plugin directory, as when bunki-core couldn't write it, the
// environment document names none, so niwa never sees a missing folder.
func TestDispatchWithoutPlugin(t *testing.T) {
	bin := recordingNiwa(t, started, 0)
	r := Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}}
	if a := r.Dispatch(context.Background(), t.TempDir(), DispatchRequest{Prompt: mustPrompt(t, "fix it")}); a.Outcome != Started {
		t.Fatalf("Dispatch = %+v, want started", a)
	}
	want := `{"path":["` + bin + `","/bin","/usr/bin"]}`
	if got := readBeside(t, bin, "stdin"); got != want {
		t.Fatalf("niwa read %q from stdin, want %q", got, want)
	}
}

func TestDispatchAnswers(t *testing.T) {
	for _, c := range []struct {
		what string
		out  string
		code int
		want Answer
	}{
		{"started without a dispatch id", `{"schema":"niwa.dispatch/v1","session":{"session_id":"abc"}}`, 0, Answer{Outcome: Started, ID: "abc"}},
		{"refused", `{"schema":"niwa.refusal/v1","reason":"disk-floor","detail":"2 GB free"}`, 1, Answer{Outcome: Refused, Reason: "disk-floor", Detail: "2 GB free"}},
		{"bad reason", `{"schema":"niwa.refusal/v1","reason":"Not A Word"}`, 1, Answer{Outcome: Unreadable}},
		{"started but failed", started, 1, Answer{Outcome: Unreadable}},
		{"not JSON", "Dispatched session x", 0, Answer{Outcome: Unreadable}},
		{"other schema", `{"schema":"niwa.retask/v1"}`, 0, Answer{Outcome: Unreadable}},
	} {
		t.Run(c.what, func(t *testing.T) {
			r := Runner{SearchPath: []string{recordingNiwa(t, c.out, c.code), "/bin", "/usr/bin"}}
			a := r.Dispatch(context.Background(), t.TempDir(), DispatchRequest{Prompt: mustPrompt(t, "x")})
			if a.Outcome != c.want.Outcome || a.ID != c.want.ID || a.Reason != c.want.Reason || a.Detail != c.want.Detail {
				t.Fatalf("Dispatch = %+v, want %+v", a, c.want)
			}
		})
	}
	if a := (Runner{}).Dispatch(context.Background(), "relative", DispatchRequest{Prompt: mustPrompt(t, "x")}); a.Outcome != Unreadable {
		t.Fatalf("a relative folder gave %+v, want unreadable", a)
	}
	if a := (Runner{}).Dispatch(context.Background(), "/", DispatchRequest{}); a.Outcome != Unreadable {
		t.Fatalf("an empty prompt gave %+v, want unreadable", a)
	}
}

func TestNewNameAndNewSkill(t *testing.T) {
	for _, ok := range []string{"a", "fix login/redirect: v2", strings.Repeat("x", 128)} {
		if _, err := NewName(ok); err != nil {
			t.Errorf("NewName(%q) = %v", ok, err)
		}
	}
	for _, bad := range []string{"", "-x", " x", "x ", "a\nb", "a;b", strings.Repeat("x", 129)} {
		if _, err := NewName(bad); err == nil {
			t.Errorf("NewName(%q) was accepted", bad)
		}
	}
	if _, err := NewSkill("shirabe", "work-on"); err != nil {
		t.Error(err)
	}
	for _, bad := range [][2]string{{"shirabe", ""}, {"Shirabe", "x"}, {"shirabe", "-x"}, {"shirabe", "a:b"}, {"", "x"}} {
		if _, err := NewSkill(bad[0], bad[1]); err == nil {
			t.Errorf("NewSkill(%q, %q) was accepted", bad[0], bad[1])
		}
	}
}

func TestWorkspacesKeepsOKRowsOncePerFolder(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real, other := filepath.Join(dir, "real"), filepath.Join(dir, "other")
	for _, d := range []string{real, other} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	doc := `{"schema":"niwa.workspace.list/v1","workspaces":[
		{"name":"a","root":"` + real + `","state":"ok"},
		{"name":"b","root":"` + real + `/","state":"ok"},
		{"name":"c","root":"` + link + `","state":"ok"},
		{"name":"d","root":"` + other + `","state":"missing"},
		{"name":"e","root":"relative","state":"ok"},
		{"name":"f","root":"` + other + `","state":"ok"}]}`
	r := Runner{SearchPath: []string{recordingNiwa(t, doc, 0), "/bin", "/usr/bin"}}
	got, err := r.Workspaces(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []Workspace{{Name: "a", Root: real}, {Name: "f", Root: other}}
	if !slices.Equal(got, want) {
		t.Fatalf("Workspaces = %+v, want %+v", got, want)
	}
}

// A workspace registered through a link is given as the folder the link leads
// to, which is how niwa names it in its session list. One that isn't ok isn't
// given, but its spelling is known.
func TestWorkspacesGoByTheResolvedFolder(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	spelled := map[string]string{}
	for _, name := range []string{"ok", "aside"} {
		folder, link := filepath.Join(dir, name), filepath.Join(dir, name+"-link")
		if err := os.Mkdir(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(folder, link); err != nil {
			t.Fatal(err)
		}
		spelled[link] = folder
	}
	okLink, asideLink := filepath.Join(dir, "ok-link"), filepath.Join(dir, "aside-link")
	doc := `{"schema":"niwa.workspace.list/v1","workspaces":[
		{"name":"a","root":"` + okLink + `","state":"ok"},
		{"name":"b","root":"` + spelled[okLink] + `","state":"ok"},
		{"name":"c","root":"` + asideLink + `","state":"mid-refresh"}]}`
	r := Runner{SearchPath: []string{recordingNiwa(t, doc, 0), "/bin", "/usr/bin"}, Folders: spelling.New()}
	got, err := r.Workspaces(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := []Workspace{{Name: "a", Root: spelled[okLink]}}; !slices.Equal(got, want) {
		t.Errorf("Workspaces = %+v, want %+v", got, want)
	}
	for link, folder := range spelled {
		if at, ok := r.Folders.Workspace(context.Background(), link); at != folder || !ok {
			t.Errorf("niwa's %s is known as %q, %v, want %s", link, at, ok, folder)
		}
	}
}

func TestWorkspacesErrors(t *testing.T) {
	if _, err := (Runner{SearchPath: []string{t.TempDir()}}).Workspaces(context.Background()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no niwa gave %v, want ErrNotFound", err)
	}
	for _, out := range []string{"not json", `{"schema":"niwa.session.list/v1"}`} {
		r := Runner{SearchPath: []string{recordingNiwa(t, out, 0), "/bin", "/usr/bin"}}
		if _, err := r.Workspaces(context.Background()); !errors.Is(err, ErrUnreadable) {
			t.Fatalf("%q gave %v, want ErrUnreadable", out, err)
		}
	}
	empty := `{"schema":"niwa.workspace.list/v1","workspaces":[]}`
	got, err := (Runner{SearchPath: []string{recordingNiwa(t, empty, 0), "/bin", "/usr/bin"}}).Workspaces(context.Background())
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("an empty list gave %#v, %v", got, err)
	}
}

func TestProbe(t *testing.T) {
	bin := recordingNiwa(t, "niwa version "+MinimumVersion, 0)
	if v := (Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}}).Probe(context.Background()); v != VersionReady {
		t.Fatalf("the lowest version gave %s, want ready", v)
	}
	if args := readBeside(t, bin, "args"); args != "--version\n" {
		t.Fatalf("the probe ran niwa with %q", args)
	}
	if dir := strings.TrimSpace(readBeside(t, bin, "dir")); dir != "/" {
		t.Fatalf("the probe ran in %s, want /", dir)
	}
	for _, c := range []struct {
		answer string
		exit   int
		want   Version
	}{
		{"niwa version 0.70.0", 0, VersionTooOld},
		{"niwa version 0.70.99", 0, VersionTooOld},
		{"niwa version v0.9.80", 0, VersionTooOld},
		{"niwa version 0.71.0-rc.1", 0, VersionReady},
		{"niwa version 0.71.1", 0, VersionReady},
		{"niwa version 0.100.0", 0, VersionReady},
		{"niwa version 1.0.0", 0, VersionReady},
		{"niwa version dev-1a2b3c4-dirty", 0, VersionUnknown},
		{"niwa version 0.71", 0, VersionUnknown},
		{"niwa version 99999999999999999999.0.0", 0, VersionUnknown},
		{"", 0, VersionUnknown},
		{"niwa version 0.71.0", 1, VersionUnknown},
	} {
		bin := recordingNiwa(t, c.answer, c.exit)
		if v := (Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}}).Probe(context.Background()); v != c.want {
			t.Errorf("%q with exit %d gave %s, want %s", c.answer, c.exit, v, c.want)
		}
	}
	if v := (Runner{SearchPath: []string{t.TempDir()}}).Probe(context.Background()); v != VersionMissing {
		t.Fatalf("no niwa gave %s, want missing", v)
	}
}

// sameDir says whether a and b name the same folder once symlinks are
// resolved: a fake niwa records its working directory resolved, and on
// macOS t.TempDir() is under /var, a symlink to /private/var.
func sameDir(t *testing.T, a, b string) bool {
	t.Helper()
	ra, err := filepath.EvalSymlinks(a)
	if err != nil {
		return false
	}
	rb, err := filepath.EvalSymlinks(b)
	if err != nil {
		t.Fatal(err)
	}
	return ra == rb
}

// TestDispatchWaitsForNiwasRollback pins that a refused start is answered only
// once niwa has exited. niwa prints its refusal and then removes the
// instance it made; an answer given at the refusal line, with niwa then
// killed, could leave that instance behind.
func TestDispatchWaitsForNiwasRollback(t *testing.T) {
	bin := t.TempDir()
	script := `#!/bin/sh
here=$(dirname "$0")
cat > /dev/null
printf '%s\n' '{"schema":"niwa.refusal/v1","command":"dispatch","request":{},"reason":"failed","detail":"Workspace not trusted."}'
exec 1>&- 2>&-
sleep 0.3
: > "$here/rolled-back"
exit 1
`
	if err := os.WriteFile(filepath.Join(bin, "niwa"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	r := Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}}
	a := r.Dispatch(context.Background(), t.TempDir(), DispatchRequest{Prompt: mustPrompt(t, "x")})
	if a.Outcome != Refused || a.Reason != "failed" || a.Detail != "Workspace not trusted." {
		t.Fatalf("Dispatch = %+v, want refused", a)
	}
	if _, err := os.Stat(filepath.Join(bin, "rolled-back")); err != nil {
		t.Fatalf("Dispatch answered before niwa finished its rollback: %v", err)
	}
}

// warningNiwa writes a fake niwa that prints errText on standard error, then
// out, and exits with code. The shell itself writes errText, so how a cat
// writes to a pipe plays no part: what the pipe holds when niwa exits is what
// bunki has to read within KillWait. $(...) drops the newlines at the end, so
// a dot is put after them and taken off again.
func warningNiwa(t *testing.T, errText, out string, code int) string {
	t.Helper()
	bin := recordingNiwa(t, out, code)
	if err := os.WriteFile(filepath.Join(bin, "err"), []byte(errText), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(bin, "niwa")
	script := strings.Replace(readBeside(t, bin, "niwa"), "#!/bin/sh\n", "#!/bin/sh\nerr=$(/bin/cat \"${0%/*}/err\"; echo .)\nprintf '%s' \"${err%.}\" >&2\n", 1)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestDispatchKeepsNiwasOwnWarnings(t *testing.T) {
	const noAuthority = "niwa dispatch: warning: the dispatch holds no authority, and its parent session is recorded as stripped: no caller"
	// Longer than a pipe holds, so a reader that stopped would stall niwa. A
	// warning with this much after it was read before niwa could exit.
	noise := strings.Repeat("niwa: cloned a folder\n", 20_000)
	long := "niwa: warning: " + strings.Repeat("é", maxWarningLine)
	many := strings.Repeat("niwa: warning: again\n", maxWarnings+3)
	for _, c := range []struct {
		what    string
		errText string
		lines   []string
		leftOut int
	}{
		{"nothing printed", "", nil, 0},
		{"no warning among the lines", "niwa dispatch: using --permission-mode default\nerror: made up\nthe warning: is not at the start\n", nil, 0},
		{"both of niwa's prefixes", noAuthority + "\nniwa: warning: could not mark /w/x to be kept\r\n",
			[]string{noAuthority, "niwa: warning: could not mark /w/x to be kept"}, 0},
		{"a last line with no newline", "applied\n" + noAuthority, []string{noAuthority}, 0},
		{"after more than a pipe holds", noise + noAuthority + "\n" + noise, []string{noAuthority}, 0},
		{"one line longer than a pipe holds", strings.Repeat("x", 1<<20) + "\n" + noAuthority + "\n" + noise, []string{noAuthority}, 0},
		{"a line git printed, with a token in its address",
			"warning: fatal: unable to access 'https://git.test/x.git?access_token=FAKESECRET/': no route\nwarning: a hint without one\n", nil, 2},
		{"an address in a warning of niwa's own", "niwa: warning: could not refresh https://u:FAKESECRET@git.test/x\n" + noAuthority + "\n", []string{noAuthority}, 1},
		{"an on-reap command's output", "niwa: warning: on-reap for session s1: exit 1: FAKESECRET\n" +
			"niwa: warning: the on-reap command didn't succeed for session s1 (FAKESECRET), so it runs again\n", nil, 2},
		{"a warning that goes on for two more lines", noAuthority + "\nFAKESECRET\n  and more\nniwa: warning: b\n\nniwa: made up\n",
			[]string{noAuthority, "niwa: warning: b"}, 1},
		{"a counted warning that goes on", "warning: a\n  and more\n", nil, 1},
		{"a colour code in a warning", "\x1b[33mniwa: warning: a\x1b[0m\n\x1b[1;33mwarning:\x1b[0m b\nniwa: \x1b[33mwarning:\x1b[0m c\n\x1b[33mniwa: d\x1b[0m\n", nil, 3},
		{"another escape in a warning", "\x1b[38:5:1mniwa: warning: a\nniwa: warning: https:\x1b[K//u:FAKESECRET@h\nniwa: warning: on-\x1b[Kreap FAKESECRET\n", nil, 3},
		{"an ordinary line right after a warning", noAuthority + "\ncreated a folder\ncreated another\n", []string{noAuthority}, 1},
		{"a line over the cap", long + "\n", []string{"niwa: warning: " + strings.Repeat("é", (maxWarningLine-len("niwa: warning: "))/2) + "…"}, 0},
		{"more than the cap", many, strings.Split(strings.TrimSpace(strings.Repeat("niwa: warning: again\n", maxWarnings)), "\n"), 3},
	} {
		t.Run(c.what, func(t *testing.T) {
			r := Runner{SearchPath: []string{warningNiwa(t, c.errText, started, 0), "/bin", "/usr/bin"}}
			a := r.Dispatch(context.Background(), t.TempDir(), DispatchRequest{Prompt: mustPrompt(t, "x")})
			if a.Outcome != Started {
				t.Fatalf("Dispatch = %+v, want started whatever standard error holds", a)
			}
			if !slices.Equal(a.Warnings.Lines, c.lines) || a.Warnings.LeftOut != c.leftOut {
				t.Fatalf("warnings = %d left out, lines %q; want %d and %q", a.Warnings.LeftOut, a.Warnings.Lines, c.leftOut, c.lines)
			}
		})
	}

	t.Run("a refusal has none", func(t *testing.T) {
		r := Runner{SearchPath: []string{warningNiwa(t, noAuthority+"\n", `{"schema":"niwa.refusal/v1","reason":"disk-floor"}`, 1), "/bin", "/usr/bin"}}
		a := r.Dispatch(context.Background(), t.TempDir(), DispatchRequest{Prompt: mustPrompt(t, "x")})
		if a.Outcome != Refused || len(a.Warnings.Lines) != 0 || a.Warnings.LeftOut != 0 {
			t.Fatalf("Dispatch = %+v, want a refusal with no warnings", a)
		}
	})
}

// An answer larger than bunki reads is unreadable, also when the run is cut
// short and what was read starts with a whole answer. Twice what bunki reads
// is printed, so the limit is passed before niwa can exit.
func TestDispatchTooLargeAndCutShortIsUnreadable(t *testing.T) {
	bin := endingNiwa(t, started+strings.Repeat("\n", 2*maxAnswer), "", holdsStderr+"exit 0\n")
	r := Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}}
	if a := r.Dispatch(context.Background(), t.TempDir(), DispatchRequest{Prompt: mustPrompt(t, "x")}); a.Outcome != Unreadable {
		t.Fatalf("Dispatch answered %q, want %q", a.Outcome, Unreadable)
	}
	calledOnce(t, bin)
}

// bunki's own stop wins over a whole answer also once niwa has exited 0, while
// bunki waits for the rest of its output. A signal still reaches an exited
// niwa until exec has waited for it, and KillWait starts only then. So a stop
// within KillWait of the last signal that arrived comes before the answer.
func TestDispatchStoppedWhileCutShortIsUnreadable(t *testing.T) {
	for range 5 {
		bin := endingNiwa(t, started, "", holdsStderr+"echo $$ > \"$here/new\"\nmv \"$here/new\" \"$here/pid\"\nsleep 0.1\nexit 0\n")
		r := Runner{SearchPath: []string{bin, "/bin", "/usr/bin"}}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		ws, prompt := t.TempDir(), mustPrompt(t, "x")
		answered := make(chan StartAnswer, 1)
		// exec hadn't waited for niwa yet at alive.
		alive := time.Now()
		go func() { answered <- r.Dispatch(ctx, ws, DispatchRequest{Prompt: prompt}) }()
		pid := 0
		for deadline := alive.Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			now := time.Now()
			if now.After(deadline) {
				t.Fatal("niwa didn't end within 10 seconds")
			}
			if pid == 0 {
				data, err := os.ReadFile(filepath.Join(bin, "pid"))
				if err != nil {
					continue
				}
				if pid, err = strconv.Atoi(strings.TrimSpace(string(data))); err != nil {
					t.Fatal(err)
				}
			}
			if syscall.Kill(pid, 0) != nil {
				break
			}
			alive = now
		}
		cancel()
		inTime := time.Since(alive) < KillWait
		a := <-answered
		calledOnce(t, bin)
		if !inTime {
			// The machine was too slow for the stop to be sure to come first.
			continue
		}
		if a.Outcome != Unreadable {
			t.Fatalf("Dispatch answered %q, want %q", a.Outcome, Unreadable)
		}
		return
	}
	t.Fatal("no stop came within KillWait of niwa's end in 5 tries")
}
