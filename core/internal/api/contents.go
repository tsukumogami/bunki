package api

import (
	"context"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/needs"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

const (
	// ContentSecondLook is how long after koto had no content for an ask it's
	// looked for once more. The tool that raises an ask stores its content in a
	// second koto run, so an ask read between the two has none yet.
	ContentSecondLook = time.Minute
	// ContentRetry is how long after a failed content read the next needs
	// answer that lists the ask may start another.
	ContentRetry = 5 * time.Minute
	// ContentsKept is how many asks' contents are kept at once. An ask past
	// it is unreadable until another one goes.
	ContentsKept = 512
	// ContentUnheard is how long no needs answer has listed an ask before it
	// may be dropped to make room. The tree of a session that left the list is
	// never read again, so no answer says its asks are gone.
	ContentUnheard = time.Hour
)

// needContents holds each listed ask's content, by the ask's identity, and is
// the one place that decides when koto reads one. The rule it keeps: a
// content koto gave is read once for as long as its ask is listed, and no
// page load or refresh reads it again.
//
// The needs route's koto read, which the watch loop's is too, hands each
// answer to heard, once per koto read, however many share it. An identity it
// doesn't hold is put in line, and one at a time each is read in the background,
// so no answer waits for a content and many asks never start many kotos. After
// that:
//
//   - read and not_shown are final;
//   - none is read once more ContentSecondLook later, on this type's own
//     timer, and is final then. Until that second look an ask raised less than
//     ContentSecondLook before the read stays reading, since its content may
//     still be on its way, and an older one says it has none;
//   - unreadable is read again by the first needs answer that lists the ask
//     ContentRetry or later after the failure.
//
// An ask is dropped once every tree that listed it has had a complete answer
// without it, or, when there's no room for a new one, once no answer has listed
// it for ContentUnheard. Nothing is written down: a restarted core reads each ask once
// again.
type needContents struct {
	// koto runs the read; without one every content is unreadable.
	koto          needs.ContentReader
	now           func() time.Time
	second, retry time.Duration
	kept          int
	// changed is told the identity of each ask whose read ended, unless it's
	// nil. It takes the watch loop's lock, and the loop calls of while it holds
	// that, so changed is called without mu. stop waits for it.
	changed func(identity string)

	// mu guards everything below. reading is set while the one goroutine that
	// reads runs, cancel ends its read, and running counts it for stop.
	mu       sync.Mutex
	asks     map[string]*askContent
	line     []*askContent
	reading  bool
	stopping bool
	cancel   context.CancelFunc
	running  sync.WaitGroup
}

// askContent is what's held for one ask.
type askContent struct {
	id kotorun.NeedID
	// need is the ask as the last needs answer that lists it gave it, and raiser
	// the session that raised it, empty when its name isn't one koto takes.
	need   pagedata.Need
	raiser kotorun.SessionName
	raised time.Time
	// heard is when a needs answer last listed the ask.
	heard   time.Time
	content pagedata.NeedContent
	// under are the anchors whose last complete answer, or one since, listed
	// the ask.
	under map[string]bool
	// queued is set from when the ask is put in line until its read ends.
	queued bool
	// looked is set once the ask had no content and is owed its second look.
	looked bool
	again  *time.Timer
	failed time.Time
}

func newNeedContents() *needContents {
	return &needContents{now: time.Now, second: ContentSecondLook, retry: ContentRetry, kept: ContentsKept, asks: map[string]*askContent{}}
}

// heard takes a needs answer for the tree under anchor. life ends the reads
// it starts.
func (c *needContents) heard(life context.Context, anchor string, a needs.Answer) {
	if a.Status != pagedata.NeedsOK {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.koto == nil || c.stopping {
		return
	}
	now := c.now()
	// Every ask held is marked before any is added, so making room for a new
	// one never drops one this answer lists.
	listed := map[string]bool{}
	for _, ask := range a.Asks {
		key := ask.ID.Arg()
		listed[key] = true
		if e := c.asks[key]; e != nil {
			e.heard = now
		}
	}
	for i, ask := range a.Asks {
		key := ask.ID.Arg()
		e := c.asks[key]
		if e == nil {
			if len(c.asks) >= c.kept && !c.makeRoom(now) {
				continue
			}
			e = &askContent{id: ask.ID, raised: now.Add(-ask.Age), heard: now, content: pagedata.NeedContent{Status: pagedata.ContentReading}, under: map[string]bool{}}
			c.asks[key] = e
			c.queue(life, e)
		}
		e.under[anchor] = true
		if i < len(a.Needs) {
			e.need = a.Needs[i]
			for _, name := range a.Raisers {
				if name.Arg() == e.need.RaisedBy.Name {
					e.raiser = name
				}
			}
		}
		if e.content.Status == pagedata.ContentUnreadable && now.Sub(e.failed) >= c.retry {
			c.queue(life, e)
		}
	}
	if a.Unread || a.FamilyUnread {
		return
	}
	for key, e := range c.asks {
		if !e.under[anchor] || listed[key] {
			continue
		}
		delete(e.under, anchor)
		if len(e.under) == 0 {
			c.drop(key, e)
		}
	}
}

// makeRoom drops the asks no answer has listed for ContentUnheard, and says
// whether that made room for one more. The caller holds mu.
func (c *needContents) makeRoom(now time.Time) bool {
	for key, e := range c.asks {
		if now.Sub(e.heard) >= ContentUnheard {
			c.drop(key, e)
		}
	}
	return len(c.asks) < c.kept
}

// drop forgets e, held under key. The caller holds mu.
func (c *needContents) drop(key string, e *askContent) {
	if e.again != nil {
		e.again.Stop()
	}
	delete(c.asks, key)
}

// queue puts e in line, once, and starts the reads when none runs. The caller
// holds mu.
func (c *needContents) queue(life context.Context, e *askContent) {
	if e.queued || c.stopping {
		return
	}
	e.queued = true
	c.line = append(c.line, e)
	if c.reading {
		return
	}
	if life == nil {
		life = context.Background()
	}
	ctx, cancel := context.WithCancel(life)
	c.reading, c.cancel = true, cancel
	c.running.Add(1)
	go c.readLine(life, ctx, cancel)
}

// readLine reads the asks in line, one at a time, until none is left.
func (c *needContents) readLine(life, ctx context.Context, cancel context.CancelFunc) {
	defer c.running.Done()
	defer cancel()
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(c.line) > 0 && !c.stopping && ctx.Err() == nil {
		e := c.line[0]
		c.line = c.line[1:]
		if c.asks[e.id.Arg()] != e {
			continue // dropped while it waited
		}
		c.mu.Unlock()
		content := c.read(ctx, e.id)
		c.mu.Lock()
		e.queued = false
		// A read ended by the server stopping says nothing about the ask.
		if ctx.Err() == nil && c.asks[e.id.Arg()] == e {
			c.took(life, e, content)
			if c.changed != nil {
				c.mu.Unlock()
				c.changed(e.id.Arg())
				c.mu.Lock()
			}
		}
	}
	c.reading = false
}

// read runs koto once. A panic here would stop the server, so it's a failed
// read instead.
func (c *needContents) read(ctx context.Context, id kotorun.NeedID) (content pagedata.NeedContent) {
	defer func() {
		if recover() != nil {
			content = pagedata.NeedContent{Status: pagedata.ContentUnreadable}
		}
	}()
	return needs.ReadContent(ctx, c.koto, id)
}

// took keeps what a read of e found, or owes e its second look. The caller
// holds mu.
func (c *needContents) took(life context.Context, e *askContent, content pagedata.NeedContent) {
	now := c.now()
	if content.Status == pagedata.ContentNone && !e.looked {
		e.looked = true
		if now.Sub(e.raised) >= c.second {
			e.content = content
		}
		e.again = time.AfterFunc(c.second, func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.asks[e.id.Arg()] == e {
				c.queue(life, e)
			}
		})
		return
	}
	e.content, e.failed = content, now
}

// fill gives each need of a document its content as it stands, and each option
// the page may answer with its key.
func (c *needContents) fill(list []pagedata.Need) {
	for i := range list {
		list[i].Content, _ = c.of(list[i].Identity)
		list[i] = needs.Offer(list[i])
	}
}

// ask is the ask with this identity in the tree under anchor, as the page was
// last given it, with its content and its options' keys. ok is false when the
// tree's last answer didn't list it.
func (c *needContents) ask(anchor, identity string) (id kotorun.NeedID, raiser kotorun.SessionName, need pagedata.Need, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.asks[identity]
	if e == nil || !e.under[anchor] {
		return kotorun.NeedID{}, kotorun.SessionName{}, pagedata.Need{}, false
	}
	need = e.need
	need.Content = e.content
	return e.id, e.raiser, needs.Offer(need), true
}

// of is the content of the ask with this identity as it stands, and whether one
// is held. One that isn't held yet reads as reading, unless there's no koto to
// read it or no room to keep it.
func (c *needContents) of(identity string) (content pagedata.NeedContent, held bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch e := c.asks[identity]; {
	case e != nil:
		return e.content, true
	case c.koto == nil || len(c.asks) >= c.kept:
		return pagedata.NeedContent{Status: pagedata.ContentUnreadable}, false
	}
	return pagedata.NeedContent{Status: pagedata.ContentReading}, false
}

// stop refuses new reads, ends the one in flight, which kills its koto, and
// waits for it to end.
func (c *needContents) stop() {
	c.mu.Lock()
	c.stopping = true
	c.line = nil
	if c.cancel != nil {
		c.cancel()
	}
	for _, e := range c.asks {
		if e.again != nil {
			e.again.Stop()
		}
	}
	c.mu.Unlock()
	c.running.Wait()
}
