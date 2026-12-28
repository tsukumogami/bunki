package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/makes"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/shown"
	"github.com/tsukumogami/bunki/core/internal/skills"
)

// Schemas of the documents the new-task box reads.
const (
	workspacesSchema = "bunki.workspaces/v1"
	runAsSchema      = "bunki.run-as/v1"
)

// The sentences the new-task box shows.
const (
	NiwaMissingSentence   = "bunki can't find niwa. " + niwaUpdate
	NiwaTooOldSentence    = "bunki needs niwa v" + niwarun.MinimumVersion + " or later. " + niwaUpdate
	NoWorkspaceSentence   = "niwa has no workspace on this machine yet."
	WorkspacesUnreadable  = "bunki couldn't read niwa's list of workspaces."
	NiwaNoAnswer          = "niwa didn't answer in time. Try again in a moment."
	AlreadyStarting       = "bunki is already starting a session."
	WorkspaceGoneSentence = "niwa doesn't list this workspace any more."
	StoppingSentence      = "bunki is stopping."
	// SkillUnavailableSentence refuses a skill start in a workspace whose
	// sessions don't load shirabe; the session would stop at once on an
	// unknown command.
	SkillUnavailableSentence = "This workspace doesn't enable shirabe, so its sessions can't run that skill. Start a plain request, or add shirabe to the workspace's configuration."
)

// niwaUpdate says how to get the niwa bunki needs, with the command the
// desktop app gives (INSTALL_COMMANDS in desktop/src/shared/toolcheck.ts).
const niwaUpdate = "To install or update it, run this in a terminal: curl -fsSL https://raw.githubusercontent.com/tsukumogami/niwa/main/install.sh | sh"

// NiwaUnknownSentence refuses a removal by a niwa whose version bunki can't
// read, which may be one that removes too much.
const NiwaUnknownSentence = "bunki can't read this niwa's version, so it won't remove a session with it. bunki needs niwa v" + niwarun.MinimumVersion + " or later. " + niwaUpdate

// The states of the workspaces document. Only StateReady offers starting a
// task.
const (
	StateReady        = "ready"
	StateNone         = "none"
	StateMissing      = "missing"
	StateTooOld       = "too-old"
	StateUnreadable   = "unreadable"
	plainRunAs        = "plain"
	plainRunAsLabel   = "Plain request"
	resultStarted     = "started"
	reasonStarting    = "already-starting"
	reasonNoWorkspace = "workspace-unknown"
	reasonStopping    = "stopping"
	reasonNoSkills    = "skill-unavailable"
	reasonNiwaUnknown = "version-unknown"
)

// maxStartBody bounds a start request's body.
const maxStartBody = niwarun.MaxPrompt + 4<<10

// Starter starts tasks through niwa. niwarun.Runner is the real one.
type Starter interface {
	Workspaces(ctx context.Context) ([]niwarun.Workspace, error)
	Dispatch(ctx context.Context, dir string, req niwarun.DispatchRequest) niwarun.StartAnswer
}

// VersionReader says whether niwa is there and new enough. Read returns the
// reading that holds now, which may take a version probe first, ReadFresh one
// taken after the call, and Doubt has the next Read take it again.
// niwarun.Versions is the real one.
type VersionReader interface {
	Read() niwarun.Version
	ReadFresh() niwarun.Version
	Doubt()
}

// Starting is what the server needs to start tasks: niwa, its version, read
// again when it may have changed, the harness home whose
// installed-plugins record lists the skills a task can run as, and the
// person's home directory.
type Starting struct {
	Niwa        Starter
	Version     VersionReader
	HarnessHome string
	// Home is the person's home directory, the default parent of a new
	// workspace's folder when niwa lists no workspace to take one from.
	Home string
	// NiwaConfig is niwa's own configuration, whose changes have the sessions
	// listed again. It's empty when its place isn't known.
	NiwaConfig string
}

// SetStarting lets the server start tasks, and gives the version a removal
// reads first. Without it, the page is told bunki can't find niwa, and no
// session is removed.
func (s *Server) SetStarting(st Starting) {
	s.starting = st
}

// Workspaces is the document behind the new-task box's workspace list.
// Setup holds what's failing in the person's setup, in every state of the
// document, and is empty when nothing is or when bunki-core wasn't started
// with --setup-on-stdin. State says nothing about it: a ready document
// with a failing setup item still has its start refused.
type Workspaces struct {
	Schema     string         `json:"schema"`
	State      string         `json:"state"`
	Sentence   string         `json:"sentence,omitempty"`
	Workspaces []WorkspaceRow `json:"workspaces"`
	Setup      []SetupItem    `json:"setup"`
}

// WorkspaceRow is one workspace the new-task box offers. A workspace bunki
// keeps a record of, made with some repository not cloned, is marked
// not_finished, with the repositories still missing and the record's id.
// Skills says whether a session started there loads shirabe
// (skills.Enabled), so the box offers its skills there and nowhere else.
type WorkspaceRow struct {
	Name        string   `json:"name"`
	Root        string   `json:"root"`
	Skills      bool     `json:"skills"`
	NotFinished bool     `json:"not_finished,omitempty"`
	Missing     []string `json:"missing,omitempty"`
	MakeID      string   `json:"make_id,omitempty"`
}

// RunAs is one way to run a new task.
type RunAs struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// OpensPullRequest says a session run this way ends by opening a pull
	// request, so the desktop app's page looks at gh's sign-in before starting
	// one. It's advice for the page: a start is never refused for it.
	OpensPullRequest bool `json:"opensPullRequest"`
}

// RunAsList is the document behind the new-task box's run-as list.
type RunAsList struct {
	Schema  string  `json:"schema"`
	Options []RunAs `json:"options"`
}

// notReady returns the state and sentence that keep the page from offering
// to start a task because of niwa itself, or "" when niwa is ready. It may
// wait for a version probe, as long as niwarun.Versions.Read says at most. A
// niwa whose version can't be read counts as ready here: what it can't do,
// the command that follows reports.
func (s *Server) notReady() (string, string) {
	if s.starting.Niwa == nil {
		return StateMissing, NiwaMissingSentence
	}
	switch s.starting.Version.Read() {
	case niwarun.VersionMissing:
		return StateMissing, NiwaMissingSentence
	case niwarun.VersionTooOld:
		return StateTooOld, NiwaTooOldSentence
	case niwarun.VersionUnread:
		return StateUnreadable, NiwaNoAnswer
	}
	return "", ""
}

// listWorkspaces asks niwa for its workspaces. An answer bunki can't read may
// come from another version than the one read last, so it puts that reading in
// doubt. A niwa that's gone is seen without that, and a listing cut short
// because the page went away says nothing of niwa.
func (s *Server) listWorkspaces(ctx context.Context) ([]niwarun.Workspace, error) {
	found, err := s.starting.Niwa.Workspaces(ctx)
	if err != nil && !errors.Is(err, niwarun.ErrNotFound) && ctx.Err() == nil {
		s.starting.Version.Doubt()
	}
	return found, err
}

func (s *Server) workspaces(w http.ResponseWriter, r *http.Request) {
	doc := Workspaces{Schema: workspacesSchema, Workspaces: []WorkspaceRow{}}
	// The setup is read last, once niwa has answered: a page that has just
	// had the setup checked again asks right after the new line was written,
	// which may be a moment before it's read here.
	answer := func() {
		doc.Setup = s.setupItems()
		writeJSON(w, doc)
	}
	if state, sentence := s.notReady(); state != "" {
		doc.State, doc.Sentence = state, sentence
		answer()
		return
	}
	found, err := s.listWorkspaces(r.Context())
	switch {
	case errors.Is(err, niwarun.ErrNotFound):
		doc.State, doc.Sentence = StateMissing, NiwaMissingSentence
	case err != nil:
		doc.State, doc.Sentence = StateUnreadable, WorkspacesUnreadable
	default:
		for _, ws := range found {
			doc.Workspaces = append(doc.Workspaces, WorkspaceRow{Name: ws.Name, Root: ws.Root})
		}
		doc.Workspaces = s.markNotFinished(doc.Workspaces)
		for i := range doc.Workspaces {
			doc.Workspaces[i].Skills = skills.Enabled(s.starting.HarnessHome, doc.Workspaces[i].Root)
		}
		if len(doc.Workspaces) == 0 {
			doc.State, doc.Sentence = StateNone, NoWorkspaceSentence
		} else {
			doc.State = StateReady
		}
	}
	answer()
}

// markNotFinished marks each row bunki keeps a make record for: the row
// whose root is the record's folder, or else whose name is its name. A
// record niwa doesn't list gets a row of its own, so the box still offers
// it. A make still running isn't a workspace yet and is left out.
func (s *Server) markNotFinished(rows []WorkspaceRow) []WorkspaceRow {
	if s.makes == nil {
		return rows
	}
	for _, k := range s.makes.State().Records {
		// A make still running isn't marked yet, and a record bunki
		// couldn't read names no workspace.
		if k.Running == makes.KindMake || k.Unreadable {
			continue
		}
		missing := []string{}
		for _, r := range k.Repos {
			if r.State != makes.RepoCloned {
				missing = append(missing, r.Name)
			}
		}
		i := slices.IndexFunc(rows, func(row WorkspaceRow) bool { return row.Root == k.Folder })
		if i < 0 {
			i = slices.IndexFunc(rows, func(row WorkspaceRow) bool { return row.Name == k.Name })
		}
		if i < 0 {
			rows = append(rows, WorkspaceRow{Name: k.Name, Root: k.Folder})
			i = len(rows) - 1
		}
		rows[i].NotFinished, rows[i].Missing, rows[i].MakeID = true, missing, k.ID
	}
	return rows
}

func (s *Server) runAs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, RunAsList{Schema: runAsSchema, Options: s.runAsOptions()})
}

// runAsOptions reads the run-as list afresh: Plain request, then each
// shirabe skill alphabetically.
func (s *Server) runAsOptions() []RunAs {
	opts := []RunAs{{ID: plainRunAs, Label: plainRunAsLabel}}
	for _, name := range skills.List(s.starting.HarnessHome) {
		id := skills.Plugin + ":" + name
		opts = append(opts, RunAs{ID: id, Label: id, OpensPullRequest: skills.OpensPullRequest(name)})
	}
	return opts
}

// StartResult is the answer to a start request. Warnings are niwa's own
// warnings about a task it started, escaped to be shown as plain text, and
// WarningsLeftOut is how many more it printed, or parts of them, that aren't
// among them. WarningsCutShort says that bunki stopped waiting for the rest of
// what niwa printed, so there may be more that neither counts.
type StartResult struct {
	ActResult
	ID               string   `json:"id,omitempty"`
	Warnings         []string `json:"warnings,omitempty"`
	WarningsLeftOut  int      `json:"warnings_left_out,omitempty"`
	WarningsCutShort bool     `json:"warnings_cut_short,omitempty"`
}

// start starts one task: it checks the request, checks the workspace against
// niwa's latest list, builds the prompt and runs one niwa dispatch from the
// workspace's folder. Only one start runs at a time. While a setup item is
// failing (setup.go) it refuses instead, without running niwa.
func (s *Server) start(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Workspace string `json:"workspace"`
		RunAs     string `json:"run_as"`
		Text      string `json:"text"`
		Name      string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxStartBody)).Decode(&body); err != nil {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request"})
		return
	}
	var req niwarun.DispatchRequest
	if body.Name != "" {
		name, err := niwarun.NewName(body.Name)
		if err != nil {
			writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request", "detail": err.Error()})
			return
		}
		req.Name = name
	}
	if _, err := niwarun.NewPrompt(body.Text); err != nil {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request", "detail": err.Error()})
		return
	}

	if state, sentence := s.notReady(); state != "" {
		writeJSON(w, refused(state, sentence))
		return
	}
	// A failing setup item refuses the start with that item's own sentence,
	// after niwa's own refusal, which keeps its reason, and before the start
	// lock and any niwa run, so a setup refusal runs nothing.
	if sentence, failing := s.setupRefusal(); failing {
		writeJSON(w, refused(ReasonSetupIncomplete, sentence))
		return
	}
	if !s.dispatching.TryLock() {
		writeJSON(w, refused(reasonStarting, AlreadyStarting))
		return
	}
	defer s.dispatching.Unlock()

	text := body.Text
	if body.RunAs != plainRunAs {
		skill, ok := s.offeredSkill(body.RunAs)
		if !ok {
			writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request", "detail": "that run-as choice isn't offered"})
			return
		}
		req.Skill = skill
		text = SkillPrompt(skill, body.Text)
	}
	prompt, err := niwarun.NewPrompt(text)
	if err != nil {
		writeStatus(w, http.StatusBadRequest, map[string]string{"reason": "bad-request", "detail": err.Error()})
		return
	}
	req.Prompt = prompt

	found, err := s.listWorkspaces(r.Context())
	switch {
	case errors.Is(err, niwarun.ErrNotFound):
		writeJSON(w, refused(StateMissing, NiwaMissingSentence))
		return
	case err != nil:
		writeJSON(w, StartResult{ActResult: ActResult{Result: resultUnreadable, Sentence: UnreadableSentence, Declined: []niwarun.Declined{}}})
		return
	}
	// The page may have the workspace by the link it's registered through, from
	// a list read before the disk said where that leads. found may too, when a
	// reading begun after it has learned the folder. Only what niwa lists is
	// compared: no file is looked at for the path in the request.
	listedAs := func(root string) string {
		if s.folders != nil {
			if folder, ok := s.folders.Workspace(r.Context(), root); ok {
				return folder
			}
		}
		return root
	}
	// Another reading can end between two calls of listedAs. So the request's
	// path is settled first: if it's the folder, a link in found settles to it
	// either way, and if it's still the link, the two are the same as given.
	asked, dir := listedAs(body.Workspace), ""
	for _, ws := range found {
		if folder := listedAs(ws.Root); folder == asked || ws.Root == body.Workspace {
			dir = folder
			break
		}
	}
	if dir == "" {
		writeJSON(w, refused(reasonNoWorkspace, WorkspaceGoneSentence))
		return
	}
	// A skill the workspace's sessions don't load would stop at once on an
	// unknown command, so it's refused here, before niwa is asked.
	if req.Skill != (niwarun.Skill{}) && !skills.Enabled(s.starting.HarnessHome, dir) {
		writeJSON(w, refused(reasonNoSkills, SkillUnavailableSentence))
		return
	}

	// Once niwa is starting the task, it finishes whether or not the page
	// waits, unless bunki-core stops first (see StopRuns). A dispatch ended
	// that way reads as unreadable, as one killed at its time limit does.
	ctx, done, ok := s.runs.begin()
	if !ok {
		writeJSON(w, refused(reasonStopping, StoppingSentence))
		return
	}
	answer := s.starting.Niwa.Dispatch(ctx, dir, req)
	done()
	// Whatever niwa answered, the next list the page asks for is read after
	// it, so a started task is in it. The last list still answers a
	// permission request from a session it holds.
	s.watch.Started()
	if answer.Outcome == niwarun.Started {
		writeJSON(w, StartResult{
			ActResult:        ActResult{Result: resultStarted, Declined: []niwarun.Declined{}},
			ID:               answer.ID,
			Warnings:         shownWarnings(answer.Warnings.Lines),
			WarningsLeftOut:  answer.Warnings.LeftOut,
			WarningsCutShort: answer.Warnings.CutShort,
		})
		return
	}
	// A niwa that doesn't take the command line may be another version than
	// the one read last. The start isn't tried again: the person decides.
	if answer.Outcome == niwarun.Refused && answer.Reason == niwarun.ReasonUsage {
		s.starting.Version.Doubt()
	}
	writeJSON(w, StartResult{ActResult: actResult(answer.Answer)})
}

// shownWarnings are niwa's warning lines as the page shows them: a character
// that would hide or reorder text becomes a visible escape, and a line the
// escapes made too long is cut, ending in "…".
func shownWarnings(lines []string) []string {
	var out []string
	for _, line := range lines {
		s := shown.Show(line)
		if s.Shortened {
			s.Text += "…"
		}
		out = append(out, s.Text)
	}
	return out
}

// offeredSkill returns the skill runAs names when the run-as list offers it
// now.
func (s *Server) offeredSkill(runAs string) (niwarun.Skill, bool) {
	plugin, name, ok := strings.Cut(runAs, ":")
	if !ok || plugin != skills.Plugin {
		return niwarun.Skill{}, false
	}
	for _, offered := range skills.List(s.starting.HarnessHome) {
		if offered == name {
			skill, err := niwarun.NewSkill(plugin, name)
			return skill, err == nil
		}
	}
	return niwarun.Skill{}, false
}

// SkillPrompt is the prompt that runs skill on text: the slash command and
// text's first line, then the rest of text unchanged.
func SkillPrompt(skill niwarun.Skill, text string) string {
	return "/" + skill.String() + " " + text
}

// refused is bunki's own refusal of a start, before niwa is asked.
func refused(reason, sentence string) StartResult {
	return StartResult{ActResult: ActResult{Result: resultRefused, Reason: reason, Sentence: sentence, Declined: []niwarun.Declined{}}}
}
