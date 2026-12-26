package lineage

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// topsCase is one case of testdata/lineage/tops.json, which the page's
// tops.test.ts runs too.
type topsCase struct {
	Name     string
	Sessions []struct {
		ID      string
		Created *time.Time
		Gone    bool
	}
	Started [][2]string
	Trees   []Tree
	Needs   map[string][][2]string
	Owned   map[string][]string
}

func topsCases(t *testing.T) []topsCase {
	t.Helper()
	data, err := os.ReadFile("../../../testdata/lineage/tops.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct{ Cases []topsCase }
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) == 0 {
		t.Fatal("no cases")
	}
	return file.Cases
}

// members are c's sessions with the parents Join gives them.
func (c topsCase) members() []Member {
	var all []tasks.Task
	var entries []Entry
	for _, s := range c.Sessions {
		all = append(all, listed(s.ID, s.ID))
	}
	for _, pair := range c.Started {
		entries = append(entries, entry(pair[0], pair[1], 0))
	}
	parents := map[string]string{}
	for _, l := range Join(entries, all, root) {
		parents[l.ID] = l.Parent
	}
	var out []Member
	for _, s := range c.Sessions {
		out = append(out, Member{ID: s.ID, Parent: parents[s.ID], Created: s.Created, Gone: s.Gone})
	}
	return out
}

func TestTopsAndOwners(t *testing.T) {
	for _, c := range topsCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			members := c.members()
			// The order the sessions are listed in changes nothing.
			for range 2 {
				trees := Trees(members)
				for _, tree := range trees {
					slices.Sort(tree.Members)
				}
				if !reflect.DeepEqual(trees, c.Trees) {
					t.Errorf("the trees are %v, want %v", trees, c.Trees)
				}
				needs := map[string][]pagedata.Need{}
				for top, pairs := range c.Needs {
					for _, pair := range pairs {
						needs[top] = append(needs[top], pagedata.Need{Identity: pair[0], RaisedBy: pagedata.NeedRaiser{Name: "koto's", TaskID: pair[1]}})
					}
				}
				owned := map[string][]string{}
				for identity, top := range Owners(trees, needs) {
					owned[top] = append(owned[top], identity)
				}
				for _, identities := range owned {
					slices.Sort(identities)
				}
				if !reflect.DeepEqual(owned, c.Owned) {
					t.Errorf("the owned needs are %v, want %v", owned, c.Owned)
				}
				slices.Reverse(members)
			}
		})
	}
}

// Join never gives parents in a circle. Trees would still end on some.
func TestTreesEndOnACircle(t *testing.T) {
	var loop []Member
	for i := range 1000 {
		loop = append(loop, Member{ID: string(rune('a' + i)), Parent: string(rune('a' + (i+1)%1000))})
	}
	if got := Trees(loop); len(got) != 1 || len(got[0].Members) != 1000 {
		t.Errorf("a circle of 1000 gave %d trees", len(got))
	}
}
