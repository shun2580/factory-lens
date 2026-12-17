package report

import (
	"reflect"
	"testing"

	"github.com/shun2580/factory-lens/internal/input"
	"github.com/shun2580/factory-lens/schema"
)

// at is the time of effect that the tests of this file split the tasks at.
const at = "2026-02-01T00:00:00Z"

// improvedAt is an improvement of the task description with a recorded time.
func improvedAt(id, when string) input.Improvement {
	return input.Improvement{ID: id, TargetStage: "task_description", Time: when, Source: input.SourceRecorded}
}

// ended is a merged task of one day.
func ended(number int64, day string) input.Task {
	return task(number, "merged", known(day+"T00:00:00Z"), known(day+"T12:00:00Z"), 1)
}

func compared(tasks []input.Task, improvements []input.Improvement, over bool) any {
	a := counted(tasks, nil, nil)
	a.countImprovements(improvements)
	return a.comparisons(improvements, 5, over)
}

// TestTasksAreSplitAtTheTimeOfEffect holds the boundaries of the two sides and of the spanning tasks (criteria 17 and 19).
func TestTasksAreSplitAtTheTimeOfEffect(t *testing.T) {
	unknown := input.Value{Present: true, Unknown: true}
	effective, _ := parseTime(known(at))
	before, after := "2026-01-31T23:59:59Z", "2026-02-01T00:00:01Z"
	for _, c := range []struct {
		name  string
		task  input.Task
		place place
	}{
		{"merged before", task(1, "merged", known("2026-01-30T00:00:00Z"), known(before), 1), placeBefore},
		{"merged at the time", task(1, "merged", known("2026-01-30T00:00:00Z"), known(at), 1), placeSpanning},
		{"merged after", task(1, "merged", known(before), known(after), 1), placeSpanning},
		{"started at the time", task(1, "merged", known(at), known(after), 1), placeAfter},
		{"closed before", task(1, "closed_unmerged", known("2026-01-30T00:00:00Z"), known(before), 0), placeBefore},
		{"closed after", task(1, "closed_unmerged", known(before), known(after), 0), placeSpanning},
		{"closed, started after", task(1, "closed_unmerged", known(at), known(after), 0), placeAfter},
		{"open, started before", task(1, "open", known(before), input.Value{}, 1), placeSpanning},
		{"open, started after", task(1, "open", known(at), input.Value{}, 1), placeNone},
		{"start not known", task(1, "merged", unknown, known(before), 1), placeNone},
		{"end not known, started before", task(1, "merged", known(before), unknown, 1), placeNone},
		{"end not known, started after", task(1, "merged", known(at), unknown, 1), placeAfter},
	} {
		if got := placeOf(c.task, effective); got != c.place {
			t.Errorf("%s: %d, want %d", c.name, got, c.place)
		}
	}
}

// TestComparisonNeedsTheNumberOfTasksOnEachSide holds that the values are given only from the number of tasks that is asked
// for on each side (criterion 18), and that too many events with no cause stage hold them back.
func TestComparisonNeedsTheNumberOfTasksOnEachSide(t *testing.T) {
	var tasks []input.Task
	for n := int64(1); n <= 5; n++ {
		tasks = append(tasks, ended(n, "2026-01-10"))
	}
	for n := int64(6); n <= 9; n++ {
		tasks = append(tasks, ended(n, "2026-02-10"))
	}
	given := func(tasks []input.Task, over bool) any {
		table := compared(tasks, []input.Improvement{improvedAt("IMP-1", at)}, over).(comparisonsTable)
		switch c := table.Improvements[0].Comparison.(type) {
		case notShown:
			return c.Reason
		case shownComparison:
			return c.Status
		}
		return nil
	}
	if got := given(tasks, false); got != "n_below_threshold" {
		t.Errorf("5 and 4: %v", got)
	}
	tasks = append(tasks, ended(10, "2026-02-10"))
	if got := given(tasks, false); got != "shown" {
		t.Errorf("5 and 5: %v", got)
	}
	if got := given(tasks, true); got != "unclassified_over_threshold" {
		t.Errorf("over the threshold: %v", got)
	}
}

// TestImprovementWithNoTimeHasNoSides holds what is written for an improvement that has no time at all.
func TestImprovementWithNoTimeHasNoSides(t *testing.T) {
	none := input.Improvement{ID: "IMP-9", TargetStage: "ci", Source: input.SourceNone}
	table := compared([]input.Task{ended(1, "2026-01-10")}, []input.Improvement{none, improvedAt("IMP-1", at)}, false).(comparisonsTable)
	want := improvementEntry{ImprovementID: "IMP-9", TargetStage: "ci", EffectiveAtSource: "none",
		EffectiveAt: missingValue{Status: "missing", Reason: "no_basis"}, Gaps: gaps{Missing: 1},
		Before: side{Tasks: []taskRef{}}, After: side{Tasks: []taskRef{}}, Spanning: spanningTasks{Tasks: []taskRef{}},
		Comparison: notShown{Status: "not_shown", Reason: "no_effective_time"}}
	// Those with no time are after the others.
	if got := table.Improvements[1]; !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, want %+v", got, want)
	}
	if other := table.Improvements[0]; other.ImprovementID != "IMP-1" || other.Gaps.Missing != 0 || table.Gaps.Missing != 1 {
		t.Errorf("IMP-1: %+v; table gaps %+v", other, table.Gaps)
	}
}

// TestImprovementsWithFewTasksBetweenThemOverlap holds the grouping of the improvements that cannot be told apart.
func TestImprovementsWithFewTasksBetweenThemOverlap(t *testing.T) {
	var tasks []input.Task
	// Five tasks between 02-01 and 02-10, four between 02-10 and 02-20.
	for n := int64(1); n <= 5; n++ {
		tasks = append(tasks, ended(n, "2026-02-05"))
	}
	for n := int64(6); n <= 9; n++ {
		tasks = append(tasks, ended(n, "2026-02-15"))
	}
	records := []input.Improvement{improvedAt("IMP-3", "2026-02-20T00:00:00Z"), improvedAt("IMP-1", at),
		improvedAt("IMP-2", "2026-02-10T00:00:00Z"), improvedAt("IMP-4", "2026-02-20T00:00:00Z")}
	table := compared(tasks, records, false).(comparisonsTable)
	want := []overlap{{ImprovementIDs: []string{"IMP-2", "IMP-3", "IMP-4"}}}
	if !reflect.DeepEqual(table.Overlapping, want) {
		t.Errorf("overlapping %v, want %v", table.Overlapping, want)
	}
}

// TestFrameWithComparisonsMatchesTheSchemaAndTheOrder holds the report with comparisons to the schema, and the table of a run
// with no improvement record to "not shown".
func TestFrameWithComparisonsMatchesTheSchemaAndTheOrder(t *testing.T) {
	c := conditions()
	for n := int64(1); n <= 10; n++ {
		day := "2026-01-10"
		if n > 5 {
			day = "2026-02-10"
		}
		c.Tasks = append(c.Tasks, ended(n, day))
	}
	c.PeriodStart = "2026-01-01T00:00:00Z"
	c.Improvements = []input.Improvement{improvedAt("IMP-1", at), {ID: "IMP-2", TargetStage: "ci", Source: input.SourceNone}}
	for _, improvements := range [][]input.Improvement{c.Improvements, nil} {
		c.Improvements = improvements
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
	}
	if got := compared(nil, nil, false); got.(tableNotShown).Reason != NoData {
		t.Errorf("no record: %v", got)
	}
}
