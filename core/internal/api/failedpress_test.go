package api

import (
	"errors"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// A press that can't read koto's listing doesn't know where the asking session runs. It
// sends nothing, says that it couldn't check, and may be made again. The next press reads
// the listing again and, once koto gives it, sends the answer once.
func TestAPressWithNoListingSendsNothingAndTheNextSendsOnce(t *testing.T) {
	top := instanceWith(t, madeUpSettings)
	listing := `{"sessions":[` + row("flow", top) + `]}`
	for name, fail := range map[string]func(r *answerRig){
		"a listing that failed":  func(r *answerRig) { r.koto.listErr = errors.New("stopped") },
		"a listing koto refused": func(r *answerRig) { r.srv.SetAnswers(refusedList{r.koto}) },
		"a listing out of shape": func(r *answerRig) { r.koto.listing = `{}` },
		"a listing cut short":    func(r *answerRig) { r.koto.listing = listing[:len(listing)-2] },
	} {
		t.Run(name, func(t *testing.T) {
			koto := &answerKoto{raiser: "flow", listing: listing}
			r := newAnswerRig(t, koto, map[string]string{"top": top})
			if !r.buttons() {
				t.Fatal("the question has no buttons while koto lists")
			}

			fail(r)
			if got := r.pressed(); got.Result != pagedata.AnswerNotRecorded || got.Reason != pagedata.AnswerNotChecked || !got.TryAgain {
				t.Errorf("the press with no listing = %+v, want not_checked with a second try", got)
			}
			if n := koto.sentCount(); n != 0 {
				t.Fatalf("the press with no listing sent %d answers, want none", n)
			}

			koto.listErr, koto.listing = nil, listing
			r.srv.SetAnswers(koto)
			if got := r.pressed(); got.Result != pagedata.AnswerRecorded {
				t.Errorf("the press once koto lists again = %+v, want recorded", got)
			}
			if n := koto.sentCount(); n != 1 {
				t.Fatalf("both presses sent %d answers, want one", n)
			}
			if koto.sent[0] != top+" --option=Yes flow 000000000007 true" {
				t.Error("koto got another answer than the one pressed")
			}
		})
	}
}

// Settings that can't be used stay a refusal with no second try, when koto lists the session.
func TestAPressWithNoSettingsIsNotAFailedRead(t *testing.T) {
	top := instanceWith(t, "")
	koto := &answerKoto{raiser: "flow", listing: `{"sessions":[` + row("flow", top) + `]}`}
	r := newAnswerRig(t, koto, map[string]string{"top": top})
	if got := r.pressed(); got.Reason != pagedata.AnswerSettings || got.TryAgain || koto.sentCount() != 0 {
		t.Fatalf("the press = %+v with %d answers sent, want settings, no second try and none sent", got, koto.sentCount())
	}
}
