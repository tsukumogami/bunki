package needs

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// fakeContent answers a content read with res and err.
type fakeContent struct {
	res kotorun.Result
	err error
}

func (k fakeContent) Content(context.Context, kotorun.NeedID) (kotorun.Result, error) {
	return k.res, k.err
}

// A command that isn't one line of printable ASCII of at most 1,024 bytes is
// withheld and said to be, with the rest of the content still read; no
// command at all is neither.
func TestContentCommandIsWholeOrWithheld(t *testing.T) {
	long := strings.Repeat("x", maxCommand)
	for _, c := range []struct {
		name     string
		command  any
		want     string
		withheld bool
	}{
		{"one line", "gh pr merge 12 --squash && echo \"done\"", "gh pr merge 12 --squash && echo \"done\"", false},
		{"1,024 bytes", long, long, false},
		{"1,025 bytes", long + "x", "", true},
		{"a line break", "one\ntwo", "", true},
		{"a tab", "one\ttwo", "", true},
		{"a non-ASCII character", "one\u00e9two", "", true},
		{"an invisible character", "one\u200btwo", "", true},
		{"a list", []string{"gh", "pr"}, "", true},
		{"a number", 12, "", true},
		{"null", nil, "", false},
		{"empty", "", "", false},
		{"blank", "  ", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, err := json.Marshal(map[string]any{"question": "Ship it?", "command": c.command})
			if err != nil {
				t.Fatal(err)
			}
			got := parseContent(b)
			if got.Status != pagedata.ContentRead || got.Command != c.want || got.CommandWithheld != c.withheld {
				t.Fatalf("content = %+v, want read, command %q, withheld %v", got, c.want, c.withheld)
			}
			if got.Ask == nil || got.Ask.Text != "Ship it?" {
				t.Fatalf("ask = %+v, want the question", got.Ask)
			}
		})
	}
	if got := parseContent([]byte(`{"question":"Ship it?"}`)); got.Command != "" || got.CommandWithheld {
		t.Fatalf("a content without a command = %+v, want none and nothing withheld", got)
	}
}

// The question part stands alone only when the background is there beside it;
// without that, the whole question shows, since it may hold the background.
func TestContentAsksTheWholeQuestionWithoutABackground(t *testing.T) {
	const part, whole = "Ship it?", "The build is red on arm64. Ship it?"
	for name, c := range map[string]struct {
		fields map[string]any
		want   string
	}{
		"no background":      {map[string]any{}, whole},
		"a blank background": {map[string]any{"context": " ", "problem": ""}, whole},
		"a context":          {map[string]any{"context": "The build is red."}, part},
		"a problem":          {map[string]any{"problem": "The build is red."}, part},
	} {
		c.fields["ask"], c.fields["question"] = part, whole
		b, err := json.Marshal(c.fields)
		if err != nil {
			t.Fatal(err)
		}
		if got := parseContent(b); got.Ask == nil || got.Ask.Text != c.want {
			t.Errorf("%s: ask = %+v, want %q", name, got.Ask, c.want)
		}
	}
}

// Each way koto can answer a content read has its own status.
func TestReadContentStatuses(t *testing.T) {
	for _, c := range []struct {
		name string
		k    fakeContent
		want string
	}{
		{"content in shape", fakeContent{res: kotorun.Result{Stdout: []byte(`{"question":"Ship it?","extra":1}`)}}, pagedata.ContentRead},
		{"a must_ key", fakeContent{res: kotorun.Result{Stdout: []byte(`{"question":"Ship it?","must_show":1}`)}}, pagedata.ContentNotShown},
		{"a must_ key in an option", fakeContent{res: kotorun.Result{Stdout: []byte(`{"question":"Ship it?","options":[{"label":"Yes","must_show":1}]}`)}}, pagedata.ContentNotShown},
		{"not an object", fakeContent{res: kotorun.Result{Stdout: []byte(`[]`)}}, pagedata.ContentNotShown},
		{"nothing asked", fakeContent{res: kotorun.Result{Stdout: []byte(`{}`)}}, pagedata.ContentNotShown},
		{"no content", fakeContent{res: kotorun.Result{ExitCode: 2, Stdout: []byte(`{"code":"decision_not_found"}`)}}, pagedata.ContentNone},
		{"another refusal", fakeContent{res: kotorun.Result{ExitCode: 2, Stdout: []byte(`{"code":"invalid"}`)}}, pagedata.ContentUnreadable},
		{"a reason never seen, nothing on stdout", fakeContent{res: kotorun.Result{ExitCode: 3}}, pagedata.ContentUnreadable},
		{"exit 2 with a reason never seen", fakeContent{res: kotorun.Result{ExitCode: 2, Stdout: []byte(`{"code":"made_up_reason"}`)}}, pagedata.ContentUnreadable},
		{"exit 2 with nothing on stdout", fakeContent{res: kotorun.Result{ExitCode: 2}}, pagedata.ContentUnreadable},
		{"not found with another exit code", fakeContent{res: kotorun.Result{ExitCode: 3, Stdout: []byte(`{"code":"decision_not_found"}`)}}, pagedata.ContentUnreadable},
		{"a failed run", fakeContent{err: errors.New("cut")}, pagedata.ContentUnreadable},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := ReadContent(context.Background(), c.k, kotorun.NeedID{}); got.Status != c.want {
				t.Fatalf("content = %+v, want %s", got, c.want)
			}
		})
	}
}

// What koto prints on standard error, run for real through a stand-in, never
// changes an answer: a content beside a note there is read, without a word of
// the note, and a reason given only there is one more failure.
func TestReadContentLeavesStandardErrorOut(t *testing.T) {
	id, err := kotorun.NewNeedID("anchor-a/000000000001")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, script, want string }{
		{"a note beside the content", `echo 'note: look here' >&2; printf '{"question":"Ship it?"}'; echo 'more' >&2`, pagedata.ContentRead},
		{"a made-up reason and nothing on stdout", `echo '{"code":"made_up_reason"}' >&2; exit 3`, pagedata.ContentUnreadable},
		{"not found, said on standard error only", `echo '{"code":"decision_not_found"}' >&2; exit 2`, pagedata.ContentUnreadable},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "koto"), []byte("#!/bin/sh\n"+c.script+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			got := ReadContent(context.Background(), kotorun.Runner{SearchPath: []string{dir, "/usr/bin", "/bin"}}, id)
			if got.Status != c.want {
				t.Fatalf("content = %+v, want %s", got, c.want)
			}
			if c.want == pagedata.ContentRead && got.Ask.Text != "Ship it?" {
				t.Fatalf("ask = %+v, want the content's own words", got.Ask)
			}
		})
	}
}

// Every text is escaped, and one too long for the page comes shortened with
// the whole of it beside it; what says an answer sets a rule comes through.
func TestContentTextsAreEscapedAndWhole(t *testing.T) {
	long := strings.Repeat("b", 5000)
	b, err := json.Marshal(map[string]any{
		"needed": "do\u202eit", "ask": "Ship\u202eit?", "context": long + "\u202e", "problem": "p\u200bq", "label": "l\u202em", "standing": true,
		"options": []any{
			map[string]any{"label": "Yes\u202e", "reason": "r\u202e", "description": "d\u202e", "rule": "always\u202e", "standing": true},
			map[string]any{"label": "No"},
		},
		"waiting": []string{"w\u202e"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := parseContent(b)
	if got.Status != pagedata.ContentRead || !got.Standing || len(got.Options) != 2 || len(got.Waiting) != 1 {
		t.Fatalf("content = %+v, want it read, with its rule, two answers and one waiting", got)
	}
	yes := got.Options[0]
	if !yes.Standing || got.Options[1].Standing || got.Options[1].Rule != nil {
		t.Errorf("answers = %+v, want only the first to set a rule", got.Options)
	}
	for name, text := range map[string]*pagedata.ShownText{
		"needed": got.Needed, "ask": got.Ask, "context": got.Context, "problem": got.Problem, "label": got.Label, "answer": &yes.Label,
		"reason": yes.Reason, "description": yes.Description, "rule": yes.Rule, "waiting": &got.Waiting[0],
	} {
		if text == nil {
			t.Errorf("%s is missing", name)
			continue
		}
		if strings.ContainsAny(text.Text+text.FullText, "\u202e\u200b") || !strings.Contains(text.Text+text.FullText, `\u`) {
			t.Errorf("%s = %+v, want its invisible character escaped", name, *text)
		}
	}
	if c := got.Context; c == nil || !c.Shortened || len(c.Text) >= len(long) || !strings.HasPrefix(c.FullText, long) {
		t.Errorf("the background isn't shortened with its whole text beside it")
	}
}
