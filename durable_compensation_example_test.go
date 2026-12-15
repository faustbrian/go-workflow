package workflow_test

import (
	"context"
	"fmt"
	"time"

	workflow "github.com/faustbrian/go-workflow/v3"
	"github.com/faustbrian/go-workflow/v3/workflowtest"
)

// Example_durableCompensationRecovery is a reference recipe for recovering a
// saga whose rollback outcome is unknown. workflowtest.Store stands in for the
// PostgreSQL adapter or another TransitionStore with the same atomic
// history-and-work contract. For tests, workflowtest.Harness drives these
// steps automatically.
func Example_durableCompensationRecovery() {
	ctx := context.Background()
	clock := workflowtest.NewClock(time.Now())
	once := workflow.WithRetry(workflow.RetryPolicy{MaxAttempts: 1, InitialDelay: time.Second, MaxDelay: time.Second})
	orders := must(workflow.NewDefinition(workflow.DefinitionSpec{
		Name: "orders", Version: "compensation-v1", Mode: workflow.Orchestration,
		Steps: []workflow.StepSpec{
			workflow.ActivityStep("reserve", "inventory.reserve", once,
				workflow.WithCompensation(workflow.CompensationSpec{Target: "inventory.release"})),
			workflow.ActivityStep("charge", "payments.charge", once),
		},
	}))
	definitions := must(workflow.CompileDefinitions(orders))
	store := workflowtest.NewStore(definitions)
	outcome := func(spec workflow.ActivityOutcomeSpec) workflow.ActivityHandler {
		result := must(workflow.NewActivityOutcome(spec))
		return func(context.Context, workflow.ActivityRequest) workflow.ActivityOutcome { return result }
	}
	activities := must(workflow.CompileActivities(
		must(workflow.NewActivity("inventory.reserve", outcome(workflow.ActivityOutcomeSpec{
			Kind: workflow.ActivitySucceeded, Data: []byte("reservation-42"),
		}))),
		must(workflow.NewActivity("payments.charge", outcome(workflow.ActivityOutcomeSpec{
			Kind: workflow.ActivityFailed, Code: "card-declined",
		}))),
	))
	compensations := must(workflow.CompileActivities(
		must(workflow.NewActivity("inventory.release", outcome(workflow.ActivityOutcomeSpec{
			Kind: workflow.ActivityUnknown, Code: "release-commit-unknown",
		}))),
	))
	worker := must(workflow.NewWorker(workflow.WorkerConfig{
		Store: store, Clock: clock, Owner: "recipe-worker", MaxConcurrent: 1, ClaimLimit: 1,
		LeaseDuration: 5 * time.Minute, RenewEvery: time.Minute, PollInterval: time.Second,
		FinalizeTimeout: 5 * time.Second,
		Processor: processorByKind{
			activity: must(workflow.NewActivityWorkProcessor(workflow.ActivityWorkProcessorConfig{
				Store: store, Definitions: definitions, Activities: activities,
				Clock: clock, PageSize: 16, MaxHistoryEvents: 64,
			})),
			compensation: must(workflow.NewCompensationWorkProcessor(workflow.CompensationWorkProcessorConfig{
				Store: store, Definitions: definitions, Compensations: compensations,
				Clock: clock, PageSize: 16, MaxHistoryEvents: 64,
			})),
		},
	}))
	// A service runs worker.Run under a supervisor-owned context; the recipe
	// handles each claimed lease inline so its output is deterministic.
	drain := func() {
		request := must(workflow.NewWorkClaimRequest(workflow.WorkClaimRequestSpec{
			Owner: "recipe-worker", Now: clock.Now(), LeaseDuration: 5 * time.Minute, Limit: 10,
		}))
		for _, lease := range must(store.Claim(ctx, request)) {
			check(worker.Handle(ctx, lease))
		}
	}
	instance := func() workflow.Instance { return must(store.Instance("order-42")) }

	started := must(workflow.NewHistoryEvent(workflow.HistoryEventSpec{
		Sequence: 1, InstanceID: "order-42", Kind: workflow.EventInstanceStarted,
		OccurredAt: clock.Now(), Definition: orders.Reference(),
	}))
	check(store.Commit(ctx, must(workflow.NewTransition(workflow.TransitionSpec{
		ID: "start-order-42", InstanceID: "order-42", Definition: orders.Reference(),
		Events: []workflow.HistoryEvent{started},
	}))))
	for _, step := range []string{"reserve", "charge"} {
		decision := must(workflow.NewOrchestrationDecision(workflow.OrchestrationDecisionSpec{
			TransitionID: "schedule-" + step, WorkID: "work-" + step, Instance: instance(),
			Definition: orders, DecidedAt: clock.Now(), Deadline: clock.Now().Add(time.Hour),
			IdempotencyKey: step + "-1", Input: []byte("order-42"),
		}))
		check(store.Commit(ctx, decision.Transition()))
		drain()
	}
	charge, _ := instance().Activity("charge")

	// The application authorizes the actor before constructing the command.
	// Commit atomically records its audit event and compensation due work.
	check(store.Commit(ctx, must(workflow.NewOperatorCompensation(workflow.OperatorCompensationSpec{
		CommandID: "compensate-reserve", WorkID: "work-release", Instance: instance(),
		Definition: orders, StepName: "reserve", Attempt: 1,
		IdempotencyKey: "release-1", Actor: "operator-7", Reason: "charge-failed",
		OccurredAt: clock.Now(), Deadline: clock.Now().Add(time.Hour), Input: []byte("reservation-42"),
	}))))
	drain()
	release, _ := instance().Compensation("reserve")

	// Reconciliation happens in the external idempotency system. When it cannot
	// prove success or absence, an authorized operator records a durable manual
	// disposition; manual resolution is deliberately not successful rollback.
	check(store.Commit(ctx, must(workflow.NewOperatorCompensationResolution(
		workflow.OperatorCompensationResolutionSpec{
			CommandID: "resolve-release", Instance: instance(), Definition: orders,
			StepName: "reserve", Actor: "operator-7", Reason: "manual-reconciliation",
			Code: "accepted-loss", Evidence: []byte("ticket-123"), OccurredAt: clock.Now(),
		},
	))))
	resolved, _ := instance().Compensation("reserve")

	fmt.Println("charge:", charge.Status())
	fmt.Println("compensation:", release.Status())
	fmt.Println("after resolution:", resolved.Status())
	fmt.Println("successful rollback:", resolved.Status() == workflow.CompensationSucceeded)
	fmt.Println("audited operator actions:", len(instance().OperatorActions()))
	// Output:
	// charge: failed
	// compensation: unknown
	// after resolution: manually-resolved
	// successful rollback: false
	// audited operator actions: 2
}

// processorByKind routes leased work to the processor for its kind. The
// recipe schedules only activities and compensations, so every other kind is
// rejected by name; a new work kind fails lint until it is routed here.
type processorByKind struct {
	activity     workflow.WorkProcessor
	compensation workflow.WorkProcessor
}

func (processors processorByKind) Process(ctx context.Context, lease workflow.WorkLease) (workflow.WorkDecision, error) {
	switch kind := lease.Work().Kind(); kind {
	case workflow.WorkActivity:
		return processors.activity.Process(ctx, lease)
	case workflow.WorkCompensation:
		return processors.compensation.Process(ctx, lease)
	case workflow.WorkTimer, workflow.WorkChild, workflow.WorkPublication, workflow.WorkReconciliation:
		return workflow.WorkDecision{}, fmt.Errorf("no processor for %s work", kind)
	default:
		return workflow.WorkDecision{}, fmt.Errorf("no processor for %s work", kind)
	}
}

func must[T any](value T, err error) T {
	check(err)
	return value
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
