package api

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"
)

// SetupSchema is the schema name every setup line carries.
const SetupSchema = "bunki-setup/1"

// The limits of a setup line. A line outside any of them is dropped whole.
// A line's length is counted in bytes, without the newline that ends it; a
// sentence's and a fix line's in characters, that is Unicode code points,
// so a sentence in any language gets the same room.
const (
	MaxSetupLine     = 64 << 10
	MaxSetupItems    = 6
	MaxSetupSentence = 500
	MaxSetupFixLines = 4
	MaxSetupFixLine  = 300
)

// The states of a setup item. Only SetupFailing refuses a start; an item
// that is SetupUnknown is one the check couldn't tell about, which is shown
// and refuses nothing. The desktop app sends the sign-in only as SetupUnknown.
const (
	SetupFailing = "failing"
	SetupUnknown = "unknown"
)

// ReasonSetupIncomplete is the reason a start is refused with while a setup
// item is failing.
const ReasonSetupIncomplete = "setup-incomplete"

// setupIDs is the closed set of things a setup item may be about.
var setupIDs = []string{"niwa", "koto", "shirabe", "claude", "plugin", "claude-sign-in"}

// SetupItem is one thing wrong, or not known to be right, in the person's
// setup, as whoever started bunki-core with --setup-on-stdin found it. The
// sentence and the fix lines are that program's words: bunki-core passes
// them on as they came and composes nothing. Fix is never nil, so it's
// always a JSON array.
type SetupItem struct {
	ID       string   `json:"id"`
	State    string   `json:"state"`
	Sentence string   `json:"sentence"`
	Fix      []string `json:"fix"`
}

// ParseSetup reads one setup line, without the newline that ended it, and
// returns its items, or false when the line is to be dropped. The line is
// one JSON document, the whole current state:
//
//	{"schema":"bunki-setup/1","items":[{"id":"claude-sign-in","state":"unknown","sentence":"...","fix":["claude auth login"]}]}
//
// It's dropped when it's longer than MaxSetupLine, isn't valid UTF-8, isn't
// that JSON, has another schema, has no items list, holds more than
// MaxSetupItems items or an id twice, or holds an item whose id is outside
// the set, whose state is neither failing nor unknown, whose sentence is
// empty, only white space or longer than MaxSetupSentence, or whose fix
// has more than MaxSetupFixLines lines or one longer than MaxSetupFixLine.
//
// An empty items list is a valid line saying nothing is failing; a line
// with no items list at all is dropped rather than read that way, since a
// cut or mistaken line mustn't lift a refusal. A sentence is required
// because the page has nothing else to say about the item. fix may be
// absent, null or empty, each of which gives an empty list. A field the
// core doesn't know is ignored and not passed on, so a later writer that
// says more still gets its items through.
//
// Invalid UTF-8 is refused before decoding because the decoder would
// replace it, and the sentence has to reach the page word for word.
func ParseSetup(line []byte) ([]SetupItem, bool) {
	if len(line) > MaxSetupLine || !utf8.Valid(line) {
		return nil, false
	}
	var doc struct {
		Schema string      `json:"schema"`
		Items  []SetupItem `json:"items"`
	}
	if err := json.Unmarshal(line, &doc); err != nil {
		return nil, false
	}
	if doc.Schema != SetupSchema || doc.Items == nil || len(doc.Items) > MaxSetupItems {
		return nil, false
	}
	seen := map[string]bool{}
	for i := range doc.Items {
		it := &doc.Items[i]
		if !slices.Contains(setupIDs, it.ID) || seen[it.ID] {
			return nil, false
		}
		seen[it.ID] = true
		if it.State != SetupFailing && it.State != SetupUnknown {
			return nil, false
		}
		if strings.TrimSpace(it.Sentence) == "" || utf8.RuneCountInString(it.Sentence) > MaxSetupSentence {
			return nil, false
		}
		if len(it.Fix) > MaxSetupFixLines {
			return nil, false
		}
		for _, f := range it.Fix {
			if utf8.RuneCountInString(f) > MaxSetupFixLine {
				return nil, false
			}
		}
		if it.Fix == nil {
			it.Fix = []string{}
		}
	}
	return doc.Items, true
}

// SetSetup replaces the setup state with items, which ParseSetup returned.
// It's safe to call while the server answers requests. Until it's called,
// and after a call with no items, the workspaces document carries an empty
// setup list and no start is refused for setup.
func (s *Server) SetSetup(items []SetupItem) {
	kept := make([]SetupItem, len(items))
	for i, it := range items {
		it.Fix = append([]string{}, it.Fix...)
		kept[i] = it
	}
	s.setupMu.Lock()
	s.setup = kept
	s.setupMu.Unlock()
}

// setupItems returns the setup state, never nil. The items are replaced
// whole and never changed in place, so the slice is safe to read once the
// lock is released.
func (s *Server) setupItems() []SetupItem {
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	if s.setup == nil {
		return []SetupItem{}
	}
	return s.setup
}

// setupRefusal returns the sentence of the first failing setup item, and
// whether there is one.
func (s *Server) setupRefusal() (string, bool) {
	for _, it := range s.setupItems() {
		if it.State == SetupFailing {
			return it.Sentence, true
		}
	}
	return "", false
}
