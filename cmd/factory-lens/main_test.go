package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/shun2580/factory-lens/internal/report"
	"github.com/shun2580/factory-lens/schema"
)

const fixtures = "../../testdata/inputs"

// workspace holds a copy of the made-up inputs that a test may break, and the places of the two reports.
type workspace struct {
	t                    *testing.T
	dir                  string
	jsonOut, markdownOut string
}

func newWorkspace(t *testing.T) *workspace {
	t.Helper()
	dir := t.TempDir()
	// The factory history of the run: a git repository with no commit, as one made-up improvement has no recorded time.
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	for _, name := range []string{"measurement.json", "ledger.yaml", "escalations.yaml", "improvements.yaml"} {
		data, err := os.ReadFile(filepath.Join(fixtures, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out := t.TempDir()
	return &workspace{t: t, dir: dir, jsonOut: filepath.Join(out, "report.json"), markdownOut: filepath.Join(out, "report.md")}
}

func (w *workspace) edit(name, old, replacement string) {
	w.t.Helper()
	path := filepath.Join(w.dir, name)
	data, err := os.ReadFile(path)
	if err != nil {
		w.t.Fatal(err)
	}
	if n := strings.Count(string(data), old); n != 1 {
		w.t.Fatalf("%s holds %q %d times, not once", name, old, n)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, replacement, 1)), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// args are the options of a run that is right; a test replaces or removes the ones that it breaks.
func (w *workspace) args(change map[string]string) []string {
	options := map[string]string{
		"measurement":     filepath.Join(w.dir, "measurement.json"),
		"ledger":          filepath.Join(w.dir, "ledger.yaml"),
		"escalations":     filepath.Join(w.dir, "escalations.yaml"),
		"improvements":    filepath.Join(w.dir, "improvements.yaml"),
		"factory-history": w.dir,
		"period-start":    "2026-01-01T09:00:00+09:00",
		"observed-as-of":  "2026-03-31T00:00:00Z",
		"json":            w.jsonOut,
		"markdown":        w.markdownOut,
	}
	for key, value := range change {
		if value == "" {
			delete(options, key)
		} else {
			options[key] = value
		}
	}
	var args []string
	for _, key := range []string{"measurement", "ledger", "escalations", "improvements", "factory-history", "period-start", "observed-as-of", "json", "markdown", "unclassified-threshold", "min-tasks-per-side"} {
		if value, ok := options[key]; ok {
			args = append(args, "-"+key, value)
		}
	}
	for key, value := range options {
		if !strings.Contains(" measurement ledger escalations improvements factory-history period-start observed-as-of json markdown unclassified-threshold min-tasks-per-side ", " "+key+" ") {
			args = append(args, "-"+key, value)
		}
	}
	return args
}

func (w *workspace) run(change map[string]string) (status int, stdout, stderr string) {
	w.t.Helper()
	var out, errOut bytes.Buffer
	status = run(w.args(change), &out, &errOut)
	return status, out.String(), errOut.String()
}

func (w *workspace) wrote() bool {
	_, jsonErr := os.Stat(w.jsonOut)
	_, markdownErr := os.Stat(w.markdownOut)
	return jsonErr == nil || markdownErr == nil
}

func TestReportIsWritten(t *testing.T) {
	w := newWorkspace(t)
	status, stdout, stderr := w.run(nil)
	if status != 0 || stderr != "" {
		t.Fatalf("status %d, standard error %q", status, stderr)
	}
	if !strings.HasPrefix(stdout, "factory-lens: wrote ") {
		t.Fatalf("standard output: %q", stdout)
	}
	document, err := os.ReadFile(w.jsonOut)
	if err != nil {
		t.Fatal(err)
	}
	markdown, err := os.ReadFile(w.markdownOut)
	if err != nil {
		t.Fatal(err)
	}

	// Acceptance criterion 13: the JSON that the command wrote matches the schema, and its lists are in order.
	if err := schema.Validate(document); err != nil {
		t.Fatalf("the JSON that the command wrote does not match the schema: %v", err)
	}
	if err := report.CheckOrder(document); err != nil {
		t.Fatal(err)
	}
	// The Markdown is made from that JSON and from nothing else.
	if want, err := report.Markdown(document); err != nil || !bytes.Equal(markdown, want) {
		t.Fatalf("the Markdown is not the one made from the JSON (%v)", err)
	}

	var parsed struct {
		Run struct {
			Inputs map[string]struct {
				Path          string `json:"path"`
				SchemaVersion string `json:"schema_version"`
			} `json:"inputs"`
			CountingRulesVersion string `json:"counting_rules_version"`
			Thresholds           struct {
				UnclassifiedRatio float64 `json:"unclassified_ratio"`
				MinTasksPerSide   int     `json:"min_tasks_per_side"`
			} `json:"thresholds"`
			Period       struct{ Start string } `json:"period"`
			ObservedAsOf string                 `json:"observed_as_of"`
		} `json:"run"`
	}
	if err := json.Unmarshal(document, &parsed); err != nil {
		t.Fatal(err)
	}
	r := parsed.Run
	if r.Inputs["measurement"].Path != filepath.Join(w.dir, "measurement.json") || r.Inputs["measurement"].SchemaVersion != "1" || r.Inputs["improvements"].SchemaVersion != "1" {
		t.Errorf("the inputs are not recorded as given: %+v", r.Inputs)
	}
	if r.CountingRulesVersion != "example-rules-1" {
		t.Errorf("counting_rules_version %q", r.CountingRulesVersion)
	}
	if r.Thresholds.UnclassifiedRatio != 0.2 || r.Thresholds.MinTasksPerSide != 5 {
		t.Errorf("the thresholds are not the ones of the specification: %+v", r.Thresholds)
	}
	// The start was given in Japan time and is written in UTC; the end of the period is not set.
	if r.Period.Start != "2026-01-01T00:00:00Z" || r.ObservedAsOf != "2026-03-31T00:00:00Z" {
		t.Errorf("the times are %q and %q", r.Period.Start, r.ObservedAsOf)
	}
	if !strings.Contains(string(markdown), "計測対象期間: 2026-01-01 09:00:00 +09:00 以降") {
		t.Error("the Markdown does not give the period in Japan time")
	}
}

func TestSameInputsGiveTheSameReports(t *testing.T) {
	w := newWorkspace(t)
	if status, _, stderr := w.run(nil); status != 0 {
		t.Fatalf("status %d: %s", status, stderr)
	}
	firstJSON, err := os.ReadFile(w.jsonOut)
	if err != nil {
		t.Fatal(err)
	}
	firstMarkdown, err := os.ReadFile(w.markdownOut)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if status, _, stderr := w.run(nil); status != 0 {
			t.Fatalf("status %d: %s", status, stderr)
		}
		secondJSON, err := os.ReadFile(w.jsonOut)
		if err != nil {
			t.Fatal(err)
		}
		secondMarkdown, err := os.ReadFile(w.markdownOut)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(firstJSON, secondJSON) || !bytes.Equal(firstMarkdown, secondMarkdown) {
			t.Fatal("the same inputs gave different reports")
		}
	}
}

func TestThresholdsAreTheOnesGiven(t *testing.T) {
	w := newWorkspace(t)
	if status, _, stderr := w.run(map[string]string{"unclassified-threshold": "0.5", "min-tasks-per-side": "3"}); status != 0 {
		t.Fatalf("status %d: %s", status, stderr)
	}
	document, err := os.ReadFile(w.jsonOut)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(document), `"unclassified_ratio": 0.5,`) || !strings.Contains(string(document), `"min_tasks_per_side": 3`) {
		t.Fatalf("the thresholds that were given are not in the report:\n%s", document)
	}
}

// TestInputsThatAreRefusedStopTheRun is acceptance criterion 4 and 21: the status is not 0, the reason is one line on
// standard error, and no report is written.
func TestInputsThatAreRefusedStopTheRun(t *testing.T) {
	cases := []struct {
		name, file, old, replacement, reason string
	}{
		{"unknown schema_version", "measurement.json", `"schema_version": "1"`, `"schema_version": "2"`, "measurement.json: schema_version: the version 2 is not supported (supported: 1)"},
		{"required item missing", "measurement.json", "      \"created_at\": \"2026-01-02T00:00:00Z\",\n      \"state\": \"merged\",", "      \"state\": \"merged\",", "measurement.json: tasks[0].created_at: required item is missing"},
		{"ledger names a task that does not exist", "ledger.yaml", "task: example/alpha#1\n    event_id: ev-a1-terminal", "task: example/alpha#9\n    event_id: ev-a1-terminal", "ledger.yaml: entries[1].task: the task example/alpha#9 is not in the measurement"},
		{"improvement id twice", "improvements.yaml", "id: IMP-2", "id: IMP-1", "improvements.yaml: improvements[1].id: the improvement id IMP-1 is already used at improvements[0]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorkspace(t)
			w.edit(c.file, c.old, c.replacement)
			status, stdout, stderr := w.run(nil)
			if status != exitRefused {
				t.Fatalf("status %d, want %d", status, exitRefused)
			}
			want := "factory-lens: refused: " + filepath.Join(w.dir, c.reason) + "\n"
			if stderr != want {
				t.Fatalf("standard error\n  %q\nwant\n  %q", stderr, want)
			}
			if stdout != "" {
				t.Fatalf("standard output: %q", stdout)
			}
			if w.wrote() {
				t.Fatal("a report was written although the input is refused")
			}
		})
	}
}

func TestRefusedRunLeavesTheOldReportsAlone(t *testing.T) {
	w := newWorkspace(t)
	if status, _, stderr := w.run(nil); status != 0 {
		t.Fatalf("status %d: %s", status, stderr)
	}
	before, err := os.ReadFile(w.jsonOut)
	if err != nil {
		t.Fatal(err)
	}
	w.edit("improvements.yaml", "id: IMP-2", "id: IMP-1")
	if status, _, _ := w.run(nil); status != exitRefused {
		t.Fatalf("status %d", status)
	}
	after, err := os.ReadFile(w.jsonOut)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("a refused run changed the report of an earlier run")
	}
}

func TestWrongCommandLines(t *testing.T) {
	cases := []struct {
		name   string
		change map[string]string
		want   string
	}{
		{"no measurement", map[string]string{"measurement": ""}, "-measurement is required"},
		{"no ledger", map[string]string{"ledger": ""}, "-ledger is required"},
		{"no escalations", map[string]string{"escalations": ""}, "-escalations is required"},
		{"no improvements", map[string]string{"improvements": ""}, "-improvements is required"},
		{"no factory history", map[string]string{"factory-history": ""}, "-factory-history is required"},
		{"no start of the period", map[string]string{"period-start": ""}, "-period-start is required"},
		{"no time of observation", map[string]string{"observed-as-of": ""}, "-observed-as-of is required"},
		{"no JSON file", map[string]string{"json": ""}, "-json is required"},
		{"no Markdown file", map[string]string{"markdown": ""}, "-markdown is required"},
		{"start that is not a time", map[string]string{"period-start": "2026-01-01"}, "-period-start: not a time in RFC 3339"},
		{"start with a fraction", map[string]string{"period-start": "2026-01-01T00:00:00.5Z"}, "-period-start: a time has no fraction of a second"},
		{"observation that is not a time", map[string]string{"observed-as-of": "later"}, "-observed-as-of: not a time in RFC 3339"},
		{"threshold over 1", map[string]string{"unclassified-threshold": "1.5"}, "-unclassified-threshold must be from 0 to 1"},
		{"threshold under 0", map[string]string{"unclassified-threshold": "-0.1"}, "-unclassified-threshold must be from 0 to 1"},
		{"no tasks per side", map[string]string{"min-tasks-per-side": "0"}, "-min-tasks-per-side must be 1 or more"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorkspace(t)
			status, _, stderr := w.run(c.change)
			if status != exitUsage {
				t.Fatalf("status %d, want %d (%s)", status, exitUsage, stderr)
			}
			if want := "factory-lens: usage: " + c.want + " (run with -h for the options)\n"; stderr != want {
				t.Fatalf("standard error\n  %q\nwant\n  %q", stderr, want)
			}
			if w.wrote() {
				t.Fatal("a report was written")
			}
		})
	}

	t.Run("both reports in one file", func(t *testing.T) {
		w := newWorkspace(t)
		status, _, stderr := w.run(map[string]string{"markdown": w.jsonOut})
		if status != exitUsage || !strings.Contains(stderr, "-json and -markdown name the same file") {
			t.Fatalf("status %d: %s", status, stderr)
		}
	})
	t.Run("an argument that is not an option", func(t *testing.T) {
		w := newWorkspace(t)
		var out, errOut bytes.Buffer
		if status := run(append(w.args(nil), "extra"), &out, &errOut); status != exitUsage || !strings.Contains(errOut.String(), `no argument is expected, only options: "extra"`) {
			t.Fatalf("status %d: %s", status, errOut.String())
		}
	})
	t.Run("an option that does not exist", func(t *testing.T) {
		w := newWorkspace(t)
		status, _, stderr := w.run(map[string]string{"colour": "red"})
		if status != exitUsage || !strings.Contains(stderr, "flag provided but not defined: -colour") {
			t.Fatalf("status %d: %s", status, stderr)
		}
	})
	t.Run("help", func(t *testing.T) {
		var out, errOut bytes.Buffer
		if status := run([]string{"-h"}, &out, &errOut); status != exitOK || !strings.Contains(errOut.String(), "-measurement") {
			t.Fatalf("status %d: %s", status, errOut.String())
		}
	})
}

func TestReportThatCannotBeWrittenIsAFault(t *testing.T) {
	w := newWorkspace(t)
	status, _, stderr := w.run(map[string]string{"json": filepath.Join(w.dir, "no", "such", "directory", "report.json")})
	if status != exitFault {
		t.Fatalf("status %d, want %d", status, exitFault)
	}
	if !strings.HasPrefix(stderr, "factory-lens: fault: the JSON report could not be written: ") {
		t.Fatalf("standard error: %q", stderr)
	}
	if _, err := os.Stat(w.markdownOut); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("the Markdown was written although the JSON was not")
	}
}

// TestFaultIsOneLineOnStandardErrorWhateverThePathHolds holds that a report that cannot be written is one line on standard
// error, also when the path of the file that could not be written holds a line end: the error of the system names the path,
// and the line writes the line end as an escape, as the line of a refusal does.
func TestFaultIsOneLineOnStandardErrorWhateverThePathHolds(t *testing.T) {
	for _, tc := range []struct{ name, option, part string }{
		{"JSON path with a line feed", "json", "no\nsuch"},
		{"JSON path with a carriage return", "json", "no\rsuch"},
		{"JSON path with both", "json", "no\r\nsuch"},
		{"Markdown path with a line feed", "markdown", "no\nsuch"},
		{"Markdown path with a carriage return", "markdown", "no\rsuch"},
		{"Markdown path with an escape character", "markdown", "no\x1b[2Jsuch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorkspace(t)
			status, stdout, stderr := w.run(map[string]string{tc.option: filepath.Join(w.dir, tc.part, "report")})
			if status != exitFault {
				t.Fatalf("status %d, want %d", status, exitFault)
			}
			if n := strings.Count(stderr, "\n"); n != 1 || !strings.HasSuffix(stderr, "\n") {
				t.Fatalf("standard error holds %d line ends, want one at the end: %q", n, stderr)
			}
			if strings.ContainsAny(stderr, "\r\x1b") {
				t.Fatalf("standard error holds a control character that is not written as an escape: %q", stderr)
			}
			if !strings.HasPrefix(stderr, "factory-lens: fault: the ") || !strings.Contains(stderr, " report could not be written: ") {
				t.Fatalf("standard error: %q", stderr)
			}
			if stdout != "" {
				t.Fatalf("standard output %q", stdout)
			}
		})
	}
}

// TestReportThatBreaksTheChecksIsNotWritten holds the two checks that stand between the report and the file: the schema and
// the order of the lists. The frame has no list with two entries, so a report that breaks them is handed to the command here.
func TestReportThatBreaksTheChecksIsNotWritten(t *testing.T) {
	example, err := os.ReadFile("../../schema/examples/normal.json")
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(example, &root); err != nil {
		t.Fatal(err)
	}
	tasks := root["tasks"].([]any)
	tasks[0], tasks[1] = tasks[1], tasks[0]
	outOfOrder, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	delete(root, "run")
	noRun, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}

	defer func(original func(report.Conditions) ([]byte, error)) { frame = original }(frame)
	for _, c := range []struct {
		name     string
		document []byte
		want     string
	}{
		{"a report that does not match the schema", noRun, "factory-lens: fault: the report does not match the schema: "},
		{"a report whose lists are out of order", outOfOrder, "factory-lens: fault: order: tasks[0] comes before tasks[1]"},
	} {
		t.Run(c.name, func(t *testing.T) {
			frame = func(report.Conditions) ([]byte, error) { return c.document, nil }
			w := newWorkspace(t)
			status, _, stderr := w.run(nil)
			if status != exitFault || !strings.HasPrefix(stderr, c.want) {
				t.Fatalf("status %d, standard error %q", status, stderr)
			}
			if w.wrote() {
				t.Fatal("a report was written")
			}
		})
	}
}

func TestEveryStatusIsDistinct(t *testing.T) {
	seen := map[int]bool{}
	for _, status := range []int{exitOK, exitRefused, exitUsage, exitFault} {
		if seen[status] {
			t.Fatalf("the status %d is used twice", status)
		}
		seen[status] = true
	}
	if exitOK != 0 {
		t.Fatal("success is not 0")
	}
}

// TestRefusalOfTextWithALineEndIsOneLineOnStandardError holds that an input cannot add a line to standard error: an
// improvement id that holds a line end and then the words of a success message is refused with one line, in which the line
// end is written as an escape.
func TestRefusalOfTextWithALineEndIsOneLineOnStandardError(t *testing.T) {
	w := newWorkspace(t)
	forged := `"X\nfactory-lens: wrote report.json and report.md"`
	w.edit("improvements.yaml", "id: IMP-1", "id: "+forged)
	w.edit("improvements.yaml", "id: IMP-2", "id: "+forged)
	status, stdout, stderr := w.run(nil)
	if status != exitRefused {
		t.Fatalf("status %d, want %d", status, exitRefused)
	}
	want := "factory-lens: refused: " + filepath.Join(w.dir, `improvements.yaml: improvements[1].id: the improvement id X\nfactory-lens: wrote report.json and report.md is already used at improvements[0]`) + "\n"
	if stderr != want {
		t.Fatalf("standard error\n  %q\nwant\n  %q", stderr, want)
	}
	if n := strings.Count(stderr, "\n"); n != 1 {
		t.Fatalf("standard error holds %d line ends, want 1", n)
	}
	if stdout != "" || w.wrote() {
		t.Fatalf("standard output %q, or a report was written", stdout)
	}
}

// TestCommandLineThatTheFlagPackageRefusesIsTheLineOfTheContract holds that every status 2 is one line of the form that the
// contract gives, `factory-lens: usage: ...`, also when the flag package is the one that refuses the command line (an option
// that does not exist, a value that does not fit, a missing value): the flag package writes nothing of its own, neither its
// line nor the list of options.
func TestCommandLineThatTheFlagPackageRefusesIsTheLineOfTheContract(t *testing.T) {
	w := newWorkspace(t)
	cases := []struct {
		name string
		args []string
		want *regexp.Regexp
	}{
		{"unknown option", append(w.args(nil), "-colour", "red"), regexp.MustCompile(`^factory-lens: usage: flag provided but not defined: -colour \(run with -h for the options\)\n$`)},
		{"unknown option without a value", append(w.args(nil), "--colour"), regexp.MustCompile(`^factory-lens: usage: flag provided but not defined: -colour \(run with -h for the options\)\n$`)},
		{"value that is not a number", append(w.args(nil), "-min-tasks-per-side", "many"), regexp.MustCompile(`^factory-lens: usage: invalid value "many" for flag -min-tasks-per-side: [^\n]* \(run with -h for the options\)\n$`)},
		{"value that is not a share", append(w.args(nil), "-unclassified-threshold", "half"), regexp.MustCompile(`^factory-lens: usage: invalid value "half" for flag -unclassified-threshold: [^\n]* \(run with -h for the options\)\n$`)},
		{"option without its value", []string{"-json"}, regexp.MustCompile(`^factory-lens: usage: flag needs an argument: -json \(run with -h for the options\)\n$`)},
		{"option with a line end in its name", append(w.args(nil), "-colour\nfactory-lens: wrote report.json and report.md"), regexp.MustCompile(`^factory-lens: usage: [^\n]* \(run with -h for the options\)\n$`)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			status := run(c.args, &out, &errOut)
			if status != exitUsage {
				t.Fatalf("status %d, want %d: %q", status, exitUsage, errOut.String())
			}
			if !c.want.MatchString(errOut.String()) {
				t.Fatalf("standard error\n  %q\ndoes not match\n  %s", errOut.String(), c.want)
			}
			if n := strings.Count(errOut.String(), "\n"); n != 1 {
				t.Fatalf("standard error holds %d line ends, want 1: %q", n, errOut.String())
			}
			if out.Len() != 0 || w.wrote() {
				t.Fatalf("standard output %q, or a report was written", out.String())
			}
		})
	}
}
