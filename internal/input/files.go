package input

import (
	"regexp"
	"slices"
	"strings"

	"github.com/shun2580/factory-lens/internal/timeutil"
)

// taskIndex gives, for each task of the measurement ("repository#issue_number"), the ids of its events.
type taskIndex map[string]map[string]bool

var digest = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (c checker) measurement(document any, loaded *Loaded) (taskIndex, error) {
	top, err := c.object(document, "")
	if err != nil {
		return nil, err
	}
	if loaded.MeasurementVersion, err = c.version(top); err != nil {
		return nil, err
	}
	if loaded.CountingRulesVersion, err = c.text(top, "", "counting_rules_version", true); err != nil {
		return nil, err
	}
	if _, err = c.text(top, "", "factory_commit", true); err != nil {
		return nil, err
	}
	tools, err := c.get(top, "", "tool_digests")
	if err != nil {
		return nil, err
	}
	toolObject, err := c.object(tools, "tool_digests")
	if err != nil {
		return nil, err
	}
	for _, name := range sortedKeys(toolObject) {
		text, err := c.text(toolObject, "tool_digests", name, true)
		if err != nil {
			return nil, err
		}
		if !unknown(text) && !digest.MatchString(text) {
			return nil, c.refuse(join("tool_digests", name), "must be a sha256 in 64 lower-case hexadecimal digits")
		}
	}
	tasks, err := c.list(top, "", "tasks")
	if err != nil {
		return nil, err
	}
	index := taskIndex{}
	err = c.each(tasks, "tasks", func(task map[string]any, where string) error {
		read, err := c.task(task, where, index)
		if err != nil {
			return err
		}
		loaded.Tasks = append(loaded.Tasks, read)
		return nil
	})
	return index, err
}

func (c checker) task(task map[string]any, where string, index taskIndex) (Task, error) {
	var read Task
	repository, err := c.text(task, where, "repository", false)
	if err != nil {
		return read, err
	}
	number, err := c.whole(task, where, "issue_number")
	if err != nil {
		return read, err
	}
	if err := c.address(task, where); err != nil {
		return read, err
	}
	key := repository + "#" + itoa(number)
	if _, twice := index[key]; twice {
		return read, c.refuse(where, "the task %s is given twice", key)
	}
	events := map[string]bool{}
	index[key] = events
	read.Repository, read.IssueNumber, read.URL = repository, number, readValue(task, "url")

	labels, err := c.list(task, where, "labels")
	if err != nil {
		return read, err
	}
	for i, label := range labels {
		text, ok := label.(string)
		if !ok || text == "" {
			return read, c.refuse(at(join(where, "labels"), i), "must be a non-empty text")
		}
		read.Labels = append(read.Labels, text)
	}
	if err := c.time(task, where, "created_at", true); err != nil {
		return read, err
	}
	// A state that is not known is read: the task is then neither required to have a merge time nor a closing time. The
	// report counts the state as a missing value and puts the task in no table.
	state, err := c.enum(task, where, "state", true, "merged", "closed_unmerged", "open")
	if err != nil {
		return read, err
	}
	// The two times are checked in this order, so that a task with both of them broken is refused with the same line every time.
	for _, field := range []struct {
		name     string
		required bool
	}{{"merged_at", state == "merged"}, {"closed_at", state == "closed_unmerged"}} {
		if _, present := task[field.name]; present || field.required {
			if err := c.time(task, where, field.name, true); err != nil {
				return read, err
			}
		}
	}
	read.State, read.CreatedAt = readValue(task, "state"), readValue(task, "created_at")
	read.MergedAt, read.ClosedAt = readValue(task, "merged_at"), readValue(task, "closed_at")
	// A merge or a closing that is before the creation of the issue cannot be a lead time, and no value of the task
	// could be trusted with it, so the input is refused.
	for _, name := range []string{"merged_at", "closed_at"} {
		later, earlier := readValue(task, name), read.CreatedAt
		if later.Known() && earlier.Known() && later.Text < earlier.Text {
			return read, c.refuse(join(where, name), "is earlier than created_at")
		}
	}

	pulls, err := c.list(task, where, "pull_requests")
	if err != nil {
		return read, err
	}
	if err := c.each(pulls, join(where, "pull_requests"), func(pull map[string]any, where string) error {
		if err := c.pullRequest(pull, where); err != nil {
			return err
		}
		read.Pulls = append(read.Pulls, readPullRequest(pull))
		return nil
	}); err != nil {
		return read, err
	}
	read.PullRequests = len(pulls)

	intervention := func(offGitHub bool) func(map[string]any, string) error {
		return func(e map[string]any, w string) error {
			if err := c.event(e, w, events, "kind"); err != nil {
				return err
			}
			read.Interventions = append(read.Interventions, Intervention{
				EventID: e["event_id"].(string), Kind: readValue(e, "kind"), Time: readValue(e, "time"), OffGitHub: offGitHub})
			return nil
		}
	}
	kinds := []struct {
		name  string
		check func(map[string]any, string) error
	}{
		{"human_interventions", intervention(false)},
		{"off_github_interventions", intervention(true)},
		{"ai_reviews", func(e map[string]any, w string) error {
			if err := c.event(e, w, events, "verdict"); err != nil {
				return err
			}
			read.Reviews = append(read.Reviews, Review{EventID: e["event_id"].(string), Verdict: readValue(e, "verdict"), Time: readValue(e, "time")})
			return nil
		}},
		{"ci_runs", func(e map[string]any, w string) error {
			if err := c.event(e, w, events, "ci"); err != nil {
				return err
			}
			read.CIRuns = append(read.CIRuns, CIRun{EventID: e["event_id"].(string), Check: readValue(e, "check"), Commit: readValue(e, "commit"),
				Role: readValue(e, "role"), Result: readValue(e, "result"), Time: readValue(e, "time")})
			return nil
		}},
	}
	for _, kind := range kinds {
		items, err := c.list(task, where, kind.name)
		if err != nil {
			return read, err
		}
		if err := c.each(items, join(where, kind.name), kind.check); err != nil {
			return read, err
		}
	}
	return read, nil
}

func (c checker) pullRequest(pull map[string]any, where string) error {
	if err := c.wholeOrUnknown(pull, where, "number"); err != nil {
		return err
	}
	state, err := c.enum(pull, where, "state", true, "merged", "open", "closed")
	if err != nil {
		return err
	}
	if state != "merged" {
		return nil
	}
	if _, err := c.enum(pull, where, "merge_method", true, "auto", "human"); err != nil {
		return err
	}
	categories, err := c.list(pull, where, "categories")
	if err != nil {
		return err
	}
	// A pull request has exactly one category, or one of the two marks (the section on the method of a merge). The one
	// category may be "?" or "不明": the measurement script could not tell it, and it is read as a missing value (the section
	// on the inputs). An empty text is no category and stops the run, as no category and two categories do.
	if len(categories) != 1 {
		return c.refuse(join(where, "categories"), "a pull request must have exactly one category, and this one has %d", len(categories))
	}
	if text, ok := categories[0].(string); !ok || text == "" {
		return c.refuse(at(join(where, "categories"), 0), "must be a non-empty text")
	}
	if _, err := c.text(pull, where, "rules_commit", true); err != nil {
		return err
	}
	fixes, err := c.list(pull, where, "post_merge_fixes")
	if err != nil {
		return err
	}
	return c.each(fixes, join(where, "post_merge_fixes"), func(fix map[string]any, where string) error {
		if _, err := c.enum(fix, where, "source", true, "revert", "fix_task"); err != nil {
			return err
		}
		if err := c.time(fix, where, "started_at", true); err != nil {
			return err
		}
		return c.address(fix, where)
	})
}

// readPullRequest reads a pull request that the checks have passed.
func readPullRequest(pull map[string]any) PullRequest {
	read := PullRequest{State: readValue(pull, "state")}
	if read.State.Text != "merged" {
		return read
	}
	read.Method, read.RulesCommit = readValue(pull, "merge_method"), readValue(pull, "rules_commit")
	// The checks have passed: there is exactly one category, a non-empty text, and each fix is an object. A category is a
	// name, so it is not turned into a time as readValue would turn a text that reads as one.
	name := pull["categories"].([]any)[0].(string)
	read.Category = Value{Present: true, Text: name}
	if unknown(name) {
		read.Category = Value{Present: true, Unknown: true}
	}
	for _, item := range pull["post_merge_fixes"].([]any) {
		fix := item.(map[string]any)
		read.Fixes = append(read.Fixes, Fix{Source: readValue(fix, "source"), StartedAt: readValue(fix, "started_at"), URL: readValue(fix, "url")})
	}
	return read
}

// address reads the url of a task or of a fix: an address on GitHub, or a value that is not known.
func (c checker) address(object map[string]any, where string) error {
	url, err := c.text(object, where, "url", true)
	if err != nil {
		return err
	}
	if !unknown(url) && !strings.HasPrefix(url, "https://github.com/") {
		return c.refuse(join(where, "url"), "must start with https://github.com/")
	}
	return nil
}

// event checks one record of a kind of event. The id names the event for the ledger, so it cannot be unknown.
func (c checker) event(event map[string]any, where string, ids map[string]bool, kind string) error {
	id, err := c.text(event, where, "event_id", false)
	if err != nil {
		return err
	}
	if ids[id] {
		return c.refuse(join(where, "event_id"), "the event id %q is used twice in the task", id)
	}
	ids[id] = true
	if err := c.time(event, where, "time", true); err != nil {
		return err
	}
	switch kind {
	case "verdict":
		_, err = c.enum(event, where, "verdict", true, "pass", "rejection", "cannot_decide")
	case "ci":
		for _, name := range []string{"check", "commit"} {
			if _, err = c.text(event, where, name, true); err != nil {
				return err
			}
		}
		if _, err = c.enum(event, where, "role", true, "ci", "ai_review", "ci_verification"); err != nil {
			return err
		}
		_, err = c.enum(event, where, "result", true, "success", "failure")
	default:
		_, err = c.text(event, where, kind, true)
	}
	return err
}

// ledgerEntry is one line of the manual classification ledger.
type ledgerEntry struct {
	where, task, event, stage string
}

var causeStages = []string{"task_description", "ai_review", "ci", "agent_implementation"}

func (c checker) ledger(document any, loaded *Loaded) ([]ledgerEntry, error) {
	top, err := c.object(document, "")
	if err != nil {
		return nil, err
	}
	if loaded.LedgerVersion, err = c.version(top); err != nil {
		return nil, err
	}
	items, err := c.list(top, "", "entries")
	if err != nil {
		return nil, err
	}
	var entries []ledgerEntry
	err = c.each(items, "entries", func(entry map[string]any, where string) error {
		value, err := c.get(entry, where, "task")
		if err != nil {
			return err
		}
		task, err := c.taskText(value, join(where, "task"))
		if err != nil {
			return err
		}
		event, err := c.text(entry, where, "event_id", false)
		if err != nil {
			return err
		}
		stage, err := c.enum(entry, where, "cause_stage", false, causeStages...)
		if err != nil {
			return err
		}
		if note, present := entry["note"]; present {
			if _, ok := note.(string); !ok {
				return c.refuse(join(where, "note"), "must be a text")
			}
		}
		entries = append(entries, ledgerEntry{where: where, task: task, event: event, stage: stage})
		return nil
	})
	return entries, err
}

// escalationTasks gives, for each escalation record, the tasks it names. A record from before the field existed has
// none, and is nil here.
type escalationTasks map[string][]string

func (c checker) escalations(document any, loaded *Loaded) (escalationTasks, error) {
	top, err := c.object(document, "")
	if err != nil {
		return nil, err
	}
	if loaded.EscalationsVersion, err = c.version(top); err != nil {
		return nil, err
	}
	items, err := c.list(top, "", "records")
	if err != nil {
		return nil, err
	}
	records := escalationTasks{}
	err = c.each(items, "records", func(record map[string]any, where string) error {
		id, err := c.text(record, where, "record_id", false)
		if err != nil {
			return err
		}
		if _, twice := records[id]; twice {
			return c.refuse(join(where, "record_id"), "the record id %q is used twice", id)
		}
		if err := c.time(record, where, "time", true); err != nil {
			return err
		}
		// The stage and the tasks are not required: the records from before these fields existed have neither, and
		// the report counts their values as missing (the section on constraints).
		if _, present := record["stage"]; present {
			if _, err := c.enum(record, where, "stage", true, append(causeStages[:len(causeStages):len(causeStages)], "other")...); err != nil {
				return err
			}
		}
		records[id] = nil
		read := Escalation{ID: id, Time: readValue(record, "time"), Stage: readValue(record, "stage")}
		defer func() { loaded.Escalations = append(loaded.Escalations, read) }()
		if value, present := record["tasks"]; present {
			tasks, ok := value.([]any)
			if !ok || len(tasks) == 0 {
				return c.refuse(join(where, "tasks"), "must be a list of one task or more")
			}
			for i, task := range tasks {
				text, err := c.taskText(task, at(join(where, "tasks"), i))
				if err != nil {
					return err
				}
				records[id] = append(records[id], text)
				read.Tasks = append(read.Tasks, text)
			}
		}
		return nil
	})
	return records, err
}

func (c checker) improvements(document any, loaded *Loaded) error {
	top, err := c.object(document, "")
	if err != nil {
		return err
	}
	if loaded.ImprovementsVersion, err = c.version(top); err != nil {
		return err
	}
	items, err := c.list(top, "", "improvements")
	if err != nil {
		return err
	}
	seen := map[string]int{}
	return c.each(items, "improvements", func(improvement map[string]any, where string) error {
		id, err := c.text(improvement, where, "id", false)
		if err != nil {
			return err
		}
		if first, twice := seen[id]; twice {
			return c.refuse(join(where, "id"), "the improvement id %s is already used at improvements[%d]", id, first)
		}
		seen[id] = len(seen)
		stage, err := c.enum(improvement, where, "target_stage", false, causeStages...)
		if err != nil {
			return err
		}
		// effective_at and its basis must be written, and may be empty: then the report uses the time of the last
		// commit that carries the improvement id, and marks it (the definition of the substitute time).
		for _, name := range []string{"effective_at", "basis"} {
			value, err := c.get(improvement, where, name)
			if err != nil {
				return err
			}
			if _, ok := value.(string); !ok {
				return c.refuse(join(where, name), "must be a text, which may be empty")
			}
		}
		read := Improvement{ID: id, TargetStage: stage, Source: SourceNone}
		if text := improvement["effective_at"].(string); text != "" {
			utc, err := timeutil.UTC(text)
			if err != nil {
				return c.refuse(join(where, "effective_at"), "%v", err)
			}
			// A time with no basis is not used: the last commit with the trailer of the improvement stands in (standIns).
			if basis := strings.TrimSpace(improvement["basis"].(string)); basis != "" && !unknown(basis) {
				read.Time, read.Source = utc, SourceRecorded
			}
		}
		loaded.Improvements = append(loaded.Improvements, read)
		return nil
	})
}

// references checks the third item of the input checks: what the ledger names must be in the measurement.
func (c checker) references(entries []ledgerEntry, index taskIndex, records escalationTasks) error {
	for _, entry := range entries {
		events, found := index[entry.task]
		if !found {
			return c.refuse(join(entry.where, "task"), "the task %s is not in the measurement", entry.task)
		}
		if events[entry.event] {
			continue
		}
		tasks, isRecord := records[entry.event]
		if !isRecord {
			return c.refuse(join(entry.where, "event_id"), "the event %s is not an event of %s in the measurement, nor an escalation record", entry.event, entry.task)
		}
		if tasks != nil && !contains(tasks, entry.task) {
			return c.refuse(join(entry.where, "event_id"), "the escalation record %s does not name the task %s", entry.event, entry.task)
		}
	}
	return nil
}

// recordIDs refuses an escalation record whose id is also the id of an event: the ledger names both by their id, so it could
// not tell them apart. A record that names tasks is held to the events of those tasks, and one that names none to the events
// of every task.
func (c checker) recordIDs(index taskIndex, records []Escalation) error {
	for i, record := range records {
		tasks := record.Tasks
		if tasks == nil {
			tasks = sortedIndex(index)
		}
		for _, task := range tasks {
			if index[task][record.ID] {
				return c.refuse(join(at("records", i), "record_id"), "the record id %s is also the id of an event of %s", record.ID, task)
			}
		}
	}
	return nil
}

// oneStage refuses a ledger that gives one event two cause stages: an event of a task, or an escalation record that names no
// task, whatever task the entries name. An entry that is written twice with the same stage is read.
func (c checker) oneStage(entries []ledgerEntry, records escalationTasks) error {
	stages := map[string]ledgerEntry{}
	for _, entry := range entries {
		key := entry.task + " " + entry.event
		if tasks, isRecord := records[entry.event]; isRecord && tasks == nil {
			key = entry.event
		}
		first, seen := stages[key]
		if !seen {
			stages[key] = entry
			continue
		}
		if first.stage != entry.stage {
			return c.refuse(join(entry.where, "cause_stage"), "the event %s already has the cause stage %s at %s", entry.event, first.stage, first.where)
		}
	}
	return nil
}

func sortedIndex(index taskIndex) []string {
	tasks := make([]string, 0, len(index))
	for task := range index {
		tasks = append(tasks, task)
	}
	slices.Sort(tasks)
	return tasks
}
