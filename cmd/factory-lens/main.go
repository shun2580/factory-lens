// Command factory-lens reads the records of a factory run and writes a report of which step to improve next, as JSON
// and as Markdown. The specification is docs/spec.md.
//
// This version reads the four input files and checks them, and writes the report: the conditions of the run, the tasks that
// are left out of the report (several pull requests, outside the period, spanning its start, and, when
// -verification-label names one, the label of a task made to verify the factory), the values that the records do
// not give, the lead times, the events with their cause stage from the manual ledger, the tables of the stages, the kinds of
// the interventions and the passes on a rerun, the share of fixes after a merge, and the tasks before and after each
// improvement. The git history of the factory is read, with the git command, for an improvement that has no recorded time.
//
// Exit status:
//
//	0  the report is written
//	1  an input is refused (the reason is one line on standard error), and nothing is written
//	2  the command line is wrong
//	3  a fault of the command: the report that it made does not match its own checks, or a file could not be written
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/shun2580/factory-lens/internal/input"
	"github.com/shun2580/factory-lens/internal/report"
	"github.com/shun2580/factory-lens/internal/timeutil"
	"github.com/shun2580/factory-lens/schema"
)

// Exit statuses.
const (
	exitOK      = 0
	exitRefused = 1
	exitUsage   = 2
	exitFault   = 3
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// frame makes the JSON report. It is a variable so that a test can hand the command a report that breaks the checks that
// stand between the report and the file.
var frame = report.Frame

type options struct {
	paths                     input.Paths
	jsonOut, markdownOut      string
	periodStart, observedAsOf string
	verificationLabel         string
	unclassifiedThreshold     float64
	minTasksPerSide           int
}

func run(args []string, stdout, stderr io.Writer) int {
	var o options
	flags := flag.NewFlagSet("factory-lens", flag.ContinueOnError)
	// The flag package writes nothing of its own on a refused command line: every status 2 is the one line that usage writes.
	flags.SetOutput(io.Discard)
	flags.StringVar(&o.paths.Measurement, "measurement", "", "measurement JSON `file` (required)")
	flags.StringVar(&o.paths.Ledger, "ledger", "", "manual classification ledger `file`, YAML (required)")
	flags.StringVar(&o.paths.Escalations, "escalations", "", "escalation records `file`, YAML (required)")
	flags.StringVar(&o.paths.Improvements, "improvements", "", "improvement records `file`, YAML (required)")
	flags.StringVar(&o.paths.FactoryHistory, "factory-history", "", "git history of the factory, a `directory` (required)")
	flags.StringVar(&o.periodStart, "period-start", "", "start of the measured period, RFC 3339 `time` (required)")
	flags.StringVar(&o.observedAsOf, "observed-as-of", "", "time up to which the 30 days after a merge are counted, RFC 3339 `time` (required)")
	flags.StringVar(&o.jsonOut, "json", "", "`file` to write the JSON report to (required)")
	flags.StringVar(&o.markdownOut, "markdown", "", "`file` to write the Markdown report to (required)")
	flags.Float64Var(&o.unclassifiedThreshold, "unclassified-threshold", 0.2, "share of unclassified events above which no ratio is shown, from 0 to 1")
	flags.IntVar(&o.minTasksPerSide, "min-tasks-per-side", 5, "fewest tasks on each side of a before and after comparison, 1 or more")
	// No default: without the option no task is left out for a label. An empty name is refused, so that a variable that is
	// not set does not pass for a run with no label.
	flags.Func("verification-label", "`name` of the label of a task made to verify the factory, to leave such tasks out", func(name string) error {
		if name == "" {
			return errors.New("the name of the label is empty")
		}
		o.verificationLabel = name
		return nil
	})
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			// -h is not a refusal: the list of options is what it asks for.
			flags.SetOutput(stderr)
			fmt.Fprintf(stderr, "Usage of %s:\n", flags.Name())
			flags.PrintDefaults()
			return exitOK
		}
		return usage(stderr, "%s", lineEnds.Replace(err.Error()))
	}
	if flags.NArg() > 0 {
		return usage(stderr, "no argument is expected, only options: %q", flags.Arg(0))
	}
	for _, required := range []struct{ name, value string }{
		{"measurement", o.paths.Measurement}, {"ledger", o.paths.Ledger}, {"escalations", o.paths.Escalations},
		{"improvements", o.paths.Improvements}, {"factory-history", o.paths.FactoryHistory},
		{"period-start", o.periodStart}, {"observed-as-of", o.observedAsOf}, {"json", o.jsonOut}, {"markdown", o.markdownOut},
	} {
		if required.value == "" {
			return usage(stderr, "-%s is required", required.name)
		}
	}
	if o.jsonOut == o.markdownOut {
		return usage(stderr, "-json and -markdown name the same file")
	}
	if !(o.unclassifiedThreshold >= 0 && o.unclassifiedThreshold <= 1) {
		return usage(stderr, "-unclassified-threshold must be from 0 to 1")
	}
	if o.minTasksPerSide < 1 {
		return usage(stderr, "-min-tasks-per-side must be 1 or more")
	}
	periodStart, err := timeutil.UTC(o.periodStart)
	if err != nil {
		return usage(stderr, "-period-start: %v", err)
	}
	observedAsOf, err := timeutil.UTC(o.observedAsOf)
	if err != nil {
		return usage(stderr, "-observed-as-of: %v", err)
	}

	loaded, err := input.Load(o.paths)
	var refusal *input.Refusal
	switch {
	case errors.As(err, &refusal):
		fmt.Fprintf(stderr, "factory-lens: refused: %v\n", refusal)
		return exitRefused
	case err != nil:
		return fault(stderr, "%v", err)
	}

	document, err := frame(report.Conditions{
		MeasurementPath: o.paths.Measurement, MeasurementVersion: loaded.MeasurementVersion,
		LedgerPath: o.paths.Ledger, LedgerVersion: loaded.LedgerVersion,
		EscalationsPath: o.paths.Escalations, EscalationsVersion: loaded.EscalationsVersion,
		ImprovementsPath: o.paths.Improvements, ImprovementsVersion: loaded.ImprovementsVersion,
		FactoryHistoryPath:         o.paths.FactoryHistory,
		CountingRulesVersion:       loaded.CountingRulesVersion,
		Tasks:                      loaded.Tasks,
		Ledger:                     loaded.Ledger,
		Escalations:                loaded.Escalations,
		Improvements:               loaded.Improvements,
		UnclassifiedRatioThreshold: o.unclassifiedThreshold, MinTasksPerSide: o.minTasksPerSide,
		PeriodStart: periodStart, ObservedAsOf: observedAsOf, VerificationLabel: o.verificationLabel,
	})
	if err != nil {
		return fault(stderr, "the report could not be made: %v", err)
	}
	// The command writes nothing that does not match the schema and the order of the specification.
	if err := schema.Validate(document); err != nil {
		return fault(stderr, "the report does not match the schema: %v", err)
	}
	if err := report.CheckOrder(document); err != nil {
		return fault(stderr, "%v", err)
	}
	markdown, err := report.Markdown(document)
	if err != nil {
		return fault(stderr, "%v", err)
	}
	if err := os.WriteFile(o.jsonOut, document, 0o644); err != nil {
		return fault(stderr, "the JSON report could not be written: %v", err)
	}
	if err := os.WriteFile(o.markdownOut, markdown, 0o644); err != nil {
		return fault(stderr, "the Markdown report could not be written: %v", err)
	}
	fmt.Fprintf(stdout, "factory-lens: wrote %s and %s\n", o.jsonOut, o.markdownOut)
	return exitOK
}

// lineEnds keeps a text of the command line on one line: a name of an option may hold a line end.
var lineEnds = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

func usage(stderr io.Writer, format string, args ...any) int {
	fmt.Fprintf(stderr, "factory-lens: usage: "+format+" (run with -h for the options)\n", args...)
	return exitUsage
}

// fault writes one line: the error of the system may name a path of the command line, and a path can hold a line end or another
// control character, so the line is written with every control character as a visible escape, as the line of a refusal is.
func fault(stderr io.Writer, format string, args ...any) int {
	fmt.Fprintf(stderr, "factory-lens: fault: %s\n", input.Visible(fmt.Sprintf(format, args...)))
	return exitFault
}
