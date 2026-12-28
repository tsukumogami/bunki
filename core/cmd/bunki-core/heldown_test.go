package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/held"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// The delivery loop bunki-core wires hands back a message held for a session
// bunki runs itself, and niwa never gets it. The holder is set after the loop is
// made, as bunki-core will do.
func TestHeldMessageForAnOwnSessionComesBack(t *testing.T) {
	const ws = "/ws"
	dir, err := appdata.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dir.Close() })
	store, err := held.Load(dir, func() ([]string, error) { return []string{ws}, nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Hold(held.Task{ID: "d1", SessionID: "s1", Target: "s1", Workspace: ws, Name: "own"}, "heron"); err != nil {
		t.Fatal(err)
	}
	g, err := guard.New(fixtureAddr)
	if err != nil {
		t.Fatal(err)
	}
	srv, loop, _ := newServer(g, nil, niwarun.Runner{}, niwarun.VersionReady, store)
	own := permreq.NewHosted(nil)
	own.Answerer("d1", nil)
	srv.SetHosted(own)
	niwa := &deliveredTexts{}
	loop.Niwa = niwa
	loop.Tasks = func(context.Context) ([]tasks.Task, bool) { return nil, true }
	loop.Mark = func(tasks.Task) string { return pagedata.MarkYourTurn } // due at once

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	go func() {
		for ctx.Err() == nil && store.All()["d1"].State == pagedata.HeldWaiting {
			time.Sleep(time.Millisecond)
		}
		cancel()
	}()
	loop.Run(ctx)
	if got := store.All()["d1"]; got.State != pagedata.HeldReturned || got.Reason != "own-session" || got.Text != "heron" || len(niwa.texts) != 0 {
		t.Errorf("the message is %+v and niwa got %q, want it handed back unsent", got, niwa.texts)
	}
}
