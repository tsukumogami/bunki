package main

import (
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// These tests read the latest window of a conversation whose record has a line
// too long to read, which can hold a call that nothing shows.

// The request can be for the second make, beside the long text, so its line
// isn't put beside the first.
func TestLatestWindowDoesNotGuessPastALineLeftOut(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make"))
	s.call("c2", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.tooLong(longCall("c3", "Bash", bash("make")))
	s.raise("Bash", bash("make"))
	s.allow()
	s.want("the first answer", s.read("").Items, "Tidy up.", "2: Bash, Read", "", "allowed make")
}

// Calls made together wait together, so a line left out before the group can
// hold the request's own call too. The line goes after the group.
func TestLatestWindowDoesNotGuessPastALineLeftOutBefore(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.tooLong(longCall("c1", "Bash", bash("make")))
	s.call("c2", "Bash", bash("make"))
	s.call("c3", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.raise("Bash", bash("make"))
	s.allow()
	s.want("the first answer", s.read("").Items, "Tidy up.", "", "2: Bash, Read", "allowed make", "no closing")
}

// When the group ends with the equal call, the line's time still puts it right
// after that call: it goes after the group whichever call is last, unmarked, as
// a line that fits several calls does.
func TestLineGoesAfterAGroupThatEndsWithTheEqualCall(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.tooLong(longCall("c1", "Bash", bash("make")))
	s.call("c2", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.call("c3", "Bash", bash("make"))
	s.raise("Bash", bash("make"))
	s.allow()
	s.want("the first answer", s.read("").Items, "Tidy up.", "", "2: Read, Bash", "allowed make", "no closing")
}

// A call made after the request ended can't be the request's, so a line placed
// by time never goes after one, in its own call's group or in a later one.
func TestLineNeverGoesAfterACallMadeSinceItsRequest(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.tooLong(longCall("c0", "Read", map[string]any{"file_path": "/ws/a.go"}))
	s.ask("c1", "Bash", bash("make"))
	s.call("c2", "Bash", bash("make"))
	s.want("a line left out before the calls", s.read("").Items,
		"Tidy up.", "", "1: Bash", "allowed make", "1: Bash", "no closing")
	s.result("c2")
	s.call("c3", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.want("with one more call", s.read("").Items,
		"Tidy up.", "", "1: Bash", "allowed make", "2: Bash, Read", "no closing")
}

func TestLineOfACallWhoseResultIsTooLongStaysBeforeLaterCalls(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make"))
	s.raise("Bash", bash("make"))
	s.allow()
	s.tooLong(resultLine("c1", stamp(), strings.Repeat("r", 8<<10)))
	s.call("c2", "Bash", bash("make"))
	s.want("a call after the result", s.read("").Items,
		"Tidy up.", "1: Bash", "", "allowed make", "1: Bash", "no closing")
}

// A turn that ended without a closing message leaves its item for that in the
// middle of the window. A later turn's line doesn't stop there.
func TestLineStaysInItsTurnAfterOneWithNoClosing(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p0", "First.")
	s.call("c0", "Read", map[string]any{"file_path": "/ws/b.go"})
	s.result("c0")
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make"))
	s.call("c2", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.tooLong(longCall("c3", "Bash", bash("make")))
	s.raise("Bash", bash("make"))
	s.allow()
	s.want("the first answer", s.read("").Items,
		"First.", "1: Read", "no closing", "Tidy up.", "2: Bash, Read", "", "allowed make")
}

// A call's own result can be the line too long to read. Nothing says that it
// was the result, so the line goes by its time, after what was left out.
func TestLineOfACallWhoseResultIsTooLong(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make"))
	s.raise("Bash", bash("make"))
	s.allow()
	s.want("before its result", s.read("").Items, "Tidy up.", "1: Bash", "allowed make", "no closing")
	s.tooLong(resultLine("c1", stamp(), strings.Repeat("r", 8<<10)))
	s.want("with its result left out", s.read("").Items, "Tidy up.", "1: Bash", "", "allowed make")
	s.text("m1", "All tidy.")
	s.want("with a message after it", s.read("").Items, "Tidy up.", "1: Bash", "", "allowed make", "All tidy.")
}

// A line left out in another turn, or after a message written since the
// request, can't hold the request's call, so the line stands beside its own.
func TestLatestWindowPlacesALineNearAnItemLeftOut(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p0", "First.")
	s.tooLong(longCall("c0", "Bash", bash("make")))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make"))
	s.call("c2", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.raise("Bash", bash("make"))
	s.allow()
	want := []string{"First.", "", "Tidy up.", "1: Bash", "allowed make", "1: Read"}
	s.want("a line left out in the turn before", s.read("").Items, append(want, "no closing")...)

	time.Sleep(3 * time.Millisecond)
	s.text("m1", "And a file.")
	s.tooLong(longCall("c3", "Bash", bash("make")))
	want = append(want, "And a file.", "")
	s.want("one after a later message", s.read("").Items, want...)

	s.prompt("p2", "Once more.")
	s.tooLong(longCall("c4", "Bash", bash("make")))
	items := s.read("").Items
	s.want("one in the turn after", items, append(want, "Once more.", "")...)
	if items[1].Kind != pagedata.KindOmitted || items[7].Kind != pagedata.KindOmitted || items[9].Kind != pagedata.KindOmitted {
		t.Fatalf("the items are %+v, want the second, the eighth and the last left out", items)
	}
}

// An earlier part's own items follow the same rule: a line that ended in the
// part isn't beside a call there when one left out could be its own.
func TestEarlierPartsItemsDoNotGuessPastALineLeftOut(t *testing.T) {
	s := newLineSession(t, buildFake(t))
	s.prompt("p1", "Tidy up.")
	s.call("c1", "Bash", bash("make"))
	s.call("c2", "Read", map[string]any{"file_path": "/ws/a.go"})
	s.tooLong(longCall("c3", "Bash", bash("make")))
	s.raise("Bash", bash("make"))
	s.allow()
	time.Sleep(3 * time.Millisecond)
	s.text("m1", "And a file.")
	s.call("c4", "Read", map[string]any{"file_path": "/ws/b.go"})
	items, withLines, _ := s.lists("?before=" + s.read("?limit=2").Start)
	s.want("the earlier part", items, "Tidy up.", "2: Bash, Read", "", "allowed make")
	if withLines != nil {
		t.Fatalf("the earlier part has a second list: %q", drawn(withLines))
	}
}
