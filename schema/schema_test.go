package schema

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The examples are made up. Each one shows a form the report has to be able to take.
var examples = []string{"normal", "missing_values", "table_not_shown", "below_threshold"}

func load(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("examples", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestSchemaUsesOnlyWhatIsChecked(t *testing.T) {
	if _, err := compile(report); err != nil {
		t.Fatal(err)
	}
}

func TestExamplesMatch(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("examples", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(examples) {
		t.Fatalf("%d example files, %d listed in the test", len(files), len(examples))
	}
	for _, name := range examples {
		t.Run(name, func(t *testing.T) {
			if err := Validate(load(t, name)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// at walks a document by member names and array indexes and returns the object that the path ends on.
func at(t *testing.T, document any, path string) map[string]any {
	t.Helper()
	node := document
	for _, step := range strings.Split(path, ".") {
		switch typed := node.(type) {
		case map[string]any:
			node = typed[step]
		case []any:
			index, err := strconv.Atoi(step)
			if err != nil || index < 0 || index >= len(typed) {
				t.Fatalf("%s: no item %s", path, step)
			}
			node = typed[index]
		default:
			t.Fatalf("%s: nothing at %s", path, step)
		}
	}
	object, ok := node.(map[string]any)
	if !ok {
		t.Fatalf("%s: not an object", path)
	}
	return object
}

// Each case breaks one thing in an example that matches, and names the words the refusal has to hold.
func TestBrokenReportsAreRefused(t *testing.T) {
	set := func(path, member string, value any) func(*testing.T, any) {
		return func(t *testing.T, document any) { at(t, document, path)[member] = value }
	}
	drop := func(path, member string) func(*testing.T, any) {
		return func(t *testing.T, document any) {
			object := at(t, document, path)
			if _, present := object[member]; !present {
				t.Fatalf("%s has no member %s to remove", path, member)
			}
			delete(object, member)
		}
	}
	cases := []struct {
		name, example string
		break_        func(*testing.T, any)
		want          string
	}{
		{"no run conditions", "normal", func(_ *testing.T, d any) { delete(d.(map[string]any), "run") }, `"run" is absent`},
		{"no input version", "normal", drop("run.inputs.ledger", "schema_version"), `"schema_version" is absent`},
		{"no counting rules version", "normal", drop("run", "counting_rules_version"), `"counting_rules_version" is absent`},
		{"no thresholds", "normal", drop("run", "thresholds"), `"thresholds" is absent`},
		{"no period", "normal", drop("run", "period"), `"period" is absent`},
		{"time with an offset", "normal", set("run.period", "start", "2026-01-01T09:00:00+09:00"), "pattern"},
		{"time with a zero offset", "normal", set("run.period", "start", "2026-01-01T00:00:00+00:00"), "pattern"},
		{"time with a fraction", "normal", set("run.period", "start", "2026-01-01T00:00:00.5Z"), "pattern"},
		{"day that does not exist", "normal", set("run.period", "start", "2026-02-30T00:00:00Z"), "date-time"},
		{"null for a missing value", "missing_values", set("tables.lead_time.tasks.1", "lead_time_seconds", nil), "not of type integer"},
		{"missing value without a reason", "missing_values", drop("tables.lead_time.tasks.1.lead_time_seconds", "reason"), `"reason" is absent`},
		{"entry of the missing list without a reason", "missing_values", drop("missing.0", "reason"), `"reason" is absent`},
		{"unclassified without a reason", "missing_values", drop("events.7.cause_stage", "reason"), `"reason" is absent`},
		{"exclusion without a reason", "missing_values", drop("exclusions.0", "reason"), `"reason" is absent`},
		{"gaps without a count", "normal", drop("tables.stages.gaps", "missing"), `"missing" is absent`},
		{"table removed", "table_not_shown", drop("tables", "post_merge_fixes"), `"post_merge_fixes" is absent`},
		{"comparisons removed", "table_not_shown", func(_ *testing.T, d any) { delete(d.(map[string]any), "comparisons") }, `"comparisons" is absent`},
		{"table not shown without a reason", "table_not_shown", drop("comparisons", "reason"), `"reason" is absent`},
		{"cause stage on a routine intervention", "normal", set("events.0", "cause_stage", "ci"), `"cause_stage" is not allowed`},
		{"no classification needed on a review rejection", "normal", set("events.1", "cause_stage", map[string]any{"status": "not_required", "reason": "no_rejection_cannot_decide_escalation_or_exception_in_task"}), "cause_stage: matches 0"},
		{"cause stage beside no classification needed", "normal", set("events.23.cause_stage", "stage", "ci"), `"stage" is not allowed`},
		{"interventions as a detected stage", "normal", set("tables.stages.rows.ci.detected", "exception_intervention", map[string]any{"count": 0, "share": 0}), `"exception_intervention" is not allowed`},
		{"other as a cause stage", "normal", set("tables.stages.rows.other", "cause", map[string]any{}), `"cause" is not allowed`},
		{"share over 1", "normal", set("tables.stages.rows.ci.detected.ci_failure", "share", 2), "greater than"},
		{"negative count", "normal", set("classification", "unclassified", -1), "less than"},
		{"count that is not whole", "normal", set("classification", "unclassified", 0.5), "not of type integer"},
		{"member the schema does not name", "normal", set("run", "host", "x"), `"host" is not allowed`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var document any
			if err := json.Unmarshal(load(t, c.example), &document); err != nil {
				t.Fatal(err)
			}
			c.break_(t, document)
			broken, err := json.Marshal(document)
			if err != nil {
				t.Fatal(err)
			}
			err = Validate(broken)
			if err == nil {
				t.Fatal("accepted")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("refused for another reason: %v", err)
			}
		})
	}
}

// notRequiredRule refuses a CI failure that needs no cause stage although its task has an event that is classified.
// A JSON Schema cannot compare two events, so Validate does not see this: the examples are held to the rule here, and
// the program that writes the report has to be tested for it.
func notRequiredRule(data []byte) error {
	var report struct {
		Events []struct {
			ID    string          `json:"event_id"`
			Type  string          `json:"type"`
			Task  map[string]any  `json:"task"`
			Cause json.RawMessage `json:"cause_stage"`
		} `json:"events"`
	}
	if err := json.Unmarshal(data, &report); err != nil {
		return err
	}
	classified := map[string]string{}
	for _, event := range report.Events {
		switch event.Type {
		case "review_rejection", "review_cannot_decide", "escalation", "exception_intervention":
			classified[fmt.Sprint(event.Task["repository"], "#", event.Task["issue_number"])] = event.Type
		}
	}
	for _, event := range report.Events {
		if event.Type != "ci_failure" || !strings.Contains(string(event.Cause), `"not_required"`) {
			continue
		}
		if other, found := classified[fmt.Sprint(event.Task["repository"], "#", event.Task["issue_number"])]; found {
			return fmt.Errorf("%s: not_required although its task has a %s", event.ID, other)
		}
	}
	return nil
}

func TestNotRequiredOnlyWhereNothingElseIsClassified(t *testing.T) {
	for _, name := range examples {
		if err := notRequiredRule(load(t, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	// The CI failure of a task whose only other classified event is a review that could not decide.
	var document any
	if err := json.Unmarshal(load(t, "normal"), &document); err != nil {
		t.Fatal(err)
	}
	failure := at(t, document, "events.15")
	if failure["type"] != "ci_failure" {
		t.Fatalf("events.15 is a %v", failure["type"])
	}
	failure["cause_stage"] = map[string]any{"status": "not_required", "reason": "no_rejection_cannot_decide_escalation_or_exception_in_task"}
	broken, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(broken); err != nil {
		t.Fatalf("the shape alone is expected to match: %v", err)
	}
	err = notRequiredRule(broken)
	if err == nil {
		t.Fatal("accepted")
	}
	if !strings.Contains(err.Error(), "review_cannot_decide") {
		t.Fatalf("refused for another reason: %v", err)
	}
}

func TestTextThatIsNotOneDocumentIsRefused(t *testing.T) {
	for _, document := range []string{"", "{", "{} {}"} {
		if err := Validate([]byte(document)); err == nil {
			t.Errorf("%q accepted", document)
		}
	}
}

// A keyword that the check does not apply must stop it, not be passed over.
func TestSchemaWithAnotherKeywordIsRefused(t *testing.T) {
	head := `{"$schema":"` + Draft + `",`
	for _, schemaDocument := range []string{
		head + `"maxLength":1}`,
		head + `"additionalProperties":true}`,
		head + `"$ref":"#/$defs/absent"}`,
		head + `"type":"null"}`,
		head + `"properties":{"a":{"not":{}}}}`,
		head + `"required":["a"]}`,
		head + `"pattern":"("}`,
		`{"type":"object"}`,
	} {
		if _, err := compile([]byte(schemaDocument)); err == nil {
			t.Errorf("accepted: %s", schemaDocument)
		}
	}
}
