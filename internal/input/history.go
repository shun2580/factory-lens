package input

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// trailerKey is the trailer of a commit of the factory that names an improvement (the section on inputs).
const trailerKey = "Improvement"

// The limits on git: the time that its commands may run together and the bytes of the standard output of each that are accepted. They are
// variables only so that a test can shorten them.
var (
	gitTimeLimit = time.Minute
	gitOutputCap = 16 << 20
)

// gitWaitDelay is how long the output of git is still waited for after git has ended or was stopped at the time limit.
const gitWaitDelay = 5 * time.Second

// cappedOutput holds the standard output of git up to the cap. A write that would go over it fails and is noted.
type cappedOutput struct {
	held bytes.Buffer
	cap  int
	over bool
}

func (c *cappedOutput) Write(p []byte) (int, error) {
	if len(p) > c.cap-c.held.Len() {
		c.over = true
		return 0, errors.New("the output of git is over the cap")
	}
	return c.held.Write(p)
}

// gitCommonArguments is the head of the list of arguments of every git command. Only the directory of the repository differs
// from run to run, and it is inside --git-dir=, so it is never read as an option. The settings hold git to the reading of the
// commits whatever the configuration of the repository says: no pager, no replaced objects, no connection and no fetch, no
// file system monitor, no signature checks and the usual separator of trailers.
func gitCommonArguments(gitDir string) []string {
	return []string{"--no-pager", "--no-replace-objects",
		"-c", "protocol.allow=never", "-c", "core.fsmonitor=false", "-c", "log.showSignature=false", "-c", "trailer.separators=:",
		"--git-dir=" + gitDir}
}

// gitHeadArguments is the whole list of arguments of the first git command, which tells whether HEAD names an object.
func gitHeadArguments(gitDir string) []string {
	return append(gitCommonArguments(gitDir), "rev-parse", "--verify", "--quiet", "HEAD")
}

// gitNoCommitArguments is the whole list of arguments of the second git command when HEAD names no object. It tells a history
// with no commit from one that git cannot read.
func gitNoCommitArguments(gitDir string) []string {
	return append(gitCommonArguments(gitDir), "rev-list", "--all", "--max-count=1", "--")
}

// gitArguments is the whole list of arguments of the second git command when HEAD names an object, the reading of the history.
func gitArguments(gitDir string) []string {
	return append(gitCommonArguments(gitDir), "log", "--no-show-signature", "--encoding=UTF-8",
		"--format=%x1e%ct%x1f%(trailers:key="+trailerKey+",valueonly,unfold,separator=%x1f)", "HEAD", "--")
}

// gitEnvironment is the whole environment of git. Of the parent only PATH is passed: no HOME and no other GIT_* variable.
// The configuration of the system and of the user is not read, and the empty GIT_ALLOW_PROTOCOL allows no transport whatever
// the configuration of the repository says.
func gitEnvironment() []string {
	return []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL="}
}

// standIns gives each improvement that has no recorded time the time of the last commit that has its trailer: the latest
// commit time among the commits that can be reached from HEAD. The history is read only when an improvement needs it, so a
// run whose records all have a time does not depend on it.
func standIns(dir string, improvements []Improvement) error {
	needed := false
	for _, improvement := range improvements {
		needed = needed || improvement.Source == SourceNone
	}
	if !needed {
		return nil
	}
	latest, err := trailerTimes(dir)
	if err != nil {
		return err
	}
	for i := range improvements {
		if at, found := latest[improvements[i].ID]; found && improvements[i].Source == SourceNone {
			improvements[i].Time, improvements[i].Source = at.UTC().Format("2006-01-02T15:04:05Z"), SourceSubstitute
		}
	}
	return nil
}

// trailerTimes reads, for each value of the trailer, the latest commit time of the commits that have it. The directory has to
// be a repository itself, with a .git in it or bare: git is told where it is, so that it never reads a repository that only
// contains the directory. A history with no commit gives no time; a HEAD that names no object is not enough to tell that it
// has none. One time limit holds both git commands together.
func trailerTimes(dir string) (map[string]time.Time, error) {
	gitDir := filepath.Join(dir, ".git")
	if _, err := os.Stat(gitDir); errors.Is(err, fs.ErrNotExist) {
		gitDir = dir
		if _, err := os.Stat(filepath.Join(dir, "HEAD")); err != nil {
			return nil, &Refusal{File: dir, Reason: "is not a git repository"}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeLimit)
	defer cancel()
	unreadable := &Refusal{File: dir, Reason: "the git history cannot be read"}
	var exit *exec.ExitError
	// With --quiet, the status 1 of rev-parse says only that HEAD names no object. A branch whose ref git cannot read gives it
	// too, so rev-list over all refs decides: only when it ends with status 0 is this a history with no commit.
	_, err := runGit(ctx, gitHeadArguments(gitDir))
	switch {
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		_, err := runGit(ctx, gitNoCommitArguments(gitDir))
		switch {
		case errors.As(err, &exit):
			return nil, unreadable
		case err != nil:
			return nil, err
		}
		return map[string]time.Time{}, nil
	case errors.As(err, &exit):
		return nil, unreadable
	case err != nil:
		return nil, err
	}
	out, err := runGit(ctx, gitArguments(gitDir))
	switch {
	case errors.As(err, &exit):
		return nil, unreadable
	case err != nil:
		return nil, err
	}
	latest := map[string]time.Time{}
	for _, record := range strings.Split(out, "\x1e") {
		fields := strings.Split(strings.TrimRight(record, "\n"), "\x1f")
		if len(fields) < 2 {
			continue
		}
		seconds, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			return nil, &Refusal{File: dir, Reason: "the git history cannot be read"}
		}
		for _, value := range fields[1:] {
			id, at := strings.TrimSpace(value), time.Unix(seconds, 0)
			if last, found := latest[id]; id != "" && (!found || at.After(last)) {
				latest[id] = at
			}
		}
	}
	return latest, nil
}

// runGit runs git once and gives all of its standard output, or no part of it. A git that does not end in time or writes more
// than the cap is a fault, as is a git that cannot be started; a git that ends with a failure gives its *exec.ExitError, which
// the caller reads. Its standard input is the null device, as no Stdin is set, and its standard error is discarded, as no
// Stderr is set.
func runGit(ctx context.Context, arguments []string) (string, error) {
	command := exec.CommandContext(ctx, "git", arguments...)
	command.Env = gitEnvironment()
	command.WaitDelay = gitWaitDelay
	out := &cappedOutput{cap: gitOutputCap}
	command.Stdout = out
	err := command.Run()
	// The cap and the time limit come first: a git that they stopped also ends with a failure, which is not what happened.
	var exit *exec.ExitError
	switch {
	case out.over:
		return "", fmt.Errorf("the output of git is over %d bytes", out.cap)
	case ctx.Err() != nil:
		return "", fmt.Errorf("git did not finish within %s", gitTimeLimit)
	case errors.As(err, &exit):
		return "", exit
	case err != nil:
		return "", fmt.Errorf("git cannot be run: %w", err)
	}
	return out.held.String(), nil
}
