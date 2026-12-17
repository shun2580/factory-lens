package main

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// TestAMergeWithACategoryThatIsNotKnownIsMissingAndTheRunGoesOn: a category written as "?" or "不明" does not stop the run.
// The task has no merge, is in no row of the share of fixes after a merge and is in the missing list; everything else of the
// task is counted.
func TestAMergeWithACategoryThatIsNotKnownIsMissingAndTheRunGoesOn(t *testing.T) {
	document, markdown := runOn(t, "categories_missing", "ledger.yaml")
	var entries []string
	for _, e := range document["missing"].([]any) {
		m := e.(map[string]any)
		entries = append(entries, fmt.Sprintf("%v#%v %v %v", strings.TrimPrefix(member(t, m, "task.repository").(string), "example/"),
			member(t, m, "task.issue_number"), m["field"], m["reason"]))
	}
	// alpha#3 has no method either, and is listed once, for the method. alpha#6 and beta#1 are left out, so that their
	// categories are not listed.
	want := []string{"alpha#1 categories unknown_value", "alpha#2 categories unknown_value", "alpha#3 merge_method unknown_value"}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("missing %v, want %v", entries, want)
	}
	merges := []string{"alpha#4 human docs not_fixed", "alpha#5 human docs fixed", "beta#2 auto docs not_fixed"}
	if got := mergedTasks(t, document); !reflect.DeepEqual(got, merges) {
		t.Errorf("tasks with a merge %v, want %v", got, merges)
	}
	rows := []string{"auto docs 1 0 1 0 n_below_threshold", "human docs 2 0 2 1 n_below_threshold"}
	if got := postMergeRows(t, document); !reflect.DeepEqual(got, rows) {
		t.Errorf("rows %v, want %v", got, rows)
	}
	if got := len(document["tasks"].([]any)); got != 6 {
		t.Errorf("%d tasks, want 6", got)
	}
	if got := member(t, document, "tables.stages.status"); got != "shown" {
		t.Errorf("the tables of the stages: %v", got)
	}
	for _, line := range []string{"- 欠測の記録: 3 件", "| categories | unknown\\_value | [example/alpha#1]"} {
		if !strings.Contains(markdown, line) {
			t.Errorf("the Markdown lacks %q", line)
		}
	}
}
