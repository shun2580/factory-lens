# factory-lens

A command line tool, written in Go, that reads the records of a software factory run and reports which step to improve
next, from measured values and a manual classification. The specification (in Japanese) is [docs/spec.md](docs/spec.md).

Status: the command reads the four input files, checks them, and writes the report as JSON and as Markdown. It leaves out
the tasks that the specification leaves out (several pull requests, outside the period, spanning its start, and the
label of a task made to verify the factory, when `-verification-label` names it), lists the
values that the records do not give, gives the lead times, and classifies the events with the manual ledger: the tables of
the stages, of cause against detected stage, of the reviews that could not decide, of the kinds of the interventions and
of the passes on a rerun. It gives the share of fixes after a merge for each merge method and category (a pull request
whose category the measurement writes as `?` or `不明` gives its task no merge, which is listed as a missing value), and, for each
improvement record, the tasks before and after the time that the improvement took effect, with the counts of its target
stage. The shape of the JSON is [schema/report.schema.json](schema/report.schema.json).

An improvement record with no time, or with a time that has no basis, is given the commit time of the last commit of the
factory history that has the trailer `Improvement: <id>`, and the report marks it as a substitute. The command reads that
history with `git`, so `git` has to be installed when a record needs it.

```
go run ./cmd/factory-lens \
  -measurement measurement.json -ledger ledger.yaml -escalations escalations.yaml -improvements improvements.yaml \
  -factory-history <git repository of the factory> \
  -period-start 2026-01-01T09:00:00+09:00 -observed-as-of 2026-03-31T00:00:00Z \
  -json report.json -markdown report.md
```

`-verification-label <name>` leaves out the tasks that carry the label of that name, written exactly as in the
measurement, with the reason `verification_label`. It has no default: without it no task is left out for a label. The
report does not record the name that was given, so keep the command line to make the same report again.

Exit status: 0 the report is written; 1 an input is refused (one line on standard error says which file, where in it and
why, and nothing is written); 2 the command line is wrong; 3 a fault of the command.

## Development

`bash scripts/ci/test.sh` runs the format check, `go vet`, the build and the tests.

## AI-assisted development

This project is developed with AI agents (Claude Code with Anthropic's Claude models).

- Code, tests and documentation are written by AI agents. The specification is the maintainer's: only the maintainer changes it.
- Code review is done by an AI reviewer working in a context separate from the author's, from the second pull request on:
  the first one added the checklist that the reviewer follows.
- A human maintainer approves the acceptance criteria of each piece of work before it starts.
- The maintainer does not read the code as a rule: acceptance is judged from the result of each criterion and its evidence, listed in the pull request.
- Changes that touch the paths in `.github/CODEOWNERS` wait for the maintainer's approval.
- The maintainer accepts and merges pull requests, with one exception that applies only while automatic merge is turned
  on for this repository: a pull request that changes nothing but documentation (`README.md` and the `.md` files directly
  under `docs/`, other than `docs/spec.md` and `docs/review-checklist.md`) may then be merged by a script, after CI and
  the AI review have passed, without anyone's acceptance of that pull request.
