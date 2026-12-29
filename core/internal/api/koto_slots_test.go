package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// kotoCount stands in for koto: each read is one koto process, which runs until
// its kind is let go.
type kotoCount struct {
	mu            sync.Mutex
	running, most map[string]int
	reads         map[string]int
	gates         map[string]chan struct{}
}

func (k *kotoCount) run(kind, answer string) (kotorun.Result, error) {
	k.mu.Lock()
	k.reads[kind]++
	k.running[kind]++
	k.most[kind] = max(k.most[kind], k.running[kind])
	gate := k.gates[kind]
	k.mu.Unlock()
	<-gate
	k.mu.Lock()
	defer k.mu.Unlock()
	k.running[kind]--
	return kotorun.Result{Stdout: []byte(answer)}, nil
}

func (k *kotoCount) WaitByHarness(context.Context, kotorun.HarnessID) (kotorun.Result, error) {
	return k.run("wait", `{"v":1,"session":null,"armed":false,"reason":"none-declared","wait":null,"needs":[]}`)
}

func (k *kotoCount) WaitByName(context.Context, kotorun.SessionName) (kotorun.Result, error) {
	return kotorun.Result{}, errors.New("no wait is read by name")
}

func (k *kotoCount) Mode(context.Context, kotorun.HarnessID) (kotorun.Result, error) {
	return k.run("mode", `{"v":1,"interactive":true,"because":"no-record","record":null,"leases":[],"activity":null}`)
}

func (k *kotoCount) now(kind string) (running, most, reads int) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.running[kind], k.most[kind], k.reads[kind]
}

// The page's routes and the watch loop take koto's slots from one place, so with
// both asking, four waits and two modes run at once, and no more.
func TestLoopAndRoutesShareKotosSlots(t *testing.T) {
	const sessions = 8
	k := &kotoCount{
		running: map[string]int{}, most: map[string]int{}, reads: map[string]int{},
		gates: map[string]chan struct{}{"wait": make(chan struct{}), "mode": make(chan struct{})},
	}
	letGo := map[string]func(){}
	for kind, gate := range k.gates {
		letGo[kind] = sync.OnceFunc(func() { close(gate) })
		defer letGo[kind]()
	}
	w := newWatched(t, func(w *watched) {
		var all []tasks.Session
		for i := range sessions {
			all = append(all, listedAs(fmt.Sprintf("d%d", i+1), fmt.Sprintf("s%d", i+1)))
		}
		w.lists(all...)
		w.srv.SetWaits(k)
		w.srv.SetModes(k)
		w.srv.WatchKoto(t.TempDir(), nil)
	})
	for i := range sessions {
		w.says(fmt.Sprintf("s%d", i+1), `"status":"idle"`)
	}
	w.until("every session to stop", func() bool {
		for i := range sessions {
			if w.entry(fmt.Sprintf("d%d", i+1)).Mark != pagedata.MarkYourTurn {
				return false
			}
		}
		return true
	})
	if _, _, reads := k.now("wait"); reads != 0 {
		t.Fatalf("%d waits were read with nobody asking", reads)
	}

	w.srv.watch.SetFeed("f", store.Interest{Windows: []store.Window{{Workspace: "/ws"}}})
	for _, kind := range []string{"wait", "mode"} {
		limit := map[string]int{"wait": WaitSlots, "mode": ModeSlots}[kind]
		// A read has its slot before koto counts it, so what the loop holds is
		// told by the slots: what a window newly shows is filled in two waits
		// and one mode at a time.
		slots := map[string]chan struct{}{"wait": w.srv.waitReads.slots, "mode": w.srv.modeReads.slots}[kind]
		loops := map[string]int{"wait": 2, "mode": 1}[kind]
		w.until("the loop to hold its "+kind+" slots", func() bool { return len(slots) == loops })
		codes := make(chan int, sessions)
		for i := range sessions {
			go func() { codes <- get(t, w.h, http.MethodGet, fmt.Sprintf("/api/tasks/d%d/%s", i+1, kind), nil).Code }()
		}
		answered := func() int {
			select {
			case code := <-codes:
				return code
			case <-time.After(10 * time.Second):
				t.Fatalf("a %s request that should have found no slot free runs koto", kind)
				return 0
			}
		}
		// Those that found no slot free answer at once.
		for range sessions - (limit - loops) {
			if code := answered(); code != http.StatusServiceUnavailable {
				t.Errorf("with every slot taken, a %s request got %d", kind, code)
			}
		}
		w.until("every "+kind+" read that has a slot to run", func() bool { n, _, _ := k.now(kind); return n >= limit })
		running, most, _ := k.now(kind)
		if running != limit || most != limit {
			t.Errorf("%d %s reads run at once and %d did at most, want %d", running, kind, most, limit)
		}
		letGo[kind]()
		for range limit - loops {
			if code := answered(); code != http.StatusOK {
				t.Errorf("a %s request that had a slot got %d", kind, code)
			}
		}
	}
	w.until("the loop to have every answer", func() bool {
		for i := range sessions {
			if e := w.entry(fmt.Sprintf("d%d", i+1)); e.WaitAnswer == nil || e.ModeAnswer == nil || e.ModeAnswer.Status != pagedata.ModeInteractive {
				return false
			}
		}
		return true
	})
	for kind, limit := range map[string]int{"wait": WaitSlots, "mode": ModeSlots} {
		if _, most, _ := k.now(kind); most != limit {
			t.Errorf("%d %s reads ran at once at most, want %d", most, kind, limit)
		}
	}
}
