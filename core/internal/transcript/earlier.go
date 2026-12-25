package transcript

import (
	"slices"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// earlierCaps bound the read back from a window's start for the calls that
// may still wait there: 4 MB in all, far more than the calls of one message
// usually take, and little enough to read when a window opens. A line may take
// all of it: earlierCalls isn't told of a longer one, and needn't be only while
// that line is past MaxBytes too.
var earlierCaps = fsread.Caps{MaxBytes: 4 << 20, MaxLine: 4 << 20}

// earlierCalls returns the calls made before the text cut at start in the
// agent message that text is part of, in the record's order. Each one whose
// result came before start has its Done set; the others may still wait there.
// They have no Burst, being counted in no item of the window.
//
// It reads backward, no further than the start of the agent message the cut
// is part of, since a call of an older message has its result: the model API
// takes a message's results all together, right after it, and the harness was
// seen to record them all before the next message. If one could still wait
// there after all, it's left out with nothing standing for it, and its line
// could go beside an equal call in the window. A turn's opening
// line ends the read too. A record whose lines name no message is read back
// to that opening line. When earlierCaps end the read first, the calls it
// didn't reach stand as one that could be any: Unsure, with no Tool. It stays
// so until the turn ends, though a later message would end it too: in the
// window, the lines it holds back are only placed less closely, never wrongly.
// With the window before in view, such a line follows that window's last item,
// which can be an equal call's group.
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
	}, nil)
	if err != nil || !textual {
		return nil, err
	}

	var calls []Call
	results := map[string]string{}
	whole := false
	// It isn't told of a skipped line: one that long is past earlierCaps' byte
	// cap, which ends the read with whole unset.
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
				if done, ok := results[b.ID]; ok {
					call.end(done)
				}
				calls = append(calls, call)
			}
		}
		return true
	}, nil)
	if err != nil {
		return nil, err
	}
	if !whole {
		calls = append(calls, Call{Unsure: true})
	}
	slices.Reverse(calls)
	return calls, nil
}
