# Your first workflow

[Documentation map](index.md) · [Repository README](../README.md)
[Next: API and lifecycle reference](reference.md)

This guide builds a two-step order saga: reserve inventory, then charge the
card, and release the reservation if the charge fails. It covers the four
pieces every workflow needs: a definition, activity registration, a running
worker and compensation. The last section tests the saga with
`workflowtest`.

## 1. Define the workflow

A definition is an immutable, fingerprinted version of the steps. Running
instances stay pinned to the exact name, version and fingerprint that started
them, so a changed definition needs a new version.

`ActivityStep` fills documented defaults: a one-minute attempt timeout,
64 KiB input and result limits, and three attempts backing off from one
second to one minute. Options override them. The defaults are part of the
definition fingerprint, so they are frozen for v3.

```go
orders, err := workflow.NewDefinition(workflow.DefinitionSpec{
    Name: "orders", Version: "1", Mode: workflow.Orchestration,
    Steps: []workflow.StepSpec{
        workflow.ActivityStep("reserve", "inventory.reserve",
            workflow.WithCompensation(workflow.CompensationSpec{Target: "inventory.release"})),
        workflow.ActivityStep("charge", "payments.charge",
            workflow.WithTimeout(30*time.Second)),
    },
})
if err != nil {
    return err
}
definitions, err := workflow.CompileDefinitions(orders)
```

## 2. Register activities

An activity is a named handler that performs one external side effect. It
receives an idempotency key and must deduplicate on it, because a crash can
redeliver an attempt. It reports a known success, a known failure (optionally
retryable), or an unknown outcome when the effect may have committed.

```go
reserve, err := workflow.NewActivity("inventory.reserve",
    func(ctx context.Context, request workflow.ActivityRequest) workflow.ActivityOutcome {
        reservation, err := inventory.Reserve(ctx, request.IdempotencyKey(), request.Input())
        spec := workflow.ActivityOutcomeSpec{Kind: workflow.ActivitySucceeded, Data: reservation}
        if err != nil {
            spec = workflow.ActivityOutcomeSpec{Kind: workflow.ActivityUnknown, Code: "reserve-unknown"}
        }
        outcome, _ := workflow.NewActivityOutcome(spec)
        return outcome
    })
// Build charge and release the same way, then compile the registries.
activities, err := workflow.CompileActivities(reserve, charge)
compensations, err := workflow.CompileActivities(release)
```

Forward activities and compensations are separate registries, so a rollback
handler can never run as a forward step.

## 3. Run a worker

The store persists history and due work atomically. Use the `postgres`
package in a service. Processors execute leased work: they persist the attempt
start before calling the handler and the outcome before acknowledging the
work. A worker claims due work, renews leases and routes each lease to a
processor.

```go
store, err := postgres.New(pool, postgres.Config{})
activityProcessor, err := workflow.NewActivityWorkProcessor(workflow.ActivityWorkProcessorConfig{
    Store: store, Definitions: definitions, Activities: activities,
    Clock: workflow.SystemClock{}, PageSize: 100, MaxHistoryEvents: 10_000,
})
compensationProcessor, err := workflow.NewCompensationWorkProcessor(workflow.CompensationWorkProcessorConfig{
    Store: store, Definitions: definitions, Compensations: compensations,
    Clock: workflow.SystemClock{}, PageSize: 100, MaxHistoryEvents: 10_000,
})
worker, err := workflow.NewWorker(workflow.WorkerConfig{
    Store: store, Processor: byKind(activityProcessor, compensationProcessor),
    Clock: workflow.SystemClock{}, Owner: "orders-worker-1",
    MaxConcurrent: 8, ClaimLimit: 8, LeaseDuration: 5 * time.Minute,
    RenewEvery: time.Minute, PollInterval: time.Second, FinalizeTimeout: 5 * time.Second,
})
// The supervisor owns ctx: cancel it, wait for Run to return, then close the pool.
err = worker.Run(ctx)
```

`byKind` is a small application `WorkProcessor` that dispatches on
`lease.Work().Kind()`; the
[recovery recipe](../durable_compensation_example_test.go) has one.

To start an instance, commit an `EventInstanceStarted` transition. The
application then advances it: `NewOrchestrationDecision` replays the instance
and returns the next plan, which you commit; the worker executes the work it
creates.

## 4. Compensate

go-workflow never compensates automatically: a saga's rollback order and
trigger are application policy. When a step fails, schedule compensation for
each completed step, usually in reverse order, while the instance is still
running. Commit the failure after every compensation has succeeded or been
manually resolved: a terminal instance can no longer record a resolution.

```go
reserved, _ := instance.Activity("reserve")
transition, err := workflow.NewCompensationSchedule(workflow.CompensationScheduleSpec{
    TransitionID: "compensate-reserve-order-42", WorkID: "release-order-42",
    Instance: instance, Definition: orders, StepName: "reserve", Attempt: 1,
    IdempotencyKey: "release-order-42", ScheduledAt: now, Deadline: now.Add(time.Hour),
    Input: reserved.Result(),
})
err = store.Commit(ctx, transition)
```

A failed or unknown compensation is never reported as a successful rollback.
An operator resolves it explicitly with `NewOperatorCompensationResolution`,
which records a manual disposition, as the recovery recipe shows.

## 5. Test the saga

`workflowtest` provides an in-memory store, a manual clock and a harness that
drives an instance through the same worker and processors. With
`CompensateOnFailure`, it applies the reverse-order policy from step 4, and
it leaves the instance running when a compensation fails or is unknown, so
the test can record a resolution and run again. Retries advance the manual
clock instead of sleeping. Activity attempt deadlines still use the process
wall clock, so the harness clock starts at the current time.

```go
func TestOrderSagaReleasesReservation(t *testing.T) {
    h := workflowtest.New(t, workflowtest.Config{
        Definitions:         []workflow.Definition{orders},
        CompensateOnFailure: true,
    })
    h.StubActivity("inventory.reserve", workflow.ActivityOutcomeSpec{Kind: workflow.ActivitySucceeded})
    h.StubActivity("payments.charge", workflow.ActivityOutcomeSpec{Kind: workflow.ActivityFailed, Code: "card-declined"})
    h.StubActivity("inventory.release", workflow.ActivityOutcomeSpec{Kind: workflow.ActivitySucceeded})

    h.Start("order-42", orders, []byte("order-42"))
    h.Run("order-42")

    h.AssertStepCompleted("order-42", "reserve")
    h.AssertCompensated("order-42", "reserve")
    h.AssertStatus("order-42", workflow.StatusFailed)
}
```

The runnable version is `TestSagaCompensatesFirstStepWhenSecondFails` in
[workflowtest/saga_test.go](../workflowtest/saga_test.go). The harness
executes activity steps and their compensations. A signal, approval or race
step, an unknown outcome or an unsettled compensation makes `Run` return the
running instance; timer and child work and parallel admission fail the test
with a message naming the unsupported work. Handlers must report problems
through their outcome: `t.Fatal` inside a handler stops only the worker
goroutine and makes `Run` wait forever.
