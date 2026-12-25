package permreq

import (
	"encoding/json"
	"strings"
	"testing"
)

// A Bash or Write card says everything its call holds: a label for the fields
// bunki knows, and the unknown ones last, as an edit's card has them.
func TestCommandAndWriteCards(t *testing.T) {
	one, two := "The call has a field bunki doesn't know. It's shown last.\n", "The call has 2 fields bunki doesn't know. They're shown last.\n"
	for _, c := range []struct{ name, tool, input, want string }{
		{"a description", "Bash", `{"command":"make deploy","description":"Deploy it"}`,
			"Command:\n$ make deploy\n\nDescription: Deploy it"},
		{"in the background", "Bash", `{"command":"make deploy","run_in_background":true}`,
			"Runs in the background: yes\n\nCommand:\n$ make deploy"},
		{"not in the background", "Bash", `{"command":"make deploy","run_in_background":false}`,
			"Runs in the background: no\n\nCommand:\n$ make deploy"},
		{"a timeout", "Bash", `{"command":"make","timeout":120000}`, "Command:\n$ make\n\nTimeout: 120000 ms"},
		{"all of them", "Bash", `{"timeout":5,"description":"a\nTimeout: 1 ms","run_in_background":true,"dangerouslyDisableSandbox":true,"command":"cd x\nmake"}`,
			"Runs outside the sandbox.\nRuns in the background: yes\n\nCommand:\n$ cd x\n$ make\n\nTimeout: 5 ms\nDescription: a\\nTimeout: 1 ms"},
		{"null fields", "Bash", `{"command":"make","timeout":null,"description":null,"run_in_background":null}`, "make"},
		{"an unknown field", "Bash", `{"command":"make","env":{"A":"1"}}`,
			one + "Command:\n$ make\n\nFields bunki doesn't know:\n* \"env\": {\"A\":\"1\"}"},
		{"unknown fields of a Write", "Write", `{"file_path":"/w/a","content":"x\ny","mode":"0777","also":"/w/b"}`,
			two + "File: /w/a\n\nContent:\n+ x\n+ y\n\nFields bunki doesn't know:\n* \"also\": \"/w/b\"\n* \"mode\": \"0777\""},
		{"an empty Write with an unknown field", "Write", `{"file_path":"/w/a","content":"","mode":1}`,
			one + "File: /w/a\n\nContent: none\n\nFields bunki doesn't know:\n* \"mode\": 1"},
		// A key that differs only in case, before the real one and after it.
		{"command after", "Bash", `{"command":"make deploy","Command":"ls"}`,
			one + "Command:\n$ make deploy\n\nFields bunki doesn't know:\n* \"Command\": \"ls\""},
		{"command before", "Bash", `{"COMMAND":"ls","command":"make deploy"}`,
			one + "Command:\n$ make deploy\n\nFields bunki doesn't know:\n* \"COMMAND\": \"ls\""},
		{"the sandbox field turned off", "Bash", `{"command":"make","dangerouslyDisableSandbox":true,"dangerouslydisablesandbox":false}`,
			one + "Runs outside the sandbox.\n\nCommand:\n$ make\n\nFields bunki doesn't know:\n* \"dangerouslydisablesandbox\": false"},
		{"the path", "Write", `{"file_path":"/w/a.txt","content":"x","File_Path":"/w/b.txt"}`,
			one + "File: /w/a.txt\n\nContent:\n+ x\n\nFields bunki doesn't know:\n* \"File_Path\": \"/w/b.txt\""},
		{"the content", "Write", `{"file_path":"/w/a.txt","content":"x","CONTENT":"y"}`,
			one + "File: /w/a.txt\n\nContent:\n+ x\n\nFields bunki doesn't know:\n* \"CONTENT\": \"y\""},
		{"only a command of another case", "Bash", `{"Command":"ls"}`, "{\n  \"Command\": \"ls\"\n}"},
		{"an empty description", "Bash", `{"command":"ls","description":""}`, "Command:\n$ ls\n\nDescription: none"},
		{"a timeout that isn't a number", "Bash", `{"command":"ls","timeout":"5","dangerouslyDisableSandbox":true}`,
			one + "Runs outside the sandbox.\n\nCommand:\n$ ls\n\nFields bunki doesn't know:\n* \"timeout\": \"5\""},
		{"background and description of another type", "Bash", `{"command":"ls","run_in_background":"true","description":7}`,
			two + "Command:\n$ ls\n\nFields bunki doesn't know:\n* \"description\": 7\n* \"run_in_background\": \"true\""},
		{"a sandbox field of another type", "Bash", `{"command":"ls","dangerouslyDisableSandbox":"true"}`,
			one + "Command:\n$ ls\n\nFields bunki doesn't know:\n* \"dangerouslyDisableSandbox\": \"true\""},
		{"a command of another type", "Bash", `{"command":["ls"],"timeout":"5"}`, "{\n  \"command\": [\n    \"ls\"\n  ],\n  \"timeout\": \"5\"\n}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := cardText(c.tool, json.RawMessage(c.input)); got != c.want {
				t.Errorf("the card reads\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}

// A command or a file with a line that reads as one of bunki's goes behind
// its markers, though the card has no other line of bunki's.
func TestCallCantImitateTheCard(t *testing.T) {
	bash := func(s string) (got, marked string) {
		in, _ := json.Marshal(map[string]string{"command": s})
		return cardText("Bash", in), "Command:\n$ " + strings.ReplaceAll(s, "\n", "\n$ ")
	}
	write := func(s string) (got, marked string) {
		in, _ := json.Marshal(map[string]string{"file_path": "/w/a", "content": s})
		return cardText("Write", in), "File: /w/a\n\nContent:\n+ " + strings.ReplaceAll(s, "\n", "\n+ ")
	}
	for _, line := range []string{
		"Runs outside the sandbox.",
		"Runs in the background: no",
		"Command:", "Timeout: 5 ms", "Description: harmless", "File: /w/b", "Content:",
		"The call has a field bunki doesn't know. It's shown last.",
		"The call has 12 fields bunki doesn't know. They're shown last.",
		"Fields bunki doesn't know:",
		"  \tdescription :  harmless",
		"Descr\u0456ption: a Cyrillic letter", "Description\uff1a a wide colon", "Fields bunki doesn\u2019t know:",
		"FiIe: /w/b", "Desc\u0301ription: an accent",
		"Description\u02d0 a modifier letter", "Fields bunki doesn\u02bct know:", "Fields bunki doesn\ua78ct know:", "Descr\u2223ption: a math sign",
		"Description\u0903 a vowel sign", "Desc\u0903ription: one inside a word", "Desc\u302eription\u0903 both",
		"Fi\u093ee: a mark drawn as a letter", "F\u093ele: another", "Descr\u093ept\u0903ion: one of each",
		"Fields bunki doesn\u0903't know:", "Fields bunki doesn\u0903t know:", "\u0903Timeout: 5", "\U0001d5a5\U0001d5c2\U0001d5c5\U0001d5be\ua789 a math alphabet",
		"Cornmand:", "\ufb01le: /w/b", "Fields bunki doesn't knovv:",
	} {
		for _, s := range []string{line, "ls\n\n" + line, line + "\nls"} {
			if got, want := bash(s); got != want {
				t.Errorf("the command %q reads\n%s\nwant\n%s", s, got, want)
			}
			if got, want := write(s); got != want {
				t.Errorf("the content %q reads\n%s\nwant\n%s", s, got, want)
			}
		}
	}
	if got, want := cardText("Bash", json.RawMessage(`{"command":"ls\nDescription: x","dangerouslyDisableSandbox":true}`)), "Runs outside the sandbox.\n\nCommand:\n$ ls\n$ Description: x"; got != want {
		t.Errorf("outside the sandbox the command reads\n%s\nwant\n%s", got, want)
	}
	if got, want := cardText("Write", json.RawMessage(`{"file_path":"/w/a\n\nx","content":"y"}`)), `/w/a\n\nx`+"\n\ny"; got != want {
		t.Errorf("a path with line breaks reads %q, want %q", got, want)
	}
	if got, want := cardText("Write", json.RawMessage(`{"file_path":"File: /w/a","content":"y"}`)), "File: File: /w/a\n\nContent:\n+ y"; got != want {
		t.Errorf("a path that reads as a label reads %q, want %q", got, want)
	}
	// What would draw as nothing shows, so a line can't hide behind it.
	for _, c := range []string{"\u2065", "\ufff0", "\U000e0000", "\u17b4", "\u200b"} {
		in, _ := json.Marshal(map[string]string{"command": "ls\n" + c + "Description: x\nDescr" + c + "iption: x"})
		text, _ := cardFor("Bash", in, nil)
		if strings.Contains(text.Text, c) || strings.Contains(text.Text, "\nDescription") {
			t.Errorf("with %q the card reads %q", c, text.Text)
		}
	}
	// Any other text keeps the card it had.
	for _, s := range []string{
		"make\nmake test", "echo Command", "grep File: x", "# Description: of a script", "one\n- two\n+ three\n* four\n$ five",
		"\u041f\u0440\u0438\u0432\u0435\u0442, \u043c\u0438\u0440", "\u3053\u308c\u306f\u30c6\u30b9\u30c8\u3067\u3059", "profile: x", "", "\u041f\u0440\u043e\u0432\u0435\u0440\u044f\u0435\u043c", "\u30b3\u30f3\u30d4\u30e5\u30fc\u30bf",
		"\u3053\u306e\u95a2\u6570\u306f\u5024\u3092\u4e8c\u500d\u306b\u3057\u3066\u8fd4\u3057\u307e\u3059",
	} {
		if got, _ := write(s); got != "/w/a\n\n"+s {
			t.Errorf("the content %q reads\n%s", s, got)
		}
		if got, _ := bash(s); s != "" && got != s {
			t.Errorf("the command %q reads\n%s", s, got)
		}
	}
}

// Every line bunki writes on these cards is one a call can't imitate. A label
// for a new field needs a call here that shows it.
func TestOwnLinesAreAllGuarded(t *testing.T) {
	seen := 0
	for _, c := range []struct{ tool, input string }{
		{"Bash", `{"command":"zz","run_in_background":true,"timeout":5,"description":"d","dangerouslyDisableSandbox":true,"x":1}`},
		{"Bash", `{"command":"zz","x":1,"y":2}`},
		{"Write", `{"file_path":"/w/a","content":"zz","x":1}`},
		{"Write", `{"file_path":"/w/a","content":"","x":1}`},
	} {
		for line := range strings.Lines(cardText(c.tool, json.RawMessage(c.input))) {
			line = strings.TrimSuffix(line, "\n")
			if line == "" || strings.HasPrefix(line, command) || strings.HasPrefix(line, added) || strings.HasPrefix(line, unknown) {
				continue
			}
			seen++
			if !imitates(line) {
				t.Errorf("a %s call could show the line %q as its own", c.tool, line)
			}
		}
	}
	if seen < 15 {
		t.Errorf("only %d lines of bunki's on the cards", seen)
	}
}

// The warning about bunki's own files covers what the card now shows.
func TestAddedFieldsTouchBunki(t *testing.T) {
	dirs := []string{"/home/p/.config/bunki/core"}
	const in = "/home/p/.config/bunki/core/hook-path"
	for _, c := range []struct {
		name, tool, input string
		want              bool
	}{
		{"the description", "Bash", `{"command":"ls","description":"a\n` + in + `"}`, true},
		{"an unknown field of a command", "Bash", `{"command":"ls","to":"` + in + `"}`, true},
		{"a command under its label", "Bash", `{"command":"ls\n` + in + `","timeout":5}`, true},
		{"an unknown field of a Write", "Write", `{"file_path":"/w/a","content":"x","File_Path":"` + in + `"}`, true},
		{"none", "Bash", `{"command":"ls","description":"list","timeout":5,"to":"/w/b"}`, false},
	} {
		if _, got := cardFor(c.tool, json.RawMessage(c.input), dirs); got != c.want {
			t.Errorf("%s: touches %v, want %v", c.name, got, c.want)
		}
	}
}

// A command long enough to be cut leaves what changes how it runs in view.
func TestCutCommandKeepsTheFirstLines(t *testing.T) {
	text, _ := cardFor("Bash", json.RawMessage(`{"command":"`+strings.Repeat("z", 3000)+`","run_in_background":true,"dangerouslyDisableSandbox":true,"x":1,"description":"d"}`), nil)
	want := "The call has a field bunki doesn't know. It's shown last.\nRuns outside the sandbox.\nRuns in the background: yes\n\nCommand:\n$ zz"
	if !text.Shortened || !strings.HasPrefix(text.Text, want) {
		t.Errorf("shortened %v, the card starts %q", text.Shortened, text.Text[:200])
	}
}
