package input

import "github.com/shun2580/factory-lens/internal/timeutil"

// Value is one item of the measurement as it was written: not there, not known (the measurement script wrote "?" or
// "不明"), or a text. A time is held in UTC with "Z", the form of the JSON report.
type Value struct {
	Present, Unknown bool
	Text             string
}

// Known says that the item is there and gives a value.
func (v Value) Known() bool { return v.Present && !v.Unknown }

// Task is what the report reads of a task of the measurement: its name, its address, its labels, its state, its times,
// its pull requests and its events.
type Task struct {
	Repository   string
	IssueNumber  int64
	URL          Value
	Labels       []string // the names of the labels of the issue, as the measurement writes them
	State        Value    // merged, closed_unmerged or open
	CreatedAt    Value
	MergedAt     Value
	ClosedAt     Value
	PullRequests int // every pull request of the task, whatever its state
	Pulls        []PullRequest

	Interventions []Intervention // on GitHub first, then off GitHub, each in the order of the measurement
	Reviews       []Review
	CIRuns        []CIRun
}

// PullRequest is one pull request of a task. The method, the category, the commit of the rules and the fixes are read only
// of a pull request whose state is merged.
type PullRequest struct {
	State       Value // merged, open or closed
	Method      Value // auto or human
	Category    Value // the name that the measurement gives: a category of the rules, or one of the marks
	RulesCommit Value
	Fixes       []Fix // the reverts and the fix tasks that point at the pull request
}

// Fix is one revert or fix task that points at a merged pull request.
type Fix struct {
	Source    Value // revert or fix_task
	StartedAt Value
	URL       Value
}

// Intervention is one human intervention, on GitHub or off it.
type Intervention struct {
	EventID   string
	Kind      Value
	Time      Value
	OffGitHub bool
}

// Review is one round of the AI review.
type Review struct {
	EventID string
	Verdict Value // pass, rejection or cannot_decide
	Time    Value
}

// CIRun is one run of a required check.
type CIRun struct {
	EventID string
	Check   Value
	Commit  Value
	Role    Value // ci, ai_review or ci_verification
	Result  Value // success or failure
	Time    Value
}

// LedgerEntry is one line of the manual classification ledger: the cause stage of one event of one task.
type LedgerEntry struct {
	Task       string // repository#issue_number
	EventID    string // an event id of the measurement, or an escalation record id
	CauseStage string
}

// Escalation is one escalation record. Tasks is nil for a record from before the field existed, and Stage is not present for
// a record without the stage field.
type Escalation struct {
	ID    string
	Time  Value
	Stage Value
	Tasks []string
}

// The words for where the time of effect of an improvement comes from.
const (
	SourceRecorded   = "recorded"   // effective_at, which has a basis
	SourceSubstitute = "substitute" // the last commit of the factory history that has the trailer of the improvement
	SourceNone       = "none"       // there is neither
)

// Improvement is one improvement record. Time is the time that it took effect, in UTC, from where Source says; it is empty
// when Source is SourceNone.
type Improvement struct {
	ID, TargetStage, Time, Source string
}

// readValue reads an item that the checks have passed. A time is turned into UTC.
func readValue(object map[string]any, name string) Value {
	raw, present := object[name]
	if !present {
		return Value{}
	}
	text, _ := raw.(string)
	if unknown(text) {
		return Value{Present: true, Unknown: true}
	}
	if utc, err := timeutil.UTC(text); err == nil {
		text = utc
	}
	return Value{Present: true, Text: text}
}
