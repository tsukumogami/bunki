package kotorun

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotostore"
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
	r.SearchPath = []string{broken}
	if _, err := r.AnswerNeed(ctx, s, dir, o, n, d); !errors.Is(err, ErrNotStarted) {
		t.Errorf("a koto that can't start: %v, want ErrNotStarted", err)
	}
}

// A koto stopped at the limit may have recorded the answer, so its error is none
// of those that say it did nothing.
func TestAnswerNeedStoppedAtItsLimitIsUnclear(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, _, err := answer(ctx, t, "trap '' TERM\necho 'nothing was written' >&2\nsleep 30\n", "Yes")
	if err == nil || errors.Is(err, ErrNotStarted) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrNoAnswer) {
		t.Errorf("%v, want an error that doesn't say koto did nothing", err)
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
