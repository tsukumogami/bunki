package hostproc

import (
	"slices"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/hostlib"
)

// leftOut are the variables that say which Claude Code session a program was
// started from, or connect it to that session. bunki-core has them when it was
// started from inside one. A session it starts would then pass for that one, or
// for a helper of it: niwa, for example, tells from CLAUDE_CODE_ENTRYPOINT's
// value in the transcript whether an answer was the person's.
//
// A person's own settings, CLAUDE_CONFIG_DIR for one, aren't here and stay.
var leftOut = []string{
	"CLAUDECODE",
	"CLAUDE_CODE_ENTRYPOINT",
	"CLAUDE_CODE_SESSION_ID",
	"CLAUDE_CODE_BRIDGE_SESSION_ID",
	"CLAUDE_CODE_CHILD_SESSION",
	"CLAUDE_CODE_CHILD_NOTES_DIR",
	"CLAUDE_CODE_MESSAGING_SOCKET",
	"CLAUDE_CODE_MESSAGING_TOKEN",
	"CLAUDE_CODE_SESSION_ATTENDED",
	"CLAUDE_JOB_DIR",
	"CLAUDE_PID",
	"AI_AGENT",
	"NIWA_CALLER_KEY",
	"NIWA_SESSION_STATE_DIR",
	"KOTO_ANCHOR",
}

// leftOutPrefixes start the names of more of them, and of bunki's own private
// variables.
var leftOutPrefixes = []string{"NIWA_DISPATCH_", "KOTO_DISPATCHER_", "BUNKI_"}

// Env is the environment for sessions.Config, made from bunki-core's own,
// environ: without the variables above and without any entry that holds the
// API's credential, and otherwise as it is. The person's setup scripts, which
// niwa runs for a new session, get the same.
//
// It changes nothing of bunki-core's own environment, and nothing may: niwa's
// library reads that to tell whether an agent's session is behind a launch.
func Env(environ []string, credential string) (hostlib.Hidden, error) {
	if credential == "" {
		return nil, ErrCredential
	}
	var env hostlib.Hidden
	for _, entry := range environ {
		name, _, _ := strings.Cut(entry, "=")
		if slices.Contains(leftOut, name) || strings.Contains(entry, credential) ||
			slices.ContainsFunc(leftOutPrefixes, func(p string) bool { return strings.HasPrefix(name, p) }) {
			continue
		}
		env = append(env, entry)
	}
	return env, nil
}
