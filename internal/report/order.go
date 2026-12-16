package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// CheckOrder returns nil when every list of the JSON report is in the order that the specification fixes: repository,
// then issue number, then time, with an entry that has no task or no time after the others; and the order that the
// description of each list in report.schema.json names. A JSON Schema cannot say this, so the command checks it before
// it writes a report, and a later change that fills a table cannot write the lists in another order.
//
// Where the specification names no more than that, an event that has the same task and time as another is put in the order
// of its event id; so that the same input gives the same report every time. The missing list is held to the whole order
// that its description in report.schema.json names (see missingKeyOf). Two entries that these keys cannot tell apart may
// be in either order.
func CheckOrder(document []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(document))
	var root map[string]any
	if err := decoder.Decode(&root); err != nil {
		return fmt.Errorf("order: not a JSON object: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("order: text after the JSON value")
	}
	for _, list := range lists {
		for _, found := range find(root, list.path) {
			if err := inOrder(found.path, found.items, list.keyFor(root)); err != nil {
				return err
			}
		}
	}
	return nil
}

type listRule struct {
	path string // "." separates members; "*" stands for each item of a list
	key  func(item any) string
	// keyOf is for a list whose order depends on another part of the report (the missing list reads the time of the
	// event that an entry names). When it is set, it is used in place of key.
	keyOf func(root map[string]any) func(item any) string
}

// keyFor returns the key of the list for one report.
func (r listRule) keyFor(root map[string]any) func(any) string {
	if r.keyOf != nil {
		return r.keyOf(root)
	}
	return r.key
}

var lists = []listRule{
	{path: "exclusions", key: taskKey("task", "")},
	{path: "missing", keyOf: missingKeyOf},
	{path: "events", key: taskKey("task", "time", "event_id")},
	{path: "tasks", key: taskKey("ref", "created_at")},
	{path: "tables.lead_time.tasks", key: taskKey("task", "")},
	{path: "tables.lead_time.closed_unmerged.tasks", key: taskKey("", "")},
	{path: "tables.cause_by_detected.cells", key: cellKey},
	{path: "tables.intervention_kinds.routine", key: wordKey("kind")},
	{path: "tables.intervention_kinds.exception", key: wordKey("kind")},
	{path: "tables.ci_rerun_passes.by_repository", key: wordKey("repository")},
	{path: "tables.post_merge_fixes.rows", key: rowKey},
	{path: "tasks.*.merge.post_merge.fixes", key: fixKey},
	{path: "comparisons.improvements", key: improvementKey},
	{path: "comparisons.improvements.*.before.tasks", key: taskKey("", "")},
	{path: "comparisons.improvements.*.after.tasks", key: taskKey("", "")},
	{path: "comparisons.improvements.*.spanning.tasks", key: taskKey("", "")},
}

type found struct {
	path  string
	items []any
}

// find follows a path through the report and returns each list that it reaches, with the place of the list.
func find(root map[string]any, path string) []found {
	type place struct {
		where string
		value any
	}
	places := []place{{"", root}}
	for _, step := range strings.Split(path, ".") {
		var next []place
		for _, p := range places {
			switch v := p.value.(type) {
			case map[string]any:
				if child, ok := v[step]; ok && step != "*" {
					next = append(next, place{strings.TrimPrefix(p.where+"."+step, "."), child})
				}
			case []any:
				if step == "*" {
					for i, child := range v {
						next = append(next, place{fmt.Sprintf("%s[%d]", p.where, i), child})
					}
				}
			}
		}
		places = next
	}
	var out []found
	for _, p := range places {
		if items, ok := p.value.([]any); ok {
			out = append(out, found{p.where, items})
		}
	}
	return out
}

func inOrder(where string, items []any, key func(any) string) error {
	for i := 1; i < len(items); i++ {
		before, after := key(items[i-1]), key(items[i])
		if before > after {
			return fmt.Errorf("order: %s[%d] comes before %s[%d] but is not first by the order of the specification (%s, then %s)",
				where, i-1, where, i, show(before), show(after))
		}
	}
	return nil
}

// show makes a sort key readable: its parts are separated by NUL.
func show(key string) string {
	return strings.ReplaceAll(key, "\x00", " | ")
}

// The keys below are strings that compare as the order requires: a part that is there starts with "0" and a part that is
// not starts with "1", so that it sorts after.

func member(item any, name string) any {
	if object, ok := item.(map[string]any); ok && name != "" {
		return object[name]
	}
	if name == "" {
		return item
	}
	return nil
}

func text(value any) (string, bool) {
	s, ok := value.(string)
	return s, ok
}

func taskPart(value any) string {
	ref, ok := value.(map[string]any)
	if !ok {
		return "1"
	}
	repository, okRepository := text(ref["repository"])
	number, okNumber := ref["issue_number"].(float64)
	if !okRepository || !okNumber {
		return "1" // a task that is missing
	}
	return fmt.Sprintf("0%s\x00%020d", repository, int64(number))
}

func timePart(value any) string {
	if s, ok := text(value); ok {
		return "0" + s
	}
	return "1"
}

// taskKey orders by the task, then by a time, then by the words that tell two entries apart.
func taskKey(task, when string, ties ...string) func(any) string {
	return func(item any) string {
		parts := []string{taskPart(member(item, task))}
		if when != "" {
			parts = append(parts, timePart(member(item, when)))
		}
		for _, name := range ties {
			s, _ := text(member(item, name))
			parts = append(parts, s)
		}
		return strings.Join(parts, "\x00")
	}
}

func wordKey(name string) func(any) string {
	return func(item any) string {
		s, _ := text(member(item, name))
		return s
	}
}

var (
	causeOrder    = []string{"task_description", "ai_review", "ci", "agent_implementation"}
	detectedOrder = []string{"task_description", "ai_review", "ci", "agent_implementation", "other"}
	marksOrder    = []string{"out_of_category", "product_not_in_rules"}
)

func rank(order []string, value any) string {
	s, _ := text(value)
	return fmt.Sprintf("%02d", slices.Index(order, s))
}

func cellKey(item any) string {
	return rank(causeOrder, member(item, "cause_stage")) + "\x00" + rank(detectedOrder, member(item, "detected_stage"))
}

// rowKey orders the rows of the post-merge table: by method, then the categories that have names, then the marks.
func rowKey(item any) string {
	method, _ := text(member(item, "method"))
	category, _ := member(item, "category").(map[string]any)
	if name, ok := text(category["name"]); ok {
		return method + "\x000" + name
	}
	return method + "\x001" + rank(marksOrder, category["mark"])
}

// fixKey orders the fixes of a merge: by the time that the fix started, an unknown time last, then by the address and the
// source.
func fixKey(item any) string {
	url, _ := text(member(item, "url"))
	source, _ := text(member(item, "source"))
	return timePart(member(item, "started_at")) + "\x00" + url + "\x00" + source
}

// missingKeyOf orders the missing values as the description of the list in report.schema.json says: by task (repository,
// then issue number; an entry with no task last), then by the time of the event that the entry names (an entry that names
// no event, or an event with no time, after the others), then by event id (an entry with no event id after those that have
// one), then by field. Each part is compared in byte order. The time of an event is read from the events of the same
// report, by the task of the event and its event id: an event id is one only within its task, so two tasks may have the same.
func missingKeyOf(root map[string]any) func(any) string {
	times := map[string]string{} // by the task of the event and the event id
	if events, ok := root["events"].([]any); ok {
		for _, event := range events {
			id, hasID := text(member(event, "event_id"))
			when, hasTime := text(member(event, "time"))
			if hasID && hasTime {
				times[taskPart(member(event, "task"))+"\x00"+id] = when
			}
		}
	}
	return func(item any) string {
		id, hasEvent := text(member(item, "event_id"))
		when := "1"
		if at, known := times[taskPart(member(item, "task"))+"\x00"+id]; hasEvent && known {
			when = "0" + at
		}
		named := "1"
		if hasEvent {
			named = "0" + id
		}
		field, _ := text(member(item, "field"))
		return taskPart(member(item, "task")) + "\x00" + when + "\x00" + named + "\x00" + field
	}
}

// improvementKey orders the improvements by the time that they took effect, then by id. One without a time is last.
func improvementKey(item any) string {
	id, _ := text(member(item, "improvement_id"))
	return timePart(member(item, "effective_at")) + "\x00" + id
}
