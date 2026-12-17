package report

import (
	"cmp"
	"slices"
	"time"

	"github.com/shun2580/factory-lens/internal/input"
)

const (
	reasonNoBasis         = "no_basis"
	reasonNoEffectiveTime = "no_effective_time"

	// sourceImprovement and fieldEffectiveAt name the value of an improvement in the missing list.
	sourceImprovement = "improvement"
	fieldEffectiveAt  = "effective_at"
)

// The place of a task against the time of effect of an improvement.
type place int

const (
	placeNone     place = iota // the records cannot tell, or the task is not ended and was started after the time
	placeBefore                // started and ended before the time
	placeAfter                 // started at or after the time, and ended
	placeSpanning              // started before the time and not ended before it
)

// placeOf places a task by its start, as the specification says, and by its end: the merge, or the closing without a merge.
// The rule follows the one of the start of the measured period.
func placeOf(t input.Task, effective time.Time) place {
	created, ok := parseTime(t.CreatedAt)
	if !ok {
		return placeNone
	}
	var ended input.Value
	switch t.State.Text {
	case "merged":
		ended = t.MergedAt
	case "closed_unmerged":
		ended = t.ClosedAt
	}
	if !created.Before(effective) {
		// A task that is still open does not have all of its events yet.
		if ended.Present {
			return placeAfter
		}
		return placeNone
	}
	if t.State.Text == "open" {
		return placeSpanning
	}
	end, ok := parseTime(ended)
	switch {
	case !ok:
		return placeNone
	case end.Before(effective):
		return placeBefore
	}
	return placeSpanning
}

type side struct {
	N     int       `json:"n"`
	Tasks []taskRef `json:"tasks"`
}

type spanningTasks struct {
	Count int       `json:"count"`
	Tasks []taskRef `json:"tasks"`
}

type perTaskValue struct {
	Count   int     `json:"count"`
	PerTask float64 `json:"per_task"`
}

type causeValues struct {
	ReviewRejection       perTaskValue `json:"review_rejection"`
	CIFailure             perTaskValue `json:"ci_failure"`
	Escalation            perTaskValue `json:"escalation"`
	ExceptionIntervention perTaskValue `json:"exception_intervention"`
}

type detectedValues struct {
	ReviewRejection perTaskValue `json:"review_rejection"`
	CIFailure       perTaskValue `json:"ci_failure"`
	Escalation      perTaskValue `json:"escalation"`
}

type sideValues struct {
	Cause    causeValues    `json:"cause"`
	Detected detectedValues `json:"detected"`
}

type shownComparison struct {
	Status string     `json:"status"`
	Before sideValues `json:"before"`
	After  sideValues `json:"after"`
}

type improvementEntry struct {
	ImprovementID     string        `json:"improvement_id"`
	TargetStage       string        `json:"target_stage"`
	EffectiveAt       any           `json:"effective_at"`
	EffectiveAtSource string        `json:"effective_at_source"`
	Gaps              gaps          `json:"gaps"`
	Before            side          `json:"before"`
	After             side          `json:"after"`
	Spanning          spanningTasks `json:"spanning"`
	Comparison        any           `json:"comparison"`

	// The time of effect as comparisonOf read it, for the grouping of the improvements. Neither field is written.
	at    time.Time
	timed bool
}

type overlap struct {
	ImprovementIDs []string `json:"improvement_ids"`
}

type comparisonsTable struct {
	Status       string             `json:"status"`
	Gaps         gaps               `json:"gaps"`
	Improvements []improvementEntry `json:"improvements"`
	Overlapping  []overlap          `json:"overlapping"`
}

// countImprovements lists, for each improvement that has no time of effect, the value that is missing.
func (a *analysis) countImprovements(improvements []input.Improvement) {
	for _, improvement := range improvements {
		if improvement.Source != input.SourceNone {
			continue
		}
		a.missing = append(a.missing, missingEntry{Field: fieldEffectiveAt, Reason: reasonNoBasis,
			Task: missingValue{Status: "missing", Reason: reasonNoRecord}, EventID: improvement.ID, source: sourceImprovement})
	}
	a.sortMissing()
}

// valuesOf counts the events of the target stage of the tasks of one side, as cause and as detected stage, and divides each
// count by the number of the tasks. The counts are the ones of the table of the stages: only an event that needs a cause
// stage is in a column of causes.
func (a analysis) valuesOf(stage string, tasks map[string]bool) sideValues {
	cause, detected := map[string]int{}, map[string]int{}
	for _, e := range a.events {
		ref, ok := e.Task.(taskRef)
		if !ok || !tasks[taskKeyOf(ref.Repository, ref.IssueNumber)] {
			continue
		}
		if e.needs && e.cause() == stage {
			cause[e.Type]++
		}
		if e.detected() == stage {
			detected[e.Type]++
		}
	}
	value := func(counts map[string]int, kind string) perTaskValue {
		return perTaskValue{Count: counts[kind], PerTask: float64(counts[kind]) / float64(len(tasks))}
	}
	return sideValues{
		Cause: causeValues{value(cause, typeReviewRejection), value(cause, typeCIFailure), value(cause, typeEscalation),
			value(cause, typeExceptionIntervention)},
		Detected: detectedValues{value(detected, typeReviewRejection), value(detected, typeCIFailure), value(detected, typeEscalation)},
	}
}

// comparisonOf puts the two sides of one improvement side by side. The values are not given when there is no time to split
// the tasks at, when a side has fewer tasks than the threshold, or when too many events have no cause stage.
func (a analysis) comparisonOf(improvement input.Improvement, minTasks int, over bool) improvementEntry {
	entry := improvementEntry{ImprovementID: improvement.ID, TargetStage: improvement.TargetStage,
		EffectiveAtSource: improvement.Source, Gaps: a.gapsOf("comparisons"),
		Before: side{Tasks: []taskRef{}}, After: side{Tasks: []taskRef{}}, Spanning: spanningTasks{Tasks: []taskRef{}}}
	// The values of the other improvements are not read for this one.
	for _, m := range a.missing {
		if m.source == sourceImprovement && m.EventID != improvement.ID {
			entry.Gaps.Missing--
		}
	}
	effective, err := time.Parse(time.RFC3339, improvement.Time)
	if err != nil {
		entry.EffectiveAt = missingValue{Status: "missing", Reason: reasonNoBasis}
		entry.Comparison = notShown{Status: "not_shown", Reason: reasonNoEffectiveTime}
		return entry
	}
	entry.EffectiveAt, entry.at, entry.timed = improvement.Time, effective, true
	before, after := map[string]bool{}, map[string]bool{}
	for _, t := range a.read {
		ref, key := refOf(t), taskKeyOf(t.Repository, t.IssueNumber)
		switch placeOf(t, effective) {
		case placeBefore:
			entry.Before.Tasks, before[key] = append(entry.Before.Tasks, ref), true
		case placeAfter:
			entry.After.Tasks, after[key] = append(entry.After.Tasks, ref), true
		case placeSpanning:
			entry.Spanning.Tasks = append(entry.Spanning.Tasks, ref)
		}
	}
	for _, list := range [][]taskRef{entry.Before.Tasks, entry.After.Tasks, entry.Spanning.Tasks} {
		slices.SortFunc(list, func(x, y taskRef) int {
			return cmp.Or(cmp.Compare(x.Repository, y.Repository), cmp.Compare(x.IssueNumber, y.IssueNumber))
		})
	}
	entry.Before.N, entry.After.N, entry.Spanning.Count = len(entry.Before.Tasks), len(entry.After.Tasks), len(entry.Spanning.Tasks)
	switch {
	case min(entry.Before.N, entry.After.N) < minTasks:
		entry.Comparison = notShown{Status: "not_shown", Reason: reasonBelowThreshold}
	case over:
		entry.Comparison = notShown{Status: "not_shown", Reason: reasonUnclassifiedOverLimit}
	default:
		entry.Comparison = shownComparison{Status: "shown", Before: a.valuesOf(improvement.TargetStage, before),
			After: a.valuesOf(improvement.TargetStage, after)}
	}
	return entry
}

// overlapping groups the improvements whose effects cannot be told apart: two that follow each other, by their times of
// effect, with fewer tasks between them than a side of a comparison needs. A task is between them when it was started at or
// after the first and ended before the second. The entries are in the order of the times, those with no time last.
func (a analysis) overlapping(entries []improvementEntry, minTasks int) []overlap {
	groups, group := []overlap{}, []string{}
	var previous time.Time
	flush := func() {
		if len(group) > 1 {
			groups = append(groups, overlap{ImprovementIDs: group})
		}
		group = []string{}
	}
	for _, entry := range entries {
		if !entry.timed {
			continue
		}
		at := entry.at
		if len(group) > 0 {
			between := 0
			for _, t := range a.read {
				if placeOf(t, previous) == placeAfter && placeOf(t, at) == placeBefore {
					between++
				}
			}
			if between >= minTasks {
				flush()
			}
		}
		group, previous = append(group, entry.ImprovementID), at
	}
	flush()
	return groups
}

// comparisons gives, for each improvement record, the tasks before and after it. With no record there is nothing to compare.
func (a analysis) comparisons(improvements []input.Improvement, minTasks int, over bool) any {
	if len(improvements) == 0 {
		return a.notShown("comparisons")
	}
	table := comparisonsTable{Status: "shown", Gaps: a.gapsOf("comparisons"), Improvements: []improvementEntry{}}
	for _, improvement := range improvements {
		table.Improvements = append(table.Improvements, a.comparisonOf(improvement, minTasks, over))
	}
	// By the time of effect, those with none last, then by id.
	slices.SortStableFunc(table.Improvements, func(x, y improvementEntry) int {
		return cmp.Or(cmp.Compare(timeSortKey(x.EffectiveAt), timeSortKey(y.EffectiveAt)), cmp.Compare(x.ImprovementID, y.ImprovementID))
	})
	table.Overlapping = a.overlapping(table.Improvements, minTasks)
	return table
}
