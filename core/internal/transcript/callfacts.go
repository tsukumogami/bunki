package transcript

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

const (
	// maxAbout is how many characters a call's words may have.
	maxAbout = 200

	// maxFile is how many characters a file's name may have, with its folder.
	maxFile = 1024

	// maxFacts is how many calls of a burst are listed.
	maxFacts = 200

	// maxCWD is how many bytes the folder a file is joined to may take in the
	// record. No folder a session works in comes near it, and reading and joining
	// one costs its length for every call of the line.
	maxCWD = 4096
)

// facts is what's kept of a call for the page: nothing of its input or result
// but what's here. None of it is used to place a permission line, which goes by
// the Call's own fields: Done is also set when a turn ends with no result, so it
// doesn't say how a call ended.
type facts struct {
	id, kind, about string
	at              string

	// file is the path of the file a read or a change names, and files what's
	// told of it once nameFile knows the session's folder.
	file  string
	files []string

	// mark is the state the call's result or a notice gave it, empty while
	// neither has come. ended is when that was, and size the result's, both
	// zero when the mark doesn't say that the call is over.
	mark, ended string
	size        int64

	// over is set once a later turn began with no result, and lost once a part
	// of the record that could hold the result couldn't be read.
	over, lost bool
}

// state is what the record says became of the call. A result or a notice wins
// over a later turn and over a part that couldn't be read, whenever it came.
func (f facts) state() string {
	switch {
	case f.mark != "":
		return f.mark
	case f.over || f.lost:
		return pagedata.CallUnknown
	}
	return pagedata.CallRunning
}

// Facts is what the page is told of calls, those of one burst or of a part of
// one: the latest maxFacts of them, in order, and how many came before those. A
// call that names a file has no words and no files unless tellCalls named them,
// as it has for every call ConversationWithCalls gives.
func Facts(calls []Call) (list []pagedata.CallFact, more int) {
	if more = len(calls) - maxFacts; more < 0 {
		more = 0
	}
	for _, c := range calls[more:] {
		f := c.facts
		list = append(list, pagedata.CallFact{
			ID: f.id, Kind: f.kind, About: f.about, Files: f.files, FileCount: len(f.files),
			State: f.state(), At: f.at, EndedAt: f.ended, Size: f.size,
		})
	}
	return list, more
}

// callID is the id the page has for a call the harness gave the id use: the same
// wherever the call's line stands. One with no id of its own goes by its line's.
func callID(use, line string) string {
	if use == "" {
		use = line
	}
	sum := sha256.Sum256([]byte(use))
	return hex.EncodeToString(sum[:])[:callIDLen]
}

const callIDLen = 16

// IsCallID says whether id has the shape callID gives.
func IsCallID(id string) bool {
	return len(id) == callIDLen && strings.Trim(id, "0123456789abcdef") == ""
}

// newFacts is what's kept of the call block b makes on line l, whose burst part
// would have the id id. A call that names a file has no words before nameFile.
func newFacts(b block, l line, id string) facts {
	f := facts{id: callID(b.ID, id), kind: kindOf(b.Name), at: timestamp(l.Timestamp)}
	var in struct {
		Description  string `json:"description"`
		Command      string `json:"command"`
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
	}
	// A field of another type stays empty, and the others are still read.
	_ = json.Unmarshal(b.Input, &in)
	if f.kind == pagedata.CallRead || f.kind == pagedata.CallChange {
		if f.file = in.FilePath; f.file == "" {
			f.file = in.NotebookPath
		}
		// A path can stand with space around it, which is no part of it. One that
		// isn't absolute starts where the session was at the call, when it's
		// clear that it does and the folder's path isn't too long.
		f.file = strings.TrimSpace(f.file)
		if startsHere(f.file) && len(l.CWD) <= maxCWD {
			if cwd := stringOf(l.CWD); path.IsAbs(cwd) {
				f.file = path.Join(cwd, f.file)
			}
		}
	}
	if f.file == "" {
		f.about = about(f.kind, b.Name, in.Description, in.Command)
	}
	return f
}

// nameFile gives a call that names a file its words and the file's name, as a
// session in folder has it. It works on one read's own copy of the call: the one
// a reader keeps between polls never gets them.
func (f *facts) nameFile(folder string) {
	if f.file == "" {
		return
	}
	name := fileWithin(f.file, folder)
	f.files = []string{shorten(name, maxFile)}
	verb := "Read "
	if f.kind == pagedata.CallChange {
		verb = "Changed "
	}
	f.about = shorten(verb+name, maxAbout)
}

func kindOf(tool string) string {
	switch tool {
	case "Bash":
		return pagedata.CallCommand
	case "Read":
		return pagedata.CallRead
	case "Edit", "MultiEdit", "Write", "NotebookEdit":
		return pagedata.CallChange
	case "Agent":
		return pagedata.CallAgent
	}
	return pagedata.CallOther
}

// about is a row's words, for a call that names no file. Only a command and the
// start of an agent are given in their own description, exactly as written:
// another tool's field of that name can be the content it sends. Nothing else of a
// command shows but its program's name.
func about(kind, tool, description, command string) string {
	words := "Used " + tool
	switch {
	case (kind == pagedata.CallCommand || kind == pagedata.CallAgent) && strings.TrimSpace(description) != "":
		words = description
	case kind == pagedata.CallCommand:
		words = "Ran a command"
		if program := programOf(command); program != "" {
			words = "Ran " + program
		}
	}
	return shorten(words, maxAbout)
}

// shorten cuts words to most characters, the last an ellipsis.
func shorten(words string, most int) string {
	if utf8.RuneCountInString(words) > most {
		words = string([]rune(words)[:most-1]) + "…"
	}
	return words
}

// programOf is the last part of a command's first word, or "" when that word
// has a character a plain program name or path doesn't, such as the "=" of a
// variable set for the command.
func programOf(command string) string {
	words := strings.Fields(command)
	if len(words) == 0 {
		return ""
	}
	plain := func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
	}
	if strings.ContainsFunc(words[0], func(r rune) bool { return !plain(r) && !strings.ContainsRune("._-+/", r) }) {
		return ""
	}
	name := words[0][strings.LastIndexByte(words[0], '/')+1:]
	if !strings.ContainsFunc(name, plain) {
		return ""
	}
	return name
}

// startsHere reports whether file is clearly a path from where the session was.
// "~/a", "$HOME/a" and "C:/a" aren't absolute paths either, and each can mean a
// file anywhere, so what begins in an unusual way or has a colon isn't taken for
// one.
func startsHere(file string) bool {
	first, _ := utf8.DecodeRuneInString(file)
	return (unicode.IsLetter(first) || unicode.IsDigit(first) || strings.ContainsRune("._-", first)) &&
		!strings.Contains(file, ":")
}

// fileWithin is file as its row names it: its path in folder, or its name alone
// when it's anywhere else or that isn't clear, since the folder it's in is then
// nobody's business. The paths are compared as text and nothing is looked at. A
// backslash can part folders too, so a path with one is never taken to be in
// folder, and its name begins after the last.
func fileWithin(file, folder string) string {
	file = path.Clean(file)
	if strings.Contains(file, `\`) {
		file = path.Clean(strings.ReplaceAll(file, `\`, "/"))
	} else if path.IsAbs(folder) {
		if in, ok := strings.CutPrefix(file, strings.TrimSuffix(path.Clean(folder), "/")+"/"); ok && in != "" {
			return in
		}
	}
	return path.Base(file)
}

// ending is what a line of the record says became of one call.
type ending struct {
	use  string
	mark string
	at   string
	size int64
}

// give notes on the latest of calls with the ending's id what became of it. What
// comes later replaces what's there, a result as well as a notice. Only the word
// that a call was sent to the background doesn't: its end can stand ahead of it.
func (e ending) give(calls []Call) {
	for i := len(calls) - 1; i >= 0; i-- {
		if calls[i].use != e.use {
			continue
		}
		f := &calls[i].facts
		if e.mark == pagedata.CallBackground && f.mark != "" {
			return // its notice came first
		}
		f.mark, f.ended, f.size = e.mark, e.at, e.size
		return
	}
}

// resultBlock is the part of a tool result the reader looks at.
type resultBlock struct {
	Type    string          `json:"type"`
	Use     string          `json:"tool_use_id"`
	IsError json.RawMessage `json:"is_error"`
	Content json.RawMessage `json:"content"`
}

// ending is what result b, on line l, says of its call, which used tool. alone
// says that it's the line's only result: the harness's marks stand beside the
// message and don't say which result they're for. Nothing is taken from the
// result's text, which can say anything.
func (b resultBlock) ending(l line, tool string, alone bool) ending {
	e := ending{use: b.Use, mark: pagedata.CallDone, at: timestamp(l.Timestamp)}
	failed := isTrue(b.IsError)
	if failed {
		e.mark = pagedata.CallFailed
	}
	var kept int64
	if alone {
		denial, how := stringOf(l.DenialKind), stringOf(l.CallEnded)
		switch {
		case how == "end_unknown":
			return ending{use: b.Use, mark: pagedata.CallUnknown}
		case failed && (denial == "interrupted" || denial == "cancelled" || how == "stopped_during_run" || isTrue(l.BySendNow) || isTrue(l.ByShutdown)):
			// A call that was stopped can carry a refusal's mark as well.
			e.mark = pagedata.CallStopped
		case failed && denial != "":
			e.mark = pagedata.CallDenied
		case !failed:
			var background bool
			if background, kept = besideResult(l.ToolUseResult, tool); background {
				return ending{use: b.Use, mark: pagedata.CallBackground}
			}
		}
	}
	e.size = max(kept, textSize(b.Content))
	return e
}

// besideResult reads the fields the harness sets beside a call's result: whether
// the call was only sent to the background, and the size of an output it kept in
// a file of its own, of which the result holds the start.
func besideResult(raw json.RawMessage, tool string) (background bool, kept int64) {
	// Most of these objects are the output over again, so they're decoded only
	// when one of the names is in them. A name read below has to be in this list
	// too, or it's never seen.
	if firstByte(raw) != '{' || !slices.ContainsFunc([]string{"backgroundTaskId", "isAsync", "taskId", "persistedOutputSize"},
		func(name string) bool { return bytes.Contains(raw, []byte(name)) }) {
		return false, 0
	}
	var fields struct {
		Command string `json:"backgroundTaskId"`
		Agent   bool   `json:"isAsync"`
		Task    string `json:"taskId"`
		Kept    int64  `json:"persistedOutputSize"`
	}
	_ = json.Unmarshal(raw, &fields)
	// The tools that keep a list of tasks have a taskId too.
	started := fields.Task != "" && (tool == "Monitor" || tool == "Workflow")
	return fields.Command != "" || fields.Agent || started, fields.Kept
}

// textSize is the size in bytes of the text in a result's content.
func textSize(content json.RawMessage) int64 {
	var size int64
	for _, b := range assistantBlocks(content) {
		if b.Type == "text" {
			size += int64(len(b.Text))
		}
	}
	return size
}

// noticeOf reads the harness's notice that a call it had sent to the background
// ended. It comes as a line that says so, or as an attachment when the agent was
// at work. The call's id and the status are the harness's own; what follows them
// can be the agent's text, so nothing is read from the summary on.
func noticeOf(l line) (ending, bool) {
	var text string
	switch {
	case l.IsSidechain:
	case l.Type == "attachment" && bytes.Contains(l.Attachment, []byte("task-notification")):
		var a struct {
			Mode   json.RawMessage `json:"commandMode"`
			Prompt json.RawMessage `json:"prompt"`
		}
		if json.Unmarshal(l.Attachment, &a) == nil && stringOf(a.Mode) == "task-notification" {
			text = stringOf(a.Prompt)
		}
	// Older records have no origin on a line, so there its start alone tells.
	case l.Type == "user" && (l.Origin == nil || l.Origin.Kind == "task-notification"):
		text = stringOf(l.Message.Content)
	}
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "<task-notification") {
		return ending{}, false
	}
	text, _, _ = strings.Cut(text, "<summary>")
	e := ending{use: element(text, "tool-use-id"), at: timestamp(l.Timestamp)}
	switch element(text, "status") {
	case "completed":
		e.mark = pagedata.CallDone
	case "failed":
		e.mark = pagedata.CallFailed
	case "stopped", "killed":
		e.mark = pagedata.CallStopped
	default:
		return ending{}, false
	}
	return e, e.use != ""
}

// element is what stands in text between the first <name> and </name>.
func element(text, name string) string {
	_, rest, _ := strings.Cut(text, "<"+name+">")
	value, _, ok := strings.Cut(rest, "</"+name+">")
	if !ok {
		return ""
	}
	return strings.TrimSpace(value)
}

// loseOpen notes that a part of the record after calls couldn't be read.
func loseOpen(calls []Call) {
	for i := range calls {
		calls[i].facts.lost = calls[i].facts.lost || calls[i].facts.mark == ""
	}
}

// overOpen notes that a turn began after calls.
func overOpen(calls []Call) {
	for i := range calls {
		calls[i].facts.over = calls[i].facts.over || calls[i].facts.mark == ""
	}
}

// giveResults gives each call among calls what its result on line l, which starts
// at offset at, says.
func giveResults(calls []Call, results []resultBlock, l line, at int64) {
	for _, b := range results {
		for i := len(calls) - 1; i >= 0; i-- {
			if b.Use != "" && calls[i].use == b.Use {
				calls[i].resultAt = at
				b.ending(l, calls[i].Tool, len(results) == 1).give(calls)
				break
			}
		}
	}
}

// unread reports whether raw, a line classify left out as l, is one that can't
// be read, which may then have held a result. A user line whose fields have other
// types than expected is one: its Type is still set, since json.Unmarshal goes on
// after such a field.
func unread(raw []byte, l line) bool {
	return l.Type == "user" || l.Type == "" && len(bytes.TrimSpace(raw)) > 0 && !json.Valid(raw)
}

// tellCalls puts what's known of each call on the items of win, a window of the
// record at path, for a session in folder. A window that ends before another
// reads on for what became of its calls there. The other kind runs to the
// record's end, unless that's past what one read may take: a call with no
// result by then can have one that wasn't read.
func (win *window) tellCalls(path string, who whose, folder string) {
	if win.part {
		settle(path, who, win.end, win.calls)
	} else if info, err := fsread.Lstat(path); err != nil || info.Size()-win.start > fsread.RecordCaps.MaxBytes {
		loseOpen(win.calls)
	}
	byBurst := map[string][]Call{}
	for i := range win.calls {
		c := &win.calls[i]
		c.facts.nameFile(folder)
		if c.Burst != "" {
			byBurst[c.Burst] = append(byBurst[c.Burst], *c)
		}
	}
	for i := range win.items {
		if it := &win.items[i]; it.Kind == pagedata.KindBurst {
			it.List, it.More = Facts(byBurst[it.ID])
		}
	}
}

// settle reads the record at path on from the cut at end, where a window with
// calls ends, for the results of those that had none there. laterCalls reads the
// same stretch for permission lines: it sets Done, and stops at the next prompt or
// once every call has it. settle takes no more than laterCaps let it, and a call
// whose result could lie further on is one whose end isn't known. One at work in
// the background isn't looked for: that it was sent there stays true. Only the
// calls' facts change, so where a permission line goes doesn't.
func settle(path string, who whose, end int64, calls []Call) {
	waits := func(c Call) bool { return c.Burst != "" && c.facts.mark == "" }
	if !slices.ContainsFunc(calls, waits) {
		return
	}
	done := false
	// It isn't told of a skipped line: one that long is past laterCaps' byte
	// cap too, which the size below shows.
	_, err := fsread.LinesFrom(path, laterCaps, end, func(raw []byte, at int64) bool {
		l, ok := who.classify(raw)
		if !ok {
			if unread(raw, l) {
				loseOpen(calls)
			}
		} else if !l.IsSidechain && !l.IsMeta && !l.IsCompactSummary {
			if results, found := resultsOf(l); found {
				giveResults(calls, results, l, at)
			} else if c, _, _ := countLine(l, false); c == promptCut || c == commandCut {
				overOpen(calls)
			}
		}
		done = !slices.ContainsFunc(calls, waits)
		return !done
	}, nil)
	if done {
		return
	}
	// The size is taken after the read: a record that grew past the cap during it
	// would otherwise pass for one read to its end, and leave a call at work whose
	// result may be there.
	info, statErr := fsread.Lstat(path)
	if err != nil || statErr != nil || info.Size()-end > laterCaps.MaxBytes {
		loseOpen(calls)
	}
}

// stringOf is the JSON string raw, or "" for anything else. The fields the
// harness sets beside a message are read with it, so that one of another type
// than before doesn't make the whole line unreadable.
func stringOf(raw json.RawMessage) string {
	var s string
	if firstByte(raw) == '"' {
		_ = json.Unmarshal(raw, &s)
	}
	return s
}

// isTrue reports whether raw is JSON's true.
func isTrue(raw json.RawMessage) bool {
	return string(bytes.TrimSpace(raw)) == "true"
}
