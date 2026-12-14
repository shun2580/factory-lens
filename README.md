# factory-lens

A command line tool, written in Go, that reads the records of a software factory run and reports which step to improve
next, from measured values and a manual classification. The specification (in Japanese) is [docs/spec.md](docs/spec.md).

Status: nothing of the specification is implemented yet.

## Development

`bash scripts/ci/test.sh` runs the format check, `go vet`, the build and the tests.

## AI-assisted development

This project is developed with AI agents (Claude Code with Anthropic's Claude models).

- Code, tests and documentation are written by AI agents. The specification is the maintainer's: only the maintainer changes it.
- Code review is done by an AI reviewer working in a context separate from the author's, from the second pull request on:
  the first one added the checklist that the reviewer follows.
- A human maintainer approves the acceptance criteria of each piece of work before it starts.
- The maintainer does not read the code as a rule: acceptance is judged from the result of each criterion and its evidence, listed in the pull request.
- Every pull request is merged by the maintainer.
