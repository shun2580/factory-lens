package report

import (
	"cmp"
	"slices"
	"strconv"
	"time"

	"github.com/shun2580/factory-lens/internal/input"
)

// The types of an event and the words of the schema that this file writes.
const (
	typeReviewRejection       = "review_rejection"
	typeReviewCannotDecide    = "review_cannot_decide"
	typeCIFailure             = "ci_failure"
	typeCIRerunPass           = "ci_rerun_pass"
	typeEscalation            = "escalation"
	typeRoutineIntervention   = "routine_intervention"
	typeExceptionIntervention = "exception_intervention"

	reasonNoStageField               = "no_stage_field"
	reasonNoTaskField                = "no_task_field"
	reasonVerdictIndistinguishable   = "verdict_indistinguishable"
	reasonNoLedgerEntry              = "no_ledger_entry"
	reasonNothingElseClassifiedInRow = "no_rejection_cannot_decide_escalation_or_exception_in_task"

	// unknownKind is the word of an intervention whose kind the measurement does not give.
	unknownKind = "不明"
)

// routineKinds are the words that the measurement script writes for the approval of the task, the approval of the pull
// request and the merge. Only an intervention on GitHub can be one of them; every other intervention is an exception.
var routineKinds = []string{"approved", "approve", "merge"}

// status is the object of a value that is classified as not classified or as needing no class.
type status struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

// event is one counted event. The members that a type of event does not have are left out.
type event struct {
	EventID       string `json:"event_id"`
	Type          string `json:"type"`
	Task          any    `json:"task"`
	Time          any    `json:"time"`
	RecordID      string `json:"record_id,omitempty"`
	CauseStage    any    `json:"cause_stage,omitempty"`
	DetectedStage any    `json:"detected_stage,omitempty"`
	Kind          string `json:"kind,omitempty"`

	// needs says that the event is one of those that need a cause stage: it is counted in needing_classification.
	needs bool
}

// cause is the cause stage that the ledger gives, or "" when the event has none.
func (e event) cause() string {
	stage, _ := e.CauseStage.(string)
	return stage
}

// detected is the detected stage, or "" when it is missing or the event has none.
func (e event) detected() string {
	stage, _ := e.DetectedStage.(string)
	return stage
}

// repository is the repository of the task of the event.
func (e event) repository() string {
	ref, _ := e.Task.(taskRef)
	return ref.Repository
}

type counter struct {
	a      *analysis
	start  time.Time
	stages map[string]string // the stage of the ledger by the task and the event id
	noTask map[string]string // the stage of the ledger by the id of a record that names no task
	// triggered holds the tasks with a review rejection, a review that could not decide, an escalation or an exception
	// intervention: the CI failures of these tasks need a cause stage.
	triggered map[string]bool
}

func taskKeyOf(repository string, number int64) string {
	return repository + "#" + strconv.FormatInt(number, 10)
}

func (c *counter) note(source, field, reason string, task any, eventID string) {
	c.a.missing = append(c.a.missing, missingEntry{Field: field, Reason: reason, Task: task, EventID: eventID, source: source})
}

// timeOf writes the time of an event, and lists it as missing when the records do not give it.
func (c *counter) timeOf(source string, v input.Value, task any, eventID string) any {
	if !v.Known() {
		c.note(source, "time", reasonUnknownValue, task, eventID)
	}
	return valueOrMissing(v)
}

// causeOf is the stage of the ledger for an event of a task, or the mark that it has none.
func (c *counter) causeOf(task, eventID string) any {
	if stage, ok := c.stages[task+" "+eventID]; ok {
		return stage
	}
	return status{Status: "unclassified", Reason: reasonNoLedgerEntry}
}

// countEvents reads the events of the tasks that are not left out, and the escalation records, and writes the classification
// of them. It must follow analyze, which decides which tasks are read.
func (a *analysis) countEvents(ledger []input.LedgerEntry, records []input.Escalation, start time.Time) {
	c := &counter{a: a, start: start, stages: map[string]string{}, noTask: map[string]string{}, triggered: map[string]bool{}}
	read := map[string]taskRef{}
	for _, t := range a.read {
		read[taskKeyOf(t.Repository, t.IssueNumber)] = refOf(t)
	}
	withoutTask := map[string]bool{}
	for _, r := range records {
		if r.Tasks == nil {
			withoutTask[r.ID] = true
		}
	}
	for _, entry := range ledger {
		c.stages[entry.Task+" "+entry.EventID] = entry.CauseStage
		if withoutTask[entry.EventID] {
			c.noTask[entry.EventID] = entry.CauseStage
		}
	}
	for _, r := range records {
		c.escalation(r, read)
	}
	for _, t := range a.read {
		c.task(t)
	}
	for _, e := range a.events {
		if !e.needs {
			continue
		}
		a.needing++
		if _, ok := e.CauseStage.(status); ok {
			a.unclassified++
		}
	}
	slices.SortStableFunc(a.events, func(x, y event) int {
		return cmp.Or(cmp.Compare(taskSortKey(x.Task), taskSortKey(y.Task)), cmp.Compare(timeSortKey(x.Time), timeSortKey(y.Time)),
			cmp.Compare(x.EventID, y.EventID))
	})
	a.sortMissing()
}

// escalation gives one event for each task of the record that is read. A record with no task field gives one event with a
// missing task, unless its time is before the start of the period.
func (c *counter) escalation(r input.Escalation, read map[string]taskRef) {
	detected := func(task any) any {
		switch {
		case !r.Stage.Present:
			c.note("escalation", "detected_stage", reasonNoStageField, task, r.ID)
			return missingValue{Status: "missing", Reason: reasonNoStageField}
		case r.Stage.Unknown:
			c.note("escalation", "detected_stage", reasonUnknownValue, task, r.ID)
			return unknownValue()
		}
		return r.Stage.Text
	}
	add := func(task, cause any) {
		e := event{EventID: r.ID, Type: typeEscalation, Task: task, RecordID: r.ID, CauseStage: cause, needs: true}
		e.Time = c.timeOf("escalation", r.Time, task, r.ID)
		e.DetectedStage = detected(task)
		c.a.events = append(c.a.events, e)
	}
	if r.Tasks == nil {
		if at, ok := parseTime(r.Time); ok && at.Before(c.start) {
			return
		}
		task := missingValue{Status: "missing", Reason: reasonNoTaskField}
		c.note("escalation", "task", reasonNoTaskField, task, r.ID)
		var cause any = status{Status: "unclassified", Reason: reasonNoLedgerEntry}
		if stage, ok := c.noTask[r.ID]; ok {
			cause = stage
		}
		add(task, cause)
		return
	}
	seen := map[string]bool{}
	for _, key := range r.Tasks {
		ref, ok := read[key]
		if !ok || seen[key] {
			continue
		}
		seen[key] = true
		c.triggered[key] = true
		add(ref, c.causeOf(key, r.ID))
	}
}

func (c *counter) task(t input.Task) {
	key, ref := taskKeyOf(t.Repository, t.IssueNumber), refOf(t)
	for _, i := range t.Interventions {
		kind := i.Kind.Text
		if !i.Kind.Known() {
			kind = unknownKind
			c.note("intervention", "kind", reasonUnknownValue, ref, i.EventID)
		}
		e := event{EventID: i.EventID, Type: typeRoutineIntervention, Task: ref, Kind: kind}
		e.Time = c.timeOf("intervention", i.Time, ref, i.EventID)
		if i.OffGitHub || !slices.Contains(routineKinds, kind) {
			e.Type, e.CauseStage, e.needs = typeExceptionIntervention, c.causeOf(key, i.EventID), true
			c.triggered[key] = true
		}
		c.a.events = append(c.a.events, e)
	}
	for _, r := range t.Reviews {
		if !r.Verdict.Known() {
			// The round is a rejection or one that could not decide, and the records cannot say which: it is no event, and the
			// CI failures of the task still need a cause stage.
			c.note("review", "verdict", reasonVerdictIndistinguishable, ref, r.EventID)
			c.triggered[key] = true
			continue
		}
		var kind string
		switch r.Verdict.Text {
		case "rejection":
			kind = typeReviewRejection
		case "cannot_decide":
			kind = typeReviewCannotDecide
		default:
			continue
		}
		c.triggered[key] = true
		e := event{EventID: r.EventID, Type: kind, Task: ref, CauseStage: c.causeOf(key, r.EventID), DetectedStage: "ai_review", needs: true}
		e.Time = c.timeOf("review", r.Time, ref, r.EventID)
		c.a.events = append(c.a.events, e)
	}
	c.ciRuns(t, key, ref)
}

// ciRuns counts the runs of the checks whose role is ci. The runs of one check on one commit are one: its last result counts,
// and a success after a failure is a pass on a rerun.
func (c *counter) ciRuns(t input.Task, key string, ref taskRef) {
	var order []string
	groups := map[string][]input.CIRun{}
	for _, run := range t.CIRuns {
		if !run.Role.Known() {
			c.note("ci_run", "role", reasonUnknownValue, ref, run.EventID)
			continue
		}
		if run.Role.Text != "ci" {
			continue
		}
		for _, part := range []struct {
			name  string
			value input.Value
		}{{"check", run.Check}, {"commit", run.Commit}, {"result", run.Result}} {
			if !part.value.Known() {
				c.note("ci_run", part.name, reasonUnknownValue, ref, run.EventID)
			}
		}
		// A run whose check or commit is not known cannot be joined to another run, so it stands alone.
		group := "1" + run.EventID
		if run.Check.Known() && run.Commit.Known() {
			group = "0" + run.Commit.Text + "\x00" + run.Check.Text
		}
		if _, ok := groups[group]; !ok {
			order = append(order, group)
		}
		groups[group] = append(groups[group], run)
	}
	for _, group := range order {
		c.ciGroup(groups[group], key, ref)
	}
}

func (c *counter) ciGroup(runs []input.CIRun, key string, ref taskRef) {
	// open says that the order of the runs decides what is counted.
	open, timed := false, true
	for _, run := range runs {
		open = open || run.Result != runs[0].Result
		timed = timed && run.Time.Known()
	}
	for _, run := range runs {
		if !run.Time.Known() {
			source := "ci_run"
			if open {
				source = "ci_mixed"
			}
			c.note(source, "time", reasonUnknownValue, ref, run.EventID)
		}
	}
	if open && !timed {
		return
	}
	// The runs with no time come first, so the last is the latest run whose time is known; runs of one time keep the order of
	// the measurement. A time that is not known has no text, and a known time in UTC sorts as text.
	sorted := slices.Clone(runs)
	slices.SortStableFunc(sorted, func(x, y input.CIRun) int { return cmp.Compare(x.Time.Text, y.Time.Text) })
	last := sorted[len(sorted)-1]
	if !last.Result.Known() {
		return
	}
	e := event{EventID: last.EventID, Task: ref, Time: valueOrMissing(last.Time)}
	switch last.Result.Text {
	case "failure":
		e.Type, e.DetectedStage, e.needs = typeCIFailure, "ci", c.triggered[key]
		e.CauseStage = status{Status: "not_required", Reason: reasonNothingElseClassifiedInRow}
		if e.needs {
			e.CauseStage = status{Status: "unclassified", Reason: reasonNoLedgerEntry}
		}
		// The ledger names the run that counts, or an earlier run of the same check on the same commit.
		for i := len(sorted) - 1; i >= 0; i-- {
			if stage, ok := c.stages[key+" "+sorted[i].EventID]; ok {
				e.CauseStage = stage
				break
			}
		}
	default:
		if !slices.ContainsFunc(sorted, func(run input.CIRun) bool { return run.Result.Text == "failure" }) {
			return
		}
		e.Type = typeCIRerunPass
	}
	c.a.events = append(c.a.events, e)
}
