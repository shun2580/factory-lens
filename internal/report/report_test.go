package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/shun2580/factory-lens/schema"
)

const examples = "../../schema/examples"

func exampleFiles(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(examples, "*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no example of the schema: %v", err)
	}
	return paths
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func name(path string) string { return strings.TrimSuffix(filepath.Base(path), ".json") }

func conditions() Conditions {
	return Conditions{
		MeasurementPath: "measurement.json", MeasurementVersion: "1",
		LedgerPath: "ledger.yaml", LedgerVersion: "1",
		EscalationsPath: "escalations.yaml", EscalationsVersion: "1",
		ImprovementsPath: "improvements.yaml", ImprovementsVersion: "1",
		FactoryHistoryPath:         "factory-repository",
		CountingRulesVersion:       "example-1",
		UnclassifiedRatioThreshold: 0.2, MinTasksPerSide: 5,
		PeriodStart: "2026-01-01T00:00:00Z", ObservedAsOf: "2026-03-31T00:00:00Z",
	}
}

func TestFrameMatchesTheSchemaAndTheOrder(t *testing.T) {
	document, err := Frame(conditions())
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(document); err != nil {
		t.Fatalf("the frame does not match the schema: %v", err)
	}
	if err := CheckOrder(document); err != nil {
		t.Fatal(err)
	}
	again, err := Frame(conditions())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(document, again) {
		t.Fatal("the same conditions gave two different frames")
	}
	if !bytes.HasSuffix(document, []byte("}\n")) {
		t.Fatal("the JSON does not end with a newline")
	}
}

func TestFrameStartsWithTheConditionsOfTheRun(t *testing.T) {
	document, err := Frame(conditions())
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(document))
	token, err := decoder.Token()
	if err != nil {
		t.Fatal(err)
	}
	if token != json.Delim('{') {
		t.Fatalf("the report does not start with an object: %v", token)
	}
	var members []string
	for i := 0; i < 2; i++ {
		token, err := decoder.Token()
		if err != nil {
			t.Fatal(err)
		}
		members = append(members, fmt.Sprint(token))
		var skip json.RawMessage
		if err := decoder.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(members, []string{"report_version", "run"}) {
		t.Fatalf("the first members are %v, want report_version and run", members)
	}
}

// TestFrameKeepsEveryPlaceForLaterChanges holds that with no task and no record every table stays in the report, not shown,
// with the reason, and the counts of the gaps are there.
func TestFrameKeepsEveryPlaceForLaterChanges(t *testing.T) {
	document, err := Frame(conditions())
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(document, &root); err != nil {
		t.Fatal(err)
	}
	tables := root["tables"].(map[string]any)
	if len(tables) != 7 {
		t.Fatalf("%d tables, want the 7 of the schema", len(tables))
	}
	for name, table := range append(mapsOf(tables), root["comparisons"]) {
		_ = name
		m := table.(map[string]any)
		if m["status"] != "not_shown" || m["reason"] != "no_data" {
			t.Errorf("a table is %v, want not shown with the reason no_data", m)
		}
		if m["gaps"] == nil {
			t.Errorf("a table has no counts of gaps: %v", m)
		}
	}
	for _, list := range []string{"exclusions", "missing", "events", "tasks"} {
		if items, ok := root[list].([]any); !ok || len(items) != 0 {
			t.Errorf("%s is %v, want an empty list (not null)", list, root[list])
		}
	}
}

func mapsOf(m map[string]any) []any {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	var out []any
	for _, key := range keys {
		out = append(out, m[key])
	}
	return out
}

func TestExamplesOfTheSchemaAreInTheOrderOfTheSpecification(t *testing.T) {
	for _, path := range exampleFiles(t) {
		if err := CheckOrder(read(t, path)); err != nil {
			t.Errorf("%s: %v", name(path), err)
		}
	}
}

// listOf nests a list at the place of a rule: "*" stands for one item of a list.
func listOf(path, list string) string {
	steps := strings.Split(path, ".")
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i] == "*" {
			list = "[" + list + "]"
		} else {
			list = `{"` + steps[i] + `":` + list + `}`
		}
	}
	return list
}

// TestEveryListIsHeldToItsOrder holds, for each list that CheckOrder knows, that two entries in the order of the
// specification are accepted and the same two in the other order are refused, with the place of the list in the reason.
// Then it reverses each list of each example that has an order to break.
func TestEveryListIsHeldToItsOrder(t *testing.T) {
	ref := func(n int) string {
		return fmt.Sprintf(`{"repository":"a/b","issue_number":%d,"url":"https://github.com/a/b"}`, n)
	}
	pair := func(wrap string) [2]string { // two entries of a task list, in order and out of order
		return [2]string{
			"[" + fmt.Sprintf(wrap, ref(1)) + "," + fmt.Sprintf(wrap, ref(2)) + "]",
			"[" + fmt.Sprintf(wrap, ref(2)) + "," + fmt.Sprintf(wrap, ref(1)) + "]",
		}
	}
	words := func(name string) [2]string {
		return [2]string{`[{"` + name + `":"a"},{"` + name + `":"b"}]`, `[{"` + name + `":"b"},{"` + name + `":"a"}]`}
	}
	samples := map[string][2]string{
		"exclusions":                                pair(`{"task":%s}`),
		"missing":                                   pair(`{"task":%s}`),
		"events":                                    pair(`{"task":%s,"time":"2026-01-01T00:00:00Z","event_id":"e"}`),
		"tasks":                                     pair(`{"ref":%s}`),
		"tables.lead_time.tasks":                    pair(`{"task":%s}`),
		"tables.lead_time.closed_unmerged.tasks":    pair(`%s`),
		"tables.intervention_kinds.routine":         words("kind"),
		"tables.intervention_kinds.exception":       words("kind"),
		"tables.ci_rerun_passes.by_repository":      words("repository"),
		"comparisons.improvements.*.before.tasks":   pair(`%s`),
		"comparisons.improvements.*.after.tasks":    pair(`%s`),
		"comparisons.improvements.*.spanning.tasks": pair(`%s`),
		"tables.cause_by_detected.cells": {
			`[{"cause_stage":"task_description","detected_stage":"ci"},{"cause_stage":"ai_review","detected_stage":"task_description"}]`,
			`[{"cause_stage":"ai_review","detected_stage":"task_description"},{"cause_stage":"task_description","detected_stage":"ci"}]`,
		},
		"tables.post_merge_fixes.rows": {
			`[{"method":"auto","category":{"name":"x"}},{"method":"human","category":{"name":"a"}}]`,
			`[{"method":"human","category":{"name":"a"}},{"method":"auto","category":{"name":"x"}}]`,
		},
		"tasks.*.merge.post_merge.fixes": {
			`[{"started_at":"2026-01-01T00:00:00Z","url":"a"},{"started_at":{"status":"missing","reason":"unknown_value"},"url":"a"}]`,
			`[{"started_at":{"status":"missing","reason":"unknown_value"},"url":"a"},{"started_at":"2026-01-01T00:00:00Z","url":"a"}]`,
		},
		"comparisons.improvements": {
			`[{"improvement_id":"B","effective_at":"2026-01-01T00:00:00Z"},{"improvement_id":"A","effective_at":"2026-01-02T00:00:00Z"}]`,
			`[{"improvement_id":"A","effective_at":"2026-01-02T00:00:00Z"},{"improvement_id":"B","effective_at":"2026-01-01T00:00:00Z"}]`,
		},
	}
	for _, rule := range lists {
		sample, known := samples[rule.path]
		if !known {
			t.Errorf("the list %s has no sample of a right and a wrong order", rule.path)
			continue
		}
		if err := CheckOrder([]byte(listOf(rule.path, sample[0]))); err != nil {
			t.Errorf("%s: two entries in order are refused: %v", rule.path, err)
		}
		place := strings.ReplaceAll(rule.path, ".*.", "[0].")
		err := CheckOrder([]byte(listOf(rule.path, sample[1])))
		if err == nil {
			t.Errorf("%s: two entries out of order are accepted", rule.path)
		} else if !strings.Contains(err.Error(), place+"[0]") {
			t.Errorf("%s: the refusal does not name the list: %v", rule.path, err)
		}
	}

	for _, path := range exampleFiles(t) {
		for _, rule := range lists {
			var probe map[string]any
			if err := json.Unmarshal(read(t, path), &probe); err != nil {
				t.Fatal(err)
			}
			for index := range find(probe, rule.path) {
				var root map[string]any
				if err := json.Unmarshal(read(t, path), &root); err != nil {
					t.Fatal(err)
				}
				target := find(root, rule.path)[index]
				strict := false
				key := rule.keyFor(root)
				for i := 1; i < len(target.items); i++ {
					strict = strict || key(target.items[i-1]) < key(target.items[i])
				}
				if !strict {
					continue
				}
				slices.Reverse(target.items)
				document, err := json.Marshal(root)
				if err != nil {
					t.Fatal(err)
				}
				err = CheckOrder(document)
				if err == nil {
					t.Errorf("%s: %s reversed is accepted", name(path), target.path)
				} else if !strings.Contains(err.Error(), target.path+"[") {
					t.Errorf("%s: the refusal does not name %s: %v", name(path), target.path, err)
				}
			}
		}
	}
}

// TestTheOrderOfTheSpecification holds the keys themselves: repository, then issue number (as a number), then time, with
// an entry that has no task or no time after the others, and the orders that the descriptions of the schema name.
func TestTheOrderOfTheSpecification(t *testing.T) {
	task := func(repository string, number int) string {
		return fmt.Sprintf(`{"repository":%q,"issue_number":%d,"url":"https://github.com/x"}`, repository, number)
	}
	missing := `{"status":"missing","reason":"no_record"}`
	event := func(id, taskJSON, time string) string {
		return fmt.Sprintf(`{"event_id":%q,"task":%s,"time":%s}`, id, taskJSON, time)
	}
	at := func(h int) string { return fmt.Sprintf(`"2026-01-01T%02d:00:00Z"`, h) }
	// entry is one entry of the missing list; eventID "" names no event.
	entry := func(field, taskJSON, eventID string) string {
		if eventID == "" {
			return fmt.Sprintf(`{"field":%q,"reason":"no_record","task":%s}`, field, taskJSON)
		}
		return fmt.Sprintf(`{"field":%q,"reason":"no_record","task":%s,"event_id":%q}`, field, taskJSON, eventID)
	}
	// both is a report with the events and the missing list given.
	both := func(events []string, entries ...string) string {
		return `{"events":[` + strings.Join(events, ",") + `],"missing":[` + strings.Join(entries, ",") + `]}`
	}
	cases := []struct {
		name, document string
		ok             bool
	}{
		{"issue number is a number, not text", `{"tasks":[{"ref":` + task("a/b", 9) + `},{"ref":` + task("a/b", 10) + `}]}`, true},
		{"issue number 10 before 9", `{"tasks":[{"ref":` + task("a/b", 10) + `},{"ref":` + task("a/b", 9) + `}]}`, false},
		{"repository before issue number", `{"tasks":[{"ref":` + task("a/b", 5) + `},{"ref":` + task("a/c", 1) + `}]}`, true},
		{"repository after issue number", `{"tasks":[{"ref":` + task("a/c", 1) + `},{"ref":` + task("a/b", 5) + `}]}`, false},
		{"a shorter repository name first", `{"tasks":[{"ref":` + task("a/b", 5) + `},{"ref":` + task("a/b-2", 1) + `}]}`, true},
		{"events by task, then time", `{"events":[` + event("e2", task("a/b", 1), at(1)) + `,` + event("e1", task("a/b", 1), at(2)) + `,` + event("e0", task("a/b", 2), at(0)) + `]}`, true},
		{"events by time before task is wrong", `{"events":[` + event("e0", task("a/b", 2), at(0)) + `,` + event("e1", task("a/b", 1), at(2)) + `]}`, false},
		{"events at the same time by event id", `{"events":[` + event("e1", task("a/b", 1), at(1)) + `,` + event("e2", task("a/b", 1), at(1)) + `]}`, true},
		{"events at the same time not by event id", `{"events":[` + event("e2", task("a/b", 1), at(1)) + `,` + event("e1", task("a/b", 1), at(1)) + `]}`, false},
		{"an event without a time is after the others of its task", `{"events":[` + event("e1", task("a/b", 1), at(5)) + `,` + event("e0", task("a/b", 1), missing) + `]}`, true},
		{"an event without a time before the others of its task", `{"events":[` + event("e0", task("a/b", 1), missing) + `,` + event("e1", task("a/b", 1), at(5)) + `]}`, false},
		{"an event without a task is after every task", `{"events":[` + event("e1", task("z/z", 99), at(5)) + `,` + event("e0", missing, at(0)) + `]}`, true},
		{"an event without a task before a task", `{"events":[` + event("e0", missing, at(0)) + `,` + event("e1", task("a/b", 1), at(5)) + `]}`, false},
		{"missing: by task before the time of the event",
			both([]string{event("e2", task("a/b", 1), at(9)), event("e1", task("a/b", 2), at(1))}, entry("time", task("a/b", 1), "e2"), entry("time", task("a/b", 2), "e1")), true},
		{"missing: by the time of the event before the event id",
			both([]string{event("e2", task("a/b", 1), at(1)), event("e1", task("a/b", 1), at(2))}, entry("time", task("a/b", 1), "e2"), entry("time", task("a/b", 1), "e1")), true},
		{"missing: by the event id before the time of the event is wrong",
			both([]string{event("e2", task("a/b", 1), at(1)), event("e1", task("a/b", 1), at(2))}, entry("time", task("a/b", 1), "e1"), entry("time", task("a/b", 1), "e2")), false},
		{"missing: two entries of one event by field",
			both([]string{event("e1", task("a/b", 1), at(1))}, entry("detected_stage", task("a/b", 1), "e1"), entry("time", task("a/b", 1), "e1")), true},
		{"missing: two entries of one event not by field",
			both([]string{event("e1", task("a/b", 1), at(1))}, entry("time", task("a/b", 1), "e1"), entry("detected_stage", task("a/b", 1), "e1")), false},
		{"missing: an event without a time after one with a time",
			both([]string{event("e2", task("a/b", 1), at(5)), event("e1", task("a/b", 1), missing)}, entry("time", task("a/b", 1), "e2"), entry("time", task("a/b", 1), "e1")), true},
		{"missing: an event without a time before one with a time",
			both([]string{event("e2", task("a/b", 1), at(5)), event("e1", task("a/b", 1), missing)}, entry("time", task("a/b", 1), "e1"), entry("time", task("a/b", 1), "e2")), false},
		{"missing: an entry that names no event after one that does, when the event has a time",
			both([]string{event("e1", task("a/b", 1), at(5))}, entry("time", task("a/b", 1), "e1"), entry("merged_at", task("a/b", 1), "")), true},
		{"missing: an entry that names no event before one that does, when the event has a time",
			both([]string{event("e1", task("a/b", 1), at(5))}, entry("merged_at", task("a/b", 1), ""), entry("time", task("a/b", 1), "e1")), false},
		{"missing: an event without a time before an entry that names no event",
			both([]string{event("e1", task("a/b", 1), missing)}, entry("time", task("a/b", 1), "e1"), entry("merged_at", task("a/b", 1), "")), true},
		{"missing: an entry that names no event before an event without a time is wrong",
			both([]string{event("e1", task("a/b", 1), missing)}, entry("merged_at", task("a/b", 1), ""), entry("time", task("a/b", 1), "e1")), false},
		{"missing: entries that name no event by field",
			both(nil, entry("created_at", task("a/b", 1), ""), entry("merged_at", task("a/b", 1), "")), true},
		{"missing: entries that name no event not by field",
			both(nil, entry("merged_at", task("a/b", 1), ""), entry("created_at", task("a/b", 1), "")), false},
		{"missing: two tasks with the same event id, the order of the times of the task",
			both([]string{event("e1", task("a/b", 1), at(1)), event("e2", task("a/b", 1), at(2)), event("e1", task("a/b", 2), at(3))},
				entry("time", task("a/b", 1), "e1"), entry("time", task("a/b", 1), "e2")), true},
		{"missing: two tasks with the same event id, against the times of the task",
			both([]string{event("e1", task("a/b", 1), at(1)), event("e2", task("a/b", 1), at(2)), event("e1", task("a/b", 2), at(3))},
				entry("time", task("a/b", 1), "e2"), entry("time", task("a/b", 1), "e1")), false},
		{"missing: an entry with no task is after every task",
			both([]string{event("e1", task("a/b", 1), at(5))}, entry("time", task("z/z", 99), "e1"), entry("task", missing, "e1")), true},
		{"cells by cause stage, then detected stage, in the order of the enums",
			`{"tables":{"cause_by_detected":{"cells":[{"cause_stage":"task_description","detected_stage":"other"},{"cause_stage":"ai_review","detected_stage":"task_description"},{"cause_stage":"ai_review","detected_stage":"ci"}]}}}`, true},
		{"cells by detected stage first",
			`{"tables":{"cause_by_detected":{"cells":[{"cause_stage":"ai_review","detected_stage":"task_description"},{"cause_stage":"task_description","detected_stage":"other"}]}}}`, false},
		{"kinds by kind", `{"tables":{"intervention_kinds":{"routine":[{"kind":"a"},{"kind":"b"}],"exception":[{"kind":"b"},{"kind":"a"}]}}}`, false},
		{"repositories of the reruns", `{"tables":{"ci_rerun_passes":{"by_repository":[{"repository":"a/b"},{"repository":"a/c"}]}}}`, true},
		{"rows of the post-merge table: method, names, marks",
			`{"tables":{"post_merge_fixes":{"rows":[{"method":"auto","category":{"name":"docs"}},{"method":"auto","category":{"name":"tests"}},{"method":"auto","category":{"mark":"out_of_category"}},{"method":"auto","category":{"mark":"product_not_in_rules"}},{"method":"human","category":{"name":"docs"}}]}}}`, true},
		{"a mark before a name",
			`{"tables":{"post_merge_fixes":{"rows":[{"method":"auto","category":{"mark":"out_of_category"}},{"method":"auto","category":{"name":"docs"}}]}}}`, false},
		{"improvements by time, then id, and the one without a time last",
			`{"comparisons":{"improvements":[{"improvement_id":"B","effective_at":` + at(1) + `},{"improvement_id":"A","effective_at":` + at(2) + `},{"improvement_id":"C","effective_at":` + at(2) + `},{"improvement_id":"A0","effective_at":` + missing + `}]}}`, true},
		{"improvements by id first",
			`{"comparisons":{"improvements":[{"improvement_id":"A","effective_at":` + at(2) + `},{"improvement_id":"B","effective_at":` + at(1) + `}]}}`, false},
		{"tasks of one side of a comparison",
			`{"comparisons":{"improvements":[{"improvement_id":"A","effective_at":` + at(1) + `,"before":{"tasks":[` + task("a/b", 2) + `,` + task("a/b", 1) + `]}}]}}`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := CheckOrder([]byte(c.document))
			if c.ok && err != nil {
				t.Fatalf("refused: %v", err)
			}
			if !c.ok && err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestMarkdownIsTheSameEveryTime(t *testing.T) {
	update := os.Getenv("UPDATE_GOLDEN") != ""
	for _, path := range exampleFiles(t) {
		document := read(t, path)
		first, err := Markdown(document)
		if err != nil {
			t.Fatalf("%s: %v", name(path), err)
		}
		// Go gives the members of a map in a different order each time, so a Markdown that follows it would differ.
		for i := 0; i < 30; i++ {
			again, err := Markdown(document)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(first, again) {
				t.Fatalf("%s: the same JSON gave two different Markdown reports", name(path))
			}
		}
		golden := filepath.Join("testdata", name(path)+".md")
		if update {
			if err := os.WriteFile(golden, first, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if want := read(t, golden); !bytes.Equal(first, want) {
			t.Errorf("%s: the Markdown is not the one in %s (UPDATE_GOLDEN=1 rewrites it after a change that is meant)", name(path), golden)
		}
	}
}

// TestMarkdownDoesNotDependOnTheOrderOfMembers holds that the Markdown is made from what the JSON says, not from how it is
// laid out: the same report with its members in another order and its text compacted gives the same Markdown.
func TestMarkdownDoesNotDependOnTheLayoutOfTheJSON(t *testing.T) {
	for _, path := range exampleFiles(t) {
		document := read(t, path)
		var root any
		if err := json.Unmarshal(document, &root); err != nil {
			t.Fatal(err)
		}
		compact, err := json.Marshal(root) // Marshal writes the members of a map in the order of their names
		if err != nil {
			t.Fatal(err)
		}
		want, err := Markdown(document)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Markdown(compact)
		if err != nil {
			t.Fatalf("%s: %v", name(path), err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: the Markdown changed with the layout of the JSON", name(path))
		}
	}
}

func TestMarkdownIsMadeOnlyFromAReport(t *testing.T) {
	var root map[string]any
	if err := json.Unmarshal(read(t, filepath.Join(examples, "normal.json")), &root); err != nil {
		t.Fatal(err)
	}
	delete(root, "run")
	broken, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Markdown(broken); err == nil || !strings.Contains(err.Error(), "the JSON is not a report") {
		t.Fatalf("a document without the conditions of the run was rendered: %v", err)
	}
	if _, err := Markdown([]byte("not json")); err == nil {
		t.Fatal("text that is not JSON was rendered")
	}
}

var headingPattern = regexp.MustCompile(`(?m)^(#+) (.*)$`)

func TestMarkdownStartsWithTheConditionsAndPutsTheGapsAboveEveryTable(t *testing.T) {
	tableHeadings := []string{
		"工程別の件数", "原因工程と発覚工程のクロス表", "判断できずの回", "人手介入の種類別の件数", "リードタイム",
		"CI の再実行で通った回", "マージ後の修正の割合", "改善の前後比較",
	}
	for _, path := range exampleFiles(t) {
		markdown, err := Markdown(read(t, path))
		if err != nil {
			t.Fatal(err)
		}
		text := string(markdown)
		headings := headingPattern.FindAllStringSubmatch(text, -1)
		if headings[0][2] != "ファクトリー稼働ログ分析レポート" || headings[1][2] != "実行の条件" {
			t.Errorf("%s: the report does not start with the title and the conditions: %q", name(path), headings[:2])
		}
		for _, title := range tableHeadings {
			at := strings.Index(text, "## "+title+"\n")
			if at < 0 {
				t.Errorf("%s: no section %q", name(path), title)
				continue
			}
			below := strings.SplitN(text[at+len("## "+title+"\n"):], "\n", 3)
			if below[0] != "" || !regexp.MustCompile(`^欠測 [0-9]+ 件・未分類 [0-9]+ 件・除外 [0-9]+ 件$`).MatchString(below[1]) {
				t.Errorf("%s: the counts of gaps are not the first line of %q: %q", name(path), title, below[:2])
			}
		}
	}
}

func TestMarkdownWritesTimesInJapanTime(t *testing.T) {
	markdown, err := Markdown(read(t, filepath.Join(examples, "normal.json")))
	if err != nil {
		t.Fatal(err)
	}
	text := string(markdown)
	for _, want := range []string{"2026-01-01 09:00:00 +09:00", "2026-03-31 09:00:00 +09:00", "2026-01-15 09:00:00 +09:00"} {
		if !strings.Contains(text, want) {
			t.Errorf("the Markdown does not hold the time %s", want)
		}
	}
	for _, path := range exampleFiles(t) {
		markdown, err := Markdown(read(t, path))
		if err != nil {
			t.Fatal(err)
		}
		if utc := regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:]+Z`).Find(markdown); utc != nil {
			t.Errorf("%s: the Markdown holds a time in UTC: %s", name(path), utc)
		}
	}
}

func TestMarkdownTellsThatNothingIsCountedOnlyWhenNothingIs(t *testing.T) {
	frame, err := Frame(conditions())
	if err != nil {
		t.Fatal(err)
	}
	markdown, err := Markdown(frame)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(markdown), "集計はまだ行わない") {
		t.Error("the Markdown of the frame does not say that nothing is counted")
	}
	for _, path := range exampleFiles(t) {
		markdown, err := Markdown(read(t, path))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(markdown), "集計はまだ行わない") {
			t.Errorf("%s: the Markdown says that nothing is counted, though tables are given", name(path))
		}
	}
}

func TestMarkdownKeepsWhatIsNotGivenWithItsReason(t *testing.T) {
	cases := map[string][]string{
		"missing_values": {"欠測(", "未分類"},
		// The reason is written as the text of the input is: an underscore stands behind a backslash, and a reader of Markdown shows
		// the reason as it is in the schema.
		"table_not_shown": {`割合なし: unclassified\_over\_threshold`, `出さなかった理由: 表に載せるデータがない(no\_data)`},
		"below_threshold": {`比較の表を出さなかった。理由: 件数が閾値に満たない(n\_below\_threshold)`, "前の側のタスク"},
	}
	for example, wants := range cases {
		markdown, err := Markdown(read(t, filepath.Join(examples, example+".json")))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(markdown), want) {
				t.Errorf("%s: the Markdown does not hold %q", example, want)
			}
		}
	}
}

// hostile is a text that would add a heading, a link, a code span or a new line to the Markdown if it were written as it is.
const hostile = "x`\n# Heading\n[a](https://evil.example/ \"t\") <b>|y</b> ``z` \\"

// hostileURL would close the link early and write the rest of itself as text and as a new link.
const hostileURL = "https://github.com/a/b/issues/1) [x](https://evil.example/ y\n# Heading\n`code` <z>|\\"

// links gives the target of every link that a reader of Markdown would make in text: what stands behind a backslash or inside a
// code span is not a link, and a link ends at the first closing parenthesis.
func links(text string) []string {
	var found []string
	for _, line := range strings.Split(text, "\n") {
		for i := 0; i < len(line); {
			switch {
			case line[i] == '\\':
				i += 2
			case line[i] == '`':
				j := i
				for j < len(line) && line[j] == '`' {
					j++
				}
				if end := strings.Index(line[j:], line[i:j]); end >= 0 {
					j += end + (j - i)
				}
				i = j
			case strings.HasPrefix(line[i:], "]("):
				rest := line[i+2:]
				end := strings.IndexByte(rest, ')')
				if end < 0 {
					end = len(rest)
				}
				found = append(found, rest[:end])
				i += 2 + end
			default:
				i++
			}
		}
	}
	return found
}

// codeSpan reads text that is meant to be one code span from its first character to its last (the rules of CommonMark: a run
// of backticks opens it, the next run of the same length closes it) and gives what is inside.
func codeSpan(text string) (string, bool) {
	n := len(text) - len(strings.TrimLeft(text, "`"))
	if n == 0 {
		return "", false
	}
	rest := text[n:]
	for i := 0; i < len(rest); {
		if rest[i] != '`' {
			i++
			continue
		}
		j := i
		for j < len(rest) && rest[j] == '`' {
			j++
		}
		if j-i == n {
			return rest[:i], j == len(rest)
		}
		i = j
	}
	return "", false
}

// unescaped reports whether text has none of the characters that are not allowed to stand alone in a table cell or a line.
func unescaped(text string) bool {
	escaped := false
	for _, r := range text {
		switch {
		case escaped:
			escaped = false
		case r == '\\':
			escaped = true
		case strings.ContainsRune("`[]<>|\n\r", r):
			return false
		}
	}
	return !escaped
}

// hostileReport writes the text of the input into every place of the report where the report writes it as Markdown.
func hostileReport(t *testing.T) []byte {
	t.Helper()
	var root any
	if err := json.Unmarshal(read(t, filepath.Join(examples, "normal.json")), &root); err != nil {
		t.Fatal(err)
	}
	var walk func(any)
	walk = func(node any) {
		switch v := node.(type) {
		case map[string]any:
			for key, value := range v {
				if _, isText := value.(string); !isText {
					walk(value)
					continue
				}
				switch key {
				case "path", "counting_rules_version", "repository", "improvement_id", "event_id", "kind", "name":
					v[key] = hostile
				case "url":
					v[key] = hostileURL
				}
			}
		case []any:
			for _, item := range v {
				walk(item)
			}
		}
	}
	walk(root)
	document, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	return document
}

// TestMarkdownKeepsTheTextOfTheInputInsideItsPlace holds that text of the input (the counting rules version, the paths, the
// ids, the names, the repositories and the addresses of the tasks) cannot add a heading, a link, a code span or a line to
// the report.
func TestMarkdownKeepsTheTextOfTheInputInsideItsPlace(t *testing.T) {
	plain, err := Markdown(read(t, filepath.Join(examples, "normal.json")))
	if err != nil {
		t.Fatal(err)
	}
	broken := hostileReport(t)
	got, err := Markdown(broken)
	if err != nil {
		t.Fatal(err)
	}
	text, base := string(got), string(plain)

	if a, b := strings.Count(text, "\n"), strings.Count(base, "\n"); a != b {
		t.Errorf("the report has %d lines, and %d without the text of the input", a, b)
	}
	if a, b := len(headingPattern.FindAllString(text, -1)), len(headingPattern.FindAllString(base, -1)); a != b {
		t.Errorf("the report has %d headings, and %d without the text of the input", a, b)
	}
	if a, b := len(links(text)), len(links(base)); a != b {
		t.Errorf("the report has %d links, and %d without the text of the input", a, b)
	}
	for _, target := range links(text) {
		if strings.ContainsAny(target, " <>\\|\"`()") {
			t.Errorf("the address of a link holds a character that is not safe: %q", target)
		}
		if decoded, err := url.PathUnescape(target); err != nil || decoded != hostileURL {
			t.Errorf("the address %q does not give back the address of the task (%q, %v)", target, decoded, err)
		}
	}

	for _, line := range strings.Split(text, "\n") {
		for _, prefix := range []string{"- 数え方の規則の版: ", "- 計測 JSON: ", "- ファクトリーの git 履歴: "} {
			rest, found := strings.CutPrefix(line, prefix)
			if !found {
				continue
			}
			if prefix == "- 計測 JSON: " {
				rest, _, _ = strings.Cut(rest, "(schema_version")
			}
			inside, ok := codeSpan(rest)
			if !ok {
				t.Errorf("%q is not one code span from its start to its end", line)
			}
			want := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(hostile)
			if strings.Trim(inside, " ") != strings.Trim(want, " ") {
				t.Errorf("the code span of %q holds %q, want %q", line, inside, want)
			}
		}
		if strings.HasPrefix(line, "|") {
			cells := 0
			escaped := false
			for _, r := range line {
				switch {
				case escaped:
					escaped = false
				case r == '\\':
					escaped = true
				case r == '|':
					cells++
				}
			}
			if cells < 2 {
				t.Errorf("a row of a table was cut: %q", line)
			}
		}
	}
	for _, cellText := range []string{escape(hostile), escape(hostileURL)} {
		if !unescaped(cellText) {
			t.Errorf("escape left a character that stands alone: %q", cellText)
		}
	}
}

// blockMarks are the ways of starting a block of Markdown (and the ways of ending a heading) that a text of the input may hold.
// atStart is false for a text that starts nothing but ends a heading.
var blockMarks = []struct {
	name, text string
	atStart    bool
}{
	{"heading", "# x", true}, {"heading of level 6", "###### x", true}, {"heading with a closing sequence", "# x #", true},
	{"heading marker alone", "#", true}, {"heading marker and a tab", "#\tx", true},
	{"ordered list with a dot", "1. x", true}, {"ordered list with a parenthesis", "1) x", true}, {"ordered list of nine digits", "123456789. x", true},
	{"bullet list with a plus", "+ x", true}, {"bullet list with a hyphen", "- x", true}, {"bullet list with a star", "* x", true},
	{"thematic break of hyphens", "---", true}, {"thematic break of stars", "***", true}, {"thematic break of underscores", "___", true},
	{"thematic break with spaces", "* * *", true}, {"thematic break of spaced hyphens", "- - -", true},
	{"quotation", "> x", true}, {"quotation without a space", ">x", true},
	{"underline of a heading", "=== ", true}, {"equal sign alone", "=", true},
	{"fence of backticks", "```", true}, {"fence of tildes", "~~~ x", true},
	{"comment of HTML", "<!-- x", true}, {"tag of HTML", "<div>", true},
	{"definition of a link", "[x]: /y", true},
	{"code by indent of spaces", "    x", true}, {"code by indent of five spaces", "     x", true}, {"code by indent of a tab", "\tx", true},
	{"spaces and a heading", "  # x", true},
	{"closing sequence of a heading", "x #", false}, {"closing sequence after spaces", "x ## ", false}, {"closing sequence of a single mark", "#", false},
}

var (
	// listPattern, quotePattern and the others are the starts of a block that a reader of CommonMark finds at the start of a
	// line, after at most three spaces.
	headingStart = regexp.MustCompile(`^#{1,6}([ \t]|$)`)
	listStart    = regexp.MustCompile(`^([-+*]|[0-9]{1,9}[.)])([ \t]|$)`)
	breakStart   = regexp.MustCompile(`^([-*_])([ \t]*[-*_]){2,}[ \t]*$`)
	underline    = regexp.MustCompile(`^(=+|-+)[ \t]*$`)
	// A fence of backticks cannot have a backtick in its info string, so a line with a backtick after the fence is not one.
	fenceStart  = regexp.MustCompile("^(`{3,}[^`]*$|~{3,})")
	htmlStart   = regexp.MustCompile(`^<`)
	definition  = regexp.MustCompile(`^\[(?:[^\[\]\\]|\\.)*\]:`)
	closingMark = regexp.MustCompile(`(^|[ \t])#+[ \t]*$`)
)

// blocksOf gives the blocks that a line opens, from the outside in: for "- # x" they are list and heading. A reader of
// CommonMark takes up to three spaces before a block, and four or more as code.
func blocksOf(line string) []string {
	var opened []string
	rest := line
	for {
		spaces := len(rest) - len(strings.TrimLeft(rest, " "))
		switch {
		case spaces >= 4 || strings.HasPrefix(rest, "\t"):
			return append(opened, "code")
		case spaces > 0:
			rest = rest[spaces:]
		}
		switch {
		case strings.HasPrefix(rest, ">"):
			opened = append(opened, "quotation")
			rest = strings.TrimPrefix(rest[1:], " ")
		case breakStart.MatchString(rest):
			return append(opened, "break")
		case listStart.MatchString(rest):
			opened = append(opened, "list")
			end := strings.IndexAny(rest, " \t")
			if end < 0 {
				return opened
			}
			rest = rest[end+1:]
		case headingStart.MatchString(rest):
			return append(opened, "heading")
		case underline.MatchString(rest):
			return append(opened, "underline")
		case fenceStart.MatchString(rest):
			return append(opened, "fence")
		case htmlStart.MatchString(rest):
			return append(opened, "html")
		case definition.MatchString(rest):
			return append(opened, "definition")
		default:
			return opened
		}
	}
}

// structureOf gives the blocks that every line of a text opens, one entry for a line.
func structureOf(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		out = append(out, strings.Join(blocksOf(line), ">"))
	}
	return out
}

// anyHeading counts the headings of a text, also the ones inside a list or a quotation ("- # x").
func anyHeading(text string) int {
	n := 0
	for _, line := range strings.Split(text, "\n") {
		if opened := blocksOf(line); len(opened) > 0 && opened[len(opened)-1] == "heading" {
			n++
		}
	}
	return n
}

// textKeys are the members of a report whose value is a text of the input that the Markdown writes: the paths, the versions,
// the ids, the names, the repositories, the kinds and the fields.
var textKeys = []string{
	"path", "schema_version", "counting_rules_version", "repository", "improvement_id", "event_id", "record_id", "kind", "name", "field",
}

// withText writes a text into every place of a report where the report holds a text of the input: the members of textKeys,
// and every id in the groups of improvements whose periods overlap.
func withText(t *testing.T, document []byte, text string) []byte {
	t.Helper()
	var root any
	if err := json.Unmarshal(document, &root); err != nil {
		t.Fatal(err)
	}
	var walk func(any)
	walk = func(node any) {
		switch v := node.(type) {
		case map[string]any:
			for key, value := range v {
				switch typed := value.(type) {
				case string:
					if slices.Contains(textKeys, key) {
						v[key] = text
					}
				case []any:
					if key == "improvement_ids" {
						for i := range typed {
							typed[i] = text
						}
					} else {
						walk(typed)
					}
				default:
					walk(typed)
				}
			}
		case []any:
			for _, item := range v {
				walk(item)
			}
		}
	}
	walk(root)
	out, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestMarkdownTextOfTheInputCannotStartABlockOrEndAHeading holds that a text of the input that starts like a heading, a list, a
// thematic break, a quotation, a fence, a block of HTML, a definition of a link or code, or that ends like the closing
// sequence of a heading, opens no block of Markdown wherever the report writes it: at the start of a line (the ids of the
// improvements whose periods overlap), in a heading (the id of an improvement), in a list, in a cell of a table and in a code
// span. Every example of the schema is written with the text in every place, and the blocks of every line must be the blocks of the
// same example without it, so the check also finds a block that sits inside a list ("- # x").
func TestMarkdownTextOfTheInputCannotStartABlockOrEndAHeading(t *testing.T) {
	for _, path := range exampleFiles(t) {
		document := read(t, path)
		plain, err := Markdown(document)
		if err != nil {
			t.Fatal(err)
		}
		for _, mark := range blockMarks {
			where := name(path) + "/" + mark.name
			broken, err := Markdown(withText(t, document, mark.text))
			if err != nil {
				t.Fatalf("%s: %v", where, err)
			}
			text, base := string(broken), string(plain)
			if a, b := strings.Count(text, "\n"), strings.Count(base, "\n"); a != b {
				t.Errorf("%s: the report has %d lines, and %d without the text", where, a, b)
			}
			if a, b := anyHeading(text), anyHeading(base); a != b {
				t.Errorf("%s: the report has %d headings (also inside lists), and %d without the text", where, a, b)
			}
			got, want := structureOf(text), structureOf(base)
			if len(got) == len(want) {
				for i := range got {
					if got[i] != want[i] {
						t.Errorf("%s: line %d opens %q, and %q without the text:\n  %q\n  %q", where, i+1, got[i], want[i], strings.Split(text, "\n")[i], strings.Split(base, "\n")[i])
					}
				}
			}
			for _, line := range strings.Split(text, "\n") {
				if opened := blocksOf(line); len(opened) > 0 && opened[len(opened)-1] == "heading" {
					if content := strings.TrimLeft(strings.TrimLeft(line, " -+*>"), "#"); closingMark.MatchString(content) {
						t.Errorf("%s: the heading %q ends in what a reader takes as the closing sequence", where, line)
					}
				}
			}
		}
	}
}

// emphasisMarks counts the characters that a reader of Markdown may take as the mark of an emphasis, a strong emphasis or a
// strike-through: an asterisk, an underscore and a tilde that stand alone. What stands behind a backslash or inside a code span is
// not counted, because a reader takes it as the character itself.
func emphasisMarks(text string) int {
	n := 0
	for _, line := range strings.Split(text, "\n") {
		for i := 0; i < len(line); {
			switch {
			case line[i] == '\\':
				i += 2
			case line[i] == '`':
				j := i
				for j < len(line) && line[j] == '`' {
					j++
				}
				if end := strings.Index(line[j:], line[i:j]); end >= 0 {
					j += end + (j - i)
				}
				i = j
			case strings.IndexByte("*_~", line[i]) >= 0:
				n++
				i++
			default:
				i++
			}
		}
	}
	return n
}

// emphasisTexts are texts of the input that a reader of Markdown would write in italics, in bold or struck through if the
// report wrote them as they are.
var emphasisTexts = []string{"*x*", "_x_", "~~x~~", "**x**", "__x__", "~x~", "a *b* c", "no_stage_field", "snake_case_id", "***x***"}

// TestMarkdownTextOfTheInputCannotAddAnEmphasis holds that a text of the input with an asterisk, an underscore or a tilde in it
// does not put a mark of an emphasis into the Markdown, wherever the report writes the text (a line, a cell of a table, the
// text of a link): every example of the schema is written with the text in every place, and the report has no more marks that
// stand alone than the same example without the text, and no more than the example itself has (the marks of the report's own words).
func TestMarkdownTextOfTheInputCannotAddAnEmphasis(t *testing.T) {
	for _, path := range exampleFiles(t) {
		document := read(t, path)
		plain, err := Markdown(document)
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range emphasisTexts {
			where := name(path) + "/" + text
			broken, err := Markdown(withText(t, document, text))
			if err != nil {
				t.Fatalf("%s: %v", where, err)
			}
			if a, b := emphasisMarks(string(broken)), emphasisMarks(string(plain)); a != b {
				t.Errorf("%s: the report has %d marks of an emphasis that stand alone, and %d without the text", where, a, b)
			}
		}
	}
	for _, text := range emphasisTexts {
		if n := emphasisMarks(escape(text)); n != 0 {
			t.Errorf("escape(%q) = %q leaves %d marks that stand alone", text, escape(text), n)
		}
	}
}

// TestTheEmphasisCheckSeesWhatItIsMeantToSee holds that the count of the marks is not empty: it counts a mark that stands
// alone, and it does not count one behind a backslash or inside a code span.
func TestTheEmphasisCheckSeesWhatItIsMeantToSee(t *testing.T) {
	for _, c := range []struct {
		text string
		want int
	}{
		{"*x*", 2}, {"_x_", 2}, {"~~x~~", 4}, {"a_b", 1}, {`\*x\*`, 0}, {"`*x*`", 0}, {"`` `*` ``", 0}, {`\\*`, 1}, {"x", 0},
	} {
		if got := emphasisMarks(c.text); got != c.want {
			t.Errorf("emphasisMarks(%q) = %d, want %d", c.text, got, c.want)
		}
	}
}

// TestTheBlockCheckSeesWhatItIsMeantToSee holds that the check of the blocks is not empty: a text that starts a block does
// so when it is the first thing of a list item, in the same way as at the start of a line, and a text that does not stays
// plain.
func TestTheBlockCheckSeesWhatItIsMeantToSee(t *testing.T) {
	for _, mark := range blockMarks {
		if !mark.atStart {
			continue
		}
		if got := blocksOf(mark.text); len(got) == 0 {
			t.Errorf("%s: %q at the start of a line opens no block", mark.name, mark.text)
		}
		got := blocksOf("- " + mark.text)
		if len(got) < 2 && got[len(got)-1] != "break" && mark.text != "\tx" && !strings.HasPrefix(mark.text, "    ") {
			t.Errorf("%s: %q at the start of a list item opens nothing besides the list: %v", mark.name, mark.text, got)
		}
	}
	for _, plain := range []string{"IMP-1", "x", "a - b", "x # y", "`# x`", "\\# x", "1.5 x", "[x](y)"} {
		if got := blocksOf(plain); len(got) != 0 {
			t.Errorf("%q opens %v", plain, got)
		}
	}
	if got := anyHeading("- # x\n  - ## y\n> # z\n# w\nno # heading\n"); got != 4 {
		t.Errorf("anyHeading counts %d, want 4", got)
	}
}
