package workflow_test

import (
	"fmt"
	"time"

	workflow "github.com/faustbrian/go-workflow/v3"
)

func Example_durableOrchestration() {
	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	definition, err := workflow.NewDefinition(workflow.DefinitionSpec{
		Name: "orders", Version: "1", Mode: workflow.Orchestration,
		Steps: []workflow.StepSpec{workflow.ActivityStep("reserve", "inventory.reserve")},
	})
	if err != nil {
		panic(err)
	}
	registry, err := workflow.CompileDefinitions(definition)
	if err != nil {
		panic(err)
	}
	started, err := workflow.NewHistoryEvent(workflow.HistoryEventSpec{
		Sequence: 1, InstanceID: "order-42", Kind: workflow.EventInstanceStarted,
		OccurredAt: now, Definition: definition.Reference(),
	})
	if err != nil {
		panic(err)
	}
	instance, err := workflow.Replay(registry, []workflow.HistoryEvent{started})
	if err != nil {
		panic(err)
	}
	decision, err := workflow.NewOrchestrationDecision(workflow.OrchestrationDecisionSpec{
		TransitionID: "schedule-reserve-42", WorkID: "reserve-work-42",
		Instance: instance, Definition: definition, DecidedAt: now.Add(time.Second),
		Deadline: now.Add(time.Hour), IdempotencyKey: "reserve-attempt-42",
		Input: []byte("order-42"), TenantID: "tenant-1", CorrelationID: "request-1",
	})
	if err != nil {
		panic(err)
	}

	fmt.Println(decision.Kind(), decision.StepName())
	fmt.Println(decision.Transition().Events()[0].Kind())
	fmt.Println(decision.Transition().Work()[0].Kind(), decision.Transition().Work()[0].ID())
	// Output:
	// scheduled reserve
	// activity-scheduled
	// activity reserve-work-42
}
