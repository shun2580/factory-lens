package report

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/shun2580/factory-lens/internal/input"
	"github.com/shun2580/factory-lens/schema"
)

// counted reads the tasks and their events as Frame does.
func counted(tasks []input.Task, ledger []input.LedgerEntry, records []input.Escalation) analysis {
	a := analyze(tasks, start, "")
	a.countEvents(ledger, records, start)
	return a
}

// inPeriod is a merged task of the period with one pull request.
func inPeriod(number int64) input.Task {
	return task(number, "merged", known("2026-01-02T00:00:00Z"), known("2026-01-03T00:00:00Z"), 1)
}

// listed writes each event as its id, its type and its cause stage or the mark that stands in its place.
func listed(a analysis) []string {
	var out []string
	for _, e := range a.events {
		cause := e.cause()
		if s, ok := e.CauseStage.(status); ok {
			cause = s.Status
		}
		out = append(out, strings.TrimSpace(e.EventID+" "+e.Type+" "+cause))
	}
	return out
}

func ciRun(id, commit, result, time string) input.CIRun {
	value := func(text string) input.Value {
		if text == "?" {
			return unknown
		}
		return known(text)
	}
	return input.CIRun{EventID: id, Check: known("test"), Commit: value(commit), Role: known("ci"), Result: value(result), Time: value(time)}
}

func TestRunsOfOneCheckOnOneCommitAreOneAndTheLastCounts(t *testing.T) {
	const one, two, three = "2026-01-02T01:00:00Z", "2026-01-02T02:00:00Z", "2026-01-02T03:00:00Z"
	for _, c := range []struct {
		name string
		runs []input.CIRun
		want []string
	}{
		{"one failure", []input.CIRun{ciRun("a", "c", "failure", one)}, []string{"a ci_failure not_required"}},
		{"one success", []input.CIRun{ciRun("a", "c", "success", one)}, nil},
		{"failure then success", []input.CIRun{ciRun("a", "c", "failure", one), ciRun("b", "c", "success", two)}, []string{"b ci_rerun_pass"}},
		{"the order of the list is not the order of the runs", []input.CIRun{ciRun("b", "c", "success", two), ciRun("a", "c", "failure", one)}, []string{"b ci_rerun_pass"}},
		{"two failures are one", []input.CIRun{ciRun("a", "c", "failure", one), ciRun("b", "c", "failure", two)}, []string{"b ci_failure not_required"}},
		{"success then failure", []input.CIRun{ciRun("a", "c", "success", one), ciRun("b", "c", "failure", two)}, []string{"b ci_failure not_required"}},
		{"failure, success, failure", []input.CIRun{ciRun("a", "c", "failure", one), ciRun("b", "c", "success", two), ciRun("d", "c", "failure", three)}, []string{"d ci_failure not_required"}},
		{"two commits", []input.CIRun{ciRun("a", "c", "failure", one), ciRun("b", "d", "success", two)}, []string{"a ci_failure not_required"}},
		{"commits not known are not joined", []input.CIRun{ciRun("a", "?", "failure", one), ciRun("b", "?", "success", two)}, []string{"a ci_failure not_required"}},
		{"the last result is not known", []input.CIRun{ciRun("a", "c", "failure", one), ciRun("b", "c", "?", two)}, nil},
		{"the order is not known and matters", []input.CIRun{ciRun("a", "c", "failure", one), ciRun("b", "c", "success", "?")}, nil},
		{"the order is not known and does not matter", []input.CIRun{ciRun("a", "c", "failure", one), ciRun("b", "c", "failure", "?")}, []string{"a ci_failure not_required"}},
	} {
		tk := inPeriod(1)
		tk.CIRuns = c.runs
		if got := listed(counted([]input.Task{tk}, nil, nil)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	// Only the role ci is a CI failure.
	tk := inPeriod(1)
	review, attest := ciRun("a", "c", "failure", one), ciRun("b", "d", "failure", one)
	review.Role, attest.Role = known("ai_review"), known("ci_verification")
	tk.CIRuns = []input.CIRun{review, attest}
	if a := counted([]input.Task{tk}, nil, nil); len(a.events) != 0 || len(a.missing) != 0 {
		t.Errorf("the runs of the other roles give %v %v", listed(a), a.missing)
	}
}

func TestLedgerEntryOfAnEarlierRunAppliesToTheRunThatCounts(t *testing.T) {
	tk := inPeriod(1)
	tk.CIRuns = []input.CIRun{ciRun("a", "c", "failure", "2026-01-02T01:00:00Z"), ciRun("b", "c", "failure", "2026-01-02T02:00:00Z")}
	ledger := []input.LedgerEntry{{Task: "example/r#1", EventID: "a", CauseStage: "ci"}}
	a := counted([]input.Task{tk}, ledger, nil)
	if got := listed(a); !reflect.DeepEqual(got, []string{"b ci_failure ci"}) {
		t.Fatalf("%v", got)
	}
	// No other event of the task needs a cause stage, so the failure is not counted among those that do.
	if a.needing != 0 {
		t.Errorf("needing %d, want 0", a.needing)
	}
	if n := a.stagesTable(false).(stagesTable).Rows.CI.Cause.CIFailure.Count; n != 0 {
		t.Errorf("the column of the causes counts %d CI failures that need no cause stage", n)
	}
	if cells := a.crossTable().(crossTable).Cells; len(cells) != 0 {
		t.Errorf("a CI failure that needs no cause stage is crossed: %v", cells)
	}
	ledger = append(ledger, input.LedgerEntry{Task: "example/r#1", EventID: "b", CauseStage: "ai_review"})
	if got := listed(counted([]input.Task{tk}, ledger, nil)); !reflect.DeepEqual(got, []string{"b ci_failure ai_review"}) {
		t.Errorf("the run that counts has its own entry first: %v", got)
	}
}

func TestReviewThatCouldNotDecideIsNotARejection(t *testing.T) {
	tk := inPeriod(1)
	tk.Reviews = []input.Review{
		{EventID: "a", Verdict: known("cannot_decide"), Time: known("2026-01-02T01:00:00Z")},
		{EventID: "b", Verdict: known("pass"), Time: known("2026-01-02T02:00:00Z")},
	}
	a := counted([]input.Task{tk}, []input.LedgerEntry{{Task: "example/r#1", EventID: "a", CauseStage: "task_description"}}, nil)
	if got := listed(a); !reflect.DeepEqual(got, []string{"a review_cannot_decide task_description"}) {
		t.Fatalf("%v", got)
	}
	stages := a.stagesTable(false).(stagesTable)
	if stages.Rows.TaskDescription.Cause.ReviewRejection.Count != 0 || stages.Rows.AIReview.Detected.ReviewRejection.Count != 0 {
		t.Errorf("a review that could not decide is counted as a rejection: %+v", stages.Rows)
	}
	table := a.cannotDecideTable(false).(cannotDecideTable)
	if table.Count != 1 || table.ByCauseStage.TaskDescription.Count != 1 || table.ByCauseStage.TaskDescription.Share != 1.0 {
		t.Errorf("%+v", table)
	}
	if cells := a.crossTable().(crossTable).Cells; len(cells) != 0 {
		t.Errorf("a review that could not decide is crossed: %v", cells)
	}
}

func TestOnlyThreeKindsOnGitHubAreRoutine(t *testing.T) {
	tk := inPeriod(1)
	at := known("2026-01-02T01:00:00Z")
	tk.Interventions = []input.Intervention{
		{EventID: "a", Kind: known("approved"), Time: at}, {EventID: "b", Kind: known("approve"), Time: at},
		{EventID: "c", Kind: known("merge"), Time: at}, {EventID: "d", Kind: known("comment"), Time: at},
		{EventID: "e", Kind: known("merge"), Time: at, OffGitHub: true}, {EventID: "f", Kind: unknown, Time: at},
	}
	a := counted([]input.Task{tk}, nil, nil)
	want := []string{"a routine_intervention", "b routine_intervention", "c routine_intervention",
		"d exception_intervention unclassified", "e exception_intervention unclassified", "f exception_intervention unclassified"}
	if got := listed(a); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if a.needing != 3 || a.unclassified != 3 {
		t.Errorf("needing %d, unclassified %d, want 3 and 3: the routine ones need no cause stage", a.needing, a.unclassified)
	}
	kinds := a.kindsTable().(kindsTable)
	if !reflect.DeepEqual(kinds.Exception, []kindCount{{"comment", 1}, {"merge", 1}, {unknownKind, 1}}) {
		t.Errorf("exceptions by kind: %v", kinds.Exception)
	}
}

func TestUnclassifiedShareAboveTheThresholdGivesNoShare(t *testing.T) {
	tk := inPeriod(1)
	var ledger []input.LedgerEntry
	for i := 0; i < 5; i++ {
		id := fmt.Sprint("r", i)
		tk.Reviews = append(tk.Reviews, input.Review{EventID: id, Verdict: known("rejection"), Time: known("2026-01-02T01:00:00Z")})
		if i > 0 {
			ledger = append(ledger, input.LedgerEntry{Task: "example/r#1", EventID: id, CauseStage: "ci"})
		}
	}
	// One of five is 20%: the threshold, not above it.
	a := counted([]input.Task{tk}, ledger, nil)
	if c := a.classification(0.2); c.OverThreshold || c.UnclassifiedRatio != 0.2 {
		t.Errorf("at the threshold: %+v", c)
	}
	if got := a.stagesTable(a.overThreshold(0.2)).(stagesTable).Rows.CI.Cause.ReviewRejection.Share; got != 1.0 {
		t.Errorf("at the threshold the share is %v", got)
	}
	a = counted([]input.Task{tk}, ledger[1:], nil)
	c := a.classification(0.2)
	if !c.OverThreshold || c.UnclassifiedRatio != 0.4 {
		t.Errorf("above the threshold: %+v", c)
	}
	none := notShown{Status: "not_shown", Reason: reasonUnclassifiedOverLimit}
	stages := a.stagesTable(true).(stagesTable)
	if stages.Rows.CI.Cause.ReviewRejection.Share != none || stages.Rows.AIReview.Detected.ReviewRejection.Share != none ||
		a.cannotDecideTable(true).(cannotDecideTable).ByCauseStage.CI.Share != none {
		t.Errorf("a share is given above the threshold: %+v", stages.Rows)
	}
	// With nothing to classify there is no ratio and nothing is over the threshold.
	empty := counted([]input.Task{inPeriod(1)}, nil, nil).classification(0)
	if empty.OverThreshold || empty.UnclassifiedRatio != (notShown{Status: "not_shown", Reason: reasonNoEvents}) {
		t.Errorf("with no event: %+v", empty)
	}
}

func TestEscalationIsCountedForEachTaskAndItsRecordOnce(t *testing.T) {
	outside := task(3, "merged", known("2025-12-02T00:00:00Z"), known("2025-12-03T00:00:00Z"), 1)
	at, stage := known("2026-01-02T01:00:00Z"), known("ci")
	a := counted([]input.Task{inPeriod(1), inPeriod(2), outside}, nil, []input.Escalation{
		{ID: "x", Time: at, Stage: stage, Tasks: []string{"example/r#1", "example/r#2", "example/r#2", "example/r#3", "example/other#1"}},
		{ID: "y", Time: at, Stage: stage, Tasks: []string{"example/r#3"}},
		{ID: "z", Time: at, Stage: stage},
		{ID: "before", Time: known("2025-12-31T23:59:59Z"), Stage: stage},
	})
	got := a.stagesTable(false).(stagesTable).Escalations
	if got != (escalationCounts{CountedPerTask: 3, Records: 2}) {
		t.Errorf("%+v: x for its two tasks of the report and z, which names none", got)
	}
}

func TestValuesOfEventsThatAreNotKnownAreMissingAndNotZero(t *testing.T) {
	tk := inPeriod(1)
	tk.Reviews = []input.Review{{EventID: "rv", Verdict: unknown, Time: known("2026-01-02T01:00:00Z")}}
	tk.Interventions = []input.Intervention{{EventID: "in", Kind: known("merge"), Time: unknown}}
	tk.CIRuns = []input.CIRun{
		ciRun("f", "c", "failure", "?"),
		ciRun("g", "d", "failure", "2026-01-02T01:00:00Z"), ciRun("h", "d", "success", "?"),
		{EventID: "i", Check: known("test"), Commit: known("e"), Role: unknown, Result: known("failure"), Time: known("2026-01-02T01:00:00Z")},
	}
	a := counted([]input.Task{tk}, nil, []input.Escalation{{ID: "es", Time: unknown, Stage: unknown, Tasks: []string{"example/r#1"}},
		{ID: "no", Time: known("2026-01-02T01:00:00Z"), Stage: absent}})
	var missing []string
	for _, m := range a.missing {
		missing = append(missing, m.EventID+" "+m.Field+" "+m.Reason)
	}
	slices.Sort(missing)
	want := []string{"es detected_stage unknown_value", "es time unknown_value", "f time unknown_value", "h time unknown_value",
		"i role unknown_value", "in time unknown_value", "no detected_stage no_stage_field", "no task no_task_field", "rv verdict verdict_indistinguishable"}
	if !reflect.DeepEqual(missing, want) {
		t.Fatalf("missing %v, want %v", missing, want)
	}
	// Each table counts the values that it reads and no other: the time of an intervention or an escalation is in no gaps.
	for table, n := range map[string]int{
		"stages": 6, "cause_by_detected": 5, "review_cannot_decide": 1, "intervention_kinds": 0, "lead_time": 0,
		"ci_rerun_passes": 1, "post_merge_fixes": 0, "comparisons": 3,
	} {
		if got := a.gapsOf(table).Missing; got != n {
			t.Errorf("%s: %d missing, want %d", table, got, n)
		}
	}
}

// TestNotRequiredOnlyWhereNothingElseIsClassifiedInTheReport holds the report that is written to the rule that a JSON Schema
// cannot say: a CI failure needs no cause stage only when its task has no review rejection, review that could not decide,
// escalation or exception intervention.
func TestNotRequiredOnlyWhereNothingElseIsClassifiedInTheReport(t *testing.T) {
	at := known("2026-01-02T01:00:00Z")
	var tasks []input.Task
	for i := int64(1); i <= 6; i++ {
		tk := inPeriod(i)
		tk.CIRuns = []input.CIRun{ciRun("ci", "c", "failure", "2026-01-02T01:00:00Z")}
		tasks = append(tasks, tk)
	}
	tasks[0].Reviews = []input.Review{{EventID: "e", Verdict: known("rejection"), Time: at}}
	tasks[1].Reviews = []input.Review{{EventID: "e", Verdict: known("cannot_decide"), Time: at}}
	tasks[2].Reviews = []input.Review{{EventID: "e", Verdict: unknown, Time: at}}
	tasks[3].Interventions = []input.Intervention{{EventID: "e", Kind: known("push"), Time: at}}
	c := conditions()
	c.Tasks = tasks
	c.Escalations = []input.Escalation{{ID: "x", Time: at, Stage: known("ci"), Tasks: []string{"example/r#5"}}}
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
	var parsed struct {
		Events []struct {
			Type string `json:"type"`
			Task struct {
				IssueNumber int `json:"issue_number"`
			} `json:"task"`
			Cause any `json:"cause_stage"`
		} `json:"events"`
	}
	if err := json.Unmarshal(document, &parsed); err != nil {
		t.Fatal(err)
	}
	got := map[int]string{}
	for _, e := range parsed.Events {
		if e.Type == "ci_failure" {
			got[e.Task.IssueNumber] = e.Cause.(map[string]any)["status"].(string)
		}
	}
	want := map[int]string{1: "unclassified", 2: "unclassified", 3: "unclassified", 4: "unclassified", 5: "unclassified", 6: "not_required"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the CI failures of the tasks are %v, want %v", got, want)
	}
}
