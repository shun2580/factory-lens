package main

import (
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

// factoryHistory makes the git repository of the made-up factory history of testdata/compare/history.stream.
func factoryHistory(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	stream, err := os.Open("../../testdata/compare/history.stream")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	load := exec.Command("git", "-C", dir, "fast-import", "--quiet")
	load.Stdin = stream
	for _, command := range []*exec.Cmd{exec.Command("git", "init", "-q", "-b", "main", dir), load} {
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v: %s", command.Args, err, out)
		}
	}
	return dir
}

// taskNames writes the numbers of a list of tasks of the report.
func taskNames(list any) string {
	var out []string
	for _, e := range list.([]any) {
		out = append(out, fmt.Sprint(e.(map[string]any)["issue_number"]))
	}
	return strings.Join(out, " ")
}

func improvementsOf(t *testing.T, document map[string]any) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	for _, e := range member(t, document, "comparisons.improvements").([]any) {
		m := e.(map[string]any)
		out[m["improvement_id"].(string)] = m
	}
	return out
}

// values writes the counts and the values for each task of one side of a comparison.
func values(t *testing.T, improvement map[string]any, side string) string {
	t.Helper()
	var out []string
	for _, part := range []struct{ name, columns string }{
		{"cause", "review_rejection ci_failure escalation exception_intervention"},
		{"detected", "review_rejection ci_failure escalation"},
	} {
		for _, column := range strings.Fields(part.columns) {
			v := member(t, improvement, "comparison."+side+"."+part.name+"."+column).(map[string]any)
			out = append(out, fmt.Sprintf("%v/%v", v["count"], v["per_task"]))
		}
	}
	return strings.Join(out, " ")
}

// TestTasksBeforeAndAfterAnImprovementAreCounted is acceptance criteria 17 and 19 of the specification.
func TestTasksBeforeAndAfterAnImprovementAreCounted(t *testing.T) {
	document, markdown := runWith(t, "compare", "ledger.yaml", factoryHistory(t))
	var order []string
	for _, e := range member(t, document, "comparisons.improvements").([]any) {
		order = append(order, e.(map[string]any)["improvement_id"].(string))
	}
	if want := []string{"IMP-1", "IMP-2", "IMP-3", "IMP-4"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("improvements %v, want %v", order, want)
	}
	first := improvementsOf(t, document)["IMP-1"]
	for path, want := range map[string]string{"before.tasks": "1 2 3 4 5", "after.tasks": "8 9 10 11 12 13 14 16", "spanning.tasks": "6 7"} {
		if got := taskNames(member(t, first, path)); got != want {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
	if n := fmt.Sprint(member(t, first, "before.n"), member(t, first, "after.n"), member(t, first, "spanning.count")); n != "5 8 2" {
		t.Errorf("n before, n after, spanning: %s", n)
	}
	if got, want := values(t, first, "before"), "1/0.2 1/0.2 1/0.2 1/0.2 0/0 0/0 0/0"; got != want {
		t.Errorf("before: %s, want %s", got, want)
	}
	if got, want := values(t, first, "after"), "2/0.25 0/0 0/0 0/0 0/0 0/0 1/0.125"; got != want {
		t.Errorf("after: %s, want %s", got, want)
	}
	for _, want := range []string{"### 改善 `IMP-1`", "前の側: n = 5、後の側: n = 8、またぎ: 2 件", "**またぎのタスク**",
		"| 原因として: レビュー差し戻し | 1 件・0.2 | 2 件・0.25 |"} {
		if !strings.Contains(markdown, want) {
			t.Errorf("the Markdown does not hold %q", want)
		}
	}
}

// TestSubstituteTimeIsUsedAndMarked is acceptance criteria 18 and 20 of the specification.
func TestSubstituteTimeIsUsedAndMarked(t *testing.T) {
	document, markdown := runWith(t, "compare", "ledger.yaml", factoryHistory(t))
	improvements := improvementsOf(t, document)
	for id, want := range map[string]string{
		"IMP-1": "recorded 2026-02-01T00:00:00Z 5 8 shown",
		"IMP-2": "substitute 2026-02-20T00:00:00Z 11 3 n_below_threshold",
		"IMP-3": "substitute 2026-02-22T00:00:00Z 12 2 n_below_threshold",
		"IMP-4": "none map[reason:no_basis status:missing] 0 0 no_effective_time",
	} {
		m := improvements[id]
		comparison := member(t, m, "comparison").(map[string]any)
		given := comparison["status"]
		if given == "not_shown" {
			given = comparison["reason"]
		}
		got := fmt.Sprint(m["effective_at_source"], " ", m["effective_at"], " ", member(t, m, "before.n"), " ", member(t, m, "after.n"), " ", given)
		if got != want {
			t.Errorf("%s: %s, want %s", id, got, want)
		}
	}
	var missing []string
	for _, e := range document["missing"].([]any) {
		m := e.(map[string]any)
		missing = append(missing, fmt.Sprint(m["field"], " ", m["reason"], " ", m["event_id"]))
	}
	if want := []string{"created_at unknown_value <nil>", "effective_at no_basis IMP-4"}; !reflect.DeepEqual(missing, want) {
		t.Errorf("missing %v, want %v", missing, want)
	}
	gapsMissing := fmt.Sprint(member(t, document, "comparisons.gaps.missing"), member(t, improvements["IMP-1"], "gaps.missing"),
		member(t, improvements["IMP-4"], "gaps.missing"))
	if gapsMissing != "2 1 2" {
		t.Errorf("gaps of the comparisons, of IMP-1 and of IMP-4: %s", gapsMissing)
	}
	for _, want := range []string{"代用(その改善 ID を持つ最後の commit の時刻)", "時刻なし", "件数が閾値に満たない"} {
		if !strings.Contains(markdown, want) {
			t.Errorf("the Markdown does not hold %q", want)
		}
	}
}

// TestImprovementsCloseTogetherAreListedAsOverlapping holds the list of the improvements whose effects cannot be told apart.
func TestImprovementsCloseTogetherAreListedAsOverlapping(t *testing.T) {
	document, markdown := runWith(t, "compare", "ledger.yaml", factoryHistory(t))
	want := []any{map[string]any{"improvement_ids": []any{"IMP-2", "IMP-3"}}}
	if got := member(t, document, "comparisons.overlapping"); !reflect.DeepEqual(got, want) {
		t.Errorf("overlapping %v, want %v", got, want)
	}
	if !strings.Contains(markdown, "- `IMP-2`・`IMP-3`") {
		t.Error("the Markdown does not list the overlapping improvements")
	}
}

// TestUnclassifiedOverThresholdShowsNoComparison holds that no value for each task is given when too many events have no
// cause stage, and that the tasks of the sides stay listed.
func TestUnclassifiedOverThresholdShowsNoComparison(t *testing.T) {
	document, _ := runWith(t, "compare", "ledger-unclassified.yaml", factoryHistory(t))
	first := improvementsOf(t, document)["IMP-1"]
	want := map[string]any{"status": "not_shown", "reason": "unclassified_over_threshold"}
	if got := member(t, first, "comparison"); !reflect.DeepEqual(got, want) {
		t.Errorf("comparison %v, want %v", got, want)
	}
	if got := taskNames(member(t, first, "after.tasks")); got != "8 9 10 11 12 13 14 16" {
		t.Errorf("after: %s", got)
	}
}
