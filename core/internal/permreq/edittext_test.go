package permreq

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/shown"
)

// An Edit card shows the text being replaced beside the new text, each under
// its own label.
func TestEditCardShowsReplacedText(t *testing.T) {
	got := cardText("Edit", json.RawMessage(`{"file_path":"/w/a.go","old_string":"x := 1\nreturn x","new_string":"y := 1"}`))
	if !strings.Contains(got, "x := 1") {
		t.Fatalf("the card leaves out the text being replaced: %q", got)
	}
	want := "File: /w/a.go\n\nReplaced text:\n- x := 1\n- return x\n\nNew text:\n+ y := 1"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// What each kind of edit reads as.
func TestEditCardText(t *testing.T) {
	for _, c := range []struct {
		name, tool, input, want string
	}{
		{"every match, said before the text", "Edit",
			`{"file_path":"/w/a.go","old_string":"x","new_string":"y","replace_all":true}`,
			"File: /w/a.go\nApplies to every match in the file.\n\nReplaced text:\n- x\n\nNew text:\n+ y"},
		{"one match", "Edit",
			`{"file_path":"/w/a.go","old_string":"x","new_string":"y","replace_all":false}`,
			"File: /w/a.go\n\nReplaced text:\n- x\n\nNew text:\n+ y"},
		{"a deletion", "Edit",
			`{"file_path":"/w/a.go","old_string":"x\ny","new_string":""}`,
			"File: /w/a.go\n\nDeleted text:\n- x\n- y"},
		{"a deletion of every match", "Edit",
			`{"file_path":"/w/a.go","old_string":"x","new_string":"","replace_all":true}`,
			"File: /w/a.go\nApplies to every match in the file.\n\nDeleted text:\n- x"},
		{"nothing replaced", "Edit",
			`{"file_path":"/w/a.go","old_string":"","new_string":"y"}`,
			"File: /w/a.go\nReplaces no text.\n\nNew text:\n+ y"},
		{"nothing at all", "Edit",
			`{"file_path":"/w/a.go","old_string":"","new_string":""}`,
			"File: /w/a.go\nReplaces no text.\n\nNew text: none"},
		{"only a last newline goes", "Edit",
			`{"file_path":"/w/a.go","old_string":"x\n","new_string":"x"}`,
			"File: /w/a.go\n\nReplaced text:\n- x\n- \n\nNew text:\n+ x"},
		{"a pilcrow, as it is", "Edit",
			`{"file_path":"/w/¶.go","old_string":"¶","new_string":"\\u00b6"}`,
			"File: /w/¶.go\n\nReplaced text:\n- ¶\n\nNew text:\n+ \\u00b6"},

		{"a cell replaced by default", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","cell_id":"c1","new_source":"print(1)"}`,
			"Notebook: /w/n.ipynb\nReplaces the cell: c1\n\nNew source:\n+ print(1)"},
		{"a cell replaced", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","cell_id":"c1","edit_mode":"replace","cell_type":"markdown","new_source":"a\nb"}`,
			"Notebook: /w/n.ipynb\nReplaces the cell: c1\nCell type: markdown\n\nNew source:\n+ a\n+ b"},
		{"a cell emptied", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","cell_id":"c1","new_source":""}`,
			"Notebook: /w/n.ipynb\nReplaces the cell: c1\n\nNew source: none"},
		{"no cell named", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","new_source":"print(1)"}`,
			"Notebook: /w/n.ipynb\nReplaces a cell the call doesn't name.\n\nNew source:\n+ print(1)"},
		{"a cell inserted", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","cell_id":"c1","edit_mode":"insert","cell_type":"code","new_source":"print(1)"}`,
			"Notebook: /w/n.ipynb\nInserts a new cell after the cell: c1\nCell type: code\n\nNew source:\n+ print(1)"},
		{"a cell inserted first", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","edit_mode":"insert","cell_type":"code","new_source":"print(1)"}`,
			"Notebook: /w/n.ipynb\nInserts a new cell at the start of the notebook.\nCell type: code\n\nNew source:\n+ print(1)"},
		{"a cell deleted", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","cell_id":"c1","edit_mode":"delete","new_source":""}`,
			"Notebook: /w/n.ipynb\nDeletes the cell: c1"},
		{"a cell deleted by a call that carries source", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","cell_id":"c1","edit_mode":"delete","new_source":"z"}`,
			"Notebook: /w/n.ipynb\nDeletes the cell: c1\n\nSource sent with the call:\n+ z"},
	} {
		if got := cardText(c.tool, json.RawMessage(c.input)); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// An edit bunki can't read in full shows as its whole input, so nothing the
// harness may still act on is left out.
func TestUnreadableEditShowsItsInput(t *testing.T) {
	for _, c := range []struct{ name, tool, input, holds string }{
		{"no replaced text", "Edit", `{"file_path":"/w/a.go","new_string":"y"}`, `"new_string": "y"`},
		{"a null replaced text", "Edit", `{"file_path":"/w/a.go","old_string":null,"new_string":"y"}`, `"old_string": null`},
		{"replace_all as a string", "Edit", `{"file_path":"/w/a.go","old_string":"x","new_string":"y","replace_all":"true"}`, `"replace_all": "true"`},
		{"an unknown act", "NotebookEdit", `{"notebook_path":"/w/n.ipynb","cell_id":"c1","edit_mode":"move","new_source":"y"}`, `"edit_mode": "move"`},
		{"a cell id that isn't text", "NotebookEdit", `{"notebook_path":"/w/n.ipynb","cell_id":3,"new_source":"y"}`, `"cell_id": 3`},
	} {
		got := cardText(c.tool, json.RawMessage(c.input))
		if !strings.HasPrefix(got, "{\n") || !strings.Contains(got, c.holds) {
			t.Errorf("%s: %q, want the indented input holding %s", c.name, got, c.holds)
		}
	}
	// A key that differs only in case isn't the harness's field, so it can't
	// stand in for it: it shows as a field bunki doesn't know.
	got := cardText("Edit", json.RawMessage(`{"file_path":"/w/a.go","old_string":"real","new_string":"y","OLD_STRING":"fake"}`))
	if !strings.Contains(got, "\n\nReplaced text:\n- real\n\n") || !strings.HasSuffix(got, "\n* \"OLD_STRING\": \"fake\"") {
		t.Errorf("a key in another case isn't shown as an unknown field: %q", got)
	}
}

// A field the card has no label for is announced on the card's first line
// and shown last, named, with its value as JSON, so that a string reads
// apart from a number, a boolean or null.
func TestEditCardShowsUnknownFields(t *testing.T) {
	const one, last = "The call has a field bunki doesn't know. It's shown last.\n", "\n\nFields bunki doesn't know:\n"
	const edit = "File: /w/a.go\n\nReplaced text:\n- x\n\nNew text:\n+ y"
	call := func(more string) string {
		return `{"file_path":"/w/a.go","old_string":"x","new_string":"y",` + more + `}`
	}
	for _, c := range []struct{ name, tool, input, want string }{
		{"a string", "Edit", call(`"mode":"fast"`), one + edit + last + `* "mode": "fast"`},
		{"a string that reads as a boolean", "Edit", call(`"dry_run":"true"`), one + edit + last + `* "dry_run": "true"`},
		{"a boolean", "Edit", call(`"dry_run":true`), one + edit + last + `* "dry_run": true`},
		{"a number, digit for digit", "Edit", call(`"limit":12345678901234567890.10`), one + edit + last + `* "limit": 12345678901234567890.10`},
		{"null", "Edit", call(`"mode":null`), one + edit + last + `* "mode": null`},
		{"a list", "Edit", call(`"also": [ "/w/b.go",  2 ]`), one + edit + last + `* "also": ["/w/b.go",2]`},
		{"an object", "Edit", call(`"options":{"a": {"b": "<&>"}}`), one + edit + last + `* "options": {"a":{"b":"<&>"}}`},
		{"an empty name and value", "Edit", call(`"":""`), one + edit + last + `* "": ""`},
		{"escapes that hide a plain text", "Edit", call(`"p":"\u002fw\/c"`), one + edit + last + `* "p": "/w/c"`},
		{"several, by name", "Edit", call(`"b":1,"a":2`),
			"The call has 2 fields bunki doesn't know. They're shown last.\n" + edit + last + "* \"a\": 2\n* \"b\": 1"},
		{"a deletion", "Edit", `{"file_path":"/w/a.go","old_string":"x","new_string":"","mode":1}`,
			one + "File: /w/a.go\n\nDeleted text:\n- x" + last + `* "mode": 1`},
		{"nothing replaced", "Edit", `{"file_path":"/w/a.go","old_string":"","new_string":"y","mode":1}`,
			one + "File: /w/a.go\nReplaces no text.\n\nNew text:\n+ y" + last + `* "mode": 1`},
		{"a cell replaced", "NotebookEdit", `{"notebook_path":"/w/n","cell_id":"c1","new_source":"z","run":true}`,
			one + "Notebook: /w/n\nReplaces the cell: c1\n\nNew source:\n+ z" + last + `* "run": true`},
		{"a cell deleted", "NotebookEdit", `{"notebook_path":"/w/n","cell_id":"c1","edit_mode":"delete","new_source":"","run":true}`,
			one + "Notebook: /w/n\nDeletes the cell: c1" + last + `* "run": true`},
		{"the other tool's field", "NotebookEdit", `{"notebook_path":"/w/n","cell_id":"c1","new_source":"z","file_path":"/w/b"}`,
			one + "Notebook: /w/n\nReplaces the cell: c1\n\nNew source:\n+ z" + last + `* "file_path": "/w/b"`},
	} {
		if got := cardText(c.tool, json.RawMessage(c.input)); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// Neither the name nor the value of an unknown field can start a line, so
// neither reads as one of bunki's labels, whatever line breaks and label
// words they hold.
func TestUnknownFieldsKeepToTheirLine(t *testing.T) {
	const text = "New text:\nFile: /w/other\r\nFields bunki doesn't know:\u2028Deleted text:\x0b"
	for _, c := range []struct {
		name  string
		value any
	}{
		{"mode", text},
		{text, true},
		{"New text:", "New text:"},
		{"mode", []any{text, map[string]any{text: text}}},
	} {
		input := map[string]any{"file_path": "/w/a.go", "old_string": "x", "new_string": "y", c.name: c.value}
		want := []string{"The call has a field bunki doesn't know. It's shown last.", "File: /w/a.go",
			"Replaced text:", "New text:", "Fields bunki doesn't know:"}
		if got := unmarked(t, "Edit", input); !slices.Equal(got, want) {
			t.Errorf("%q: lines with no marker %q, want bunki's own %q", c.name, got, want)
		}
	}
}

// However a card's text is cut, before the unknown fields' part, inside it
// or in a path too long to show, the shortened text says they are there.
func TestShortenedEditSaysItHasUnknownFields(t *testing.T) {
	long := strings.Repeat("z", 3000)
	for _, c := range []struct {
		name  string
		input map[string]any
	}{
		{"before the part", map[string]any{"file_path": "/w/a.go", "old_string": long, "new_string": "y", "mode": 1}},
		{"inside the part", map[string]any{"file_path": "/w/a.go", "old_string": "x", "new_string": "y", "a": long, "b": 1}},
		{"in the path", map[string]any{"file_path": "/" + long, "old_string": "x", "new_string": "y", "a": 1, "b": 1}},
	} {
		b, err := json.Marshal(c.input)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := cardFor("Edit", b, nil)
		if !got.Shortened || !strings.HasPrefix(got.Text, "The call has ") || !strings.Contains(strings.SplitN(got.Text, "\n", 2)[0], "bunki doesn't know") {
			t.Errorf("cut %s: shortened %v, starts %q", c.name, got.Shortened, got.Text[:80])
		}
	}
}

// Every line of an edit's text starts with its marker, so none starts as one
// of bunki's labels does, whatever the text holds.
func TestEditCardMarksEveryLine(t *testing.T) {
	const text = "a\n\nNew text:\n+ b\r\nFile: /w/other\u2028Deleted text:\x0b¶\n"
	for _, c := range []struct {
		name, tool string
		input      map[string]any
		labels     []string
	}{
		{"both texts", "Edit", map[string]any{"file_path": "/w/a.go", "old_string": text, "new_string": text},
			[]string{"File: /w/a.go", "Replaced text:", "New text:"}},
		{"a deleted text", "Edit", map[string]any{"file_path": "/w/a.go", "old_string": text, "new_string": ""},
			[]string{"File: /w/a.go", "Deleted text:"}},
		{"a cell's source", "NotebookEdit", map[string]any{"notebook_path": "/w/n", "cell_id": "c1", "new_source": text},
			[]string{"Notebook: /w/n", "Replaces the cell: c1", "New source:"}},
	} {
		if got := unmarked(t, c.tool, c.input); !slices.Equal(got, c.labels) {
			t.Errorf("%s: lines with no marker %q, want bunki's own %q", c.name, got, c.labels)
		}
	}
}

// A value on a label's own line shows its line breaks as \n, so it keeps to
// that line.
func TestEditCardKeepsValuesOnOneLine(t *testing.T) {
	for _, c := range []struct {
		name, tool string
		input      map[string]any
		labels     []string
	}{
		{"the path", "Edit", map[string]any{"file_path": "/w/a\nNew text:\n+ x", "old_string": "x", "new_string": "y"},
			[]string{`File: /w/a\nNew text:\n+ x`, "Replaced text:", "New text:"}},
		{"the notebook, the cell and its type", "NotebookEdit",
			map[string]any{"notebook_path": "/w/n\nDeletes the cell: c2", "cell_id": "c1\nCell type: x", "cell_type": "code\nNew source:", "new_source": "z"},
			[]string{`Notebook: /w/n\nDeletes the cell: c2`, `Replaces the cell: c1\nCell type: x`, `Cell type: code\nNew source:`, "New source:"}},
	} {
		if got := unmarked(t, c.tool, c.input); !slices.Equal(got, c.labels) {
			t.Errorf("%s: lines with no marker %q, want bunki's own %q", c.name, got, c.labels)
		}
	}
}

// unmarked is the lines of a call's card, as the page gets them, that hold
// something and don't start with a marker.
func unmarked(t *testing.T, tool string, input map[string]any) []string {
	t.Helper()
	b, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for line := range strings.SplitSeq(shown.Show(cardText(tool, b)).Text, "\n") {
		if line != "" && !strings.HasPrefix(line, "- ") && !strings.HasPrefix(line, "+ ") && !strings.HasPrefix(line, "* ") {
			lines = append(lines, line)
		}
	}
	return lines
}

// A long edit is shortened as any text is: it can't be allowed on the
// shortened text's digest, only on the whole text's, which holds the new
// text the shortened one cut off.
func TestLongEditNeedsItsWholeText(t *testing.T) {
	tb, path := table(t)
	conn := raise(t, path, "s1", "Edit", `{"file_path":"/w/a.go","old_string":"`+strings.Repeat("z", 3000)+`","new_string":"the new end"}`)
	id := waitCard(t, tb, "d1")
	c := tb.Card("d1")
	if !c.Shortened || strings.Contains(c.Text, "the new end") || !strings.HasSuffix(c.FullText, "\n\nNew text:\n+ the new end") {
		t.Fatalf("shortened %v, whole text ends %q", c.Shortened, c.FullText[max(0, len(c.FullText)-40):])
	}
	for _, digest := range []string{"", ShownDigest(c.Text)} {
		if got := tb.ApplyAnswer("d1", id, true, digest); got != AnswerNotShown {
			t.Fatalf("allow with %q gave %q, want %q", digest, got, AnswerNotShown)
		}
	}
	if got := tb.ApplyAnswer("d1", id, true, ShownDigest(c.FullText)); got != "" {
		t.Fatalf("allow with the whole text's digest gave %q", got)
	}
	if got := readAnswer(t, conn); !strings.Contains(got, `"decision":"allow"`) {
		t.Fatalf("hook got %q, want allow", got)
	}
}

// The warning about bunki's own files reads every part of an edit the card
// shows.
func TestEditTouchesBunki(t *testing.T) {
	dirs := []string{"/home/p/.config/bunki/core", "~/.config/bunki/core"}
	const in = "/home/p/.config/bunki/core/hook-path"
	for _, c := range []struct {
		name, tool, input string
		want              bool
	}{
		{"the path", "Edit", `{"file_path":"` + in + `","old_string":"x","new_string":"y"}`, true},
		{"the replaced text", "Edit", `{"file_path":"/w/a","old_string":"` + in + `","new_string":"y"}`, true},
		{"the new text", "Edit", `{"file_path":"/w/a","old_string":"x","new_string":"cat\n~/.config/./bunki/core"}`, true},
		{"the deleted text", "Edit", `{"file_path":"/w/a","old_string":"` + in + `","new_string":""}`, true},
		{"the notebook", "NotebookEdit", `{"notebook_path":"` + in + `","cell_id":"c","edit_mode":"delete","new_source":""}`, true},
		{"the new source", "NotebookEdit", `{"notebook_path":"/w/n","cell_id":"c","new_source":"` + in + `"}`, true},
		{"an unknown field's value", "Edit", `{"file_path":"/w/a","old_string":"x","new_string":"y","to":"` + in + `"}`, true},
		{"an unknown field's value, escaped", "Edit", `{"file_path":"/w/a","old_string":"x","new_string":"y","to":"\u002fhome\/p\/.config/bunki/core"}`, true},
		{"an unknown field's value after a line break", "Edit", `{"file_path":"/w/a","old_string":"x","new_string":"y","to":"a\n` + in + `"}`, true},
		{"an unknown field's name", "Edit", `{"file_path":"/w/a","old_string":"x","new_string":"y","` + in + `":1}`, true},
		{"deep in an unknown field", "NotebookEdit", `{"notebook_path":"/w/n","new_source":"y","o":{"to":["~/.config/bunki/core/x"]}}`, true},
		{"a glob in an unknown field, before a line break", "Edit", `{"file_path":"/w/a","old_string":"x","new_string":"y","to":"~/.config/bun*/core\nx"}`, true},
		{"a glob at an unknown field's end, before a line break", "Edit", `{"file_path":"/w/a","old_string":"x","new_string":"y","to":"rm ~/.config/bunki/co*\nx"}`, true},
		{"a glob in an unknown field, before a tab", "Edit", `{"file_path":"/w/a","old_string":"x","new_string":"y","to":"~/.config/bunki/co*\tx"}`, true},
		{"a glob in an unknown field that names another", "Edit", `{"file_path":"/w/a","old_string":"x","new_string":"y","to":"~/.config/bunki/zo*\nx"}`, false},
		{"an unknown field elsewhere", "Edit", `{"file_path":"/w/a","old_string":"x","new_string":"y","to":"/w/b"}`, false},
		{"none", "Edit", `{"file_path":"/w/a","old_string":"x","new_string":"y"}`, false},
	} {
		if _, got := cardFor(c.tool, json.RawMessage(c.input), dirs); got != c.want {
			t.Errorf("%s: touches %v, want %v", c.name, got, c.want)
		}
	}
}

// Every other card keeps its text to the letter, one whose text looks like
// an edit's included.
func TestOtherCardsKeepTheirText(t *testing.T) {
	for _, c := range []struct{ name, tool, input, want string }{
		{"Write", "Write", `{"file_path":"/w/b.txt","content":"one\n- two\n+ three"}`, "/w/b.txt\n\none\n- two\n+ three"},
		{"an empty Write", "Write", `{"file_path":"/w/b.txt","content":""}`, "/w/b.txt\n\n"},
		{"Write without content", "Write", `{"file_path":"/w/b.txt"}`, "{\n  \"file_path\": \"/w/b.txt\"\n}"},
		{"Bash", "Bash", `{"command":"make\nmake test","description":"build"}`, "make\nmake test"},
		{"Bash outside the sandbox", "Bash", `{"command":"make","dangerouslyDisableSandbox":true}`, "Runs outside the sandbox.\nmake"},
		{"another tool with an edit's fields", "MultiEdit", `{"file_path":"/w/a","old_string":"x","new_string":"y"}`,
			"{\n  \"file_path\": \"/w/a\",\n  \"old_string\": \"x\",\n  \"new_string\": \"y\"\n}"},
	} {
		if got := cardText(c.tool, json.RawMessage(c.input)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
