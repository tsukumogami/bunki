package fixture

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// This file writes the files bunki-core can watch to learn that something
// about a session changed, each by a call of its own, so a test can change
// one and time what follows. Create writes none of them but the harness's
// status and conversation records.
//
// A write replaces its file through a rename, as niwa, koto and the harness
// do, except that a koto session's log and a conversation record are
// appended to.
//
// The koto store is laid out as koto 0.61.1 wrote the one recorded in
// testdata/koto/store, which TestKotoStoreMatchesTheRecording holds it to.
// niwa's files and the harness's job state follow what those programs write
// today, with no recording to hold them to.

// Signed is a session whose signs a test writes: the fixture's own
// (Layout.Signed) or another, whose Layout is the fixture's with Instance set
// to that session's own folder.
type Signed struct {
	Layout
	ID  string // the harness's id of the session
	PID int    // its live process
}

// Signed is the fixture's own session.
func (l Layout) Signed() Signed {
	return Signed{Layout: l, ID: SessionID, PID: FixturePID}
}

// signTime is how koto and the harness write a time.
func signTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// put writes data to path whole, making its folder.
func put(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// putJSON writes v to path as put does.
func putJSON(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return put(path, data)
}

// appendLine adds v to the file at path as one JSON line.
func appendLine(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	return errors.Join(err, f.Close())
}

// The harness's records.

// StatusPath is the session's status record.
func (s Signed) StatusPath() string { return s.processRecordPath(s.PID) }

// JobPath is the session's job state.
func (s Signed) JobPath() string {
	return filepath.Join(s.ClaudeHome, "jobs", s.ID[:8], "state.json")
}

// ConversationPath is the session's conversation record.
func (s Signed) ConversationPath() string {
	return transcript.RecordPath(s.ClaudeHome, s.Instance, s.ID)
}

// SetStatus writes the session's status record, its status having changed
// at: busy, idle, waiting (for waitingFor) or shell.
func (s Signed) SetStatus(status string, waitingFor any, at time.Time) error {
	rec := processRecord(s.PID, s.ID, status, waitingFor)
	rec["statusUpdatedAt"] = at.UnixMilli()
	return putJSON(s.StatusPath(), rec)
}

// Job is what a session's job state says. Kinds holds one kind for each
// piece of work in flight, such as local_agent or session_cron.
type Job struct {
	Name, State, Tempo string
	Kinds              []string
}

// SetJob writes the session's job state.
func (s Signed) SetJob(j Job) error {
	kinds := append([]string{}, j.Kinds...)
	return putJSON(s.JobPath(), map[string]any{
		"sessionId": s.ID,
		"name":      j.Name,
		"state":     j.State,
		"tempo":     j.Tempo,
		"inFlight":  map[string]any{"tasks": len(kinds), "queued": 0, "kinds": kinds},
	})
}

// line adds one line to the session's conversation record, with the fields
// every line of one carries. The first line makes the record.
func (s Signed) line(kind string, fields map[string]any) error {
	info, err := os.Stat(s.ConversationPath())
	if errors.Is(err, fs.ErrNotExist) {
		if err = put(s.ConversationPath(), nil); err == nil {
			info, err = os.Stat(s.ConversationPath())
		}
	}
	if err != nil {
		return err
	}
	rec := map[string]any{
		"type": kind,
		// The record's size makes the id one no other line of it has.
		"uuid":        fmt.Sprintf("c0000000-0000-4000-8000-%012d", info.Size()),
		"parentUuid":  nil,
		"sessionId":   s.ID,
		"timestamp":   signTime(time.Now()),
		"isSidechain": false,
	}
	for k, v := range fields {
		rec[k] = v
	}
	return appendLine(s.ConversationPath(), rec)
}

// Say adds an assistant message to the session's conversation record.
func (s Signed) Say(text string) error {
	return s.assistant(map[string]any{"type": "text", "text": text})
}

func (s Signed) assistant(content map[string]any) error {
	return s.line("assistant", map[string]any{"message": map[string]any{"role": "assistant", "content": []any{content}}})
}

// StartTurn has the person type text and the session work on it.
func (s Signed) StartTurn(text string) error {
	if err := s.line("user", map[string]any{
		"origin":  map[string]any{"kind": "human"},
		"message": map[string]any{"role": "user", "content": text},
	}); err != nil {
		return err
	}
	return s.SetStatus("busy", nil, time.Now())
}

// TurnEndLine says when the line the harness ends a turn with reaches the
// conversation record: right after the status record reads idle, After that
// long, or Never, as when a person interrupts a turn.
type TurnEndLine struct {
	Never bool
	After time.Duration
}

// Stop is a stop of a session. At is when its status record changed.
type Stop struct {
	At time.Time

	quit   chan struct{}
	cancel sync.Once
	done   chan struct{}
	lineAt time.Time
	err    error
}

// Wait waits until the stop's turn-end line is written and returns when it
// was, or the zero time for a stop without one.
func (s *Stop) Wait() (time.Time, error) {
	<-s.done
	return s.lineAt, s.err
}

// Cancel keeps a turn-end line that isn't written yet from being written. A
// test that doesn't Wait for a late line cancels it, so nothing is written
// after the test.
func (s *Stop) Cancel() {
	s.cancel.Do(func() { close(s.quit) })
	<-s.done
}

// stopped is a stop that writes no turn-end line.
func stopped(at time.Time) *Stop {
	s := &Stop{At: at, quit: make(chan struct{}), done: make(chan struct{})}
	close(s.done)
	return s
}

// StopAtTurnEnd ends the session's turn: an answer, an idle status record,
// and the turn-end line when line says. EndTurn writes the line first and the
// status after it.
func (s Signed) StopAtTurnEnd(line TurnEndLine) (*Stop, error) {
	if err := s.Say("That's done."); err != nil {
		return nil, err
	}
	return s.idle(line)
}

func (s Signed) idle(line TurnEndLine) (*Stop, error) {
	at := time.Now()
	if err := s.SetStatus("idle", nil, at); err != nil {
		return nil, err
	}
	if line.Never {
		return stopped(at), nil
	}
	st := &Stop{At: at, quit: make(chan struct{}), done: make(chan struct{})}
	end := func() {
		defer close(st.done)
		if st.err = s.line("system", map[string]any{"subtype": "turn_duration", "durationMs": 2100}); st.err == nil {
			st.lineAt = time.Now()
		}
	}
	if line.After <= 0 {
		end()
		return st, st.err
	}
	go func() {
		late := time.NewTimer(time.Until(at.Add(line.After)))
		defer late.Stop()
		select {
		case <-late.C:
			end()
		case <-st.quit:
			close(st.done)
		}
	}()
	return st, nil
}

// StopAtQuestion stops the session at a question the harness asks: the
// question dialog's call in the conversation, tagged with needs, the
// identities of the koto needs it asks about, and a status record waiting on
// input. The turn isn't over, so it writes no turn-end line.
func (s Signed) StopAtQuestion(needs ...string) (*Stop, error) {
	question := NeedQuestion
	for _, need := range needs {
		question += " [need " + need + "]"
	}
	return s.stopWaiting("input needed", map[string]any{
		"type": "tool_use", "id": "toolu_question", "name": "AskUserQuestion",
		"input": map[string]any{"questions": []any{map[string]any{
			"question": question, "header": "Report", "multiSelect": false,
			"options": []any{
				map[string]any{"label": "Ship", "description": "Send it now."},
				map[string]any{"label": "Hold", "description": "Wait."},
			},
		}}},
	})
}

// StopAtPermission stops the session at the harness's permission dialog for
// a Bash command. The turn isn't over, so it writes no turn-end line, and it
// runs no hook, so bunki-core holds no request for it.
func (s Signed) StopAtPermission(command string) (*Stop, error) {
	return s.stopWaiting("permission prompt", map[string]any{
		"type": "tool_use", "id": "toolu_permission", "name": "Bash",
		"input": map[string]any{"command": command, "description": "Run it"},
	})
}

func (s Signed) stopWaiting(waitingFor string, call map[string]any) (*Stop, error) {
	if err := s.assistant(call); err != nil {
		return nil, err
	}
	at := time.Now()
	if err := s.SetStatus("waiting", waitingFor, at); err != nil {
		return nil, err
	}
	return stopped(at), nil
}

// Need is the identity of the need StopAtKotoQuestion raises: the one
// NeedsRaisedBy gives its first need.
func (s Signed) Need() string { return AnchorName(s.ID, 1) + "/202612140001" }

// StopAtKotoQuestion ends the session's turn with a question of its own open
// in koto, and the session waiting on it: the wait in koto's store, the fake
// koto's answers to the reads of the session's needs and wait, and then what
// StopAtTurnEnd writes.
func (s Signed) StopAtKotoQuestion(line TurnEndLine) (*Stop, error) {
	anchor := AnchorName(s.ID, 1)
	if _, err := os.Lstat(s.SessionLog(anchor)); errors.Is(err, fs.ErrNotExist) {
		if err := s.OpenAnchor(s.ID, 1); err != nil {
			return nil, err
		}
	}
	if err := s.Say(NeedQuestion); err != nil {
		return nil, err
	}
	if err := SetNeedsAt(s.KotoDir, anchor, NeedsReply{Stdout: NeedsRaisedBy(anchor, anchor)}); err != nil {
		return nil, err
	}
	if err := SetWaitAt(s.KotoDir, s.ID, NeedsReply{Stdout: waitOnNeed(s.ID, anchor, s.Need(), time.Now())}); err != nil {
		return nil, err
	}
	if err := s.RecordWait(s.ID, anchor, NeedItem(s.Need())); err != nil {
		return nil, err
	}
	return s.idle(line)
}

// koto's store.

// KotoStore is the folder koto keeps its sessions in, under the home
// bunki-core gives koto.
func (l Layout) KotoStore() string { return filepath.Join(l.Home, ".koto", "sessions") }

// SessionLog is the log of the koto session name.
func (l Layout) SessionLog(name string) string {
	return filepath.Join(l.KotoStore(), name, "koto-"+name+".state.jsonl")
}

// ContextFile is the file of one of the koto session name's context keys.
func (l Layout) ContextFile(name, key string) string {
	return filepath.Join(l.KotoStore(), name, "ctx", filepath.FromSlash(key))
}

// The context keys a session's wait and mode are kept under: the wait's on
// the first anchor of its family, the mode's on the newest.
const (
	PointerKey = "koto/wait/pointer"
	ModeKey    = "koto/anchor/mode"
)

// AnchorName is the n-th anchor, from 1, of the family koto keeps for the
// harness session id.
func AnchorName(id string, n int) string {
	if n <= 1 {
		return "anchor-" + id
	}
	return fmt.Sprintf("anchor-%s-s%d", id, n)
}

// kotoSessionID is the id koto would have given the session name, a made-up
// one that's the same each time.
func kotoSessionID(name string) string {
	h := sha256.Sum256([]byte(name))
	return fmt.Sprintf("%x-%x-4%s-8%s-%x", h[:4], h[4:6], hex.EncodeToString(h[6:8])[1:], hex.EncodeToString(h[8:10])[1:], h[10:16])
}

// anchorTemplate is the compiled template koto keeps in each anchor's
// folder, under anchorTemplateHash. Only its shape is koto's.
const (
	anchorTemplateHash = "11b2843f76eaf80bf2712c8eb86841daeb48147b8cad11ddf55287e819104c3b"
	anchorTemplate     = `{"format_version":1,"name":"koto-anchor","version":"1.0","description":"An anchor.","initial_state":"open","states":{"open":{"directive":"Nothing ticks it."}}}`
)

// openKoto makes the folder of a koto session: its log, holding header and
// then events, and the files koto puts beside it.
func (l Layout) openKoto(name string, header map[string]any, events ...kotoEvent) error {
	log := l.SessionLog(name)
	if _, err := os.Lstat(log); err == nil {
		return fmt.Errorf("koto session %s is there already", name)
	}
	head := map[string]any{
		"schema_version": 1,
		"workflow":       name,
		"created_at":     signTime(time.Now()),
		"execution_dir":  l.Instance,
		"session_id":     kotoSessionID(name),
		"origin":         map[string]any{"anchor": l.Instance, "store": map[string]any{"kind": "local", "base": l.KotoStore()}},
		"dispatch_epoch": 0,
	}
	for k, v := range header {
		head[k] = v
	}
	if err := putJSON(filepath.Join(filepath.Dir(log), "run-journal.json"), map[string]any{"run_id": head["session_id"], "driver": nil}); err != nil {
		return err
	}
	for _, lock := range []string{
		filepath.Join(filepath.Dir(log), "append.lock"),
		filepath.Join(filepath.Dir(log), "tick.lock"),
		l.ContextFile(name, "manifest.lock"),
	} {
		if err := put(lock, nil); err != nil {
			return err
		}
	}
	line, err := json.Marshal(head)
	if err != nil {
		return err
	}
	if err := put(log, append(line, '\n')); err != nil {
		return err
	}
	for _, e := range events {
		if _, err := l.AppendLog(name, e.kind, e.payload); err != nil {
			return err
		}
	}
	return nil
}

// kotoEvent is one line of a koto session's log.
type kotoEvent struct {
	kind    string
	payload map[string]any
}

// AppendLog adds an event of kind to the log of the koto session name, as
// koto does for everything that happens in it, and returns the event's
// number.
func (l Layout) AppendLog(name, kind string, payload map[string]any) (int, error) {
	log, err := os.ReadFile(l.SessionLog(name))
	if err != nil {
		return 0, err
	}
	// The log's first line is its header, so the lines there now number the
	// next event.
	seq := bytes.Count(log, []byte("\n"))
	return seq, appendLine(l.SessionLog(name), map[string]any{
		"seq": seq, "timestamp": signTime(time.Now()), "type": kind, "payload": payload,
	})
}

// setKey writes a context key of the koto session name as koto does: the
// key's file and lock, its entry in the manifest and an event in the log.
func (l Layout) setKey(name, key string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := put(l.ContextFile(name, key+".lock"), nil); err != nil {
		return err
	}
	if err := put(l.ContextFile(name, key), data); err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	manifest := struct {
		Keys map[string]any `json:"keys"`
	}{map[string]any{}}
	path := l.ContextFile(name, "manifest.json")
	if held, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(held, &manifest); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	manifest.Keys[key] = map[string]any{"created_at": signTime(time.Now()), "size": len(data), "hash": hash, "writer": "koto"}
	if err := putJSON(path, manifest); err != nil {
		return err
	}
	_, err = l.AppendLog(name, "context_added", map[string]any{"key": key, "hash": hash, "size": len(data), "writer": "koto"})
	return err
}

// OpenAnchor writes the n-th anchor of the harness session id, as koto opens
// the first when the session starts and the next when it starts again after
// it was seen to end. It writes nothing of the family's other anchors.
func (l Layout) OpenAnchor(id string, n int) error {
	name, before := AnchorName(id, n), AnchorName(id, n-1)
	started := map[string]any{
		"source": "startup", "harness_session": id, "opened": "new", "workspace": l.Instance,
		"origin": map[string]any{"state": "none"},
	}
	if n > 1 {
		started["source"], started["opened"] = "resume", "successor"
		started["predecessor"], started["reason"] = before, "closed"
	}
	if err := l.openKoto(name,
		map[string]any{"template_hash": anchorTemplateHash, "template_name": "koto-anchor", "kind": "anchor", "holds_recorded": true},
		kotoEvent{"workflow_initialized", map[string]any{"template_path": anchorTemplateHash + ".json", "variables": map[string]any{}, "machine": "fixture"}},
		kotoEvent{"transitioned", map[string]any{"from": nil, "to": "open", "condition_type": "auto"}},
		kotoEvent{"anchor_started", started},
	); err != nil {
		return err
	}
	folder := filepath.Dir(l.SessionLog(name))
	if err := put(filepath.Join(folder, anchorTemplateHash+".json"), []byte(anchorTemplate)); err != nil {
		return err
	}
	if n <= 1 {
		// The lock on opening an anchor is the whole family's.
		if err := put(filepath.Join(folder, ".anchor-open.lock"), nil); err != nil {
			return err
		}
	} else {
		link := l.kotoLink(before)
		link["via"] = "anchor"
		if err := l.setKey(name, "koto/links/dispatched-by/"+before, link); err != nil {
			return err
		}
	}
	return l.setKey(name, "koto/anchor/observed", map[string]any{"v": 1, "key": fmt.Sprintf("key-%d", n), "at": signTime(time.Now())})
}

// kotoLink is what koto writes about the session name in another session's
// link to it.
func (l Layout) kotoLink(name string) map[string]any {
	return map[string]any{"v": 1, "session": name, "session_id": kotoSessionID(name), "workspace": l.Instance, "at": signTime(time.Now())}
}

// OpenWorkflow writes a koto session of a workflow, name, that the harness
// session id opened and has given its first evidence. The session's first
// anchor must be open.
func (l Layout) OpenWorkflow(id, name string) error {
	anchor, hash := AnchorName(id, 1), strings.Repeat("0a", sha256.Size)
	if err := l.openKoto(name,
		map[string]any{
			"template_hash": hash, "template_name": name, "template_source_dir": l.Home, "template_source_file": name + ".md",
			"command_environment": map[string]any{"path": "/usr/bin:/bin", "home": l.Home, "pass": []string{"LANG"}},
		},
		kotoEvent{"workflow_initialized", map[string]any{"template_path": filepath.Join(l.Home, ".koto", "cache", hash+".json"), "variables": map[string]any{}, "machine": "fixture"}},
		kotoEvent{"transitioned", map[string]any{"from": nil, "to": "draft", "condition_type": "auto"}},
		kotoEvent{"intent_updated", map[string]any{"intent": "Checks a made-up report."}},
	); err != nil {
		return err
	}
	if err := l.setKey(name, "koto/links/held-by/"+anchor, l.kotoLink(anchor)); err != nil {
		return err
	}
	hold := map[string]any{"v": 1, "holder_session_id": kotoSessionID(name), "at": signTime(time.Now())}
	if err := putJSON(l.ContextFile(anchor, "koto/holds/"+name), hold); err != nil {
		return err
	}
	fields := map[string]any{"status": "ready"}
	for _, e := range []kotoEvent{
		{"evidence_submitted", map[string]any{"state": "draft", "fields": fields, "submitter_cwd": l.Instance, "exported_fields": fields}},
		{"transitioned", map[string]any{"from": "draft", "to": "check", "condition_type": "auto"}},
		{"instructions_delivered", map[string]any{"state": "check", "details_included": false}},
	} {
		if _, err := l.AppendLog(name, e.kind, e.payload); err != nil {
			return err
		}
	}
	return nil
}

// kotoWaitID is the id of every wait the fixture records.
const kotoWaitID = "w-000000000001"

// NeedItem is a wait's item for the open need identity.
func NeedItem(identity string) map[string]any {
	return map[string]any{"kind": "need", "needs": []string{identity}}
}

// RecordWait records in koto's store that the harness session id waits on
// items, declared from the koto session name: an event in name's log, and the
// pointer to it on the first anchor of id. What a wait read answers is
// SetWaitAt's.
func (l Layout) RecordWait(id, name string, items ...map[string]any) error {
	seq, err := l.AppendLog(name, "wait_recorded", map[string]any{
		"wait_id": kotoWaitID, "source": "declared", "items": items, "harness_session": id, "activity_hook": "seen",
	})
	if err != nil {
		return err
	}
	return l.setKey(AnchorName(id, 1), PointerKey, map[string]any{"v": 1, "session": name, "seq": seq})
}

// waitOnNeed is koto's v1 wait read of the harness session id, stopped on
// need, its wait recorded in the koto session name at.
func waitOnNeed(id, name, need string, at time.Time) string {
	doc, _ := json.Marshal(map[string]any{
		"v": 1, "session": name, "armed": true, "reason": "koto",
		"wait": map[string]any{
			"id": kotoWaitID, "source": "declared", "recorded_at": signTime(at), "harness_session": id, "activity_hook": "seen",
			"items":    []any{map[string]any{"kind": "need", "needs": []string{need}, "met": false}},
			"ended_at": nil, "ended_reason": nil,
		},
		"needs": []any{map[string]any{"identity": need, "need_kind": "ask", "blocking": true, "dialog_tag": "[need " + need + "]"}},
	})
	return string(doc)
}

// ModeRecord is a session's mode as koto keeps it. Origin is launch, or hand
// for one a person set.
type ModeRecord struct {
	Mode   string `json:"mode"`
	Origin string `json:"origin"`
	SetBy  string `json:"set_by"`
	Label  string `json:"label"`
	SetAt  string `json:"set_at"`
}

// ModeLease is one holder's lease on a session, as koto keeps it.
type ModeLease struct {
	Holder    string `json:"holder"`
	Kind      string `json:"kind"`
	ExpiresAt string `json:"expires_at"`
}

// KotoMode is what koto knows of a session's mode: its record, when it has
// one, and the leases on it.
type KotoMode struct {
	Record *ModeRecord
	Leases []ModeLease
}

// LaunchedAuto is the record bunki's own launch leaves, set at.
func LaunchedAuto(at time.Time) *ModeRecord {
	return &ModeRecord{Mode: "auto", Origin: "launch", SetBy: "person", Label: "dispatch", SetAt: signTime(at)}
}

// LeaseUntil is a program's lease that ends at.
func LeaseUntil(holder string, at time.Time) ModeLease {
	return ModeLease{Holder: holder, Kind: "program", ExpiresAt: signTime(at)}
}

// Answer is koto's v1 answer about the harness session id in mode m, given
// alike by a read, a lease and a launch. The fake koto puts the time it
// answers in read_at.
func (m KotoMode) Answer(id string) string {
	interactive, because := true, "no-record"
	switch {
	case m.Record != nil && m.Record.Origin == "hand":
		interactive, because = m.Record.Mode == "interactive", "hand"
	case len(m.Leases) > 0:
		because = "lease"
	case m.Record != nil:
		interactive, because = false, "record"
	}
	doc, _ := json.Marshal(map[string]any{
		"v": 1, "runner_id": id, "anchored": true, "source": "koto", "read_at": "",
		"interactive": interactive, "because": because, "record": m.Record, "leases": append([]ModeLease{}, m.Leases...),
		"ended": nil, "agent_switch": nil, "activity": nil,
	})
	return string(doc)
}

// WriteKotoMode writes m on the n-th anchor of the harness session id. koto
// writes this key bare: no lock, no manifest entry and no event.
func (l Layout) WriteKotoMode(id string, n int, m KotoMode) error {
	file := map[string]any{"v": 1}
	if m.Record != nil {
		file["record"] = m.Record
	}
	if len(m.Leases) > 0 {
		file["leases"] = m.Leases
	}
	return putJSON(l.ContextFile(AnchorName(id, n), ModeKey), file)
}

// SetKotoMode is WriteKotoMode, with the fake koto answering in the same
// mode from now on: a read of id, and every lease, release and launch,
// whichever session each names. The file comes last, so a read it sets off
// gets the new answer.
func (l Layout) SetKotoMode(id string, n int, m KotoMode) error {
	answer := NeedsReply{Stdout: m.Answer(id)}
	if err := SetModeAt(l.KotoDir, id, answer); err != nil {
		return err
	}
	if err := SetLease(l.KotoDir, answer); err != nil {
		return err
	}
	if err := SetLaunch(l.KotoDir, answer); err != nil {
		return err
	}
	return l.WriteKotoMode(id, n, m)
}

// niwa's workspace state. A lineage record is WriteLineage's.

// MappingPath is niwa's record of the session in its workspace.
func (s Signed) MappingPath() string {
	return filepath.Join(s.Workspace, ".niwa", "sessions", s.ID+".json")
}

// LaunchPath is niwa's record of the start named dispatchID.
func (s Signed) LaunchPath(dispatchID string) string {
	return filepath.Join(s.Workspace, ".niwa-launch", dispatchID+".json")
}

// SessionStatePath is niwa's record of the session's own state.
func (s Signed) SessionStatePath() string {
	return filepath.Join(s.Workspace, ".niwa-launch", "session-state", s.ID+".json")
}

// WriteMapping writes the session's record, named label, as niwa does when a
// session starts.
func (s Signed) WriteMapping(label string) error {
	return putJSON(s.MappingPath(), map[string]any{
		"session_id": s.ID, "instance_name": filepath.Base(s.Instance), "instance_path": s.Instance,
		"transcript_path": s.ConversationPath(), "created": "2026-11-30T10:00:00Z", "ephemeral": false,
		"handle": "", "label": label, "origin": "dispatch", "keep_alive": false, "accepts_session_messages": false,
		"parent_session_id": "", "dispatch_profile": "", "on_reap_failures": "",
	})
}

// WriteLaunch writes the record of the start that made the session, named
// name.
func (s Signed) WriteLaunch(dispatchID, name string) error {
	return putJSON(s.LaunchPath(dispatchID), map[string]any{
		"schema": "niwa.launch/v1", "dispatch_id": dispatchID, "session_id": s.ID, "agent": "claude",
		"instance_name": filepath.Base(s.Instance), "session_name": name, "dispatch_mode": "interactive",
		"written_at": "2026-11-30T10:00:00Z",
	})
}

// WriteSessionState writes the mode a person gave the session through niwa:
// interactive or auto.
func (s Signed) WriteSessionState(mode string, at time.Time) error {
	return putJSON(s.SessionStatePath(), map[string]any{
		"schema": "niwa.session-state/v1", "session_id": s.ID,
		"mode": map[string]any{"value": mode, "set_by": "person", "via": "outside", "set_at": signTime(at)},
	})
}

// The fakes' runs.

// The kinds of run the fakes log, and their trouble is set by. EveryRun sets
// it for each run whose own kind has none. RunSteps is any session listing,
// so a steps read that koto refuses --steps to counts as two.
const (
	RunListing    = "listing"
	RunProbe      = "probe"
	RunLineage    = "lineage"
	RunWorkspaces = "workspaces"
	RunMake       = "make"
	RunRetry      = "retry"
	RunDispatch   = "dispatch"
	RunRetask     = "retask"
	RunCleanup    = "cleanup"

	RunSteps   = "steps"
	RunNeeds   = "needs"
	RunContent = "content"
	RunHistory = "history"
	RunAnswer  = "answer"
	RunWait    = "wait"
	RunMode    = "mode"
	RunLease   = "lease"
	RunRelease = "release"
	RunLaunch  = "launch"

	EveryRun = "all"
)

// niwaRuns and kotoRuns are the kinds each fake runs.
var (
	niwaRuns = []string{RunListing, RunProbe, RunLineage, RunWorkspaces, RunMake, RunRetry, RunDispatch, RunRetask, RunCleanup}
	kotoRuns = []string{RunSteps, RunNeeds, RunContent, RunHistory, RunAnswer, RunWait, RunMode, RunLease, RunRelease, RunLaunch}
)

// Trouble is what a fake does in place of answering at once. The answers set
// for it stay as they are, and stand again once the trouble is taken away
// with the zero Trouble. A run reads its answer after a hang or a late wait,
// so an answer set meanwhile is the one it prints: a test that wants a run to
// come back with old data sets the new answer once the run has ended.
type Trouble struct {
	// Hang has the run answer nothing until its trouble changes. It then
	// does what it says by that time.
	Hang bool `json:"hang"`
	// Late has the run wait this long and then go on.
	Late time.Duration `json:"late"`
	// Fail has the run print nothing on standard output and exit 1.
	Fail bool `json:"fail"`
	// Unreadable has it print a document that's cut off, and exit 0.
	Unreadable bool `json:"unreadable"`
}

// TroubleNiwa gives the fake niwa t in each run of kind from now on, and
// leaves its other runs and the fake koto alone.
func (l Layout) TroubleNiwa(kind string, t Trouble) error {
	return setTrouble(l.NiwaDir, niwaRuns, kind, t)
}

// TroubleKoto is TroubleNiwa for the fake koto.
func (l Layout) TroubleKoto(kind string, t Trouble) error {
	return setTrouble(l.KotoDir, kotoRuns, kind, t)
}

func setTrouble(dir string, runs []string, kind string, t Trouble) error {
	if kind != EveryRun && !slices.Contains(runs, kind) {
		return fmt.Errorf("the fake in %s has no run of kind %q", filepath.Base(dir), kind)
	}
	path := filepath.Join(dir, "trouble", kind+".json")
	if t == (Trouble{}) {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return putJSON(path, t)
}

// NiwaRuns counts the fake niwa's runs so far by kind.
func (l Layout) NiwaRuns() (map[string]int, error) { return runsByKind(l.CallsLog()) }

// KotoRuns counts the fake koto's runs so far by kind.
func (l Layout) KotoRuns() (map[string]int, error) { return runsByKind(l.KotoLog()) }

func runsByKind(log string) (map[string]int, error) {
	calls, err := ReadCalls(log)
	if err != nil {
		return nil, err
	}
	runs := map[string]int{}
	for _, c := range calls {
		runs[c.Kind]++
	}
	return runs, nil
}
