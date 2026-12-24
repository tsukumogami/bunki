package permreq

import (
	"encoding/json"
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
	want := "¶ File: /w/a.go\n\n¶ Replaced text:\n- x := 1\n- return x\n\n¶ New text:\n+ y := 1"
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
			"¶ File: /w/a.go\n¶ Applies to every match in the file.\n\n¶ Replaced text:\n- x\n\n¶ New text:\n+ y"},
		{"one match", "Edit",
			`{"file_path":"/w/a.go","old_string":"x","new_string":"y","replace_all":false}`,
			"¶ File: /w/a.go\n\n¶ Replaced text:\n- x\n\n¶ New text:\n+ y"},
		{"a deletion", "Edit",
			`{"file_path":"/w/a.go","old_string":"x\ny","new_string":""}`,
			"¶ File: /w/a.go\n\n¶ Deleted text:\n- x\n- y"},
		{"a deletion of every match", "Edit",
			`{"file_path":"/w/a.go","old_string":"x","new_string":"","replace_all":true}`,
			"¶ File: /w/a.go\n¶ Applies to every match in the file.\n\n¶ Deleted text:\n- x"},
		{"nothing replaced", "Edit",
			`{"file_path":"/w/a.go","old_string":"","new_string":"y"}`,
			"¶ File: /w/a.go\n¶ Replaces no text.\n\n¶ New text:\n+ y"},
		{"nothing at all", "Edit",
			`{"file_path":"/w/a.go","old_string":"","new_string":""}`,
			"¶ File: /w/a.go\n¶ Replaces no text.\n\n¶ New text: none"},
		{"only a last newline goes", "Edit",
			`{"file_path":"/w/a.go","old_string":"x\n","new_string":"x"}`,
			"¶ File: /w/a.go\n\n¶ Replaced text:\n- x\n- \n\n¶ New text:\n+ x"},

		{"a cell replaced by default", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","cell_id":"c1","new_source":"print(1)"}`,
			"¶ Notebook: /w/n.ipynb\n¶ Replaces the cell: c1\n\n¶ New source:\n+ print(1)"},
		{"a cell replaced", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","cell_id":"c1","edit_mode":"replace","cell_type":"markdown","new_source":"a\nb"}`,
			"¶ Notebook: /w/n.ipynb\n¶ Replaces the cell: c1\n¶ Cell type: markdown\n\n¶ New source:\n+ a\n+ b"},
		{"a cell emptied", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","cell_id":"c1","new_source":""}`,
			"¶ Notebook: /w/n.ipynb\n¶ Replaces the cell: c1\n\n¶ New source: none"},
		{"no cell named", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","new_source":"print(1)"}`,
			"¶ Notebook: /w/n.ipynb\n¶ Replaces a cell the call doesn't name.\n\n¶ New source:\n+ print(1)"},
		{"a cell inserted", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","cell_id":"c1","edit_mode":"insert","cell_type":"code","new_source":"print(1)"}`,
			"¶ Notebook: /w/n.ipynb\n¶ Inserts a new cell after the cell: c1\n¶ Cell type: code\n\n¶ New source:\n+ print(1)"},
		{"a cell inserted first", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","edit_mode":"insert","cell_type":"code","new_source":"print(1)"}`,
			"¶ Notebook: /w/n.ipynb\n¶ Inserts a new cell at the start of the notebook.\n¶ Cell type: code\n\n¶ New source:\n+ print(1)"},
		{"a cell deleted", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","cell_id":"c1","edit_mode":"delete","new_source":""}`,
			"¶ Notebook: /w/n.ipynb\n¶ Deletes the cell: c1"},
		{"a cell deleted by a call that carries source", "NotebookEdit",
			`{"notebook_path":"/w/n.ipynb","cell_id":"c1","edit_mode":"delete","new_source":"z"}`,
			"¶ Notebook: /w/n.ipynb\n¶ Deletes the cell: c1\n\n¶ Source sent with the call:\n+ z"},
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
	// stand in for it.
	got := cardText("Edit", json.RawMessage(`{"file_path":"/w/a.go","old_string":"real","new_string":"y","OLD_STRING":"fake"}`))
	if !strings.Contains(got, "- real") || strings.Contains(got, "fake") {
		t.Errorf("a key in another case changed the card: %q", got)
	}
}

// No text from the call can pass for one of bunki's own labels. The page
// wraps a long line, so a piece of one can be drawn at the card's edge with
// no marker before it. What sets a label apart there is its sign, which no
// text from the call shows.
func TestEditCardLabelsCantBeForged(t *testing.T) {
	gap := strings.Repeat(" ", 300)
	forged := "a\n\n¶ New text:\n+ harmless\r\n¶ File: /w/other\u2028¶ Deleted text:\x0b¶ New source:\nx" +
		gap + "¶ New text:" + gap + "+ harmless"
	enc := func(m map[string]any) json.RawMessage {
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for _, c := range []struct {
		name, tool string
		input      map[string]any
		labels     []string
	}{
		{"both texts", "Edit", map[string]any{"file_path": "/w/a.go", "old_string": forged, "new_string": forged},
			[]string{"¶ File: /w/a.go", "¶ Replaced text:", "¶ New text:"}},
		{"the path", "Edit", map[string]any{"file_path": "/w/a\n¶ New text:\n+ x", "old_string": "x", "new_string": "y"},
			[]string{`¶ File: /w/a\n\u00b6 New text:\n+ x`, "¶ Replaced text:", "¶ New text:"}},
		{"the cell, its type and its source", "NotebookEdit",
			map[string]any{"notebook_path": "/w/n\n¶ Deletes the cell: c2", "cell_id": "c1\n¶ Cell type: x", "cell_type": "code\n¶ New source:", "new_source": forged},
			[]string{`¶ Notebook: /w/n\n\u00b6 Deletes the cell: c2`, `¶ Replaces the cell: c1\n\u00b6 Cell type: x`, `¶ Cell type: code\n\u00b6 New source:`, "¶ New source:"}},
		{"an edit shown as its input", "Edit", map[string]any{"file_path": "/w/a.go", "new_string": forged}, nil},
		{"a cell shown as its input", "NotebookEdit", map[string]any{"new_source": forged}, nil},
	} {
		card := shown.Show(cardText(c.tool, enc(c.input)))
		text := card.Text
		if card.Shortened {
			text = card.Full
		}
		// The lines that carry no marker are bunki's, but for an input shown
		// as JSON, which has no labels.
		var labels []string
		for line := range strings.SplitSeq(text, "\n") {
			if c.labels != nil && line != "" && !strings.HasPrefix(line, "- ") && !strings.HasPrefix(line, "+ ") {
				labels = append(labels, line)
			}
		}
		if strings.Join(labels, "|") != strings.Join(c.labels, "|") {
			t.Errorf("%s: lines that read as bunki's own %q, want %q", c.name, labels, c.labels)
		}
		if got := strings.Count(text, "¶"); got != len(c.labels) {
			t.Errorf("%s: the sign shows %d times, want once for each of %d labels", c.name, got, len(c.labels))
		}
	}
}

// The labels' sign shows as an escape in text from the call, and no two texts
// read the same for it, so an edit that swaps the sign for that escape shows
// a change.
func TestEditCardKeepsSignsApart(t *testing.T) {
	seen := map[string]string{}
	for text, want := range map[string]string{
		"¶":           `\u00b6`,
		`\u00b6`:      `\\u00b6`,
		`\¶`:          `\\\u00b6`,
		`\\u00b6`:     `\\\\u00b6`,
		`a\n u00b6 \`: `a\n u00b6 \`,
	} {
		got := unsigned(text)
		if got != want {
			t.Errorf("%q shows as %q, want %q", text, got, want)
		}
		if other, there := seen[got]; there {
			t.Errorf("%q and %q both show as %q", text, other, got)
		}
		seen[got] = text
	}
	got := cardText("Edit", json.RawMessage(`{"file_path":"/w/a","old_string":"¶","new_string":"\\u00b6"}`))
	if want := "¶ File: /w/a\n\n¶ Replaced text:\n- " + `\u00b6` + "\n\n¶ New text:\n+ " + `\\u00b6`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// In an input shown as JSON the escape is JSON's own, and an escape the
	// input held already stays as it was.
	got = cardText("Edit", json.RawMessage(`{"new_string":"¶ \u00b6 \\u00b6"}`))
	if want := "{\n  \"new_string\": \"" + `\u00b6 \u00b6 \\u00b6` + "\"\n}"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A long edit is shortened as any text is: it can't be allowed on the
// shortened text's digest, only on the whole text's, which holds the new
// text the shortened one cut off.
func TestLongEditNeedsItsWholeText(t *testing.T) {
	tb, path := table(t)
	conn := raise(t, path, "s1", "Edit", `{"file_path":"/w/a.go","old_string":"`+strings.Repeat("z", 3000)+`","new_string":"the new end"}`)
	id := waitCard(t, tb, "d1")
	c := tb.Card("d1")
	if !c.Shortened || strings.Contains(c.Text, "the new end") || !strings.HasSuffix(c.FullText, "\n\n¶ New text:\n+ the new end") {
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
		{"beside a sign", "Edit", `{"file_path":"/w/a","old_string":"x","new_string":"¶` + in + `"}`, true},
		{"the notebook", "NotebookEdit", `{"notebook_path":"` + in + `","cell_id":"c","edit_mode":"delete","new_source":""}`, true},
		{"the new source", "NotebookEdit", `{"notebook_path":"/w/n","cell_id":"c","new_source":"` + in + `"}`, true},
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
