// Command schemagen writes the JSON Schemas of the documents bunki-core
// serves, schema/bunki.task-list.v1.json, schema/bunki.conversation.v1.json,
// schema/bunki.call.v1.json, schema/bunki.lineage.v1.json,
// schema/bunki.steps.v1.json, schema/bunki.needs.v1.json,
// schema/bunki.need-answer.v1.json, schema/bunki.need-answered.v1.json,
// schema/bunki.wait.v1.json,
// schema/bunki.mode.v1.json, schema/bunki.agents.v1.json,
// schema/bunki.agent.v1.json and schema/bunki.feed.v1.json, from the Go
// types bunki-core encodes them with, so the committed schemas can't drift
// from what the core serves.
//
// Run it from the repository root. With -check it writes nothing: it exits 1
// and prints the schema it would write for each committed file that differs.
//
// It's test tooling, outside bunki-core's binary, so it may write files.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
	"github.com/tsukumogami/bunki/core/internal/tasks"
	"github.com/tsukumogami/bunki/core/internal/transcript"
)

// idBase is what each schema's $id starts with; its path follows.
const idBase = "https://github.com/tsukumogami/bunki/"

// Document is one schema schemagen writes: where it lives from the
// repository root, its title, and the Go type it describes, or what describes
// it when one type doesn't.
type Document struct {
	Path     string
	Title    string
	Type     reflect.Type
	Describe func() (map[string]any, error)
}

// Documents are the schemas schemagen writes, one per served document.
var Documents = []Document{
	{Path: "schema/bunki.task-list.v1.json", Title: pagedata.TaskListSchema, Type: reflect.TypeOf(pagedata.TaskList{})},
	{Path: "schema/bunki.conversation.v1.json", Title: pagedata.ConversationSchema, Type: reflect.TypeOf(pagedata.Conversation{})},
	{Path: "schema/bunki.call.v1.json", Title: pagedata.CallTextSchema, Type: reflect.TypeOf(pagedata.CallText{})},
	{Path: "schema/bunki.lineage.v1.json", Title: pagedata.LineageSchema, Type: reflect.TypeOf(pagedata.Lineage{})},
	{Path: "schema/bunki.steps.v1.json", Title: pagedata.StepsSchema, Type: reflect.TypeOf(pagedata.Steps{})},
	{Path: "schema/bunki.needs.v1.json", Title: pagedata.NeedsSchema, Type: reflect.TypeOf(pagedata.Needs{})},
	{Path: "schema/bunki.need-answer.v1.json", Title: pagedata.NeedAnswerSchema, Type: reflect.TypeOf(pagedata.NeedAnswer{})},
	{Path: "schema/bunki.need-answered.v1.json", Title: pagedata.NeedAnsweredSchema, Type: reflect.TypeOf(pagedata.NeedAnswered{})},
	{Path: "schema/bunki.wait.v1.json", Title: pagedata.WaitSchema, Type: reflect.TypeOf(pagedata.WaitDoc{})},
	{Path: "schema/bunki.mode.v1.json", Title: pagedata.ModeSchema, Type: reflect.TypeOf(pagedata.ModeDoc{})},
	{Path: "schema/bunki.agents.v1.json", Title: pagedata.AgentsSchema, Type: reflect.TypeOf(pagedata.Agents{})},
	{Path: "schema/bunki.agent.v1.json", Title: pagedata.AgentConversationSchema, Type: reflect.TypeOf(pagedata.AgentConversation{})},
	{Path: "schema/bunki.feed.v1.json", Title: feedSchema, Describe: feedLine},
}

func main() {
	check := flag.Bool("check", false, "compare with the committed schemas instead of writing them")
	flag.Parse()

	status := 0
	for _, d := range Documents {
		out, err := Generate(d)
		if err != nil {
			fmt.Fprintf(os.Stderr, "schemagen: %s: %v\n", d.Path, err)
			os.Exit(1)
		}
		if !*check {
			if err := os.WriteFile(d.Path, out, 0o644); err != nil {
				fmt.Fprintf(os.Stderr, "schemagen: %v\n", err)
				os.Exit(1)
			}
			continue
		}
		committed, err := os.ReadFile(d.Path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "schemagen: %v\n", err)
			status = 1
			continue
		}
		if !bytes.Equal(committed, out) {
			fmt.Fprintf(os.Stderr, "schemagen: %s doesn't match the Go types; run `go run ./core/tools/schemagen` and commit the result. It should read:\n%s", d.Path, out)
			status = 1
			continue
		}
		fmt.Printf("%s matches the Go types\n", d.Path)
	}
	os.Exit(status)
}

// overrides replace the generated schema of a field, keyed by
// "<Go type name>.<json name>", where the Go type alone doesn't say enough. The
// name of a type of package store comes after "store." (see typeName).
var overrides = map[string]map[string]any{
	"TaskList.schema":         {"const": pagedata.TaskListSchema, "type": "string"},
	"TaskList.mode":           {"enum": []string{string(tasks.ModeListing), string(tasks.ModeRecords)}, "type": "string"},
	"TaskEntry.mark":          {"enum": pagedata.Marks, "type": "string"},
	"TaskEntry.dispatch_role": {"enum": pagedata.DispatchRoles, "type": "string"},
	"TaskEntry.dialog_needs": {
		"type":        "array",
		"items":       map[string]any{"type": "string", "pattern": pagedata.NeedIdentityPattern},
		"minItems":    1,
		"maxItems":    transcript.MaxDialogTags,
		"uniqueItems": true,
	},
	"Wait.kind":         {"enum": pagedata.WaitKinds, "type": "string"},
	"Held.state":        {"enum": pagedata.HeldStates, "type": "string"},
	"Held.created":      {"format": "date-time", "type": "string"},
	"Held.last_attempt": {"format": "date-time", "type": "string"},

	"Conversation.schema":        {"const": pagedata.ConversationSchema, "type": "string"},
	"Conversation.status":        {"enum": conversationStatuses, "type": "string"},
	"Item.kind":                  {"enum": itemKinds, "type": "string"},
	"CallFact.kind":              {"enum": pagedata.CallKinds, "type": "string"},
	"CallFact.state":             {"enum": pagedata.CallStates, "type": "string"},
	"CallFact.at":                {"format": "date-time", "type": "string"},
	"CallFact.ended_at":          {"format": "date-time", "type": "string"},
	"CallFact.size":              {"type": "integer"},
	"Notice.kind":                {"enum": pagedata.WaitKinds, "type": "string"},
	"Notice.reason":              {"enum": pagedata.NoticeReasons, "type": "string"},
	"Item.outcome":               {"enum": pagedata.Outcomes, "type": "string"},
	"Question.answer_in_session": {"enum": pagedata.QuestionReasons, "type": "string"},
	"Item.reason":                {"enum": pagedata.RefusalReasons, "type": "string"},
	"Item.time":                  {"format": "date-time", "type": "string"},
	"Question.raised_at":         {"format": "date-time", "type": "string"},

	"Agents.schema":            {"const": pagedata.AgentsSchema, "type": "string"},
	"Agents.status":            {"enum": pagedata.AgentsStatuses, "type": "string"},
	"AgentFact.state":          {"enum": pagedata.AgentStates, "type": "string"},
	"AgentFact.at":             {"format": "date-time", "type": "string"},
	"AgentFact.ended_at":       {"format": "date-time", "type": "string"},
	"AgentConversation.schema": {"const": pagedata.AgentConversationSchema, "type": "string"},
	"AgentConversation.status": {"enum": conversationStatuses, "type": "string"},

	"CallText.schema": {"const": pagedata.CallTextSchema, "type": "string"},
	"CallText.status": {"enum": pagedata.CallTextStatuses, "type": "string"},

	"Lineage.schema":        {"const": pagedata.LineageSchema, "type": "string"},
	"Lineage.status":        {"enum": pagedata.LineageStatuses, "type": "string"},
	"Steps.schema":          {"const": pagedata.StepsSchema, "type": "string"},
	"Steps.status":          {"enum": pagedata.StepStatuses, "type": "string"},
	"StepRun.last_activity": {"format": "date-time", "type": "string"},
	"StepEntry.entered_at":  {"format": "date-time", "type": "string"},

	"Needs.schema":   {"const": pagedata.NeedsSchema, "type": "string"},
	"Needs.status":   {"enum": pagedata.NeedsStatuses, "type": "string"},
	"Need.need_kind": {"enum": pagedata.NeedKinds, "type": "string"},
	"Need.identity":  {"pattern": pagedata.NeedIdentityPattern, "type": "string"},

	"NeedAnswer.schema":   {"const": pagedata.NeedAnswerSchema, "type": "string"},
	"NeedAnswered.schema": {"const": pagedata.NeedAnsweredSchema, "type": "string"},
	"NeedAnswered.result": {"enum": pagedata.AnswerResults, "type": "string"},
	"NeedAnswered.reason": {"enum": pagedata.AnswerReasons, "type": "string"},

	"Needs.settled": {"items": map[string]any{"pattern": pagedata.NeedIdentityPattern, "type": "string"}, "type": "array"},

	"Elsewhere.identity": {"pattern": pagedata.NeedIdentityPattern, "type": "string"},
	"Addressee.kind":     {"enum": pagedata.AddresseeKinds, "type": "string"},

	"NeedContent.status": {"enum": pagedata.ContentStatuses, "type": "string"},

	"WaitDoc.status":           {"enum": pagedata.WaitStatuses, "type": "string"},
	"ModeDoc.status":           {"enum": pagedata.ModeStatuses, "type": "string"},
	"WaitDoc.reason":           {"enum": pagedata.WaitReasons, "type": "string"},
	"WaitRecord.activity_hook": {"enum": pagedata.WaitHooks, "type": "string"},
	"WaitItem.met":             {"enum": []any{true, false, pagedata.MetUnknown}},
	"WaitNeed.need_kind":       {"enum": pagedata.NeedKinds, "type": "string"},
	"WaitNeed.identity":        {"pattern": pagedata.NeedIdentityPattern, "type": "string"},
}

// nullable are the fields, keyed as overrides are, whose value may be null
// as well as what the Go type says: the wait document's wait and session,
// which an ok document sends as null when koto gave none, and a wait's
// ended_at while it's in effect.
var nullable = map[string]bool{
	"WaitDoc.wait":        true,
	"WaitDoc.session":     true,
	"WaitRecord.ended_at": true,
}

// extras add keywords to the generated schema of a field, keyed as
// overrides are, where the Go type gives the shape but not its bounds. An
// override replaces a field's whole schema, so a field that needs both its
// generated schema and a bound is named here instead.
var extras = map[string]map[string]any{
	"StepRun.history":  {"maxItems": 1000, "minItems": 1},
	"Need.age_seconds": {"minimum": 0},
	"Agents.agents":    {"maxItems": pagedata.MaxAgents},

	"Question.questions":   {"minItems": 1},
	"QuestionPart.options": {"minItems": 1},
}

// conversationStatuses are the statuses a conversation document may have.
var conversationStatuses = []string{pagedata.StatusOK, pagedata.StatusNothingRecorded, pagedata.StatusOtherAgent, pagedata.StatusUnreadable}

// itemKinds are the kinds a conversation item may have.
var itemKinds = []string{pagedata.KindPrompt, pagedata.KindBurst, pagedata.KindMessage, pagedata.KindClosing, pagedata.KindNoClosing, pagedata.KindPermission, pagedata.KindUnknownCommand, pagedata.KindOmitted, pagedata.KindAsked}

var timePtr = reflect.TypeOf((*time.Time)(nil))

// Generate returns d's schema text, indented by two spaces and ending in a
// newline. Keys come out sorted, so the text is stable.
func Generate(d Document) ([]byte, error) {
	describe := d.Describe
	if describe == nil {
		describe = func() (map[string]any, error) { return object(d.Type) }
	}
	s, err := describe()
	if err != nil {
		return nil, err
	}
	s["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	s["$id"] = idBase + d.Path
	s["title"] = d.Title
	out, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// typeName is a type's name in overrides, nullable and extras. Some types of
// package store have the name of one of pagedata's.
func typeName(t reflect.Type) string {
	if t.PkgPath() == reflect.TypeOf(store.Line{}).PkgPath() {
		return "store." + t.Name()
	}
	return t.Name()
}

// jsonName is the name a field is encoded under.
func jsonName(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	return name
}

// object describes a struct: every field is required unless it's omitempty,
// and no other property is allowed. An embedded struct's fields count as the
// struct's own, as encoding/json writes them.
func object(t reflect.Type) (map[string]any, error) {
	props := map[string]any{}
	required := []string{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" || !f.IsExported() {
			continue
		}
		if f.Anonymous && name == "" {
			in, err := object(f.Type)
			if err != nil {
				return nil, err
			}
			maps.Copy(props, in["properties"].(map[string]any))
			required = append(required, in["required"].([]string)...)
			continue
		}
		if name == "" {
			return nil, fmt.Errorf("%s.%s has no json name", typeName(t), f.Name)
		}
		if s, ok := overrides[typeName(t)+"."+name]; ok {
			props[name] = s
		} else {
			s, err := value(f.Type)
			if err != nil {
				return nil, fmt.Errorf("%s.%s: %w", typeName(t), f.Name, err)
			}
			for k, v := range extras[typeName(t)+"."+name] {
				s[k] = v
			}
			if nullable[typeName(t)+"."+name] {
				s["type"] = []any{s["type"], "null"}
			}
			props[name] = s
		}
		if !strings.Contains(opts, "omitempty") {
			required = append(required, name)
		}
	}
	sort.Strings(required)
	return map[string]any{
		"additionalProperties": false,
		"properties":           props,
		"required":             required,
		"type":                 "object",
	}, nil
}

func value(t reflect.Type) (map[string]any, error) {
	if t == timePtr {
		return map[string]any{"format": "date-time", "type": []string{"string", "null"}}, nil
	}
	switch t.Kind() {
	case reflect.String:
		return map[string]any{"type": "string"}, nil
	case reflect.Bool:
		return map[string]any{"type": "boolean"}, nil
	case reflect.Int, reflect.Int64:
		return map[string]any{"type": "integer"}, nil
	case reflect.Pointer:
		// Apart from the task's creation time above and the nullable
		// fields, the only pointer fields are omitempty ones, so a nil one
		// is left out rather than sent as null, and the field is described
		// by what it points at.
		return value(t.Elem())
	case reflect.Slice:
		items, err := value(t.Elem())
		if err != nil {
			return nil, err
		}
		return map[string]any{"items": items, "type": "array"}, nil
	case reflect.Struct:
		return object(t)
	}
	return nil, fmt.Errorf("no schema for Go type %s", t)
}
