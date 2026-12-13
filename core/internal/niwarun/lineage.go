package niwarun

import (
	"context"
	"errors"
	"path/filepath"
)

// ErrRelativeDir is returned when a run that needs a working directory is
// given one that isn't absolute. niwa would resolve it against bunki-core's
// own working directory, which nothing here chooses.
var ErrRelativeDir = errors.New("the working directory isn't an absolute path")

// Lineage runs `niwa lineage list --json` with dir as its working directory,
// which is how niwa is told which workspace's record to list: the command
// takes no workspace argument. dir must be absolute. As for Sessions, a run
// that starts and exits returns its output and exit code and a nil error,
// and the caller decides what they mean; a niwa older than the command exits
// non-zero.
func (r Runner) Lineage(ctx context.Context, dir string) (Result, error) {
	if !filepath.IsAbs(dir) {
		return Result{}, ErrRelativeDir
	}
	return r.run(ctx, invocation{
		args:    []string{subLineage, subList, flagJSON},
		dir:     dir,
		timeout: LineageTimeout,
		max:     MaxOutput,
	})
}
