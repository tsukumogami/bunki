package watch

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/marks"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// harness is the place that's the harness's folder. Every other one is a
// workspace, by its root, niwaPlace or kotoPlace.
const harness = ""

// niwaPlace is the place that's niwa's own configuration file, which names the
// workspaces.
const niwaPlace = "niwa"

// folders are what's looked at in a workspace, each a folder whose entries
// change when niwa's answer could. The last one is for who started whom, the
// others for which sessions there are.
var folders = [...]string{".niwa/sessions", ".niwa/watch", ".niwa-launch", ".niwa-launch/session-state", ".niwa-lineage"}

const lineageFolder = len(folders) - 1

// workspaceConfig is the file that makes a folder a workspace. It goes with the
// folder.
const workspaceConfig = ".niwa/workspace.toml"

// place is somewhere files are looked at by one goroutine at a time, since a
// look at a volume that doesn't answer can't be called back. The Loop's lock
// guards its fields, but for read, tags and lulls, which only the look under
// way uses. That look also reads looked without the lock, as only looks write it.
type place struct {
	// busy is set while a look is under way, out when it began, and late once
	// it has taken longer than limit.
	busy bool
	out  time.Time
	late bool

	// skipped is set when the harness's folder was due a look and one was out. When
	// that was only a look for stops, it's made as soon as that one comes back.
	skipped bool

	// looked is set once a look has come back. seen, config and jobs are what
	// the last one found, config the workspace's configuration or niwa's own.
	looked bool
	seen   [len(folders)]fs.FileInfo
	config fs.FileInfo
	jobs   map[string]job

	// failed is since when the harness's records can't be read, and why.
	failed since

	// read are the small files read so far, by path, and tags the question
	// tags, by session.
	read map[string]readFile
	tags map[string]readTags

	// lulls are since when each listed session's record has shown no wait.
	lulls map[string]lull
}

// readFile is a small JSON file as last read whole, and one text field of it.
type readFile struct {
	info  fs.FileInfo // nil when no look at the file has worked
	data  []byte
	field string

	// err is why the file can't be looked at, read or parsed, once two looks in a row
	// found it so. torn is set from the first of them. With neither data nor
	// err, the file is new and has been read only half written.
	err  error
	torn bool

	// again has the next look read the file whether or not it looks changed.
	again bool
}

// justWritten is how long after a file was written it's read at each look. A
// write in the same instant as the one before can leave the same size and time.
const justWritten = 2 * time.Second

// job is a listed session's job state file: whether it's there, when it was
// written, the session's name in it, and all it holds.
type job struct {
	there   bool
	written time.Time
	name    string
	data    []byte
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
	if l.HarnessHome != "" || l.Status != nil {
		want[harness] = true
	}
	if l.NiwaConfig != "" {
		want[niwaPlace] = true
	}
	if len(l.koto.stops)+len(l.koto.raisers) > 0 {
		want[kotoPlace] = true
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
			if root == harness && l.Status != nil {
				p.skipped = true
				go l.refresh()
			}
			continue
		}
		p.busy, p.out, p.skipped = true, now, false
		switch root {
		case harness:
			go l.lookHarness(p, l.known.tasks, l.jobLooks())
		case niwaPlace:
			go l.lookNiwa(p, l.NiwaConfig)
		case kotoPlace:
			go l.lookKoto(p, l.kotoLooks(), l.raiserLooks(), l.koto.Koto, l.wantsProgram())
		default:
			go l.lookWorkspace(p, root)
		}
	}
	if late {
		l.publish()
	}
}

// back notes that a look came back, and says whether it's the place's first and
// whether it was late, which has to be published. The Loop's lock is held.
func (l *Loop) back(p *place) (first, late bool) {
	first, late = !p.looked, p.late
	p.busy, p.looked, p.late = false, true, false
	return first, late
}

func (l *Loop) lookWorkspace(p *place, root string) {
	var got [len(folders)]fs.FileInfo
	for i, name := range folders {
		if info, err := l.look(filepath.Join(root, name)); err == nil && info.IsDir() {
			got[i] = info
		}
	}
	config, moved := l.lookConfig(p, filepath.Join(root, workspaceConfig))
	l.mu.Lock()
	defer l.mu.Unlock()
	was := p.seen
	p.seen = got
	first, late := l.back(p)
	if late {
		l.publish()
	}
	l.signConfig(p, first, config, moved)
	if first && config != nil && l.known.absent(root) {
		// It came between niwa's listing and this look, as when its disk was put
		// in, which gives its files no new time.
		l.list.signed = true
	}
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

// lookNiwa looks at niwa's own configuration.
func (l *Loop) lookNiwa(p *place, path string) {
	config, moved := l.lookConfig(p, path)
	l.mu.Lock()
	defer l.mu.Unlock()
	first, _ := l.back(p)
	l.signConfig(p, first, config, moved)
}

// lookConfig looks at a configuration file, nil when there's none. It follows a
// link, as niwa does, so that a change to the file it leads to is seen. What's in
// the file is never read.
//
// On a place's first look, moved is the latest time at which the file can have
// come or gone, which its own time doesn't tell: that's when the folder it's in
// last changed, or the nearest one there is.
func (l *Loop) lookConfig(p *place, path string) (config fs.FileInfo, moved time.Time) {
	info, err := l.look(path)
	if err == nil && info.Mode()&fs.ModeSymlink != 0 {
		info, err = fsread.Stat(path)
	}
	if err == nil && !info.IsDir() {
		config, moved = info, info.ModTime()
	}
	if p.looked {
		return config, moved
	}
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if info, err := l.look(dir); err == nil {
			if info.ModTime().After(moved) {
				moved = info.ModTime()
			}
			return config, moved
		}
		if dir == filepath.Dir(dir) {
			return config, moved
		}
	}
}

// signConfig has the sessions listed when a look at p's configuration file
// found another than the one before. The Loop's lock is held.
func (l *Loop) signConfig(p *place, first bool, config fs.FileInfo, moved time.Time) {
	was := p.config
	p.config = config
	if first && !l.list.covers(moved) || !first && !same(was, config) {
		l.list.signed = true
	}
}

// recordName is the name of the harness's status record for a process, as
// package marks has it.
var recordName = regexp.MustCompile(`^[0-9]{1,10}\.json$`)

// jobLooks are the listed sessions' job state files. The Loop's lock is held.
func (l *Loop) jobLooks() []jobLook {
	var out []jobLook
	if l.HarnessHome == "" {
		return nil
	}
	for _, t := range l.known.tasks {
		if dir, ok := marks.JobDir(t); ok {
			out = append(out, jobLook{
				session: t.Session.SessionID,
				path:    filepath.Join(l.HarnessHome, "jobs", dir, "state.json"),
				name:    t.Session.CurrentName,
			})
		}
	}
	return out
}

// lookHarness looks at the harness's records and at the job states looks, and
// marks the sessions by them. ts are the sessions listed as it began.
func (l *Loop) lookHarness(p *place, ts []tasks.Task, looks []jobLook) {
	// The marker tells an older look from a newer one by this, so it keeps the
	// machine's own clock, which l.now drops.
	at := l.cfg.Now()
	read := map[string]readFile{}
	k := harnessLook{recs: marks.Records{At: at}, sessions: map[string]string{}}
	k.recs.Status, k.recs.Err = l.readRecords(p, read)
	// After the read, as the marker's own has it: a session can go idle while a
	// slow look is out, and mustn't count as idle since the look began.
	k.now = l.cfg.Now()
	says := sayings(read)
	records := map[string]time.Time{}
	for _, f := range read {
		if f.info == nil {
			continue
		}
		if written := f.info.ModTime(); f.field != "" && written.After(records[f.field]) {
			records[f.field] = written
		}
	}
	var marked []marks.Marked
	if l.Status != nil {
		for _, t := range ts {
			k.sessions[t.Entry.ID] = t.Session.SessionID
		}
		// The request table gets its readings from this call, ahead of the
		// job states and transcripts, which can be slow.
		first := k.recs
		first.HandOn = l.handOn(p, k.now)
		marked = l.Status.Mark(ts, first, k.now)
	}
	jobs := map[string]job{}
	for _, look := range looks {
		var j job
		if f, ok := l.readFile(p, read, look.path, "name", marks.MaxJobStateBytes); ok && f.info != nil {
			j = job{there: true, written: f.info.ModTime(), name: f.field, data: f.data}
		}
		jobs[look.session] = j
	}
	p.read = read
	var statuses map[string]status
	var own Own
	if l.Status != nil {
		k.recs.Sessions = l.readSessions(p, ts, marked, jobs, k.now)
		l.gathering.Lock()
		defer l.gathering.Unlock()
		statuses, own = l.gather(k)
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	was := p.jobs
	p.jobs = jobs
	l.lastLook, l.statuses, l.own = k, statuses, own
	l.followStops()
	l.koto.said = says
	if l.Talks != nil {
		l.talks.changed = statusChanges(k.recs.Status)
	}
	failed := p.failed
	p.failed = since{}
	if err := k.recs.Err; err != nil && !errors.Is(err, fs.ErrNotExist) {
		p.failed = since{p.out, "the sessions' records can't be read: " + err.Error()}
		if failed.reason != "" {
			p.failed.at = failed.at
		}
	}
	if _, late := l.back(p); late || l.Status != nil {
		l.publish()
	}
	l.startHeld()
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
	if k.recs.Err == nil || errors.Is(k.recs.Err, fs.ErrNotExist) {
		l.signEnds(records, jobs)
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

// readFile is the small JSON file at path with one of its text fields, read
// again only when a look finds the file changed, or it was written just before
// the last read. One that can't be looked at or read, or doesn't parse, as one
// being written may not, is as it was for one look, and is read again at the
// next. Then it has an error and no data, but the field it had. ok is false when
// there's no such file.
func (l *Loop) readFile(p *place, read map[string]readFile, path, field string, max int64) (f readFile, ok bool) {
	info, err := l.look(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !info.Mode().IsRegular() {
		return readFile{}, false
	}
	f = p.read[path]
	if err != nil || f.again || !same(f.info, info) {
		var data []byte
		if err == nil {
			f.info = info
			data, err = fsread.ReadSmall(path, max)
		}
		if errors.Is(err, fs.ErrNotExist) {
			return readFile{}, false
		}
		var doc map[string]json.RawMessage
		if err == nil {
			err = json.Unmarshal(data, &doc)
		}
		switch {
		case err == nil:
			var text string
			_ = json.Unmarshal(doc[field], &text)
			f.data, f.field, f.err = data, text, nil
		case f.torn || !p.looked:
			// Nothing was known before the first look, so it can't stand.
			f.data, f.err = nil, err
		}
		f.torn = err != nil
		f.again = f.torn || l.now().Sub(f.info.ModTime()) < justWritten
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
		if l.foreign[session] || last != nil && last.reason == "" && last.knows(written) {
			foreign[session] = true
			continue
		}
		if !l.list.covers(written) {
			l.list.signed = true
		}
	}
	l.foreign = foreign
}
