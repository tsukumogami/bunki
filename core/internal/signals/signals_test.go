package signals

import (
	"os"
	"path/filepath"
	"testing"
)

const line = `{"v":1,"kind":"need","session":"build","anchors":["anchor-a"],"token":"1"}` + "\n"

type seen struct {
	changes []Change
	all     int
}

func follow(t *testing.T) (*Watcher, *seen) {
	t.Helper()
	got := &seen{}
	w := &Watcher{Path: filepath.Join(t.TempDir(), ".changes")}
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

func state(w *Watcher) State {
	s, _, _ := w.State()
	return s
}

func TestALineIsToldOnce(t *testing.T) {
	w, got := follow(t)
	write(t, w.Path, line, os.O_APPEND)
	w.Look()
	if got.all != 1 || len(got.changes) != 0 {
		t.Fatalf("the first look: %+v, want a change of everything", got)
	}
	w.Look()
	write(t, w.Path, line, os.O_APPEND)
	w.Look()
	w.Look()
	if got.all != 1 || len(got.changes) != 1 || got.changes[0].Anchors[0] != "anchor-a" {
		t.Errorf("after one more line: %+v, want that line once", got)
	}
}

func TestWhatCantBeFollowedIsAChangeOfEverything(t *testing.T) {
	for name, do := range map[string]func(t *testing.T, path string){
		"cut in place": func(t *testing.T, path string) { write(t, path, `{"v":1}`+"\n", os.O_TRUNC) },
		"replaced": func(t *testing.T, path string) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			write(t, path, line+line+line, 0)
		},
		"an unknown kind": func(t *testing.T, path string) {
			write(t, path, `{"v":1,"kind":"moon","session":"s"}`+"\n", os.O_APPEND)
		},
		"a later version": func(t *testing.T, path string) {
			write(t, path, `{"v":2,"kind":"need","session":"s"}`+"\n", os.O_APPEND)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, got := follow(t)
			write(t, w.Path, line+line, 0)
			w.Look()
			do(t, w.Path)
			w.Look()
			if got.all != 2 || len(got.changes) != 0 {
				t.Errorf("got %+v, want a second change of everything", got)
			}
		})
	}
}

func TestAFileThatGoesIsLostAndComesBack(t *testing.T) {
	w, got := follow(t)
	w.Look()
	if state(w) != Never {
		t.Errorf("with no file yet: %v, want Never", state(w))
	}
	write(t, w.Path, line, 0)
	w.Look()
	if state(w) != Following {
		t.Errorf("with the file: %v, want Following", state(w))
	}
	if err := os.Remove(w.Path); err != nil {
		t.Fatal(err)
	}
	w.Look()
	if s, since, reason := w.State(); s != Lost || since.IsZero() || reason == "" {
		t.Errorf("with it gone: %v %v %q, want Lost with a time and a reason", s, since, reason)
	}
	write(t, w.Path, line, 0)
	w.Look()
	if state(w) != Following || got.all != 2 {
		t.Errorf("with it back: %v, %d changes of everything, want Following and 2", state(w), got.all)
	}
}

func TestAFileMadeUnreadableIsLost(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	w, _ := follow(t)
	write(t, w.Path, line, 0)
	w.Look()
	if err := os.Chmod(w.Path, 0); err != nil {
		t.Fatal(err)
	}
	w.Look()
	if state(w) != Lost {
		t.Errorf("got %v, want Lost", state(w))
	}
}
