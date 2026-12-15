package workflow_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	workflow "github.com/faustbrian/go-workflow/v3"
)

func TestActivityStepFillsDocumentedDefaults(t *testing.T) {
	t.Parallel()

	got := workflow.ActivityStep("reserve", "inventory.reserve")
	want := workflow.StepSpec{
		Name: "reserve", Kind: workflow.StepActivity, Target: "inventory.reserve",
		Timeout: time.Minute, InputLimit: 64 << 10, ResultLimit: 64 << 10,
		Retry: workflow.RetryPolicy{MaxAttempts: 3, InitialDelay: time.Second, MaxDelay: time.Minute},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ActivityStep() = %+v, want %+v", got, want)
	}
	if _, err := workflow.NewDefinition(workflow.DefinitionSpec{
		Name: "orders", Version: "1", Mode: workflow.Orchestration, Steps: []workflow.StepSpec{got},
	}); err != nil {
		t.Fatalf("NewDefinition(ActivityStep defaults) error = %v", err)
	}
}

func TestActivityStepOptions(t *testing.T) {
	t.Parallel()

	retry := workflow.RetryPolicy{MaxAttempts: 1, InitialDelay: time.Second, MaxDelay: time.Second}
	got := workflow.ActivityStep("reserve", "inventory.reserve",
		workflow.WithTimeout(5*time.Second),
		workflow.WithPayloadLimits(128, 256),
		workflow.WithRetry(retry),
		nil,
		workflow.WithCompensation(workflow.CompensationSpec{Target: "inventory.release"}),
	)
	if got.Timeout != 5*time.Second || got.InputLimit != 128 || got.ResultLimit != 256 || got.Retry != retry {
		t.Fatalf("ActivityStep(options) = %+v", got)
	}
	wantCompensation := workflow.CompensationSpec{
		Target: "inventory.release", Timeout: workflow.DefaultActivityTimeout,
		ResultLimit: workflow.DefaultActivityPayloadLimit, Retry: workflow.DefaultActivityRetry(),
	}
	if got.Compensation == nil || *got.Compensation != wantCompensation {
		t.Fatalf("WithCompensation() = %+v, want %+v", got.Compensation, wantCompensation)
	}

	explicit := workflow.CompensationSpec{Target: "inventory.release", Timeout: time.Second, ResultLimit: 8, Retry: retry}
	if step := workflow.ActivityStep("a", "b", workflow.WithCompensation(explicit)); *step.Compensation != explicit {
		t.Fatalf("WithCompensation(explicit) = %+v, want %+v", *step.Compensation, explicit)
	}

	// The two steps built from one option must not share compensation state.
	shared := workflow.WithCompensation(workflow.CompensationSpec{Target: "inventory.release"})
	first := workflow.ActivityStep("a", "b", shared)
	second := workflow.ActivityStep("c", "d", shared)
	first.Compensation.Target = "changed"
	if second.Compensation.Target != "inventory.release" {
		t.Fatal("steps share one compensation spec")
	}

	if _, err := workflow.NewDefinition(workflow.DefinitionSpec{
		Name: "orders", Version: "1", Mode: workflow.Orchestration,
		Steps: []workflow.StepSpec{workflow.ActivityStep("reserve", "inventory.reserve", workflow.WithTimeout(0))},
	}); !errors.Is(err, workflow.ErrInvalidDefinition) {
		t.Fatalf("NewDefinition(zero timeout) error = %v, want ErrInvalidDefinition", err)
	}
}
