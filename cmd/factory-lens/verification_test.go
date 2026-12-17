package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// runVerification runs the command on the made-up inputs of testdata/verification with the options that are added.
func runVerification(t *testing.T, more ...string) (status int, document map[string]any, markdown, stderr string) {
	t.Helper()
	dir := t.TempDir()
	in := "../../testdata/verification"
	options := []string{"-measurement", filepath.Join(in, "measurement.json"), "-ledger", filepath.Join(in, "ledger.yaml"),
		"-escalations", filepath.Join(in, "escalations.yaml"), "-improvements", filepath.Join(in, "improvements.yaml"),
		"-factory-history", dir, "-period-start", "2026-01-01T09:00:00+09:00", "-observed-as-of", "2026-03-31T00:00:00Z",
		"-json", filepath.Join(dir, "report.json"), "-markdown", filepath.Join(dir, "report.md")}
	var out, errOut bytes.Buffer
	status = run(append(options, more...), &out, &errOut)
	if status != 0 {
		if _, err := os.Stat(filepath.Join(dir, "report.json")); err == nil {
			t.Error("a report was written by a run that did not end with 0")
		}
		return status, nil, "", errOut.String()
	}
	raw, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(dir, "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	return status, document, string(text), errOut.String()
}

// leftOut writes the exclusions of a report as the number of each task and its reason.
func leftOut(document map[string]any) []string {
	var out []string
	for _, e := range document["exclusions"].([]any) {
		m := e.(map[string]any)
		out = append(out, short(m["task"])+" "+m["reason"].(string))
	}
	return out
}

// TestVerificationTasksAreLeftOutAndCounted is the part of the definition of a task in the specification that is about the
// label of a task made to verify the factory: such tasks are left out, and their number and ids are in the report.
func TestVerificationTasksAreLeftOutAndCounted(t *testing.T) {
	status, document, markdown, stderr := runVerification(t, "-verification-label", "factory-trial")
	if status != 0 {
		t.Fatalf("status %d: %s", status, stderr)
	}
	want := []string{"alpha#2 verification_label", "alpha#3 verification_label", "alpha#4 outside_period",
		"alpha#5 multiple_pull_requests", "alpha#8 verification_label"}
	if got := leftOut(document); !reflect.DeepEqual(got, want) {
		t.Fatalf("exclusions %v, want %v", got, want)
	}
	var events []string
	for _, e := range document["events"].([]any) {
		m := e.(map[string]any)
		events = append(events, short(m["task"])+" "+m["event_id"].(string))
	}
	if want := []string{"alpha#1 t1-terminal", "alpha#1 t1-review", "alpha#1 t1-ci", "alpha#1 esc-1"}; !reflect.DeepEqual(events, want) {
		t.Errorf("events %v, want %v: no event of a task that is left out is counted", events, want)
	}
	for name, table := range document["tables"].(map[string]any) {
		if g := table.(map[string]any)["gaps"].(map[string]any)["excluded"]; g != float64(5) {
			t.Errorf("%s says %v excluded, want 5", name, g)
		}
	}
	if !strings.Contains(markdown, "除外したタスク: 5 件") || !strings.Contains(markdown, `verification\_label`) {
		t.Error("the Markdown does not say how many tasks are left out, or why")
	}
	for _, id := range []string{"example/alpha#2", "example/alpha#3", "example/alpha#8"} {
		if !strings.Contains(markdown, "["+id+"]") {
			t.Errorf("the Markdown does not name %s", id)
		}
	}
}

// TestNoTaskIsLeftOutForALabelWithoutTheOption holds that the option has no default: without it the tasks that carry a
// label are read as any other task, whatever the label is called.
func TestNoTaskIsLeftOutForALabelWithoutTheOption(t *testing.T) {
	status, document, _, stderr := runVerification(t)
	if status != 0 {
		t.Fatalf("status %d: %s", status, stderr)
	}
	want := []string{"alpha#3 multiple_pull_requests", "alpha#4 outside_period", "alpha#5 multiple_pull_requests"}
	if got := leftOut(document); !reflect.DeepEqual(got, want) {
		t.Fatalf("exclusions %v, want %v", got, want)
	}
}

func TestEmptyVerificationLabelIsRefused(t *testing.T) {
	status, _, _, stderr := runVerification(t, "-verification-label", "")
	if status != 2 || !strings.HasPrefix(stderr, "factory-lens: usage: ") || !strings.Contains(stderr, "the name of the label is empty") ||
		strings.Count(stderr, "\n") != 1 {
		t.Fatalf("status %d, standard error %q", status, stderr)
	}
}
