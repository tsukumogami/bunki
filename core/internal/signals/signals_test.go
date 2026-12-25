package signals

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"
)

// line is one koto line, its id made of n so two differ.
func line(n int) string {
	return "\n" + `{"v":1,"id":"` + strconv.Itoa(n) + `","changes":[{"session":"build","kinds":["question"],"anchors":["anchor-a"],"above":[]}]}` + "\n"
}

type seen struct {
	path    string
	at      time.Time
	asked   int
	changes []Change
	all     int
}

func follow(t *testing.T) (*Watcher, *seen) {
	t.Helper()
	got := &seen{path: filepath.Join(t.TempDir(), "changes"), at: time.Unix(1000, 0)}
	w := &Watcher{Now: func() time.Time { return got.at }}
	w.Find = func(context.Context) string { got.asked++; return got.path }
	w.Changed = func(c []Change, all bool) {
		got.changes = append(got.changes, c...)
		if all {
			got.all++
		}
	}
	return w, got
}

func write(t *testing.T, path, text string, flag int) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|flag, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func look(w *Watcher) State {
	w.Look(context.Background())
	s, _, _ := w.State()
	return s
}

func TestALineIsToldOnce(t *testing.T) {
	w, got := follow(t)
	write(t, got.path, line(1), os.O_APPEND)
	look(w)
	if got.all != 1 || len(got.changes) != 0 {
		t.Fatalf("the first look: %+v, want a change of everything", got)
	}
	look(w)
	write(t, got.path, line(2), os.O_APPEND)
	look(w)
	look(w)
	if got.all != 1 || len(got.changes) != 1 || got.changes[0].Anchors[0] != "anchor-a" {
		t.Errorf("after one more line: %+v, want that line once", got)
	}
	// Half a line waits for its other half.
	text := line(3)
	write(t, got.path, text[:20], os.O_APPEND)
	look(w)
	write(t, got.path, text[20:], os.O_APPEND)
	look(w)
	if got.all != 1 || len(got.changes) != 2 {
		t.Errorf("after a line in two halves: %+v, want it once", got)
	}
}

func TestALineIsReadWhole(t *testing.T) {
	got, more := parse([]byte(`{"v":1,"id":"1","new":1,"changes":[
		{"session":"a","kinds":["step","wait"],"anchors":["anchor-a"],"above":["anchor-b"],"raisers":["r"],"dir":"/w"},
		{"session":"b","kinds":["mode","session"]}]}`))
	want := []Change{
		{Session: "a", Kinds: Kinds{Step: true, Wait: true}, Anchors: []string{"anchor-a"}, Above: []string{"anchor-b"}, Raisers: []string{"r"}, Dir: "/w"},
		{Session: "b", Kinds: Kinds{Mode: true, Session: true}},
	}
	if more || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v, want %+v", got, more, want)
	}
}

func TestWhatCantBeFollowedIsAChangeOfEverything(t *testing.T) {
	for name, do := range map[string]func(t *testing.T, path string){
		"cut in place": func(t *testing.T, path string) { write(t, path, line(9), os.O_TRUNC) },
		// Longer than it was: only the line read last gives it away.
		"cut and written past where it was read to": func(t *testing.T, path string) {
			write(t, path, line(3)+line(4)+line(5), os.O_TRUNC)
		},
		"replaced": func(t *testing.T, path string) {
			if err := os.Rename(path, path+".old"); err != nil {
				t.Fatal(err)
			}
			write(t, path, line(1)+line(2)+line(3), 0)
		},
		"a line that says more": func(t *testing.T, path string) {
			write(t, path, `{"v":1,"changes":[],"more":true}`+"\n", os.O_APPEND)
		},
		"an unknown kind": func(t *testing.T, path string) {
			write(t, path, `{"v":1,"changes":[{"session":"s","kinds":["moon"]}]}`+"\n", os.O_APPEND)
		},
		"a later version": func(t *testing.T, path string) {
			write(t, path, `{"v":2,"changes":[{"session":"s","kinds":["step"]}]}`+"\n", os.O_APPEND)
		},
		"no JSON": func(t *testing.T, path string) { write(t, path, "{\n", os.O_APPEND) },
	} {
		t.Run(name, func(t *testing.T) {
			w, got := follow(t)
			write(t, got.path, line(1)+line(2), 0)
			look(w)
			do(t, got.path)
			look(w)
			look(w)
			if got.all != 2 || len(got.changes) != 0 {
				t.Errorf("got %+v, want a second change of everything", got)
			}
		})
	}
}

func TestAfterASleepEverythingIsAskedAfresh(t *testing.T) {
	w, got := follow(t)
	write(t, got.path, line(1), 0)
	look(w)
	got.at = got.at.Add(slept)
	look(w)
	if got.all != 1 {
		t.Errorf("after %s: %d changes of everything, want 1", slept, got.all)
	}
	got.at = got.at.Add(slept + time.Second)
	look(w)
	look(w)
	if got.all != 2 {
		t.Errorf("after longer: %d changes of everything, want 2", got.all)
	}
}

func TestAFileThatGoesIsLostAndComesBack(t *testing.T) {
	w, got := follow(t)
	if s := look(w); s != Never {
		t.Errorf("with no file yet: %v, want Never", s)
	}
	write(t, got.path, line(1), 0)
	if s := look(w); s != Following {
		t.Errorf("with the file: %v, want Following", s)
	}
	if err := os.Remove(got.path); err != nil {
		t.Fatal(err)
	}
	look(w)
	if s, since, reason := w.State(); s != Lost || since.IsZero() || reason == "" {
		t.Errorf("with it gone: %v %v %q, want Lost with a time and a reason", s, since, reason)
	}
	write(t, got.path, line(1), 0)
	if s := look(w); s != Following || got.all != 2 {
		t.Errorf("with it back: %v, %d changes of everything, want Following and 2", s, got.all)
	}
	if got.asked != 1 {
		t.Errorf("koto was asked where the file is %d times, want once", got.asked)
	}
}

func TestAFileThatIsntThePersonsAloneIsLost(t *testing.T) {
	for name, do := range map[string]func(path string) error{
		"unreadable":          func(path string) error { return os.Chmod(path, 0) },
		"writable by a group": func(path string) error { return os.Chmod(path, 0o620) },
		"a symlink": func(path string) error {
			if err := os.Rename(path, path+".real"); err != nil {
				return err
			}
			return os.Symlink(path+".real", path)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, got := follow(t)
			write(t, got.path, line(1), 0)
			look(w)
			if err := do(got.path); err != nil {
				t.Fatal(err)
			}
			if s := look(w); s != Lost {
				t.Errorf("got %v, want Lost", s)
			}
		})
	}
}

// A koto that names no file is asked again a minute later, not at every look.
func TestAKotoThatWritesNoneIsAskedAgainEachMinute(t *testing.T) {
	w, got := follow(t)
	path := got.path
	write(t, path, line(1), 0)
	got.path = ""
	for range 3 {
		if s := look(w); s != Never {
			t.Errorf("got %v, want Never", s)
		}
	}
	if got.asked != 1 {
		t.Errorf("koto was asked %d times at once, want 1", got.asked)
	}
	got.at, got.path = got.at.Add(askAgain), path
	if s := look(w); s != Following || got.asked != 2 {
		t.Errorf("a minute later: %v after %d askings, want Following after 2", s, got.asked)
	}
}

func TestPathInTakesOnlyWhatKotoMeans(t *testing.T) {
	for answer, want := range map[string]string{
		`{"sessions":"/s","changes":{"version":1,"path":"/s/.changes.jsonl"}}`: "/s/.changes.jsonl",
		`{"sessions":"/s"}`: "",
		`{"changes":{"version":2,"path":"/s/.changes.jsonl"}}`: "",
		`{"changes":{"version":1,"path":"s/.changes.jsonl"}}`:  "",
		`{"changes":{"version":1,"path":"/s/../x"}}`:           "",
		`koto`: "",
	} {
		if got := PathIn([]byte(answer)); got != want {
			t.Errorf("%s: got %q, want %q", answer, got, want)
		}
	}
}
