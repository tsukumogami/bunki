package waits

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// modeFake answers every mode read with res and err, and counts the reads.
type modeFake struct {
	res   kotorun.Result
	err   error
	reads int
}

func (f *modeFake) Mode(_ context.Context, _ kotorun.HarnessID) (kotorun.Result, error) {
	f.reads++
	return f.res, f.err
}

func TestReadModeMapsEachAnswer(t *testing.T) {
	for _, c := range []struct {
		name   string
		stdout string
		exit   int
		err    error
		want   string
	}{
		{"interactive true is interactive", `{"v":1,"interactive":true,"because":"hand"}`, 0, nil, pagedata.ModeInteractive},
		{"interactive true with because no-record is interactive", `{"v":1,"interactive":true,"because":"no-record"}`, 0, nil, pagedata.ModeInteractive},
		{"interactive true with an unknown because is interactive", `{"v":1,"interactive":true,"because":"later"}`, 0, nil, pagedata.ModeInteractive},
		{"interactive false is not_interactive", `{"v":1,"interactive":false,"because":"record"}`, 0, nil, pagedata.ModeNotInteractive},
		{"exit 2 is unreadable", "", 2, nil, pagedata.ModeUnreadable},
		{"exit 1 with an error is unreadable", `{"v":1,"error":{"code":"unknown_session","message":"x"}}`, 1, nil, pagedata.ModeUnreadable},
		{"exit 1 with a good answer is unreadable", `{"v":1,"interactive":false,"because":"record"}`, 1, nil, pagedata.ModeUnreadable},
		{"an error member is unreadable", `{"v":1,"interactive":false,"because":"record","error":{"code":"x"}}`, 0, nil, pagedata.ModeUnreadable},
		{"v 2 is unreadable", `{"v":2,"interactive":false,"because":"record"}`, 0, nil, pagedata.ModeUnreadable},
		{"v missing is unreadable", `{"interactive":false,"because":"record"}`, 0, nil, pagedata.ModeUnreadable},
		{"v as a string is unreadable", `{"v":"1","interactive":false}`, 0, nil, pagedata.ModeUnreadable},
		{"interactive as a string is unreadable", `{"v":1,"interactive":"false"}`, 0, nil, pagedata.ModeUnreadable},
		{"interactive null is unreadable", `{"v":1,"interactive":null}`, 0, nil, pagedata.ModeUnreadable},
		{"interactive missing is unreadable", `{"v":1,"because":"record"}`, 0, nil, pagedata.ModeUnreadable},
		{"an array is unreadable", `[{"v":1,"interactive":true}]`, 0, nil, pagedata.ModeUnreadable},
		{"null is unreadable", `null`, 0, nil, pagedata.ModeUnreadable},
		{"not JSON is unreadable", `interactive`, 0, nil, pagedata.ModeUnreadable},
		{"a run error is unreadable", "", 0, errors.New("koto didn't finish within 3s"), pagedata.ModeUnreadable},
		{"an answer past the cap is unreadable", "", 0, kotorun.ErrAnswerTooLarge, pagedata.ModeUnreadable},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &modeFake{res: kotorun.Result{Stdout: []byte(c.stdout), ExitCode: c.exit}, err: c.err}
			got := ReadMode(context.Background(), f, harness(t), NiwaFacts{}, time.Now())
			if got.Status != c.want || f.reads != 1 {
				t.Fatalf("ReadMode = %+v after %d reads, want %s after one", got, f.reads, c.want)
			}
		})
	}
}

// TestReadModeNoRecordFollowsNiwa checks what decides a session koto holds no
// mode for: niwa's auto makes it not_interactive unless a person was active in
// it within PersonWindow, and anything else niwa says leaves it interactive.
func TestReadModeNoRecordFollowsNiwa(t *testing.T) {
	now := time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)
	at := func(d time.Duration) tasks.Activity {
		when := now.Add(d)
		return tasks.Activity{Known: true, At: &when}
	}
	notRecent := tasks.Activity{Known: true}
	for _, c := range []struct {
		name string
		niwa NiwaFacts
		want string
	}{
		{"auto, nobody active recently", NiwaFacts{Mode: "auto", Activity: notRecent}, pagedata.ModeNotInteractive},
		{"auto, niwa can't tell", NiwaFacts{Mode: "auto"}, pagedata.ModeInteractive},
		{"interactive", NiwaFacts{Mode: "interactive", Activity: notRecent}, pagedata.ModeInteractive},
		{"interactive, active long ago", NiwaFacts{Mode: "interactive", Activity: at(-24 * time.Hour)}, pagedata.ModeInteractive},
		{"no mode, or one niwa couldn't read", NiwaFacts{Activity: notRecent}, pagedata.ModeInteractive},
		{"a mode bunki doesn't know", NiwaFacts{Mode: "Auto", Activity: notRecent}, pagedata.ModeInteractive},
		{"auto, active now", NiwaFacts{Mode: "auto", Activity: at(0)}, pagedata.ModeInteractive},
		{"auto, active 899 seconds ago", NiwaFacts{Mode: "auto", Activity: at(-899 * time.Second)}, pagedata.ModeInteractive},
		{"auto, active 900 seconds ago", NiwaFacts{Mode: "auto", Activity: at(-900 * time.Second)}, pagedata.ModeNotInteractive},
		{"auto, active 60 seconds ahead", NiwaFacts{Mode: "auto", Activity: at(60 * time.Second)}, pagedata.ModeInteractive},
		{"auto, active 61 seconds ahead", NiwaFacts{Mode: "auto", Activity: at(61 * time.Second)}, pagedata.ModeNotInteractive},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &modeFake{res: kotorun.Result{Stdout: []byte(`{"v":1,"interactive":true,"because":"no-record"}`)}}
			if got := ReadMode(context.Background(), f, harness(t), c.niwa, now); got.Status != c.want {
				t.Fatalf("ReadMode = %s, want %s", got.Status, c.want)
			}
		})
	}
}

// TestReadModeKotoWinsOverNiwa checks niwa's facts change none of koto's other
// answers, in either direction, and no failed read.
func TestReadModeKotoWinsOverNiwa(t *testing.T) {
	for _, c := range []struct {
		name   string
		stdout string
		exit   int
		niwa   string
		want   string
	}{
		{"set interactive by hand", `{"v":1,"interactive":true,"because":"hand"}`, 0, "auto", pagedata.ModeInteractive},
		{"a live lease", `{"v":1,"interactive":true,"because":"lease"}`, 0, "auto", pagedata.ModeInteractive},
		{"recent activity", `{"v":1,"interactive":true,"because":"activity"}`, 0, "auto", pagedata.ModeInteractive},
		{"a because bunki doesn't know", `{"v":1,"interactive":true,"because":"later"}`, 0, "auto", pagedata.ModeInteractive},
		{"no because", `{"v":1,"interactive":true}`, 0, "auto", pagedata.ModeInteractive},
		{"a because that isn't a string", `{"v":1,"interactive":true,"because":["no-record"]}`, 0, "auto", pagedata.ModeInteractive},
		{"set auto by hand", `{"v":1,"interactive":false,"because":"hand"}`, 0, "interactive", pagedata.ModeNotInteractive},
		{"a launch record", `{"v":1,"interactive":false,"because":"record"}`, 0, "interactive", pagedata.ModeNotInteractive},
		{"a launch record beside niwa's auto", `{"v":1,"interactive":false,"because":"record"}`, 0, "auto", pagedata.ModeNotInteractive},
		{"a failed read that says no-record", `{"v":1,"interactive":true,"because":"no-record"}`, 1, "auto", pagedata.ModeUnreadable},
		{"an error beside no-record", `{"v":1,"interactive":true,"because":"no-record","error":{"code":"x"}}`, 0, "auto", pagedata.ModeUnreadable},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &modeFake{res: kotorun.Result{Stdout: []byte(c.stdout), ExitCode: c.exit}}
			if got := ReadMode(context.Background(), f, harness(t), NiwaFacts{Mode: c.niwa, Activity: tasks.Activity{Known: true}}, time.Now()); got.Status != c.want {
				t.Fatalf("ReadMode = %s, want %s", got.Status, c.want)
			}
		})
	}
}

// ending is koto's answer for a session interactive by because, which a person
// last used at active, with leases that end at the times given.
func ending(because, record string, active time.Time, leases ...time.Time) string {
	stamp := func(at time.Time) string { return `"` + at.Format(time.RFC3339Nano) + `"` }
	var ls []string
	for i, at := range leases {
		ls = append(ls, `{"holder":"h`+string(rune('a'+i))+`","kind":"program","expires_at":`+stamp(at)+`}`)
	}
	activity := "null"
	if !active.IsZero() {
		activity = `{"at":` + stamp(active) + `}`
	}
	return `{"v":1,"interactive":true,"because":"` + because + `","record":` + record + `,"leases":[` + strings.Join(ls, ",") + `],"activity":` + activity + `}`
}

func modeOf(t *testing.T, stdout string) Mode {
	t.Helper()
	m, ok := ModeOf(kotorun.Result{Stdout: []byte(stdout)}, nil)
	if !ok {
		t.Fatalf("%s is no mode", stdout)
	}
	return m
}

// TestModeAtALaterMoment checks when an answer koto gave stops standing by the
// clock alone, and what it's followed by.
func TestModeAtALaterMoment(t *testing.T) {
	const auto = `{"mode":"auto"}`
	now := time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)
	in := func(d time.Duration) time.Time { return now.Add(d) }
	unattended := NiwaFacts{Mode: "auto", Activity: tasks.Activity{Known: true}}
	for _, c := range []struct {
		name  string
		text  string
		niwa  NiwaFacts
		turns time.Duration // 0 for never
	}{
		{"used, with a record", ending(becauseActivity, auto, now), NiwaFacts{}, 15 * time.Minute},
		{"used, with no record, where niwa says nobody's there", ending(becauseActivity, "null", now), unattended, 15 * time.Minute},
		{"used, with no record, where niwa says nothing", ending(becauseActivity, "null", now), NiwaFacts{}, 0},
		{"a lease", ending(becauseLease, auto, time.Time{}, in(time.Minute)), NiwaFacts{}, time.Minute},
		{"two leases", ending(becauseLease, auto, time.Time{}, in(time.Minute), in(3*time.Minute)), NiwaFacts{}, 3 * time.Minute},
		{"a lease that ends inside the person's window", ending(becauseLease, auto, now, in(time.Minute)), NiwaFacts{}, 15 * time.Minute},
		{"set by hand", ending("hand", `{"mode":"interactive"}`, now, in(time.Minute)), unattended, 0},
		{"no times given", ending(becauseActivity, auto, time.Time{}), NiwaFacts{}, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := modeOf(t, c.text)
			if c.turns == 0 {
				if got := m.At(c.niwa, in(24*time.Hour)); got.Status != pagedata.ModeInteractive {
					t.Errorf("a day later it's %s", got.Status)
				}
				return
			}
			before, after := m.At(c.niwa, in(c.turns-time.Millisecond)), m.At(c.niwa, in(c.turns))
			if before.Status != pagedata.ModeInteractive || after.Status != pagedata.ModeNotInteractive {
				t.Errorf("just before %v it's %s, and then %s", c.turns, before.Status, after.Status)
			}
		})
	}
}

// TestRenews checks what tells a renewal of a lease from any other change, on
// the answers koto itself gave.
func TestRenews(t *testing.T) {
	answer := func(name string) Mode {
		text, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "koto", "store", "answers", name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		return modeOf(t, string(text))
	}
	holder := kotorun.HolderFor("/ws")
	mine := func(m Mode) Mode {
		// The fixture's lease has another holder than any root gives.
		m.leases = maps.Clone(m.leases)
		for who, until := range m.leases {
			delete(m.leases, who)
			m.leases[leaseKind+" "+holder.Arg()] = until
		}
		return m
	}
	none, taken, renewed, released := answer("mode-get"), mine(answer("lease-take")), mine(answer("lease-renew")), answer("lease-release")
	if !renewed.Renews(taken, holder) {
		t.Error("koto's answer to a renewal doesn't read as one")
	}
	first, _ := taken.LeaseEnd(holder)
	if end, held := renewed.LeaseEnd(holder); !held || !end.After(first) {
		t.Errorf("the renewed lease ends at %v, %v, want later than %v", end, held, first)
	}
	if _, held := released.LeaseEnd(holder); held {
		t.Error("a released lease still has an end")
	}
	if _, held := taken.LeaseEnd(kotorun.HolderFor("/another")); held {
		t.Error("another workspace's lease has this one's end")
	}
	other := mine(answer("lease-renew"))
	other.leases["program another"] = time.Now()
	for name, pair := range map[string][2]Mode{
		"a first take": {taken, none}, "a release": {released, renewed},
		"another's lease": {other, taken}, "another's lease gone": {renewed, other},
		"another record": {mine(answer("mode-hand")), taken},
	} {
		if pair[0].Renews(pair[1], holder) {
			t.Errorf("%s reads as a renewal", name)
		}
	}
	if renewed.Renews(taken, kotorun.HolderFor("/another")) {
		t.Error("a lease of another workspace reads as this one's")
	}
}
