package permreq

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/shown"
)

// maxQuestionInput bounds a question's input, since the page gets all of it.
const maxQuestionInput = 64 << 10

// Pick is what the person chose for one of the questions asked together. One
// they skipped has none.
type Pick struct {
	Question int    // its place in the questions, from 0
	Options  []int  // the places of the options chosen, from 0
	Text     string // what they typed instead of, or beside, the options
}

// question is one of the questions asked together, in the agent's own words.
type question struct {
	header, text string
	multiple     bool
	options      []option
}

type option struct{ label, description, preview string }

// readQuestions reads what a question's input asks. It reports false for one
// whose answer the agent might read as another than the person gave: one that
// isn't in the documented shape, is too large, has two keys that differ only in
// case, or has two questions, or two options of one, whose texts look the same (look
// says when). Labels that hold ", " are taken, though several of them joined can read as another
// choice: the agent wrote them, and the joined string is all the protocol has.
func readQuestions(input json.RawMessage) ([]question, bool) {
	if len(input) > maxQuestionInput || !keysDiffer(json.NewDecoder(bytes.NewReader(input))) {
		return nil, false
	}
	// Maps, since a struct's fields would also take keys in another case.
	var fields map[string]json.RawMessage
	var list []map[string]json.RawMessage
	if json.Unmarshal(input, &fields) != nil || json.Unmarshal(fields["questions"], &list) != nil || len(list) == 0 {
		return nil, false
	}
	var qs []question
	texts := map[string]bool{}
	for _, f := range list {
		var q question
		var options []map[string]json.RawMessage
		if !readName(f, "question", &q.text) || texts[look(q.text)] ||
			!readField(f, "header", &q.header) || !readField(f, "multiSelect", &q.multiple) ||
			!readField(f, "options", &options) || len(options) == 0 {
			return nil, false
		}
		texts[look(q.text)] = true
		labels := map[string]bool{}
		for _, f := range options {
			var o option
			if !readName(f, "label", &o.label) || labels[look(o.label)] ||
				!readField(f, "description", &o.description) || !readField(f, "preview", &o.preview) {
				return nil, false
			}
			labels[look(o.label)] = true
			q.options = append(q.options, o)
		}
		qs = append(qs, q)
	}
	return qs, true
}

// readField reads a field that may be missing.
func readField(fields map[string]json.RawMessage, name string, into any) bool {
	raw, ok := fields[name]
	return !ok || json.Unmarshal(raw, into) == nil
}

// readName reads a text the answer repeats, so it can't be missing. Go reads
// what isn't a character as U+FFFD, so a text with one might not go back as it
// came.
func readName(fields map[string]json.RawMessage, name string, into *string) bool {
	return readField(fields, name, into) && strings.TrimSpace(*into) != "" && !strings.ContainsRune(*into, utf8.RuneError)
}

// keysDiffer reads one JSON value and reports whether no object in it has two
// keys that differ only in case. canShow checks only the outermost one, which
// is enough for a card; what a question asks is in the objects inside it.
func keysDiffer(d *json.Decoder) bool {
	t, err := d.Token()
	if err != nil {
		return false
	}
	switch t {
	case json.Delim('['):
		for d.More() {
			if !keysDiffer(d) {
				return false
			}
		}
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			t, err := d.Token()
			key, ok := t.(string)
			if err != nil || !ok || seen[fold(key)] || !keysDiffer(d) {
				return false
			}
			seen[fold(key)] = true
		}
	default:
		return true
	}
	_, err = d.Token()
	return err == nil
}

// chosen is the picks as answers, by question text, or nil when they aren't an
// answer: there are none, or one names something that isn't there, names a
// question another pick named, chooses nothing, or chooses more than its
// question takes.
func chosen(qs []question, picks []Pick) map[string]string {
	answers := map[string]string{}
	for _, p := range picks {
		if p.Question < 0 || p.Question >= len(qs) {
			return nil
		}
		q := qs[p.Question]
		if _, twice := answers[q.text]; twice {
			return nil
		}
		// In the order the agent offered them, however they were clicked.
		var words []string
		for i, o := range q.options {
			if slices.Contains(p.Options, i) {
				words = append(words, o.label)
			}
		}
		if len(words) != len(p.Options) {
			return nil // one named twice, or one that isn't there
		}
		if !blank(p.Text) {
			words = append(words, p.Text)
		}
		if len(words) == 0 || len(words) > 1 && !q.multiple {
			return nil
		}
		answers[q.text] = strings.Join(words, ", ")
	}
	if len(answers) == 0 {
		return nil
	}
	return answers
}

// blank reports whether a typed text has nothing a person could see in it, so
// it can't be an answer they meant to give.
func blank(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsSpace(r) && shown.Plain(string(r)) })
}

// questionsText is what a question's line shows: what was asked, and never what
// was answered.
func questionsText(qs []question) shown.Text {
	var texts []string
	for _, q := range qs {
		texts = append(texts, q.text)
	}
	return shown.Show(strings.Join(texts, "\n"))
}

// shownQuestion is a held question as the page shows it.
func shownQuestion(id string, qs []question, raised time.Time) *pagedata.Question {
	out := &pagedata.Question{ID: id, RaisedAt: raised.UTC().Format(time.RFC3339)}
	for _, q := range qs {
		part := pagedata.QuestionPart{Header: whole(q.header), Text: whole(q.text), Multiple: q.multiple}
		for _, o := range q.options {
			part.Options = append(part.Options, pagedata.QuestionOption{Label: whole(o.label), Description: whole(o.description), Preview: whole(o.preview)})
		}
		out.Questions = append(out.Questions, part)
	}
	return out
}

// look is the same for two texts that differ only in their white space, or in
// a character the page shows as an escape and that escape spelled out. It
// doesn't catch letters that only resemble each other, or an accented letter
// written in one character and in two.
func look(s string) string { return strings.Join(strings.Fields(whole(s)), " ") }

// whole is s escaped as a card's text is, and never cut.
func whole(s string) string {
	t := shown.Show(s)
	if t.Shortened {
		return t.Full
	}
	return t.Text
}
