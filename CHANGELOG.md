# Changelog

All notable changes are documented here. The format follows Keep a Changelog,
and releases use Semantic Versioning.

## Unreleased

### Changed

- Run CI with this repository's own `scripts/check.sh` and standard tools
  pinned in `tools/go.mod`: `go vet`, race-enabled tests, glippy, govulncheck,
  gosec, gitleaks and apidiff. The repository no longer depends on
  go-library-tools; `.golib.yaml`, `modules.json`, `packages.json`, the
  Makefile, the cspell setup and the `.verification` evidence are removed.

## 3.1.0 - 2026-12-15

### Added

- Add the `workflowtest` package: an in-memory `Store` implementing
  `TransitionStore`, `ActivityExecutionStore` and `WorkStore` with the
  PostgreSQL adapter's sequence, idempotency and lease-fencing rules, a
  manual `Clock`, and a `Harness` that admits instances and drives activity
  and compensation work through the production worker and processors, with
  `StubActivity`, `AssertStepCompleted`, `AssertCompensated` and
  `AssertStatus`.
- Add `ActivityStep(name, target, options...)` with `WithTimeout`,
  `WithPayloadLimits`, `WithRetry` and `WithCompensation`, filling the
  documented `DefaultActivityTimeout`, `DefaultActivityPayloadLimit` and
  `DefaultActivityRetry()`. The defaults are part of definition
  fingerprints, so they are frozen for v3.
- Add `String` to every public kind, status and outcome enum.
- Add the "Your first workflow" guide and shrink the durable compensation
  recipe from 292 to 150 lines by using `workflowtest.Store`.

### Changed

- Enum values now format with `%v` and `%s` as their stable lowercase names,
  such as `activity-scheduled`, instead of numbers. Code that parsed the
  numeric `%v` output must use `%d`.

- List every enum value explicitly in the history, child, compensation,
  definition, orchestration, operator, store and worker switches for the
  Golib lint floor. Workflow behavior is unchanged.
- Name `ListAllInstances` explicitly in the administration instance
  selection switch; it still matches every instance, as before.

## 3.0.1 - 2026-10-22

### Changed

- Publish the current source and documentation with a fresh immutable tag.
- Build with Go 1.27.3 to address GO-2026-6809 in `crypto/x509`.
  Consumers should use Go 1.27.3 or newer.

## [Unreleased]

### Added

- Add a separately selected clean-public Workflow v2, Outbox v2 and Kafka
  composition campaign while retaining the existing v3/legacy-Outbox recipe.
  It exercises shared transaction ownership and live broker recovery without
  introducing production APIs or changing the published compatibility set.
- Exercise a selected-public application SQL restore against retained Kafka
  projections, rejecting post-recovery-point authority and preserving pending
  redelivery identity before settlement. Pin the hosted reaper image by digest
  while preserving pre-existing runner images.

### Documentation

- Clarify copied values versus borrowed collaborators, explicit compensation
  ordering, trusted caller time and PostgreSQL receipt/fencing boundaries.
  Worker concurrency bounds active Run handlers, while cancellation joins
  cooperating processors; finalization timeouts do not bound total shutdown.
  Wrapped causes and persisted payloads remain caller-owned redaction inputs.

## [3.0.0] - 2026-10-09

### Changed

- Use Go 1.27.2 for development and release qualification to include
  patched standard-library HTTP and TLS behavior. The public module
  minimum remains Go 1.27.0; consumers should rebuild with the patched
  compiler.
- Publish root and PostgreSQL packages together at
  `github.com/faustbrian/go-workflow/v3`, retaining Go 1.27.0. The pgx 5.11
  `Rows.TypeMap` requirement can break custom transaction Rows supplied to
  `Store.Stage`, so this is a major release rather than a compatible patch.
  Import both v3 packages together and adapt custom Rows as described in
  [v3 migration guidance](docs/migration-v3.md); owned runtime behavior and
  PostgreSQL schemas remain unchanged.
- Adopt Moby API 1.56.0 for Docker-backed integration fixtures while
  retaining the supported workflow and PostgreSQL persistence contracts.
- Update PostgreSQL integration fixtures to Testcontainers 0.44.0 and its
  compatible Docker dependency selections; the workflow API and PostgreSQL
  persistence contract remain unchanged.
- Adopt pgx 5.11.0 for PostgreSQL persistence, retaining caller-owned pools,
  transaction atomicity, lease fencing, and UTC-normalized workflow instants.
  Connection-string parsing and timestamp decoding follow the driver's
  [5.11 compatibility changes](https://github.com/jackc/pgx/releases/tag/v5.11.0).
  Custom implementations of `pgx.Rows`, including caller-owned mocks, must
  implement the new `TypeMap` method.

## [2.0.0] - 2026-10-03

### Fixed

- Validate activity requests and outcomes, child-start requests, pending work
  and transition plans before allocating defensive input copies. Accepted
  values retain independent owned storage and unchanged fingerprints, bounds
  and error classifications.

- Keep the durable-compensation example's activity deadlines relative to its
  execution time so the recipe continues through known success and recovery.

### Changed

- Publish `v2.0.0` at `github.com/faustbrian/go-workflow/v2`
  with minimum Go 1.27.0. Root and PostgreSQL imports must migrate together;
  exported declarations and persistence schemas remain unchanged. Existing
  v1 CloudEvents consumers retain their current graph.

- Migrate the clean-consumer Kafka interoperability fixture from the deprecated
  transactional-outbox `adapters/gokafka` module to the target-oriented
  `adapters/kafka` v1.0.0 successor while preserving the established selector
  and publisher behavior through an explicit import alias.
- Use the pinned `go-library-tools` v1.7.1 release for repository verification
  while retaining repository-owned evidence, API baselines, and
  interoperability fixtures.
- Publish schema-v2 cohesion metadata and keep repository, cohesion, online
  specification, and module verification aligned across local and immutable
  shared CI gates.

### Documentation

- Add an executable, non-releasable durable-compensation recipe covering a
  known activity failure, compensation admission, unknown compensation outcome,
  audited operator resolution, PostgreSQL-backed restart recovery, real-worker
  drain, and explicit lifecycle and persistence ownership, enforced by the
  documentation and integration gates.
- Document stable-v1 installation, standalone quick start, package selection,
  and the Workflow, State Machine, and Temporal boundaries.
- Link workflow guidance to the versioned Golib ecosystem design language and
  package-selection index.
- Add the package documentation index, API and lifecycle reference,
  troubleshooting guidance, and direct support and private security routes.
- Correct root-tag, active-maintenance, platform, dependency, and archived-goal
  metadata without changing runtime behavior.
- Check the complete documentation entry set and compiler-checked public
  example in the module documentation gate.

## [1.0.0] - 2026-08-25

### Fixed

- Verify workflow, Kafka, and outbox interoperability through versioned module
  archives without former-monorepo replacement paths.

### Changed

- Upgrade `moby/go-archive` and `golang.org/x/crypto` to their current
  security-fixed releases and reconcile the resulting indirect dependency
  graph.

- Exclude intentional nested modules from root local-proxy archives so local,
  bootstrap, CI, and public module checksums describe the same source
  boundary.

- Track the pinned documentation-tool lockfile so clean CI checkouts install
  the exact validated cspell dependency.

- Reconcile standalone dependency checksums against deterministic current
  module archives so CI, local verification, and release consumers resolve
  identical content.

- Harden standalone documentation validation with deterministic spelling and
  link checks, package-specific documentation gates, and repository-local
  contributor guidance.

### Documentation

- Link the package README to the repository-wide Golib documentation portal.

### Added

- Clean-consumer PostgreSQL interoperability proof for atomically staging
  workflow transitions with optional outbox envelopes and deduplicating
  inbound signals at the durable boundary required before caller
  acknowledgement, plus live Kafka partition recovery with stable duplicate
  identity and keyed ordering.
- PostgreSQL process-death, deadlock, restart, consistent snapshot-restore, and
  streaming-replica promotion drills, plus exhaustive deterministic lifecycle
  model, bounded worker stress, shutdown-join, and continue-as-new history-soak
  tests.
- Mixed-version rolling-deploy replay proof for old, new, and incompatible
  definition registries, plus a PostgreSQL process-kill drill after an activity
  side effect that proves redelivery records an unknown outcome without
  repeating the effect.
- A bounded accelerated soak harness that advances deterministic workflow time
  across three logical days, with immutable input evidence and retained heap
  and goroutine ceilings.
- Architecture, operations, recovery, capacity, security, verification, FAQ,
  and compiling durable-orchestration adoption documentation.
- Stable unresolved dead-letter inspection and idempotent, audited, fenced
  PostgreSQL retry or discard decisions with explicit replacement deadlines.
- Caller-owned PostgreSQL transaction staging for atomically composing workflow
  transitions with application state or optional transactional outbox records.
- Bounded worker lifecycle hooks for claims and readmission, processor starts,
  lease heartbeats, completions, retries, dead letters, and existing failure
  paths, with durable work kind and attempt metadata kept out of metric labels.
- Fenced child-start processing with persisted pre-creation attempts, explicit
  known-started, known-absent, and unknown outcomes, stable idempotency keys,
  crash-safe redelivery, and durable policy-bound retries only after known
  absence.
- Version-pinned child workflow definitions, atomic parent history and
  `WorkChild` admission, bounded dispatch metadata, replayed child progress,
  known terminal outcomes, and deterministic parent orchestration.
- Persisted bounded signal and approval races with deterministic winner
  selection, immutable replayed race progress, and winner recording before
  later orchestration can advance.
- Deterministic bounded parallel activity admission that persists every branch
  schedule atomically, waits for all branch outcomes, and advances through
  explicit joins without treating partial admission as valid progress.
- Fenced activity work processing that persists attempt starts before external
  handlers, reconciles uncertain store commits, preserves unknown side-effect
  outcomes on crash redelivery, and durably schedules bounded known-safe retries.
- Independently fenced compensation work processing with start-before-effect
  persistence, conservative unknown rollback outcomes, and durable policy-bound
  retries that never report failed compensation as successful rollback.
- Explicit bounded activity requests and registries with persisted deadlines,
  attempt metadata, idempotency keys, tenant/correlation propagation, and
  distinct success, known-failure, and unknown-outcome results.
- Atomic activity scheduling, persisted attempt starts, explicit outcome
  transitions, and deterministic retry admission with durable work that keeps
  redelivery identity separate from semantic retry identity.
- Deterministic replay of durably scheduled activity attempts, known outcomes,
  unknown outcomes, and bounded exponential retry admission decisions.
- Immutable bounded transition plans that atomically couple optimistic history
  appends with due work, plus stable history pagination and explicit unknown
  commit outcomes for durable-store adapters.
- PostgreSQL durable storage with a versioned caller-owned schema, atomic
  optimistic history-and-work commits, conflicting transition detection,
  idempotent exact replay, bounded stable pagination, and rollback-safe failure
  handling.
- Stable PostgreSQL instance listing across active and archived views plus
  exact reconciliation for uncertain transition commit outcomes.
- Bounded durable-work claims with atomic PostgreSQL admission, expiring leases,
  monotonically increasing fencing tokens, crash recovery, renewal, explicit
  retry times, stale-owner rejection, completion, and dead-letter disposition.
- Bounded workers with deterministic clocks, tenant-fair admission, explicit
  processor dispositions, periodic lease renewal, stale-owner cancellation,
  graceful draining, bounded finalization, and synchronous lifecycle hooks.
- Durable timer scheduling and firing with atomic due-work admission, plus
  bounded deduplicated signal acceptance that must commit before transport
  acknowledgement and replays from persisted decisions only.
- Explicit ordered compensation history and durable first-attempt dispatch,
  bounded input, persisted attempt starts and explicit outcomes, independently
  durable retries, stable idempotency identities, and manual resolution that
  remains distinct from successful rollback.
- Idempotent audited lifecycle operator commands for pause, resume,
  cancellation, and termination with optimistic concurrency and replay checks
  that reject orphaned or mismatched audit records.
- Audited operator commands for activity retry, explicit compensation, and
  truthful manual compensation resolution, with audit history and due work
  committed through one optimistic transition.
- Deterministic ordered orchestration decisions for activity, timer, signal,
  and audited human-approval steps, including explicit waiting and truthful
  known-failure terminal outcomes.
- Bounded deterministic instance inspection and streaming history export over
  stable forward pages with explicit traversal limits.
- Immutable durable lifecycle history, deterministic replay, pinned definition
  verification, explicit persisted migration decisions, cancellation,
  termination, and continue-as-new outcomes.
- Immutable explicitly versioned workflow definitions, bounded activity and
  compensation policies, pinned registry lookup, and explicit migrations.

### Changed

- Publish the module from its standalone `github.com/faustbrian/go-workflow` identity while preserving its documented API and behavior.
- Upgrade `golang.org/x/text` to v0.41.0 so the dependency graph no longer
  contains GO-2026-5970.
- PostgreSQL commits now archive completed, failed, cancelled, terminated, and
  continued-as-new instances atomically with their terminal history.
- `StepChild` definitions now require `ChildDefinition`; existing child steps
  must pin the exact registered child name, version, and fingerprint.

[Unreleased]: https://github.com/faustbrian/go-workflow/compare/v3.0.0...HEAD
[3.0.0]: https://github.com/faustbrian/go-workflow/compare/v2.0.0...v3.0.0
[2.0.0]: https://github.com/faustbrian/go-workflow/compare/v1.0.0...v2.0.0
[1.0.0]: https://github.com/faustbrian/go-workflow/releases/tag/v1.0.0
