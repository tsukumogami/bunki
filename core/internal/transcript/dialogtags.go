package transcript

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// questionTool is the harness's tool for a question dialog.
const questionTool = "AskUserQuestion"

// Bounds on the tags DialogTags returns.
const (
	// MaxDialogInput is the largest question call input DialogTags decodes;
	// a larger one gives no tags.
	MaxDialogInput = 64 << 10
	// MaxDialogTags is the most tags DialogTags returns; any after them are
	// left out.
	MaxDialogTags = 16
)

// needTag is koto's tag for a need in a question dialog's text.
var needTag = regexp.MustCompile(`\[need ([^\[\]]*)\]`)

// NeedIdentityPattern is koto's grammar for a need's identity, the one
// `koto decisions history` accepts: the raiser's session id (1 to 128
// letters, digits, '.', '_', '~' and '-', not starting with '.'), a slash,
// and the 12-digit decision id. The task list's schema holds dialog_needs
// to it.
const NeedIdentityPattern = `^[A-Za-z0-9_~-][A-Za-z0-9._~-]{0,127}/[0-9]{12}$`

var needIdentity = regexp.MustCompile(NeedIdentityPattern)

// dialogLine is the part of an assistant line DialogTags decodes.
type dialogLine struct {
	Message struct {
		Content []struct {
			Type  string          `json:"type"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	} `json:"message"`
}

// questionInput is the part of a question call's input searched for tags.
type questionInput struct {
	Questions []struct {
		Question string `json:"question"`
		Header   string `json:"header"`
		Options  []struct {
			Label       string `json:"label"`
			Description string `json:"description"`
		} `json:"options"`
	} `json:"questions"`
}

// DialogTags returns the koto need identities tagged `[need <identity>]` in
// the question dialog the session t points at last asked: the
// AskUserQuestion call on the record's last assistant line that isn't a
// sidechain's, searched in each question's text, header and choices. It
// keeps the first MaxDialogTags distinct identities that pass koto's
// grammar, in the order they appear, and gives none when that line holds no
// such call, belongs to another session, or carries an input past
// MaxDialogInput. The record is found as Conversation finds it and read
// backward from its end, so the read doesn't grow with the record.
//
// It reads the record only for a question wait; marks calls it for a task
// marked Waiting with kind question and no other.
func (s Source) DialogTags(t tasks.Task) ([]string, error) {
	if t.Session.Agent != "" && t.Session.Agent != claudeAgent {
		return nil, fmt.Errorf("agent %q keeps no harness record", t.Session.Agent)
	}
	if s.HomeErr != nil {
		return nil, s.HomeErr
	}
	real, status, problem := s.locate(t)
	switch status {
	case pagedata.StatusNothingRecorded:
		return nil, nil
	case pagedata.StatusUnreadable:
		return nil, errors.New(problem)
	}

	var last []byte
	err := fsread.LinesBack(real, fsread.RecordCaps, -1, func(raw []byte, _ int64) bool {
		l, ok := parseTurnLine(raw)
		if !ok || l.Type != "assistant" || l.IsSidechain {
			return true
		}
		if l.SessionID == t.Session.SessionID {
			last = raw
		}
		return false
	})
	if err != nil {
		return nil, err
	}
	return tagsOf(last), nil
}

// tagsOf reads the tags of the last question call on one assistant line,
// none when it holds no such call or the call's input is too large.
func tagsOf(line []byte) []string {
	// Only a line naming the tool is decoded past its type.
	if !bytes.Contains(line, []byte(questionTool)) {
		return nil
	}
	var l dialogLine
	if json.Unmarshal(line, &l) != nil {
		return nil
	}
	var input json.RawMessage
	for _, b := range l.Message.Content {
		if b.Type == "tool_use" && b.Name == questionTool {
			input = b.Input
		}
	}
	if len(input) == 0 || len(input) > MaxDialogInput {
		return nil
	}
	var q questionInput
	if json.Unmarshal(input, &q) != nil {
		return nil
	}
	var tags []string
	add := func(text string) {
		for _, m := range needTag.FindAllStringSubmatch(text, -1) {
			if len(tags) == MaxDialogTags {
				return
			}
			if id := m[1]; needIdentity.MatchString(id) && !slices.Contains(tags, id) {
				tags = append(tags, id)
			}
		}
	}
	for _, qu := range q.Questions {
		add(qu.Question)
		add(qu.Header)
		for _, o := range qu.Options {
			add(o.Label)
			add(o.Description)
		}
	}
	return tags
}
