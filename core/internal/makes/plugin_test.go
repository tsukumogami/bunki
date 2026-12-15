package makes

import (
	"context"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/wstrust"
)

func shirabe(t *testing.T) wstrust.Plugin {
	t.Helper()
	p, err := wstrust.NewPlugin("shirabe@shirabe")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestThePluginIsAddedWhenAskedBesideTrust(t *testing.T) {
	for _, c := range []struct {
		what              string
		trust, skills     bool
		plugin            bool
		config            string
		wantTrust, wantPl string
		wantText          string
	}{
		{"both asked", true, true, true, madeConfig, "added", "added",
			wstrust.Text(wstrust.Settings{Trust: true, Plugin: shirabe(t)})},
		{"skills alone", false, true, true, madeConfig, "", "added",
			wstrust.Text(wstrust.Settings{Plugin: shirabe(t)})},
		{"trust alone", true, false, true, madeConfig, "added", "",
			wstrust.Text(wstrust.Settings{Trust: true})},
		{"skills with no shirabe installed, trust asked", true, true, false, madeConfig, "added", "failed",
			wstrust.Text(wstrust.Settings{Trust: true})},
		{"skills with no shirabe installed, alone", false, true, false, madeConfig, "", "failed", ""},
		{"a claude table already there", true, true, true, "[claude]\n" + madeConfig, "present", "present", ""},
		{"no config to write", true, true, true, "", "failed", "failed", ""},
	} {
		t.Run(c.what, func(t *testing.T) {
			d, _ := openDir(t)
			f := newFake()
			m := New(context.Background(), d, f, testGrace)
			req, folder := trustRequest(t, c.trust, c.config)
			req.Skills = c.skills
			if c.plugin {
				req.Plugin = shirabe(t)
			}
			if _, err := m.Start(req); err != nil {
				t.Fatal(err)
			}
			f.say(t, reposLine, apiCloned, bothCloned)
			f.finish(m, niwarun.StreamResult{})
			last := m.State().Last
			if last == nil || last.Trust != c.wantTrust || last.Plugin != c.wantPl ||
				last.TrustSentence != trustSentence(c.wantTrust) || last.PluginSentence != pluginSentence(c.wantPl) {
				t.Fatalf("last = %+v, want trust %q plugin %q", last, c.wantTrust, c.wantPl)
			}
			if c.config != "" {
				if got := configOf(t, folder); got != c.config+c.wantText {
					t.Fatalf("config is\n%s\nwant\n%s", got, c.config+c.wantText)
				}
			}
		})
	}
}

func TestPluginOutcomesHaveTheirSentences(t *testing.T) {
	for outcome, want := range map[string]string{
		"added": PluginAddedSentence, "present": PluginPresentSentence, "failed": PluginFailedSentence, "": "", "other": "",
	} {
		if got := pluginSentence(outcome); got != want {
			t.Errorf("pluginSentence(%q) = %q, want %q", outcome, got, want)
		}
	}
}

func TestARetryKeepsTheMakesPlugin(t *testing.T) {
	d, _ := openDir(t)
	f := newFake()
	m := New(context.Background(), d, f, testGrace)
	req, _ := trustRequest(t, true, madeConfig)
	req.Skills, req.Plugin = true, shirabe(t)
	id, err := m.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	f.say(t, reposLine, apiCloned, webFailed, webNotCloned)
	f.finish(m, niwarun.StreamResult{})

	retry := newFake()
	m.niwa = retry
	if err := m.Retry(id, "web"); err != nil {
		t.Fatal(err)
	}
	retry.finish(m, niwarun.StreamResult{Cut: true})
	for _, k := range m.State().Records {
		if k.ID == id {
			if k.Last.Plugin != "added" || k.Last.PluginSentence != PluginAddedSentence || k.Last.Trust != "added" {
				t.Fatalf("kept record's last after a retry = %+v", k.Last)
			}
			return
		}
	}
	t.Fatal("no kept record after the retry")
}
