package input

import (
	"reflect"
	"testing"
)

// TestLabelsOfATaskAreRead holds that the report is handed the labels of each task as the measurement writes them, in its
// order and with their letter case.
func TestLabelsOfATaskAreRead(t *testing.T) {
	loaded, err := load("../../testdata/verification")
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64][]string{}
	for _, task := range loaded.Tasks {
		got[task.IssueNumber] = task.Labels
	}
	want := map[int64][]string{
		1: nil,
		2: {"bug", "factory-trial"},
		3: {"factory-trial"},
		4: {"factory-trial"},
		5: nil,
		6: {"Factory-Trial", "factory-trial-notes", "trial"},
		7: {"verification"},
		8: {"factory-trial"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("labels %v, want %v", got, want)
	}
}
