package niwarun

import (
	"context"
	"encoding/json"
	"errors"
)

// The probe's target, a session name no session has. niwa v0.49.0 and later
// take a target after `sessions --json` and refuse this one; v0.48.2's
// sessions takes no argument and refuses the command line with usage.
const probeTarget = "bunki-version-probe"

// probeDir is where the probe runs: the filesystem root, outside every
// workspace.
const probeDir = "/"

// reasonUsage is the reason word niwa gives a command line it doesn't take.
const reasonUsage = "usage"

// Version is what the probe found out about niwa.
type Version string

// The probe's findings. VersionReady is also the answer when niwa ran but
// gave something other than a usage refusal: only that refusal shows an old
// niwa, and anything else is left to the commands that follow to report.
const (
	VersionReady   Version = "ready"
	VersionTooOld  Version = "too-old"
	VersionMissing Version = "missing"
)

// Probe runs `niwa sessions --json bunki-version-probe` from the filesystem
// root and says whether niwa is missing, older than v0.49.0, or ready.
func (r Runner) Probe(ctx context.Context) Version {
	res, err := r.run(ctx, invocation{
		args:    []string{subSessions, flagJSON, probeTarget},
		dir:     probeDir,
		timeout: ProbeTimeout,
		max:     maxAnswer,
	})
	if errors.Is(err, ErrNotFound) {
		return VersionMissing
	}
	if err != nil {
		return VersionReady
	}
	return readProbe(res.Stdout)
}

// readProbe reads the probe's answer: a niwa.refusal/v1 document with reason
// usage means niwa is older than v0.49.0.
func readProbe(out []byte) Version {
	var doc struct {
		Schema string `json:"schema"`
		Reason string `json:"reason"`
	}
	if json.Unmarshal(out, &doc) == nil && doc.Schema == refusalSchema && doc.Reason == reasonUsage {
		return VersionTooOld
	}
	return VersionReady
}
