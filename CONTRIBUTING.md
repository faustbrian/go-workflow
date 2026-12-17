# Contributing

## Before Editing

1. Read [`AGENTS.md`](AGENTS.md) and the affected package's docs.
2. Run the narrow standalone baseline for the affected package.
3. Preserve unrelated work and generated/corpus provenance.

## Changes

Keep commits focused and conventional. Update every affected changelog with
the behavior and migration impact. Public API changes require compatibility
evidence and documentation. Specification behavior requires a decision record,
fixture coverage, and interoperability evidence.

New direct dependencies and dependency updates must follow the
[dependency governance policy](AGENTS.md#dependencies-and-supply-chain). Package-local
update bots are forbidden; the root policy owns every module and action update.

Specification-backed changes must follow the
[specification governance contract](AGENTS.md#design), update
the affected stable decision entries, and complete the Specification Decisions
section of the pull request template. An unresolved interpretation or stale
source pin is release-blocking; peer behavior cannot silently select policy.

Mutation testing is optional and local, not a required PR status.

Do not add machine-specific paths, bypass flags, broad mutation exclusions, or
aggregate quality metrics that hide a failing package.

## Verification

Use Go 1.27.2 for development and ordinary CI; the public minimum remains
Go 1.27.0. A standalone checkout supports ordinary untagged tests without
sibling repositories:

```bash
GOWORK=off go test ./...
```

`scripts/check.sh` runs the same checks as CI: `go vet`, `go test -race`, the
glippy lint configured in `.glippy.toml`, govulncheck and gosec. Tool versions
are pinned in `tools/go.mod`, so the Go toolchain is the only prerequisite.
Run one step with `scripts/check.sh test` (or `vet`, `lint`, `vuln`, `gosec`).
`API_BASE=<commit> scripts/check.sh api` fails on incompatible API changes
since that commit; CI runs it against the pull request's base.

`scripts/check.sh` sets the `integration` build tag for `go vet` and `go test`:
PostgreSQL tests need `WORKFLOW_POSTGRES_URL` or Docker for Testcontainers. The
untagged Go command above is a distinct backend-free route. CI also runs
`scripts/check-docs.sh`, the candidate PostgreSQL/Kafka interoperability check
(`scripts/check-interoperability.sh candidate`) and a 10000-iteration fuzz smoke
for every fuzz target. Select the fuzz target affected by your change for
longer local exploration:

```bash
GOWORK=off go test . -run '^$' -fuzz '^FuzzWorkDecisionBoundaries$' -fuzztime=2s
```

glippy accepts the existing findings recorded in `.glippy-baseline.json`; new
findings fail. Fix a finding, or suppress it inline with
`//glippy:ignore <rule> <reason>`. Regenerate the baseline after fixing
findings with:

```bash
GOWORK=off go tool -modfile=tools/go.mod glippy lint --config=.glippy.toml --generate-baseline=.glippy-baseline.json ./...
```

Secret scanning runs gitleaks with `.gitleaks.toml`. Reviewed false positives
go in `.gitleaksignore` as exact finding fingerprints.

Persistence changes need the tagged backend tests; lifecycle or public-contract
changes need the directly affected consumers. The explicit source-owned
commands and separate candidate/public composition boundaries are in
[verification guidance](docs/verification.md). Report unavailable or failing
checks without claiming release readiness. CI/configuration-only changes do
not require a library release.

## Adding A Module

Follow [repository structure policy](AGENTS.md#repository-structure). New modules
require an explicit purpose, ownership boundary, dependency review, full
quality gates, documentation, changelog, license, security policy and
compatibility plan.
