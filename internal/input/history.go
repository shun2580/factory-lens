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

// The limits on the git command: the time that it may run and the bytes of its standard output that are accepted. They are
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

// gitArguments is the whole list of arguments of the one git command. Only the directory of the repository differs from run
// to run, and it is inside --git-dir=, so it is never read as an option. The settings hold git to the reading of the commits
// whatever the configuration of the repository says: no pager, no replaced objects, no connection and no fetch, no file
// system monitor, no signature checks and the usual separator of trailers.
func gitArguments(gitDir string) []string {
	return []string{"--no-pager", "--no-replace-objects",
		"-c", "protocol.allow=never", "-c", "core.fsmonitor=false", "-c", "log.showSignature=false", "-c", "trailer.separators=:",
		"--git-dir=" + gitDir,
		"log", "--ignore-missing", "--no-show-signature", "--encoding=UTF-8",
		"--format=%x1e%ct%x1f%(trailers:key=" + trailerKey + ",valueonly,unfold,separator=%x1f)", "HEAD", "--"}
}

// gitEnvironment is the whole environment of git. Of the parent only PATH is passed: no HOME and no other GIT_* variable.
// The configuration of the system and of the user is not read.
func gitEnvironment() []string {
	return []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1"}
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
// contains the directory.
func trailerTimes(dir string) (map[string]time.Time, error) {
	gitDir := filepath.Join(dir, ".git")
	if _, err := os.Stat(gitDir); errors.Is(err, fs.ErrNotExist) {
		gitDir = dir
		if _, err := os.Stat(filepath.Join(dir, "HEAD")); err != nil {
			return nil, &Refusal{File: dir, Reason: "is not a git repository"}
		}
	}
	out, err := gitLog(dir, gitDir)
	if err != nil {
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

// gitLog runs git and gives all of its standard output, or no part of it. A git that does not end in time or writes more than
// the cap is a fault, as is a git that cannot be started; a git that ends with a failure is a refusal. Its standard input is
// the null device, as no Stdin is set, and its standard error is discarded, as no Stderr is set.
func gitLog(dir, gitDir string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeLimit)
	defer cancel()
	command := exec.CommandContext(ctx, "git", gitArguments(gitDir)...)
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
		return "", &Refusal{File: dir, Reason: "the git history cannot be read"}
	case err != nil:
		return "", fmt.Errorf("git cannot be run: %w", err)
	}
	return out.held.String(), nil
}
