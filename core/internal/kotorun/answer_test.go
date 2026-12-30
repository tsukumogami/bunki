package kotorun

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotostore"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
)

// testSettings are the store settings of a made-up session, read from a file
// this test wrote.
func testSettings(t *testing.T) kotostore.Settings {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	const file = `{"env": {
		"KOTO_SESSION_BACKEND": "cloud", "KOTO_SESSION_CLOUD_ENDPOINT": "https://store.invalid",
		"KOTO_SESSION_CLOUD_BUCKET": "made-up-bucket", "KOTO_SESSION_CLOUD_REGION": "made-up-region",
		"KOTO_SESSION_CLOUD_ACCESS_KEY": "made-up-access", "KOTO_SESSION_CLOUD_SECRET_KEY": "made-up-secret"}}`
	if err := os.WriteFile(filepath.Join(dir, ".claude", "settings.json"), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := kotostore.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// answer runs AnswerNeed on koto's script with the label.
func answer(ctx context.Context, t *testing.T, script, label string) (res Result, folder string, err error) {
	t.Helper()
	o, err := NewOption(label)
	if err != nil {
		t.Fatal(err)
	}
	n, err := NewSessionName(testRaiser)
	if err != nil {
		t.Fatal(err)
	}
	id, err := NewNeedID(testNeed)
	if err != nil {
		t.Fatal(err)
	}
	folder = cleanTemp(t)
	r := Runner{SearchPath: []string{fakeKoto(t, script), "/usr/bin", "/bin"}}
	res, err = r.AnswerNeed(ctx, testSettings(t), mustDir(t, folder), o, n, DecisionOf(id))
	return res, folder, err
}

func TestAnswerNeedRunsItsOneShapeFromTheInstance(t *testing.T) {
	for _, label := range []string{"Yes", "--by agent; $(x)", "-- two\nlines", "Ja, natürlich"} {
		res, folder, err := answer(context.Background(), t, "printf '%s|' \"$@\"; printf '%s|' \"$(pwd -P)\"; cat; exit 4\n", label)
		if err != nil {
			t.Fatal(err)
		}
		want := "decisions|answer|--program|bunki|--by|person:owner|--option=" + label + "|--|" + testRaiser + "|000000000012|" + folder + "|"
		if string(res.Stdout) != want || res.ExitCode != 4 || res.Unwritten {
			t.Errorf("koto printed %q and exited %d, want %q and 4", res.Stdout, res.ExitCode, want)
		}
	}
}

func TestAnswerNeedPassesTheFilesSettingsAndNothingOfBunkis(t *testing.T) {
	t.Setenv("KOTO_SESSION_BACKEND", "local")
	t.Setenv("KOTO_SESSION_CLOUD_REGION", "bunkis-own")
	t.Setenv("KOTO_SESSION_CLOUD_PATH_STYLE", "true")
	t.Setenv("KOTO_SESSION_CANARY", "reaches-nobody")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "agent-session")
	t.Setenv("KOTO_ANCHOR", "anchor-agent-session")
	res, _, err := answer(context.Background(), t, "env | grep -E '^(KOTO_|BUNKI_|CLAUDE_CODE_)' | sort\n", "Yes")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"KOTO_SESSION_BACKEND=cloud", "KOTO_SESSION_CLOUD_ACCESS_KEY=made-up-access",
		"KOTO_SESSION_CLOUD_BUCKET=made-up-bucket", "KOTO_SESSION_CLOUD_ENDPOINT=https://store.invalid",
		"KOTO_SESSION_CLOUD_REGION=made-up-region", "KOTO_SESSION_CLOUD_SECRET_KEY=made-up-secret", "",
	}, "\n")
	// The two are compared, not printed: a host's own settings can be credentials.
	if string(res.Stdout) != want {
		t.Error("koto got other settings than the file's own")
	}
}

// ownEnv has this package's test binary run an answer from the environment
// TestAnswerNeedKeepsItsOwnEnvironmentToItself gave it.
const ownEnv = "BUNKI_TEST_OWN_ENVIRONMENT"

// bunki-core's own environment can hold a store's settings, when it was started
// from inside a session, and an entry with no "=" in it. Neither reaches koto,
// and neither is printed.
func TestAnswerNeedKeepsItsOwnEnvironmentToItself(t *testing.T) {
	const loose, own = "made-up-loose-entry", "made-up-own-secret"
	if os.Getenv(ownEnv) == "" {
		again := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
		// os/exec passes an entry without a "=" on as it is.
		again.Env = append(os.Environ(), ownEnv+"=1", loose, "KOTO_SESSION_CLOUD_SECRET_KEY="+own)
		// What it printed isn't repeated: it can hold the rest of the environment.
		if out, err := again.CombinedOutput(); err != nil || string(out) != "PASS\n" {
			t.Errorf("the run ended with %v and %d bytes of output, want none but that it passed", err, len(out))
		}
		return
	}
	held := func(env []string, s string) bool {
		return slices.ContainsFunc(env, func(kv string) bool { return strings.Contains(kv, s) })
	}
	all := syscall.Environ()
	if !held(all, loose) || !held(all, own) {
		t.Fatal("the environment doesn't hold the two made-up entries")
	}
	for name, env := range map[string][]string{"niwa's": niwarun.Env(all, []string{"/opt/bin"}), "koto's": Env(all, []string{"/opt/bin"})} {
		if held(env, loose) || held(env, own) {
			t.Errorf("%s environment holds a made-up entry of bunki-core's own", name)
		}
	}
	res, _, err := answer(context.Background(), t, "env\n", "Yes")
	if err != nil || res.ExitCode != 0 {
		t.Fatal("koto's stand-in didn't run")
	}
	if out := string(res.Stdout); !strings.Contains(out, "made-up-secret") || strings.Contains(out, loose) || strings.Contains(out, own) {
		t.Error("koto got other settings than the file's own")
	}
}

func TestAnswerNeedSaysWhetherKotoRan(t *testing.T) {
	o, _ := NewOption("Yes")
	n, _ := NewSessionName(testRaiser)
	id, _ := NewNeedID(testNeed)
	d := DecisionOf(id)
	dir := mustDir(t, cleanTemp(t))
	s := testSettings(t)
	marker := filepath.Join(t.TempDir(), "ran")
	r := Runner{SearchPath: []string{fakeKoto(t, "touch "+marker+"\n"), "/usr/bin", "/bin"}}
	ctx := context.Background()
	for name, run := range map[string]func() (Result, error){
		"no settings": func() (Result, error) { return r.AnswerNeed(ctx, kotostore.Settings{}, dir, o, n, d) },
		"no folder":   func() (Result, error) { return r.AnswerNeed(ctx, s, Dir{}, o, n, d) },
		"no option":   func() (Result, error) { return r.AnswerNeed(ctx, s, dir, Option{}, n, d) },
		"no session":  func() (Result, error) { return r.AnswerNeed(ctx, s, dir, o, SessionName{}, d) },
		"no decision": func() (Result, error) { return r.AnswerNeed(ctx, s, dir, o, n, DecisionOf(NeedID{})) },
	} {
		if _, err := run(); !errors.Is(err, ErrNoAnswer) {
			t.Errorf("%s: %v, want ErrNoAnswer", name, err)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("koto ran for an answer with a value missing")
	}
	if _, err := r.History(ctx, NeedID{}); !errors.Is(err, ErrNoNeedID) {
		t.Errorf("a history read of no question: %v", err)
	}

	r.SearchPath = []string{t.TempDir()}
	if _, err := r.AnswerNeed(ctx, s, dir, o, n, d); !errors.Is(err, ErrNotFound) {
		t.Errorf("no koto: %v, want ErrNotFound", err)
	}
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, "koto"), []byte("#!/made/up/interpreter\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.SearchPath = []string{"not/absolute", broken}
	_, err := r.AnswerNeed(ctx, s, dir, o, n, d)
	if !errors.Is(err, ErrNotStarted) {
		t.Errorf("a koto that can't start: %v, want ErrNotStarted", err)
	}
	for _, v := range []string{"made-up-", "store.invalid", "KOTO_SESSION"} {
		if strings.Contains(fmt.Sprintf("%v %+v %#v", err, err, err), v) {
			t.Errorf("the error of a koto that can't start holds %s", v)
		}
	}
}

// The error of an answer whose output went past its limit is that limit's alone,
// whatever koto printed of what it was given.
func TestAnswerNeedThatPrintsTooMuchSaysOnlyThat(t *testing.T) {
	_, _, err := answer(context.Background(), t, fmt.Sprintf("env\nhead -c %d /dev/zero\nenv\nenv >&2\nexit 3\n", AnswerMaxAnswer), "Yes")
	if !errors.Is(err, ErrAnswerTooLarge) {
		t.Fatal("an answer past the output limit didn't end as ErrAnswerTooLarge")
	}
	if err.Error() != ErrAnswerTooLarge.Error() || strings.Contains(err.Error(), "made-up") {
		t.Error("the error of an answer past the output limit isn't that limit's alone")
	}
}

// The settings sit behind a function in a run's description, so no print of one
// shows them.
func TestAnInvocationPrintsNoSetting(t *testing.T) {
	inv := invocation{args: []string{"x"}, store: testSettings(t).StoreEnv}
	if len(inv.store()) != 6 {
		t.Fatal("the invocation doesn't hold the six settings")
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x"} {
		// As a field too, where fmt calls no method of it.
		text := fmt.Sprintf(verb, inv) + fmt.Sprintf(verb, struct{ inv invocation }{inv})
		for _, v := range []string{"made-up", "store.invalid", fmt.Sprintf("%x", "made-up")} {
			if strings.Contains(text, v) {
				t.Errorf("%s of an invocation shows a setting", verb)
			}
		}
	}
}

// A koto stopped at the limit may have recorded the answer, so its error is none
// of those that say it did nothing. The error's text is the limit alone, whatever
// koto printed of what it was given.
func TestAnswerNeedStoppedAtItsLimitIsUnclear(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, _, err := answer(ctx, t, "trap '' TERM\necho 'nothing was written' >&2\nenv\nenv >&2\nsleep 30\n", "Yes")
	if err == nil || errors.Is(err, ErrNotStarted) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrNoAnswer) {
		t.Errorf("%v, want an error that doesn't say koto did nothing", err)
	}
	for _, form := range []string{fmt.Sprintf("%v", err), fmt.Sprintf("%+v", err), fmt.Sprintf("%s", err)} {
		if form != "koto didn't finish within 45s" {
			t.Error("the error of a stopped answer isn't its limit alone")
		}
	}
	id, _ := NewNeedID(testNeed)
	stopped, end := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer end()
	r := Runner{SearchPath: []string{fakeKoto(t, "sleep 30\n"), "/usr/bin", "/bin"}}
	if _, err := r.History(stopped, id); err == nil || err.Error() != "koto didn't finish within 20s" {
		t.Errorf("a stopped read of what stands: %v, want its 20-second limit", err)
	}
}

// What koto prints can hold what it was given, so a result knows its run's
// values. It keeps them where nothing that prints a result shows them; what koto
// itself printed is in Stdout, and a print of the result shows that.
func TestAResultKnowsTheSettingsItsRunWasGiven(t *testing.T) {
	res, _, err := answer(context.Background(), t, "exit 3\n", "Yes")
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]bool{
		"made-up-secret": true, "xMADE-UP-SECRETx": true, "koto session flush made-up-bucket": true,
		"https://store.invalid": true, "at store.invalid:443": true,
		"cloud": true, "a cloud, b": true, "cloudy-desk": false, "mycloud": false, "desk": false, "": false,
	} {
		if got := res.HoldsSetting(text); got != want {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
	for address, texts := range map[string]map[string]bool{
		"https://acct.store.invalid:9000/x": {
			"https://acct.store.invalid:9000/x": true, "on acct.store.invalid:9000/x": true, "on acct.store.invalid:9000": true,
			"on ACCT.store.invalid": true, "https": false, "9000": false, "desk": false,
		},
		"acct.store.invalid:9000":                     {"on acct.store.invalid": true, "9000": false},
		"https://made-up-user:made-up-pass@h.invalid": {"made-up-pass": true, "made-up-user": true, "on h.invalid": true, "https": false},
		"https://h.invalid/account-0123/b?token=made-up-key&n=1": {
			"in account-0123": true, "with made-up-key": true, "token": false, "n": false, "desk": false,
		},
		"https://account-0123.h.invalid":     {"for account-0123": true, "account": false},
		"https://made%2Dup%2Duser@h.invalid": {"made%2Dup%2Duser": true, "made-up-user": true},
		"https://h.invalid/made%2Dup%2Dbox":  {"made%2Dup%2Dbox": true, "in made-up-box": true},
		"https://h.invalid/%4Dade-up-box":    {"%4Dade-up-box": true, "in Made-up-box": true, "in made-up-box": true, "desk": false},
		"https://h.invalid/%C3%89made-up":    {"in Émade-up": true, "desk": false},
		"https://u:%4Dade-up-w%@h.invalid/":  {"with %4Dade-up-w%": true, "desk": false},
		// Undone, this ends in a bare %, which can't be undone a second time. So only a
		// comparison in small letters, without undoing it again, finds it.
		"https://h.invalid/x%2F%4Dade-up-w%25": {"with Made-up-w%": true, "desk": false},
		"s.invalid/account-0123":               {"on s.invalid": true, "in account-0123": true, "desk": false},
		"//s.invalid/x":                        {"on s.invalid": true, "desk": false},
		"https://h.invalid/?t=made%2Dup%2Dt":   {"with made-up-t": true, "desk": false},
		"https://h.invalid/?t=%4Dade-up-t":     {"with made-up-t": true},
		// Addresses that url.Parse refuses.
		"https://u:made%2Dup%2Dpass@h.invalid:port/": {"with made-up-pass": true, "desk": false},
		"https://me:pw%@h.invalid/account-0123":      {"with pw%": true, "me": true, "on h.invalid": true, "in account-0123": true, "desk": false},
		"https://h.invalid:port/x":                   {"on h.invalid": true, "on h.invalid:port": true, "desk": false},
		"https://[::1]:port/x":                       {"on ::1": true, "desk": false},
	} {
		at := holdsAny([]string{"KOTO_SESSION_CLOUD_ENDPOINT=" + address})
		for text, want := range texts {
			if got := at(text); got != want {
				t.Errorf("%s, %q: %v, want %v", address, text, got, want)
			}
		}
	}
	if (Result{}).HoldsSetting("made-up-secret") {
		t.Error("a result of no answer knows a setting")
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		if text := fmt.Sprintf(verb, res); strings.Contains(text, "made-up") || strings.Contains(text, "store.invalid") {
			t.Errorf("%s of a result shows a setting", verb)
		}
	}
}

func TestAnswerNeedHearsThatNothingWasWritten(t *testing.T) {
	for script, want := range map[string]bool{
		`echo 'made-up-secret: nothing was written' >&2; exit 3`:               true,
		`echo '{"error":"No. Nothing was recorded. Give it there"}'; exit 2`:   true,
		`echo 'something else' >&2; exit 3`:                                    false,
		`echo '{"error":"the answer was written","code":"push_owed"}'; exit 3`: false,
	} {
		res, _, err := answer(context.Background(), t, script+"\n", "Yes")
		if err != nil {
			t.Fatal(err)
		}
		if res.Unwritten != want {
			t.Errorf("%s: Unwritten %v, want %v", script, res.Unwritten, want)
		}
		if strings.Contains(string(res.Stdout), "made-up-secret") {
			t.Error("standard error is in the result")
		}
	}
}

func TestNewOptionTakesOnlyALabelKotoCouldKeep(t *testing.T) {
	for _, ok := range []string{"Yes", " -x", strings.Repeat("a", 4096)} {
		if o, err := NewOption(ok); err != nil || o.Arg() != "--option="+ok {
			t.Errorf("a label of %d bytes: %v", len(ok), err)
		}
	}
	for _, bad := range []string{"", " \t\n", "a\x00b", "\xff", strings.Repeat("a", 4097)} {
		if o, err := NewOption(bad); err == nil || o.Arg() != "" {
			t.Errorf("NewOption(%.20q) was accepted", bad)
		}
	}
}
