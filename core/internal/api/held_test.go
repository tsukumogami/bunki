package api

import (
	"path/filepath"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/refusal"
)

// A held message whose task isn't listed keeps its state in held_elsewhere:
// a delivered one its declined calls, a returned one its sentence and text.
func TestHeldElsewhereCarriesTheState(t *testing.T) {
	d, err := appdata.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.MakeDir(held.Dir); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"gone1": `{"v":1,"session_id":"s1","target":"s1","workspace":"/ws","name":"old one","text":"heron","state":"delivered","declined":[{"tool":"Bash","label":"run tests"}],"created":"2026-12-01T10:00:00Z"}`,
		"gone2": `{"v":1,"session_id":"s2","target":"s2","workspace":"/ws","name":"old two","text":"kestrel","state":"returned","reason":"unknown-target","detail":"gone","declined":[],"created":"2026-12-01T10:00:00Z"}`,
		"gone3": `{"v":1,"session_id":"s3","target":"s3","workspace":"/ws","name":"old three","text":"plover","state":"waiting","declined":[],"created":"2026-12-01T10:00:00Z"}`,
	}
	for id, body := range files {
		if err := d.WriteFile(filepath.Join(held.Dir, id+".json"), []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	st, err := held.Load(d, func() ([]string, error) { return []string{"/ws"}, nil })
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{}
	s.SetHeld(st)
	var list pagedata.TaskList
	s.addHeld(&list)

	if len(list.HeldElsewhere) != 3 {
		t.Fatalf("held_elsewhere = %+v, want three", list.HeldElsewhere)
	}
	delivered, returned, waiting := list.HeldElsewhere[0], list.HeldElsewhere[1], list.HeldElsewhere[2]
	if delivered.Name != "old one" || delivered.Held.State != pagedata.HeldDelivered || len(delivered.Held.Declined) != 1 || delivered.Held.Declined[0].Tool != "Bash" {
		t.Errorf("delivered = %+v", delivered)
	}
	if returned.Held.State != pagedata.HeldReturned || returned.Held.Text != "kestrel" || returned.Held.Sentence != refusal.Sentence("unknown-target") || returned.Held.Detail != "gone" {
		t.Errorf("returned = %+v", returned)
	}
	if waiting.Held.State != pagedata.HeldWaiting || waiting.Held.Text != "plover" {
		t.Errorf("waiting = %+v", waiting)
	}
}
