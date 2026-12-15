# Documentation

[Documentation map](index.md) · [Repository README](../README.md)
[Next: Documentation map](index.md)

## Adopt and select

- [Root README](../README.md): status, installation, package map, selection,
  quick start, and contract summary.
- [Your first workflow](first-workflow.md): definition, activity
  registration, worker run, compensation, and testing with `workflowtest`.
- [API and lifecycle reference](reference.md): construction, defaults,
  ownership, cancellation, concurrency, shutdown, and errors.
- [Architecture](architecture.md): durable history, orchestration,
  choreography, compensation, versioning, and composition boundaries.
- [Durable compensation and recovery recipe](../durable_compensation_example_test.go):
  fast executable public-API activity failure, compensation, unknown-outcome,
  operator resolution, persistence, and lifecycle composition.
- [PostgreSQL durability and shutdown proof](../postgres/durable_compensation_recipe_integration_test.go):
  durable restart recovery, real-worker drain, and store shutdown ordering.

## Operate and verify

- [Operations](operations.md): deployment, PostgreSQL, reconciliation,
  capacity, observability, and security.
- [V1 threat model and residual ownership](threat-model-v1.md): source scope,
  trust boundaries, safeguards, and application-owned risk controls.
- [V3 source model](threat-model-v3.md): retained admission and caller-owned
  transaction boundaries across the nominal migration.
- [V3 migration](migration-v3.md): coordinated imports and custom Rows changes.
- [V2 source model](threat-model-v2.md): corrected admission and pending release
  scope, with residual ownership retained.
- [V2 migration](migration-v2.md): module identity, Go minimum and consumer rollout.
- [Troubleshooting and FAQ](troubleshooting.md): common integration and
  recovery failures.
- [Verification](verification.md): executable failure-boundary, performance,
  and release-gate evidence.

## Project policies

- [Compatibility](../COMPATIBILITY.md)
- [Deprecation](../DEPRECATION.md)
- [Release history](../CHANGELOG.md)
- [Contribution guide](../CONTRIBUTING.md)
- [Support](../SUPPORT.md)
- [Security reporting](../SECURITY.md)
- [License](../LICENSE)

The versioned [Golib ecosystem index](https://github.com/faustbrian/go-library-tools/blob/v1.8.4/docs/ecosystem/README.md)
locates this module in the Persistence and durability family.
