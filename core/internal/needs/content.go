package needs

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/shown"
)

// ContentReader runs koto's read of one need's content. kotorun.Runner is
// the real one.
type ContentReader interface {
	Content(ctx context.Context, id kotorun.NeedID) (kotorun.Result, error)
}

// codeNoContent is koto's refusal, with exit 2, when it holds no content for
// the need, or no need by that identity.
const codeNoContent = "decision_not_found"

// maxCommand is the longest command a content may carry, in bytes, as
// shirabe writes them.
const maxCommand = 1024

// mustPrefix starts a content key whose writer says that a reader which
// doesn't know it can't show the content properly.
const mustPrefix = "must_"

// contentFields is the part of a need's content the page is given, but for its
// command: parseContent takes that from the raw object, so one of another type
// is withheld rather than making the whole content not_shown. question is the
// whole composed text, context and problem and closing question in one, and ask
// the closing question alone.
type contentFields struct {
	Context  *string          `json:"context"`
	Problem  *string          `json:"problem"`
	Ask      *string          `json:"ask"`
	Question *string          `json:"question"`
	Needed   *string          `json:"needed"`
	Label    *string          `json:"label"`
	Standing bool             `json:"standing"`
	Options  []map[string]any `json:"options"`
	Waiting  []string         `json:"waiting"`
}

// ReadContent reads the content of the need id and answers from koto's exit
// code and answer:
//
//   - exit 0 with a JSON object in shape: read, with its fields;
//   - exit 0 with anything else, one holding a must_ key among them:
//     not_shown;
//   - exit 2 refusing with decision_not_found: none;
//   - anything else, a run that failed or was cut at the time limit and a
//     koto without the command included: unreadable.
//
// koto's stderr is never read; nothing is remembered between reads.
func ReadContent(ctx context.Context, koto ContentReader, id kotorun.NeedID) pagedata.NeedContent {
	res, err := koto.Content(ctx, id)
	switch {
	case err != nil:
		return pagedata.NeedContent{Status: pagedata.ContentUnreadable}
	case res.ExitCode == 0:
		return parseContent(res.Stdout)
	case res.ExitCode == exitUsage && noContent(res.Stdout):
		return pagedata.NeedContent{Status: pagedata.ContentNone}
	}
	return pagedata.NeedContent{Status: pagedata.ContentUnreadable}
}

// noContent reports whether a refusal is koto saying it holds no content for
// the need, which this command writes with its code at the top level.
func noContent(stdout []byte) bool {
	var r struct {
		Code string `json:"code"`
	}
	return json.Unmarshal(stdout, &r) == nil && r.Code == codeNoContent
}

// parseContent reads the bytes koto keeps for a need. The session that
// raised the need wrote them, so nothing about them is taken for granted: a
// content that isn't a JSON object, holds a key starting must_, gives a key
// bunki reads another type than its own, or asks nothing at all is not_shown
// whole, never shown in part as if it were all. A command that isn't one line
// of printable ASCII is withheld and said to be, never trimmed or repaired.
// Any other key bunki doesn't know is passed over.
func parseContent(stdout []byte) pagedata.NeedContent {
	notShown := pagedata.NeedContent{Status: pagedata.ContentNotShown}
	var raw map[string]any
	var f contentFields
	if json.Unmarshal(stdout, &raw) != nil || raw == nil || hasMust(raw) || json.Unmarshal(stdout, &f) != nil {
		return notShown
	}
	ask := f.Ask
	// Without the parts it was composed from, the whole text is the only
	// place some of it may be.
	if blank(ask) || (blank(f.Context) && blank(f.Problem) && !blank(f.Question)) {
		ask = f.Question
	}
	if blank(ask) {
		return notShown
	}
	c := pagedata.NeedContent{
		Status:   pagedata.ContentRead,
		Needed:   shownText(f.Needed),
		Ask:      shownText(ask),
		Context:  shownText(f.Context),
		Problem:  shownText(f.Problem),
		Label:    shownText(f.Label),
		Standing: f.Standing,
	}
	// As in every other field, null and blank are no command.
	if v := raw["command"]; v != nil {
		s, ok := v.(string)
		switch {
		case ok && blank(&s):
		case ok && oneLineASCII(s):
			c.Command = s
		default:
			c.CommandWithheld = true
		}
	}
	for _, o := range f.Options {
		opt, ok := contentOption(o)
		if !ok {
			return notShown
		}
		c.Options = append(c.Options, opt)
	}
	for _, w := range f.Waiting {
		if t := shownText(&w); t != nil {
			c.Waiting = append(c.Waiting, *t)
		}
	}
	return c
}

// contentOption is one possible answer, or false when it isn't in shape: its
// label must be there, and no key may start with must_.
func contentOption(o map[string]any) (pagedata.ContentOption, bool) {
	if hasMust(o) {
		return pagedata.ContentOption{}, false
	}
	text := func(key string) (*pagedata.ShownText, bool) {
		v, there := o[key]
		if !there || v == nil {
			return nil, true
		}
		s, ok := v.(string)
		return shownText(&s), ok
	}
	label, ok1 := text("label")
	stored, _ := o["label"].(string)
	reason, ok2 := text("reason")
	description, ok3 := text("description")
	rule, ok4 := text("rule")
	standing, ok5 := o["standing"].(bool)
	if !ok5 && o["standing"] != nil {
		return pagedata.ContentOption{}, false
	}
	if !ok1 || !ok2 || !ok3 || !ok4 || label == nil {
		return pagedata.ContentOption{}, false
	}
	return pagedata.ContentOption{Label: *label, Reason: reason, Description: description, Rule: rule, Standing: standing, Stored: stored}, true
}

// hasMust reports whether o holds a key its writer says can't be passed over.
func hasMust(o map[string]any) bool {
	for k := range o {
		if strings.HasPrefix(k, mustPrefix) {
			return true
		}
	}
	return false
}

// blank reports whether a text is left out or holds nothing to read.
func blank(s *string) bool { return s == nil || strings.TrimSpace(*s) == "" }

// shownText is s escaped and cut as a need's text is, or nil when it's blank.
func shownText(s *string) *pagedata.ShownText {
	if blank(s) {
		return nil
	}
	t := shown.Show(*s)
	return &pagedata.ShownText{Text: t.Text, Shortened: t.Shortened, FullText: t.Full}
}

// oneLineASCII reports whether a command is what shirabe says one is: one
// line of printable ASCII, at most maxCommand bytes. Such a command shows as
// itself, whole, so what the page shows and copies is what was written.
func oneLineASCII(s string) bool {
	return len(s) <= maxCommand && !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r > '~' })
}
