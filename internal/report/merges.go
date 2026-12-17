package report

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/shun2580/factory-lens/internal/input"
)

// The words of the schema for the merge of a task.
const (
	stateObserving = "observing"
	stateFixed     = "fixed"
	stateNotFixed  = "not_fixed"

	markOutOfCategory     = "out_of_category"
	markProductNotInRules = "product_not_in_rules"

	reasonNoRecord       = "no_record"
	reasonBelowThreshold = "n_below_threshold"
)

// observationPeriod is the time after a merge in which a fix is counted.
const observationPeriod = 30 * 24 * time.Hour

// markOfCategory gives the mark of the schema for the word of a category that is a mark. The measurement script writes
// outside_categories for a change that fits no category; the schema calls that mark out_of_category, and both words are
// read.
var markOfCategory = map[string]string{
	"outside_categories":  markOutOfCategory,
	markOutOfCategory:     markOutOfCategory,
	markProductNotInRules: markProductNotInRules,
}

// category is a category of the rules by name, or one of the two marks. One of the two members is set.
type category struct {
	Name string `json:"name,omitempty"`
	Mark string `json:"mark,omitempty"`
}

type mergeFix struct {
	Source    string `json:"source"`
	StartedAt any    `json:"started_at"`
	URL       string `json:"url"`
}

type postMerge struct {
	State any        `json:"state"` // observing, fixed or not_fixed, or a missing value
	Fixes []mergeFix `json:"fixes"`
}

type merge struct {
	Method      string    `json:"method"`
	Category    category  `json:"category"`
	RulesCommit any       `json:"rules_commit"`
	PostMerge   postMerge `json:"post_merge"`
}

type postMergeRow struct {
	Method    string   `json:"method"`
	Category  category `json:"category"`
	Merged    int      `json:"merged"`
	Observing int      `json:"observing"`
	N         int      `json:"n"`
	Fixed     int      `json:"fixed"`
	Ratio     any      `json:"ratio"`
}

type postMergeFixes struct {
	Status string         `json:"status"`
	Gaps   gaps           `json:"gaps"`
	Rows   []postMergeRow `json:"rows"`
}

func categoryOf(word string) category {
	if mark, ok := markOfCategory[word]; ok {
		return category{Mark: mark}
	}
	return category{Name: word}
}

// postMergeState says what became of a merge in the 30 days after it. A merge of fewer than 30 days ago is observing,
// whatever its fixes. After that it is fixed if a fix started from the merge to 30 days after it, both ends included;
// else it is not known when a fix has no start time, and not fixed when every fix has one. With no merge time nothing
// can be told.
func postMergeState(mergedAt input.Value, fixes []input.Fix, observed time.Time) any {
	merged, ok := parseTime(mergedAt)
	if !ok {
		return unknownValue()
	}
	if observed.Sub(merged) < observationPeriod {
		return stateObserving
	}
	unknownStart := false
	for _, fix := range fixes {
		started, ok := parseTime(fix.StartedAt)
		switch {
		case !ok:
			unknownStart = true
		case !started.Before(merged) && started.Sub(merged) <= observationPeriod:
			return stateFixed
		}
	}
	if unknownStart {
		return unknownValue()
	}
	return stateNotFixed
}

// mergeOf reads the merge of a merged task of the list of tasks. A task that is read has one pull request at the most.
// The merge is nil, and one value of the missing list says why, when there is no merged pull request to read or when the
// method or the category is not known: the schema has no missing form for either. The method is looked at first, and
// nothing else of the merge is read then: the measurement script cannot tell the category of a merge whose method it
// does not know.
func mergeOf(t input.Task, observed time.Time, note func(source, field, reason string)) *merge {
	if len(t.Pulls) == 0 || (t.Pulls[0].State.Known() && t.Pulls[0].State.Text != "merged") {
		note("merge", "merge", reasonNoRecord)
		return nil
	}
	pull := t.Pulls[0]
	if !pull.State.Known() {
		note("merge", "merge", reasonUnknownValue)
		return nil
	}
	if !pull.Method.Known() {
		note("merge", "merge_method", reasonUnknownValue)
		return nil
	}
	if !pull.Category.Known() {
		note("merge", "categories", reasonUnknownValue)
		return nil
	}
	if !pull.RulesCommit.Known() {
		note("merge", "rules_commit", reasonUnknownValue)
	}
	fixes := []mergeFix{}
	for _, fix := range pull.Fixes {
		if !fix.StartedAt.Known() {
			note("fix", "started_at", reasonUnknownValue)
		}
		// The schema has no missing form for the source and the address of a fix. A fix without one of them is counted
		// for the state and is not written in the list of fixes; the missing list holds the value.
		if !fix.Source.Known() {
			note("fix", "source", reasonUnknownValue)
		}
		if !fix.URL.Known() {
			note("fix", "url", reasonUnknownValue)
		}
		if fix.Source.Known() && fix.URL.Known() {
			fixes = append(fixes, mergeFix{Source: fix.Source.Text, StartedAt: valueOrMissing(fix.StartedAt), URL: fix.URL.Text})
		}
	}
	// By the time that the fix started, an unknown time last, then by the address: the same records in another order
	// give the same list.
	slices.SortStableFunc(fixes, func(x, y mergeFix) int {
		return cmp.Or(cmp.Compare(timeSortKey(x.StartedAt), timeSortKey(y.StartedAt)), cmp.Compare(x.URL, y.URL), cmp.Compare(x.Source, y.Source))
	})
	return &merge{Method: pull.Method.Text, Category: categoryOf(pull.Category.Text), RulesCommit: valueOrMissing(pull.RulesCommit),
		PostMerge: postMerge{State: postMergeState(t.MergedAt, pull.Fixes, observed), Fixes: fixes}}
}

// countMerges writes the merge of every merged task of the list of tasks and lists the values of a merge that the
// records do not give.
func (a *analysis) countMerges(observed time.Time) {
	read := map[[2]any]input.Task{}
	for _, t := range a.read {
		read[[2]any{t.Repository, t.IssueNumber}] = t
	}
	for i := range a.tasks {
		entry := &a.tasks[i]
		if entry.State != "merged" {
			continue
		}
		ref := entry.Ref
		entry.Merge = mergeOf(read[[2]any{ref.Repository, ref.IssueNumber}], observed, func(source, field, reason string) {
			a.missing = append(a.missing, missingEntry{Field: field, Reason: reason, Task: ref, source: source})
		})
	}
	a.sortMissing()
}

// postMergeTable counts the merged tasks by the method and the category of their merge. A task whose state after the
// merge is not known is in no row. The share is not given when the tasks of the denominator are fewer than the number
// that a side of a before and after comparison needs.
func (a analysis) postMergeTable(minTasks int) any {
	if len(a.tasks) == 0 {
		return a.notShown("post_merge_fixes")
	}
	type pair struct {
		method   string
		category category
	}
	counts := map[pair]*postMergeRow{}
	for _, t := range a.tasks {
		if t.Merge == nil {
			continue
		}
		state, ok := t.Merge.PostMerge.State.(string)
		if !ok {
			continue
		}
		key := pair{t.Merge.Method, t.Merge.Category}
		row := counts[key]
		if row == nil {
			row = &postMergeRow{Method: key.method, Category: key.category}
			counts[key] = row
		}
		row.Merged++
		switch state {
		case stateObserving:
			row.Observing++
		case stateFixed:
			row.Fixed++
		}
	}
	marks := []string{markOutOfCategory, markProductNotInRules}
	// The order of the schema: by method, then the categories that have names, then the marks.
	keys := slices.SortedFunc(maps.Keys(counts), func(x, y pair) int {
		rank := func(c category) int { return slices.Index(marks, c.Mark) }
		return cmp.Or(cmp.Compare(x.method, y.method), cmp.Compare(rank(x.category), rank(y.category)), cmp.Compare(x.category.Name, y.category.Name))
	})
	rows := []postMergeRow{}
	for _, key := range keys {
		row := counts[key]
		row.N = row.Merged - row.Observing
		row.Ratio = notShown{Status: "not_shown", Reason: reasonBelowThreshold}
		if row.N >= minTasks {
			row.Ratio = float64(row.Fixed) / float64(row.N)
		}
		rows = append(rows, *row)
	}
	return postMergeFixes{Status: "shown", Gaps: a.gapsOf("post_merge_fixes"), Rows: rows}
}
