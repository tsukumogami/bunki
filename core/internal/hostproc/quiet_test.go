package hostproc

import (
	"os"
	"os/exec"
	"slices"
	"testing"
)

// ownEnv is set in the process TestEnvPrintsNothing starts.
const ownEnv = "BUNKI_TEST_OWN_ENVIRONMENT"

// Env has bunki-core's whole environment in hand, a store's settings with it when
// bunki-core was started from inside a session. It prints nothing, whether it keeps
// an entry, leaves it out or refuses.
func TestEnvPrintsNothing(t *testing.T) {
	const setting = "KOTO_SESSION_CLOUD_SECRET_KEY=made-up-own-secret"
	if os.Getenv(ownEnv) == "" {
		again := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v=false")
		again.Env = append(os.Environ(), ownEnv+"=1", "CLAUDECODE=1", setting)
		// What it printed isn't repeated: it can hold the rest of the environment.
		if out, err := again.CombinedOutput(); err != nil || string(out) != "PASS\n" {
			t.Errorf("the run ended with %v and %d bytes of output, want none but that it passed", err, len(out))
		}
		return
	}
	if env, err := Env(os.Environ(), credential); err != nil || !slices.Contains(env, setting) || slices.Contains(env, "CLAUDECODE=1") {
		t.Error("the made-up setting wasn't kept, or the entry of the session it was started from was")
	}
	if _, err := Env(os.Environ(), ""); err == nil {
		t.Error("it went on without the credential")
	}
}
