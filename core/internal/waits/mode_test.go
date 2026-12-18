package waits

import (
	"context"
	"errors"
	"testing"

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
			got := ReadMode(context.Background(), f, harness(t))
			if got.Status != c.want || f.reads != 1 {
				t.Fatalf("ReadMode = %+v after %d reads, want %s after one", got, f.reads, c.want)
			}
		})
	}
}
