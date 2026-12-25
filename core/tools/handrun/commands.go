package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Every niwa command this program runs, or asks its bunki-core to run, is
// built in this file and nowhere else. TestCommands goes through them, and
// fails when one is added that it doesn't know. A new command, or a new option
// on one of these, needs the maintainer's go-ahead before it's used: see
// docs/notes/releases.md.

// command is one run of niwa: its arguments, what to print in place of those
// that aren't printed, and what the record, a public file, has in place of
// those that say something of this machine.
type command struct {
	args    []string
	printed map[int]string
	public  map[int]string
}

// The record's placeholders.
const (
	aSession = "<session id>"
	aFolder  = "<folder>"
	aName    = "<session name>"
	aPrompt  = "<first prompt>"
)

func niwaVersionCommand() command { return command{args: []string{"--version"}} }

// checkCommand asks which session the caller is. The caller's id is the one
// argument never printed.
func checkCommand(caller, dir string) command {
	return command{
		args:    []string{"authority", "check", "--json", "--session", caller, "-C", dir},
		printed: map[int]string{4: "<the calling session's id, not printed>"},
		public:  map[int]string{4: aSession, 6: aFolder},
	}
}

func workspacesCommand() command {
	return command{args: []string{"workspace", "list", "--json"}}
}

func sessionsCommand() command { return command{args: []string{"sessions", "--json"}} }

// coreCommands are the reads bunki-core makes by itself, whenever it needs
// one: which form niwa's list has, the list, the workspaces a held message
// left from before its start may be in, and who started whom in the workspace
// it's held to.
func coreCommands() []command {
	return []command{
		{args: []string{"sessions", "--json", "bunki-version-probe"}},
		sessionsCommand(),
		workspacesCommand(),
		{args: []string{"lineage", "list", "--json"}},
	}
}

// model is the one argument bunki's own start doesn't pass.
var model = []string{"--model", "opus"}

// dispatchCommand is bunki's own argument list for a named session, with the
// model ahead of the name. A test compares it with a start through bunki.
func dispatchCommand(name, prompt string) command {
	args := []string{"dispatch", "--detach", "--json", "--interactive", "--keep-alive=false",
		"--permission-mode", "default", "--environment", "-"}
	args = append(args, model...)
	args = append(args, "--name", name, "--", prompt)
	last := len(args) - 1
	return command{
		args:    args,
		printed: map[int]string{last: fmt.Sprintf("<the first prompt, %d characters, shortened here>", len(prompt))},
		public:  map[int]string{last - 2: aName, last: aPrompt},
	}
}

// retaskCommand sends text to a session.
func retaskCommand(id, text string) command {
	return command{args: []string{"retask", "--json", "--", id, text}, public: map[int]string{3: aSession}}
}

// interruptCommand stops a session's turn and sends it text. Only bunki-core
// runs it, when this program asks.
func interruptCommand(id, text string) command {
	return command{args: []string{"retask", "--json", "--interrupt", "--", id, text}, public: map[int]string{4: aSession}}
}

func stopCommand(id string) command {
	return command{args: []string{"stop", "--json", "--", id}, public: map[int]string{3: aSession}}
}

func cleanupCommand(id string) command {
	return command{args: []string{"cleanup", "--json", "--", id}, public: map[int]string{3: aSession}}
}

// plainWord is an argument a shell takes as it is.
var plainWord = regexp.MustCompile(`^[A-Za-z0-9_./:=+@%-]+$`)

// String is the command as it's printed, whole but for what printed names.
func (c command) String() string {
	words := []string{"niwa"}
	for i, arg := range c.args {
		if short, ok := c.printed[i]; ok {
			arg = short
		} else if !plainWord.MatchString(arg) {
			arg = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
		}
		words = append(words, arg)
	}
	return strings.Join(words, " ")
}

// recorded is the command as the record keeps it: every option as it was, and
// a placeholder for each folder, session id and name.
func (c command) recorded() string {
	words := []string{"niwa"}
	for i, arg := range c.args {
		if placeholder, ok := c.public[i]; ok {
			arg = placeholder
		}
		words = append(words, arg)
	}
	return strings.Join(words, " ")
}

// journal prints each command before it runs and keeps it for the record.
type journal struct {
	say      func(format string, args ...any)
	commands []string // as the record keeps them, each once, in order
}

// add prints c, after what, a few words on who runs it.
func (j *journal) add(what string, c command) {
	if j == nil {
		return
	}
	j.say("%s: %s", what, c)
	if line := c.recorded(); !slices.Contains(j.commands, line) {
		j.commands = append(j.commands, line)
	}
}
