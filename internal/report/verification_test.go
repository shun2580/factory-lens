package report

import (
	"reflect"
	"testing"

	"github.com/shun2580/factory-lens/internal/input"
)

// TestTasksWithTheVerificationLabelAreLeftOut holds the rule of the label one case at a time: the label is compared as it is
// written; the period comes before it and the number of pull requests after it; with no name given no task is left out for
// a label.
func TestTasksWithTheVerificationLabelAreLeftOut(t *testing.T) {
	labelled := func(number int64, created string, pulls int, labels ...string) input.Task {
		out := task(number, "merged", known(created), known("2026-01-03T00:00:00Z"), pulls)
		out.Labels = labels
		return out
	}
	inPeriod := "2026-01-02T00:00:00Z"
	stateUnknown := labelled(7, inPeriod, 0, "trial")
	stateUnknown.State, stateUnknown.MergedAt = unknown, absent
	startUnknown := labelled(8, inPeriod, 1, "trial")
	startUnknown.CreatedAt = unknown
	before := labelled(9, "2025-12-01T00:00:00Z", 1, "trial")
	before.MergedAt = known("2025-12-02T00:00:00Z")
	tasks := []input.Task{
		labelled(1, inPeriod, 1),
		labelled(2, inPeriod, 1, "bug", "trial"),
		labelled(3, inPeriod, 2, "trial"),
		labelled(4, inPeriod, 2, "bug"),
		labelled(5, inPeriod, 1, "Trial", "trial-notes", "tri"),
		stateUnknown, startUnknown, before,
	}
	reasons := func(a analysis) map[int64]string {
		out := map[int64]string{}
		for _, e := range a.exclusions {
			out[e.Task.IssueNumber] = e.Reason
		}
		return out
	}

	a := analyze(tasks, start, "trial")
	want := map[int64]string{2: reasonVerificationLabel, 3: reasonVerificationLabel, 4: reasonMultiplePullRequests,
		7: reasonVerificationLabel, 8: reasonVerificationLabel, 9: reasonOutsidePeriod}
	if got := reasons(a); !reflect.DeepEqual(got, want) {
		t.Fatalf("exclusions %v, want %v", got, want)
	}
	// A task that is left out leaves nothing behind: not its values that are missing either.
	if len(a.tasks) != 2 || len(a.read) != 2 || len(a.missing) != 0 {
		t.Fatalf("tasks %d, read %d, missing %+v", len(a.tasks), len(a.read), a.missing)
	}
	if g := a.gapsOf("lead_time"); g.Excluded != 6 || g.Missing != 0 {
		t.Errorf("gaps %+v, want 6 excluded and no missing", g)
	}

	a = analyze(tasks, start, "")
	want = map[int64]string{3: reasonMultiplePullRequests, 4: reasonMultiplePullRequests, 9: reasonOutsidePeriod}
	if got := reasons(a); !reflect.DeepEqual(got, want) {
		t.Fatalf("with no name: exclusions %v, want %v", got, want)
	}
	if len(a.missing) != 2 {
		t.Fatalf("with no name: missing %+v, want the state of one task and the start of another", a.missing)
	}
}
