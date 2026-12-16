package input

import (
	"bytes"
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
	// The options hold the reading to the commits: no pager, no replaced objects, no signature checks and the usual
	// separator of trailers, whatever the configuration of the repository says.
	command := exec.Command("git", "--no-pager", "--no-replace-objects", "-c", "trailer.separators=:", "--git-dir="+gitDir,
		"log", "--ignore-missing", "--no-show-signature", "--encoding=UTF-8",
		"--format=%x1e%ct%x1f%(trailers:key="+trailerKey+",valueonly,unfold,separator=%x1f)", "HEAD", "--")
	var out bytes.Buffer
	command.Stdout = &out
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, &Refusal{File: dir, Reason: "the git history cannot be read"}
		}
		return nil, fmt.Errorf("git cannot be run: %w", err)
	}
	latest := map[string]time.Time{}
	for _, record := range strings.Split(out.String(), "\x1e") {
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
