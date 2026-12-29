package transcript

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// laterCaps bound the read past an earlier window's end for what became of
// the calls that waited there, as earlierCaps bound the read back.
var laterCaps = fsread.Caps{MaxBytes: 4 << 20, MaxLine: 4 << 20}

// CallsWithLater is calls, which ConversationWithCalls gave with doc, an
// earlier window of t's conversation, as the record past the window's end
// tells them: each call that waited at the end has its Done set when its
// result or the end of its turn is there. After them come the calls made since
// while one of calls still waited, with no Burst, being counted in none of the
// window's items. Without those a call of the window can look like the only one
// a request fits when it isn't. calls itself isn't changed.
func (s Source) CallsWithLater(_ context.Context, t tasks.Task, doc pagedata.Conversation, calls []Call) ([]Call, error) {
	end, err := strconv.ParseInt(doc.End, 10, 64)
	if err != nil {
		return nil, err
	}
	path, status, problem := s.locate(t)
	if status != pagedata.StatusOK {
		return nil, errors.New("the record can't be read again: " + status + " " + problem)
	}
	return laterCalls(path, end, calls)
}

// laterCalls reads the record at path on from the cut at end, for permission
// lines; settle reads there for the calls' facts. It stops once no call of calls
// waits: what's asked after that can't be for one of them. That takes a call to be
// in the record before any result with a later time, as the harness writes them.
// It reads nothing when none waits at end, as when a prompt is there. When
// laterCaps end the read first, the calls it didn't reach stand as one that could
// be any, made when the last line it read was written: Unsure, with no Tool.
func laterCalls(path string, end int64, calls []Call) ([]Call, error) {
	out := slices.Clone(calls)
	settled := func() bool {
		return !slices.ContainsFunc(out[:len(calls)], func(c Call) bool { return c.Done.IsZero() })
	}
	if settled() {
		return out, nil
	}
	info, err := fsread.Lstat(path)
	if err != nil {
		return nil, err
	}
	done := false
	var last time.Time
	// It isn't told of a skipped line: one that long is past laterCaps' byte
	// cap too, so the read ends there and the Unsure call below stands for it.
	_, err = fsread.LinesFrom(path, laterCaps, end, func(raw []byte, _ int64) bool {
		l, ok := classify(raw)
		if !ok || l.IsSidechain || l.IsMeta || l.IsCompactSummary {
			return true
		}
		if at, err := time.Parse(time.RFC3339Nano, l.Timestamp); err == nil {
			last = at
		}
		switch c, _, _ := countLine(l, false); {
		case c == promptCut || c == commandCut:
			for i := range out {
				out[i].end(l.Timestamp)
			}
			done = true
		case l.Type == "user":
			uses, _ := resultUses(l)
			for _, use := range uses {
				for i := range out {
					if out[i].use == use {
						out[i].end(l.Timestamp)
					}
				}
			}
			done = settled()
		case l.Type == "assistant":
			for _, b := range assistantBlocks(l.Message.Content) {
				if b.Type != "tool_use" {
					continue
				}
				if b.Name == "" {
					b.Name = unknownTool
				}
				out = append(out, newCall("", "", b, l.Timestamp))
			}
		}
		return !done
	}, nil)
	if err != nil {
		return nil, err
	}
	if !done && info.Size()-end > laterCaps.MaxBytes {
		out = append(out, Call{Unsure: true, At: last})
	}
	return out, nil
}
