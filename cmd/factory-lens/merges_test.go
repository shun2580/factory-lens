package main

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// mergedTasks writes, for each task with a merge, its name, method, category and state after the merge.
func mergedTasks(t *testing.T, document map[string]any) []string {
	t.Helper()
	var out []string
	for _, e := range document["tasks"].([]any) {
		m, ok := e.(map[string]any)["merge"].(map[string]any)
		if !ok {
			continue
		}
		category := m["category"].(map[string]any)
		name := category["name"]
		if name == nil {
			name = category["mark"]
		}
		state := member(t, m, "post_merge.state")
		if object, ok := state.(map[string]any); ok {
			state = object["status"]
		}
		repository := strings.TrimPrefix(member(t, e, "ref.repository").(string), "example/")
		out = append(out, fmt.Sprintf("%s#%v %v %v %v", repository, member(t, e, "ref.issue_number"), m["method"], name, state))
	}
	return out
}

func postMergeRows(t *testing.T, document map[string]any) []string {
	t.Helper()
	var out []string
	for _, e := range member(t, document, "tables.post_merge_fixes.rows").([]any) {
		r := e.(map[string]any)
		category := r["category"].(map[string]any)
		name := category["name"]
		if name == nil {
			name = category["mark"]
		}
		ratio := r["ratio"]
		if object, ok := ratio.(map[string]any); ok {
			ratio = object["reason"]
		}
		out = append(out, fmt.Sprintf("%v %v %v %v %v %v %v", r["method"], name, r["merged"], r["observing"], r["n"], r["fixed"], ratio))
	}
	return out
}

// TestFixesAfterAMergeAreCountedByMethodAndCategory is acceptance criteria 14, 15 and 16 of the specification.
func TestFixesAfterAMergeAreCountedByMethodAndCategory(t *testing.T) {
	document, markdown := runOn(t, "merges", "ledger.yaml")
	want := []string{
		"alpha#1 human docs fixed", "alpha#2 human docs fixed", "alpha#3 human docs not_fixed", "alpha#4 human docs not_fixed",
		"alpha#5 human docs not_fixed", "alpha#6 human docs observing",
		"beta#1 auto docs fixed", "beta#2 auto docs not_fixed", "beta#3 auto tests not_fixed",
		"gamma#1 human out_of_category not_fixed", "gamma#2 human product_not_in_rules not_fixed",
	}
	if got := mergedTasks(t, document); !reflect.DeepEqual(got, want) {
		t.Errorf("tasks %v, want %v", got, want)
	}
	rows := []string{
		"auto docs 2 0 2 1 n_below_threshold",
		"auto tests 1 0 1 0 n_below_threshold",
		"human docs 6 1 5 2 0.4",
		"human out_of_category 1 0 1 0 n_below_threshold",
		"human product_not_in_rules 1 0 1 0 n_below_threshold",
	}
	if got := postMergeRows(t, document); !reflect.DeepEqual(got, rows) {
		t.Errorf("rows %v, want %v", got, rows)
	}
	gaps := member(t, document, "tables.post_merge_fixes.gaps")
	if !reflect.DeepEqual(gaps, map[string]any{"missing": 0.0, "unclassified": 0.0, "excluded": 0.0}) {
		t.Errorf("gaps %v", gaps)
	}
	for _, line := range []string{
		"| 人のマージ | docs | 6 | 1 | 5 | 2 | 40.0% |",
		"| 人のマージ | 区分外 | 1 | 0 | 1 | 0 |",
		"| 人のマージ | 規則に無い製品 | 1 | 0 | 1 | 0 |",
		"| 観測中 |",
		`[revert](https://github.com/example/alpha/pull/201)`,
		`[fix\_task](https://github.com/example/alpha/issues/20)`,
	} {
		if !strings.Contains(markdown, line) {
			t.Errorf("the Markdown does not hold %s:\n%s", line, markdown)
		}
	}
}

// TestMissingMergeValuesAreCountedAndNotZero is acceptance criterion 2 for the values of a merge.
func TestMissingMergeValuesAreCountedAndNotZero(t *testing.T) {
	document, _ := runOn(t, "merges_missing", "ledger.yaml")
	var entries []string
	for _, e := range document["missing"].([]any) {
		m := e.(map[string]any)
		entries = append(entries, fmt.Sprintf("%v#%v %v %v", strings.TrimPrefix(member(t, m, "task.repository").(string), "example/"),
			member(t, m, "task.issue_number"), m["field"], m["reason"]))
	}
	want := []string{"alpha#1 merged_at unknown_value", "alpha#2 started_at unknown_value", "alpha#3 started_at unknown_value",
		"alpha#4 merge_method unknown_value", "alpha#5 rules_commit unknown_value", "alpha#6 merge unknown_value",
		"alpha#7 merge no_record", "alpha#8 url unknown_value", "alpha#9 started_at unknown_value", "beta#1 source unknown_value"}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("missing %v, want %v", entries, want)
	}
	states := []string{
		"alpha#1 human docs missing", "alpha#2 human docs missing", "alpha#3 human docs fixed", "alpha#5 human docs not_fixed",
		"alpha#8 human docs fixed", "alpha#9 human docs observing", "beta#1 human docs not_fixed",
	}
	if got := mergedTasks(t, document); !reflect.DeepEqual(got, states) {
		t.Errorf("tasks %v, want %v", got, states)
	}
	if got, rows := postMergeRows(t, document), []string{"human docs 5 1 4 2 n_below_threshold"}; !reflect.DeepEqual(got, rows) {
		t.Errorf("rows %v, want %v", got, rows)
	}
	for table, n := range map[string]float64{"post_merge_fixes": 4, "lead_time": 1, "stages": 0} {
		if got := member(t, document, "tables."+table+".gaps.missing"); got != n {
			t.Errorf("%s: %v missing, want %v", table, got, n)
		}
	}
}
