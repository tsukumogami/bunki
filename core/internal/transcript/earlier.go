package transcript

import (
	"slices"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// earlierCaps bound the read back from a window's start for the calls that
// may still wait there: 4 MB in all.
var earlierCaps = fsread.Caps{MaxBytes: 4 << 20, MaxLine: 4 << 20}

// earlierCalls returns the calls of the open turn made before the text cut
// at start that may have had no result yet there, in the record's order and
// with the results that came before start. They have no Burst, being counted
// in no item of the window.
//
// It reads backward, no further than the start of the agent message the cut
// is part of: the harness records every result of a message before the next
// message, so a call of an older message has its result. A turn's opening
// line ends the read too. A record whose lines name no message is read back
// to that opening line. When earlierCaps end the read first, the calls it
// didn't reach stand as one that could be any: Unsure, with no Tool.
func earlierCalls(path string, start int64) ([]Call, error) {
	message := ""
	textual := false
	_, err := fsread.LinesFrom(path, fsread.RecordCaps, start, func(raw []byte, at int64) bool {
		if at != start {
			return false
		}
		if l, ok := classify(raw); ok {
			c, _, _ := countLine(l, false)
			textual = c == textCut
			message = l.Message.ID
		}
		return false
	})
	if err != nil || !textual {
		return nil, err
	}

	var calls []Call
	results := map[string]string{}
	whole := false
	err = fsread.LinesBack(path, earlierCaps, start, func(raw []byte, at int64) bool {
		whole = at == 0
		l, ok := classify(raw)
		if !ok || l.IsSidechain || l.IsMeta || l.IsCompactSummary {
			return true
		}
		switch c, _, _ := countLine(l, false); {
		case c == promptCut || c == commandCut:
			whole = true
			return false
		case l.Type == "user":
			uses, _ := resultUses(l)
			for _, use := range uses {
				results[use] = l.Timestamp
			}
		case l.Type == "assistant":
			if message != "" && l.Message.ID != "" && l.Message.ID != message {
				whole = true
				return false
			}
			blocks := assistantBlocks(l.Message.Content)
			for i := len(blocks) - 1; i >= 0; i-- {
				b := blocks[i]
				if b.Type != "tool_use" {
					continue
				}
				if b.Name == "" {
					b.Name = unknownTool
				}
				call := newCall("", "", b, l.Timestamp)
				if done, ok := results[b.ID]; ok && b.ID != "" {
					call.end(done)
				}
				calls = append(calls, call)
			}
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	if !whole {
		calls = append(calls, Call{Unsure: true})
	}
	slices.Reverse(calls)
	return calls, nil
}
