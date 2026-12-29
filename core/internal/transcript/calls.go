package transcript

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path"
	"slices"
	"time"
)

// Call is one tool call of a conversation's window, or one made before it that
// may still have waited where it starts, or one made after it (CallsWithLater),
// with what tells which permission request was for it: the harness gives the
// request's hook the call's tool and input, but not its id.
type Call struct {
	// Burst is the id of the burst item the call is counted in, and ID the
	// id a burst starting at this call has. Both are empty for a call made
	// before the window, or after an earlier one (CallsWithLater).
	Burst, ID string
	// Tool is the call's tool, as the burst names it. It's empty for a call
	// that stands for ones outside the window that weren't read, which could
	// be any tool's.
	Tool string
	// Input is the call's InputDigest.
	Input string
	// At is when the call was made, and Done when its result came or the
	// next prompt or unknown command ended its turn; Done is zero while
	// neither has. A prompt or unknown command right at the window's end
	// counts. What came further on doesn't, but in CallsWithLater.
	At, Done time.Time
	// Unsure is set when the record doesn't say enough to tell the call
	// from another of its tool.
	Unsure bool

	// Offset is where the call's line starts in the record, for one with a
	// Burst.
	Offset int64

	// resultAt is where the line of the call's result starts, for one with a
	// Burst; 0 while none has been read.
	resultAt int64

	// use is the call's own id, which its result names.
	use string

	// facts are what the page is told of the call (Facts).
	facts facts
}

// InputDigest is the SHA-256, in hex, of a tool call's whole input, equal for
// two inputs that differ only in their keys' order and spacing. It's "" for
// an input that isn't a JSON object.
func InputDigest(input json.RawMessage) string {
	digest, _ := digestInput(input)
	return digest
}

// digestInput is InputDigest, and the input's fields.
func digestInput(input json.RawMessage) (string, map[string]any) {
	if firstByte(input) != '{' {
		return "", nil
	}
	var fields map[string]any
	d := json.NewDecoder(bytes.NewReader(input))
	// A number stays as written, so two long ones never round to one.
	d.UseNumber()
	if err := d.Decode(&fields); err != nil {
		return "", nil
	}
	// Marshal writes a map's keys in order.
	same, err := json.Marshal(fields)
	if err != nil {
		return "", nil
	}
	sum := sha256.Sum256(same)
	return hex.EncodeToString(sum[:]), fields
}

// newCall is the call block b makes, counted in burst and made at at.
func newCall(burst, id string, b block, at string) Call {
	digest, fields := digestInput(b.Input)
	c := Call{Burst: burst, ID: id, Tool: b.Name, Input: digest, use: b.ID}
	made, err := time.Parse(time.RFC3339Nano, at)
	c.At = made
	// A hook is given a file's absolute path and the record keeps the path
	// as the agent wrote it, so a relative one can't be compared.
	c.Unsure = err != nil || digest == "" || b.ID == ""
	for _, name := range []string{"file_path", "notebook_path"} {
		if file, ok := fields[name].(string); ok && !path.IsAbs(file) {
			c.Unsure = true
		}
	}
	return c
}

// results gives the calls whose results user line l holds what those say,
// whichever turn made them, and ends those of the open turn: an earlier turn's
// calls ended with it. It reports whether l holds any: such a line is never a
// prompt, so its content, most of a record's bytes, is decoded only here.
func (r *reader) results(l line) bool {
	results, found := resultsOf(l)
	giveResults(r.calls, results, l, r.at)
	for _, b := range results {
		// From the end: a result is nearly always a recent call's.
		for i := len(r.calls) - 1; i >= r.turnCalls; i-- {
			if b.Use != "" && r.calls[i].use == b.Use {
				r.calls[i].end(l.Timestamp)
				break
			}
		}
	}
	return found
}

// resultUses returns the ids of the calls whose results user line l holds,
// and whether it holds any result, one that names no call among them.
func resultUses(l line) (uses []string, found bool) {
	results, found := resultsOf(l)
	for _, b := range results {
		if b.Use != "" {
			uses = append(uses, b.Use)
		}
	}
	return uses, found
}

// resultsOf returns the tool results user line l holds, and whether it holds any.
func resultsOf(l line) ([]resultBlock, bool) {
	if l.Type != "user" || firstByte(l.Message.Content) != '[' {
		return nil, false
	}
	var blocks []resultBlock
	if err := json.Unmarshal(l.Message.Content, &blocks); err != nil {
		return nil, false
	}
	blocks = slices.DeleteFunc(blocks, func(b resultBlock) bool { return b.Type != "tool_result" })
	return blocks, len(blocks) > 0
}

// endCalls ends every call of the open turn that has no result, at the time
// of the line that starts the next turn.
func (r *reader) endCalls(at string) {
	for i := r.turnCalls; i < len(r.calls); i++ {
		r.calls[i].end(at)
	}
	overOpen(r.calls[r.turnCalls:])
	r.turnCalls = len(r.calls)
}

// end records that the call was over at at, unless it was before.
func (c *Call) end(at string) {
	if !c.Done.IsZero() {
		return
	}
	done, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		c.Unsure = true
		return
	}
	c.Done = done
}
