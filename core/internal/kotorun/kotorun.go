// Package kotorun is the only package in bunki-core that starts koto, and it
// starts it in twelve shapes only: `koto session list --steps --execution-dir
// <folder>` and `koto session list --execution-dir <folder>`, each run with
// <folder> as its working folder, and `koto decisions open --person owner
// --at <anchor> --format v1`, `koto decisions content read -- <identity>`,
// `koto wait show --harness-session <id>
// --format v1`, `koto wait show <name> --format v1`, `koto session mode get
// <id>`, the presence lease's take and release, `koto session mode lease
// <session id> --holder <holder> --for 120` and `koto session mode lease
// <session id> --holder <holder> --release`, and the auto launch, `koto
// session mode launch <session id> --mode auto --by person --at <time>
// --label dispatch`, and `koto decisions history -- <identity>`, each run from
// RootDir, and a person's answer to a question, `koto decisions answer
// --program bunki --by person:owner --option=<label> -- <session> <decision
// id>`, run from the asking session's instance folder (answer.go). koto is looked up only on the
// absolute directories of the search path the appenv seam resolved, never in
// the working folder, which the task's agent can write to. Each argument
// list is built from constants and validated values: a Dir, whose same Arg()
// is the working folder, or an Anchor, a NeedID, a HarnessID, a SessionName, or a
// niwarun.SessionID and a Holder or a LaunchTime, whose run folder is RootDir,
// or an Option, a SessionName and a Decision with a Dir as run folder
// (core/tools/readonlycheck holds this package to that). Each run gets
// niwa's environment plus KOTO_SESSION_BACKEND=local, but for the answer, which
// gets the asking session's own store settings instead, a time limit, a cap on
// what it may print and its own process group.
package kotorun

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/tsukumogami/bunki/core/internal/fsread"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// Timeout is the longest a koto run may take, but for a needs or content
// read, which NeedsTimeout holds, a read of a need's history, which
// HistoryTimeout holds, and an answer, which AnswerTimeout holds. A run
// still going then is killed with its whole process group.
const Timeout = 3 * time.Second

// NeedsTimeout is the longest a needs or content read may take. koto goes through its
// whole local store for one, and takes 5 seconds or more once the store is
// large (bunki#358). This is six times that, for a busier machine and a store
// that keeps growing, and still gives back the slot of a koto that never
// answers.
const NeedsTimeout = 30 * time.Second

// MaxAnswer is the most standard output the core keeps from a folder
// listing. A run that prints more fails with ErrAnswerTooLarge.
const MaxAnswer = 1 << 20

// NeedsMaxAnswer is the most standard output the core keeps from a needs
// read. koto bounds a question at 16 KiB, so a tree's open needs fit well
// within it. A run that prints more fails with ErrAnswerTooLarge.
const NeedsMaxAnswer = 4 << 20

// ContentMaxAnswer is the most standard output the core keeps from a content
// read. koto bounds a need's content at 16 KiB. A run that prints more fails
// with ErrAnswerTooLarge.
const ContentMaxAnswer = 64 << 10

// RootDir is the folder a needs read runs from. The read names its anchor
// and never a folder, so it runs from one no session can write to. NewDir
// refuses /, so this is a constant of its own.
const RootDir = "/"

// ErrNotFound is returned when no directory of the search path holds koto.
var ErrNotFound = errors.New(`"koto" not found in any absolute directory of PATH`)

// ErrAnswerTooLarge is returned when koto prints more than the run's cap:
// MaxAnswer bytes for a listing, NeedsMaxAnswer for a needs read,
// ContentMaxAnswer for a content read.
var ErrAnswerTooLarge = errors.New("koto printed more than its answer may hold")

// The argument words of the commands.
const (
	subSession       = "session"
	subList          = "list"
	flagSteps        = "--steps"
	flagExecutionDir = "--execution-dir"
	subDecisions     = "decisions"
	subOpen          = "open"
	subContent       = "content"
	subRead          = "read"
	endOfFlags       = "--"
	flagPerson       = "--person"
	personOwner      = "owner"
	flagAt           = "--at"
	flagFormat       = "--format"
	formatV1         = "v1"
	subWait          = "wait"
	subShow          = "show"
	flagHarness      = "--harness-session"
	subGet           = "get"
	subMode          = "mode"
	subLease         = "lease"
	flagHolder       = "--holder"
	flagFor          = "--for"
	leaseSeconds     = "120"
	flagRelease      = "--release"
	subLaunch        = "launch"
	flagMode         = "--mode"
	modeAuto         = "auto"
	flagBy           = "--by"
	byPerson         = "person"
	flagLabel        = "--label"
	labelDispatch    = "dispatch"
	subHistory       = "history"
	subAnswer        = "answer"
	flagProgram      = "--program"
	programBunki     = "bunki"
	personHandle     = "person:owner"
)

// localBackend has koto read its session store on this host and nothing
// else. Under the cloud backend koto 0.51.0 lists the whole bucket before a
// listing it hasn't made lately, which takes far longer than Timeout, and
// every row only the bucket holds is left out under --execution-dir anyway:
// the rows a folder listing prints come from the local store whichever
// backend runs. Set in the environment, it also wins over a backend chosen
// in a config file.
const localBackend = "KOTO_SESSION_BACKEND=local"

// Dir is a task's instance folder, safe to pass koto both as an argument
// and as its working folder: a clean absolute path other than /, holding no
// control character.
type Dir struct{ s string }

// NewDir is the only way to make a Dir that isn't empty
// (core/tools/readonlycheck refuses a Dir literal with a value anywhere
// else). It accepts p only when it's a clean absolute path other than /, with
// no control character, so it can't read as a flag and names the folder it
// says.
func NewDir(p string) (Dir, error) {
	if !strings.HasPrefix(p, "/") || p == "/" || filepath.Clean(p) != p {
		return Dir{}, errors.New("the folder isn't a clean absolute path")
	}
	if strings.ContainsFunc(p, unicode.IsControl) {
		return Dir{}, errors.New("the folder holds a control character")
	}
	return Dir{p}, nil
}

// Arg is the folder as koto gets it.
func (d Dir) Arg() string { return d.s }

// anchorPrefix starts the name koto gives a top session's anchor.
const anchorPrefix = "anchor-"

// Anchor is the koto anchor of one harness session: "anchor-" and a session
// id that passed niwarun.SessionID's check, so it starts with a letter and
// can't read as a flag. AnchorFor is the only way to make one that isn't
// empty (core/tools/readonlycheck refuses an Anchor literal with a value
// anywhere else), and Needs refuses an empty one.
type Anchor struct{ s string }

// AnchorFor is the anchor of the session id, or an empty Anchor when the id
// is the zero SessionID.
func AnchorFor(id niwarun.SessionID) Anchor {
	if id.Arg() == "" {
		return Anchor{}
	}
	return Anchor{anchorPrefix + id.Arg()}
}

// Arg is the anchor as koto gets it.
func (a Anchor) Arg() string { return a.s }

// laterAnchor matches what follows anchorPrefix in the name koto gives a
// later anchor of a family: <id>-s<n>, with n a number of 2 or more written
// without a leading zero.
var laterAnchor = regexp.MustCompile(`^(.+)-s([2-9]|[1-9][0-9]+)$`)

// AnchorSessions reads a session name koto gave back, such as a need's
// raiser, as AnchorFor names anchors: for anchor-<id>, the session id <id>
// first, then, when the name also reads as a later anchor of the same
// family, anchor-<id>-s<n>, that family's <id>. The whole rest comes first
// because a session id may itself end in -s<n>. A name that isn't an
// anchor gives none. The ids are unchecked; the caller matches them only
// against session ids it already holds.
func AnchorSessions(name string) []string {
	rest, ok := strings.CutPrefix(name, anchorPrefix)
	if !ok || rest == "" {
		return nil
	}
	ids := []string{rest}
	if m := laterAnchor.FindStringSubmatch(rest); m != nil {
		ids = append(ids, m[1])
	}
	return ids
}

// ErrNoAnchor is returned by Needs for an empty Anchor, without running
// koto.
var ErrNoAnchor = errors.New("no anchor to read")

// NeedID is a need's identity koto may be given as the content read's value,
// as koto itself wrote it in a needs answer. It holds koto's grammar for one
// (pagedata.NeedIdentityPattern), which lets an identity start with '-', so
// the read passes it after a "--". NewNeedID is the only way to make one that
// isn't empty (core/tools/readonlycheck refuses a NeedID literal with a value
// anywhere else, and refuses a call of NewNeedID outside core/internal/needs,
// so the only contents koto is asked for are those of needs it listed as
// waiting on the person, never one a page or a session chose), and Content
// refuses an empty one.
type NeedID struct{ s string }

// needID is koto's grammar for a need's identity.
var needID = regexp.MustCompile(pagedata.NeedIdentityPattern)

// NewNeedID is s as a NeedID, or an error when it isn't in koto's form. Only
// the needs parse calls it, on koto's own identity.
func NewNeedID(s string) (NeedID, error) {
	if !needID.MatchString(s) {
		return NeedID{}, errors.New("the need's identity isn't in koto's form")
	}
	return NeedID{s}, nil
}

// Arg is the identity as koto gets it.
func (n NeedID) Arg() string { return n.s }

// ErrNoNeedID is returned by Content for an empty NeedID, without running
// koto.
var ErrNoNeedID = errors.New("no need to read")

// HarnessID is a harness session id koto may be given as a value: a session
// id that passed niwarun.SessionID's check and also koto's own token rule,
// letters, digits, '_' and '-', at most 128 of them, starting with a letter
// or digit so it can't read as a flag. koto names the anchor of a harness
// session after this id. HarnessIDFor is the only way to make one that
// isn't empty (core/tools/readonlycheck refuses a HarnessID literal with a
// value anywhere else), and WaitByHarness refuses an empty one.
type HarnessID struct{ s string }

// harnessToken is koto's token rule for a harness session id, narrowed to
// start with a letter or digit.
var harnessToken = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

// HarnessIDFor is the harness id of the session id, or an empty HarnessID
// when the id is the zero SessionID or doesn't pass koto's token rule: a
// niwa session id may hold a '.', which koto refuses.
func HarnessIDFor(id niwarun.SessionID) HarnessID {
	if !harnessToken.MatchString(id.Arg()) {
		return HarnessID{}
	}
	return HarnessID{id.Arg()}
}

// Arg is the harness id as koto gets it.
func (h HarnessID) Arg() string { return h.s }

// ErrNoHarness is returned by WaitByHarness and Mode for an empty
// HarnessID, without running koto.
var ErrNoHarness = errors.New("no harness session to read")

// SessionName is a koto session name koto may be given as the by-name wait
// read's value: a need's raiser, as koto itself wrote it in a needs answer's
// raised_by. It holds koto's session-name grammar, a letter then letters,
// digits, '.', '_', '~' and '-', at most MaxSessionName bytes, so it starts
// with a letter and can't read as a flag, and holds no '/' or ':' (the
// page's raiser key splits at its last ':'). NewSessionName is the only way
// to make one that isn't empty (core/tools/readonlycheck refuses a
// SessionName literal with a value anywhere else, and refuses a call of
// NewSessionName outside core/internal/needs, so every name koto is asked
// about by name is one koto gave back in a needs answer, never one a page
// or a session chose), and WaitByName refuses an empty one.
type SessionName struct{ s string }

// MaxSessionName is the longest session name kept, in bytes. koto writes
// none longer; a raiser named longer gets no SessionName, so its needs carry
// no stop mark rather than a wrong one.
const MaxSessionName = 256

// sessionName is koto's session-name grammar.
var sessionName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9._~-]*$`)

// NewSessionName is s as a SessionName, or an error when it's empty, longer
// than MaxSessionName bytes or outside koto's session-name grammar. Only the
// needs parse calls it, on koto's own raised_by.
func NewSessionName(s string) (SessionName, error) {
	if s == "" {
		return SessionName{}, errors.New("the session name is empty")
	}
	if len(s) > MaxSessionName {
		return SessionName{}, fmt.Errorf("the session name is over %d bytes", MaxSessionName)
	}
	if !sessionName.MatchString(s) {
		return SessionName{}, errors.New("the session name isn't in koto's session-name form")
	}
	return SessionName{s}, nil
}

// Arg is the session name as koto gets it.
func (n SessionName) Arg() string { return n.s }

// ErrNoSessionName is returned by WaitByName for an empty SessionName,
// without running koto.
var ErrNoSessionName = errors.New("no session name to read")

// Result is what one koto run printed and how it exited.
type Result struct {
	Stdout   []byte
	ExitCode int
	// Unwritten is set, for an answer alone, when koto said on either output
	// that it wrote nothing.
	Unwritten bool
	// holds is set for an answer alone: whether a text holds one of the store
	// settings koto was given.
	holds func(string) bool
}

// HoldsSetting reports whether text holds one of the store settings the run was
// given, which an answer's alone is. koto's output can repeat what it was given,
// so a caller asks before it passes any of that on.
func (r Result) HoldsSetting(text string) bool { return r.holds != nil && r.holds(text) }

// Runner runs koto from its search path.
type Runner struct {
	// SearchPath holds the absolute directories koto is looked up in, in
	// order. It's also the PATH koto runs with.
	SearchPath []string
}

// invocation is one koto run. args is always a []string literal of
// constants and validated values' Arg(): for a listing, a Dir's, with
// dir that same Arg(); for a needs read, an Anchor's, for a content read a
// NeedID's, for a harness wait or
// mode read a HarnessID's, and for a by-name wait read a SessionName's,
// each with dir RootDir; for a lease take or release, a niwarun.SessionID's
// and a Holder's, and for the auto launch a niwarun.SessionID's and a
// LaunchTime's, each with dir RootDir; and for an answer an Option's, a
// SessionName's and a Decision's, with a Dir's as dir.
// readonlycheck holds this package to that. max is the most standard output
// the run may print, and cut the longest it may take, Timeout when it's 0.
// store, which only an answer has, is the asking session's store settings: koto
// gets them in place of KOTO_SESSION_BACKEND=local. They sit behind a function, so
// no print of an invocation shows one. Only run calls it.
type invocation struct {
	args []string
	dir  string
	max  int
	cut  time.Duration

	store func() []string
}

// List runs `koto session list --execution-dir <dir>` from dir. A run that
// starts and exits, with any exit code, returns its output and exit code
// and a nil error; the caller decides what the output means. An error means
// koto couldn't be found or started, was killed at the time limit, or
// printed too much.
func (r Runner) List(ctx context.Context, dir Dir) (Result, error) {
	return r.run(ctx, invocation{args: []string{subSession, subList, flagExecutionDir, dir.Arg()}, dir: dir.Arg(), max: MaxAnswer})
}

// ListSteps runs `koto session list --steps --execution-dir <dir>` from
// dir: the same listing as List, each row also carrying the states its
// workflow entered. --steps comes before the folder, so the folder still
// ends the argument list. It returns what List does, the same way; a koto
// that doesn't accept --steps exits 2, which the caller reads.
func (r Runner) ListSteps(ctx context.Context, dir Dir) (Result, error) {
	return r.run(ctx, invocation{args: []string{subSession, subList, flagSteps, flagExecutionDir, dir.Arg()}, dir: dir.Arg(), max: MaxAnswer})
}

// Needs runs `koto decisions open --person owner --at <a> --format v1` from
// RootDir: the open questions waiting on the person anywhere in the tree
// under the anchor a, its later anchors included. It returns what List
// does, the same way, capped at NeedsMaxAnswer and NeedsTimeout; the caller
// reads koto's exit code and answer. An empty a returns ErrNoAnchor and
// starts nothing.
func (r Runner) Needs(ctx context.Context, a Anchor) (Result, error) {
	if a.Arg() == "" {
		return Result{}, ErrNoAnchor
	}
	return r.run(ctx, invocation{args: []string{subDecisions, subOpen, flagPerson, personOwner, flagAt, a.Arg(), flagFormat, formatV1}, dir: RootDir, max: NeedsMaxAnswer, cut: NeedsTimeout})
}

// Content runs `koto decisions content read -- <id>` from RootDir: what the
// session that raised the need wrote about it beside the question. It returns
// what List does, the same way, capped at ContentMaxAnswer and NeedsTimeout,
// since koto may look through as much of its store as a needs read does; the
// caller reads koto's exit code and answer. An empty id returns ErrNoNeedID
// and starts nothing.
func (r Runner) Content(ctx context.Context, id NeedID) (Result, error) {
	if id.Arg() == "" {
		return Result{}, ErrNoNeedID
	}
	return r.run(ctx, invocation{args: []string{subDecisions, subContent, subRead, endOfFlags, id.Arg()}, dir: RootDir, max: ContentMaxAnswer, cut: NeedsTimeout})
}

// WaitByHarness runs `koto wait show --harness-session <h> --format v1`
// from RootDir: the wait the session recorded in harness session h, if any,
// whether it's armed, and the typed needs it raised. --format v1 is koto's
// default, and is passed so a later default can't change what bunki reads.
// It returns what List does, the same way, with the answer capped at
// MaxAnswer; the caller reads koto's exit code and answer. An empty h
// returns ErrNoHarness and starts nothing.
func (r Runner) WaitByHarness(ctx context.Context, h HarnessID) (Result, error) {
	if h.Arg() == "" {
		return Result{}, ErrNoHarness
	}
	return r.run(ctx, invocation{args: []string{subWait, subShow, flagHarness, h.Arg(), flagFormat, formatV1}, dir: RootDir, max: MaxAnswer})
}

// WaitByName runs `koto wait show <n> --format v1` from RootDir: the wait
// koto holds for session n, a need's raiser, which may be a session no
// listed task is, so it has no harness id to read by. It returns what List
// does, the same way, with the answer capped at MaxAnswer; the caller reads
// koto's exit code and answer. An empty n returns ErrNoSessionName and
// starts nothing.
func (r Runner) WaitByName(ctx context.Context, n SessionName) (Result, error) {
	if n.Arg() == "" {
		return Result{}, ErrNoSessionName
	}
	return r.run(ctx, invocation{args: []string{subWait, subShow, n.Arg(), flagFormat, formatV1}, dir: RootDir, max: MaxAnswer})
}

// Mode runs `koto session mode get <h>` from RootDir: whether koto counts
// harness session h as interactive, and why. With no --caller-* flag the
// read writes nothing, so none is ever passed. It returns what List does,
// the same way, with the answer capped at MaxAnswer; the caller reads
// koto's exit code and answer. An empty h returns ErrNoHarness and starts
// nothing.
func (r Runner) Mode(ctx context.Context, h HarnessID) (Result, error) {
	if h.Arg() == "" {
		return Result{}, ErrNoHarness
	}
	return r.run(ctx, invocation{args: []string{subSession, subMode, subGet, h.Arg()}, dir: RootDir, max: MaxAnswer})
}

// LeaseMaxAnswer is the most standard output the core keeps from a lease
// take or release. koto answers either with one small object.
const LeaseMaxAnswer = 64 << 10

// holderPrefix starts every holder bunki-core leases under.
const holderPrefix = "bunki:"

// Holder is the label a lease is held under: "bunki:" and the first 16
// lower-case hex digits of the SHA-256 of a workspace's clean absolute root,
// so it never holds the root itself and can't read as a flag. HolderFor is
// the only way to make one that isn't empty (core/tools/readonlycheck
// refuses a Holder literal with a value anywhere else), and Lease and
// Release refuse an empty one.
type Holder struct{ s string }

// HolderFor is the holder for the workspace root, or an empty Holder when
// root isn't an absolute path. The root is cleaned first, so a trailing
// slash names the same holder.
func HolderFor(root string) Holder {
	if !filepath.IsAbs(root) {
		return Holder{}
	}
	sum := sha256.Sum256([]byte(filepath.Clean(root)))
	return Holder{holderPrefix + hex.EncodeToString(sum[:8])}
}

// Arg is the holder as koto gets it.
func (h Holder) Arg() string { return h.s }

// ErrNoLease is returned by Lease and Release for an empty session id or
// holder, without running koto.
var ErrNoLease = errors.New("no session or holder to lease under")

// Lease runs `koto session mode lease <id> --holder <h> --for 120` from
// RootDir: it takes, or renews, a 120-second lease on the session under h.
// It returns what List does, the same way, with the answer capped at
// LeaseMaxAnswer; LeaseOutcome reads it. An empty id or h returns
// ErrNoLease and starts nothing.
func (r Runner) Lease(ctx context.Context, id niwarun.SessionID, h Holder) (Result, error) {
	if id.Arg() == "" || h.Arg() == "" {
		return Result{}, ErrNoLease
	}
	return r.run(ctx, invocation{args: []string{subSession, subMode, subLease, id.Arg(), flagHolder, h.Arg(), flagFor, leaseSeconds}, dir: RootDir, max: LeaseMaxAnswer})
}

// Release runs `koto session mode lease <id> --holder <h> --release` from
// RootDir: it drops the lease h holds on the session. It returns what Lease
// does, the same way.
func (r Runner) Release(ctx context.Context, id niwarun.SessionID, h Holder) (Result, error) {
	if id.Arg() == "" || h.Arg() == "" {
		return Result{}, ErrNoLease
	}
	return r.run(ctx, invocation{args: []string{subSession, subMode, subLease, id.Arg(), flagHolder, h.Arg(), flagRelease}, dir: RootDir, max: LeaseMaxAnswer})
}

// launchTimeLayout writes a launch time as koto reads it: UTC to the
// millisecond, ending in Z.
const launchTimeLayout = "2006-01-02T15:04:05.000Z"

// LaunchTime is the moment an auto launch says the person chose auto mode,
// written as koto reads it, such as 2026-12-17T20:00:00.123Z, so it can't
// read as a flag. LaunchTimeOf is the only way to make one that isn't empty
// (core/tools/readonlycheck refuses a LaunchTime literal with a value
// anywhere else), and Launch refuses an empty one.
type LaunchTime struct{ s string }

// LaunchTimeOf is t in UTC to the millisecond, or an empty LaunchTime when t
// is the zero time.
func LaunchTimeOf(t time.Time) LaunchTime {
	if t.IsZero() {
		return LaunchTime{}
	}
	return LaunchTime{t.UTC().Format(launchTimeLayout)}
}

// Arg is the time as koto gets it.
func (l LaunchTime) Arg() string { return l.s }

// ErrNoLaunch is returned by Launch for an empty session id or launch time,
// without running koto.
var ErrNoLaunch = errors.New("no session or time to launch")

// Launch runs `koto session mode launch <id> --mode auto --by person --at
// <at> --label dispatch` from RootDir: it records that the person started
// the session in auto mode at the time at. It returns what List does, the
// same way, with the answer capped at LeaseMaxAnswer. An empty id or at
// returns ErrNoLaunch and starts nothing. An error once koto ran doesn't mean
// that it recorded nothing: a koto that exited 0 with its standard output held
// open is an error too. Nothing in bunki-core calls it yet.
func (r Runner) Launch(ctx context.Context, id niwarun.SessionID, at LaunchTime) (Result, error) {
	if id.Arg() == "" || at.Arg() == "" {
		return Result{}, ErrNoLaunch
	}
	return r.run(ctx, invocation{args: []string{subSession, subMode, subLaunch, id.Arg(), flagMode, modeAuto, flagBy, byPerson, flagAt, at.Arg(), flagLabel, labelDispatch}, dir: RootDir, max: LeaseMaxAnswer})
}

// The outcomes of a lease take or release, as LeaseOutcome reads them.
const (
	// LeaseHeld: koto answered with an answer object.
	LeaseHeld = "held"
	// LeasePending: koto answered no_anchor with exit 2, as it does before
	// the session's start hook has run.
	LeasePending = "pending"
	// LeaseFailed: anything else, koto missing, a time-out, another
	// refusal or output that isn't koto's JSON.
	LeaseFailed = "failed"
)

// LeaseOutcome reads a lease run's result. An exit of 0 with a JSON object
// that isn't an error is LeaseHeld; exit 2 with {"error":{"code":
// "no_anchor"}} is LeasePending; everything else is LeaseFailed.
func LeaseOutcome(res Result, err error) string {
	if err != nil {
		return LeaseFailed
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(bytes.TrimSpace(res.Stdout), &doc) != nil || doc == nil {
		return LeaseFailed
	}
	raw, isErr := doc["error"]
	if !isErr {
		if res.ExitCode == 0 {
			return LeaseHeld
		}
		return LeaseFailed
	}
	var refusal struct {
		Code string `json:"code"`
	}
	if res.ExitCode == 2 && json.Unmarshal(raw, &refusal) == nil && refusal.Code == "no_anchor" {
		return LeasePending
	}
	return LeaseFailed
}

// run starts koto as inv says and waits for it.
func (r Runner) run(ctx context.Context, inv invocation) (Result, error) {
	path, err := r.find()
	if err != nil {
		return Result{}, err
	}
	limit := cmp.Or(inv.cut, Timeout)
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	cmd := exec.CommandContext(ctx, "koto", inv.args...)
	// exec looked "koto" up on bunki-core's own PATH; that answer is
	// discarded for the one found on the search path.
	cmd.Path = path
	cmd.Err = nil
	cmd.Dir = inv.dir
	cmd.Env = Env(syscall.Environ(), r.SearchPath)
	var store []string
	if inv.store != nil {
		store = inv.store()
		cmd.Env = append(niwarun.Env(syscall.Environ(), r.SearchPath), store...)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		// Kill the whole group, so a child koto started can't outlive it.
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = niwarun.KillWait
	out := &cappedBuffer{max: inv.max}
	// Standard input and standard error stay unset, so koto gets the null
	// device for both. Standard input is then empty, with no pipe needed for
	// it. Nobody reads koto's standard error, and a writer here, io.Discard
	// too, would have exec wait for the end of a pipe that something koto
	// left running can hold open.
	cmd.Stdout = out
	// An answer's is read for one thing, whether koto says that it wrote
	// nothing. Held open, it makes the run an error, whose caller looks at what
	// stands.
	said := &cappedBuffer{max: answerErrors}
	if inv.store != nil {
		cmd.Stderr = said
	}

	err = cmd.Run()
	if err != nil && cmd.Process == nil && ctx.Err() == nil {
		return Result{}, fmt.Errorf("%w: %w", ErrNotStarted, err)
	}
	if ctx.Err() != nil {
		return Result{}, fmt.Errorf("koto didn't finish within %s", limit)
	}
	if out.over {
		return Result{}, ErrAnswerTooLarge
	}
	// Either phrase counts on either output: koto writes "nothing was recorded"
	// in a refusal, on standard output, and "nothing was written" in a refusal or
	// a plain error, which goes to standard error.
	unwritten := inv.store != nil && (saysUnwritten(out.buf) || saysUnwritten(said.buf))
	var holds func(string) bool
	if inv.store != nil {
		holds = holdsAny(store)
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return Result{Stdout: out.buf, ExitCode: exitErr.ExitCode(), Unwritten: unwritten, holds: holds}, nil
	}
	if err != nil {
		return Result{}, err
	}
	return Result{Stdout: out.buf, holds: holds}, nil
}

// find returns the first executable regular file named koto in an absolute
// directory of the search path. Relative entries are skipped, so nothing
// resolves against the working folder.
func (r Runner) find() (string, error) {
	for _, dir := range r.SearchPath {
		if !filepath.IsAbs(dir) {
			continue
		}
		path := filepath.Join(dir, "koto")
		info, err := fsread.Stat(path)
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return path, nil
		}
	}
	return "", ErrNotFound
}

// Env is niwa's environment (niwarun.Env) plus KOTO_SESSION_BACKEND=local.
// No other KOTO_SESSION_ variable reaches koto, whatever bunki-core's own
// environment holds. An answer runs with niwa's environment plus the asking
// session's store settings instead.
func Env(environ []string, searchPath []string) []string {
	return append(niwarun.Env(environ, searchPath), localBackend)
}

// cappedBuffer keeps at most max bytes and notes whether more arrived. It
// keeps accepting writes past the cap, so koto never blocks on a full pipe.
type cappedBuffer struct {
	buf  []byte
	max  int
	over bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if room := b.max - len(b.buf); room > 0 {
		if len(p) > room {
			b.buf = append(b.buf, p[:room]...)
			b.over = true
		} else {
			b.buf = append(b.buf, p...)
		}
	} else if len(p) > 0 {
		b.over = true
	}
	return len(p), nil
}
