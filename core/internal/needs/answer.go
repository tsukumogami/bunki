package needs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// OwnWords is the label of the one option that needs what the person would
// write, so the page offers no button for it: an answer from there carries no
// words of theirs. It's one of the options shirabe gives a question whose
// writer named none (DEFAULT_NEED_OPTIONS in its question content). This is the
// one place bunki names it.
const OwnWords = "Do it another way"

// byProgram is how koto says that a program recorded an answer for the person.
const byProgram = "person-program"

// Offer gives each option of n the page may answer with its key, and marks the
// one that needs the person's own words. koto takes an answer by the options it
// lists for the need, and by the content's when it lists none, so those labels
// alone get a key, in both lists. No option gets one unless the person can see
// all that's asked:
//
//   - with a content, when all of it is given;
//   - with none, when koto said that there's none, the question's own text is
//     there and nothing of it or of an option is cut;
//   - otherwise, a content not read yet or not shown among them, never.
//
// Neither does any when two options have one label. n's own lists stay as they
// are.
func Offer(n pagedata.Need) pagedata.Need {
	n.Choices = append([]pagedata.Choice{}, n.Choices...)
	n.Content.Options = slices.Clone(n.Content.Options)
	keys := keysOf(n)
	for i := range n.Choices {
		c := &n.Choices[i]
		c.Key, c.OwnWords = keys[c.Stored], c.Stored == OwnWords
	}
	for i := range n.Content.Options {
		o := &n.Content.Options[i]
		o.Key, o.OwnWords = keys[o.Stored], o.Stored == OwnWords
	}
	return n
}

// keysOf are the keys of the labels n may be answered with, by label.
func keysOf(n pagedata.Need) map[string]string {
	switch n.Content.Status {
	case pagedata.ContentRead:
		if n.Content.CommandWithheld {
			return nil
		}
	case pagedata.ContentNone:
		if strings.TrimSpace(n.Text) == "" || n.Shortened {
			return nil
		}
		for _, c := range n.Choices {
			if c.LabelShortened || c.MeaningShortened {
				return nil
			}
		}
	default:
		return nil
	}
	var labels []string
	for _, c := range n.Choices {
		labels = append(labels, c.Stored)
	}
	if len(labels) == 0 {
		for _, o := range n.Content.Options {
			labels = append(labels, o.Stored)
		}
	}
	keys := map[string]string{}
	for i, label := range labels {
		if slices.Contains(labels[:i], label) {
			return nil
		}
		if _, err := kotorun.NewOption(label); err == nil && label != OwnWords {
			sum := sha256.Sum256([]byte(label))
			keys[label] = hex.EncodeToString(sum[:])
		}
	}
	return keys
}

// Chosen is the option of n, a need Offer gave its keys, that key names, and its
// label as koto keeps it. ok is false when no option has that key.
func Chosen(n pagedata.Need, key string) (o kotorun.Option, label string, ok bool) {
	if key == "" {
		return kotorun.Option{}, "", false
	}
	for _, c := range n.Choices {
		if c.Key == key {
			label = c.Stored
		}
	}
	for _, c := range n.Content.Options {
		if c.Key == key {
			label = c.Stored
		}
	}
	o, err := kotorun.NewOption(label)
	return o, label, err == nil
}

// Historian runs koto's read of what stands on one need. kotorun.Runner is the
// real one.
type Historian interface {
	History(ctx context.Context, id kotorun.NeedID) (kotorun.Result, error)
}

// Standing is what koto says of one need. The zero value is a need nothing could
// be read of.
type Standing struct {
	Read bool
	Open bool
	// Owner is set when the need waits on the owner, and Checked when this koto
	// is one that checks where the asking session runs before it takes an answer.
	Owner   bool
	Checked bool
	// Answered is set when an answer stands. Option is its option's label and
	// Text what the page may show of it.
	Answered bool
	Option   string
	Text     *pagedata.ShownText
	// Ours is set when the page of a bunki gave that answer.
	Ours bool
}

// Answerable reports whether the owner's answer to the need may be sent.
func (s Standing) Answerable() bool { return s.Read && s.Open && s.Owner && s.Checked }

// outcomeWithdrawn is the outcome of the answer koto shows for a need its asker
// took back. Nobody answered it.
const outcomeWithdrawn = "withdrawn"

// history is the part of koto's answer the rules read.
type history struct {
	V        *int   `json:"v"`
	Identity string `json:"identity"`
	Open     *bool  `json:"open"`
	// Addressee is who the need waits on now. Only a person has a handle.
	Addressee *struct {
		Kind   string `json:"kind"`
		Handle string `json:"handle"`
	} `json:"addressee"`
	// Unread is in every history from koto 0.64.0 on, empty or not, and in none
	// before it. That release is also the first that refuses an answer given
	// where the asking session doesn't run. An older one records it here, where
	// that session never sees it, so without this member nothing is sent.
	Unread *[]json.RawMessage `json:"unread"`
	Answer *struct {
		Option    *string `json:"option"`
		Text      *string `json:"text"`
		Outcome   *string `json:"outcome"`
		SettledBy *string `json:"settled_by"`
		Program   *string `json:"program"`
	} `json:"answer"`
}

// Stands reads what stands on the need id. A run that failed, a refusal and an
// answer out of shape or about another need are all a need nothing could be read
// of.
func Stands(ctx context.Context, koto Historian, id kotorun.NeedID) Standing {
	res, err := koto.History(ctx, id)
	if err != nil || res.ExitCode != 0 {
		return Standing{}
	}
	var h history
	if json.Unmarshal(res.Stdout, &h) != nil || h.V == nil || *h.V != formatVersion || h.Identity != id.Arg() || h.Open == nil {
		return Standing{}
	}
	s := Standing{Read: true, Open: *h.Open, Checked: h.Unread != nil}
	s.Owner = h.Addressee != nil && h.Addressee.Kind+":"+h.Addressee.Handle == owner
	if a := h.Answer; a != nil && !s.Open && (a.Outcome == nil || *a.Outcome != outcomeWithdrawn) {
		s.Answered = true
		for _, t := range []*string{a.Option, a.Text, a.Outcome} {
			if s.Text = shownText(t); s.Text != nil {
				break
			}
		}
		if a.Option != nil {
			s.Option = *a.Option
		}
		s.Ours = a.SettledBy != nil && *a.SettledBy == byProgram && a.Program != nil && *a.Program == kotorun.Program
	}
	return s
}

// refusedPress is the part of koto's refusal of an answer the rules read. koto
// prints one on standard output, so whether there's text there says nothing.
type refusedPress struct {
	Error       string  `json:"error"`
	Code        string  `json:"code"`
	Field       string  `json:"field"`
	Reason      string  `json:"reason"`
	Machine     *string `json:"machine"`
	Applied     *bool   `json:"applied"`
	PushCommand *string `json:"push_command"`
}

// koto's refusal codes, field and reason for an answer that the page tells
// apart, and its exit code for a write that failed or may have. floorCodes starts
// the codes of a bucket that takes no write from this koto.
const (
	codeMismatch  = "store_mismatch"
	codeElsewhere = "session_elsewhere"
	codeUnread    = "session_place_unread"
	codePushOwed  = "push_owed"
	codeConflict  = "session_conflict"
	codeInvalid   = "invalid_decision"
	floorCodes    = "version_floor_"
	fieldID       = "id"
	reasonCopied  = "copied_home"
	exitWrite     = 3
)

// retryable are the reasons koto gives for a store that may answer the next
// time.
var retryable = map[string]string{
	"unreachable": pagedata.AnswerUnreachable,
	"timeout":     pagedata.AnswerTimeout,
	"throttled":   pagedata.AnswerThrottled,
}

// Settle works out what came of a press, for the option label, from how koto's
// run ended and what stands on the need now. again reads the latter, and is
// called once at most: never after exit 0, which alone says that koto recorded
// the answer, nor when koto didn't run.
//
// A run that was stopped or ended in no way koto has may have recorded the
// answer and not have shown it here yet, so with the need still open nothing is
// known of it. The same goes when koto says it applied the answer but the need
// closed without one. A press is only offered again for a store that may answer
// later, and only while the need is known to be open.
//
// Of koto's own texts only a machine's name and a command are passed on, and
// neither when it holds one of the settings koto was given. raiser is the session
// that asked, whose name the page has already.
func Settle(label, raiser string, res kotorun.Result, err error, again func() Standing) pagedata.NeedAnswered {
	if err == nil && res.ExitCode == 0 {
		return Answered(pagedata.AnswerRecorded, "")
	}
	if errors.Is(err, kotorun.ErrNotFound) || errors.Is(err, kotorun.ErrNotStarted) || errors.Is(err, kotorun.ErrNoAnswer) {
		return Answered(pagedata.AnswerNotRecorded, pagedata.AnswerRefused)
	}
	var says refusedPress
	refused := err == nil && json.Unmarshal(res.Stdout, &says) == nil && says.Code != ""
	applied := says.Applied != nil && *says.Applied
	now := again()
	switch {
	case now.Answered && now.Ours && now.Option == label:
		out := Answered(pagedata.AnswerRecorded, "")
		out.NotUploaded = applied && (says.Code == codePushOwed || says.Code == codeConflict || strings.HasPrefix(says.Code, floorCodes))
		out.UploadUnknown = !out.NotUploaded
		if out.NotUploaded {
			out.Command = pushCommand(says, raiser, res)
		}
		return out
	case now.Answered:
		out := Answered(pagedata.AnswerNotRecorded, pagedata.AnswerOther)
		out.Answer = now.Text
		return out
	case now.Read && !now.Open && !applied:
		return Answered(pagedata.AnswerNotRecorded, pagedata.AnswerClosed)
	case applied, !refused && !res.Unwritten:
		return Answered(pagedata.AnswerNotKnown, "")
	case !now.Read && res.ExitCode == exitWrite && !res.Unwritten && says.Code != codeUnread && says.Applied == nil:
		return Answered(pagedata.AnswerNotKnown, "")
	}
	return refusedWith(says, raiser, res, now.Open)
}

// pushCommand is the command koto gives for an upload it owes, or empty. A
// session_conflict has a resolve_command instead, which bunki leaves out: it
// holds a choice between two copies of the session, one of which is lost, so it
// can't be run as it stands and koto's guide has to be read first.
func pushCommand(says refusedPress, raiser string, res kotorun.Result) string {
	if says.Code != codePushOwed || says.PushCommand == nil {
		return ""
	}
	return kotoCommand(*says.PushCommand, raiser, res)
}

// refusedWith is what a refusal that recorded nothing says. open is whether the
// need is known to be open still.
func refusedWith(says refusedPress, raiser string, res kotorun.Result, open bool) pagedata.NeedAnswered {
	switch says.Code {
	case codeElsewhere:
		out := Answered(pagedata.AnswerNotRecorded, pagedata.AnswerElsewhere)
		if says.Machine != nil && shownName(*says.Machine) && !res.HoldsSetting(*says.Machine) {
			out.Machine = *says.Machine
		}
		return out
	case codeMismatch:
		return Answered(pagedata.AnswerNotRecorded, pagedata.AnswerStoreMismatch)
	case codePushOwed:
		out := Answered(pagedata.AnswerNotRecorded, pagedata.AnswerUploadOwed)
		out.Command = pushCommand(says, raiser, res)
		return out
	case codeUnread:
		if reason, ok := retryable[says.Reason]; ok {
			out := Answered(pagedata.AnswerNotRecorded, reason)
			out.TryAgain = open
			return out
		}
		switch says.Reason {
		case pagedata.AnswerDenied:
			return Answered(pagedata.AnswerNotRecorded, pagedata.AnswerDenied)
		case reasonCopied:
			out := Answered(pagedata.AnswerNotRecorded, pagedata.AnswerCopiedHome)
			out.Command = quotedCommand(says.Error, raiser, res)
			return out
		}
		return Answered(pagedata.AnswerNotRecorded, pagedata.AnswerUnreadable)
	case codeInvalid:
		// koto found that the need takes no answer where the session is kept, and
		// this machine's own store hasn't heard. It may be answered, withdrawn or
		// settled there.
		if says.Field == fieldID {
			return Answered(pagedata.AnswerNotRecorded, pagedata.AnswerNotTaken)
		}
	}
	return Answered(pagedata.AnswerNotRecorded, pagedata.AnswerRefused)
}

// Answered is a press's document with a result and a reason.
func Answered(result, reason string) pagedata.NeedAnswered {
	return pagedata.NeedAnswered{Schema: pagedata.NeedAnsweredSchema, Result: result, Reason: reason}
}

// plainCommand is a koto command of plain words alone, which a person can run as
// it's shown: nothing in it means anything to a shell.
var plainCommand = regexp.MustCompile(`^koto( [A-Za-z0-9_.,/:=@+-]+)+$`)

// The commands bunki knows word for word: the one that gives a copied home folder
// an id of its own, and the start of the one that uploads a session's record.
const (
	newHomeCommand = "koto session new-home-id"
	flushCommand   = "koto session flush "
)

// kotoCommand is s when it's a plain koto command that holds none of the settings
// res's run was given, or empty. The two commands bunki knows, the upload only for
// raiser, pass whatever the settings are: a bucket called session would hide them
// otherwise, and they tell nothing the page doesn't have. raiser is a name of
// kotorun.SessionName's form, so nothing in it means anything to a shell either.
func kotoCommand(s, raiser string, res kotorun.Result) string {
	if s == newHomeCommand || raiser != "" && s == flushCommand+raiser {
		return s
	}
	if len(s) > maxCommand || !plainCommand.MatchString(s) || res.HoldsSetting(s) {
		return ""
	}
	return s
}

// quotedCommand is the first koto command a message of koto's gives between
// backquotes, or empty. When that one can't be shown there's none: a later one can
// be a step that counts only after the first.
func quotedCommand(message, raiser string, res kotorun.Result) string {
	parts := strings.Split(message, "`")
	for i := 1; i < len(parts)-1; i += 2 {
		if strings.HasPrefix(parts[i], "koto ") {
			return kotoCommand(parts[i], raiser, res)
		}
	}
	return ""
}

// listedSession is the part of a session in koto's listing the rules read.
type listedSession struct {
	ID     *string `json:"id"`
	Folder *string `json:"execution_dir"`
}

// listed are the sessions in koto's listing, each with a name, and whether the
// listing is in shape. One that isn't has none.
func listed(listing []byte) ([]listedSession, bool) {
	var l struct {
		Sessions *[]listedSession `json:"sessions"`
	}
	if json.Unmarshal(listing, &l) != nil || l.Sessions == nil {
		return nil, false
	}
	for _, r := range *l.Sessions {
		if r.ID == nil {
			return nil, false
		}
	}
	return *l.Sessions, true
}

// ListingRead reports whether koto's listing of an instance's sessions is in
// shape. RanIn names no folder from one that isn't, and that isn't koto's word.
func ListingRead(listing []byte) bool {
	_, ok := listed(listing)
	return ok
}

// RanIn is the folder the session with this name runs in, from koto's listing of
// an instance's sessions, or empty when the listing isn't in shape or doesn't
// name it exactly once.
func RanIn(listing []byte, name string) string {
	rows, _ := listed(listing)
	folder, seen := "", false
	for _, r := range rows {
		if *r.ID != name {
			continue
		}
		if seen || r.Folder == nil {
			return ""
		}
		folder, seen = *r.Folder, true
	}
	return folder
}
