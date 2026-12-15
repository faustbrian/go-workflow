package workflowtest_test

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	workflow "github.com/faustbrian/go-workflow/v3"
	"github.com/faustbrian/go-workflow/v3/workflowtest"
)

func ordersDefinition(t *testing.T) workflow.Definition {
	t.Helper()
	definition, err := workflow.NewDefinition(workflow.DefinitionSpec{
		Name: "orders", Version: "1", Mode: workflow.Orchestration,
		Steps: []workflow.StepSpec{
			workflow.ActivityStep("reserve", "inventory.reserve",
				workflow.WithCompensation(workflow.CompensationSpec{Target: "inventory.release"})),
			workflow.ActivityStep("charge", "payments.charge"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return definition
}

var (
	succeeded = workflow.ActivityOutcomeSpec{Kind: workflow.ActivitySucceeded}
	declined  = workflow.ActivityOutcomeSpec{Kind: workflow.ActivityFailed, Code: "card-declined"}
)

// TestSagaCompensatesFirstStepWhenSecondFails is the acceptance test: a
// two-step saga whose second step fails compensates the first, using only
// workflowtest for the store, clock, worker and assertions.
func TestSagaCompensatesFirstStepWhenSecondFails(t *testing.T) {
	t.Parallel()

	orders := ordersDefinition(t)
	h := workflowtest.New(t, workflowtest.Config{Definitions: []workflow.Definition{orders}, CompensateOnFailure: true})
	h.StubActivity("inventory.reserve", workflow.ActivityOutcomeSpec{Kind: workflow.ActivitySucceeded, Data: []byte("reservation-7")})
	h.StubActivity("payments.charge", declined)
	h.StubActivity("inventory.release", succeeded)

	h.Start("order-42", orders, []byte("order-42"))
	final := h.Run("order-42")

	h.AssertStepCompleted("order-42", "reserve")
	h.AssertCompensated("order-42", "reserve")
	h.AssertStatus("order-42", workflow.StatusFailed)
	if final.Status() != workflow.StatusFailed {
		t.Fatalf("Run() status = %s, want failed", final.Status())
	}
	release, _ := final.Compensation("reserve")
	if string(release.Input()) != "reservation-7" {
		t.Fatalf("compensation input = %q, want the reserve result", release.Input())
	}
	reserve, _ := final.Activity("reserve")
	if string(reserve.Input()) != "order-42" {
		t.Fatalf("reserve input = %q, want the instance input", reserve.Input())
	}
	for target, want := range map[string]int{"inventory.reserve": 1, "payments.charge": 1, "inventory.release": 1} {
		if got := h.Calls(target); got != want {
			t.Errorf("Calls(%q) = %d, want %d", target, got, want)
		}
	}
}

func TestSagaCompletesWithoutCompensation(t *testing.T) {
	t.Parallel()

	orders := ordersDefinition(t)
	h := workflowtest.New(t, workflowtest.Config{Definitions: []workflow.Definition{orders}, CompensateOnFailure: true})
	h.StubActivity("inventory.reserve", succeeded)
	h.StubActivity("payments.charge", succeeded)
	h.StubActivity("inventory.release", succeeded)
	h.Start("order-1", orders, nil)
	h.Run("order-1")

	h.AssertStatus("order-1", workflow.StatusCompleted)
	h.AssertStepCompleted("order-1", "reserve")
	h.AssertStepCompleted("order-1", "charge")
	if _, compensated := h.Instance("order-1").Compensation("reserve"); compensated || h.Calls("inventory.release") != 0 {
		t.Fatal("a completed saga was compensated")
	}
}

func TestFailureWithoutCompensateOnFailureCommitsDirectly(t *testing.T) {
	t.Parallel()

	orders := ordersDefinition(t)
	h := workflowtest.New(t, workflowtest.Config{Definitions: []workflow.Definition{orders}})
	h.StubActivity("inventory.reserve", succeeded)
	h.StubActivity("payments.charge", declined)
	h.StubActivity("inventory.release", succeeded)
	h.Start("order-1", orders, nil)
	h.Run("order-1")

	h.AssertStatus("order-1", workflow.StatusFailed)
	if _, compensated := h.Instance("order-1").Compensation("reserve"); compensated {
		t.Fatal("compensation ran without CompensateOnFailure")
	}
}

func TestRunAdvancesTheClockThroughRetries(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	charge, err := workflow.NewActivity("payments.charge", func(context.Context, workflow.ActivityRequest) workflow.ActivityOutcome {
		spec := workflow.ActivityOutcomeSpec{Kind: workflow.ActivitySucceeded}
		if attempts.Add(1) < 3 {
			spec = workflow.ActivityOutcomeSpec{Kind: workflow.ActivityFailed, Code: "busy", Retryable: true}
		}
		outcome, err := workflow.NewActivityOutcome(spec)
		if err != nil {
			panic(err)
		}
		return outcome
	})
	if err != nil {
		t.Fatal(err)
	}
	orders := ordersDefinition(t)
	h := workflowtest.New(t, workflowtest.Config{Definitions: []workflow.Definition{orders}, Activities: []workflow.Activity{charge}})
	h.StubActivity("inventory.reserve", succeeded)
	start := h.Clock().Now()
	h.Start("order-1", orders, nil)
	h.Run("order-1")

	h.AssertStatus("order-1", workflow.StatusCompleted)
	progress, _ := h.Instance("order-1").Activity("charge")
	if progress.Attempt() != 3 || h.Calls("payments.charge") != 3 {
		t.Fatalf("charge attempts = %d, calls = %d, want 3", progress.Attempt(), h.Calls("payments.charge"))
	}
	// Default retry waits one second, then two.
	if elapsed := h.Clock().Now().Sub(start); elapsed != 3*time.Second {
		t.Fatalf("clock advanced %v, want 3s", elapsed)
	}
}

func TestRunReturnsWhileWaitingOnAnUnknownOutcome(t *testing.T) {
	t.Parallel()

	orders := ordersDefinition(t)
	h := workflowtest.New(t, workflowtest.Config{Definitions: []workflow.Definition{orders}, CompensateOnFailure: true})
	h.StubActivity("inventory.reserve", succeeded)
	h.StubActivity("payments.charge", workflow.ActivityOutcomeSpec{Kind: workflow.ActivityUnknown, Code: "charge-unknown"})
	h.Start("order-1", orders, nil)
	final := h.Run("order-1")
	charge, _ := final.Activity("charge")
	if final.Status() != workflow.StatusRunning || charge.Status() != workflow.ActivityProgressUnknown {
		t.Fatalf("Run() = %s with charge %s, want running and unknown", final.Status(), charge.Status())
	}
}

func TestAssertionsReportMismatches(t *testing.T) {
	t.Parallel()

	orders := ordersDefinition(t)
	tests := map[string]struct {
		release workflow.ActivityOutcomeSpec
		assert  func(*workflowtest.Harness)
		want    string
	}{
		"unknown compensation is not compensated": {
			release: workflow.ActivityOutcomeSpec{Kind: workflow.ActivityUnknown, Code: "release-unknown"},
			assert:  func(h *workflowtest.Harness) { h.AssertCompensated("order-1", "reserve") },
			want:    `compensation is unknown (code "release-unknown"), want succeeded`,
		},
		"failed step is not completed": {
			release: succeeded,
			assert:  func(h *workflowtest.Harness) { h.AssertStepCompleted("order-1", "charge") },
			want:    `step "charge" is failed (code "card-declined"), want succeeded`,
		},
		"wrong status": {
			release: succeeded,
			assert:  func(h *workflowtest.Harness) { h.AssertStatus("order-1", workflow.StatusCompleted) },
			want:    "status = failed, want completed",
		},
		"step never ran": {
			release: succeeded,
			assert:  func(h *workflowtest.Harness) { h.AssertStepCompleted("order-1", "missing") },
			want:    `step "missing" never ran`,
		},
		"step never compensated": {
			release: succeeded,
			assert:  func(h *workflowtest.Harness) { h.AssertCompensated("order-1", "charge") },
			want:    `step "charge" was never compensated`,
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := workflowtest.New(t, workflowtest.Config{Definitions: []workflow.Definition{orders}, CompensateOnFailure: true})
			h.StubActivity("inventory.reserve", succeeded)
			h.StubActivity("payments.charge", declined)
			h.StubActivity("inventory.release", test.release)
			h.Start("order-1", orders, nil)
			h.Run("order-1")
			message := failureOf(t, func(tb testing.TB) {
				test.assert(workflowtest.Rebind(h, tb))
			})
			if !strings.Contains(message, test.want) {
				t.Fatalf("failure = %q, want containing %q", message, test.want)
			}
		})
	}
}

func TestHarnessRejectsInvalidSetup(t *testing.T) {
	t.Parallel()

	orders := ordersDefinition(t)
	reserve, err := workflow.NewActivity("inventory.reserve", func(context.Context, workflow.ActivityRequest) workflow.ActivityOutcome {
		return workflow.ActivityOutcome{}
	})
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct {
		run  func(testing.TB)
		want string
	}{
		"duplicate definitions": {
			run: func(tb testing.TB) {
				workflowtest.New(tb, workflowtest.Config{Definitions: []workflow.Definition{orders, orders}})
			},
			want: "compile definitions",
		},
		"duplicate handlers": {
			run: func(tb testing.TB) {
				workflowtest.New(tb, workflowtest.Config{Definitions: []workflow.Definition{orders}, Activities: []workflow.Activity{reserve, reserve}})
			},
			want: `duplicate handler "inventory.reserve"`,
		},
		"invalid stub outcome": {
			run: func(tb testing.TB) {
				workflowtest.New(tb, workflowtest.Config{Definitions: []workflow.Definition{orders}}).
					StubActivity("inventory.reserve", workflow.ActivityOutcomeSpec{Kind: workflow.ActivityFailed})
			},
			want: "stub \"inventory.reserve\" outcome",
		},
		"invalid stub name": {
			run: func(tb testing.TB) {
				workflowtest.New(tb, workflowtest.Config{Definitions: []workflow.Definition{orders}}).StubActivity(" ", succeeded)
			},
			want: `stub " "`,
		},
		"duplicate start": {
			run: func(tb testing.TB) {
				h := workflowtest.New(tb, workflowtest.Config{Definitions: []workflow.Definition{orders}})
				h.Start("order-1", orders, nil)
				h.Start("order-1", orders, nil)
			},
			want: "commit start",
		},
		"invalid instance id": {
			run: func(tb testing.TB) {
				workflowtest.New(tb, workflowtest.Config{Definitions: []workflow.Definition{orders}}).Start(" ", orders, nil)
			},
			want: `start " "`,
		},
		"missing instance": {
			run: func(tb testing.TB) {
				workflowtest.New(tb, workflowtest.Config{Definitions: []workflow.Definition{orders}}).Run("missing")
			},
			want: `instance "missing"`,
		},
		"missing handler": {
			run: func(tb testing.TB) {
				h := workflowtest.New(tb, workflowtest.Config{Definitions: []workflow.Definition{orders}})
				h.Start("order-1", orders, nil)
				h.Run("order-1")
			},
			want: "was dead-lettered with code",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if message := failureOf(t, test.run); !strings.Contains(message, test.want) {
				t.Fatalf("failure = %q, want containing %q", message, test.want)
			}
		})
	}
}

func TestHarnessRejectsUnsupportedSteps(t *testing.T) {
	t.Parallel()

	timed, err := workflow.NewDefinition(workflow.DefinitionSpec{
		Name: "timed", Version: "1", Mode: workflow.Orchestration,
		Steps: []workflow.StepSpec{{Name: "wait", Kind: workflow.StepTimer, Timeout: time.Minute}},
	})
	if err != nil {
		t.Fatal(err)
	}
	message := failureOf(t, func(tb testing.TB) {
		h := workflowtest.New(tb, workflowtest.Config{Definitions: []workflow.Definition{timed}})
		h.Start("timed-1", timed, nil)
		h.Run("timed-1")
	})
	if !strings.Contains(message, "cannot process timer work") && !strings.Contains(message, "activity steps only") {
		t.Fatalf("failure = %q, want an unsupported-step message", message)
	}
}

// failureOf runs fn with a recorder whose Fatalf stops the goroutine as
// testing.T does, and returns the failure message, failing t if none.
func failureOf(t *testing.T, fn func(testing.TB)) string {
	t.Helper()
	recorder := &fatalRecorder{TB: t}
	var done sync.WaitGroup
	done.Go(func() { fn(recorder) })
	done.Wait()
	if !recorder.failed {
		t.Fatal("expected a test failure, got none")
	}
	return recorder.message
}

type fatalRecorder struct {
	testing.TB
	failed  bool
	message string
}

func (r *fatalRecorder) Helper() {}

func (r *fatalRecorder) Fatalf(format string, arguments ...any) {
	r.failed = true
	r.message = fmt.Sprintf(format, arguments...)
	runtime.Goexit()
}
