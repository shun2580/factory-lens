package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/shun2580/factory-lens/internal/report"
	"github.com/shun2580/factory-lens/schema"
)

const exclusionFixtures = "../../testdata/exclusions"

// runExclusions runs the command on the made-up inputs of testdata/exclusions and returns the JSON report and the Markdown.
func runExclusions(t *testing.T) (document map[string]any, raw, markdown []byte) {
	t.Helper()
	dir := t.TempDir()
	options := []string{"-factory-history", dir, "-period-start", "2026-01-01T09:00:00+09:00", "-observed-as-of", "2026-03-31T00:00:00Z",
		"-json", filepath.Join(dir, "report.json"), "-markdown", filepath.Join(dir, "report.md")}
	for _, name := range []string{"measurement", "ledger", "escalations", "improvements"} {
		file := name + ".json"
		if name != "measurement" {
			file = name + ".yaml"
		}
		options = append(options, "-"+name, filepath.Join(exclusionFixtures, file))
	}
	var out, errOut bytes.Buffer
	if status := run(options, &out, &errOut); status != 0 {
		t.Fatalf("status %d: %s", status, errOut.String())
	}
	raw, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	markdown, err = os.ReadFile(filepath.Join(dir, "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(raw); err != nil {
		t.Fatalf("the report does not match the schema: %v", err)
	}
	if err := report.CheckOrder(raw); err != nil {
		t.Fatal(err)
	}
	if want, err := report.Markdown(raw); err != nil || !bytes.Equal(markdown, want) {
		t.Fatalf("the Markdown is not the one made from the JSON (%v)", err)
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	return document, raw, markdown
}

func short(ref any) string {
	m := ref.(map[string]any)
	return fmt.Sprintf("%s#%v", strings.TrimPrefix(m["repository"].(string), "example/"), m["issue_number"])
}

// TestTasksAreLeftOutAndCounted is acceptance criteria 5 and 6 of the specification: a task with several pull requests, a task
// outside the period and a task that was started before the period and ended in it are left out, and their number and their
// ids are in the report: in the list of exclusions, above the lead time table and in the Markdown.
func TestTasksAreLeftOutAndCounted(t *testing.T) {
	document, _, markdown := runExclusions(t)
	got := map[string]string{}
	for _, e := range document["exclusions"].([]any) {
		m := e.(map[string]any)
		got[short(m["task"])] = m["reason"].(string)
	}
	want := map[string]string{
		"alpha#5": "multiple_pull_requests", // criterion 5: two pull requests
		"gamma#5": "spans_period_start",     // started before the start, the state is not known and so is the end: two pull requests as well, the period comes first
		"gamma#3": "spans_period_start",     // started before the start, the time of the merge is not known: it is left out and is not a missing value
		"alpha#6": "outside_period",         // criterion 6: started and merged before the start
		"gamma#2": "outside_period",         // started and closed before the start
		"gamma#4": "outside_period",         // two pull requests as well: the period comes first
		"alpha#7": "spans_period_start",     // criterion 6: started before the start and merged after it
		"alpha#9": "spans_period_start",     // merged at the very start
		"gamma#1": "spans_period_start",     // started before the start and still open
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("exclusions %v, want %v", got, want)
	}
	tasks := map[string]bool{}
	for _, e := range document["tasks"].([]any) {
		tasks[short(e.(map[string]any)["ref"])] = true
	}
	for id := range want {
		if tasks[id] {
			t.Errorf("%s is left out and is also in the list of tasks", id)
		}
	}
	lead := document["tables"].(map[string]any)["lead_time"].(map[string]any)
	if g := lead["gaps"].(map[string]any)["excluded"]; g != float64(len(want)) {
		t.Errorf("the lead time table says %v excluded, want %d", g, len(want))
	}
	text := string(markdown)
	if !strings.Contains(text, "除外したタスク: 9 件") {
		t.Error("the Markdown does not say how many tasks are left out")
	}
	for id, reason := range want {
		if !strings.Contains(text, "[example/"+id+"]") {
			t.Errorf("the Markdown does not name %s", id)
		}
		// The Markdown writes an underscore of a text behind a backslash.
		if !strings.Contains(text, strings.ReplaceAll(reason, "_", `\_`)) {
			t.Errorf("the Markdown does not hold the reason %s", reason)
		}
	}
}

// TestTasksClosedWithoutAMergeAreNotInTheLeadTime is acceptance criterion 7.
func TestTasksClosedWithoutAMergeAreNotInTheLeadTime(t *testing.T) {
	document, _, markdown := runExclusions(t)
	lead := document["tables"].(map[string]any)["lead_time"].(map[string]any)
	counted := map[string]any{}
	for _, e := range lead["tasks"].([]any) {
		m := e.(map[string]any)
		counted[short(m["task"])] = m["lead_time_seconds"]
	}
	for _, closed := range []string{"alpha#4", "beta#5"} {
		if _, in := counted[closed]; in {
			t.Errorf("%s was closed without a merge and has a lead time", closed)
		}
	}
	closed := lead["closed_unmerged"].(map[string]any)
	var ids []string
	for _, ref := range closed["tasks"].([]any) {
		ids = append(ids, short(ref))
	}
	if closed["count"] != float64(2) || !reflect.DeepEqual(ids, []string{"alpha#4", "beta#5"}) {
		t.Errorf("closed without a merge: %v %v, want 2 tasks alpha#4 and beta#5", closed["count"], ids)
	}
	// The open task has no lead time and is not a task that was closed.
	if _, in := counted["beta#4"]; in || strings.Contains(strings.Join(ids, " "), "beta#4") {
		t.Error("an open task is in the lead time table")
	}
	// The median is of the lead times that are known: 3600 21600 36000 108000 172800.
	if lead["median_seconds"] != float64(36000) {
		t.Errorf("median %v, want 36000", lead["median_seconds"])
	}
	if !strings.Contains(string(markdown), "マージされずに閉じたタスク(計算から除外): 2 件") {
		t.Error("the Markdown does not say how many tasks were closed without a merge")
	}
}

// TestMissingValuesAreCountedAndNotZero is acceptance criterion 2 for the values that this version reads: the times and the
// state of a task.
func TestMissingValuesAreCountedAndNotZero(t *testing.T) {
	document, raw, markdown := runExclusions(t)
	var entries []string
	for _, e := range document["missing"].([]any) {
		m := e.(map[string]any)
		if m["reason"] != "unknown_value" {
			t.Errorf("the reason of %v is %v", m["field"], m["reason"])
		}
		entries = append(entries, short(m["task"])+" "+m["field"].(string))
	}
	want := []string{"beta#1 created_at", "beta#2 merged_at", "beta#3 state", "beta#5 created_at"}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("missing %v, want %v", entries, want)
	}
	lead := document["tables"].(map[string]any)["lead_time"].(map[string]any)
	if g := lead["gaps"].(map[string]any)["missing"]; g != float64(3) {
		t.Errorf("the lead time table counts %v missing values, want 3 (the state is not a value that it reads)", g)
	}
	for _, e := range lead["tasks"].([]any) {
		m := e.(map[string]any)
		switch id, seconds := short(m["task"]), m["lead_time_seconds"]; id {
		case "beta#1", "beta#2":
			if object, ok := seconds.(map[string]any); !ok || object["status"] != "missing" {
				t.Errorf("%s: the lead time is %v, want a missing value", id, seconds)
			}
		default:
			if n, ok := seconds.(float64); !ok || n <= 0 {
				t.Errorf("%s: the lead time is %v", id, seconds)
			}
		}
	}
	// The task whose address is not known has the address of its issue; the task whose state is not known is in no list.
	for _, e := range document["tasks"].([]any) {
		m := e.(map[string]any)
		if short(m["ref"]) == "beta#3" {
			t.Error("a task whose state is not known is in the list of tasks")
		}
		if short(m["ref"]) == "gamma#6" && m["ref"].(map[string]any)["url"] != "https://github.com/example/gamma/issues/6" {
			t.Errorf("address %v", m["ref"])
		}
	}
	if !strings.Contains(string(markdown), "欠測の記録: 4 件") || !strings.Contains(string(markdown), `欠測(unknown\_value)`) {
		t.Error("the Markdown does not show the missing values")
	}
	if bytes.Contains(raw, []byte("null")) {
		t.Error("the report holds a null")
	}
}
