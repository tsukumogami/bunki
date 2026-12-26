package lineage

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// Member is one listed session as far as the trees go: who started it, by the
// list's ids, as Join gives it, empty for nobody that's listed.
type Member struct {
	ID, Parent string
	Created    *time.Time
	// Gone says the session is marked gone.
	Gone bool
}

// Tree is a top session and every listed session below it, itself included.
type Tree struct {
	Top     string
	Members []string
}

// Trees finds the trees among the listed sessions, those with the newest top
// first. A tree is a session with none above it, and everything below it. A
// gone session never tops one: the sessions it started top trees of their own.
// It's in a tree itself when a session above it isn't gone.
//
// The page's treesOf in ui/src/lineage.ts has the same rule, and
// testdata/lineage/tops.json holds the two to it.
func Trees(listed []Member) []Tree {
	at := make(map[string]int, len(listed))
	for i, m := range listed {
		at[m.ID] = i
	}
	// tops has each session's top, empty for one in no tree. A session is in it
	// before its parent is walked, so parents that ran in a circle would end the
	// walk too.
	tops := make(map[string]string, len(listed))
	members := map[string][]string{}
	for _, m := range listed {
		var path []Member
		top, next := "", m.ID
		for {
			if known, walked := tops[next]; walked {
				top = known
				break
			}
			i, there := at[next]
			if !there {
				break
			}
			tops[next] = ""
			path = append(path, listed[i])
			next = listed[i].Parent
		}
		for _, below := range slices.Backward(path) {
			if top == "" && !below.Gone {
				top = below.ID
			}
			tops[below.ID] = top
		}
		if top != "" {
			members[top] = append(members[top], m.ID)
		}
	}
	out := make([]Tree, 0, len(members))
	for top, ids := range members {
		out = append(out, Tree{Top: top, Members: ids})
	}
	slices.SortFunc(out, func(a, b Tree) int {
		return cmp.Or(
			cmp.Compare(listed[at[b.Top]].created(), listed[at[a.Top]].created()),
			strings.Compare(a.Top, b.Top),
		)
	})
	return out
}

// created is when the session was created, to the millisecond, as the page
// compares times. One with no time is older than every other.
func (m Member) created() int64 {
	if m.Created == nil {
		return math.MinInt64
	}
	return m.Created.UnixMilli()
}

// Owners picks the one tree each need is shown under, among trees in Trees'
// order, and returns the tree's top by the need's identity. needs are the needs
// koto listed for each top. The first tree that holds the listed session that
// raised the need owns it, and without one the first whose answer lists it.
//
// The page's needOwners in ui/src/lineage.ts has the same rule.
func Owners(trees []Tree, needs map[string][]pagedata.Need) map[string]string {
	owners := map[string]string{}
	give := func(top string, need pagedata.Need) {
		if _, given := owners[need.Identity]; !given {
			owners[need.Identity] = top
		}
	}
	for _, t := range trees {
		for _, need := range needs[t.Top] {
			if need.RaisedBy.TaskID != "" && slices.Contains(t.Members, need.RaisedBy.TaskID) {
				give(t.Top, need)
			}
		}
	}
	for _, t := range trees {
		for _, need := range needs[t.Top] {
			give(t.Top, need)
		}
	}
	return owners
}
