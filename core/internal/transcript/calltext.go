package transcript

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

const (
	// halfText is how many bytes of a text too long to give whole are given of its
	// start, and as many of its end. What fits in both is given whole.
	halfText = 128 << 10

	// maxParts is how many parts an input may be given in. One with more, which no
	// tool of the harness takes, is given as the JSON it is: the names beside many tiny
	// texts would make an answer of many megabytes.
	maxParts = 2000

	// maxLabel is how many characters a part's label may have.
	maxLabel = 100

	// keptResults is the folder in a session's own folder where the harness keeps
	// results too long for the record.
	keptResults = "tool-results"

	// keptMark starts what the record has of a result that's in such a file.
	keptMark = "<persisted-output>"
)

// textCaps bound one read for a call's text.
var textCaps = fsread.RecordCaps

// CallPlace is where the record had a call of a conversation when it was read. It
// holds nothing of what the call was given or answered.
type CallPlace struct {
	// ID is the id the page has for the call.
	ID string

	// use is the harness's id for it, empty when it gave none. call is where the
	// call's line starts and result where its result's does, 0 while none was read.
	use          string
	call, result int64
}

// Places says where the calls of a conversation's window are, those of its bursts.
func Places(calls []Call) []CallPlace {
	var out []CallPlace
	for _, c := range calls {
		if c.Burst != "" {
			out = append(out, CallPlace{ID: c.facts.id, use: c.use, call: c.Offset, result: c.resultAt})
		}
	}
	return out
}

// CallText reads what the call at p, in the conversation of the session t points at,
// was given and answered. A p with no ID is a call that isn't known of: the record is
// then only looked for. It never fails: what went wrong is the document's status, and
// no words of an error leave it, since a decoder's can quote what it read. The place
// returned is p with the lines where they are now.
//
// A place says nothing of what's there by now, so the line has to hold the harness's
// id for the call. When it doesn't, the record is searched once from its start. The
// read stops at the next line once ctx ends.
func (s Source) CallText(ctx context.Context, t tasks.Task, p CallPlace) (pagedata.CallText, CallPlace) {
	doc := newCallText(t, "", p)
	if t.Session.Agent != "" && t.Session.Agent != claudeAgent {
		doc.Status = pagedata.CallTextNotInRecord
		return doc, p
	}
	if s.HomeErr != nil {
		return doc, p
	}
	path, status, _ := s.locate(t)
	switch {
	case status == pagedata.StatusNothingRecorded:
		doc.Status = pagedata.CallTextRecordGone
		return doc, p
	case status != pagedata.StatusOK || s.linked(t, path):
		return doc, p
	}
	own, _ := strings.CutSuffix(path, ".jsonl")
	return readCallText(ctx, doc, path, own, whose{session: t.Session.SessionID}, p)
}

// linked says whether a link below the folder of all records, projects in the
// harness's home, led to path, where locate found the record of the session t points
// at. That folder can be a link itself, and so can the home and what's above it: where
// they are is the user's own choice, and locate follows them there. Below it no link
// is accepted: not at the folder of a workspace, and not at the record. The session's
// own folder and what's in it are checked apart, by recordOf for an agent and by readKept for a result.
func (s Source) linked(t tasks.Task, path string) bool {
	projects, err := fsread.Resolve(filepath.Join(s.Home, "projects"))
	return err != nil || path != recordIn(projects, t.Session.InstancePath, t.Session.SessionID)
}

// CallText is Source.CallText for a call of agent id of the session t points at. It's
// false when that session has no such agent, which a record that's gone looks like
// too: with a p that was read there, the answer is that.
func (a *Agents) CallText(ctx context.Context, t tasks.Task, id string, p CallPlace) (pagedata.CallText, CallPlace, bool) {
	doc := newCallText(t, id, p)
	path, who, err := a.recordOf(t, id)
	switch {
	case errors.Is(err, errNoAgent):
		doc.Status = pagedata.CallTextRecordGone
		return doc, p, p.ID != ""
	case err != nil:
		return doc, p, true
	}
	// The agents' folder is in the session's own, where the harness keeps the long
	// results of its agents too.
	own := filepath.Dir(filepath.Dir(path))
	if a.src.linked(t, own+".jsonl") {
		return doc, p, true
	}
	doc, p = readCallText(ctx, doc, path, own, who, p)
	return doc, p, true
}

func newCallText(t tasks.Task, agent string, p CallPlace) pagedata.CallText {
	return pagedata.CallText{Schema: pagedata.CallTextSchema, Session: t.Entry.ID, Agent: agent, Call: p.ID, Status: pagedata.CallTextUnreadable}
}

// readCallText completes doc with the call at p in the record at path, whose lines
// are who's. own is the session's own folder.
func readCallText(ctx context.Context, doc pagedata.CallText, path, own string, who whose, p CallPlace) (pagedata.CallText, CallPlace) {
	if p.ID == "" {
		doc.Status = pagedata.CallTextNotInRecord
		return doc, p
	}
	f := finding{who: who, place: p}
	err := f.find(ctx, path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		doc.Status = pagedata.CallTextRecordGone
		return doc, p
	case err != nil:
		return doc, p
	case f.input == nil && f.short:
		return doc, p
	case f.input == nil:
		doc.Status = pagedata.CallTextNotInRecord
		return doc, p
	}
	doc.Input = &pagedata.CallInput{Parts: cutParts(partsOf(f.tool, f.input))}
	switch {
	case f.result != nil:
		doc.Status = pagedata.CallTextOK
		doc.Result = f.result.text(own, f.beside)
	case !f.short && !f.lost:
		doc.Status = pagedata.CallTextNoResult
	}
	return doc, f.place
}

// finding is one search for a call and its result.
type finding struct {
	who   whose
	place CallPlace

	// tool and input are the call's, input nil until it's found. result is its
	// result, nil until then, and beside what the harness set beside it, when it's
	// the line's only one: with more, nothing says which of them it's about.
	tool   string
	input  json.RawMessage
	result *resultBlock
	beside json.RawMessage

	// short is set when the search couldn't tell: it ended at the limit of one read, or
	// the call's line no longer starts where it did. lost is set when a
	// line after the call that could hold its result couldn't be read.
	short, lost bool
}

// done says whether there's nothing left to find: no result names a call without an id.
func (f *finding) done() bool {
	return f.result != nil || f.input != nil && f.place.use == ""
}

// find looks for the call and its result at their places in the record at path, and
// searches for what isn't there: for a result from its call's line on, since it
// can't come before, and for a call from the record's start.
func (f *finding) find(ctx context.Context, path string) error {
	at := func(place int64) error {
		_, err := fsread.LinesFrom(path, textCaps, place, func(raw []byte, at int64) bool {
			f.take(raw, at)
			return false
		}, func(int64) bool { return false })
		if errors.Is(err, fsread.ErrNotLineStart) {
			err = nil // The record is another by now, or shorter.
		}
		return errors.Join(err, ctx.Err())
	}
	start := f.place.call
	if err := at(start); err != nil {
		return err
	}
	if f.done() {
		return nil
	}
	if f.input == nil {
		start = 0
	} else if f.place.result > 0 {
		if err := at(f.place.result); err != nil || f.result != nil {
			return err
		}
	}
	return f.search(ctx, path, start)
}

// search reads the record at path from the line at start on until it has the call
// and its result.
func (f *finding) search(ctx context.Context, path string, start int64) error {
	// Nearly every line is another call's. One without the id anywhere in it is
	// left at that, which decoding it would take many times as long to say. An id
	// with a character that JSON may write another way can't be looked for like
	// that. It leaves id nil, which every line contains, so each is decoded.
	var id []byte
	if f.place.use != "" && !strings.ContainsFunc(f.place.use, func(r rune) bool { return r <= ' ' || r > '~' || strings.ContainsRune(`"\/<>&`, r) }) {
		id = []byte(f.place.use)
	}
	_, err := fsread.LinesFrom(path, textCaps, start, func(raw []byte, at int64) bool {
		if ctx.Err() != nil {
			return false
		}
		if bytes.Contains(raw, id) {
			f.take(raw, at)
		}
		return !f.done()
	}, func(int64) bool {
		f.lost = f.lost || f.input != nil
		return ctx.Err() == nil
	})
	switch {
	case errors.Is(err, fsread.ErrNotLineStart):
		// It was a line's start a moment ago: the record is being changed.
		f.short = true
		return nil
	case err != nil || ctx.Err() != nil:
		return errors.Join(err, ctx.Err())
	case f.done():
		return nil
	}
	// After the read, so that a record that grew past the limit during it counts.
	info, err := fsread.Lstat(path)
	if err != nil {
		return err
	}
	f.short = info.Size()-start > textCaps.MaxBytes
	return nil
}

// take takes the call, or once that's found its result, from line raw, which starts
// at offset at, when it holds it.
func (f *finding) take(raw []byte, at int64) {
	l, ok := f.who.classify(raw)
	switch {
	case !ok:
		f.lost = f.lost || f.input != nil && unread(raw, l)
	case l.IsSidechain || l.IsMeta || l.IsCompactSummary:
	case f.input == nil:
		if l.Type != "assistant" {
			return
		}
		id := lineID(l, at)
		for i, b := range assistantBlocks(l.Message.Content) {
			if b.ID == "" && l.UUID == "" {
				// Only its place would tell it from another call.
				continue
			}
			if b.Type == "tool_use" && b.ID == f.place.use && callID(b.ID, blockID(id, i)) == f.place.ID {
				f.tool, f.input, f.place.call = b.Name, b.Input, at
				if f.input == nil {
					f.input = json.RawMessage("null")
				}
				return
			}
		}
	case f.place.use != "":
		results, _ := resultsOf(l)
		for _, b := range results {
			if b.Use != f.place.use {
				continue
			}
			f.result, f.place.result = &b, at
			if len(results) == 1 {
				f.beside = l.ToolUseResult
			}
			return
		}
	}
}

// text is what result b answered, of the session whose own folder is own. beside is
// what the harness set beside it.
func (b resultBlock) text(own string, beside json.RawMessage) *pagedata.CallResult {
	out := &pagedata.CallResult{}
	var text strings.Builder
	for i, c := range assistantBlocks(b.Content) {
		switch c.Type {
		case "text":
			if i > 0 && text.Len() > 0 && !strings.HasSuffix(text.String(), "\n") {
				text.WriteByte('\n')
			}
			text.WriteString(c.Text)
		case "image":
			out.Images++
		default:
			out.Others++
		}
	}
	size := int64(text.Len())
	if text.Len() <= 2*halfText {
		out.Head = text.String()
	} else {
		s := text.String()
		out.Head, out.Tail = wholeEnd(s[:halfText]), wholeStart(s[len(s)-halfText:])
	}
	name, kept, ok := keptFile(beside)
	if !ok && strings.HasPrefix(out.Head, keptMark) {
		// The harness kept it and set nothing beside it to say where, or the line has
		// several results, so take left out what's beside them. It names such a file
		// after the call. A command can print the mark too, which leads to its own
		// call's file alone, and to none when there isn't one.
		name, kept, ok = keptOf(b.Use), anySize, true
	}
	if ok {
		if head, tail, held, err := readKept(own, name, kept); err != nil {
			out.RestGone = true
		} else {
			out.Head, out.Tail, size = string(head), string(tail), held
			if len(tail) > 0 {
				out.Head, out.Tail = wholeEnd(out.Head), wholeStart(out.Tail)
			}
		}
	}
	out.LeftOut = size - int64(len(out.Head)) - int64(len(out.Tail))
	return out
}

// keptFile reads the fields the harness sets beside a result it kept in a file of its
// own: the last part of the file's path, and its size. Nothing else of the path is
// used, and nothing is taken from the result's text, which can name any file.
func keptFile(beside json.RawMessage) (name string, size int64, ok bool) {
	if firstByte(beside) != '{' || !bytes.Contains(beside, []byte("persistedOutput")) {
		return "", 0, false
	}
	var fields struct {
		Path string `json:"persistedOutputPath"`
		Size int64  `json:"persistedOutputSize"`
	}
	_ = json.Unmarshal(beside, &fields)
	// No file has a size under 0, and anySize is one: it can't come from a record.
	fields.Size = max(fields.Size, 0)
	return fields.Path[strings.LastIndexByte(fields.Path, '/')+1:], fields.Size, fields.Path != "" || fields.Size > 0
}

// anySize is the size of a kept file whose size the record doesn't say.
const anySize = -1

// keptOf is the name of the file of the call with the harness's id use when nothing
// else says it. It's empty for an id that can't be part of a file's name alone: one
// that isn't plain, as an agent's id is, but for its underscores.
func keptOf(use string) string {
	if len(use) > 128 || !plainID(strings.ReplaceAll(use, "_", "")) {
		return ""
	}
	return use + ".txt"
}

var errNotKept = errors.New("not a file the harness kept for this session")

// readKept reads both ends of the file name of size bytes, or of anySize, in the
// folder where the harness keeps results of the session whose own folder is own, a path
// with no link up to its last part. The folder may have none either: resolved, it has to
// be the same. held is the size.
func readKept(own, name string, size int64) (head, tail []byte, held int64, err error) {
	if name == "" || name == "." || name == ".." {
		return nil, nil, 0, errNotKept
	}
	dir := filepath.Join(own, keptResults)
	real, err := fsread.Resolve(dir)
	if err != nil {
		return nil, nil, 0, err
	}
	if real != dir {
		return nil, nil, 0, errNotKept
	}
	path := filepath.Join(dir, name)
	if size == anySize {
		info, err := fsread.Lstat(path)
		if err != nil {
			return nil, nil, 0, err
		}
		size = info.Size()
	}
	head, tail, err = fsread.Ends(path, size, halfText)
	return head, tail, size, err
}

// partsOf is a call's input with all its text: a part for each field, in the order
// they were given, but the text an edit removed before the one it added. So two that
// follow each other are of one edit. With more than maxParts it's one part, the input as it is.
func partsOf(tool string, input json.RawMessage) []pagedata.CallPart {
	var parts []pagedata.CallPart
	add := func(label string, value json.RawMessage) {
		text := string(value)
		if firstByte(value) == '"' {
			text = stringOf(value)
		}
		parts = append(parts, pagedata.CallPart{Label: shorten(label, maxLabel), Text: text})
	}
	change := kindOf(tool) == pagedata.CallChange
	names := map[string]string{}
	if change || kindOf(tool) == pagedata.CallRead {
		names["file_path"], names["notebook_path"] = "file", "file"
	}
	if change {
		names["old_string"], names["new_string"] = "removed", "added"
		names["content"], names["new_source"] = "added", "added"
	}
	var fields func(object json.RawMessage, top bool) bool
	fields = func(object json.RawMessage, top bool) bool {
		removed, added := -1, -1
		whole := eachField(object, func(name string, value json.RawMessage) bool {
			// Only the call's own list of edits is one. A list in an edit is given as
			// it is: each level more would have all the text below it read again.
			if top && change && name == "edits" && firstByte(value) == '[' {
				d := json.NewDecoder(bytes.NewReader(value))
				_, _ = d.Token()
				for d.More() && len(parts) <= maxParts {
					var edit json.RawMessage
					if d.Decode(&edit) != nil {
						break
					}
					if !fields(edit, false) {
						add(name, edit)
					}
				}
				return len(parts) <= maxParts
			}
			switch name {
			case "old_string":
				removed = len(parts)
			case "new_string":
				added = len(parts)
			}
			if label, ok := names[name]; ok {
				name = label
			}
			add(name, value)
			return len(parts) <= maxParts
		})
		if change && added >= 0 && added < removed {
			parts[added], parts[removed] = parts[removed], parts[added]
		}
		return whole
	}
	if !fields(input, true) || len(parts) > maxParts {
		parts = nil
		add("input", input)
	}
	return parts
}

// eachField calls fn with each field of the JSON object raw, in their order, until
// it returns false. eachField returns false itself, having called nothing, when raw isn't one.
func eachField(raw json.RawMessage, fn func(name string, value json.RawMessage) bool) bool {
	if firstByte(raw) != '{' || !json.Valid(raw) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	_, _ = d.Token()
	for d.More() {
		name, _ := d.Token()
		var value json.RawMessage
		if d.Decode(&value) != nil {
			break
		}
		label, _ := name.(string)
		if !fn(label, value) {
			break
		}
	}
	return true
}

// cutParts is parts with no more than the first and the last halfText bytes of all
// their text. What's left out is counted on the part before it.
func cutParts(parts []pagedata.CallPart) []pagedata.CallPart {
	total := 0
	for _, p := range parts {
		total += len(p.Text)
	}
	out := []pagedata.CallPart{}
	at := 0
	for _, p := range parts {
		n := len(p.Text)
		// How much of the part lies in the first bytes given, and in the last.
		first, last := min(max(halfText-at, 0), n), min(max(at+n-(total-halfText), 0), n)
		at += n
		switch {
		case total > 2*halfText && first+last == 0 && n > 0:
			// The first part is never one of these.
			out[len(out)-1].LeftOut += int64(n)
			continue
		case total > 2*halfText && first < n && last < n:
			text := p.Text
			p.Text, p.Tail = wholeEnd(text[:first]), wholeStart(text[n-last:])
			p.LeftOut = int64(n - len(p.Text) - len(p.Tail))
		}
		out = append(out, p)
	}
	return out
}

// wholeEnd is s without a character its end cuts in two.
func wholeEnd(s string) string {
	for i := len(s) - 1; i >= 0 && i >= len(s)-utf8.UTFMax; i-- {
		if utf8.RuneStart(s[i]) {
			if !utf8.FullRuneInString(s[i:]) {
				return s[:i]
			}
			break
		}
	}
	return s
}

// wholeStart is s without the rest of a character its start cuts in two.
func wholeStart(s string) string {
	for i := 0; i < len(s) && i < utf8.UTFMax; i++ {
		if utf8.RuneStart(s[i]) {
			return s[i:]
		}
	}
	return s
}
