// Package appenv is the one place bunki-core decides where its own files go
// and where it looks for niwa. Resolve runs once at start, and everything that
// writes a file or runs niwa is handed its answer; nothing else computes
// either path.
//
// The unsigned desktop package feature's design settles both questions. Until
// it lands, the data directory comes from the required --data-dir flag and the
// search path from the PATH bunki-core inherited, keeping only the entries
// that are existing directories, since niwa refuses a search path holding any
// other. Adopting that design changes only Resolve's body.
package appenv

import (
	"errors"
	"path/filepath"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// Options is what Resolve reads.
type Options struct {
	// DataDir is the --data-dir flag's value.
	DataDir string

	// PATH is the search path bunki-core inherited.
	PATH string
}

// Env is the resolved environment.
type Env struct {
	// DataDir is the absolute, cleaned directory bunki-core keeps its own
	// files in.
	DataDir string

	// SearchPath holds the absolute directories searched for niwa, in order,
	// each of which existed as a directory (following symlinks) when Resolve
	// ran. It's also the search path tasks get, and niwa refuses one holding
	// an entry that isn't an existing directory.
	SearchPath []string
}

// ErrNoDataDir is returned when no data directory was given.
var ErrNoDataDir = errors.New("bunki-core needs --data-dir, the directory it keeps its own files in")

// Resolve returns the data directory and the tool search path. The search
// path keeps only absolute entries, cleaned and each once, so nothing ever
// resolves against bunki-core's working directory, and of those only the ones
// that are directories now, symlinks followed: a stale PATH entry, missing or
// a file, is dropped rather than handed to niwa, which would refuse the whole
// path for it. A directory created after Resolve runs isn't searched until the
// next start.
func Resolve(o Options) (Env, error) {
	if o.DataDir == "" {
		return Env{}, ErrNoDataDir
	}
	dir, err := filepath.Abs(o.DataDir)
	if err != nil {
		return Env{}, err
	}
	env := Env{DataDir: dir, SearchPath: []string{}}
	seen := map[string]bool{}
	for _, entry := range filepath.SplitList(o.PATH) {
		if entry == "" || !filepath.IsAbs(entry) {
			continue
		}
		entry = filepath.Clean(entry)
		if seen[entry] {
			continue
		}
		seen[entry] = true
		if info, err := fsread.Stat(entry); err != nil || !info.IsDir() {
			continue
		}
		env.SearchPath = append(env.SearchPath, entry)
	}
	return env, nil
}
