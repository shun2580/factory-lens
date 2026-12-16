package input

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// factoryHistory makes, in the directory, the git repository of the made-up history of testdata/compare/history.stream.
func factoryHistory(t *testing.T, dir string) {
	t.Helper()
	stream, err := os.Open("../../testdata/compare/history.stream")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	load := exec.Command("git", "-C", dir, "fast-import", "--quiet")
	load.Stdin = stream
	for _, command := range []*exec.Cmd{exec.Command("git", "init", "-q", "-b", "main", dir), load} {
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v: %s", command.Args, err, out)
		}
	}
}

func unrecorded(ids ...string) []Improvement {
	var out []Improvement
	for _, id := range ids {
		out = append(out, Improvement{ID: id, TargetStage: "ci", Source: SourceNone})
	}
	return out
}

// TestStandInTimeIsTheLastCommitWithTheTrailer is the substitute time of the specification: the last commit that has the
// trailer of the improvement. Only the commits that can be reached from HEAD count, and only trailers.
func TestStandInTimeIsTheLastCommitWithTheTrailer(t *testing.T) {
	dir := t.TempDir()
	factoryHistory(t, dir)
	got := append(unrecorded("IMP-2", "IMP-3", "IMP-4"),
		Improvement{ID: "IMP-1", TargetStage: "ci", Time: "2026-01-01T00:00:00Z", Source: SourceRecorded})
	if err := standIns(dir, got); err != nil {
		t.Fatal(err)
	}
	want := []Improvement{
		{ID: "IMP-2", TargetStage: "ci", Time: "2026-02-20T00:00:00Z", Source: SourceSubstitute},
		{ID: "IMP-3", TargetStage: "ci", Time: "2026-02-22T00:00:00Z", Source: SourceSubstitute},
		{ID: "IMP-4", TargetStage: "ci", Source: SourceNone},
		{ID: "IMP-1", TargetStage: "ci", Time: "2026-01-01T00:00:00Z", Source: SourceRecorded},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v, want %+v", got, want)
	}
}

// TestRecordedTimeNeedsABasis holds that a time with no basis is not used: a basis that is blank or not known is none.
func TestRecordedTimeNeedsABasis(t *testing.T) {
	for _, basis := range []string{`""`, `"  "`, `"?"`, `"不明"`} {
		dir := copyInputs(t)
		edit(t, dir, "improvements.yaml", "    basis: https://github.com/example/alpha/pull/11\n", "    basis: "+basis+"\n")
		loaded, err := load(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := loaded.Improvements[0], (Improvement{ID: "IMP-1", TargetStage: "task_description", Source: SourceNone}); got != want {
			t.Errorf("basis %s: %+v, want %+v", basis, got, want)
		}
	}
}

// TestHistoryThatCannotBeReadIsRefused holds that a directory that is not itself a repository stops the run when a stand-in
// time is needed, also when a repository contains it, and that it is not read when no time is needed.
func TestHistoryThatCannotBeReadIsRefused(t *testing.T) {
	outer := t.TempDir()
	factoryHistory(t, outer)
	inner := filepath.Join(outer, "inner")
	if err := os.Mkdir(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	broken := t.TempDir()
	if err := os.Mkdir(filepath.Join(broken, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]string{inner: "is not a git repository", broken: "the git history cannot be read"} {
		err := standIns(dir, unrecorded("IMP-2"))
		if err == nil || !strings.HasSuffix(err.Error(), ": "+want) {
			t.Errorf("%s: %v, want %q", dir, err, want)
		}
		if err := standIns(dir, []Improvement{{ID: "IMP-1", Time: "2026-01-01T00:00:00Z", Source: SourceRecorded}}); err != nil {
			t.Errorf("%s: a run that needs no stand-in: %v", dir, err)
		}
	}
}
