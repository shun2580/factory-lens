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

// Task is what the report reads of a task of the measurement: its name, its address, its state, its times and the number
// of its pull requests. The events of a task are read by the contracts that count them.
type Task struct {
	Repository   string
	IssueNumber  int64
	URL          Value
	State        Value // merged, closed_unmerged or open
	CreatedAt    Value
	MergedAt     Value
	ClosedAt     Value
	PullRequests int // every pull request of the task, whatever its state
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
