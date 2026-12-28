package watch

import (
	"slices"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
)

// saying is a needing whose needs have contents, by the need's identity. One that
// isn't in holds is let go of, and reads as reading. fakeKoto's lock guards it.
type saying struct {
	*needing
	holds map[string]pagedata.NeedContent
}

func newSaying(t *testing.T, sessions ...string) *saying {
	t.Helper()
	c := &saying{needing: newNeeding(t, sessions...), holds: map[string]pagedata.NeedContent{}}
	k := c.Loop.koto.Koto
	k.Content = func(identity string) (content pagedata.NeedContent, held bool) {
		c.koto.set(func() { content, held = c.holds[identity] })
		if !held {
			content.Status = pagedata.ContentReading
		}
		return content, held
	}
	c.SetKoto(k)
	return c
}

// hold has the need's content held from now on, untold.
func (c *saying) hold(identity string, content pagedata.NeedContent) {
	c.koto.set(func() { c.holds[identity] = content })
}

// wantContent checks what the entry of top says of its only need: the question,
// the content's status and what's needed.
func (c *saying) wantContent(when, top, status, needed string) {
	c.t.Helper()
	e, _ := c.needsOf(top)
	if len(e.Needs) != 1 || e.Needs[0].Text != "one" {
		c.t.Fatalf("%s, %s has the needs %+v, want the one", when, top, e.Needs)
	}
	got, says := e.Needs[0].Content, ""
	if got.Needed != nil {
		says = got.Needed.Text
	}
	if got.Status != status || says != needed {
		c.t.Errorf("%s, the content is %s and needs %q, want %s and %q", when, got.Status, says, status, needed)
	}
}

func contentWith(needed string) pagedata.NeedContent {
	return pagedata.NeedContent{Status: pagedata.ContentRead, Needed: &pagedata.ShownText{Text: needed}}
}

const saidNeed = "report-check/000000000001"

// A content that was read changes its tree's entry by itself, in one commit, with
// no needs read and no wait read for it. One that says the same makes no commit, and
// neither does one of a need no entry holds. A need whose content can't be read says
// so and keeps its question.
func TestAContentChangesTheEntryAlone(t *testing.T) {
	c := newSaying(t, "/ws:a", "/ws:b")
	c.tell("s-a", asks(need("report-check", 1, "one", 0)))
	c.says(1, "s-a", busyRecord)
	c.says(2, "s-b", questionRecord)
	c.jump(time.Minute)
	c.shows("/ws")
	c.goes(6 * time.Second)
	c.wantContent("before it's read", "d-a", pagedata.ContentReading, "")
	r := c.store.Reader(store.Interest{Windows: []store.Window{{Workspace: "/ws"}}})
	change(t, r)
	needsReads, stops, named := c.count("s-a"), c.reads(waitRead, "s-b"), c.reads(waitRead, "report-check")

	for _, row := range []struct {
		when, identity string
		content        pagedata.NeedContent
		commits        uint64
		status, needed string
	}{
		{"once it's read", saidNeed, contentWith("Merge it"), 1, pagedata.ContentRead, "Merge it"},
		{"told the same", saidNeed, contentWith("Merge it"), 0, pagedata.ContentRead, "Merge it"},
		{"told of another need", "report-check/000000000002", contentWith("Close it"), 0, pagedata.ContentRead, "Merge it"},
		{"once it can't be read", saidNeed, pagedata.NeedContent{Status: pagedata.ContentUnreadable}, 1, pagedata.ContentUnreadable, ""},
	} {
		before := c.commits()
		c.hold(row.identity, row.content)
		c.ContentChanged(row.identity)
		if made := c.commits() - before; made != row.commits {
			t.Errorf("%s: %d commits, want %d", row.when, made, row.commits)
		}
		c.wantContent(row.when, "d-a", row.status, row.needed)
		if keys := change(t, r); row.commits == 1 && !slices.Equal(keys, []store.Key{store.NeedsKey("d-a")}) {
			t.Errorf("%s: %q changed, want the tree's needs alone", row.when, keys)
		}
	}
	if n := c.count("s-a"); n != needsReads {
		t.Errorf("the needs were read %d times more", n-needsReads)
	}
	c.goes(6 * time.Second)
	if n := c.reads(waitRead, "s-b"); n != stops {
		t.Errorf("the stopped session's wait was read %d times more", n-stops)
	}
	if n := c.reads(waitRead, "report-check"); n != named {
		t.Errorf("the raiser's wait was read %d times more", n-named)
	}
}

// Every publish asks for the contents anew, and one that's let go of stays as it
// was in the entry for as long as the need does: through an answer that fails, and
// as the tree joins another.
func TestAContentStaysWithItsNeed(t *testing.T) {
	c := newSaying(t, "/ws:a", "/ws:b")
	c.niwa.links["/ws"] = []string{"s-b", "s-a"}
	c.niwa.broken["/ws"] = true
	c.tell("s-b", asks(need("report-check", 1, "one", 0)))
	c.hold(saidNeed, contentWith("Merge it"))
	c.working("/ws", "s-a", "s-b")
	c.goes(6 * time.Second)
	c.wantContent("at first", "d-b", pagedata.ContentRead, "Merge it")

	c.koto.set(func() { delete(c.holds, saidNeed) })
	c.tell("s-b", "")
	c.goes(8 * time.Second)
	c.wantNeeds("after a failure", "d-b", "unreadable, read failed: one")
	c.wantContent("after a failure", "d-b", pagedata.ContentRead, "Merge it")

	c.take("s-a", forever)
	c.under("s-b", "s-a")
	c.settleHeld()
	c.wantNeeds("under a", "d-a", "reading: one")
	c.wantContent("under a", "d-a", pagedata.ContentRead, "Merge it")
}
