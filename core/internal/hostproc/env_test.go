package hostproc

import (
	"errors"
	"os"
	"slices"
	"testing"
)

func TestEnv(t *testing.T) {
	kept := []string{
		"PATH=/usr/bin:/bin", "CLAUDE_CONFIG_DIR=/config", "CLAUDE_CODE_USE_BEDROCK=1", "KOTO_SESSION_BACKEND=local",
		"NIWA_WORKSPACE=w", "EMPTY=", "MY_CLAUDECODE=1", "VALUE=CLAUDECODE=1",
	}
	out := []string{
		"CLAUDECODE=1", "CLAUDE_CODE_ENTRYPOINT=cli", "CLAUDE_CODE_SESSION_ID=a", "CLAUDE_CODE_BRIDGE_SESSION_ID=a",
		"CLAUDE_CODE_CHILD_SESSION=1", "CLAUDE_CODE_CHILD_NOTES_DIR=/n", "CLAUDE_CODE_MESSAGING_SOCKET=/s",
		"CLAUDE_CODE_MESSAGING_TOKEN=made-up", "CLAUDE_CODE_SESSION_ATTENDED=0", "CLAUDE_JOB_DIR=/j", "CLAUDE_PID=7",
		"AI_AGENT=x", "NIWA_CALLER_KEY=made-up", "NIWA_SESSION_STATE_DIR=/d", "NIWA_DISPATCH_ID=1", "NIWA_DISPATCH_MODE=m",
		"KOTO_ANCHOR=a", "KOTO_DISPATCHER_PREFIX=p", "BUNKI_API=x", "INNOCENT=a" + credential + "b", credential + "=x",
	}
	// Set for real too, since nothing may be taken out of bunki-core's own.
	t.Setenv("CLAUDECODE", "1")
	environ := slices.Concat(out[:9], kept, out[9:])
	before := slices.Clone(environ)
	env, err := Env(environ, credential)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(env, kept) {
		t.Errorf("the environment is %q, want %q", []string(env), kept)
	}
	if !slices.Equal(environ, before) || os.Getenv("CLAUDECODE") != "1" {
		t.Error("bunki-core's own environment was changed")
	}
}

// Without the credential nothing could tell which entry holds it.
func TestEnvNeedsTheCredential(t *testing.T) {
	if _, err := Env([]string{"A=b"}, ""); !errors.Is(err, ErrCredential) {
		t.Errorf("the error is %v", err)
	}
}
