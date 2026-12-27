package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/skills"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// recordFile is where the record goes, from the checkout's root.
// scripts/check-window-record.sh reads it.
const recordFile = "docs/window-hand-run.md"

// versions are the tools the steps were tried with.
type versions struct {
	niwa, koto, shirabe, claude string
	shirabePath                 string // where that shirabe is installed
}

var (
	niwaVersion  = regexp.MustCompile(`^niwa (?:version )?v?([0-9]+\.[0-9]+\.[0-9]+)\s*$`)
	kotoVersion  = regexp.MustCompile(`^koto v?([0-9]+\.[0-9]+\.[0-9]+)(?: \([^()\n]*\))?\s*$`)
	plainVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
)

// readVersions reads niwa's, koto's and shirabe's. A development build has no
// version a release can be held to, so it's refused like one that can't be
// read.
func (t *tool) readVersions(ctx context.Context) error {
	out, code, err := t.niwa.call(ctx, t.root, nil, niwaVersionCommand())
	m := niwaVersion.FindSubmatch(out)
	if err != nil || code != 0 || m == nil {
		return errors.New("niwa --version doesn't name a released version, and the record needs one")
	}
	t.versions.niwa = string(m[1])

	cmd := exec.CommandContext(ctx, t.kotoPath, "version")
	cmd.Dir, cmd.Env = t.root, t.niwa.keyless
	ownGroup(cmd)
	out, err = cmd.Output()
	if m = kotoVersion.FindSubmatch(out); err != nil || m == nil {
		return errors.New("koto version doesn't name a released version, and the record needs one")
	}
	t.versions.koto = string(m[1])

	// bunki's own choice among the installs, so that the version recorded is
	// the one whose skills it offers, a development one included.
	chosen := shirabe(t.claudeHome)
	if chosen.InstallPath == "" {
		return errors.New("no shirabe is in Claude Code's record of installed plugins: install shirabe first")
	}
	if !plainVersion.MatchString(chosen.Version) {
		return errors.New("the shirabe bunki takes its skills from has no released version, and the record needs one: " +
			"install a released shirabe in its place")
	}
	t.versions.shirabe, t.versions.shirabePath = chosen.Version, chosen.InstallPath
	return nil
}

// install is one install of a plugin, as Claude Code records it.
type install struct {
	Scope       string `json:"scope"`
	Version     string `json:"version"`
	InstallPath string `json:"installPath"`
}

// shirabe is the install bunki takes its skills from, or an empty one. The
// rule is the skills package's, which keeps it to itself: a user-scope install
// ahead of the rest, then the higher version, then the path sorted first.
// TestShirabeIsBunkisChoice compares the two.
func shirabe(claudeHome string) install {
	data, err := fsread.ReadSmall(skills.RecordPath(claudeHome), 4<<20)
	if err != nil {
		return install{}
	}
	var record struct {
		Plugins map[string][]install `json:"plugins"`
	}
	if json.Unmarshal(data, &record) != nil {
		return install{}
	}
	var best install
	for key, installs := range record.Plugins {
		if name, _, ok := strings.Cut(key, "@"); !ok || name != skills.Plugin {
			continue
		}
		for _, in := range installs {
			if filepath.IsAbs(in.InstallPath) && (best.InstallPath == "" || in.ahead(best)) {
				best = in
			}
		}
	}
	return best
}

// ahead reports whether bunki would take a over b.
func (a install) ahead(b install) bool {
	if a, b := a.Scope == "user", b.Scope == "user"; a != b {
		return a
	}
	if c := slices.Compare(numbers(a.Version), numbers(b.Version)); c != 0 {
		return c > 0
	}
	return a.InstallPath < b.InstallPath
}

// numbers are the three of a version, without a leading "v" and anything from
// the first "-" or "+". A version of another form gives none, and so sorts
// below the rest.
func numbers(version string) []int {
	version = strings.TrimPrefix(version, "v")
	if i := strings.IndexAny(version, "-+"); i >= 0 {
		version = version[:i]
	}
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return nil
	}
	out := make([]int, 3)
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil
		}
		out[i] = n
	}
	return out
}

// claudeVersion is the version of the Claude Code that ran the session, from
// the last line of its own conversation record that gives one.
func (h *hand) claudeVersion() (string, error) {
	missing := errors.New("the session's conversation record doesn't say which Claude Code ran it")
	if h.session.id == "" {
		return "", errors.New("no session's id is known to read Claude Code's version by")
	}
	if h.session.path == "" {
		return "", missing
	}
	f, err := os.Open(transcript.RecordPath(h.claudeHome, h.session.path, h.session.id))
	if err != nil {
		return "", missing
	}
	defer f.Close()
	version := ""
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 32<<20)
	for lines.Scan() {
		var line struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(lines.Bytes(), &line) == nil && line.Version != "" {
			version = line.Version
		}
	}
	if !plainVersion.MatchString(version) {
		return "", missing
	}
	return version, nil
}

// entryFault is what the steps give one entry of the list: the first failure
// among the steps that cover it, or "" when all of them passed.
func entryFault(results map[int]fault, entry string) fault {
	for _, s := range allSteps {
		for _, id := range s.entries {
			if id == entry && results[s.n] != "" {
				return results[s.n]
			}
		}
	}
	return ""
}

// covered is the entries the steps cover, each once, in the steps' order.
func covered() []string {
	var ids []string
	seen := map[string]bool{}
	for _, s := range allSteps {
		for _, id := range s.entries {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// record is the text of docs/window-hand-run.md. Its date is the time now, in
// UTC to the second. It's written once the steps are over and the session's
// removal has ended, and a release counts the record's age from it.
func (h *hand) record() string {
	var b strings.Builder
	b.WriteString("# Window hand run\n\nWritten by scripts/hand-run.sh. Only a `waived` block is added by hand.\n\n")
	for _, line := range [][2]string{
		{"date", h.clock.Now().UTC().Format("2006-01-02T15:04:05Z")},
		{"bunki", h.version},
		{"bunki commit", h.commit},
		{"niwa", h.versions.niwa},
		{"koto", h.versions.koto},
		{"shirabe", h.versions.shirabe},
		{"claude code", h.versions.claude},
		{"removal", h.removed.recorded(h.name)},
	} {
		fmt.Fprintf(&b, "- %s: %s\n", line[0], line[1])
	}
	if len(h.notes) > 0 {
		b.WriteString("\n" + strings.Join(h.notes, "\n") + "\n")
	}
	b.WriteString("\n## Commands\n\nEach niwa command the run gave, or asked its bunki-core to run, once. " +
		"What names a folder, a session or a text of its own has a placeholder.\n\n")
	for _, c := range h.niwa.journal.commands {
		fmt.Fprintf(&b, "- `%s`\n", c)
	}
	b.WriteString("\n## Results\n\n")
	for _, id := range covered() {
		if f := entryFault(h.results, id); f != "" {
			fmt.Fprintf(&b, "- %s: fail (%s)\n", id, f)
		} else {
			fmt.Fprintf(&b, "- %s: pass\n", id)
		}
	}
	return b.String()
}

// writeRecord puts the record in place whole, or leaves what was there.
func (h *hand) writeRecord() error {
	to := filepath.Join(h.checkout, filepath.FromSlash(recordFile))
	f, err := os.CreateTemp(filepath.Dir(to), ".window-hand-run-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.WriteString(h.record())
	if err2 := f.Chmod(0o644); err == nil {
		err = err2
	}
	if err2 := f.Close(); err == nil {
		err = err2
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), to)
}
