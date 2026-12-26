package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// proof is one proof line of an entry. file, name and sum are set for a test
// alone.
type proof struct {
	line int // 1-based, in the list
	kind string
	file string
	name string // as written in the test's source, between its quotes
	sum  string
}

// entry is one thing a person can see or do in the window.
type entry struct {
	id      string
	line    int
	wording string
	proofs  []proof
}

// fault is one thing wrong with the list, at a line of it, or, with line 0,
// with a file the check reads beside it.
type fault struct {
	line int
	text string
}

var (
	idForm   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	testLine = regexp.MustCompile("^- test: `([^`]+)` \"(.+)\" ([0-9a-f]{12})$")
	textLine = regexp.MustCompile(`^- (hand|eye): \S`)
	proofish = regexp.MustCompile(`^\s*- (test|hand|eye):`)
	kindWord = regexp.MustCompile(`^- (test|hand|eye):`)
)

// parseList reads the list. Every fault is returned, not only the first, and
// the entries hold every proof line that parsed, so the tests they name are
// still checked.
func parseList(text string) ([]entry, []fault) {
	var entries []entry
	var faults []fault
	add := func(line int, format string, args ...any) {
		faults = append(faults, fault{line, fmt.Sprintf(format, args...)})
	}
	var cur *entry
	// tried counts the entry's proof lines, those that didn't parse included:
	// an entry with a broken proof isn't also told it has none.
	tried := 0
	finish := func() {
		if cur == nil {
			return
		}
		if cur.wording == "" {
			add(cur.line, "%s: the entry has no wording: say in one or two sentences what a person can do", cur.id)
		}
		if tried == 0 {
			add(cur.line, "%s: the entry has no proof: give it a \"- test:\", \"- hand:\" or \"- eye:\" line", cur.id)
		}
		var hand, eye int
		for _, p := range cur.proofs {
			switch p.kind {
			case "hand":
				if hand != 0 {
					add(p.line, "%s: a second \"hand:\" line: an entry has one at most, so put both in the first", cur.id)
				}
				hand = p.line
			case "eye":
				eye = p.line
			}
		}
		if hand != 0 && eye != 0 {
			add(max(hand, eye), "%s: \"hand:\" and \"eye:\" stand together: a thing tried by hand doesn't need a person's eye, so keep one", cur.id)
		}
		entries = append(entries, *cur)
		cur = nil
	}

	group := false
	ids := map[string]int{}
	for i, line := range strings.Split(text, "\n") {
		n := i + 1
		switch {
		case strings.HasPrefix(line, "#"):
			finish()
			tried = 0
			switch {
			case strings.HasPrefix(line, "### "):
				id := line[len("### "):]
				if !idForm.MatchString(id) {
					add(n, "the entry's id %q isn't lower-case words joined by hyphens", id)
				}
				if first, ok := ids[id]; ok {
					add(n, "%s: two entries have this id: the other is at line %d", id, first)
				} else {
					ids[id] = n
				}
				if !group {
					add(n, "%s: the entry stands under no \"## \" group", id)
				}
				cur = &entry{id: id, line: n}
			case strings.HasPrefix(line, "## "):
				group = true
			case strings.HasPrefix(line, "# "):
			default:
				add(n, "a heading that is no title, group or entry: %q", line)
			}
		case cur == nil:
			if proofish.MatchString(line) {
				add(n, "a proof line outside any entry")
			}
		case strings.TrimSpace(line) == "":
		case strings.HasPrefix(line, "- "):
			tried++
			if m := testLine.FindStringSubmatch(line); m != nil {
				cur.proofs = append(cur.proofs, proof{n, "test", m[1], m[2], m[3]})
			} else if m := textLine.FindStringSubmatch(line); m != nil {
				cur.proofs = append(cur.proofs, proof{line: n, kind: m[1]})
			} else if m := kindWord.FindStringSubmatch(line); m == nil {
				add(n, "%s: a \"- \" line starts with \"test:\", \"hand:\" or \"eye:\", and this one doesn't", cur.id)
			} else if m[1] == "test" {
				add(n, "%s: the \"test:\" line doesn't parse: it's the file in backticks, the test's name in double quotes and 12 lower-case hexadecimal digits (write 000000000000 for a new one and run %s)", cur.id, refreshCommand)
			} else {
				add(n, "%s: the %q line doesn't parse: it needs its text on the same line", cur.id, m[1]+":")
			}
		case strings.HasPrefix(strings.TrimSpace(line), "- "):
			add(n, "%s: an indented \"- \" line: a proof line starts at the left edge", cur.id)
		case tried == 0:
			cur.wording = strings.TrimSpace(cur.wording + " " + strings.TrimSpace(line))
		case !strings.HasPrefix(line, " "):
			add(n, "%s: text after the proof lines: the wording goes ahead of them, and a proof's next line is indented", cur.id)
		case len(cur.proofs) > 0 && cur.proofs[len(cur.proofs)-1].kind == "test":
			add(n, "%s: a \"test:\" line has no second line", cur.id)
		}
	}
	finish()
	if len(entries) == 0 {
		add(1, "the list has no entry")
	}
	sort.SliceStable(faults, func(i, j int) bool { return faults[i].line < faults[j].line })
	return entries, faults
}

// refreshed is the list with the fingerprints in sums, by line number, in
// place of those it has. Every other byte is as it was.
func refreshed(text string, sums map[int]string) string {
	lines := strings.Split(text, "\n")
	for n, sum := range sums {
		line := lines[n-1]
		lines[n-1] = line[:len(line)-len(sum)] + sum
	}
	return strings.Join(lines, "\n")
}
