// Package conversation puts a session's conversation together: the items read
// from its record, with the lines of the permission requests bunki held for it
// among them. The conversation route and the watch loop both use it, so a
// window is shown the same conversation whichever it comes from.
package conversation

import (
	"context"
	"slices"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// Source reads a window of one task's conversation, and the calls its bursts
// count. CallsWithLater gives an earlier window's calls again with what the
// record past its end says of them, in the same order, and then the calls made
// since, with no Burst.
type Source interface {
	ConversationWithCalls(ctx context.Context, t tasks.Task, w pagedata.ConversationWindow) (pagedata.Conversation, []transcript.Call)
	CallsWithLater(ctx context.Context, t tasks.Task, doc pagedata.Conversation, calls []transcript.Call) ([]transcript.Call, error)
}

// Lines are the lines of a session's ended requests.
type Lines struct {
	// All are the lines, oldest first, as items of kind permission.
	All []pagedata.Item

	// Asked says of each line, by its id, what its request asked and when.
	Asked map[string]permreq.Asked

	// ByTime is set for a session whose process bunki runs. permreq.Hosted
	// doesn't say what its lines' requests asked, so they go in by time
	// alone. Its times are to the millisecond for that: in whole seconds, a
	// line would come before a call of the same second.
	ByTime bool
}

// Place is doc, a window read from src with calls, with lines among its items,
// and with ItemsWithLines when it ends before another window. A doc whose
// status isn't ok is given back as it is.
func Place(ctx context.Context, src Source, t tasks.Task, doc pagedata.Conversation, calls []transcript.Call, lines Lines) pagedata.Conversation {
	if doc.Status != pagedata.StatusOK {
		return doc
	}
	within := linesWithin(lines.All, doc.StartTime, doc.EndTime)
	if lines.ByTime {
		doc.Items = mergeLines(doc.Items, within)
		return doc
	}
	// Before Items gets its lines, which this list places again.
	doc.ItemsWithLines = withLaterLines(ctx, src, t, doc, within, calls, lines)
	doc.Items = placeLines(doc.Items, within, calls, lines.Asked)
	return doc
}

// withLaterLines is placeLater for doc, a window read with calls, whose own
// lines are within. It's nil for a window that runs to the record's end, and
// when the record past the window can't be read: the page then keeps the line
// it has.
func withLaterLines(ctx context.Context, src Source, t tasks.Task, doc pagedata.Conversation, within []pagedata.Item, calls []transcript.Call, lines Lines) []pagedata.Item {
	if doc.EndTime == "" {
		return nil
	}
	later := linesWithin(lines.All, doc.EndTime, "")
	if len(later) == 0 {
		return nil
	}
	withLater, err := src.CallsWithLater(ctx, t, doc, calls)
	if err != nil {
		return nil
	}
	return placeLater(doc.Items, within, later, calls, withLater, lines.Asked)
}

// notIdentified starts the text of a line placeLines puts ahead of the items.
// It comes first because the page cuts a long line at its end, and it's in
// brackets so it doesn't read as part of the command after it.
const notIdentified = "(call not identified) "

// placeLines puts each permission line right after the call its request was
// for, splitting the call's burst there. A line whose call is from before the
// items, or could be, goes ahead of them all, where none of their calls is
// beside it. With the window before in view it follows that window's last
// item. That's usually its call's group, but the group can end with an equal
// call that isn't its own, so the line's text says that its call wasn't
// identified. The other lines go among items as mergeLines does.
// calls are the calls the items' bursts count, in order, after the ones from
// before the items that may still have waited where they start, and asked what
// each line's request asked, by the line's id.
//
// A line whose call could be in a line too long to read (omittedInTurn) goes by
// its time instead (laterPlace), which can still be right after the call that
// fits it.
//
// A burst split in parts keeps its id on the first part, and each later part
// has the id of its first call, so a part keeps its id as the burst grows.
func placeLines(items, lines []pagedata.Item, calls []transcript.Call, asked map[string]permreq.Asked) []pagedata.Item {
	claimed, ahead := claims(items, lines, calls, asked)
	return layOut(items, lines, calls, claimed, ahead, asked)
}

// placeLater is what placeLines gives for items, lines and calls, with each
// line of later that belongs to one of the items' calls put right after it. It
// gives nil when none does. later are lines of the windows after the items,
// where such a line stands ahead of a window's items under the same id.
// withLater is calls again, as the record past the items tells them, and then
// the calls made since while one of them waited
// (transcript.Source.CallsWithLater). The first len(calls) of withLater have to
// be calls, in their order, and the rest have no Burst: a place in withLater is
// used in calls.
//
// A line that isn't surely one call's is left out: one that a call from before
// or after the items fits too, or whose call another line claims, or one whose
// call could be in a line too long to read (omittedInTurn). Nothing else
// changes, so without the lines it adds, and with the parts they split joined,
// the list is placeLines'.
func placeLater(items, lines, later []pagedata.Item, calls, withLater []transcript.Call, asked map[string]permreq.Asked) []pagedata.Item {
	claimed, ahead := claims(items, lines, calls, asked)
	more, _ := claims(items, later, withLater, asked)
	added := false
	for i, ls := range more {
		// layOut asks omittedInTurn again, but of every line: here the answer
		// decides whether there's a line to add, so a list to give, at all.
		if len(ls) == 1 && len(claimed[i]) == 0 && !omittedInTurn(items, calls[i].Burst, asked[ls[0].ID].At) {
			claimed[i] = ls
			added = true
		}
	}
	if !added {
		return nil
	}
	return layOut(items, lines, calls, claimed, ahead, asked)
}

// omittedInTurn reports whether a line of the record too long to read was left
// out in the turn of the burst with the id burst, unless a message later than
// at stands between the two: the line was then written after the request. Such
// a line can hold a call beside a long text, so a request raised at that time
// can be for that call, though one of the burst's fits it. A line left out
// before the burst counts too: calls made together wait together.
//
// Only the items' part of the turn is seen here. Such a line before or after
// the items is over the caps of the reads there (transcript's earlierCaps and
// laterCaps), so a read that gets to it ends, and an Unsure call stands for it.
// Those caps have to stay under fsread.RecordCaps.MaxLine, which transcript's
// TestReadsPastAWindowEndAtALineLeftOut holds.
func omittedInTurn(items []pagedata.Item, burst string, at time.Time) bool {
	from := slices.IndexFunc(items, func(it pagedata.Item) bool { return it.ID == burst })
	if from < 0 {
		return true
	}
	opensTurn := func(it pagedata.Item) bool {
		return it.Kind == pagedata.KindPrompt || it.Kind == pagedata.KindUnknownCommand
	}
	for i := from - 1; i >= 0 && !opensTurn(items[i]); i-- {
		if items[i].Kind == pagedata.KindOmitted {
			return true
		}
	}
	for _, it := range items[from+1:] {
		if t, ok := itemTime(it); opensTurn(it) || ok && t.After(at) {
			return false
		}
		if it.Kind == pagedata.KindOmitted {
			return true
		}
	}
	return false
}

// claims finds the call each of lines was for. claimed holds, by the call's
// place in calls, the lines that claim it, and ahead the lines whose call is
// outside the items, or could be, saying that it wasn't identified. That's a
// call from before them, or with CallsWithLater's calls also one from after
// them, and placeLater doesn't use ahead then. A line in neither has no call
// that can be told.
func claims(items, lines []pagedata.Item, calls []transcript.Call, asked map[string]permreq.Asked) (claimed map[int][]pagedata.Item, ahead []pagedata.Item) {
	claimed = map[int][]pagedata.Item{}
	for _, l := range lines {
		i, outside := callFor(l, calls, asked[l.ID])
		switch {
		case outside || raisedBefore(items, asked[l.ID]):
			l.Text = notIdentified + l.Text
			ahead = append(ahead, l)
		case i >= 0:
			claimed[i] = append(claimed[i], l)
		}
	}
	return claimed, ahead
}

// layOut puts the lines ahead before items, each line that alone claims a call
// right after it, and the rest of lines among items as mergeLines does. A line
// whose call could be in a line too long to read is held back from the call it
// claims, and goes where laterPlace says. A line that's in claimed and not in
// lines has to have passed omittedInTurn already, as placeLater's have.
func layOut(items, lines []pagedata.Item, calls []transcript.Call, claimed map[int][]pagedata.Item, ahead []pagedata.Item, asked map[string]permreq.Asked) []pagedata.Item {
	placed := map[string]bool{}
	for _, l := range ahead {
		placed[l.ID] = true
	}
	after := map[int][]pagedata.Item{} // the lines right after each call
	held := map[string]string{}        // the burst of the call each line held back claims, by the line's id
	for i, ls := range claimed {
		// A call asks once, so with two lines at least one is another
		// call's, a subagent's perhaps, and nothing says which.
		if len(ls) != 1 {
			continue
		}
		if omittedInTurn(items, calls[i].Burst, asked[ls[0].ID].At) {
			held[ls[0].ID] = calls[i].Burst
		} else {
			after[i] = ls
		}
		placed[ls[0].ID] = true
	}
	var rest []pagedata.Item
	for _, l := range lines {
		if !placed[l.ID] {
			rest = append(rest, l)
		}
	}
	byBurst := map[string][]int{}
	for i, c := range calls {
		byBurst[c.Burst] = append(byBurst[c.Burst], i)
	}
	merged := mergeLines(items, rest)
	for _, l := range lines {
		if burst, ok := held[l.ID]; ok {
			at, call := laterPlace(merged, l, burst, calls, byBurst)
			if call >= 0 {
				after[call] = append(after[call], l)
			} else {
				merged = slices.Insert(slices.Clone(merged), at, l)
			}
		}
	}
	if len(ahead) > 0 {
		merged = append(ahead, merged...)
	}
	if len(after) == 0 {
		return merged
	}

	out := make([]pagedata.Item, 0, len(merged)+2*len(after))
	for _, it := range merged {
		counted := byBurst[it.ID]
		if it.Kind != pagedata.KindBurst || len(counted) == 0 {
			out = append(out, it)
			continue
		}
		part := pagedata.Item{ID: it.ID, Kind: it.Kind, Offset: it.Offset}
		var own []transcript.Call // the part's
		for _, i := range counted {
			if part.ID == "" {
				part.ID, part.Offset = calls[i].ID, calls[i].Offset
			}
			part.Calls++
			own = append(own, calls[i])
			if !slices.Contains(part.Tools, calls[i].Tool) {
				part.Tools = append(part.Tools, calls[i].Tool)
			}
			if ls, ok := after[i]; ok {
				part.List, part.More = transcript.Facts(own)
				own = nil
				out = append(append(out, part), ls...)
				part = pagedata.Item{Kind: it.Kind}
			}
		}
		if part.Calls > 0 {
			part.List, part.More = transcript.Facts(own)
			out = append(out, part)
		}
	}
	return out
}

// laterPlace finds where line l goes by its time, from the burst item with the
// id burst on: before the first call or item with a later time, and otherwise
// before the turn's no_closing item, or at the end. mergeLines can't tell this:
// it knows no call's time, so it would put l under a call made after l's
// request ended, and it stops at the no_closing item of an earlier turn. The
// place is the one in items to put l at, with a call of -1, or, inside a burst,
// the call in calls to put l right after. byBurst has the places in calls of
// each burst's calls.
func laterPlace(items []pagedata.Item, l pagedata.Item, burst string, calls []transcript.Call, byBurst map[string][]int) (at, call int) {
	end, _ := itemTime(l)
	from := slices.IndexFunc(items, func(it pagedata.Item) bool { return it.ID == burst })
	// The burst of a claimed call is always among items. omittedInTurn holds a
	// line back when it isn't, and the line then goes by its time from the start.
	for i := max(from, 0); i < len(items); i++ {
		it := items[i]
		if t, ok := itemTime(it); ok && t.After(end) || it.Kind == pagedata.KindNoClosing {
			return i, -1
		}
		if it.Kind != pagedata.KindBurst {
			continue
		}
		for n, c := range byBurst[it.ID] {
			if !calls[c].At.After(end) {
				continue
			}
			if n == 0 {
				return i, -1
			}
			return 0, byBurst[it.ID][n-1]
		}
	}
	return len(items), -1
}

// raisedBefore reports whether a request was raised before the first of items,
// so its call was made before them too. Its line can still be among theirs: a
// line has the time its request ended, and bunki notices one answered in the
// session only a while after, when the call can have its result and no longer
// be among the calls that waited where the items start. A window that starts
// past the record's start starts at an item with a time.
func raisedBefore(items []pagedata.Item, asked permreq.Asked) bool {
	if len(items) == 0 || asked.At.IsZero() {
		return false
	}
	start, ok := itemTime(items[0])
	return ok && asked.At.Truncate(time.Millisecond).Before(start)
}

// callFor finds the call line l's request was for: the one call of its tool,
// with the same input, that had been made and had no result yet when the
// request was raised. It gives that call's place in calls, or -1 when none or
// several fit, or when one that was open then can't be compared: a line after
// its burst is better than one beside the wrong call. An asked with no Input
// can't be compared either, so every open call of the tool fits it. outside
// says that a call from before the window, or from after an earlier one, fits
// or can't be ruled out, alone or with others, so the line is or could be that
// call's; the place is then -1. It can't tell a request whose own call isn't
// among calls, a subagent's or one not recorded yet, from an equal call open
// then.
func callFor(l pagedata.Item, calls []transcript.Call, asked permreq.Asked) (place int, outside bool) {
	// The record's times are cut to milliseconds, so this one is too.
	at := asked.At.Truncate(time.Millisecond)
	place = -1
	unsure := asked.Input == ""
	fits := 0
	for i, c := range calls {
		// A call with no tool stands for ones that weren't read.
		if (c.Tool != "" && c.Tool != l.Tool) || c.At.After(at) || (!c.Done.IsZero() && c.Done.Before(at)) {
			continue
		}
		if !c.Unsure && asked.Input != "" && c.Input != asked.Input {
			continue
		}
		// Only a call from before the window, or from after an earlier
		// one, is in no burst.
		if c.Burst == "" {
			return -1, true
		}
		unsure = unsure || c.Unsure
		place = i
		fits++
	}
	if unsure || fits != 1 {
		return -1, false
	}
	return place, false
}

// mergeLines puts each permission line among items after the item it
// follows: before the first item with a later time, and otherwise before a
// closing "no closing message yet" item, or at the end. An earlier turn that
// ended with no closing message has that item too, and a line that reaches it
// goes there, though it can be a later turn's. laterPlace doesn't do that for
// the lines layOut holds back.
func mergeLines(items, lines []pagedata.Item) []pagedata.Item {
	if len(lines) == 0 {
		return items
	}
	out := make([]pagedata.Item, 0, len(items)+len(lines))
	li := 0
	for _, it := range items {
		if at, ok := itemTime(it); ok {
			for li < len(lines) {
				lt, _ := itemTime(lines[li])
				if !lt.Before(at) {
					break
				}
				out = append(out, lines[li])
				li++
			}
		}
		if it.Kind == pagedata.KindNoClosing {
			out = append(out, lines[li:]...)
			li = len(lines)
		}
		out = append(out, it)
	}
	return append(out, lines[li:]...)
}

// linesWithin keeps the permission lines inside a conversation window's
// time range: from start, when it's set, to before end, when it's set. A
// line with no time that parses goes with the latest window, whose range
// has no end. Each line so shows in exactly one window's items; an earlier
// window's items_with_lines can show it too (placeLater).
func linesWithin(lines []pagedata.Item, start, end string) []pagedata.Item {
	if start == "" && end == "" {
		return lines
	}
	from, hasFrom := itemTime(pagedata.Item{Time: start})
	to, hasTo := itemTime(pagedata.Item{Time: end})
	var out []pagedata.Item
	for _, l := range lines {
		at, ok := itemTime(l)
		switch {
		case !ok:
			if hasTo {
				continue
			}
		case hasFrom && at.Before(from), hasTo && !at.Before(to):
			continue
		}
		out = append(out, l)
	}
	return out
}

// itemTime is an item's time, when it has one that parses.
func itemTime(it pagedata.Item) (time.Time, bool) {
	if it.Time == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, it.Time)
	return t, err == nil
}
