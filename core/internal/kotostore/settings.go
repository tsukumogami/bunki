// Package kotostore reads the settings that say where one session's koto
// record is kept, for the one koto run that needs them: a person's answer to a
// question that session asked. They come from the env of the settings file in
// the session's own instance folder, and only for that run. Nothing here keeps
// them, and no error says more than which kind of thing was wrong: not the
// value, not the variable's name, not the file's path.
//
// core/tools/readonlycheck holds this file to the seven names below, Read to one
// caller outside this package, and the values, once they are in a Settings, to
// kotorun's AnswerNeed. Between the file and the Settings, in Read and pick, no
// rule follows them. So this is the package's one file, short enough to read
// whole, and the check holds it to the source that was reviewed: any change here,
// a comment's too, needs a new digest in that check's pinned.go.
package kotostore

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/tsukumogami/bunki/core/internal/fsread"
)

// The variables an answer's koto run may get, and no other.
const (
	nameBackend   = "KOTO_SESSION_BACKEND"
	nameEndpoint  = "KOTO_SESSION_CLOUD_ENDPOINT"
	nameBucket    = "KOTO_SESSION_CLOUD_BUCKET"
	nameRegion    = "KOTO_SESSION_CLOUD_REGION"
	namePathStyle = "KOTO_SESSION_CLOUD_PATH_STYLE"
	nameAccessKey = "KOTO_SESSION_CLOUD_ACCESS_KEY"
	nameSecretKey = "KOTO_SESSION_CLOUD_SECRET_KEY"
)

// The two backends koto has.
const (
	backendLocal = "local"
	backendCloud = "cloud"
)

// neededForCloud are the names koto needs beside the backend itself for the
// cloud one. The path style is passed when the file gives it and left out when
// it doesn't: koto then uses its own default, and a person who set it in koto's
// config keeps what they set. One given blank or not as text makes the file
// incomplete, since passing it on or leaving it out would both be a guess.
var neededForCloud = []string{nameEndpoint, nameBucket, nameRegion, nameAccessKey, nameSecretKey}

// maxFile is the most of a settings file that's read.
const maxFile = 1 << 20

// The reasons Read gives. None holds anything from the file.
var (
	ErrMissing    = errors.New("the session's instance has no settings file that can be read")
	ErrOutside    = errors.New("the settings file lies outside the session's instance")
	ErrShared     = errors.New("other users can read or change the settings file")
	ErrUnreadable = errors.New("the settings file isn't in the form bunki reads")
	ErrIncomplete = errors.New("the settings file lacks a setting koto needs")
)

// Settings are one session's store settings. The values sit behind a function,
// so nothing that prints a Settings, field by field or in any fmt form, can
// show one. The zero value has none.
type Settings struct{ env func() []string }

// hidden is what a Settings prints as.
const hidden = "store settings"

// String hides the values.
func (s Settings) String() string { return hidden }

// GoString hides the values from %#v.
func (s Settings) GoString() string { return hidden }

// Format hides the values from every other fmt form.
func (s Settings) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(hidden)) }

// MarshalJSON hides the values from an answer to the page.
func (s Settings) MarshalJSON() ([]byte, error) { return json.Marshal(hidden) }

// Known reports whether the settings were read.
func (s Settings) Known() bool { return s.env != nil }

// StoreEnv takes the values out, as NAME=value, for a process's environment.
// Only kotorun's AnswerNeed may name it, for its one run of koto, and only that
// run calls it (core/tools/readonlycheck).
func (s Settings) StoreEnv() []string {
	if s.env == nil {
		return nil
	}
	return s.env()
}

// Read reads the store settings of the session whose instance folder is
// instance. The file counts only when, with every link followed, it lies inside
// that folder, it's a regular file no other user can read or change, and it
// holds what koto needs. A setting that's missing is never filled in from
// anywhere else. A program of the same user that swaps a folder for a link between
// the two steps, or that made the file a second name of one elsewhere, isn't
// noticed; it could write any settings into the file as well.
func Read(instance string) (Settings, error) {
	folder, err := fsread.Resolve(instance)
	if err != nil {
		return Settings{}, ErrMissing
	}
	file, err := fsread.Resolve(filepath.Join(folder, ".claude", "settings.json"))
	if err != nil {
		return Settings{}, ErrMissing
	}
	if !strings.HasPrefix(file, strings.TrimSuffix(folder, "/")+"/") {
		return Settings{}, ErrOutside
	}
	data, err := fsread.ReadPrivate(file, maxFile)
	if errors.Is(err, fsread.ErrNotPrivate) {
		return Settings{}, ErrShared
	}
	if errors.Is(err, fsread.ErrTooLarge) || errors.Is(err, fsread.ErrNotRegular) {
		return Settings{}, ErrUnreadable
	}
	if err != nil {
		return Settings{}, ErrMissing
	}
	env, err := pick(data)
	if err != nil {
		return Settings{}, err
	}
	return Settings{env: func() []string { return append([]string(nil), env...) }}, nil
}

// pick takes the variables an answer needs from a settings file, as NAME=value.
func pick(data []byte) ([]string, error) {
	var file struct {
		Env map[string]json.RawMessage `json:"env"`
	}
	// The decoder's own error could quote the file, so it's dropped.
	if json.Unmarshal(data, &file) != nil {
		return nil, ErrUnreadable
	}
	value := func(name string) string {
		var v string
		raw, ok := file.Env[name]
		if !ok || json.Unmarshal(raw, &v) != nil || strings.TrimSpace(v) == "" || strings.ContainsFunc(v, unicode.IsControl) {
			return ""
		}
		return v
	}
	switch value(nameBackend) {
	case backendLocal:
		return []string{nameBackend + "=" + backendLocal}, nil
	case backendCloud:
	default:
		return nil, ErrIncomplete
	}
	env := []string{nameBackend + "=" + backendCloud}
	for _, name := range neededForCloud {
		v := value(name)
		if v == "" {
			return nil, ErrIncomplete
		}
		env = append(env, name+"="+v)
	}
	if _, given := file.Env[namePathStyle]; given {
		v := value(namePathStyle)
		if v == "" {
			return nil, ErrIncomplete
		}
		env = append(env, namePathStyle+"="+v)
	}
	return env, nil
}
