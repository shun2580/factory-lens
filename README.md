# factory-lens

A command line tool, written in Go, that reads the records of a software factory run and reports which step to improve
next, from measured values and a manual classification. The specification (in Japanese) is [docs/spec.md](docs/spec.md).

Status: the command reads the four input files, checks them, and writes the report as JSON and as Markdown. It leaves out
the tasks that the specification leaves out (several pull requests, outside the period, spanning its start), lists the
values of the tasks that the records do not give, and gives the lead times. The other tables are written as "not shown",
with the reason `no_data`: nothing else is counted yet, and a 0 in the counts above them means "not counted". The shape of
the JSON is [schema/report.schema.json](schema/report.schema.json).

```
go run ./cmd/factory-lens \
  -measurement measurement.json -ledger ledger.yaml -escalations escalations.yaml -improvements improvements.yaml \
  -factory-history <directory of the git history of the factory> \
  -period-start 2026-01-01T09:00:00+09:00 -observed-as-of 2026-03-31T00:00:00Z \
  -json report.json -markdown report.md
```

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
