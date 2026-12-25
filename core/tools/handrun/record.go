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
	out, code, err := t.niwa.call(ctx, t.root, nil, "--version")
	m := niwaVersion.FindSubmatch(out)
	if err != nil || code != 0 || m == nil {
		return errors.New("niwa --version doesn't name a released version, and the record needs one")
	}
	t.versions.niwa = string(m[1])

	cmd := exec.CommandContext(ctx, t.kotoPath, "version")
	cmd.Dir, cmd.Env = t.root, t.niwa.env[:len(t.niwa.env)-1] // without the caller's key
	ownGroup(cmd)
	out, err = cmd.Output()
	if m = kotoVersion.FindSubmatch(out); err != nil || m == nil {
		return errors.New("koto version doesn't name a released version, and the record needs one")
	}
	t.versions.koto = string(m[1])

	if t.versions.shirabe, t.versions.shirabePath = shirabe(t.claudeHome); t.versions.shirabe == "" {
		return errors.New("Claude Code's record of installed plugins names no shirabe with a released version: install shirabe first")
	}
	return nil
}

// shirabe is the version and folder of the install bunki reads skills from: a
// user-scope one ahead of the rest, and then the highest version.
func shirabe(claudeHome string) (version, path string) {
	data, err := fsread.ReadSmall(skills.RecordPath(claudeHome), 4<<20)
	if err != nil {
		return "", ""
	}
	var record struct {
		Plugins map[string][]struct {
			Scope       string `json:"scope"`
			Version     string `json:"version"`
			InstallPath string `json:"installPath"`
		} `json:"plugins"`
	}
	if json.Unmarshal(data, &record) != nil {
		return "", ""
	}
	user := false
	for key, installs := range record.Plugins {
		if name, _, ok := strings.Cut(key, "@"); !ok || name != skills.Plugin {
			continue
		}
		for _, in := range installs {
			if !plainVersion.MatchString(in.Version) || !filepath.IsAbs(in.InstallPath) || user && in.Scope != "user" {
				continue
			}
			first := in.Scope == "user" && !user
			if first || version == "" || lower(version, in.Version) || version == in.Version && in.InstallPath < path {
				version, path = in.Version, in.InstallPath
			}
			user = user || in.Scope == "user"
		}
	}
	return version, path
}

// lower reports whether plain version a is lower than b.
func lower(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range pa {
		x, y := strings.TrimLeft(pa[i], "0"), strings.TrimLeft(pb[i], "0")
		if x != y {
			return len(x) < len(y) || len(x) == len(y) && x < y
		}
	}
	return false
}

// claudeVersion is the version of the Claude Code that ran the session, from
// the last line of its own conversation record that gives one.
func (h *hand) claudeVersion() (string, error) {
	missing := errors.New("the session's conversation record doesn't say which Claude Code ran it")
	if h.session.id == "" || h.session.path == "" {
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
	for _, s := range steps12 {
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
	for _, s := range steps12 {
		for _, id := range s.entries {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// record is the text of docs/window-hand-run.md.
func (h *hand) record() string {
	var b strings.Builder
	b.WriteString("# Window hand run\n\nWritten by scripts/hand-run.sh. Only a `waived` block is added by hand.\n\n")
	for _, line := range [][2]string{
		{"date", h.clock.Now().UTC().Format("2006-01-02")},
		{"bunki", h.version},
		{"bunki commit", h.commit},
		{"niwa", h.versions.niwa},
		{"koto", h.versions.koto},
		{"shirabe", h.versions.shirabe},
		{"claude code", h.versions.claude},
	} {
		fmt.Fprintf(&b, "- %s: %s\n", line[0], line[1])
	}
	if len(h.notes) > 0 {
		b.WriteString("\n" + strings.Join(h.notes, "\n") + "\n")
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
