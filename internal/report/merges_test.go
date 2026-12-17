package report

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/shun2580/factory-lens/internal/input"
	"github.com/shun2580/factory-lens/schema"
)

const (
	merged   = "2026-01-10T00:00:00Z"
	observed = "2026-03-31T00:00:00Z"
)

func fixAt(start string) input.Fix {
	at := unknown
	if start != "?" {
		at = known(start)
	}
	return input.Fix{Source: known("fix_task"), StartedAt: at, URL: known("https://github.com/example/r/issues/9")}
}

// mergedBy is a merged task of the period whose one pull request was merged by the method with the category.
func mergedBy(number int64, mergedAt, method, name string, fixes ...input.Fix) input.Task {
	t := task(number, "merged", known("2026-01-02T00:00:00Z"), known(mergedAt), 1)
	if mergedAt == "?" {
		t.MergedAt = unknown
	}
	t.Pulls[0].Method, t.Pulls[0].Category, t.Pulls[0].Fixes = known(method), known(name), fixes
	return t
}

// rowsOf writes each row as its method, category, counts and share.
func rowsOf(t *testing.T, table any) []string {
	t.Helper()
	shown, ok := table.(postMergeFixes)
	if !ok {
		t.Fatalf("the table is %#v", table)
	}
	var out []string
	for _, r := range shown.Rows {
		ratio := r.Ratio
		if s, ok := ratio.(notShown); ok {
			ratio = s.Reason
		}
		name := r.Category.Name
		if name == "" {
			name = "mark:" + r.Category.Mark
		}
		out = append(out, fmt.Sprintf("%s %s merged %d observing %d n %d fixed %d ratio %v", r.Method, name, r.Merged, r.Observing, r.N, r.Fixed, ratio))
	}
	return out
}

func countedMerges(tasks ...input.Task) analysis {
	a := analyze(tasks, start, "")
	at, err := time.Parse(time.RFC3339, observed)
	if err != nil {
		panic(err)
	}
	a.countMerges(at)
	return a
}

// TestAMergeIsFixedByARevertOrAFixTaskStartedWithinThirtyDays is acceptance criterion 14, one boundary at a time.
func TestAMergeIsFixedByARevertOrAFixTaskStartedWithinThirtyDays(t *testing.T) {
	revert := fixAt("2026-01-12T00:00:00Z")
	revert.Source = known("revert")
	for _, c := range []struct {
		name  string
		fixes []input.Fix
		want  any
	}{
		{"no fix", nil, stateNotFixed},
		{"a revert", []input.Fix{revert}, stateFixed},
		{"a fix task at the merge", []input.Fix{fixAt(merged)}, stateFixed},
		{"a fix task a second before the merge", []input.Fix{fixAt("2026-01-09T23:59:59Z")}, stateNotFixed},
		{"a fix task 30 days after the merge", []input.Fix{fixAt("2026-02-09T00:00:00Z")}, stateFixed},
		{"a fix task a second later than that", []input.Fix{fixAt("2026-02-09T00:00:01Z")}, stateNotFixed},
		{"one fix within and one with no start", []input.Fix{fixAt("?"), fixAt("2026-01-12T00:00:00Z")}, stateFixed},
		{"one fix outside and one with no start", []input.Fix{fixAt("2026-03-01T00:00:00Z"), fixAt("?")}, unknownValue()},
	} {
		a := countedMerges(mergedBy(1, merged, "human", "docs", c.fixes...))
		if got := a.tasks[0].Merge.PostMerge.State; got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// TestAMergeOfFewerThanThirtyDaysIsObservingAndNotInTheDenominator is acceptance criterion 15.
func TestAMergeOfFewerThanThirtyDaysIsObservingAndNotInTheDenominator(t *testing.T) {
	a := countedMerges(
		mergedBy(1, "2026-03-01T00:00:00Z", "human", "docs"),
		mergedBy(2, "2026-03-01T00:00:01Z", "human", "docs"),
		mergedBy(3, "2026-03-20T00:00:00Z", "human", "docs", fixAt("2026-03-21T00:00:00Z")),
		mergedBy(4, "2026-03-20T00:00:00Z", "human", "docs", fixAt("?")),
	)
	var states []any
	for _, entry := range a.tasks {
		states = append(states, entry.Merge.PostMerge.State)
	}
	if want := []any{stateNotFixed, stateObserving, stateObserving, stateObserving}; !reflect.DeepEqual(states, want) {
		t.Errorf("states %v, want %v", states, want)
	}
	want := []string{"human docs merged 4 observing 3 n 1 fixed 0 ratio n_below_threshold"}
	if got := rowsOf(t, a.postMergeTable(5)); !reflect.DeepEqual(got, want) {
		t.Errorf("rows %v, want %v", got, want)
	}
}

// TestShareOfFixesIsGivenByMethodAndCategory is acceptance criterion 16, with the share that is given from the number of
// tasks that is asked for, and the order of the rows.
func TestShareOfFixesIsGivenByMethodAndCategory(t *testing.T) {
	fixed := fixAt("2026-01-12T00:00:00Z")
	a := countedMerges(
		mergedBy(1, merged, "human", "product_not_in_rules"),
		mergedBy(2, merged, "human", "outside_categories"),
		mergedBy(3, merged, "human", "out_of_category", fixed),
		mergedBy(4, merged, "human", "tests"),
		mergedBy(5, merged, "human", "docs", fixed),
		mergedBy(6, merged, "human", "docs"),
		mergedBy(7, merged, "auto", "docs"),
	)
	want := []string{
		"auto docs merged 1 observing 0 n 1 fixed 0 ratio n_below_threshold",
		"human docs merged 2 observing 0 n 2 fixed 1 ratio 0.5",
		"human tests merged 1 observing 0 n 1 fixed 0 ratio n_below_threshold",
		"human mark:out_of_category merged 2 observing 0 n 2 fixed 1 ratio 0.5",
		"human mark:product_not_in_rules merged 1 observing 0 n 1 fixed 0 ratio n_below_threshold",
	}
	if got := rowsOf(t, a.postMergeTable(2)); !reflect.DeepEqual(got, want) {
		t.Errorf("rows %v, want %v", got, want)
	}
	for _, row := range a.postMergeTable(3).(postMergeFixes).Rows {
		if _, ok := row.Ratio.(notShown); !ok {
			t.Errorf("%v: a share is given with %d tasks", row.Category, row.N)
		}
	}
}

// TestValuesOfAMergeThatAreNotKnownAreMissing: a value of a merge that the records do not give is in the missing list and
// never a default; the table counts in its gaps only the merge time and the start of a fix.
func TestValuesOfAMergeThatAreNotKnownAreMissing(t *testing.T) {
	noMethod := mergedBy(2, merged, "human", "docs", fixAt("?"))
	noMethod.Pulls[0].Method = unknown
	noCommit := mergedBy(3, merged, "human", "docs")
	noCommit.Pulls[0].RulesCommit = unknown
	noState := mergedBy(4, merged, "human", "docs")
	noState.Pulls[0] = input.PullRequest{State: unknown}
	noPull := mergedBy(5, merged, "human", "docs")
	noPull.Pulls, noPull.PullRequests = nil, 0
	openPull := mergedBy(6, merged, "human", "docs")
	openPull.Pulls[0] = input.PullRequest{State: known("open")}
	noSource, noAddress := fixAt("2026-01-12T00:00:00Z"), fixAt("2026-03-01T00:00:00Z")
	noSource.Source, noAddress.URL = unknown, unknown
	a := countedMerges(mergedBy(1, "?", "human", "docs"), noMethod, noCommit, noState, noPull, openPull,
		mergedBy(7, merged, "human", "docs", noSource), mergedBy(8, merged, "human", "docs", noAddress))
	var entries []string
	for _, m := range a.missing {
		entries = append(entries, fmt.Sprintf("%d %s %s", m.Task.(taskRef).IssueNumber, m.Field, m.Reason))
	}
	want := []string{"1 merged_at unknown_value", "2 merge_method unknown_value", "3 rules_commit unknown_value", "4 merge unknown_value",
		"5 merge no_record", "6 merge no_record", "7 source unknown_value", "8 url unknown_value"}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("missing %v, want %v", entries, want)
	}
	for _, i := range []int{1, 3, 4, 5} {
		if a.tasks[i].Merge != nil {
			t.Errorf("task %d has a merge: %+v", a.tasks[i].Ref.IssueNumber, a.tasks[i].Merge)
		}
	}
	if state := a.tasks[0].Merge.PostMerge.State; state != unknownValue() {
		t.Errorf("no merge time: %v", state)
	}
	if commit := a.tasks[2].Merge.RulesCommit; commit != unknownValue() {
		t.Errorf("no commit of the rules: %v", commit)
	}
	// A fix without a source or an address is counted and not written in the list.
	if m := a.tasks[6].Merge.PostMerge; m.State != stateFixed || len(m.Fixes) != 0 {
		t.Errorf("a fix with no source: %+v", m)
	}
	if m := a.tasks[7].Merge.PostMerge; m.State != stateNotFixed || len(m.Fixes) != 0 {
		t.Errorf("a fix with no address: %+v", m)
	}
	// The tasks with no merge time and no method are in no row.
	wantRows := []string{"human docs merged 3 observing 0 n 3 fixed 1 ratio n_below_threshold"}
	if got := rowsOf(t, a.postMergeTable(5)); !reflect.DeepEqual(got, wantRows) {
		t.Errorf("rows %v, want %v", got, wantRows)
	}
	if g := a.gapsOf("post_merge_fixes"); g.Missing != 1 || g.Unclassified != 0 {
		t.Errorf("gaps %+v", g)
	}
}

func TestFrameWithMergesMatchesTheSchemaAndTheOrder(t *testing.T) {
	c := conditions()
	c.ObservedAsOf, c.MinTasksPerSide = observed, 2
	c.Tasks = []input.Task{
		mergedBy(1, merged, "auto", "docs", fixAt("?"), fixAt("2026-01-12T00:00:00Z"), fixAt("2026-01-11T00:00:00Z")),
		mergedBy(2, merged, "auto", "outside_categories"),
		mergedBy(3, "?", "human", "docs"),
		task(4, "open", known("2026-01-02T00:00:00Z"), absent, 1),
	}
	document, err := Frame(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(document); err != nil {
		t.Fatal(err)
	}
	if err := CheckOrder(document); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"mark": "out_of_category"`, `"post_merge"`, `"rows"`} {
		if !strings.Contains(string(document), want) {
			t.Errorf("there is no %s", want)
		}
	}
	// With no task to read the table is not shown.
	c.Tasks = nil
	empty, err := Frame(c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(empty), `"post_merge_fixes": {
      "status": "not_shown",
      "reason": "no_data",`) {
		t.Errorf("the table of no task is:\n%s", empty)
	}
}

func TestFixesOutOfOrderAreRefused(t *testing.T) {
	const earlier, later = `{"started_at":"2026-01-01T00:00:00Z","url":"a"}`, `{"started_at":"2026-01-02T00:00:00Z","url":"a"}`
	report := func(x, y string) []byte {
		return []byte(`{"tasks":[{"merge":{"post_merge":{"fixes":[` + x + `,` + y + `]}}}]}`)
	}
	if err := CheckOrder(report(earlier, later)); err != nil {
		t.Errorf("two fixes in order are refused: %v", err)
	}
	if err := CheckOrder(report(later, earlier)); err == nil {
		t.Error("two fixes out of order are accepted")
	}
}

// TestAMergeWithACategoryThatIsNotKnownHasNoMerge: the schema has no missing form for a category, so the task has no merge,
// as a task whose method is not known has none, and is in no row; no table counts the entry in its gaps.
func TestAMergeWithACategoryThatIsNotKnownHasNoMerge(t *testing.T) {
	noCategory := mergedBy(1, merged, "human", "docs", fixAt("?"))
	noCategory.Pulls[0].Category, noCategory.Pulls[0].RulesCommit = unknown, unknown
	neither := mergedBy(2, merged, "human", "docs")
	neither.Pulls[0].Method, neither.Pulls[0].Category = unknown, unknown
	a := countedMerges(noCategory, neither, mergedBy(3, merged, "human", "docs"))
	var entries []string
	for _, m := range a.missing {
		entries = append(entries, fmt.Sprintf("%d %s %s", m.Task.(taskRef).IssueNumber, m.Field, m.Reason))
	}
	want := []string{"1 categories unknown_value", "2 merge_method unknown_value"}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("missing %v, want %v", entries, want)
	}
	for _, i := range []int{0, 1} {
		if a.tasks[i].Merge != nil {
			t.Errorf("task %d has a merge: %+v", a.tasks[i].Ref.IssueNumber, a.tasks[i].Merge)
		}
	}
	wantRows := []string{"human docs merged 1 observing 0 n 1 fixed 0 ratio n_below_threshold"}
	if got := rowsOf(t, a.postMergeTable(5)); !reflect.DeepEqual(got, wantRows) {
		t.Errorf("rows %v, want %v", got, wantRows)
	}
	if g := a.gapsOf("post_merge_fixes"); g.Missing != 0 {
		t.Errorf("gaps %+v", g)
	}
}
