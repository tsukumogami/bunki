// Command handrun takes one real session through every "hand:" line of
// docs/window-list.md, removes it and writes what came of each to
// docs/window-hand-run.md, which a release reads. scripts/hand-run.sh builds
// and starts it; nothing else should.
//
// It starts its own bunki-core, from the checkout, on a free port with a data
// folder of its own, dispatches one session through niwa with the arguments
// bunki passes, and drives it through that bunki-core's own routes. Only the
// session it started is ever sent to, stopped or removed, by the id niwa gave
// it. Each niwa command is printed before it first runs, and the first thing
// niwa refuses ends the steps.
//
// Exit 0 is every step passed, and 1 a step failed. Neither says whether the
// session was removed: the record and the output do, and name one that was
// left. 2 is a run with no record of its own: it couldn't run the steps, a
// signal ended them, it can't tell which Claude Code ran the session, or it
// couldn't write the record. The earlier record is then left as it was.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appenv"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// limits are how long each thing may take. Tests shorten them.
type limits struct {
	prepare               time.Duration // the checks, and bunki-core's build
	steps, total          time.Duration // from bunki-core's first start: the steps' end, and the run's
	reply                 time.Duration // a card, a reply, a change of mark
	poll                  time.Duration // between two looks at bunki
	stand, refresh        time.Duration // a question stays on bunki's card before it's answered, read this often
	lapse                 time.Duration // after the page's last read, until bunki no longer counts the conversation as open
	coreStart, coreStop   time.Duration
	repeat                bool          // cleanup is run again while what is in the way can pass by itself
	retryEvery, retryFor  time.Duration // how often then, and for how long at most
	afterRetries          time.Duration // kept free after that, for the last cleanup and for drop
	lookupEvery, lookupIn time.Duration // a list of sessions niwa couldn't give
	drop                  time.Duration // the looks after the cleanup: niwa's list, the folder and bunki's list
	takeBack              time.Duration // taking back what bunki still holds for it
}

// repeatCleanup is the one switch of the only niwa command this program runs
// again after a refusal: the same cleanup, while every reason niwa gives is
// that a program still uses the instance or that the workspace's check before a
// removal kept it. false ends the removal at the first refusal of any kind.
const repeatCleanup = true

// A program of the machine's own setup that starts with every session can use
// the instance for several minutes, and removalWait is how long the removal
// waits for one, or for the workspace's check before a removal. The run's whole
// time follows from it: the steps', the wait, and two minutes, of
// which afterRetries and coreStop keep 80 seconds for what comes after it. So
// after steps that took all their time the wait is whole when the session is
// stopped within 40 seconds, and is cut short by what that takes beyond them.
const (
	stepsTime   = 10 * time.Minute // often five or six, about 40 seconds of it fixed waits, and more on a busy machine
	removalWait = 13 * time.Minute
	totalTime   = stepsTime + removalWait + 2*time.Minute
)

// standOnCard is how long a question stays on bunki's card before this run
// answers it. Don't shorten it to save time. bunki closes a question once two
// readings of the session's status, a second or more apart, don't say that it's
// waiting, and stops holding one when it no longer counts the conversation as
// open, ViewedFor after a read. An answer given at once would come before
// either, and the step would pass on a card that is gone before a person has
// read it. So it's longer than ViewedFor, and well within QuestionTime.
const standOnCard = permreq.ViewedFor + 5*time.Second

var defaults = limits{
	repeat:  repeatCleanup,
	prepare: 5 * time.Minute, steps: stepsTime, total: totalTime,
	reply: time.Minute, poll: 500 * time.Millisecond,
	stand: standOnCard, refresh: 5 * time.Second, lapse: permreq.ViewedFor + 2*time.Second,
	coreStart: 40 * time.Second, coreStop: 20 * time.Second,
	retryEvery: 10 * time.Second, retryFor: removalWait, afterRetries: time.Minute,
	lookupEvery: 2 * time.Second, lookupIn: 10 * time.Second,
	drop: 30 * time.Second, takeBack: 15 * time.Second,
}

// tool is one run's setting.
type tool struct {
	version  string // the bunki version being prepared
	instance string // a folder in the calling session's own instance, absolute
	checkout string // what is built and recorded
	work     string // this run's private folder, removed at the end
	coreBin  string // bunki-core, built into work unless a test brings one
	environ  []string
	out      io.Writer
	clock    clock
	lim      limits

	env        map[string]string // environ, by name
	searchPath []string
	claudeHome string
	niwa       niwa
	kotoPath   string
	root       string // the workspace the session is started in
	commit     string
	versions   versions
}

var (
	versionForm = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$`)
	uuidForm    = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	commitForm  = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// untilSignal is done at the first signal that would end the run: the steps
// end then, and the removal still runs. A second one changes nothing. SIGPIPE
// is taken so that a reader of the output going away can't end the run either.
func untilSignal() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	go func() {
		for range signals {
			cancel()
		}
	}()
	return ctx
}

func main() {
	ctx := untilSignal()
	t := &tool{environ: os.Environ(), out: os.Stdout, clock: realClock{}, lim: defaults}
	if err := t.parse(os.Args[1:]); err != nil {
		if t.work != "" {
			_ = os.RemoveAll(t.work)
		}
		fmt.Fprintf(os.Stderr, "hand-run: %v\nusage: scripts/hand-run.sh <version> [--instance <folder>]\n", err)
		os.Exit(2)
	}
	os.Exit(t.run(ctx))
}

// parse reads the command line: --checkout and --work, which the wrapper
// passes, then what the caller gave it.
func (t *tool) parse(args []string) error {
	flags := flag.NewFlagSet("hand-run", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	checkout := flags.String("checkout", "", "")
	work := flags.String("work", "", "")
	instance := flags.String("instance", "", "")
	var words []string
	// An option that can't be read is reported only once the folder is known,
	// so that it's removed then too.
	var unread error
	for {
		if unread = flags.Parse(args); unread != nil || flags.NArg() == 0 {
			break
		}
		words = append(words, flags.Arg(0))
		args = flags.Args()[1:]
	}
	// The folder is removed at the end, so only one the wrapper made is taken.
	if info, err := os.Lstat(*work); err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 ||
		!filepath.IsAbs(*work) || !strings.HasPrefix(filepath.Base(*work), workPrefix) {
		return errors.New("start this through scripts/hand-run.sh, which makes the folder it works in")
	}
	t.work = *work
	if unread != nil {
		return unread
	}
	if !filepath.IsAbs(*checkout) {
		return errors.New("start this through scripts/hand-run.sh, which names the checkout")
	}
	t.checkout = *checkout
	if len(words) != 1 {
		return errors.New("give the bunki version being prepared, and nothing else but --instance")
	}
	if !versionForm.MatchString(words[0]) {
		return fmt.Errorf("%q isn't <major>.<minor>.<patch>, with an optional -suffix", words[0])
	}
	t.version = words[0]
	t.instance = t.checkout
	if *instance != "" {
		abs, err := filepath.Abs(*instance)
		if err != nil {
			return err
		}
		t.instance = abs
	}
	return nil
}

// workPrefix starts the name of the private folder the wrapper makes.
const workPrefix = "bunki-hand-run."

func (t *tool) say(format string, args ...any) {
	fmt.Fprintf(t.out, "hand-run: "+format+"\n", args...)
}

// run is the whole of it, and returns the exit code.
func (t *tool) run(ctx context.Context) int {
	defer func() { _ = os.RemoveAll(t.work) }()
	if err := t.prepare(ctx); err != nil {
		t.say("%v", err)
		t.say("nothing was started")
		return 2
	}
	h, err := newHand(t)
	if err != nil {
		t.say("%v, so nothing was started", err)
		return 2
	}
	if err := h.startCore(ctx); err != nil {
		h.stopCore()
		if ctx.Err() != nil {
			err = errSignal
		}
		t.say("%v, so no session was started", err)
		return 2
	}
	return h.carryOut(ctx)
}

var errSignal = errors.New("stopped by a signal")

// prepare makes the checks and builds bunki-core, inside a limit of their own:
// a program that hangs here would hold a run nobody watches for good.
func (t *tool) prepare(ctx context.Context) error {
	limited, cancel := t.clock.WithDeadline(ctx, t.clock.Now().Add(t.lim.prepare))
	defer cancel()
	err := t.check(limited)
	if err == nil && t.coreBin == "" {
		err = t.build(limited)
	}
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return errSignal
	case limited.Err() != nil:
		return fmt.Errorf("the checks and the build weren't over in %s", t.lim.prepare)
	}
	return err
}

// build builds bunki-core from the checkout.
func (t *tool) build(ctx context.Context) error {
	t.say("building bunki-core")
	t.coreBin = filepath.Join(t.work, "bunki-core")
	cmd := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", t.coreBin, "./core/cmd/bunki-core")
	cmd.Dir = t.checkout
	cmd.Env = t.environ
	ownGroup(cmd)
	if cmd.Run() != nil {
		return errors.New("bunki-core didn't build: try go build ./core/cmd/bunki-core")
	}
	return nil
}

// carryOut runs the steps, removes the session whatever they gave, and writes
// the record.
func (h *hand) carryOut(ctx context.Context) int {
	defer h.stopCore()
	steps, cancel := h.clock.WithDeadline(ctx, h.from.Add(h.lim.steps))
	h.runSteps(steps, ctx)
	cancel()
	h.releaseAll()

	// The removal has a context of its own: a signal ends the steps and not
	// this.
	removing, cancel := h.clock.WithDeadline(context.WithoutCancel(ctx), h.removalEnd())
	defer cancel()
	claude, claudeErr := h.claudeVersion()
	h.removed = h.remove(removing)
	for _, s := range allSteps {
		if f := h.results[s.n]; f != "" {
			h.say("step %d, %s: failed: %s", s.n, strings.Join(s.entries, " and "), f)
		} else {
			h.say("step %d, %s: passed", s.n, strings.Join(s.entries, " and "))
		}
	}
	// Without an id there's no session to speak of, or the removal has said what
	// to look for, and no record is written.
	if h.session.id == "" {
		h.say("removal: %s", h.removed.fault)
	} else {
		h.say("removal: %s", h.removed.recorded(h.name))
		if !h.removed.clean {
			h.say("the session may still be there: its id is %s, and niwa lists it under a name that starts with %s", h.session.id, listedStart(h.name))
		}
	}
	if ctx.Err() != nil {
		h.say("stopped by a signal, so no record was written")
		return 2
	}
	if claudeErr != nil {
		h.say("%v, so no record was written", claudeErr)
		return 2
	}
	h.versions.claude = claude
	if err := h.writeRecord(); err != nil {
		h.say("the record couldn't be written to %s", recordFile)
		return 2
	}
	h.say("wrote %s", recordFile)
	for _, f := range h.results {
		if f != "" {
			return 1
		}
	}
	return 0
}

// check refuses a run that couldn't be recorded truthfully, or whose session
// it couldn't remove. Nothing is started before it passes: it runs git, the
// two version commands, niwa's authority check and niwa's list of workspaces.
func (t *tool) check(ctx context.Context) error {
	t.env = map[string]string{}
	for _, kv := range t.environ {
		if name, value, ok := strings.Cut(kv, "="); ok {
			t.env[name] = value
		}
	}
	key := t.env[callerKey]
	if key == "" {
		return errors.New(callerKey + " isn't set, so niwa wouldn't let this run remove the session it starts: " +
			"run this from an agent session niwa dispatched, not from a terminal")
	}
	caller := t.env["CLAUDE_CODE_SESSION_ID"]
	if !uuidForm.MatchString(caller) {
		return errors.New("CLAUDE_CODE_SESSION_ID is missing or isn't a lower-case UUID, so niwa can't be asked which session this is: " +
			"run this from an agent session niwa dispatched")
	}

	resolved, err := appenv.Resolve(appenv.Options{DataDir: dataDir(t.work), PATH: t.env["PATH"]})
	if err != nil {
		return errors.New("the search path can't be read")
	}
	t.searchPath = resolved.SearchPath
	found := map[string]string{}
	for _, name := range []string{"niwa", "koto", "git"} {
		path := lookup(t.searchPath, name)
		if path == "" {
			return fmt.Errorf("%s isn't on the search path: install it, or put its folder on PATH", name)
		}
		found[name] = path
	}
	t.kotoPath = found["koto"]
	t.niwa = newNiwa(found["niwa"], t.environ, t.searchPath, key)
	t.niwa.journal = &journal{say: t.say}
	t.claudeHome = t.env["CLAUDE_CONFIG_DIR"]
	if t.claudeHome == "" {
		t.claudeHome = filepath.Join(t.env["HOME"], ".claude")
	}

	if err := t.checkCheckout(ctx, found["git"]); err != nil {
		return err
	}
	if err := t.niwa.checkBound(ctx, caller, t.instance); err != nil {
		return err
	}
	if t.root, err = t.workspaceRoot(ctx); err != nil {
		return err
	}
	return t.readVersions(ctx)
}

// checkCheckout refuses a checkout whose files aren't the commit recorded.
// docs/ is left out: the record itself is written there.
func (t *tool) checkCheckout(ctx context.Context, git string) error {
	run := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, git, args...)
		cmd.Dir = t.checkout
		for _, kv := range t.environ {
			if !strings.HasPrefix(kv, "GIT_") {
				cmd.Env = append(cmd.Env, kv)
			}
		}
		ownGroup(cmd)
		out, err := cmd.Output()
		return string(out), err
	}
	changed, err := run("status", "--porcelain", "--untracked-files=normal", "--", ".", ":(exclude)docs")
	if err != nil {
		return errors.New("git can't read the checkout: run this from a clone of bunki")
	}
	if changed != "" {
		return errors.New("the checkout has changes outside docs/ that aren't committed, so the commit recorded wouldn't be what was tried: " +
			"commit them or put them away")
	}
	head, err := run("rev-parse", "HEAD")
	if head = strings.TrimSpace(head); err != nil || !commitForm.MatchString(head) {
		return errors.New("git can't name the checkout's commit")
	}
	t.commit = head
	return nil
}

// lookup is the first executable file called name in dirs, or "".
func lookup(dirs []string, name string) string {
	for _, dir := range dirs {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return path
		}
	}
	return ""
}

// ownGroup puts cmd in a process group of its own, so that a signal typed at
// the terminal reaches only this command, which ends the group itself when the
// run's context is done.
func ownGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 500 * time.Millisecond
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
