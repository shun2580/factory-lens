package report

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/shun2580/factory-lens/internal/input"
)

// The words of the schema that this file writes.
const (
	reasonMultiplePullRequests = "multiple_pull_requests"
	reasonVerificationLabel    = "verification_label"
	reasonOutsidePeriod        = "outside_period"
	reasonSpansPeriodStart     = "spans_period_start"
	reasonUnknownValue         = "unknown_value"
)

type taskRef struct {
	Repository  string `json:"repository"`
	IssueNumber int64  `json:"issue_number"`
	URL         string `json:"url"`
}

// missingValue is the object that stands in the place of a value that the records do not give. It is never 0.
type missingValue struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

func unknownValue() missingValue { return missingValue{Status: "missing", Reason: reasonUnknownValue} }

type exclusion struct {
	Task   taskRef `json:"task"`
	Reason string  `json:"reason"`
}

type missingEntry struct {
	Field   string `json:"field"`
	Reason  string `json:"reason"`
	Task    any    `json:"task"` // the task, or a missing value for an escalation record that names none
	EventID string `json:"event_id,omitempty"`

	// source says what kind of record the value is of, so that a table counts in its gaps only the values that it reads.
	source string
}

type taskEntry struct {
	Ref       taskRef `json:"ref"`
	State     string  `json:"state"`
	CreatedAt any     `json:"created_at"`
	MergedAt  any     `json:"merged_at,omitempty"`
	ClosedAt  any     `json:"closed_at,omitempty"`
	Merge     *merge  `json:"merge,omitempty"`
}

type leadTimeTask struct {
	Task            taskRef `json:"task"`
	LeadTimeSeconds any     `json:"lead_time_seconds"`
}

type closedUnmerged struct {
	Count int       `json:"count"`
	Tasks []taskRef `json:"tasks"`
}

type leadTime struct {
	Status         string         `json:"status"`
	Gaps           gaps           `json:"gaps"`
	Tasks          []leadTimeTask `json:"tasks"`
	MedianSeconds  any            `json:"median_seconds"`
	ClosedUnmerged closedUnmerged `json:"closed_unmerged"`
}

// readsOf names, for each table, the values of the missing list that the table reads, as the kind of record and the field
// (the description of gaps in schema/report.schema.json). A table counts the entries of the list for these values, each
// entry once, in its gaps. A time of a CI run is read because it decides which run of a check on a commit is the last;
// "ci_mixed" is the time of a run of a check whose runs have different results, which a pass on a rerun reads too.
var readsOf = map[string][]string{
	"stages":               {"review.verdict", "escalation.detected_stage", "escalation.task", "ci_run.time", "ci_mixed.time"},
	"cause_by_detected":    {"review.verdict", "escalation.detected_stage", "ci_run.time", "ci_mixed.time"},
	"review_cannot_decide": {"review.verdict"},
	"lead_time":            {"task.created_at", "task.merged_at"},
	"ci_rerun_passes":      {"ci_mixed.time"},
	"post_merge_fixes":     {"task.merged_at", "fix.started_at"},
	"comparisons":          {"task.created_at", "task.merged_at", "escalation.detected_stage", "escalation.task", "improvement.effective_at"},
}

// classified names the tables whose gaps count the events that have no cause stage.
var classified = []string{"stages", "cause_by_detected", "review_cannot_decide", "comparisons"}

// analysis is what the report holds of the tasks of the measurement.
type analysis struct {
	exclusions []exclusion
	missing    []missingEntry
	tasks      []taskEntry
	leadTime   leadTime

	read         []input.Task // the tasks of the list of tasks, whose events are counted
	events       []event
	needing      int // the events that need a cause stage
	unclassified int // those of them that have none
}

func refOf(t input.Task) taskRef {
	url := t.URL.Text
	if !t.URL.Known() {
		// The schema has no missing form for the address of a task. The address of an issue on GitHub is made of the two
		// words that name the task.
		url = fmt.Sprintf("https://github.com/%s/issues/%d", t.Repository, t.IssueNumber)
	}
	return taskRef{Repository: t.Repository, IssueNumber: t.IssueNumber, URL: url}
}

func valueOrMissing(v input.Value) any {
	if v.Known() {
		return v.Text
	}
	return unknownValue()
}

func parseTime(v input.Value) (time.Time, bool) {
	if !v.Known() {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, v.Text)
	return t, err == nil
}

// periodReason says whether the period leaves a task out. A task that was started at or after the start of the period is
// in it. One that was started before the start is always left out: it is outside the period if it ended before the start,
// and it spans the start otherwise. The end only gives the reason. When the end is not known (the time that the state names
// is missing, or the state is not known), the task is still left out and spans the start, because it did not end before the
// start as far as the records show. When the time of the start of the task is not known the period cannot be judged, the
// task is not left out, and the missing time is in the missing list.
func periodReason(t input.Task, start time.Time) string {
	created, ok := parseTime(t.CreatedAt)
	if !ok || !created.Before(start) {
		return ""
	}
	var ended input.Value
	switch t.State.Text {
	case "merged":
		ended = t.MergedAt
	case "closed_unmerged":
		ended = t.ClosedAt
	default:
		return reasonSpansPeriodStart
	}
	if end, ok := parseTime(ended); ok && end.Before(start) {
		return reasonOutsidePeriod
	}
	return reasonSpansPeriodStart
}

// analyze leaves out the tasks that the specification leaves out and reads the rest. A task that is left out is in the
// exclusions with one reason. The period comes first, because a task that is not in the period is not a task of the
// measurement. The label of a task made to verify the factory comes next, for the same reason: such a task is not work of
// the measurement, whatever else holds of it. A task that is left out after that broke the premise of one pull request.
// verificationLabel is the name of that label, compared as it is written; when it is empty no task is left out for a label
// (the measurement holds no empty label).
func analyze(tasks []input.Task, start time.Time, verificationLabel string) analysis {
	var a analysis
	var seconds []int64
	for _, t := range tasks {
		ref := refOf(t)
		reason := periodReason(t, start)
		if reason == "" && slices.Contains(t.Labels, verificationLabel) {
			reason = reasonVerificationLabel
		}
		if reason == "" && t.PullRequests > 1 {
			reason = reasonMultiplePullRequests
		}
		if reason != "" {
			a.exclusions = append(a.exclusions, exclusion{Task: ref, Reason: reason})
			continue
		}
		note := func(field string, v input.Value) any {
			if !v.Known() {
				a.missing = append(a.missing, missingEntry{Field: field, Reason: reasonUnknownValue, Task: ref, source: "task"})
			}
			return valueOrMissing(v)
		}
		if !t.State.Known() {
			// The schema gives a task no state that is missing, so the task is in no list of tasks and in no table. Its
			// state is the one entry of the missing list.
			note("state", t.State)
			continue
		}
		entry := taskEntry{Ref: ref, State: t.State.Text, CreatedAt: note("created_at", t.CreatedAt)}
		switch t.State.Text {
		case "merged":
			entry.MergedAt = note("merged_at", t.MergedAt)
			lead := any(unknownValue())
			created, okCreated := parseTime(t.CreatedAt)
			merged, okMerged := parseTime(t.MergedAt)
			if okCreated && okMerged {
				s := int64(merged.Sub(created) / time.Second)
				seconds = append(seconds, s)
				lead = s
			}
			a.leadTime.Tasks = append(a.leadTime.Tasks, leadTimeTask{Task: ref, LeadTimeSeconds: lead})
		case "closed_unmerged":
			entry.ClosedAt = note("closed_at", t.ClosedAt)
			a.leadTime.ClosedUnmerged.Tasks = append(a.leadTime.ClosedUnmerged.Tasks, ref)
		}
		a.tasks = append(a.tasks, entry)
		a.read = append(a.read, t)
	}

	byTask := func(x, y taskRef) int {
		return cmp.Or(cmp.Compare(x.Repository, y.Repository), cmp.Compare(x.IssueNumber, y.IssueNumber))
	}
	slices.SortFunc(a.exclusions, func(x, y exclusion) int { return byTask(x.Task, y.Task) })
	a.sortMissing()
	slices.SortFunc(a.tasks, func(x, y taskEntry) int { return byTask(x.Ref, y.Ref) })
	slices.SortFunc(a.leadTime.Tasks, func(x, y leadTimeTask) int { return byTask(x.Task, y.Task) })
	slices.SortFunc(a.leadTime.ClosedUnmerged.Tasks, byTask)

	a.leadTime.ClosedUnmerged.Count = len(a.leadTime.ClosedUnmerged.Tasks)
	a.leadTime.MedianSeconds = median(seconds)
	return a
}

// taskSortKey orders tasks as CheckOrder does: by repository, then issue number, a missing task last.
func taskSortKey(task any) string {
	if ref, ok := task.(taskRef); ok {
		return fmt.Sprintf("0%s\x00%020d", ref.Repository, ref.IssueNumber)
	}
	return "1"
}

// timeSortKey orders a time before a value that is missing.
func timeSortKey(value any) string {
	if text, ok := value.(string); ok {
		return "0" + text
	}
	return "1"
}

// sortMissing puts the missing list in the order that the description of the list in report.schema.json names: task, then
// the time of the event of the entry, then event id, then field (see missingKeyOf, which holds a report to it).
func (a *analysis) sortMissing() {
	times := map[string]any{}
	for _, e := range a.events {
		times[taskSortKey(e.Task)+"\x00"+e.EventID] = e.Time
	}
	key := func(m missingEntry) string {
		when, named := "1", "1"
		if m.EventID != "" {
			when, named = timeSortKey(times[taskSortKey(m.Task)+"\x00"+m.EventID]), "0"+m.EventID
		}
		return taskSortKey(m.Task) + "\x00" + when + "\x00" + named + "\x00" + m.Field
	}
	slices.SortStableFunc(a.missing, func(x, y missingEntry) int { return cmp.Compare(key(x), key(y)) })
}

// median is the middle value of the lead times, or the mean of the two in the middle when there are an even number of them.
func median(seconds []int64) any {
	if len(seconds) == 0 {
		return notShown{Status: "not_shown", Reason: NoData}
	}
	slices.Sort(seconds)
	n := len(seconds)
	if n%2 == 1 {
		return float64(seconds[n/2])
	}
	return float64(seconds[n/2-1]+seconds[n/2]) / 2
}

// gapsOf counts what is missing, unclassified and excluded for one table. missing counts the entries of the missing list for
// the values that the table reads; unclassified counts the events with no cause stage for the tables that are made of the
// cause stages.
func (a analysis) gapsOf(table string) gaps {
	g := gaps{Excluded: len(a.exclusions)}
	if slices.Contains(classified, table) {
		g.Unclassified = a.unclassified
	}
	for _, entry := range a.missing {
		if slices.Contains(readsOf[table], entry.source+"."+entry.Field) {
			g.Missing++
		}
	}
	return g
}
