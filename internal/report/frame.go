// Package report builds the JSON report of factory-lens and makes the Markdown report from it.
//
// The shape of the JSON is schema/report.schema.json. The conditions of the run are written in full. Of what is counted, this
// version reads the tasks and their events: it leaves out the tasks that the specification leaves out, lists the values that
// the records do not give, gives the lead times, classifies the events with the manual ledger, gives the tables of the
// stages, the kinds and the passes on a rerun, gives the share of fixes after a merge, and puts the tasks before and after
// each improvement side by side.
package report

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/shun2580/factory-lens/internal/input"
)

// Conditions are the conditions of one run, as the report writes them first.
type Conditions struct {
	MeasurementPath, MeasurementVersion   string
	LedgerPath, LedgerVersion             string
	EscalationsPath, EscalationsVersion   string
	ImprovementsPath, ImprovementsVersion string
	FactoryHistoryPath                    string
	CountingRulesVersion                  string
	Tasks                                 []input.Task // as the measurement gives them
	Ledger                                []input.LedgerEntry
	Escalations                           []input.Escalation
	Improvements                          []input.Improvement
	UnclassifiedRatioThreshold            float64
	MinTasksPerSide                       int
	PeriodStart, ObservedAsOf             string // RFC 3339 in UTC, written with Z
	VerificationLabel                     string // empty: no task is left out for a label
}

type versioned struct {
	Path          string `json:"path"`
	SchemaVersion string `json:"schema_version"`
}

type document struct {
	ReportVersion  int            `json:"report_version"`
	Run            run            `json:"run"`
	Classification classification `json:"classification"`
	Exclusions     []exclusion    `json:"exclusions"`
	Missing        []missingEntry `json:"missing"`
	Tables         tables         `json:"tables"`
	Comparisons    any            `json:"comparisons"`
	Events         []event        `json:"events"`
	Tasks          []taskEntry    `json:"tasks"`
}

type run struct {
	Inputs               inputs     `json:"inputs"`
	CountingRulesVersion string     `json:"counting_rules_version"`
	Thresholds           thresholds `json:"thresholds"`
	Period               period     `json:"period"`
	ObservedAsOf         string     `json:"observed_as_of"`
}

type inputs struct {
	Measurement    versioned `json:"measurement"`
	Ledger         versioned `json:"ledger"`
	Escalations    versioned `json:"escalations"`
	Improvements   versioned `json:"improvements"`
	FactoryHistory struct {
		Path string `json:"path"`
	} `json:"factory_history"`
}

type thresholds struct {
	UnclassifiedRatio float64 `json:"unclassified_ratio"`
	MinTasksPerSide   int     `json:"min_tasks_per_side"`
}

type period struct {
	Start string `json:"start"`
}

type notShown struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

type gaps struct {
	Missing      int `json:"missing"`
	Unclassified int `json:"unclassified"`
	Excluded     int `json:"excluded"`
}

type tableNotShown struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
	Gaps   gaps   `json:"gaps"`
}

type classification struct {
	NeedingClassification int  `json:"needing_classification"`
	Unclassified          int  `json:"unclassified"`
	UnclassifiedRatio     any  `json:"unclassified_ratio"`
	OverThreshold         bool `json:"over_threshold"`
}

type tables struct {
	Stages             any `json:"stages"`
	CauseByDetected    any `json:"cause_by_detected"`
	ReviewCannotDecide any `json:"review_cannot_decide"`
	InterventionKinds  any `json:"intervention_kinds"`
	LeadTime           any `json:"lead_time"`
	CIRerunPasses      any `json:"ci_rerun_passes"`
	PostMergeFixes     any `json:"post_merge_fixes"`
}

// NoData is the reason of a table that has nothing to be made of.
const NoData = "no_data"

func (a analysis) notShown(table string) tableNotShown {
	return tableNotShown{Status: "not_shown", Reason: NoData, Gaps: a.gapsOf(table)}
}

// Frame writes the JSON report: the conditions of the run, what is read of the tasks, and the places of everything that later
// changes count. The text ends with a newline.
func Frame(c Conditions) ([]byte, error) {
	start, err := time.Parse(time.RFC3339, c.PeriodStart)
	if err != nil {
		return nil, err
	}
	a := analyze(c.Tasks, start, c.VerificationLabel)
	observed, err := time.Parse(time.RFC3339, c.ObservedAsOf)
	if err != nil {
		return nil, err
	}
	a.countEvents(c.Ledger, c.Escalations, start)
	a.countMerges(observed)
	a.countImprovements(c.Improvements)
	// A list that has nothing in it is written as [], never as null.
	if a.exclusions == nil {
		a.exclusions = []exclusion{}
	}
	if a.missing == nil {
		a.missing = []missingEntry{}
	}
	if a.tasks == nil {
		a.tasks = []taskEntry{}
	}
	if a.events == nil {
		a.events = []event{}
	}
	over := a.overThreshold(c.UnclassifiedRatioThreshold)
	a.leadTime.Status, a.leadTime.Gaps = "shown", a.gapsOf("lead_time")
	if a.leadTime.Tasks == nil {
		a.leadTime.Tasks = []leadTimeTask{}
	}
	if a.leadTime.ClosedUnmerged.Tasks == nil {
		a.leadTime.ClosedUnmerged.Tasks = []taskRef{}
	}
	// With no task to read, the table has no data to give.
	var leadTimeTable any = a.leadTime
	if len(a.tasks) == 0 {
		leadTimeTable = a.notShown("lead_time")
	}
	d := document{
		ReportVersion: 1,
		Run: run{
			Inputs: inputs{
				Measurement:  versioned{c.MeasurementPath, c.MeasurementVersion},
				Ledger:       versioned{c.LedgerPath, c.LedgerVersion},
				Escalations:  versioned{c.EscalationsPath, c.EscalationsVersion},
				Improvements: versioned{c.ImprovementsPath, c.ImprovementsVersion},
			},
			CountingRulesVersion: c.CountingRulesVersion,
			Thresholds:           thresholds{c.UnclassifiedRatioThreshold, c.MinTasksPerSide},
			Period:               period{Start: c.PeriodStart},
			ObservedAsOf:         c.ObservedAsOf,
		},
		Classification: a.classification(c.UnclassifiedRatioThreshold),
		Exclusions:     a.exclusions,
		Missing:        a.missing,
		Tables: tables{
			Stages: a.stagesTable(over), CauseByDetected: a.crossTable(), ReviewCannotDecide: a.cannotDecideTable(over),
			InterventionKinds: a.kindsTable(), LeadTime: leadTimeTable, CIRerunPasses: a.rerunTable(),
			PostMergeFixes: a.postMergeTable(c.MinTasksPerSide),
		},
		Comparisons: a.comparisons(c.Improvements, c.MinTasksPerSide, over),
		Events:      a.events,
		Tasks:       a.tasks,
	}
	d.Run.Inputs.FactoryHistory.Path = c.FactoryHistoryPath

	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(d); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
