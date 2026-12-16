package report

import (
	"cmp"
	"maps"
	"slices"
)

// The reasons of a share or a table that is not given.
const (
	reasonNoEvents              = "no_events"
	reasonUnclassifiedOverLimit = "unclassified_over_threshold"
)

var (
	causeStages = []string{"task_description", "ai_review", "ci", "agent_implementation"}

	causeColumnNames    = []string{typeReviewRejection, typeCIFailure, typeEscalation, typeExceptionIntervention}
	detectedColumnNames = []string{typeReviewRejection, typeCIFailure, typeEscalation}
)

type shareCell struct {
	Count int `json:"count"`
	Share any `json:"share"`
}

type causeColumns struct {
	ReviewRejection       shareCell `json:"review_rejection"`
	CIFailure             shareCell `json:"ci_failure"`
	Escalation            shareCell `json:"escalation"`
	ExceptionIntervention shareCell `json:"exception_intervention"`
}

type detectedColumns struct {
	ReviewRejection shareCell `json:"review_rejection"`
	CIFailure       shareCell `json:"ci_failure"`
	Escalation      shareCell `json:"escalation"`
}

type stageRow struct {
	Cause    causeColumns    `json:"cause"`
	Detected detectedColumns `json:"detected"`
}

type otherRow struct {
	Detected detectedColumns `json:"detected"`
}

type stageRows struct {
	TaskDescription     stageRow `json:"task_description"`
	AIReview            stageRow `json:"ai_review"`
	CI                  stageRow `json:"ci"`
	AgentImplementation stageRow `json:"agent_implementation"`
	Other               otherRow `json:"other"`
}

type escalationCounts struct {
	CountedPerTask int `json:"counted_per_task"`
	Records        int `json:"records"`
}

type stagesTable struct {
	Status      string           `json:"status"`
	Gaps        gaps             `json:"gaps"`
	Rows        stageRows        `json:"rows"`
	Escalations escalationCounts `json:"escalations"`
}

type crossCell struct {
	CauseStage    string `json:"cause_stage"`
	DetectedStage string `json:"detected_stage"`
	Count         int    `json:"count"`
}

type crossTable struct {
	Status string      `json:"status"`
	Gaps   gaps        `json:"gaps"`
	Cells  []crossCell `json:"cells"`
}

type byCauseStage struct {
	TaskDescription     shareCell `json:"task_description"`
	AIReview            shareCell `json:"ai_review"`
	CI                  shareCell `json:"ci"`
	AgentImplementation shareCell `json:"agent_implementation"`
}

type cannotDecideTable struct {
	Status       string       `json:"status"`
	Gaps         gaps         `json:"gaps"`
	Count        int          `json:"count"`
	ByCauseStage byCauseStage `json:"by_cause_stage"`
}

type kindCount struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

type kindsTable struct {
	Status    string      `json:"status"`
	Gaps      gaps        `json:"gaps"`
	Routine   []kindCount `json:"routine"`
	Exception []kindCount `json:"exception"`
}

type repositoryCount struct {
	Repository string `json:"repository"`
	Count      int    `json:"count"`
}

type rerunTable struct {
	Status       string            `json:"status"`
	Gaps         gaps              `json:"gaps"`
	ByRepository []repositoryCount `json:"by_repository"`
}

// overThreshold says whether the share of the events with no cause stage is above the threshold.
func (a analysis) overThreshold(threshold float64) bool {
	return a.needing > 0 && float64(a.unclassified)/float64(a.needing) > threshold
}

func (a analysis) classification(threshold float64) classification {
	c := classification{NeedingClassification: a.needing, Unclassified: a.unclassified, OverThreshold: a.overThreshold(threshold)}
	c.UnclassifiedRatio = notShown{Status: "not_shown", Reason: reasonNoEvents}
	if a.needing > 0 {
		c.UnclassifiedRatio = float64(a.unclassified) / float64(a.needing)
	}
	return c
}

// hasData says whether there is anything that a table of events can be made of: a task that is read, or an event of a record
// that names no task.
func (a analysis) hasData() bool { return len(a.tasks) > 0 || len(a.events) > 0 }

// shares turns the counts of one column into cells: the share of a count in the total of its column.
func shares(counts []int, over bool) []shareCell {
	total := 0
	for _, n := range counts {
		total += n
	}
	cells := make([]shareCell, len(counts))
	for i, n := range counts {
		cells[i] = shareCell{Count: n}
		switch {
		case over:
			cells[i].Share = notShown{Status: "not_shown", Reason: reasonUnclassifiedOverLimit}
		case total == 0:
			cells[i].Share = notShown{Status: "not_shown", Reason: reasonNoEvents}
		default:
			cells[i].Share = float64(n) / float64(total)
		}
	}
	return cells
}

func (a analysis) stagesTable(over bool) any {
	if !a.hasData() {
		return a.notShown("stages")
	}
	detectedStages := append(slices.Clone(causeStages), "other")
	column := func(stages []string, name string, stageOf func(event) string) []shareCell {
		counts := make([]int, len(stages))
		for _, e := range a.events {
			if e.Type != name {
				continue
			}
			if i := slices.Index(stages, stageOf(e)); i >= 0 {
				counts[i]++
			}
		}
		return shares(counts, over)
	}
	// Only the events that need a cause stage are in the columns of the causes: a CI failure of a task with no other
	// classified event is not, even when the ledger gives it a stage.
	cause := map[string][]shareCell{}
	for _, name := range causeColumnNames {
		cause[name] = column(causeStages, name, func(e event) string {
			if !e.needs {
				return ""
			}
			return e.cause()
		})
	}
	detected := map[string][]shareCell{}
	for _, name := range detectedColumnNames {
		detected[name] = column(detectedStages, name, event.detected)
	}
	row := func(i int) stageRow {
		return stageRow{Cause: causeColumns{cause[typeReviewRejection][i], cause[typeCIFailure][i], cause[typeEscalation][i], cause[typeExceptionIntervention][i]},
			Detected: detectedColumns{detected[typeReviewRejection][i], detected[typeCIFailure][i], detected[typeEscalation][i]}}
	}
	t := stagesTable{Status: "shown", Gaps: a.gapsOf("stages"), Rows: stageRows{TaskDescription: row(0), AIReview: row(1), CI: row(2), AgentImplementation: row(3),
		Other: otherRow{Detected: detectedColumns{detected[typeReviewRejection][4], detected[typeCIFailure][4], detected[typeEscalation][4]}}}}
	records := map[string]bool{}
	for _, e := range a.events {
		if e.Type == typeEscalation {
			t.Escalations.CountedPerTask++
			records[e.RecordID] = true
		}
	}
	t.Escalations.Records = len(records)
	return t
}

func (a analysis) crossTable() any {
	if !a.hasData() {
		return a.notShown("cause_by_detected")
	}
	counts := map[[2]string]int{}
	for _, e := range a.events {
		// A review that could not decide is not a rejection: it has its own table and is not crossed.
		if e.Type == typeReviewCannotDecide || !e.needs || e.cause() == "" || e.detected() == "" {
			continue
		}
		counts[[2]string{e.cause(), e.detected()}]++
	}
	cells := []crossCell{}
	for _, cause := range causeStages {
		for _, detected := range append(slices.Clone(causeStages), "other") {
			if n := counts[[2]string{cause, detected}]; n > 0 {
				cells = append(cells, crossCell{cause, detected, n})
			}
		}
	}
	return crossTable{Status: "shown", Gaps: a.gapsOf("cause_by_detected"), Cells: cells}
}

func (a analysis) cannotDecideTable(over bool) any {
	if !a.hasData() {
		return a.notShown("review_cannot_decide")
	}
	total := 0
	counts := make([]int, len(causeStages))
	for _, e := range a.events {
		if e.Type != typeReviewCannotDecide {
			continue
		}
		total++
		if i := slices.Index(causeStages, e.cause()); i >= 0 {
			counts[i]++
		}
	}
	c := shares(counts, over)
	return cannotDecideTable{Status: "shown", Gaps: a.gapsOf("review_cannot_decide"), Count: total, ByCauseStage: byCauseStage{c[0], c[1], c[2], c[3]}}
}

func kindCounts(events []event, kindOfEvent string) []kindCount {
	counts := map[string]int{}
	for _, e := range events {
		if e.Type == kindOfEvent {
			counts[e.Kind]++
		}
	}
	list := []kindCount{}
	for _, kind := range slices.Sorted(maps.Keys(counts)) {
		list = append(list, kindCount{kind, counts[kind]})
	}
	return list
}

func (a analysis) kindsTable() any {
	if !a.hasData() {
		return a.notShown("intervention_kinds")
	}
	return kindsTable{Status: "shown", Gaps: a.gapsOf("intervention_kinds"),
		Routine: kindCounts(a.events, typeRoutineIntervention), Exception: kindCounts(a.events, typeExceptionIntervention)}
}

func (a analysis) rerunTable() any {
	if !a.hasData() {
		return a.notShown("ci_rerun_passes")
	}
	counts := map[string]int{}
	for _, e := range a.events {
		if e.Type == typeCIRerunPass {
			counts[e.repository()]++
		}
	}
	list := []repositoryCount{}
	for _, repository := range slices.SortedFunc(maps.Keys(counts), cmp.Compare[string]) {
		list = append(list, repositoryCount{repository, counts[repository]})
	}
	return rerunTable{Status: "shown", Gaps: a.gapsOf("ci_rerun_passes"), ByRepository: list}
}
