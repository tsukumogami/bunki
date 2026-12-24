package main

import (
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/appdata"
	"github.com/tsukumogami/bunki/core/internal/hookclient"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// The permission hook's three times stay in order: bunki-core gives up on a
// request before the hook gives up waiting, and the hook before the harness
// cuts it off, so the harness never ends a hook bunki-core still holds.
func TestPermissionTimesOrdered(t *testing.T) {
	harness := time.Duration(appdata.HookTimeout) * time.Second
	if permreq.StandingTime >= hookclient.StandingTime {
		t.Errorf("bunki-core holds a request %s, not less than the hook's %s", permreq.StandingTime, hookclient.StandingTime)
	}
	if hookclient.StandingTime >= harness {
		t.Errorf("the hook waits %s, not less than the harness's %s", hookclient.StandingTime, harness)
	}
}

// The same holds for a question, whose times are shorter.
func TestQuestionTimesOrdered(t *testing.T) {
	if permreq.QuestionTime >= hookclient.QuestionTime {
		t.Errorf("bunki-core holds a question %s, not less than the hook's %s", permreq.QuestionTime, hookclient.QuestionTime)
	}
	if hookclient.QuestionTime >= hookclient.StandingTime {
		t.Errorf("the hook waits %s for a question, not less than the %s for a request", hookclient.QuestionTime, hookclient.StandingTime)
	}
}
