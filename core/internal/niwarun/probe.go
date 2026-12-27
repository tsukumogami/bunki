package niwarun

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// MinimumVersion is the lowest niwa bunki works with, and the one place
// bunki-core states it. The desktop app has its own copy, MINIMUMS in
// desktop/src/main/toolkit.ts, and the guides name it too;
// TestRequiredNiwaVersionAgrees fails when any of them differs.
const MinimumVersion = "0.71.0"

// flagVersion has niwa print its version, as "niwa version 0.71.0", and do
// nothing else.
const flagVersion = "--version"

// probeDir is where the probe runs: the filesystem root, outside every
// workspace.
const probeDir = "/"

// ReasonUsage is the reason word niwa gives a command line it doesn't take.
const ReasonUsage = "usage"

// Version is what the probe found out about niwa.
type Version string

// The probe's findings. VersionReady is a niwa at MinimumVersion or above.
// VersionUnknown is one that ran but gave no version bunki can read, as a
// development build may: a removal is refused, and anything else is left to
// the commands that follow to report. VersionUnread is a niwa that gave no
// answer within ProbeTimeout.
const (
	VersionReady   Version = "ready"
	VersionTooOld  Version = "too-old"
	VersionMissing Version = "missing"
	VersionUnread  Version = "unread"
	VersionUnknown Version = "unknown"
)

// Read returns v: a Version is a reading that never changes, which tests give
// a server in place of the Versions bunki-core keeps. bunki-core itself must
// pass a *Versions, or it would keep its first reading until it restarts.
func (v Version) Read() Version { return v }

// Doubt does nothing, as there's no reading to take again.
func (v Version) Doubt() {}

// ReadFresh is Read: a Version's reading never changes.
func (v Version) ReadFresh() Version { return v }

// Probe runs `niwa --version` from the filesystem root and says whether niwa
// is missing, older than MinimumVersion, ready, of a version bunki can't
// read, or gave no answer in time. Its own deadline isn't a second copy of
// run's timeout: run's error doesn't say that time ran out, and ctx.Err() does.
func (r Runner) Probe(ctx context.Context) Version {
	ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	res, err := r.run(ctx, invocation{
		args:    []string{flagVersion},
		dir:     probeDir,
		timeout: ProbeTimeout,
		max:     maxAnswer,
	})
	switch {
	case errors.Is(err, ErrNotFound):
		return VersionMissing
	case ctx.Err() != nil:
		return VersionUnread
	case err != nil || res.ExitCode != 0:
		return VersionUnknown
	}
	return readProbe(res.Stdout)
}

// versionRe finds a version's major, minor and patch numbers.
var versionRe = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

// readProbe compares the first version in the probe's answer with
// MinimumVersion, by major, minor and patch alone: like the desktop app's
// check (compareVersions in toolkit.ts), it takes a release candidate of the
// minimum as the minimum.
func readProbe(out []byte) Version {
	got, ok := parseVersion(string(out))
	if !ok {
		return VersionUnknown
	}
	least, _ := parseVersion(MinimumVersion)
	if slices.Compare(got, least) < 0 {
		return VersionTooOld
	}
	return VersionReady
}

// parseVersion returns the numbers of the first version in s.
func parseVersion(s string) ([]int, bool) {
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return nil, false
	}
	var v []int
	for _, part := range m[1:] {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil, false
		}
		v = append(v, n)
	}
	return v, true
}

// ProbeGap is the least time between the end of one version probe and the
// start of the next one Read starts. ReadFresh waits for no gap.
const ProbeGap = 2 * time.Second

// probeRest is how many times as long as the last probe took Read leaves the
// same niwa alone, when that's longer than ProbeGap: with three, reads wait on a
// niwa that hangs a quarter of the time at most, not each time. The price is
// that one mended with no change to its file reads unread for up to 30 seconds
// more; a changed file waits for ProbeGap alone. ReadFresh doesn't rest.
const probeRest = 3

// Versions keeps what the last version probe found, and takes it again when
// it may no longer hold. Nothing runs on a timer: a probe runs only when
// ReadFresh is called, or when Read is called and the reading isn't ready,
// niwa's file isn't the one the reading was taken from, or a niwa command has
// failed since (Doubt). While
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
	// starts counts the probes started.
	starts int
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

// ReadFresh returns the answer of a probe that began after the call, whatever
// the last reading and however short a time ago it was taken: it's for a
// removal, which an older niwa must never run. Calls made while one probe
// waits to begin share it. It waits for the probe in flight, if any, and then
// for one that starts later, so mostly for twice ProbeTimeout and KillWait at
// most. That's no firm limit: when many ask at once, one that is slow to look
// again can find another probe running, and waits for that one too. Once
// bunki-core's context has ended no probe starts, and a call that has no
// answer yet gets VersionUnread. A ready answer about a niwa whose file has
// changed since the probe began isn't given: a probe of the new file is taken
// first.
func (v *Versions) ReadFresh() Version {
	v.mu.Lock()
	defer v.mu.Unlock()
	for asked := v.starts; ; {
		if v.running == nil {
			if v.starts > asked && (v.kept != VersionReady || v.unchanged()) {
				return v.kept
			}
			asked = v.starts
			if v.ctx.Err() != nil {
				return VersionUnread
			}
			file, err := v.stat()
			if err != nil {
				v.kept, v.file, v.doubt = VersionMissing, nil, false
				return v.kept
			}
			v.start(file)
		}
		running := v.running
		v.mu.Unlock()
		<-running
		v.mu.Lock()
	}
}

// unchanged says whether the niwa there now is the one the last probe began
// with. The caller holds mu.
func (v *Versions) unchanged() bool {
	file, err := v.stat()
	return err == nil && sameFile(v.file, file)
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
	v.starts++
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
