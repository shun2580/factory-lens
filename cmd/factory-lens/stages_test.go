package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/shun2580/factory-lens/internal/report"
	"github.com/shun2580/factory-lens/schema"
)

// runOn runs the command on made-up inputs of one directory with one ledger and returns the JSON report and the Markdown.
func runOn(t *testing.T, inputs, ledger string) (document map[string]any, markdown string) {
	t.Helper()
	// These made-up records need no stand-in time, so the history is not read.
	return runWith(t, inputs, ledger, t.TempDir())
}

// runWith is runOn with the directory of the factory history.
func runWith(t *testing.T, inputs, ledger, history string) (document map[string]any, markdown string) {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join("../../testdata", inputs)
	options := []string{"-measurement", filepath.Join(in, "measurement.json"), "-ledger", filepath.Join(in, ledger),
		"-escalations", filepath.Join(in, "escalations.yaml"), "-improvements", filepath.Join(in, "improvements.yaml"),
		"-factory-history", history, "-period-start", "2026-01-01T09:00:00+09:00", "-observed-as-of", "2026-03-31T00:00:00Z",
		"-json", filepath.Join(dir, "report.json"), "-markdown", filepath.Join(dir, "report.md")}
	var out, errOut bytes.Buffer
	if status := run(options, &out, &errOut); status != 0 {
		t.Fatalf("status %d: %s", status, errOut.String())
	}
	raw, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(dir, "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(raw); err != nil {
		t.Fatalf("the report does not match the schema: %v", err)
	}
	if err := report.CheckOrder(raw); err != nil {
		t.Fatal(err)
	}
	if want, err := report.Markdown(raw); err != nil || !bytes.Equal(text, want) {
		t.Fatalf("the Markdown is not the one made from the JSON (%v)", err)
	}
	if bytes.Contains(raw, []byte("null")) {
		t.Error("the report holds a null")
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	return document, string(text)
}

// member follows a path of names through the report.
func member(t *testing.T, value any, path string) any {
	t.Helper()
	for _, name := range strings.Split(path, ".") {
		object, ok := value.(map[string]any)
		if !ok {
			t.Fatalf("%s: %s is in no object", path, name)
		}
		if value, ok = object[name]; !ok {
			t.Fatalf("%s: there is no %s", path, name)
		}
	}
	return value
}

// column writes the counts and shares of one column of the stage table, row by row.
func column(t *testing.T, document map[string]any, side, name string, stages ...string) string {
	t.Helper()
	var out []string
	for _, stage := range stages {
		c := member(t, document, "tables.stages.rows."+stage+"."+side+"."+name).(map[string]any)
		share := c["share"]
		if object, ok := share.(map[string]any); ok {
			share = object["reason"]
		} else {
			share = fmt.Sprintf("%.3f", share)
		}
		out = append(out, fmt.Sprintf("%v/%v", c["count"], share))
	}
	return strings.Join(out, " ")
}

var fourStages = []string{"task_description", "ai_review", "ci", "agent_implementation"}

// TestStageTablesCrossTableAndKindsAreTheExpectedOnes is acceptance criterion 1 of the specification.
func TestStageTablesCrossTableAndKindsAreTheExpectedOnes(t *testing.T) {
	document, markdown := runOn(t, "stages", "ledger.yaml")
	for name, want := range map[string]string{
		"review_rejection":       "1/0.500 0/0.000 0/0.000 1/0.500",
		"ci_failure":             "0/0.000 0/0.000 0/0.000 2/1.000",
		"escalation":             "2/0.667 0/0.000 1/0.333 0/0.000",
		"exception_intervention": "1/0.500 1/0.500 0/0.000 0/0.000",
	} {
		if got := column(t, document, "cause", name, fourStages...); got != want {
			t.Errorf("cause %s: %s, want %s", name, got, want)
		}
	}
	for name, want := range map[string]string{
		"review_rejection": "0/0.000 2/1.000 0/0.000 0/0.000 0/0.000",
		"ci_failure":       "0/0.000 0/0.000 3/1.000 0/0.000 0/0.000",
		"escalation":       "0/0.000 0/0.000 0/0.000 2/0.667 1/0.333",
	} {
		if got := column(t, document, "detected", name, append(fourStages, "other")...); got != want {
			t.Errorf("detected %s: %s, want %s", name, got, want)
		}
	}
	var cells []string
	for _, c := range member(t, document, "tables.cause_by_detected.cells").([]any) {
		m := c.(map[string]any)
		cells = append(cells, fmt.Sprintf("%v>%v=%v", m["cause_stage"], m["detected_stage"], m["count"]))
	}
	if want := []string{"task_description>ai_review=1", "task_description>agent_implementation=2", "ci>other=1",
		"agent_implementation>ai_review=1", "agent_implementation>ci=2"}; !reflect.DeepEqual(cells, want) {
		t.Errorf("crossed %v, want %v", cells, want)
	}
	kinds := func(part string) string {
		var out []string
		for _, k := range member(t, document, "tables.intervention_kinds."+part).([]any) {
			m := k.(map[string]any)
			out = append(out, fmt.Sprintf("%v=%v", m["kind"], m["count"]))
		}
		return strings.Join(out, " ")
	}
	if got := kinds("routine"); got != "approve=1 approved=5 merge=4" {
		t.Errorf("routine: %s", got)
	}
	if got := kinds("exception"); got != "additional_instruction=1 push=1" {
		t.Errorf("exception: %s", got)
	}
	reruns := member(t, document, "tables.ci_rerun_passes.by_repository")
	if !reflect.DeepEqual(reruns, []any{map[string]any{"repository": "example/alpha", "count": 1.0}}) {
		t.Errorf("passes on a rerun: %v", reruns)
	}
	for _, table := range []string{"stages", "cause_by_detected", "review_cannot_decide", "intervention_kinds", "lead_time", "ci_rerun_passes"} {
		if got := member(t, document, "tables."+table+".status"); got != "shown" {
			t.Errorf("%s is %v", table, got)
		}
		if got := member(t, document, "tables."+table+".gaps.excluded"); got != 1.0 {
			t.Errorf("%s: %v excluded, want 1", table, got)
		}
	}
	if got := member(t, document, "tables.post_merge_fixes.status"); got != "shown" {
		t.Errorf("the share of fixes after a merge is %v", got)
	}
	if !strings.Contains(markdown, "| タスクの記述 | 1(50.0%) |") {
		t.Errorf("the Markdown does not give the stage table:\n%s", markdown)
	}
}

// TestUnclassifiedOverThresholdShowsNoShare is acceptance criterion 3: three of the ten events that need a cause stage have
// none, and no share is given while the report says so.
func TestUnclassifiedOverThresholdShowsNoShare(t *testing.T) {
	document, markdown := runOn(t, "stages", "ledger-unclassified.yaml")
	classification := member(t, document, "classification")
	want := map[string]any{"needing_classification": 10.0, "unclassified": 3.0, "unclassified_ratio": 0.3, "over_threshold": true}
	if !reflect.DeepEqual(classification, want) {
		t.Fatalf("classification %v, want %v", classification, want)
	}
	over := "unclassified_over_threshold"
	if got := column(t, document, "cause", "escalation", fourStages...); got != "2/"+over+" 0/"+over+" 1/"+over+" 0/"+over {
		t.Errorf("escalation: %s", got)
	}
	if got := column(t, document, "detected", "ci_failure", "ci"); got != "3/"+over {
		t.Errorf("detected CI failures: %s", got)
	}
	share := member(t, document, "tables.review_cannot_decide.by_cause_stage.task_description.share")
	if !reflect.DeepEqual(share, map[string]any{"status": "not_shown", "reason": over}) {
		t.Errorf("review that could not decide: %v", share)
	}
	if !strings.Contains(markdown, "- 未分類の割合が閾値を超えたか: 超えた") || !strings.Contains(markdown, `割合なし: unclassified\_over\_threshold`) {
		t.Errorf("the Markdown does not say that the threshold is passed:\n%s", markdown)
	}
}

// TestMissingEventValuesAreCountedAndNotZero is acceptance criterion 2 for the values of the events and of the escalation
// records.
func TestMissingEventValuesAreCountedAndNotZero(t *testing.T) {
	document, markdown := runOn(t, "stages_missing", "ledger.yaml")
	var entries []string
	for _, e := range document["missing"].([]any) {
		m := e.(map[string]any)
		entries = append(entries, fmt.Sprintf("%v %v %v", m["event_id"], m["field"], m["reason"]))
	}
	want := []string{"esc-5 detected_stage no_stage_field", "a1-build-1 time unknown_value", "a1-lint-1 result unknown_value",
		"a1-review-1 verdict verdict_indistinguishable", "a1-review-2 time unknown_value", "a1-scan-1 role unknown_value",
		"a1-test-2 time unknown_value", "a1-unknown kind unknown_value", "a1-unknown time unknown_value", "esc-4 task no_task_field"}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("missing %v, want %v", entries, want)
	}
	for table, n := range map[string]float64{"stages": 5, "cause_by_detected": 4, "review_cannot_decide": 1, "intervention_kinds": 0, "lead_time": 0, "ci_rerun_passes": 1} {
		if got := member(t, document, "tables."+table+".gaps.missing"); got != n {
			t.Errorf("%s: %v missing, want %v", table, got, n)
		}
	}
	if got := member(t, document, "comparisons.gaps.missing"); got != 2.0 {
		t.Errorf("comparisons: %v missing, want 2", got)
	}
	// One of five events that need a cause stage has none: the threshold, not above it.
	if got := member(t, document, "classification.over_threshold"); got != false {
		t.Errorf("over the threshold: %v", got)
	}
	if !strings.Contains(markdown, "欠測の記録: 10 件") || !strings.Contains(markdown, "欠測 5 件・未分類 1 件・除外 0 件") {
		t.Errorf("the Markdown does not count the missing values:\n%s", markdown)
	}
}

// eventsOfType writes the events of one type as their task, their record or id and their detected stage.
func eventsOfType(t *testing.T, document map[string]any, kind string) []string {
	t.Helper()
	var out []string
	for _, e := range document["events"].([]any) {
		m := e.(map[string]any)
		if m["type"] == kind {
			out = append(out, fmt.Sprintf("%s %v %v", short(m["task"]), m["event_id"], m["detected_stage"]))
		}
	}
	return out
}

// TestEscalationOfSeveralTasksIsCountedForEach is acceptance criterion 8: one record that names two tasks is counted for
// each of them, and the number of the records is given apart. A record that names only a task that is left out is not counted.
func TestEscalationOfSeveralTasksIsCountedForEach(t *testing.T) {
	document, markdown := runOn(t, "stages", "ledger.yaml")
	got := eventsOfType(t, document, "escalation")
	want := []string{"alpha#1 esc-1 agent_implementation", "alpha#2 esc-1 agent_implementation", "alpha#3 esc-2 other"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("escalations %v, want %v", got, want)
	}
	counts := member(t, document, "tables.stages.escalations")
	if !reflect.DeepEqual(counts, map[string]any{"counted_per_task": 3.0, "records": 2.0}) {
		t.Errorf("%v", counts)
	}
	if !strings.Contains(markdown, "エスカレーション: タスクごとの計上 3 件、記録の実数 2 件") {
		t.Error("the Markdown does not give the two numbers")
	}
}

// TestReviewsThatCouldNotDecideAreCountedApart is acceptance criterion 10.
func TestReviewsThatCouldNotDecideAreCountedApart(t *testing.T) {
	document, markdown := runOn(t, "stages", "ledger.yaml")
	if got := eventsOfType(t, document, "review_rejection"); !reflect.DeepEqual(got, []string{"alpha#1 a1-review-1 ai_review", "alpha#2 a2-review-2 ai_review"}) {
		t.Errorf("rejections %v", got)
	}
	if got := eventsOfType(t, document, "review_cannot_decide"); !reflect.DeepEqual(got, []string{"alpha#2 a2-review-1 ai_review"}) {
		t.Errorf("could not decide %v", got)
	}
	if got := member(t, document, "tables.review_cannot_decide.count"); got != 1.0 {
		t.Errorf("count %v", got)
	}
	if got := column(t, document, "detected", "review_rejection", "ai_review"); got != "2/1.000" {
		t.Errorf("detected rejections %s: the round that could not decide is not one", got)
	}
	if !strings.Contains(markdown, "判断できずの回: 1 件(レビュー差し戻しには数えない)") {
		t.Error("the Markdown does not count them apart")
	}
}

// TestRoutineInterventionsNeedNoCauseStage is acceptance criterion 11: the approval of a task, the approval of a pull request
// and a merge have no cause stage, are not needed to be classified and are not counted as unclassified, although the ledger
// names none of them.
func TestRoutineInterventionsNeedNoCauseStage(t *testing.T) {
	document, _ := runOn(t, "stages", "ledger.yaml")
	routine := 0
	for _, e := range document["events"].([]any) {
		m := e.(map[string]any)
		if m["type"] == "routine_intervention" {
			routine++
			if _, has := m["cause_stage"]; has {
				t.Errorf("%v has a cause stage", m["event_id"])
			}
		}
	}
	if routine != 10 {
		t.Errorf("%d routine interventions, want 10", routine)
	}
	// Ten events need a cause stage: 2 rejections, 1 round that could not decide, 3 escalations, 2 exceptions and 2 CI failures.
	want := map[string]any{"needing_classification": 10.0, "unclassified": 0.0, "unclassified_ratio": 0.0, "over_threshold": false}
	if got := member(t, document, "classification"); !reflect.DeepEqual(got, want) {
		t.Errorf("classification %v, want %v", got, want)
	}
}

// TestEscalationOfStageOtherIsListedApart is acceptance criterion 12.
func TestEscalationOfStageOtherIsListedApart(t *testing.T) {
	document, markdown := runOn(t, "stages", "ledger.yaml")
	if got := column(t, document, "detected", "escalation", "other"); got != "1/0.333" {
		t.Errorf("other: %s", got)
	}
	if got := column(t, document, "detected", "escalation", fourStages...); got != "0/0.000 0/0.000 0/0.000 2/0.667" {
		t.Errorf("the four stages: %s", got)
	}
	if !strings.Contains(markdown, "| その他 |") {
		t.Error("the Markdown has no row for other")
	}
}
