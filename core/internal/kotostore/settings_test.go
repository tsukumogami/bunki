package kotostore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Every value here is made up.
var madeUp = map[string]string{
	nameBackend:   "cloud",
	nameEndpoint:  "https://store.invalid",
	nameBucket:    "made-up-bucket",
	nameRegion:    "made-up-region",
	nameAccessKey: "made-up-access",
	nameSecretKey: "made-up-secret",
}

// with is madeUp with changes; a value of "-" leaves the name out.
func with(changes map[string]string) map[string]string {
	env := map[string]string{}
	for k, v := range madeUp {
		env[k] = v
	}
	for k, v := range changes {
		if v == "-" {
			delete(env, k)
		} else {
			env[k] = v
		}
	}
	return env
}

func fileOf(t *testing.T, env map[string]string) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{"env": env, "permissions": map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// instance makes an instance folder whose settings file holds data.
func instance(t *testing.T, data []byte, mode os.FileMode) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, ".claude", "settings.json"), data, mode)
	return dir
}

func put(t *testing.T, path string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
	// The umask can take bits off what WriteFile was asked for.
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func names(env []string) []string {
	var out []string
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

func TestReadTakesOnlyTheStoreNames(t *testing.T) {
	env := with(map[string]string{
		"KOTO_SESSION_CLOUD_TOKEN": "made-up-other", "PATH": "/made/up", "koto_session_backend": "local",
	})
	s, err := Read(instance(t, fileOf(t, env), 0o600))
	if err != nil {
		t.Fatal(err)
	}
	got := names(s.StoreEnv())
	want := []string{nameBackend, nameEndpoint, nameBucket, nameRegion, nameAccessKey, nameSecretKey}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("names %v, want %v", got, want)
	}
	for _, kv := range s.StoreEnv() {
		name, v, _ := strings.Cut(kv, "=")
		if v != madeUp[name] {
			t.Errorf("%s has another value than the file's", name)
		}
	}
}

func TestPathStyleIsPassedOnlyWhenGiven(t *testing.T) {
	s, err := Read(instance(t, fileOf(t, with(map[string]string{namePathStyle: "true"})), 0o600))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(s.StoreEnv(), namePathStyle+"=true") {
		t.Error("the path style in the file isn't passed")
	}
	s, err = Read(instance(t, fileOf(t, madeUp), 0o600))
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(names(s.StoreEnv()), namePathStyle) {
		t.Error("a path style the file doesn't give is passed")
	}
	for _, bad := range []string{"", "  ", "tr\nue"} {
		if _, err := Read(instance(t, fileOf(t, with(map[string]string{namePathStyle: bad})), 0o600)); !errors.Is(err, ErrIncomplete) {
			t.Errorf("a path style of %q: %v, want ErrIncomplete", bad, err)
		}
	}
}

func TestLocalBackendNeedsNothingElse(t *testing.T) {
	s, err := Read(instance(t, fileOf(t, with(map[string]string{nameBackend: "local", nameSecretKey: "-"})), 0o600))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.StoreEnv(); !slices.Equal(got, []string{nameBackend + "=local"}) {
		t.Errorf("a local store gets %d settings, want the backend alone", len(got))
	}
}

func TestMissingSettingIsNeverFilledIn(t *testing.T) {
	for _, name := range append([]string{nameBackend}, neededForCloud...) {
		t.Setenv(name, "made-up-from-bunki")
		for _, bad := range []string{"-", "", "  ", "a\nb"} {
			s, err := Read(instance(t, fileOf(t, with(map[string]string{name: bad})), 0o600))
			if !errors.Is(err, ErrIncomplete) || s.Known() || s.StoreEnv() != nil {
				t.Errorf("%s as %q: %v, known %v; want ErrIncomplete and nothing", name, bad, err, s.Known())
			}
		}
	}
	if _, err := Read(instance(t, fileOf(t, with(map[string]string{nameBackend: "other"})), 0o600)); !errors.Is(err, ErrIncomplete) {
		t.Errorf("a backend koto doesn't have: %v", err)
	}
}

func TestFileOthersCanUseIsRefused(t *testing.T) {
	for _, mode := range []os.FileMode{0o640, 0o604, 0o620, 0o602, 0o644} {
		if _, err := Read(instance(t, fileOf(t, madeUp), mode)); !errors.Is(err, ErrShared) {
			t.Errorf("mode %o: %v, want ErrShared", mode, err)
		}
	}
}

func TestFileOutsideTheInstanceIsRefused(t *testing.T) {
	other := instance(t, fileOf(t, madeUp), 0o600)
	t.Run("the file is a link", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, ".claude"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(other, ".claude", "settings.json"), filepath.Join(dir, ".claude", "settings.json")); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(dir); !errors.Is(err, ErrOutside) {
			t.Errorf("%v, want ErrOutside", err)
		}
	})
	t.Run("its folder is a link", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Symlink(filepath.Join(other, ".claude"), filepath.Join(dir, ".claude")); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(dir); !errors.Is(err, ErrOutside) {
			t.Errorf("%v, want ErrOutside", err)
		}
	})
	t.Run("a folder whose name starts the same", func(t *testing.T) {
		root := t.TempDir()
		for _, d := range []string{"inst", "inst-2"} {
			if err := os.MkdirAll(filepath.Join(root, d, ".claude"), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		put(t, filepath.Join(root, "inst-2", ".claude", "settings.json"), fileOf(t, madeUp), 0o600)
		if err := os.Symlink(filepath.Join(root, "inst-2", ".claude", "settings.json"), filepath.Join(root, "inst", ".claude", "settings.json")); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(filepath.Join(root, "inst")); !errors.Is(err, ErrOutside) {
			t.Errorf("%v, want ErrOutside", err)
		}
	})
	t.Run("a link that stays inside", func(t *testing.T) {
		dir := instance(t, fileOf(t, madeUp), 0o600)
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(dir, link); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(link); err != nil {
			t.Errorf("an instance reached through a link: %v", err)
		}
	})
}

func TestNoFileAndBadFile(t *testing.T) {
	if _, err := Read(t.TempDir()); !errors.Is(err, ErrMissing) {
		t.Errorf("no file: %v", err)
	}
	if _, err := Read(filepath.Join(t.TempDir(), "gone")); !errors.Is(err, ErrMissing) {
		t.Errorf("no folder: %v", err)
	}
	if os.Geteuid() != 0 { // root opens it all the same
		if _, err := Read(instance(t, fileOf(t, madeUp), 0)); !errors.Is(err, ErrMissing) {
			t.Errorf("a file that can't be opened: %v, want ErrMissing", err)
		}
	}
	for _, bad := range []string{"", "[]", `{"env": "made-up-secret"}`, `{"env": {"a": `} {
		_, err := Read(instance(t, []byte(bad), 0o600))
		if !errors.Is(err, ErrUnreadable) {
			t.Errorf("%q: %v, want ErrUnreadable", bad, err)
		}
	}
	if _, err := Read(instance(t, []byte(`{}`), 0o600)); !errors.Is(err, ErrIncomplete) {
		t.Errorf("no env: %v, want ErrIncomplete", err)
	}
	big := append(fileOf(t, madeUp), make([]byte, maxFile)...)
	if _, err := Read(instance(t, big, 0o600)); !errors.Is(err, ErrUnreadable) {
		t.Errorf("a file over the limit: %v, want ErrUnreadable", err)
	}
}

// The four methods that print a Settings give the fixed words and nothing else,
// whatever store it holds and however fmt is asked. The digest of settings.go holds
// them too, but somebody can renew that.
func TestPrintsAsFixedWords(t *testing.T) {
	const words = "store settings"
	settings := map[string]Settings{"none": {}}
	for name, env := range map[string]map[string]string{"cloud": madeUp, "local": {nameBackend: backendLocal}} {
		s, err := Read(instance(t, fileOf(t, env), 0o600))
		if err != nil {
			t.Fatal(err)
		}
		settings[name] = s
	}
	for name, s := range settings {
		if s.String() != words {
			t.Errorf("%s: String gives something else than the fixed words", name)
		}
		if s.GoString() != words {
			t.Errorf("%s: GoString gives something else than the fixed words", name)
		}
		for _, flags := range []string{"", "+", "-", "#", " ", "0", "+#", "40", ".3", "8.3"} {
			for verb := 'A'; verb <= 'z'; verb++ {
				// fmt answers %T, %p and %w itself, and the signs between Z and a are no verbs.
				if verb > 'Z' && verb < 'a' || strings.ContainsRune("Tpw", verb) {
					continue
				}
				if form := "%" + flags + string(verb); fmt.Sprintf(form, s) != words {
					t.Errorf("%s: Format gives something else than the fixed words for %s", name, form)
				}
			}
		}
		direct, err := s.MarshalJSON()
		if err != nil || string(direct) != `"`+words+`"` {
			t.Errorf("%s: MarshalJSON gives something else than the fixed words, quoted", name)
		}
		if b, err := json.Marshal(s); err != nil || string(b) != `"`+words+`"` {
			t.Errorf("%s: a Settings in an answer is something else than the fixed words, quoted", name)
		}
	}
}

// TestValuesNeverPrint prints a Settings that holds all seven, as a value, as a
// pointer and inside other values, and every error, in the ways a log line, an
// error text or an answer to the page could.
func TestValuesNeverPrint(t *testing.T) {
	seven := with(map[string]string{namePathStyle: "made-up-style"})
	dir := instance(t, fileOf(t, seven), 0o600)
	s, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.StoreEnv()) != 7 {
		t.Fatalf("the settings hold %d values, want all seven", len(s.StoreEnv()))
	}
	type holder struct {
		S Settings
		P *Settings
		l []Settings
	}
	var out []string
	for _, v := range []any{s, &s, holder{s, &s, []Settings{s}}, map[string]Settings{"a": s}} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
			out = append(out, fmt.Sprintf(verb, v))
		}
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, string(b))
	}
	// fmt asks Format for every form, so nothing above calls the last two.
	out = append(out, fmt.Errorf("wrapped: %v", s).Error(), s.String(), s.GoString())
	for _, bad := range [][]byte{
		fileOf(t, with(map[string]string{nameRegion: "-"})),
		append(fileOf(t, madeUp), "made-up-secret"...),
		[]byte(`{"env": "made-up-secret"}`),
	} {
		_, err := Read(instance(t, bad, 0o600))
		if err == nil {
			t.Fatal("a bad file was read")
		}
		out = append(out, fmt.Sprintf("%v %+v %#v", err, err, err))
	}
	for _, text := range out {
		for name, v := range seven {
			if strings.Contains(text, v) {
				t.Errorf("a printed form holds the value of %s", name)
			}
		}
		if strings.Contains(text, "made-up") || strings.Contains(text, "store.invalid") || strings.Contains(text, "KOTO_") || strings.Contains(text, dir) {
			t.Errorf("a printed form holds something of the file: %s", text)
		}
	}
}
