package permreq

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/shown"
)

// MaxCardText is how many characters of a card's text the card shows; a
// longer text is cut there and the card marked shortened.
const MaxCardText = shown.MaxText

// OutsideSandbox is the line a Bash card's text starts with when the call
// asks to run outside the sandbox.
const OutsideSandbox = "Runs outside the sandbox."

// cardText is what the card shows for a call of tool with input, before
// escaping: a Bash call's command, after a line saying so when it asks to
// run outside the sandbox; an Edit, Write or NotebookEdit call's file path,
// then its new content; and any other call's input as indented JSON. A call
// whose input lacks the fields its tool's text needs shows as indented JSON
// too.
func cardText(tool string, input json.RawMessage) string {
	switch tool {
	case "Bash":
		var bash struct {
			Command                   string `json:"command"`
			DangerouslyDisableSandbox bool   `json:"dangerouslyDisableSandbox"`
		}
		if err := json.Unmarshal(input, &bash); err == nil && bash.Command != "" {
			if bash.DangerouslyDisableSandbox {
				return OutsideSandbox + "\n" + bash.Command
			}
			return bash.Command
		}
	case "Edit", "Write", "NotebookEdit":
		var edit struct {
			FilePath     string  `json:"file_path"`
			NotebookPath string  `json:"notebook_path"`
			NewString    *string `json:"new_string"`
			Content      *string `json:"content"`
			NewSource    *string `json:"new_source"`
		}
		if err := json.Unmarshal(input, &edit); err == nil {
			path, content := edit.FilePath, edit.NewString
			switch tool {
			case "Write":
				content = edit.Content
			case "NotebookEdit":
				path, content = edit.NotebookPath, edit.NewSource
			}
			if path != "" && content != nil {
				return path + "\n\n" + *content
			}
		}
	}
	var out bytes.Buffer
	if err := json.Indent(&out, input, "", "  "); err != nil {
		return string(input)
	}
	return out.String()
}

// touchesBunki reports whether s names one of dirs, bunki's data directory
// in each spelling it might be written in.
func touchesBunki(s string, dirs []string) bool {
	for _, d := range dirs {
		if d != "" && strings.Contains(s, d) {
			return true
		}
	}
	return false
}
