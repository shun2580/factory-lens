package input

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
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
// time is needed, also when a repository contains it, or whose HEAD names an object that git cannot read, or whose branch ref
// git cannot read, and that it is not read when no time is needed.
func TestHistoryThatCannotBeReadIsRefused(t *testing.T) {
	outer := t.TempDir()
	factoryHistory(t, outer)
	inner, err := os.MkdirTemp(outer, "inner")
	if err != nil {
		t.Fatal(err)
	}
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, ".git"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	missing := t.TempDir()
	factoryHistory(t, missing)
	if err := os.WriteFile(filepath.Join(missing, ".git", "HEAD"), []byte(strings.Repeat("1", 40)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A ref of the branch that holds no object id, or nothing: HEAD then names no object, as in a history with no commit.
	garbled, empty := t.TempDir(), t.TempDir()
	for dir, content := range map[string][]byte{garbled: []byte("zz\n"), empty: nil} {
		factoryHistory(t, dir)
		ref := filepath.Join(dir, ".git", "refs", "heads", "main")
		// The ref has to be a file of its own, not a line of packed-refs, or writing it would not be what is tried here.
		if _, err := os.Stat(ref); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ref, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for dir, want := range map[string]string{inner: "is not a git repository", broken: "the git history cannot be read",
		missing: "the git history cannot be read", garbled: "the git history cannot be read", empty: "the git history cannot be read"} {
		err := standIns(dir, unrecorded("IMP-2"))
		if err == nil || !strings.HasSuffix(err.Error(), ": "+want) {
			t.Errorf("%s: %v, want %q", dir, err, want)
		}
		if err := standIns(dir, []Improvement{{ID: "IMP-1", Time: "2026-01-01T00:00:00Z", Source: SourceRecorded}}); err != nil {
			t.Errorf("%s: a run that needs no stand-in: %v", dir, err)
		}
	}
}

// TestHistoryWithNoCommitGivesNoStandIn holds that a repository with no commit is read: it gives no stand-in time.
func TestHistoryWithNoCommitGivesNoStandIn(t *testing.T) {
	dir := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", "-b", "main", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	got := unrecorded("IMP-2")
	if err := standIns(dir, got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, unrecorded("IMP-2")) {
		t.Fatalf("%+v, want no stand-in time", got)
	}
}

// TestStandInTimeIsNotMovedByTheEnvironmentOfTheParent holds that a GIT_* variable of the parent does not reach git: with
// an empty object directory named by the parent the history is still read.
func TestStandInTimeIsNotMovedByTheEnvironmentOfTheParent(t *testing.T) {
	dir := t.TempDir()
	factoryHistory(t, dir)
	t.Setenv("GIT_OBJECT_DIRECTORY", t.TempDir())
	got := unrecorded("IMP-2")
	if err := standIns(dir, got); err != nil {
		t.Fatal(err)
	}
	if want := (Improvement{ID: "IMP-2", TargetStage: "ci", Time: "2026-02-20T00:00:00Z", Source: SourceSubstitute}); got[0] != want {
		t.Fatalf("%+v, want %+v", got[0], want)
	}
}

// TestGitArgumentsHoldTheSettingsOfTheRule holds the settings of the three lists of arguments of git: the ones of git itself
// before the subcommand, the ones of each subcommand after it.
func TestGitArgumentsHoldTheSettingsOfTheRule(t *testing.T) {
	for _, list := range []struct {
		subcommand string
		got        []string
		own        []string
	}{
		{"rev-parse", gitHeadArguments("repository/.git"), []string{"--verify", "--quiet", "HEAD"}},
		{"rev-list", gitNoCommitArguments("repository/.git"), []string{"--all", "--max-count=1"}},
		{"log", gitArguments("repository/.git"), []string{"--no-show-signature"}},
	} {
		at := slices.Index(list.got, list.subcommand)
		if at < 0 {
			t.Fatalf("no %s in %q", list.subcommand, list.got)
		}
		before, after := list.got[:at], list.got[at:]
		for _, option := range []string{"--no-pager", "--no-replace-objects", "--git-dir=repository/.git"} {
			if !slices.Contains(before, option) {
				t.Errorf("%s is not before %s in %q", option, list.subcommand, list.got)
			}
		}
		for _, setting := range []string{"protocol.allow=never", "core.fsmonitor=false", "log.showSignature=false"} {
			if i := slices.Index(before, setting); i < 1 || before[i-1] != "-c" {
				t.Errorf("-c %s is not before %s in %q", setting, list.subcommand, list.got)
			}
		}
		for _, option := range list.own {
			if !slices.Contains(after, option) {
				t.Errorf("%s is not after %s in %q", option, list.subcommand, list.got)
			}
		}
		if slices.Contains(list.got, "--ignore-missing") {
			t.Errorf("--ignore-missing is in %q", list.got)
		}
	}
}

// TestGitEnvironmentPassesNothingElseOfTheParent holds the whole environment of git: of the parent only PATH.
func TestGitEnvironmentPassesNothingElseOfTheParent(t *testing.T) {
	for _, name := range []string{"GIT_DIR", "GIT_OBJECT_DIRECTORY", "GIT_CONFIG_COUNT", "HOME"} {
		t.Setenv(name, "of-the-parent")
	}
	want := []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL="}
	if got := gitEnvironment(); !reflect.DeepEqual(got, want) {
		t.Fatalf("%q, want %q", got, want)
	}
}

// faultOfStandIn holds that the run for a stand-in time ends with a fault and not a refusal, and that nothing is taken from
// the history.
func faultOfStandIn(t *testing.T, dir, want string) {
	t.Helper()
	got := unrecorded("IMP-2", "IMP-3")
	err := standIns(dir, got)
	var refusal *Refusal
	if err == nil || errors.As(err, &refusal) || err.Error() != want {
		t.Errorf("%v, want the fault %q", err, want)
	}
	if !reflect.DeepEqual(got, unrecorded("IMP-2", "IMP-3")) {
		t.Errorf("a part of the output was used: %+v", got)
	}
}

// TestGitThatDoesNotEndInTimeIsAFault holds the time limit, with a git on PATH that only sleeps.
func TestGitThatDoesNotEndInTimeIsAFault(t *testing.T) {
	dir := t.TempDir()
	factoryHistory(t, dir)
	tools := t.TempDir()
	if err := os.WriteFile(filepath.Join(tools, "git"), []byte("#!/bin/sh\nexec sleep 30\n"), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	limit := gitTimeLimit
	t.Cleanup(func() { gitTimeLimit = limit })
	gitTimeLimit = 100 * time.Millisecond
	faultOfStandIn(t, dir, "git did not finish within 100ms")
}

// TestGitOutputOverTheCapIsAFaultAndIsNotUsed holds the cap on the output, with the made-up history.
func TestGitOutputOverTheCapIsAFaultAndIsNotUsed(t *testing.T) {
	dir := t.TempDir()
	factoryHistory(t, dir)
	limit := gitOutputCap
	t.Cleanup(func() { gitOutputCap = limit })
	gitOutputCap = 8
	faultOfStandIn(t, dir, "the output of git is over 8 bytes")
}
