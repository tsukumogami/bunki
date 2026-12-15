package makes

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/wstrust"
)

// madeConfig stands in for the config `niwa workspace make` writes.
const madeConfig = "[workspace]\nname = \"acme\"\n"

// trustRequest is a make of a folder that already holds the config niwa
// writes, as it does once niwa has answered, with trust as asked. config
// "" leaves the folder without one.
func trustRequest(t *testing.T, trust bool, config string) (Request, string) {
	t.Helper()
	folder := filepath.Join(t.TempDir(), "acme")
	if err := os.MkdirAll(filepath.Join(folder, ".niwa"), 0o755); err != nil {
		t.Fatal(err)
	}
	if config != "" {
		if err := os.WriteFile(filepath.Join(folder, wstrust.ConfigFile), []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	req := request(t)
	f, err := niwarun.NewFolder(folder)
	if err != nil {
		t.Fatal(err)
	}
	req.Folder, req.Trust = f, trust
	return req, folder
}

func configOf(t *testing.T, folder string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(folder, wstrust.ConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestTrustIsAddedOnlyWhenAskedAndTheMakeAnswered(t *testing.T) {
	for _, c := range []struct {
		what      string
		trust     bool
		lines     []string
		res       niwarun.StreamResult
		wantTrust string
	}{
		{"asked, finished", true, []string{reposLine, apiCloned, bothCloned}, niwarun.StreamResult{}, string(wstrust.Added)},
		{"asked, not finished", true, []string{reposLine, apiCloned, webFailed, webNotCloned}, niwarun.StreamResult{}, string(wstrust.Added)},
		{"not asked, finished", false, []string{reposLine, apiCloned, bothCloned}, niwarun.StreamResult{}, ""},
		{"asked, refused", true, []string{refusedLine}, niwarun.StreamResult{}, ""},
		{"asked, cut off", true, []string{reposLine}, niwarun.StreamResult{Cancelled: true}, ""},
		{"asked, no answer", true, []string{reposLine}, niwarun.StreamResult{Cut: true}, ""},
	} {
		t.Run(c.what, func(t *testing.T) {
			d, _ := openDir(t)
			f := newFake()
			m := New(context.Background(), d, f, testGrace)
			req, folder := trustRequest(t, c.trust, madeConfig)
			id, err := m.Start(req)
			if err != nil {
				t.Fatal(err)
			}
			f.say(t, c.lines...)
			f.finish(m, c.res)

			st := m.State()
			if st.Last == nil || st.Last.Trust != c.wantTrust || st.Last.TrustSentence != trustSentence(c.wantTrust) {
				t.Fatalf("last = %+v, want trust %q", st.Last, c.wantTrust)
			}
			want := madeConfig
			if c.wantTrust == string(wstrust.Added) {
				want += wstrust.Text(wstrust.Settings{Trust: true})
			}
			if got := configOf(t, folder); got != want {
				t.Fatalf("config is\n%s\nwant\n%s", got, want)
			}
			// A kept record says what trust did, for the page's record view.
			for _, k := range st.Records {
				if k.ID == id && (k.Last.Trust != c.wantTrust || k.Last.TrustSentence != trustSentence(c.wantTrust)) {
					t.Fatalf("kept record's last = %+v, want trust %q", k.Last, c.wantTrust)
				}
			}
		})
	}
}

func TestTrustOutcomesHaveTheirSentences(t *testing.T) {
	for _, c := range []struct {
		what   string
		config string
		want   wstrust.Outcome
		say    string
	}{
		{"a claude table already there", "[claude]\ntrust_instances = false\n" + madeConfig, wstrust.Present, TrustPresentSentence},
		{"no config to write", "", wstrust.Failed, TrustFailedSentence},
	} {
		t.Run(c.what, func(t *testing.T) {
			d, _ := openDir(t)
			f := newFake()
			m := New(context.Background(), d, f, testGrace)
			req, folder := trustRequest(t, true, c.config)
			if _, err := m.Start(req); err != nil {
				t.Fatal(err)
			}
			f.say(t, reposLine, apiCloned, bothCloned)
			f.finish(m, niwarun.StreamResult{})
			last := m.State().Last
			if last == nil || last.Result != Finished || last.Trust != string(c.want) || last.TrustSentence != c.say {
				t.Fatalf("last = %+v", last)
			}
			if c.config != "" && configOf(t, folder) != c.config {
				t.Fatal("bunki changed a config that already had a claude setting")
			}
			if c.config == "" {
				if _, err := os.Stat(filepath.Join(folder, wstrust.ConfigFile)); !os.IsNotExist(err) {
					t.Fatalf("bunki made a config niwa didn't: %v", err)
				}
			}
		})
	}
}

func TestARetryKeepsTheMakesTrust(t *testing.T) {
	d, _ := openDir(t)
	f := newFake()
	m := New(context.Background(), d, f, testGrace)
	req, _ := trustRequest(t, true, madeConfig)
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
			if k.Last.Result != Unreadable || k.Last.Trust != string(wstrust.Added) || k.Last.TrustSentence != TrustAddedSentence {
				t.Fatalf("kept record's last after a retry = %+v", k.Last)
			}
			return
		}
	}
	t.Fatal("no kept record after the retry")
}
