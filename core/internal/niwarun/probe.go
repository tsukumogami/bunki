package niwarun

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// The probe's target, a session name no session has. niwa v0.49.0 and later
// take a target after `sessions --json` and refuse this one; v0.48.2's
// sessions takes no argument and refuses the command line with usage.
const probeTarget = "bunki-version-probe"

// probeDir is where the probe runs: the filesystem root, outside every
// workspace.
const probeDir = "/"

// ReasonUsage is the reason word niwa gives a command line it doesn't take.
const ReasonUsage = "usage"

// Version is what the probe found out about niwa.
type Version string

// The probe's findings. VersionReady is also the answer when niwa ran but
// gave something other than a usage refusal: only that refusal shows an old
// niwa, and anything else is left to the commands that follow to report.
// VersionUnread is a niwa that gave no answer within ProbeTimeout.
const (
	VersionReady   Version = "ready"
	VersionTooOld  Version = "too-old"
	VersionMissing Version = "missing"
	VersionUnread  Version = "unread"
)

// Read returns v: a Version is a reading that never changes, which tests give
// a server in place of the Versions bunki-core keeps. bunki-core itself must
// pass a *Versions, or it would keep its first reading until it restarts.
func (v Version) Read() Version { return v }

// Doubt does nothing, as there's no reading to take again.
func (v Version) Doubt() {}

// Probe runs `niwa sessions --json bunki-version-probe` from the filesystem
// root and says whether niwa is missing, older than v0.49.0, ready, or gave
// no answer in time. Its own deadline isn't a second copy of run's timeout:
// run's error doesn't say that time ran out, and ctx.Err() does.
func (r Runner) Probe(ctx context.Context) Version {
	ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	res, err := r.run(ctx, invocation{
		args:    []string{subSessions, flagJSON, probeTarget},
		dir:     probeDir,
		timeout: ProbeTimeout,
		max:     maxAnswer,
	})
	switch {
	case errors.Is(err, ErrNotFound):
		return VersionMissing
	case ctx.Err() != nil:
		return VersionUnread
	case err != nil:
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
	if json.Unmarshal(out, &doc) == nil && doc.Schema == refusalSchema && doc.Reason == ReasonUsage {
		return VersionTooOld
	}
	return VersionReady
}

// ProbeGap is the least time between the end of one version probe and the
// start of the next.
const ProbeGap = 2 * time.Second

// probeRest is how many times as long as the last probe took the same niwa
// is left alone, when that's longer than ProbeGap: with three, asks wait on a
// niwa that hangs a quarter of the time at most, not each time. The price is
// that one mended with no change to its file reads unread for up to 30 seconds
// more; a changed file waits for ProbeGap alone.
const probeRest = 3

// Versions keeps what the last version probe found, and takes it again when
// it may no longer hold. Nothing runs on a timer: a probe runs only when
// Read is called and the reading isn't ready, niwa's file isn't the one the
// reading was taken from, or a niwa command has failed since (Doubt). While
// niwa is ready, its file stays and its commands succeed, Read runs nothing.
type Versions struct {
	// ctx is bunki-core's own: a probe runs under it, apart from the request
	// that asked, and none starts once it has ended.
	ctx   context.Context
	stat  func() (fs.FileInfo, error)
	probe func(context.Context) Version
	now   func() time.Time

	mu   sync.Mutex
	kept Version
	// file is niwa's file as it was before the probe that gave kept, so a
	// file changed during the probe shows as changed; nil without one.
	file  fs.FileInfo
	doubt bool
	// running is the probe in flight, closed when it ends, or nil.
	running chan struct{}
	// ended and took are when the last probe ended and how long it ran.
	ended time.Time
	took  time.Duration
}

// NewVersions returns niwa's version readings, with none taken yet. Probes
// run under ctx.
func NewVersions(ctx context.Context, niwa Runner) *Versions {
	return &Versions{ctx: ctx, stat: niwa.file, probe: niwa.Probe, now: time.Now, kept: VersionUnread}
}

// file describes the niwa a run would start, following symlinks: what a link
// leads to is what changes when a package manager repoints it.
func (r Runner) file() (fs.FileInfo, error) {
	path, err := r.find()
	if err != nil {
		return nil, err
	}
	return fsread.Stat(path)
}

// Read returns what's known of niwa now. With no niwa on the search path
// that's VersionMissing, found without running anything. When the reading has
// to be taken again, Read runs one probe and waits for it, and every other
// Read meanwhile waits for that same probe, so none waits longer than
// ProbeTimeout and KillWait. A Read that waits so gets that probe's answer
// even if niwa's file changed or went meanwhile; the next Read sees that.
// Within ProbeGap of the last probe's end, or its longer rest (probeRest) when
// niwa's file is the same, Read answers the last reading at once instead.
func (v *Versions) Read() Version {
	v.mu.Lock()
	if v.running == nil {
		file, err := v.stat()
		if err != nil {
			v.kept, v.file, v.doubt = VersionMissing, nil, false
		} else if v.due(file) {
			v.start(file)
		}
	}
	running := v.running
	if running == nil {
		defer v.mu.Unlock()
		return v.kept
	}
	v.mu.Unlock()
	<-running
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.kept
}

// due says whether a probe of file should run now. The caller holds mu.
func (v *Versions) due(file fs.FileInfo) bool {
	same := sameFile(v.file, file)
	if v.ctx.Err() != nil || (same && v.kept == VersionReady && !v.doubt) {
		return false
	}
	if v.ended.IsZero() {
		return true
	}
	rest := ProbeGap
	if same {
		rest = max(rest, probeRest*v.took)
	}
	return v.now().Sub(v.ended) >= rest
}

// start runs a probe of file in a goroutine of its own. The caller holds mu.
func (v *Versions) start(file fs.FileInfo) {
	done := make(chan struct{})
	v.running, v.doubt = done, false
	began := v.now()
	go func() {
		found := v.probe(v.ctx)
		v.mu.Lock()
		defer v.mu.Unlock()
		v.kept, v.file = found, file
		v.ended = v.now()
		v.took = v.ended.Sub(began)
		v.running = nil
		close(done)
	}()
}

// Doubt says a niwa command failed in a way another version would explain,
// so the next Read takes the reading again. It runs nothing itself. It's for
// a niwa whose file says nothing about its version, such as a script that
// picks one.
func (v *Versions) Doubt() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.doubt = true
}

// Wait returns once no probe is in flight. Call it after NewVersions's ctx
// has ended: that kills the probe's niwa, so the wait takes at most KillWait,
// and no probe starts after it.
func (v *Versions) Wait() {
	v.mu.Lock()
	running := v.running
	v.mu.Unlock()
	if running != nil {
		<-running
	}
}

// sameFile says whether a and b describe one unchanged file. The times are
// compared for being equal, not for which is later: a downgrade can bring an
// older one.
func sameFile(a, b fs.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}
