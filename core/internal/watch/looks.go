package watch

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/marks"
)

// harness is the place that's the harness's folder. Every other one is a
// workspace, by its root.
const harness = ""

// folders are what's looked at in a workspace, each a folder whose entries
// change when niwa's answer could. The last one is for who started whom, the
// others for which sessions there are.
var folders = [...]string{".niwa/sessions", ".niwa-launch", ".niwa-launch/session-state", ".niwa-lineage"}

const lineageFolder = len(folders) - 1

// place is somewhere files are looked at by one goroutine at a time, since a
// look at a volume that doesn't answer can't be called back. The Loop's lock
// guards its fields, but for read, which only the look under way uses.
type place struct {
	// busy is set while a look is under way, out when it began, and late once
	// it has taken longer than limit.
	busy bool
	out  time.Time
	late bool

	// looked is set once a look has come back. seen and jobs are what the
	// last one found.
	looked bool
	seen   [len(folders)]fs.FileInfo
	jobs   map[string]job

	// read are the small files read so far, by path.
	read map[string]readFile
}

// readFile is what one field of a small file held when the file was as info
// says.
type readFile struct {
	info  fs.FileInfo
	field string
}

// job is a listed session's job state file: whether it's there, when it was
// written and the session's name in it.
type job struct {
	there   bool
	written time.Time
	name    string
}

// jobLook is a job state file to look at, and the name niwa gave the session.
type jobLook struct {
	session, path, name string
}

// same says whether two looks at a path found the same: nothing both times, or
// one file nobody has written to in between.
func same(a, b fs.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && os.SameFile(a, b)
}

// lookAll sends a look to every place that has none under way, and marks the
// ones whose look is late. The Loop's lock is held.
func (l *Loop) lookAll(now time.Time) {
	want := map[string]bool{}
	for _, w := range l.known.workspaces() {
		want[w.Root] = true
	}
	if l.HarnessHome != "" {
		want[harness] = true
	}
	for root, p := range l.places {
		// A look that hangs keeps its place, so that none is sent after it.
		if !want[root] && !p.busy {
			delete(l.places, root)
		}
	}
	late := false
	for root := range want {
		p := l.places[root]
		if p == nil {
			p = &place{read: map[string]readFile{}}
			l.places[root] = p
		}
		if p.busy {
			if !p.late && now.Sub(p.out) >= limit {
				p.late, late = true, true
			}
			continue
		}
		p.busy, p.out = true, now
		if root == harness {
			go l.lookHarness(p, l.jobLooks())
		} else {
			go l.lookWorkspace(p, root)
		}
	}
	if late {
		l.publish()
	}
}

// back notes that a look came back, and says whether it's the place's first.
// The Loop's lock is held.
func (l *Loop) back(p *place) (first bool) {
	first = !p.looked
	p.busy, p.looked = false, true
	if p.late {
		p.late = false
		l.publish()
	}
	return first
}

func (l *Loop) lookWorkspace(p *place, root string) {
	var got [len(folders)]fs.FileInfo
	for i, name := range folders {
		if info, err := l.look(filepath.Join(root, name)); err == nil && info.IsDir() {
			got[i] = info
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	was := p.seen
	p.seen = got
	first := l.back(p)
	for i, info := range got {
		if same(was[i], info) {
			continue
		}
		var written time.Time
		if info != nil {
			written = info.ModTime()
		}
		if i == lineageFolder {
			l.signLineage(root, first, written)
		} else if !first || !l.list.covers(written) {
			// On the first look only a folder written since the last listing
			// began is news.
			l.list.signed = true
		}
	}
}

// recordName is the name of the harness's status record for a process, and
// jobFolder that of the folder a session's job state is in, as package marks
// has them.
var (
	recordName = regexp.MustCompile(`^[0-9]{1,10}\.json$`)
	jobFolder  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,63}$`)
)

// jobLooks are the listed sessions' job state files. The Loop's lock is held.
func (l *Loop) jobLooks() []jobLook {
	var out []jobLook
	for _, t := range l.known.tasks {
		dir := t.Session.ShortID
		if dir == "" && len(t.Session.SessionID) >= 8 {
			dir = t.Session.SessionID[:8]
		}
		if jobFolder.MatchString(dir) {
			out = append(out, jobLook{
				session: t.Session.SessionID,
				path:    filepath.Join(l.HarnessHome, "jobs", dir, "state.json"),
				name:    t.Session.CurrentName,
			})
		}
	}
	return out
}

func (l *Loop) lookHarness(p *place, looks []jobLook) {
	read := map[string]readFile{}
	records := map[string]time.Time{}
	dir := filepath.Join(l.HarnessHome, "sessions")
	if info, err := l.look(dir); err == nil && info.IsDir() {
		names, err := fsread.List(dir, ".json")
		if err != nil || len(names) > marks.MaxRecords {
			names = nil
		}
		for _, name := range names {
			if !recordName.MatchString(name) {
				continue
			}
			if f, ok := l.readField(p, read, filepath.Join(dir, name), "sessionId", marks.MaxRecordBytes); ok && f.field != "" {
				records[f.field] = f.info.ModTime()
			}
		}
	}
	jobs := map[string]job{}
	for _, look := range looks {
		var j job
		if f, ok := l.readField(p, read, look.path, "name", marks.MaxJobStateBytes); ok {
			j = job{there: true, written: f.info.ModTime(), name: f.field}
		}
		jobs[look.session] = j
	}
	p.read = read

	l.mu.Lock()
	defer l.mu.Unlock()
	was := p.jobs
	p.jobs = jobs
	l.back(p)
	for _, look := range looks {
		now := jobs[look.session]
		before, looked := was[look.session]
		switch {
		case !looked:
			if now.there && now.name != look.name && !l.list.covers(now.written) {
				l.list.signed = true
			}
		case now.there != before.there, now.there && now.name != before.name:
			l.list.signed = true
		}
	}
	for session := range records {
		// The harness writes a record again and again. When it first named
		// the session is what a listing has to be newer than.
		if first, ok := l.records[session]; ok {
			records[session] = first
		}
	}
	l.records = records
	l.checkRecords()
}

// readField is one text field of the small JSON file at path, read again only
// when a look finds the file changed. A file that can't be read or doesn't
// parse, as one being written may not, has the field it had before. ok is false
// when there's no such file.
func (l *Loop) readField(p *place, read map[string]readFile, path, field string, max int64) (f readFile, ok bool) {
	info, err := l.look(path)
	if err != nil || !info.Mode().IsRegular() {
		return readFile{}, false
	}
	f, seen := p.read[path]
	if !seen || !same(f.info, info) {
		f.info = info
		if data, err := fsread.ReadSmall(path, max); err == nil {
			var doc map[string]json.RawMessage
			if json.Unmarshal(data, &doc) == nil {
				var text string
				_ = json.Unmarshal(doc[field], &text)
				f.field = text
			}
		}
	}
	read[path] = f
	return f, true
}

// checkRecords has a listing run for each session the harness's records name
// that niwa's listing doesn't hold, once: a session started without niwa is in
// none. The Loop's lock is held.
func (l *Loop) checkRecords() {
	foreign := map[string]bool{}
	for session, written := range l.records {
		if _, listed := l.known.bySession[session]; listed {
			continue
		}
		last := l.list.last
		if l.foreign[session] || last != nil && last.reason == "" && written.Before(last.at) {
			foreign[session] = true
			continue
		}
		if !l.list.covers(written) {
			l.list.signed = true
		}
	}
	l.foreign = foreign
}
