package input

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const fixtures = "../../testdata/inputs"

var files = []string{"measurement.json", "ledger.yaml", "escalations.yaml", "improvements.yaml"}

// copyInputs copies the made-up inputs into a directory of the test, where a test may break them. The directory is also a
// git repository with no commit, the factory history: one of the made-up improvements has no recorded time.
func copyInputs(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(fixtures, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// edit replaces text that occurs exactly once in a file, so that a test breaks one thing and knows which.
func edit(t *testing.T, dir, name, old, replacement string) {
	t.Helper()
	path := filepath.Join(dir, name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), old); n != 1 {
		t.Fatalf("%s holds %q %d times, not once", name, old, n)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, replacement, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func load(dir string) (*Loaded, error) {
	return Load(Paths{
		Measurement:    filepath.Join(dir, "measurement.json"),
		Ledger:         filepath.Join(dir, "ledger.yaml"),
		Escalations:    filepath.Join(dir, "escalations.yaml"),
		Improvements:   filepath.Join(dir, "improvements.yaml"),
		FactoryHistory: dir,
	})
}

// reason is the text of a refusal without the directory of the test.
func reason(t *testing.T, dir string, err error) string {
	t.Helper()
	var refusal *Refusal
	if !errors.As(err, &refusal) {
		t.Fatalf("the error is not a refusal: %v", err)
	}
	return strings.ReplaceAll(refusal.Error(), filepath.Clean(dir)+string(filepath.Separator), "")
}

func TestMadeUpInputsAreRead(t *testing.T) {
	loaded, err := load(copyInputs(t))
	if err != nil {
		t.Fatal(err)
	}
	want := Loaded{
		MeasurementVersion: "1", LedgerVersion: "1", EscalationsVersion: "1", ImprovementsVersion: "1",
		CountingRulesVersion: "example-rules-1",
		// The history has no commit, so nothing stands in for the time that the second record does not give.
		Improvements: []Improvement{
			{ID: "IMP-1", TargetStage: "task_description", Time: "2026-01-03T00:00:00Z", Source: SourceRecorded},
			{ID: "IMP-2", TargetStage: "ci", Source: SourceNone},
		},
	}
	tasks := loaded.Tasks
	loaded.Tasks, loaded.Ledger, loaded.Escalations = nil, nil, nil
	if !reflect.DeepEqual(*loaded, want) {
		t.Fatalf("loaded %+v, want %+v", *loaded, want)
	}
	if len(tasks) != 3 {
		t.Fatalf("read %d tasks, want 3", len(tasks))
	}
	// The times are in UTC, a value that is not known is marked, and the pull requests are counted.
	first, second, third := tasks[0], tasks[1], tasks[2]
	if first.Repository != "example/alpha" || first.IssueNumber != 1 || first.State != (Value{Present: true, Text: "merged"}) ||
		first.MergedAt != (Value{Present: true, Text: "2026-01-03T06:00:00Z"}) || first.ClosedAt.Present || first.PullRequests != 1 {
		t.Errorf("first task read as %+v", first)
	}
	if second.State.Text != "closed_unmerged" || second.ClosedAt.Text != "2026-01-02T12:00:00Z" || second.MergedAt.Present || second.PullRequests != 0 {
		t.Errorf("second task read as %+v", second)
	}
	if !third.CreatedAt.Unknown || third.CreatedAt.Known() || third.CreatedAt.Text != "" || third.State.Text != "open" || third.PullRequests != 1 {
		t.Errorf("third task read as %+v", third)
	}
}

// TestInputsAreRefused is acceptance criterion 4 and 21 of the specification, and the other checks of the section on input
// checks, one broken thing at a time. The reason names the file, the place in it and what is wrong.
func TestInputsAreRefused(t *testing.T) {
	const noEvent = "required item is missing"
	cases := []struct {
		name, file, old, replacement, want string
	}{
		// An unknown schema_version.
		{"measurement version", "measurement.json", `"schema_version": "1"`, `"schema_version": "2"`, "measurement.json: schema_version: the version 2 is not supported (supported: 1)"},
		{"measurement version as a number", "measurement.json", `"schema_version": "1"`, `"schema_version": 3`, "measurement.json: schema_version: the version 3 is not supported (supported: 1)"},
		{"ledger version", "ledger.yaml", `schema_version: "1"`, `schema_version: "2"`, "ledger.yaml: schema_version: the version 2 is not supported (supported: 1)"},
		{"escalations version", "escalations.yaml", `schema_version: "1"`, `schema_version: 0`, "escalations.yaml: schema_version: the version 0 is not supported (supported: 1)"},
		{"improvements version", "improvements.yaml", `schema_version: "1"`, `schema_version: v1`, "improvements.yaml: schema_version: the version v1 is not supported (supported: 1)"},

		// A required item that is missing.
		{"measurement without a version", "measurement.json", "  \"schema_version\": \"1\",\n", "", "measurement.json: schema_version: " + noEvent},
		{"measurement without the rules version", "measurement.json", "  \"counting_rules_version\": \"example-rules-1\",\n", "", "measurement.json: counting_rules_version: " + noEvent},
		{"measurement without the factory commit", "measurement.json", "  \"factory_commit\": \"0123456789abcdef0123456789abcdef01234567\",\n", "", "measurement.json: factory_commit: " + noEvent},
		{"measurement without the tool digests", "measurement.json", `"tool_digests"`, `"tools"`, "measurement.json: tool_digests: " + noEvent},
		{"measurement without tasks", "measurement.json", `"tasks"`, `"jobs"`, "measurement.json: tasks: " + noEvent},
		{"task without the creation time", "measurement.json", "      \"created_at\": \"2026-01-02T00:00:00Z\",\n      \"state\": \"merged\",", "      \"state\": \"merged\",", "measurement.json: tasks[0].created_at: " + noEvent},
		{"merged task without the merge time", "measurement.json", "      \"merged_at\": \"2026-01-03T06:00:00Z\",\n", "", "measurement.json: tasks[0].merged_at: " + noEvent},
		{"closed task without the closing time", "measurement.json", "      \"closed_at\": \"2026-01-02T12:00:00Z\",\n", "", "measurement.json: tasks[1].closed_at: " + noEvent},
		{"task without pull requests", "measurement.json", `"pull_requests": [],`, `"prs": [],`, "measurement.json: tasks[1].pull_requests: " + noEvent},
		{"task without the reviews", "measurement.json", `"ai_reviews": [],`, `"reviews": [],`, "measurement.json: tasks[1].ai_reviews: " + noEvent},
		{"event without the role of a check", "measurement.json", `"role": "ci", `, "", "measurement.json: tasks[0].ci_runs[0].role: " + noEvent},
		{"merged pull request without the method", "measurement.json", `"merge_method": "auto",`, "", "measurement.json: tasks[0].pull_requests[0].merge_method: " + noEvent},
		{"ledger without entries", "ledger.yaml", "entries:", "rows:", "ledger.yaml: entries: " + noEvent},
		{"ledger entry without a task", "ledger.yaml", "  - task: example/alpha#1\n    event_id: rv-a1-1", "  - event_id: rv-a1-1", "ledger.yaml: entries[0].task: " + noEvent},
		{"ledger entry without a cause stage", "ledger.yaml", "    cause_stage: task_description\n", "", "ledger.yaml: entries[0].cause_stage: " + noEvent},
		{"escalations without records", "escalations.yaml", "records:", "items:", "escalations.yaml: records: " + noEvent},
		{"escalation record without an id", "escalations.yaml", "  - record_id: esc-0\n    time:", "  - time:", "escalations.yaml: records[1].record_id: " + noEvent},
		{"escalation record without a time", "escalations.yaml", "    time: 2026-01-02T05:00:00Z\n", "", "escalations.yaml: records[0].time: " + noEvent},
		{"improvements without a list", "improvements.yaml", "improvements:", "changes:", "improvements.yaml: improvements: " + noEvent},
		{"improvement without an id", "improvements.yaml", "  - id: IMP-1\n    target_stage", "  - target_stage", "improvements.yaml: improvements[0].id: " + noEvent},
		{"improvement without a time of effect", "improvements.yaml", "    effective_at: \"\"\n", "", "improvements.yaml: improvements[1].effective_at: " + noEvent},
		{"improvement without a basis", "improvements.yaml", "    basis: \"\"\n", "", "improvements.yaml: improvements[1].basis: " + noEvent},

		// A duplicate improvement id.
		{"improvement id twice", "improvements.yaml", "id: IMP-2", "id: IMP-1", "improvements.yaml: improvements[1].id: the improvement id IMP-1 is already used at improvements[0]"},

		// A ledger that names a task or an event that the measurement does not have.
		{"ledger task not in the measurement", "ledger.yaml", "task: example/alpha#1\n    event_id: ev-a1-terminal", "task: example/alpha#9\n    event_id: ev-a1-terminal", "ledger.yaml: entries[1].task: the task example/alpha#9 is not in the measurement"},
		{"ledger event not in the measurement", "ledger.yaml", "event_id: rv-a1-1", "event_id: rv-a1-9", "ledger.yaml: entries[0].event_id: the event rv-a1-9 is not an event of example/alpha#1 in the measurement, nor an escalation record"},
		{"ledger event of another task", "ledger.yaml", "task: example/alpha#1\n    event_id: rv-a1-1", "task: example/beta#1\n    event_id: rv-a1-1", "ledger.yaml: entries[0].event_id: the event rv-a1-1 is not an event of example/beta#1 in the measurement, nor an escalation record"},
		{"ledger names a record of other tasks", "escalations.yaml", "tasks: [example/alpha#1, example/alpha#2]", "tasks: [example/alpha#2]", "ledger.yaml: entries[2].event_id: the escalation record esc-1 does not name the task example/alpha#1"},
		{"ledger task in a wrong form", "ledger.yaml", "task: example/alpha#1\n    event_id: rv-a1-1", "task: alpha-1\n    event_id: rv-a1-1", "ledger.yaml: entries[0].task: must be a task written as repository#issue_number"},

		// A merge or a closing before the creation of the issue: no lead time can be made of it.
		{"merge before the creation", "measurement.json", `"merged_at": "2026-01-03T06:00:00Z"`, `"merged_at": "2026-01-01T06:00:00Z"`, "measurement.json: tasks[0].merged_at: is earlier than created_at"},
		{"closing before the creation", "measurement.json", `"closed_at": "2026-01-02T12:00:00Z"`, `"closed_at": "2026-01-01T12:00:00+09:00"`, "measurement.json: tasks[1].closed_at: is earlier than created_at"},

		// A value that is not of the form of the input.
		{"state that is not one", "measurement.json", "\"state\": \"merged\",\n      \"merged_at\"", "\"state\": \"done\",\n      \"merged_at\"", `measurement.json: tasks[0].state: "done" is not one of: merged, closed_unmerged, open`},
		{"time with a fraction", "measurement.json", `"2026-01-02T03:00:00Z"`, `"2026-01-02T03:00:00.5Z"`, "measurement.json: tasks[0].ai_reviews[0].time: a time has no fraction of a second"},
		{"time that is not RFC 3339", "measurement.json", `"2026-01-02T04:00:00Z"`, `"yesterday"`, "measurement.json: tasks[0].ai_reviews[1].time: not a time in RFC 3339"},
		{"verdict that is not one", "measurement.json", `"verdict": "pass"`, `"verdict": "fine"`, `measurement.json: tasks[0].ai_reviews[1].verdict: "fine" is not one of: pass, rejection, cannot_decide`},
		{"two categories", "measurement.json", `["docs"]`, `["docs", "tests"]`, "measurement.json: tasks[0].pull_requests[0].categories: a pull request must have exactly one category, and this one has 2"},
		{"no category", "measurement.json", `["docs"]`, `[]`, "measurement.json: tasks[0].pull_requests[0].categories: a pull request must have exactly one category, and this one has 0"},
		{"empty category", "measurement.json", `["docs"]`, `[""]`, "measurement.json: tasks[0].pull_requests[0].categories[0]: must be a non-empty text"},
		{"two categories that are not known", "measurement.json", `["docs"]`, `["?", "不明"]`, "measurement.json: tasks[0].pull_requests[0].categories: a pull request must have exactly one category, and this one has 2"},
		{"event id twice in a task", "measurement.json", `"ev-a1-merge"`, `"ev-a1-approve"`, `measurement.json: tasks[0].human_interventions[1].event_id: the event id "ev-a1-approve" is used twice in the task`},
		{"task twice", "measurement.json", "\"repository\": \"example/beta\",\n      \"issue_number\": 1,", "\"repository\": \"example/alpha\",\n      \"issue_number\": 1,", "measurement.json: tasks[2]: the task example/alpha#1 is given twice"},
		{"address that is not on GitHub", "measurement.json", `"https://github.com/example/alpha/issues/2"`, `"http://example.invalid/2"`, "measurement.json: tasks[1].url: must start with https://github.com/"},
		{"issue number that is 0", "measurement.json", `"issue_number": 2,`, `"issue_number": 0,`, "measurement.json: tasks[1].issue_number: must be a whole number of 1 or more"},
		{"digest that is not a sha256", "measurement.json", `"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`, `"nothex"`, "measurement.json: tool_digests.gate-tool: must be a sha256 in 64 lower-case hexadecimal digits"},
		{"cause stage that is not one", "ledger.yaml", "cause_stage: task_description", "cause_stage: other", "ledger.yaml: entries[0].cause_stage: \"other\" is not one of: task_description, ai_review, ci, agent_implementation"},
		{"escalation stage that is not one", "escalations.yaml", "stage: ci", "stage: review", `escalations.yaml: records[0].stage: "review" is not one of: task_description, ai_review, ci, agent_implementation, other`},
		{"escalation record id twice", "escalations.yaml", "record_id: esc-0", "record_id: esc-1", `escalations.yaml: records[1].record_id: the record id "esc-1" is used twice`},
		{"escalation record with no task", "escalations.yaml", "tasks: [example/alpha#1, example/alpha#2]", "tasks: []", "escalations.yaml: records[0].tasks: must be a list of one task or more"},
		{"escalation time that is not a time", "escalations.yaml", "time: 2026-01-02T05:00:00Z", "time: noon", "escalations.yaml: records[0].time: not a time in RFC 3339"},
		{"target stage that is not one", "improvements.yaml", "target_stage: ci", "target_stage: other", `improvements.yaml: improvements[1].target_stage: "other" is not one of: task_description, ai_review, ci, agent_implementation`},
		{"time of effect that is not a time", "improvements.yaml", "effective_at: 2026-01-03T00:00:00Z", "effective_at: soon", "improvements.yaml: improvements[0].effective_at: not a time in RFC 3339"},

		// Text that the YAML reader does not read.
		{"tab in the indentation", "ledger.yaml", "    cause_stage: ci", "\tcause_stage: ci", "ledger.yaml: not YAML that is read here: line 13: a tab is not allowed in the indentation"},
		{"anchor", "ledger.yaml", "cause_stage: ci", "cause_stage: &stage ci", `ledger.yaml: not YAML that is read here: line 13: "&" starts a form of YAML that is not read`},
		{"key twice", "ledger.yaml", "    cause_stage: ci", "    cause_stage: ci\n    cause_stage: ci", `ledger.yaml: not YAML that is read here: line 14: the key "cause_stage" is given twice`},
		{"flow mapping", "ledger.yaml", "cause_stage: ci", "cause_stage: {a: b}", `ledger.yaml: not YAML that is read here: line 13: "{" starts a form of YAML that is not read`},
		{"document marker", "ledger.yaml", "# A manual classification ledger of made-up records.\n", "---\n", "ledger.yaml: not YAML that is read here: line 1: only one document, without markers, is read"},
		{"plain value that holds a colon and a space", "ledger.yaml", "note: made up   # a comment after a plain scalar", "note: made up: really", `ledger.yaml: not YAML that is read here: line 14: a plain value holds ": "; put it in quotes`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := copyInputs(t)
			edit(t, dir, c.file, c.old, c.replacement)
			loaded, err := load(dir)
			if err == nil {
				t.Fatalf("the inputs were read: %+v", loaded)
			}
			if got := reason(t, dir, err); got != c.want {
				t.Fatalf("refused with\n  %s\nwant\n  %s", got, c.want)
			}
		})
	}
}

func TestFilesThatCannotBeReadAreRefused(t *testing.T) {
	t.Run("a file that is not there", func(t *testing.T) {
		dir := copyInputs(t)
		if err := os.Rename(filepath.Join(dir, "ledger.yaml"), filepath.Join(dir, "moved.yaml")); err != nil {
			t.Fatal(err)
		}
		_, err := load(dir)
		if got, want := reason(t, dir, err), "ledger.yaml: the file does not exist"; got != want {
			t.Fatalf("refused with %q, want %q", got, want)
		}
	})
	for _, c := range []struct{ name, text, want string }{
		{"measurement that is not JSON", "not json", "measurement.json: not JSON"},
		{"measurement with text after the value", "{}\n{}", "measurement.json: text after the JSON value"},
		{"measurement that is not an object", "[]", "measurement.json: must be an object"},
		{"ledger that is empty", "# nothing\n", "ledger.yaml: not YAML that is read here: the file is empty"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := copyInputs(t)
			name := strings.SplitN(c.want, ":", 2)[0]
			if err := os.WriteFile(filepath.Join(dir, name), []byte(c.text), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := load(dir)
			if got := reason(t, dir, err); got != c.want {
				t.Fatalf("refused with %q, want %q", got, c.want)
			}
		})
	}
	t.Run("a factory history that is not a directory", func(t *testing.T) {
		dir := copyInputs(t)
		_, err := Load(Paths{
			Measurement: filepath.Join(dir, "measurement.json"), Ledger: filepath.Join(dir, "ledger.yaml"),
			Escalations: filepath.Join(dir, "escalations.yaml"), Improvements: filepath.Join(dir, "improvements.yaml"),
			FactoryHistory: filepath.Join(dir, "ledger.yaml"),
		})
		if got, want := reason(t, dir, err), "ledger.yaml: is not a directory"; got != want {
			t.Fatalf("refused with %q, want %q", got, want)
		}
	})
}

// TestFirstProblemIsTheOneOfTheFirstFile holds the order of the checks: measurement, ledger, escalations, improvements,
// and then the references of the ledger. The command says one reason and says the same one every time.
func TestFirstProblemIsTheOneOfTheFirstFile(t *testing.T) {
	dir := copyInputs(t)
	edit(t, dir, "improvements.yaml", "id: IMP-2", "id: IMP-1")
	edit(t, dir, "ledger.yaml", "task: example/alpha#1\n    event_id: ev-a1-terminal", "task: example/alpha#9\n    event_id: ev-a1-terminal")
	_, err := load(dir)
	if got, want := reason(t, dir, err), "improvements.yaml: improvements[1].id: the improvement id IMP-1 is already used at improvements[0]"; got != want {
		t.Fatalf("refused with %q, want %q (the shape of the files is checked before the references)", got, want)
	}
	edit(t, dir, "measurement.json", `"counting_rules_version": "example-rules-1"`, `"counting_rules_version": ""`)
	_, err = load(dir)
	if got, want := reason(t, dir, err), "measurement.json: counting_rules_version: must be a non-empty text"; got != want {
		t.Fatalf("refused with %q, want %q", got, want)
	}
}

// TestValuesThatAreNotKnownAreRead holds that "?" and "不明" are read as missing values and do not stop the run, and that an
// escalation record from before the stage and task fields existed is read.
func TestValuesThatAreNotKnownAreRead(t *testing.T) {
	dir := copyInputs(t)
	for _, want := range []string{`"created_at": "?"`, `"kind": "不明"`, `"report-tool": "?"`, `"verdict": "?"`} {
		data, err := os.ReadFile(filepath.Join(dir, "measurement.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), want) {
			t.Fatalf("the made-up measurement does not hold %s", want)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "escalations.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "record_id: esc-0\n    time:") {
		t.Fatal("the made-up escalation records hold no record from before the fields existed")
	}
	if _, err := load(dir); err != nil {
		t.Fatal(err)
	}
}

// TestUnknownValuesAreReadOnlyWhereTheSpecificationAllowsThem holds the two lists of the input checks. The specification says that
// the measurement script writes "?" or "不明" when it cannot get a value, and that the tool reads both as a missing value, for any
// item. So the measurement is refused for them only where the specification stops the run (the version, the number of categories)
// and where the record could not be named (the repository, the issue number and the event id). The three files that people write
// (the ledger, the escalation records, the improvements) are not written by the measurement script, and refuse them in the items
// that name a record or give a stage.
func TestUnknownValuesAreReadOnlyWhereTheSpecificationAllowsThem(t *testing.T) {
	const digest = `"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`
	cases := []struct {
		name, file, old, replacement string
		accepted                     bool
	}{
		{"created_at", "measurement.json", "\"created_at\": \"2026-01-02T00:00:00Z\",\n      \"state\": \"merged\"", "\"created_at\": \"?\",\n      \"state\": \"merged\"", true},
		{"merged_at", "measurement.json", `"merged_at": "2026-01-03T06:00:00Z"`, `"merged_at": "不明"`, true},
		{"closed_at", "measurement.json", `"closed_at": "2026-01-02T12:00:00Z"`, `"closed_at": "?"`, true},
		{"time of a human intervention", "measurement.json", `"time": "2026-01-02T01:00:00Z"`, `"time": "?"`, true},
		{"time of an intervention off GitHub", "measurement.json", `"time": "2026-01-02T09:00:00+09:00"`, `"time": "?"`, true},
		{"time of a review", "measurement.json", `"time": "2026-01-02T03:00:00Z"`, `"time": "?"`, true},
		{"time of a CI run", "measurement.json", `"time": "2026-01-02T02:00:00Z"`, `"time": "?"`, true},
		{"started_at of a fix", "measurement.json", `"started_at": "?"`, `"started_at": "不明"`, true},
		{"factory_commit", "measurement.json", `"factory_commit": "0123456789abcdef0123456789abcdef01234567"`, `"factory_commit": "?"`, true},
		{"digest of a tool", "measurement.json", digest, `"不明"`, true},
		{"kind of an intervention", "measurement.json", `"kind": "task_approval"`, `"kind": "?"`, true},
		{"verdict of a review", "measurement.json", `"verdict": "rejection"`, `"verdict": "不明"`, true},
		{"check of a CI run", "measurement.json", `"check": "build"`, `"check": "?"`, true},
		{"commit of a CI run", "measurement.json", `"commit": "1111111111111111111111111111111111111111", "role": "ci"`, `"commit": "?", "role": "ci"`, true},
		{"result of a CI run", "measurement.json", `"result": "failure"`, `"result": "?"`, true},
		{"rules_commit", "measurement.json", `"rules_commit": "fedcba9876543210fedcba9876543210fedcba98"`, `"rules_commit": "?"`, true},
		{"time of an escalation record", "escalations.yaml", "time: 2026-01-02T05:00:00Z", `time: "?"`, true},
		{"stage of an escalation record", "escalations.yaml", "stage: ci", `stage: "不明"`, true},
		{"counting_rules_version", "measurement.json", `"counting_rules_version": "example-rules-1"`, `"counting_rules_version": "?"`, true},
		{"url of a task", "measurement.json", `"https://github.com/example/alpha/issues/2"`, `"?"`, true},
		{"url of a task, 不明", "measurement.json", `"https://github.com/example/alpha/issues/2"`, `"不明"`, true},
		{"state of a task", "measurement.json", "\"state\": \"merged\",\n      \"merged_at\"", "\"state\": \"?\",\n      \"merged_at\"", true},
		{"state of a task, 不明", "measurement.json", "\"state\": \"merged\",\n      \"merged_at\"", "\"state\": \"不明\",\n      \"merged_at\"", true},
		{"number of a pull request", "measurement.json", `"number": 11,`, `"number": "?",`, true},
		{"state of a pull request", "measurement.json", "\"state\": \"merged\",\n          \"merge_method\"", "\"state\": \"?\",\n          \"merge_method\"", true},
		{"state of a task that is not known, with no merge time", "measurement.json", "\"state\": \"merged\",\n      \"merged_at\": \"2026-01-03T06:00:00Z\",\n", "\"state\": \"?\",\n", true},
		{"role of a CI run", "measurement.json", `"role": "ci"`, `"role": "?"`, true},
		{"role of a CI run, 不明", "measurement.json", `"role": "ci"`, `"role": "不明"`, true},
		{"merge_method", "measurement.json", `"merge_method": "auto"`, `"merge_method": "?"`, true},
		{"merge_method, 不明", "measurement.json", `"merge_method": "auto"`, `"merge_method": "不明"`, true},
		{"source of a fix", "measurement.json", `"source": "fix_task"`, `"source": "?"`, true},
		{"url of a fix", "measurement.json", `"https://github.com/example/alpha/pull/12"`, `"?"`, true},
		{"category of a pull request", "measurement.json", `["docs"]`, `["?"]`, true},
		{"category of a pull request, 不明", "measurement.json", `["docs"]`, `["不明"]`, true},

		{"repository", "measurement.json", `"repository": "example/beta"`, `"repository": "?"`, false},
		{"issue_number", "measurement.json", `"issue_number": 2,`, `"issue_number": "?",`, false},
		{"event_id", "measurement.json", `"event_id": "rv-a1-1"`, `"event_id": "?"`, false},
		{"record_id", "escalations.yaml", "record_id: esc-0", `record_id: "?"`, false},
		{"id of an improvement", "improvements.yaml", "id: IMP-1", `id: "?"`, false},
		{"target_stage", "improvements.yaml", "target_stage: ci", `target_stage: "?"`, false},
		{"cause_stage", "ledger.yaml", "cause_stage: task_description", `cause_stage: "?"`, false},
		{"task of the ledger", "ledger.yaml", "task: example/alpha#1\n    event_id: rv-a1-1", "task: \"?\"\n    event_id: rv-a1-1", false},
		{"effective_at of an improvement", "improvements.yaml", "effective_at: 2026-01-03T00:00:00Z", `effective_at: "?"`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := copyInputs(t)
			edit(t, dir, c.file, c.old, c.replacement)
			_, err := load(dir)
			if c.accepted && err != nil {
				t.Fatalf("refused: %v", err)
			}
			if !c.accepted && err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

// TestRefusalOfTwoBrokenTimesDoesNotDependOnTheOrderOfAMap holds that a task whose merge time and closing time are both
// broken is refused with the same line every time: the merge time is checked first, then the closing time. (The checks once
// ran in the order in which Go happens to give the members of a map, which changes from run to run.)
func TestRefusalOfTwoBrokenTimesDoesNotDependOnTheOrderOfAMap(t *testing.T) {
	dir := copyInputs(t)
	edit(t, dir, "measurement.json", `"merged_at": "2026-01-03T06:00:00Z",`, `"merged_at": "yesterday",`+"\n      "+`"closed_at": "tomorrow",`)
	const want = "measurement.json: tasks[0].merged_at: not a time in RFC 3339"
	for i := 0; i < 200; i++ {
		_, err := load(dir)
		if got := reason(t, dir, err); got != want {
			t.Fatalf("run %d refused with %q, want %q", i, got, want)
		}
	}
}

// forged is the text of an input that tries to add a line to the output of the command: it ends the line and then writes a
// line that looks like a success message.
const forged = "X\nfactory-lens: wrote report.json and report.md"

// TestRefusalIsOneLineWhateverTheInputHolds holds that the reason of a refusal is one line, also when the text of the input
// that it names holds a line end or another control character: the input cannot add a line, such as one that looks like a
// success, to standard error. A refusal of text that holds none of these is not changed (TestInputsAreRefused compares those
// lines byte for byte).
func TestRefusalIsOneLineWhateverTheInputHolds(t *testing.T) {
	type change struct{ file, old, replacement string }
	cases := []struct {
		name    string
		changes []change
		want    string // the end of the reason, with the control characters written as escapes
	}{
		{"improvement id with a line end", []change{
			{"improvements.yaml", "id: IMP-1", `id: "` + strings.ReplaceAll(forged, "\n", `\n`) + `"`},
			{"improvements.yaml", "id: IMP-2", `id: "` + strings.ReplaceAll(forged, "\n", `\n`) + `"`},
		}, `improvements[1].id: the improvement id X\nfactory-lens: wrote report.json and report.md is already used at improvements[0]`},
		{"improvement id with a tab", []change{
			{"improvements.yaml", "id: IMP-1", `id: "a\tb"`},
			{"improvements.yaml", "id: IMP-2", `id: "a\tb"`},
		}, `improvements[1].id: the improvement id a\tb is already used at improvements[0]`},
		{"version with a line end", []change{
			{"improvements.yaml", `schema_version: "1"`, `schema_version: "2\nfactory-lens: wrote report.json and report.md"`},
		}, `schema_version: the version 2\nfactory-lens: wrote report.json and report.md is not supported (supported: 1)`},
		{"version with a carriage return and U+2028", []change{
			{"measurement.json", `"schema_version": "1"`, `"schema_version": "2\r\u2028x\u2029y\u0085z"`},
		}, `schema_version: the version 2\r\u2028x\u2029y\u0085z is not supported (supported: 1)`},
		{"task repository with a line end", []change{
			{"measurement.json", "\"repository\": \"example/alpha\",\n      \"issue_number\": 1,", "\"repository\": \"" + `x\nfactory-lens: wrote report.json and report.md` + "\",\n      \"issue_number\": 1,"},
			{"measurement.json", "\"repository\": \"example/alpha\",\n      \"issue_number\": 2,", "\"repository\": \"" + `x\nfactory-lens: wrote report.json and report.md` + "\",\n      \"issue_number\": 1,"},
		}, `tasks[1]: the task x\nfactory-lens: wrote report.json and report.md#1 is given twice`},
		{"ledger event with a line end", []change{
			{"ledger.yaml", "event_id: rv-a1-1", `event_id: "rv-a1-9\nfactory-lens: wrote report.json and report.md"`},
		}, `entries[0].event_id: the event rv-a1-9\nfactory-lens: wrote report.json and report.md is not an event of example/alpha#1 in the measurement, nor an escalation record`},
		{"escalation record with a line end", []change{
			{"escalations.yaml", "record_id: esc-1\n    tasks: [example/alpha#1, example/alpha#2]", `record_id: "esc-1\nfactory-lens: wrote report.json and report.md"` + "\n    tasks: [example/alpha#2]"},
			{"ledger.yaml", "event_id: esc-1", `event_id: "esc-1\nfactory-lens: wrote report.json and report.md"`},
		}, `entries[2].event_id: the escalation record esc-1\nfactory-lens: wrote report.json and report.md does not name the task example/alpha#1`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := copyInputs(t)
			for _, ch := range c.changes {
				edit(t, dir, ch.file, ch.old, ch.replacement)
			}
			_, err := load(dir)
			got := reason(t, dir, err)
			if strings.ContainsAny(got, "\n\r\t\u0085\u2028\u2029") {
				t.Fatalf("the reason holds a line end or another control character: %q", got)
			}
			if !strings.HasSuffix(got, c.want) {
				t.Fatalf("the reason is\n  %q\nwant it to end with\n  %q", got, c.want)
			}
		})
	}
}

// TestRefusalWritesEveryControlCharacterAsAnEscape holds the form of the escapes: the line ends and the tab by their letter,
// the other control characters of C0 and C1, DEL and the line and paragraph separators of Unicode by their code, and any
// other text, also text that is not ASCII, as it is.
func TestRefusalWritesEveryControlCharacterAsAnEscape(t *testing.T) {
	cases := []struct{ in, want string }{
		{"plain text: 1, [2] \"3\" 日本語", "plain text: 1, [2] \"3\" 日本語"},
		{"a\nb", `a\nb`},
		{"a\rb", `a\rb`},
		{"a\tb", `a\tb`},
		{"a\x00b\x1bc\x7fd", `a\x00b\x1bc\x7fd`},
		{"a\u0085b\u009fc", `a\u0085b\u009fc`},
		{"a\u2028b\u2029c", `a\u2028b\u2029c`},
	}
	for _, c := range cases {
		got := (&Refusal{File: c.in, Where: c.in, Reason: c.in}).Error()
		want := c.want + ": " + c.want + ": " + c.want
		if got != want {
			t.Errorf("the refusal of %q reads %q, want %q", c.in, got, want)
		}
	}
}

// TestRefusalOfAVersionThatHoldsMoreThanATextNamesOnlyItsType holds that a schema_version that is an object or a list is
// refused with the name of its type and nothing of what it holds, and that a version that is a text, a number or a truth
// value is still written as it was (TestInputsAreRefused compares those lines byte for byte).
func TestRefusalOfAVersionThatHoldsMoreThanATextNamesOnlyItsType(t *testing.T) {
	const secret = "SECRET-WORD-OF-THE-VERSION"
	cases := []struct{ name, file, old, replacement, want string }{
		{"object in JSON", "measurement.json", `"schema_version": "1"`, `"schema_version": {"inner": "` + secret + `", "more": [1, 2]}`,
			"measurement.json: schema_version: the version is not supported: it is an object (supported: 1)"},
		{"list in JSON", "measurement.json", `"schema_version": "1"`, `"schema_version": ["` + secret + `", {"a": "b"}]`,
			"measurement.json: schema_version: the version is not supported: it is a list (supported: 1)"},
		{"empty object in JSON", "measurement.json", `"schema_version": "1"`, `"schema_version": {}`,
			"measurement.json: schema_version: the version is not supported: it is an object (supported: 1)"},
		{"object in YAML", "ledger.yaml", `schema_version: "1"`, "schema_version:\n  inner: " + secret,
			"ledger.yaml: schema_version: the version is not supported: it is an object (supported: 1)"},
		{"list in YAML", "improvements.yaml", `schema_version: "1"`, "schema_version:\n  - " + secret,
			"improvements.yaml: schema_version: the version is not supported: it is a list (supported: 1)"},
		{"truth value", "measurement.json", `"schema_version": "1"`, `"schema_version": true`,
			"measurement.json: schema_version: the version true is not supported (supported: 1)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := copyInputs(t)
			edit(t, dir, c.file, c.old, c.replacement)
			_, err := load(dir)
			got := reason(t, dir, err)
			if strings.Contains(got, secret) || strings.Contains(got, "inner") {
				t.Fatalf("the reason holds what the version holds: %q", got)
			}
			if got != c.want {
				t.Fatalf("the reason is\n  %q\nwant\n  %q", got, c.want)
			}
		})
	}
}

// TestLedgerAndRecordsThatCannotBeToldApartAreRefused holds the two refusals that the classification needs: one event with two
// cause stages, and an escalation record whose id is also the id of an event.
func TestLedgerAndRecordsThatCannotBeToldApartAreRefused(t *testing.T) {
	for _, c := range []struct{ name, file, old, replacement, want string }{
		{"two stages for one event", "ledger.yaml", "    event_id: ev-a1-terminal\n", "    event_id: rv-a1-1\n",
			"ledger.yaml: entries[1].cause_stage: the event rv-a1-1 already has the cause stage task_description at entries[0]"},
		{"record id of an event", "escalations.yaml", "record_id: esc-0", "record_id: rv-b1-1",
			"escalations.yaml: records[1].record_id: the record id rv-b1-1 is also the id of an event of example/beta#1"},
	} {
		dir := copyInputs(t)
		edit(t, dir, c.file, c.old, c.replacement)
		_, err := load(dir)
		if got := reason(t, dir, err); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// An entry that is written twice with one stage is read.
	dir := copyInputs(t)
	edit(t, dir, "ledger.yaml", "    event_id: ev-a1-terminal\n    cause_stage: agent_implementation\n", "    event_id: rv-a1-1\n    cause_stage: task_description\n")
	if _, err := load(dir); err != nil {
		t.Fatal(err)
	}
}
