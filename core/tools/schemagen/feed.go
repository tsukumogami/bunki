package main

import (
	"fmt"
	"reflect"
	"slices"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
)

// feedSchema names the lines of bunki-core's feed.
const feedSchema = "bunki.feed/v1"

// lineFields are the fields of a store.Line each kind of line may have, beside
// its kind.
var lineFields = map[string][]string{
	store.LineHello:  {"feed"},
	store.LineCommit: {"seq", "whole", "folders", "put", "talks", "drop"},
	store.LineBeat:   {},
}

// entryKeys are the patterns of the keys a commit puts, with what each kind of
// key holds. Conversations go in talks, under talkKeys.
var entryKeys = map[string]store.Value{
	"^list$":         store.List{},
	"^session/.+$":   store.Session{},
	"^needs/.+$":     store.Needs{},
	"^raiser/.+/.+$": store.Raiser{},
	"^steps/.+$":     store.Steps{},
	"^lineage/.+$":   store.Lineage{},
}

const (
	talkKeys = "^talk/.+$"
	dropKeys = "^(list$|(session|talk|needs|raiser|steps|lineage)/.)"
)

// feedLine describes one line of the feed: a hello, a commit or a beat, each
// with its own fields alone.
func feedLine() (map[string]any, error) {
	put := map[string]any{}
	for pattern, v := range entryKeys {
		s, err := object(reflect.TypeOf(v))
		if err != nil {
			return nil, err
		}
		put[pattern] = s
	}
	tail, err := object(reflect.TypeOf(store.Tail{}))
	if err != nil {
		return nil, err
	}
	fields := map[string]any{
		"feed":    map[string]any{"minLength": 1, "type": "string"},
		"seq":     map[string]any{"minimum": 1, "type": "integer"},
		"whole":   map[string]any{"type": "boolean"},
		"folders": keyed(map[string]any{"^.": map[string]any{"minLength": 1, "type": "string"}}),
		"put":     keyed(put),
		"talks":   keyed(map[string]any{talkKeys: tail}),
		"drop":    map[string]any{"items": map[string]any{"pattern": dropKeys, "type": "string"}, "type": "array"},
	}
	kinds := []any{}
	described := []string{"kind"}
	for _, kind := range []string{store.LineHello, store.LineCommit, store.LineBeat} {
		props := map[string]any{"kind": map[string]any{"const": kind, "type": "string"}}
		required := []string{"kind"}
		for _, name := range lineFields[kind] {
			props[name] = fields[name]
			described = append(described, name)
		}
		if kind == store.LineHello {
			required = []string{"feed", "kind"}
		}
		kinds = append(kinds, map[string]any{
			"additionalProperties": false, "properties": props, "required": required, "type": "object",
		})
	}
	// A field the line gains belongs to one of its kinds.
	line := reflect.TypeOf(store.Line{})
	for i := range line.NumField() {
		if name := jsonName(line.Field(i)); !slices.Contains(described, name) {
			return nil, fmt.Errorf("no kind of line has the field %s of store.Line", name)
		}
	}
	return map[string]any{"oneOf": kinds}, nil
}

// keyed describes an object by the patterns its keys match.
func keyed(patterns map[string]any) map[string]any {
	return map[string]any{"additionalProperties": false, "patternProperties": patterns, "type": "object"}
}

func init() {
	entry := func(name string) map[string]any { return overrides["TaskEntry."+name] }
	at := map[string]any{"format": "date-time", "type": "string"}
	for name, s := range map[string]map[string]any{
		"List.mode":            overrides["TaskList.mode"],
		"OutOfDate.since":      at,
		"StaleWorkspace.since": at,
		"Session.mark":         entry("mark"),
		// These are as in the task list.
		"Session.dispatch_role": entry("dispatch_role"),
		"Session.dialog_needs":  entry("dialog_needs"),

		"Talk.status":  overrides["Conversation.status"],
		"Sent.state":   {"enum": []string{store.SentOnItsWay, store.SentTaken, store.SentRefused, store.SentUnknown}, "type": "string"},
		"Sent.sent_at": at,

		"Needs.status":   {"enum": append(slices.Clone(pagedata.NeedsStatuses), store.NeedsReading), "type": "string"},
		"Need.need_kind": overrides["Need.need_kind"],
		"Need.identity":  overrides["Need.identity"],
		"Need.raised_at": at,

		"Needs.settled":      overrides["Needs.settled"],
		"Elsewhere.identity": overrides["Elsewhere.identity"],
		"Addressee.kind":     overrides["Addressee.kind"],

		"Steps.status":   overrides["Steps.status"],
		"Lineage.status": {"enum": []string{store.LineageRead, store.LineageNotRead, store.LineageFailed}, "type": "string"},
	} {
		overrides["store."+name] = s
	}
	from := map[string]any{"minimum": 0}
	for _, name := range []string{"Talk.start", "Talk.asked", "TalkItem.at", "Tail.keep"} {
		extras["store."+name] = from
	}
}
