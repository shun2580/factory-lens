package report

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/shun2580/factory-lens/internal/input"
	"github.com/shun2580/factory-lens/schema"
)

func known(text string) input.Value { return input.Value{Present: true, Text: text} }

var (
	absent  = input.Value{}
	unknown = input.Value{Present: true, Unknown: true}
	start   = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
)

func task(number int64, state string, created, ended input.Value, pulls int) input.Task {
	t := input.Task{Repository: "example/r", IssueNumber: number, URL: known("https://github.com/example/r/issues/1"),
		State: known(state), CreatedAt: created, PullRequests: pulls}
	switch state {
	case "merged":
		t.MergedAt = ended
	case "closed_unmerged":
		t.ClosedAt = ended
	}
	of := map[string]string{"merged": "merged", "closed_unmerged": "closed", "open": "open"}[state]
	for range pulls {
		pull := input.PullRequest{State: known(of)}
		if of == "merged" {
			pull.Method, pull.Category, pull.RulesCommit = known("human"), known("docs"), known("0000000000000000000000000000000000000000")
		}
		t.Pulls = append(t.Pulls, pull)
	}
	return t
}

// TestPeriodRuleOfTheSpecification holds the rule of the period one boundary at a time: a task started at or after the start is
// in the period; one started before it is always left out: outside if it ended before the start, and spanning the start if it
// ended at or after it, has not ended, or has an end or a state that the records do not give. Only a start that the records
// do not give leaves the task in.
func TestPeriodRuleOfTheSpecification(t *testing.T) {
	cases := []struct {
		name string
		task input.Task
		want string
	}{
		{"started at the start", task(1, "merged", known("2026-01-01T00:00:00Z"), known("2026-01-02T00:00:00Z"), 1), ""},
		{"started a second before and merged at the start", task(2, "merged", known("2025-12-31T23:59:59Z"), known("2026-01-01T00:00:00Z"), 1), reasonSpansPeriodStart},
		{"started and merged before the start", task(3, "merged", known("2025-12-30T00:00:00Z"), known("2025-12-31T23:59:59Z"), 1), reasonOutsidePeriod},
		{"started before and closed before", task(4, "closed_unmerged", known("2025-12-30T00:00:00Z"), known("2025-12-31T00:00:00Z"), 1), reasonOutsidePeriod},
		{"started before and closed after", task(5, "closed_unmerged", known("2025-12-30T00:00:00Z"), known("2026-01-02T00:00:00Z"), 1), reasonSpansPeriodStart},
		{"started before and still open", task(6, "open", known("2025-12-30T00:00:00Z"), absent, 1), reasonSpansPeriodStart},
		{"started in the period and open", task(7, "open", known("2026-01-02T00:00:00Z"), absent, 1), ""},
		{"start not known", task(8, "merged", unknown, known("2025-12-01T00:00:00Z"), 1), ""},
		{"merge time not known, started before", task(9, "merged", known("2025-12-30T00:00:00Z"), unknown, 1), reasonSpansPeriodStart},
		{"closing time not known, started before", task(10, "closed_unmerged", known("2025-12-30T00:00:00Z"), unknown, 1), reasonSpansPeriodStart},
		{"state not known, started before", func() input.Task {
			t := task(11, "merged", known("2025-12-30T00:00:00Z"), known("2025-12-31T00:00:00Z"), 1)
			t.State = unknown
			return t
		}(), reasonSpansPeriodStart},
	}
	for _, c := range cases {
		if got := periodReason(c.task, start); got != c.want {
			t.Errorf("%s: the reason is %q, want %q", c.name, got, c.want)
		}
	}
}

// TestTaskStartedBeforeWhoseEndIsNotKnownIsLeftOutAndNotMissing holds that a task started before the start is left out when
// the time of its end is not known: it is one of the left out tasks, and neither the list of the lead times nor the missing
// list holds it.
func TestTaskStartedBeforeWhoseEndIsNotKnownIsLeftOutAndNotMissing(t *testing.T) {
	odd := task(1, "merged", known("2025-12-30T00:00:00Z"), unknown, 1)
	a := analyze([]input.Task{odd}, start, "")
	if len(a.exclusions) != 1 || a.exclusions[0].Reason != reasonSpansPeriodStart {
		t.Fatalf("exclusions %+v, want the task left out as spanning the start", a.exclusions)
	}
	if len(a.tasks) != 0 || len(a.leadTime.Tasks) != 0 || len(a.missing) != 0 {
		t.Fatalf("the task is also in a list: tasks %d, lead times %d, missing %+v", len(a.tasks), len(a.leadTime.Tasks), a.missing)
	}
	if g := a.gapsOf("lead_time"); g.Missing != 0 || g.Excluded != 1 {
		t.Errorf("gaps %+v, want no missing and 1 excluded", g)
	}
}

// TestTaskStartedBeforeWhoseStateIsNotKnownIsLeftOutAndNotMissing holds the same for a state that is not known: the period
// comes before the state, so the state of a task that is left out is not in the missing list.
func TestTaskStartedBeforeWhoseStateIsNotKnownIsLeftOutAndNotMissing(t *testing.T) {
	odd := task(1, "merged", known("2025-12-30T00:00:00Z"), known("2026-01-02T00:00:00Z"), 1)
	odd.State = unknown
	a := analyze([]input.Task{odd}, start, "")
	if len(a.exclusions) != 1 || a.exclusions[0].Reason != reasonSpansPeriodStart {
		t.Fatalf("exclusions %+v, want the task left out as spanning the start", a.exclusions)
	}
	if len(a.tasks) != 0 || len(a.leadTime.Tasks) != 0 || len(a.missing) != 0 {
		t.Fatalf("the task is also in a list: tasks %d, lead times %d, missing %+v", len(a.tasks), len(a.leadTime.Tasks), a.missing)
	}
}

func TestReasonsAreGivenOnceAndThePeriodComesFirst(t *testing.T) {
	tasks := []input.Task{
		task(1, "merged", known("2025-12-20T00:00:00Z"), known("2025-12-28T00:00:00Z"), 2), // outside the period and two pull requests
		task(2, "merged", known("2026-01-02T00:00:00Z"), known("2026-01-03T00:00:00Z"), 2), // two pull requests
		task(3, "merged", known("2026-01-02T00:00:00Z"), known("2026-01-03T00:00:00Z"), 1),
		task(4, "open", known("2026-01-02T00:00:00Z"), absent, 0), // no pull request is not an exclusion
	}
	a := analyze(tasks, start, "")
	got := map[int64]string{}
	for _, e := range a.exclusions {
		got[e.Task.IssueNumber] = e.Reason
	}
	want := map[int64]string{1: reasonOutsidePeriod, 2: reasonMultiplePullRequests}
	if len(got) != 2 || got[1] != want[1] || got[2] != want[2] || len(a.exclusions) != 2 {
		t.Fatalf("exclusions %v, want %v", a.exclusions, want)
	}
	if len(a.tasks) != 2 {
		t.Fatalf("%d tasks are read, want the 2 that are not left out", len(a.tasks))
	}
}

func TestMissingValuesAreNotZeros(t *testing.T) {
	tasks := []input.Task{
		task(1, "merged", unknown, known("2026-01-03T00:00:00Z"), 1),
		task(2, "merged", known("2026-01-02T00:00:00Z"), unknown, 1),
		task(3, "merged", known("2026-01-02T00:00:00Z"), known("2026-01-02T00:00:00Z"), 1), // a lead time of 0 is a value
	}
	a := analyze(tasks, start, "")
	if len(a.leadTime.Tasks) != 3 {
		t.Fatalf("%d lead times", len(a.leadTime.Tasks))
	}
	for i, wantMissing := range []bool{true, true, false} {
		_, isMissing := a.leadTime.Tasks[i].LeadTimeSeconds.(missingValue)
		if isMissing != wantMissing {
			t.Errorf("task %d: the lead time is %#v", i+1, a.leadTime.Tasks[i].LeadTimeSeconds)
		}
	}
	if median := a.leadTime.MedianSeconds; median != float64(0) {
		t.Errorf("the median is %#v, want the one lead time that is known, 0", median)
	}
	if g := a.gapsOf("lead_time"); g.Missing != 2 || g.Excluded != 0 || g.Unclassified != 0 {
		t.Errorf("gaps %+v, want 2 missing", g)
	}
	// A table that reads the merge time counts the same entry, and one that does not read the times of a task does not.
	if g := a.gapsOf("post_merge_fixes"); g.Missing != 1 {
		t.Errorf("post_merge_fixes counts %d, want only the missing merge time", g.Missing)
	}
	if g := a.gapsOf("stages"); g.Missing != 0 {
		t.Errorf("stages counts %d missing values, but it reads none of the times of a task", g.Missing)
	}
}

func TestMedianIsTheMiddleOrTheMeanOfTheTwoInTheMiddle(t *testing.T) {
	cases := []struct {
		seconds []int64
		want    any
	}{
		{[]int64{30}, float64(30)},
		{[]int64{50, 10, 30}, float64(30)},
		{[]int64{40, 10, 30, 20}, float64(25)},
		{[]int64{1, 2}, 1.5},
		{nil, notShown{Status: "not_shown", Reason: NoData}},
	}
	for _, c := range cases {
		if got := median(c.seconds); got != c.want {
			t.Errorf("median of %v is %#v, want %#v", c.seconds, got, c.want)
		}
	}
}

func TestTaskWhoseStateIsNotKnownIsOnlyInTheMissingList(t *testing.T) {
	odd := task(1, "merged", known("2026-01-02T00:00:00Z"), known("2026-01-03T00:00:00Z"), 1)
	odd.State = unknown
	a := analyze([]input.Task{odd}, start, "")
	if len(a.tasks) != 0 || len(a.exclusions) != 0 || len(a.leadTime.Tasks) != 0 {
		t.Fatalf("the task is in a list: %+v", a)
	}
	if len(a.missing) != 1 || a.missing[0].Field != "state" || a.missing[0].Reason != reasonUnknownValue {
		t.Fatalf("missing %+v, want one entry for the state", a.missing)
	}
}

func TestAddressOfATaskWhoseAddressIsNotKnown(t *testing.T) {
	odd := task(7, "open", known("2026-01-02T00:00:00Z"), absent, 0)
	odd.URL = unknown
	if got := refOf(odd).URL; got != "https://github.com/example/r/issues/7" {
		t.Errorf("the address is %q", got)
	}
	given := task(7, "open", known("2026-01-02T00:00:00Z"), absent, 0)
	given.URL = known("https://github.com/example/r/issues/7#issue-1")
	if got := refOf(given).URL; got != "https://github.com/example/r/issues/7#issue-1" {
		t.Errorf("an address that is given is changed to %q", got)
	}
}

// TestFrameWithTasksMatchesTheSchemaAndTheOrder writes the report of tasks that come in a bad order and holds that the
// lists are in the order of the specification, hold no null, and match the schema.
func TestFrameWithTasksMatchesTheSchemaAndTheOrder(t *testing.T) {
	c := conditions()
	c.Tasks = []input.Task{
		{Repository: "example/b", IssueNumber: 10, URL: known("https://github.com/example/b/issues/10"), State: known("open"), CreatedAt: unknown},
		{Repository: "example/b", IssueNumber: 9, URL: known("https://github.com/example/b/issues/9"), State: known("merged"), CreatedAt: unknown, MergedAt: unknown},
		task(2, "merged", known("2026-01-02T00:00:00Z"), known("2026-01-03T00:00:00Z"), 1),
		task(1, "closed_unmerged", known("2026-01-02T00:00:00Z"), known("2026-01-03T00:00:00Z"), 1),
		task(3, "merged", known("2025-12-02T00:00:00Z"), known("2026-01-03T00:00:00Z"), 1),
	}
	document, err := Frame(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(document); err != nil {
		t.Fatalf("the report does not match the schema: %v", err)
	}
	if err := CheckOrder(document); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(document), "null") {
		t.Error("the report holds a null")
	}
	var parsed struct {
		Tasks []struct {
			Ref struct {
				Repository  string `json:"repository"`
				IssueNumber int    `json:"issue_number"`
			} `json:"ref"`
		} `json:"tasks"`
		Missing []struct {
			Field string `json:"field"`
			Task  struct {
				IssueNumber int `json:"issue_number"`
			} `json:"task"`
		} `json:"missing"`
	}
	if err := json.Unmarshal(document, &parsed); err != nil {
		t.Fatal(err)
	}
	// The repository comes first, then the issue number as a number: issue 9 is before issue 10.
	var order []string
	for _, task := range parsed.Tasks {
		order = append(order, fmt.Sprintf("%s#%d", task.Ref.Repository, task.Ref.IssueNumber))
	}
	if got := strings.Join(order, " "); got != "example/b#9 example/b#10 example/r#1 example/r#2" {
		t.Errorf("the tasks are in the order %s", got)
	}
	var fields []string
	for _, m := range parsed.Missing {
		fields = append(fields, m.Field)
	}
	if got := strings.Join(fields, " "); got != "created_at merge merged_at created_at" {
		t.Errorf("the missing values are in the order %s", got)
	}
}

func TestFrameWithNoTaskToReadGivesNoLeadTimeTable(t *testing.T) {
	c := conditions()
	c.Tasks = []input.Task{task(1, "merged", known("2025-12-01T00:00:00Z"), known("2025-12-02T00:00:00Z"), 1)} // outside the period
	document, err := Frame(c)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Tables struct {
			LeadTime struct {
				Status string `json:"status"`
				Reason string `json:"reason"`
				Gaps   gaps   `json:"gaps"`
			} `json:"lead_time"`
		} `json:"tables"`
		Exclusions []any `json:"exclusions"`
	}
	if err := json.Unmarshal(document, &parsed); err != nil {
		t.Fatal(err)
	}
	if l := parsed.Tables.LeadTime; l.Status != "not_shown" || l.Reason != "no_data" || l.Gaps.Excluded != 1 {
		t.Errorf("the lead time table is %+v, want not shown with no_data and 1 excluded", l)
	}
	if len(parsed.Exclusions) != 1 {
		t.Errorf("%d exclusions", len(parsed.Exclusions))
	}
}
