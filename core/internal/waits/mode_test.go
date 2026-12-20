package waits

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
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
	at := func(d time.Duration) *time.Time {
		when := now.Add(d)
		return &when
	}
	for _, c := range []struct {
		name string
		niwa NiwaFacts
		want string
	}{
		{"auto", NiwaFacts{Mode: "auto"}, pagedata.ModeNotInteractive},
		{"interactive", NiwaFacts{Mode: "interactive"}, pagedata.ModeInteractive},
		{"interactive, active long ago", NiwaFacts{Mode: "interactive", ActiveAt: at(-24 * time.Hour)}, pagedata.ModeInteractive},
		{"no mode, or one niwa couldn't read", NiwaFacts{}, pagedata.ModeInteractive},
		{"a mode bunki doesn't know", NiwaFacts{Mode: "Auto"}, pagedata.ModeInteractive},
		{"auto, active now", NiwaFacts{Mode: "auto", ActiveAt: at(0)}, pagedata.ModeInteractive},
		{"auto, active 899 seconds ago", NiwaFacts{Mode: "auto", ActiveAt: at(-899 * time.Second)}, pagedata.ModeInteractive},
		{"auto, active 900 seconds ago", NiwaFacts{Mode: "auto", ActiveAt: at(-900 * time.Second)}, pagedata.ModeNotInteractive},
		{"auto, active 60 seconds ahead", NiwaFacts{Mode: "auto", ActiveAt: at(60 * time.Second)}, pagedata.ModeInteractive},
		{"auto, active 61 seconds ahead", NiwaFacts{Mode: "auto", ActiveAt: at(61 * time.Second)}, pagedata.ModeNotInteractive},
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
			if got := ReadMode(context.Background(), f, harness(t), NiwaFacts{Mode: c.niwa}, time.Now()); got.Status != c.want {
				t.Fatalf("ReadMode = %s, want %s", got.Status, c.want)
			}
		})
	}
}
