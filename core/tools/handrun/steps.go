package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// fault is why a step or the removal failed, or "" when it didn't. It goes into
// the record, which is public, so it's always one of this package's own sentences:
// never a path, a session's name, a line of a conversation or what a program
// printed.
type fault string

// step is one step of the run, and the entries of docs/window-list.md it
// covers. An entry two steps cover passes only when both do.
type step struct {
	n       int
	entries []string
	needs   int // the step whose result it can't do without, or 0
	do      func(*hand, context.Context) fault
}

// questionStep is the step that also gets what countNext finds.
const questionStep = 3

// allSteps are what decides whether the run passes. The removal after them
// isn't one: it runs whatever they gave.
var allSteps = []step{
	{1, []string{"start-a-session", "see-workspace-sessions"}, 0, (*hand).start},
	{2, []string{"answer-a-question"}, 1, (*hand).choose},
	{questionStep, []string{"answer-in-the-terminal"}, 1, (*hand).question},
	{4, []string{"choose-how-it-runs"}, 0, (*hand).runAs},
	{5, []string{"tell-session-state", "answer-a-permission-request"}, 1, (*hand).allow},
	{6, []string{"hold-a-message"}, 5, (*hand).hold},
	{7, []string{"answer-a-permission-request"}, 1, (*hand).deny},
	{8, []string{"send-a-message", "read-a-conversation"}, 1, (*hand).message},
	{9, []string{"interrupt-a-session"}, 1, (*hand).interrupt},
	{10, []string{"decline-with-a-message"}, 1, (*hand).decline},
	{11, []string{"follow-workflow-steps"}, 1, (*hand).koto},
	{12, []string{"keep-sessions-after-quitting"}, 1, (*hand).restart},
}

// hand is a run under way.
type hand struct {
	*tool
	data       string // bunki-core's data folder
	script     string // hold.sh
	name       string // what the session is dispatched as
	core       *core
	session    session
	dispatched bool // niwa was asked to start the session, whatever came of it
	refused    bool // niwa answered that it started none
	unnamed    bool // niwa answered that it started one and can't say which
	asked      []int
	allowed    map[int]bool
	sent       []string  // every message bunki was asked to send or hold
	unanswered bool      // bunki gave no answer to one of them
	prompt     string    // the last prompt a read of the conversation showed, by its id
	viewed     time.Time // when the conversation was last read as the page reads an open one
	next       nextCount
	results    map[int]fault
	removed    removal
	over       fault // why no further step is tried
	unread     fault // what the look being taken couldn't read or find, or ""
	notes      []string
	quoted     []string  // niwa's own words, as last printed
	from       time.Time // when the limits began to count
}

// holds is how many commands the steps ask for. holdScript names each number
// it takes, so the two change together. A RUN message asks for each of the
// first four, and the first prompt for the rest: one ahead of the question on
// bunki's card, and one for each option of that question.
const (
	holds = 7

	beforeCard = 5
	notPicked  = 6
	picked     = 7
)

// holdScript is the one command the session is asked to run. It says it runs
// by making a file, and ends when this run lets go of it, when this run's
// folder is gone, or after two minutes.
const holdScript = `#!/bin/sh
dir=$(cd "$(dirname "$0")" && pwd) || exit 1
case $1 in 1|2|3|4|5|6|7) ;; *) exit 64 ;; esac
: >"$dir/started-$1"
i=0
while [ -d "$dir" ] && [ ! -e "$dir/release-$1" ] && [ "$i" -lt 240 ]; do
  sleep 0.5
  i=$((i + 1))
done
if [ -d "$dir" ]; then : >"$dir/ended-$1"; fi
`

// namePrefix starts the name the session is dispatched as. The session waits at
// prompts that this run answers, so its name tells whoever finds it in a list to
// leave them alone. With eight digits after it the name is 39 characters, and
// niwa cuts one at 40. scripts/check-window-record.sh knows the prefix too.
const namePrefix = "throwaway_dont_approve_handrun_"

// newHand makes a run, whose limits count from now, bunki-core's start
// included.
func newHand(t *tool) (*hand, error) {
	var digits [4]byte
	if _, err := rand.Read(digits[:]); err != nil {
		return nil, errors.New("the session's name couldn't be made")
	}
	h := &hand{tool: t, data: dataDir(t.work), script: filepath.Join(t.work, "hold.sh"), from: t.clock.Now(),
		name: namePrefix + hex.EncodeToString(digits[:]), allowed: map[int]bool{}, results: map[int]fault{}}
	if err := os.Mkdir(h.data, 0o700); err != nil {
		return nil, errors.New("this run's folder can't be written")
	}
	if err := os.WriteFile(h.script, []byte(holdScript), 0o700); err != nil {
		return nil, errors.New("this run's folder can't be written")
	}
	return h, nil
}

// niwaLine starts the line niwa puts ahead of a message it delivers, with an
// empty line between the two.
const niwaLine = "This turn resumes your session to deliver a new message:"

// firstPrompt tells the session how to act on cue for the whole run. It opens
// with what a person who finds the session has to know.
func (h *hand) firstPrompt() string {
	return `This is a throwaway session, started by an automated check of a desktop app, which tries to remove it at the end. The check itself answers every permission request and question here, so nobody else should approve or answer one.

Follow these rules in every turn, and use no tool except where they say so.

A line that starts with "` + niwaLine + `" can stand ahead of a message, with an empty line after it. It isn't part of the message and changes nothing about how you answer: act on the message below it, and never repeat the line.

When a message is the word RUN and a number, use the Bash tool to run exactly this command in the foreground, with that number in place of N, and nothing else:
` + h.script + ` N
When it ends, reply DONE. If it's refused, don't try again and don't do anything else: reply REFUSED.

To any other message, reply with the word GOT, one space and that message, and nothing else.

Now, and in this first turn only, do these four things in order, with no reply in between.

First, use the Bash tool to run exactly this command in the foreground, and nothing else:
` + h.command(beforeCard) + `

Second, when it has ended, use your tool for asking the person a question to ask one question with two options, labelled exactly ` + otherOption + ` and ` + pickedOption + `, in that order, and wait for the answer.

Third, run one more command in the same way, the one that goes with the option the person picked. For ` + otherOption + ` it's:
` + h.command(notPicked) + `
For ` + pickedOption + ` it's:
` + h.command(picked) + `

Fourth, when that has ended, use the same tool to ask one more question, with two options labelled as you like, and wait for the answer.

If a tool is refused, or a question ends with no answer, don't try again and don't do anything else: reply REFUSED.`
}

// command is the n-th command the session is asked for.
func (h *hand) command(n int) string { return fmt.Sprintf("%s %d", h.script, n) }

func (h *hand) file(what string, n int) string {
	return filepath.Join(h.work, fmt.Sprintf("%s-%d", what, n))
}

func (h *hand) has(what string, n int) bool {
	_, err := os.Lstat(h.file(what, n))
	return err == nil
}

// release lets go of the n-th command.
func (h *hand) release(n int) { _ = os.WriteFile(h.file("release", n), nil, 0o600) }

// unrelease has the n-th command wait again to be let go, before the session
// is asked for it once more.
func (h *hand) unrelease(n int) fault {
	if err := os.Remove(h.file("release", n)); err != nil && !os.IsNotExist(err) {
		return stillFree
	}
	return ""
}

func (h *hand) releaseAll() {
	for n := 1; n <= holds; n++ {
		h.release(n)
	}
}

// runSteps takes the steps in order. steps ends at the steps' own time limit
// and run at a signal too.
func (h *hand) runSteps(steps, run context.Context) {
	for _, s := range allSteps {
		switch {
		case h.over != "":
			h.results[s.n] = "not tried: " + h.over
		case s.needs != 0 && h.results[s.needs] != "":
			h.results[s.n] = fault(fmt.Sprintf("not tried: step %d, which it depends on, failed", s.needs))
		default:
			h.say("step %d: %s", s.n, strings.Join(s.entries, ", "))
			f := s.do(h, steps)
			if steps.Err() != nil && h.over == "" {
				h.over = "the time for the steps was over"
				if run.Err() != nil {
					h.over = "the run was stopped"
				}
				if f != "" && h.dispatched {
					f = "cut short: " + h.over
				}
			}
			h.results[s.n] = f
		}
	}
}

// The faults more than one step can end with.
const (
	noAnswer   fault = "bunki didn't show the session"
	notListed  fault = "at the last look, bunki's list didn't hold the session"
	unasked    fault = "a command ran with no request, so nothing after it could be told apart"
	strange    fault = "the session asked for something other than the command it was given, and was denied"
	notReady   fault = "the session didn't come back to the person's turn"
	noCard     fault = "no request showed for the command"
	stillFree  fault = "the file that lets the command end couldn't be removed, so the command wasn't asked for again"
	notSent    fault = "bunki didn't answer that the message was delivered"
	notApplied fault = "the answer to the request didn't reach the session"
)

func (h *hand) seconds() int { return int(h.lim.reply / time.Second) }

func (h *hand) noReply(to string) fault {
	return fault(fmt.Sprintf("no reply to %s within %d seconds", to, h.seconds()))
}

// until looks until done, or gives late once the limit is over. A look that
// returns a fault ends it at once. When the last look couldn't read what it
// looks at, late would claim something nobody saw, so that's said instead.
func (h *hand) until(ctx context.Context, limit time.Duration, late fault, look func() (bool, fault)) fault {
	end := h.clock.Now().Add(limit)
	for {
		h.unread = ""
		done, f := look()
		if f != "" || done {
			return f
		}
		if !h.clock.Now().Before(end) || h.clock.Sleep(ctx, h.lim.poll) != nil {
			if h.unread != "" {
				return h.unread
			}
			return late
		}
	}
}

// start dispatches the session and waits for bunki to list it. The name is
// printed before niwa is asked, so that a session is never left with nothing
// to find it by. A run stopped by then doesn't ask, and has nothing to remove.
func (h *hand) start(ctx context.Context) fault {
	if ctx.Err() != nil {
		return "the run was stopped before the session was started"
	}
	h.say("starting one session, named %s", h.name)
	h.dispatched = true
	// Told to stop early enough to be over when the steps' time is.
	asking, cancel := h.clock.WithDeadline(ctx, h.from.Add(h.lim.steps-rollback))
	defer cancel()
	out, code, err := h.niwa.call(asking, h.root, dispatchStdin(h.searchPath, h.data), dispatchCommand(h.name, h.firstPrompt()))
	if err != nil {
		return "niwa didn't finish starting the session"
	}
	if no, ok := refusalIn(out); ok {
		switch no.Reason {
		case "session-unknown": // always after the session was launched
			h.unnamed = true
			return h.refuse("niwa started the session but couldn't say which it is", no)
		case "failed": // any error with no reason of its own, before the launch or after it
			h.say("niwa answered only that it failed, which doesn't say whether it had started the session")
			return h.refuse("niwa failed while it was starting the session", no)
		}
		h.refused = true
		return h.refuse("niwa refused to start the session", no)
	}
	var doc struct {
		Schema  string `json:"schema"`
		Session struct {
			DispatchID   string `json:"dispatch_id"`
			SessionID    string `json:"session_id"`
			InstancePath string `json:"instance_path"`
		} `json:"session"`
	}
	if json.Unmarshal(out, &doc) != nil || doc.Schema != "niwa.dispatch/v1" || code != 0 || !idForm.MatchString(doc.Session.SessionID) {
		return "niwa didn't answer with a started session's id"
	}
	h.session = session{task: doc.Session.DispatchID, id: doc.Session.SessionID, path: doc.Session.InstancePath}
	if h.session.task == "" {
		h.session.task = h.session.id
	}
	h.say("started session %s; to remove it by hand, run these in its workspace: niwa stop -- %s, then niwa cleanup -- %s",
		h.session.id, h.session.id, h.session.id)
	return h.until(ctx, h.lim.reply, "bunki didn't list the session under its id and the name niwa made", func() (bool, fault) {
		e, err := h.entry(ctx)
		return err == nil && e != nil && listedAs(h.name, e.Name), ""
	})
}

// idForm is a session id as bunki takes it.
var idForm = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

// runAs reads how a session can run, and holds the skills offered to the
// folders of the shirabe this machine has: bunki offers each of them, and
// nothing else. A folder is a skill when it holds a SKILL.md.
func (h *hand) runAs(ctx context.Context) fault {
	var doc struct {
		Options []struct {
			ID string `json:"id"`
		} `json:"options"`
	}
	if err := h.core.do(ctx, http.MethodGet, "api/run-as", nil, &doc); err != nil {
		return "bunki didn't say how a session can run"
	}
	dir := filepath.Join(h.versions.shirabePath, "skills")
	folders, err := os.ReadDir(dir)
	if err != nil {
		return "the installed shirabe's skills can't be read"
	}
	installed := map[string]bool{}
	for _, folder := range folders {
		if _, err := os.Stat(filepath.Join(dir, folder.Name(), "SKILL.md")); err == nil {
			installed[folder.Name()] = true
		}
	}
	plain, offered := false, map[string]bool{}
	for _, o := range doc.Options {
		name, ok := strings.CutPrefix(o.ID, "shirabe:")
		if !ok {
			plain = plain || strings.HasPrefix(o.ID, "plain")
			continue
		}
		if !installed[name] {
			return "bunki offers a skill the installed shirabe doesn't have"
		}
		offered[name] = true
	}
	switch {
	case !plain:
		return "bunki doesn't offer a plain request"
	case len(installed) == 0:
		return "the installed shirabe has no skills to offer"
	case len(offered) != len(installed):
		return "bunki doesn't offer every skill of the installed shirabe"
	}
	return ""
}

// ready brings the session to the person's turn, whatever an earlier step
// left: it lets go of every command asked for so far, denies a request that
// still stands and ends a question with a message. That one goes through niwa, not
// bunki: it stands for the person answering in the terminal, where bunki declines
// nothing. It has to reach the session once and no more, which is counted here, at the person's
// turn, and again in countNext. Each step that sends starts here but
// hold, whose message has to be held behind a command that is still running.
func (h *hand) ready(ctx context.Context) fault {
	for _, n := range h.asked {
		h.release(n)
	}
	declined, before := false, 0
	return h.until(ctx, h.lim.reply, notReady, func() (bool, fault) {
		// A session just started or woken can read as at the person's turn until
		// its prompt arrives, so the mark counts only for a prompt seen before it.
		seen := h.prompt
		e, err := h.entry(ctx)
		if err != nil || e == nil {
			return false, ""
		}
		doc, err := h.whole(ctx)
		if err != nil {
			return false, ""
		}
		if doc.Card != nil {
			h.answer(ctx, doc.Card.ID, "deny")
			if !h.known(doc.Card) {
				return false, strange
			}
			return false, ""
		}
		if e.Mark == pagedata.MarkWaiting && e.Wait != nil && !declined {
			before = arrivals(doc.Items, next)
			if h.next.sent == 0 {
				h.next.before = before
			}
			declined = true
			// Before one more is sent, since one too many of the last would
			// make up for this one if it's lost.
			h.tooMany(doc.Items)
			h.next.sent++
			return false, h.endQuestion(ctx)
		}
		if declined && arrivals(doc.Items, next) <= before {
			return false, "" // its own turn hasn't shown yet
		}
		if e.Mark != pagedata.MarkYourTurn || h.prompt != seen || !replied(doc.Items) {
			return false, ""
		}
		h.tooMany(doc.Items)
		h.next.unneeded = h.next.sent == 0
		return true, ""
	})
}

// replied reports whether bunki shows an end of the last prompt's turn: its
// closing message, or that it has none. bunki shows one or the other after a
// turn that is still going too, so only a mark read once the prompt showed can
// say that the turn is over.
func replied(items []pagedata.Item) bool {
	for _, item := range slices.Backward(items) {
		switch item.Kind {
		case pagedata.KindClosing, pagedata.KindNoClosing:
			return true
		case pagedata.KindPrompt:
			return false
		}
	}
	return false
}

// got reports whether the conversation holds a prompt with text and, after
// it, the reply the first prompt asks for.
func got(items []pagedata.Item, text string) bool {
	at := lastPrompt(items, text)
	if at < 0 {
		return false
	}
	return slices.ContainsFunc(items[at+1:], func(item pagedata.Item) bool {
		return (item.Kind == pagedata.KindClosing || item.Kind == pagedata.KindMessage) && strings.Contains(item.Text, "GOT "+text)
	})
}

// lastPrompt is where the last prompt holding text is, or -1. niwa may put
// words of its own around a message, so it's looked for inside the prompt.
func lastPrompt(items []pagedata.Item, text string) int {
	for i, item := range slices.Backward(items) {
		if item.Kind == pagedata.KindPrompt && strings.Contains(item.Text, text) {
			return i
		}
	}
	return -1
}

// prompts counts the prompts that hold text.
func prompts(items []pagedata.Item, text string) int {
	n := 0
	for _, item := range items {
		if item.Kind == pagedata.KindPrompt && strings.Contains(item.Text, text) {
			n++
		}
	}
	return n
}

// waitReply waits for the session to answer text. A request that shows
// meanwhile is one nobody asked for, so it's denied.
func (h *hand) waitReply(ctx context.Context, text string) fault {
	return h.waitReplyOr(ctx, text, func() fault { return "" })
}

// waitReplyOr is waitReply that also ends with the fault or gives, asked at
// each look that finds no reply.
func (h *hand) waitReplyOr(ctx context.Context, text string, or func() fault) fault {
	return h.until(ctx, h.lim.reply, h.noReply(text), func() (bool, fault) {
		doc, err := h.conversation(ctx)
		if err != nil {
			return false, or()
		}
		if doc.Card != nil && !h.known(doc.Card) {
			h.answer(ctx, doc.Card.ID, "deny")
			return false, strange
		}
		if got(doc.Items, text) {
			return true, ""
		}
		return false, or()
	})
}

// onlyAsks reports whether a request is for exactly command and nothing more:
// Bash, its whole text shown, and beside the command at most a one-line
// description, a time limit and a word that it runs in the foreground. A call
// that would leave the sandbox, run in the background or carry a field bunki
// doesn't know has another line, and is not the one asked for.
func onlyAsks(card *pagedata.Card, command string) bool {
	if card.Tool != "Bash" || card.Shortened || card.FullText != "" || card.TouchesBunki {
		return false
	}
	if card.Text == command {
		return true
	}
	rest := strings.TrimPrefix(card.Text, "Runs in the background: no\n\n")
	rest, ok := strings.CutPrefix(rest, "Command:\n$ "+command)
	return ok && besideForm.MatchString(rest)
}

var besideForm = regexp.MustCompile(`^(\n\n(Timeout: [0-9]+ ms|Description: [^\n]*|Timeout: [0-9]+ ms\nDescription: [^\n]*))?$`)

// known reports whether a request is for a command this run asked for and
// hasn't allowed yet.
func (h *hand) known(card *pagedata.Card) bool {
	return slices.ContainsFunc(h.asked, func(n int) bool {
		return !h.allowed[n] && onlyAsks(card, h.command(n))
	})
}

// ran reports, and remembers, that a command started before it was allowed:
// the person's own rules let it, so no later step could tell what an answer
// did.
func (h *hand) ran(n int) bool {
	if !h.allowed[n] && h.has("started", n) {
		h.over = unasked
		return true
	}
	return false
}

// ask has the session run the n-th command and returns the request it raises,
// checked to be that command and nothing else. A session that ended its turn
// without asking is told once more.
func (h *hand) ask(ctx context.Context, n int) (*pagedata.Card, fault) {
	if f := h.ready(ctx); f != "" {
		return nil, f
	}
	h.asked = append(h.asked, n)
	text := fmt.Sprintf("RUN %d", n)
	var card *pagedata.Card
	f := h.twice(ctx, text, func(over func([]pagedata.Item) bool) (bool, fault) {
		if h.ran(n) {
			return false, unasked
		}
		doc, err := h.conversation(ctx)
		if err != nil {
			return false, ""
		}
		if doc.Card != nil {
			if !onlyAsks(doc.Card, h.command(n)) {
				h.answer(ctx, doc.Card.ID, "deny")
				return false, strange
			}
			card = doc.Card
			return true, ""
		}
		if over(doc.Items) {
			return false, noCard
		}
		return false, ""
	}, noCard, func() fault { return h.unrelease(n) })
	return card, f
}

// turn looks for what should come in the turn that a prompt holding text
// starts, before being how many such prompts there were already.
//
// over tells look whether that turn has ended. The mark is read after the items
// look brings, so what should come can do so between the two. over is therefore
// true only when the look just before found the turn ended as well: what this
// look read, it read after that mark.
func (h *hand) turn(ctx context.Context, text string, before int, late fault, look func(over func([]pagedata.Item) bool) (bool, fault)) fault {
	ended := false
	return h.until(ctx, h.lim.reply, late, func() (bool, fault) {
		endedBefore := ended
		ended = false
		return look(func(items []pagedata.Item) bool {
			if prompts(items, text) <= before || !replied(items) {
				return false
			}
			e, err := h.entry(ctx)
			ended = err == nil && e != nil && e.Mark == pagedata.MarkYourTurn
			return ended && endedBefore
		})
	})
}

// question looks for the second question the first prompt asks for, which bunki
// leaves to the session's terminal when no page that draws questions is open.
// choose reads as such a page does, so this first waits until bunki no longer
// counts the conversation as open, and only then lets go of the command ahead
// of the question. When choose failed with the first question still open, that
// one goes to the terminal by then and is the one found here, which shows the
// same thing. The question is asked for in the first prompt and nowhere else,
// since a hook on the machine can refuse the question tool in a turn that a
// delivered message starts. So nothing is sent here, and it's tried once. A
// question that opens later is ended by the next step that calls ready. How
// often the message that ends one arrived is part of this step's result:
// countNext adds it once the steps are over.
func (h *hand) question(ctx context.Context) fault {
	const (
		none fault = "the session ended its first turn without a question open, so bunki had none to show"
		// The last look can be the first to find the turn ended, so this doesn't
		// say that it hadn't.
		late fault = "within the time, bunki showed neither a question with its notice and attach command nor a confirmed end of the first turn"
		held fault = "bunki held the question for its card, though this run no longer had the conversation open"
	)
	if !h.viewed.IsZero() {
		if left := h.viewed.Add(h.lim.lapse).Sub(h.clock.Now()); left > 0 && h.clock.Sleep(ctx, left) != nil {
			return late
		}
	}
	for _, n := range h.asked {
		h.release(n)
	}
	return h.turn(ctx, "", 0, late, func(over func([]pagedata.Item) bool) (bool, fault) {
		doc, talkErr := h.conversation(ctx)
		if talkErr == nil && doc.Card != nil {
			h.answer(ctx, doc.Card.ID, "deny")
			if h.known(doc.Card) { // one that choose gave up waiting for
				return false, ""
			}
			return false, strange
		}
		// bunki has no conversation for a session it doesn't list, so the list
		// is read either way, and says which of the two it was.
		e, err := h.entry(ctx)
		if err == nil && e == nil {
			h.unread = notListed
		}
		if talkErr != nil || err != nil || e == nil {
			return false, ""
		}
		// bunki gives the notice for a question on its card too. One that choose
		// left there goes to the terminal in a moment.
		if doc.Question != nil {
			h.unread = held
			return false, ""
		}
		if e.Mark == pagedata.MarkWaiting && e.Wait != nil && e.Wait.Kind == pagedata.WaitQuestion &&
			doc.Notice != nil && doc.Notice.Kind == pagedata.WaitQuestion && doc.Notice.Attach != "" {
			return true, ""
		}
		if over(doc.Items) {
			return false, none
		}
		return false, ""
	})
}

// twice sends text and looks for what should follow, as turn does. When the
// session ends that turn without it, late is what look returns, and text is
// sent once more; the record then says so.
//
// again, when there is one, runs once ready has let go of every command and
// before text is sent once more. A fault from it ends the step.
func (h *hand) twice(ctx context.Context, text string, look func(over func([]pagedata.Item) bool) (bool, fault), late fault, again func() fault) fault {
	var f fault
	for try := 1; try <= 2; try++ {
		// niwa can answer before the session has written the message down, and
		// until then the turn before still reads as the last one, ended. So
		// the turn counts only once there's a prompt with text more than there
		// was: a message sent before can hold the same words.
		before := 0
		if f := h.until(ctx, h.lim.reply, noAnswer, func() (bool, fault) {
			doc, err := h.conversation(ctx)
			before = prompts(doc.Items, text)
			return err == nil, ""
		}); f != "" {
			return f
		}
		if f := h.send(ctx, text, now); f != "" {
			return f
		}
		if try == 2 {
			h.notes = append(h.notes, fmt.Sprintf("The session didn't follow %s in time, so it was sent once more.", text))
		}
		f = h.turn(ctx, text, before, late, look)
		if f != late || try == 2 || ctx.Err() != nil {
			return f
		}
		if r := h.ready(ctx); r != "" {
			return late
		}
		if again != nil {
			if f := again(); f != "" {
				return f
			}
		}
	}
	return f
}

// allow covers the state a request puts the session in and the answer that
// lets it go on.
func (h *hand) allow(ctx context.Context) fault {
	card, f := h.ask(ctx, 1)
	if f != "" {
		return f
	}
	f = h.until(ctx, h.lim.reply, "the session with a request wasn't shown waiting on it", func() (bool, fault) {
		e, err := h.entry(ctx)
		return err == nil && e != nil && e.Mark == pagedata.MarkWaiting && e.Wait != nil &&
			e.Wait.Kind == pagedata.WaitPermission && e.Wait.Card, ""
	})
	if f != "" {
		return f
	}
	if f := h.letRun(ctx, card, 1); f != "" {
		return f
	}
	return h.until(ctx, h.lim.reply, "the session running the allowed command wasn't shown working", func() (bool, fault) {
		e, err := h.entry(ctx)
		return err == nil && e != nil && e.Mark == pagedata.MarkWorking, ""
	})
}

// letRun allows the request for the n-th command and waits for it to start.
func (h *hand) letRun(ctx context.Context, card *pagedata.Card, n int) fault {
	if h.ran(n) {
		return unasked
	}
	h.allowed[n] = true
	if !h.answer(ctx, card.ID, "allow") {
		return notApplied
	}
	return h.until(ctx, h.lim.reply, "the allowed command didn't start", func() (bool, fault) {
		return h.has("started", n), ""
	})
}

// hold leaves a message for the end of the turn that runs the first command,
// and restarts bunki-core while it's held. Any failure of it ends the run: the
// message may still be waiting, since bunki goes on trying one that niwa refuses
// as busy or with concurrency, and nothing more may be sent while it does.
func (h *hand) hold(ctx context.Context) (failed fault) {
	defer func() {
		// Steps cut short have ended the run already, in words of their own.
		if failed != "" && ctx.Err() == nil && h.over == "" {
			h.over = failed
		}
	}()
	const text = "PING1"
	if h.send(ctx, text, atTurnEnd) != "" {
		return "bunki didn't answer that the message is held"
	}
	if f := h.restartCore(ctx, nil); f != "" {
		return f
	}
	// bunki-core tries a held message now and then, and shows it as being sent
	// until niwa refuses it for now, as it does while the session is busy.
	if f := h.until(ctx, h.lim.reply/4, "the message wasn't still held after the restart", func() (bool, fault) {
		e, err := h.entry(ctx)
		if err == nil && e != nil && e.Held != nil && e.Held.State == pagedata.HeldWaiting && e.Held.Text == text && !h.has("ended", 1) {
			return true, ""
		}
		return false, h.handedBack(ctx, text)
	}); f != "" {
		return f
	}
	h.release(1)
	return h.waitReplyOr(ctx, text, func() fault { return h.handedBack(ctx, text) })
}

// restartCore stops bunki-core, runs between, and starts it again.
func (h *hand) restartCore(ctx context.Context, between func() fault) fault {
	clean := h.stopCore()
	var f fault
	if between != nil && clean {
		f = between()
	}
	if err := h.startCore(ctx); err != nil {
		h.stopCore()
		const f fault = "bunki-core didn't start again"
		if ctx.Err() == nil {
			h.over = f
		}
		return f
	}
	if !clean {
		return "bunki-core didn't stop cleanly"
	}
	return f
}

// deny refuses the second command.
func (h *hand) deny(ctx context.Context) fault {
	card, f := h.ask(ctx, 2)
	if f != "" {
		return f
	}
	if !h.answer(ctx, card.ID, "deny") {
		return notApplied
	}
	f = h.until(ctx, h.lim.reply, "the turn didn't end after the request was denied", func() (bool, fault) {
		if h.has("started", 2) {
			return false, "the denied command ran"
		}
		e, err := h.entry(ctx)
		if err != nil || e == nil || e.Mark != pagedata.MarkYourTurn {
			return false, ""
		}
		doc, err := h.conversation(ctx)
		return err == nil && doc.Card == nil && replied(doc.Items), ""
	})
	return f
}

// message sends one message at the person's turn and reads it and its reply
// back.
func (h *hand) message(ctx context.Context) fault {
	const text = "PING2"
	if f := h.ready(ctx); f != "" {
		return f
	}
	return h.twice(ctx, text, func(over func([]pagedata.Item) bool) (bool, fault) {
		doc, err := h.conversation(ctx)
		if err != nil {
			return false, ""
		}
		if doc.Card != nil {
			h.answer(ctx, doc.Card.ID, "deny")
			return false, strange
		}
		if got(doc.Items, text) {
			return true, ""
		}
		if over(doc.Items) {
			return false, h.noReply(text)
		}
		return false, ""
	}, h.noReply(text), nil)
}

// interrupt sends a message over the third command, which is never let go.
func (h *hand) interrupt(ctx context.Context) fault {
	const text = "PING3"
	card, f := h.ask(ctx, 3)
	if f != "" {
		return f
	}
	if f := h.letRun(ctx, card, 3); f != "" {
		return f
	}
	if f := h.send(ctx, text, interrupt); f != "" {
		return f
	}
	if f := h.waitReply(ctx, text); f != "" {
		return f
	}
	if h.has("ended", 3) {
		return "the command came to its end before the session replied"
	}
	return ""
}

// decline answers the fourth command's request with a message instead.
func (h *hand) decline(ctx context.Context) fault {
	const text = "PING4"
	card, f := h.ask(ctx, 4)
	if f != "" {
		return f
	}
	if f := h.declineWith(ctx, card.ID, text); f != "" {
		return f
	}
	if f := h.until(ctx, h.lim.reply, "bunki still shows the declined request", func() (bool, fault) {
		// The request is gone only from a session bunki still lists.
		e, err := h.entry(ctx)
		if err != nil || e == nil {
			return false, ""
		}
		doc, err := h.conversation(ctx)
		return err == nil && (doc.Card == nil || doc.Card.ID != card.ID), ""
	}); f != "" {
		return f
	}
	if f := h.waitReply(ctx, text); f != "" {
		return f
	}
	if h.has("started", 4) {
		return "the declined command ran"
	}
	return ""
}

// koto reads what bunki asks koto of a session that runs no workflow. bunki
// asks for the mode only at the person's turn, so the session is brought there
// first. bunki gives one status whether koto doesn't know the session or
// answers in a form bunki can't read, so the last two faults name the first
// and don't claim it.
func (h *hand) koto(ctx context.Context) fault {
	if f := h.ready(ctx); f != "" {
		return f
	}
	for _, read := range []struct {
		path string
		good []string
		bad  fault
	}{
		{"/steps", []string{pagedata.StepsNone, pagedata.StepsRunning}, "koto's answer about the steps can't be read"},
		{"/needs", []string{pagedata.NeedsOK}, "koto's answer about the needs can't be read"},
		{"/wait", []string{pagedata.WaitOK, pagedata.WaitUnconfirmed}, "koto's answer about the wait can't be read, as when koto doesn't know the session"},
		{"/mode", []string{pagedata.ModeInteractive, pagedata.ModeNotInteractive}, "koto's answer about the mode can't be read, as when koto doesn't know the session"},
	} {
		var doc struct {
			Status string `json:"status"`
		}
		f := h.until(ctx, h.lim.reply/4, read.bad, func() (bool, fault) {
			return h.task(ctx, http.MethodGet, read.path, nil, &doc) == nil && slices.Contains(read.good, doc.Status), ""
		})
		if f != "" {
			return f
		}
	}
	return ""
}

// restart messages the session through niwa while bunki-core isn't running,
// and looks for the reply once it runs again. A message niwa refuses ends the
// run, and isn't sent in another form.
func (h *hand) restart(ctx context.Context) fault {
	const text = "PONG"
	if f := h.ready(ctx); f != "" {
		return f
	}
	f := h.restartCore(ctx, func() fault {
		done, why, err := h.niwa.act(ctx, h.root, retaskCommand(h.session.id, text))
		switch {
		case err == nil && done:
			return ""
		case why.Reason != "":
			return h.refuse("niwa refused the message sent while bunki-core was stopped", why)
		}
		return "niwa didn't deliver the message sent while bunki-core was stopped"
	})
	if f != "" {
		return f
	}
	return h.waitReply(ctx, text)
}
