// Package spelling settles on one spelling for each workspace's folder.
//
// niwa names one workspace two ways when it was registered through a symbolic
// link: `niwa workspace list` prints the folder as it was registered, and
// `niwa sessions` prints it with every link resolved. bunki goes by the
// resolved folder everywhere, and gets it here, where each of niwa's answers is
// read, so that little past that has to tell two spellings apart. Some requests
// do, since the page may still have the other one: the address of a window, and
// a start, which settles its own list again too, ask Workspace. What a window
// tells its feed it shows, and a refresh, ask WorkspaceNow.
package spelling

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// Wait is how long a caller waits for the disk to say where its paths lead. A
// folder on a volume that doesn't answer is then named by where it led before.
const Wait = 2 * time.Second

// ErrNoAnswer is why a path isn't resolved when the disk took longer than Wait.
var ErrNoAnswer = errors.New("the disk doesn't answer")

// Settled is a path's one spelling.
type Settled struct {
	// Folder is the path with every link resolved. While that can't be done
	// it's the folder the path last led to, and with none known, the path with
	// as much of it resolved as can be, which is how niwa names it then, or as
	// it was given when the disk doesn't answer.
	Folder string

	// Known says that the path leads to Folder now or did before.
	Known bool

	// Err is why the path can't be resolved now, nil when it was.
	Err error
}

// Settler settles spellings, and remembers where each path it was given last
// led. A nil Settler remembers nothing.
type Settler struct {
	resolve func(path string) (string, error)
	wait    time.Duration

	mu     sync.Mutex
	places map[string]*place

	// niwa's list of workspaces: the readings begun, the newest whose answer
	// was taken, how many are under way, and the folder of each root in that
	// answer, by the spelling niwa gave, empty for one that wasn't known then.
	// ended is closed, and made anew, each time a reading ends.
	begun, taken, reading int
	listed                map[string]string
	ended                 chan struct{}
}

// place is what's known of one path.
type place struct {
	// folder is where the path last led, empty when it never resolved.
	folder string
	// look is the one under way. No other is sent while it is, so an older
	// answer can't arrive after a newer one, and a disk that hangs holds one.
	look *look
}

type look struct {
	began time.Time
	done  chan struct{}
	got   Settled // once done is closed
}

// New returns a Settler that remembers nothing yet.
func New() *Settler {
	return &Settler{resolve: fsread.Resolve, wait: Wait, places: map[string]*place{}, ended: make(chan struct{})}
}

// All settles each of paths, which are absolute, waiting Wait at most for the
// lot.
func (s *Settler) All(paths []string) []Settled {
	if s == nil {
		s = New()
	}
	looks := make([]*look, len(paths))
	for i, p := range paths {
		looks[i] = s.send(filepath.Clean(p))
	}
	out := make([]Settled, len(paths))
	for i, l := range looks {
		// A look sent for an earlier caller has had some of its time already.
		late := time.NewTimer(time.Until(l.began.Add(s.wait)))
		select {
		case <-l.done:
			out[i] = l.got
		case <-late.C:
			// Both may be ready, after a wait for another path.
			select {
			case <-l.done:
				out[i] = l.got
			default:
				out[i] = s.unanswered(filepath.Clean(paths[i]))
			}
		}
		late.Stop()
	}
	return out
}

// One settles one path, which is absolute.
func (s *Settler) One(path string) Settled { return s.All([]string{path})[0] }

// send is the look at path under way, or a new one.
func (s *Settler) send(path string) *look {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.places[path]
	if p == nil {
		p = &place{}
		s.places[path] = p
	}
	if p.look == nil {
		l := &look{began: time.Now(), done: make(chan struct{})}
		p.look = l
		go func() {
			folder, err := s.resolve(path)
			known := err == nil
			if err != nil {
				folder, known = s.unresolved(path)
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if err == nil {
				p.folder = folder
			}
			l.got = Settled{Folder: folder, Known: known, Err: err}
			p.look = nil
			close(l.done)
		}()
	}
	return p.look
}

// unanswered is path while the disk doesn't answer.
func (s *Settler) unanswered(path string) Settled {
	s.mu.Lock()
	defer s.mu.Unlock()
	if known := s.places[path].folder; known != "" {
		return Settled{Folder: known, Known: true, Err: ErrNoAnswer}
	}
	return Settled{Folder: path, Err: ErrNoAnswer}
}

// unresolved is the folder of a path that doesn't resolve now: where it led
// before, or where another spelling of it did, and whether there is one. niwa
// resolves such a path as far
// as it can, so it may name a workspace by a spelling bunki was never given.
func (s *Settler) unresolved(path string) (string, bool) {
	s.mu.Lock()
	led := map[string]string{}
	for spelling, p := range s.places {
		if p.folder != "" {
			led[spelling] = p.folder
		}
	}
	s.mu.Unlock()
	if folder := led[path]; folder != "" {
		return folder, true
	}
	partly := s.partly(path)
	for _, spelling := range slices.Sorted(maps.Keys(led)) {
		if spelling != led[spelling] && s.partly(spelling) == partly {
			return led[spelling], true
		}
	}
	return partly, false
}

// partly is path with the longest part of it that resolves resolved, and the
// rest as given.
func (s *Settler) partly(path string) string {
	for at, rest := path, ""; ; {
		if folder, err := s.resolve(at); err == nil {
			return filepath.Join(folder, rest)
		}
		above := filepath.Dir(at)
		if above == at {
			return path
		}
		at, rest = above, filepath.Join(filepath.Base(at), rest)
	}
}

// Reading is one reading of niwa's list of workspaces.
type Reading struct {
	s *Settler
	n int
}

// Read says that niwa is being asked for its workspaces. End has to follow.
func (s *Settler) Read() Reading {
	if s == nil {
		s = New()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.begun++
	s.reading++
	return Reading{s, s.begun}
}

// Listed settles the roots niwa listed, as it spelled them. A reading begun
// before one that was already taken doesn't change what niwa lists. Workspace
// gives no folder for a root bunki has never been able to resolve: a window sent
// on to the part of it that resolves would match nothing niwa names afterwards.
func (r Reading) Listed(roots []string) []Settled {
	got := r.s.All(roots)
	listed := make(map[string]string, len(roots))
	for i, root := range roots {
		folder := ""
		if got[i].Known {
			folder = got[i].Folder
		}
		listed[filepath.Clean(root)] = folder
	}
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if r.n > r.s.taken {
		r.s.taken, r.s.listed = r.n, listed
	}
	return got
}

// End says that the reading is over, whatever came of it.
func (r Reading) End() {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.reading--
	close(r.s.ended)
	r.s.ended = make(chan struct{})
}

// WorkspaceNow is Workspace without the wait: before niwa's first list it knows
// none.
func (s *Settler) WorkspaceNow(spelling string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listedAs(spelling)
}

// listedAs is what Workspace says of spelling by what's known now. The lock is
// held.
func (s *Settler) listedAs(spelling string) (string, bool) {
	root := filepath.Clean(spelling)
	folder, ok := s.listed[root]
	if ok && s.places[root].folder != "" {
		folder = s.places[root].folder
	}
	return folder, folder != ""
}

// Workspace is the folder of the workspace niwa lists under spelling, and
// whether it lists one whose folder is known. That may have been learned since
// niwa gave the list. Workspace looks at nothing on disk, so it can be asked
// about a path anyone gave. Before niwa's first list it waits for a reading
// under way.
func (s *Settler) Workspace(ctx context.Context, spelling string) (string, bool) {
	for {
		s.mu.Lock()
		folder, known := s.listedAs(spelling)
		wait, ended := s.taken == 0 && s.reading > 0, s.ended
		s.mu.Unlock()
		if !wait {
			return folder, known
		}
		select {
		case <-ended:
		case <-ctx.Done():
			return "", false
		}
	}
}
