package workflowtest

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	workflow "github.com/faustbrian/go-workflow/v3"
)

const (
	harnessOwner       = "workflowtest"
	harnessWorkWindow  = 24 * time.Hour
	harnessMaxSteps    = 10_000
	harnessPageSize    = 256
	harnessMaxEvents   = 100_000
	harnessLease       = 5 * time.Minute
	harnessRenewEvery  = time.Minute
	harnessFinalizeFor = 5 * time.Second
)

// Config supplies a Harness's definitions and handlers.
type Config struct {
	// Definitions are compiled into the harness registry.
	Definitions []workflow.Definition
	// Activities are forward activity handlers, keyed by their names.
	Activities []workflow.Activity
	// Compensations are compensating handlers, keyed by their names.
	Compensations []workflow.Activity
	// Start is the manual clock's initial time; zero selects the current wall
	// time. Activity.Execute enforces attempt deadlines against the process
	// wall clock, so a start far in the past makes every attempt expire.
	Start time.Time
	// CompensateOnFailure makes Run compensate every succeeded step that
	// declares compensation, in reverse definition order, before it commits a
	// failed terminal outcome. Each compensation receives its step's result as
	// input. Run commits the failure only after every compensation has
	// succeeded or been manually resolved; otherwise it returns the running
	// instance, so a test can commit NewOperatorCompensationResolution and run
	// again. Without it, Run commits the failure directly. go-workflow itself
	// never compensates automatically; this models the application's saga policy.
	CompensateOnFailure bool
}

// Harness admits workflow instances and drives their due activity and
// compensation work through the production Worker and processors, against a
// Store and a manual Clock. Methods fail the test on any error, so test code
// needs no error handling. A Harness is not safe for concurrent use.
//
// Handlers run on a worker goroutine, so they must report problems through
// their ActivityOutcome: calling t.Fatal or t.FailNow inside a handler stops
// only that goroutine and makes Run wait forever.
type Harness struct {
	t                   testing.TB
	store               *Store
	clock               *Clock
	definitions         *workflow.Registry
	declared            []workflow.Definition
	activities          map[string]workflow.Activity
	compensations       map[string]workflow.Activity
	compensateOnFailure bool
	mu                  sync.Mutex
	calls               map[string]int
	sequence            uint64
}

// New compiles config and returns a harness. It fails t on invalid
// definitions or duplicate handler names.
func New(t testing.TB, config Config) *Harness {
	t.Helper()
	definitions, err := workflow.CompileDefinitions(config.Definitions...)
	if err != nil {
		t.Fatalf("workflowtest: compile definitions: %v", err)
	}
	start := config.Start
	if start.IsZero() {
		start = time.Now()
	}
	harness := &Harness{
		t: t, store: NewStore(definitions), clock: NewClock(start), definitions: definitions,
		declared:   slices.Clone(config.Definitions),
		activities: make(map[string]workflow.Activity), compensations: make(map[string]workflow.Activity),
		compensateOnFailure: config.CompensateOnFailure, calls: make(map[string]int),
	}
	for _, activity := range config.Activities {
		harness.register(harness.activities, activity)
	}
	for _, activity := range config.Compensations {
		harness.register(harness.compensations, activity)
	}
	return harness
}

func (harness *Harness) register(registry map[string]workflow.Activity, activity workflow.Activity) {
	harness.t.Helper()
	if _, exists := registry[activity.Name()]; exists {
		harness.t.Fatalf("workflowtest: duplicate handler %q", activity.Name())
	}
	registry[activity.Name()] = harness.counted(activity)
}

// counted wraps a handler so Calls can report how often the harness ran it.
func (harness *Harness) counted(activity workflow.Activity) workflow.Activity {
	harness.t.Helper()
	wrapped, err := workflow.NewActivity(activity.Name(), func(ctx context.Context, request workflow.ActivityRequest) workflow.ActivityOutcome {
		harness.mu.Lock()
		harness.calls[activity.Name()]++
		harness.mu.Unlock()
		outcome, err := activity.Execute(ctx, request)
		if err != nil {
			// An invalid outcome makes the processor record an unknown outcome,
			// exactly as it does for the wrapped handler's own execution error.
			return workflow.ActivityOutcome{}
		}
		return outcome
	})
	if err != nil {
		harness.t.Fatalf("workflowtest: register handler %q: %v", activity.Name(), err)
	}
	return wrapped
}

// Store returns the harness store for direct inspection or commits.
func (harness *Harness) Store() *Store { return harness.store }

// Clock returns the harness's manual clock.
func (harness *Harness) Clock() *Clock { return harness.clock }

// StubActivity registers a handler for target that always returns outcome,
// replacing any handler with that name. A target declared as any step's
// compensation is stubbed only as a compensation, even if a step also uses it
// as a forward activity; register such a forward handler through
// Config.Activities. Any other target is stubbed as a forward activity. It
// fails the test on an invalid outcome.
func (harness *Harness) StubActivity(target string, outcome workflow.ActivityOutcomeSpec) {
	harness.t.Helper()
	fixed, err := workflow.NewActivityOutcome(outcome)
	if err != nil {
		harness.t.Fatalf("workflowtest: stub %q outcome: %v", target, err)
	}
	stub, err := workflow.NewActivity(target, func(context.Context, workflow.ActivityRequest) workflow.ActivityOutcome {
		return fixed
	})
	if err != nil {
		harness.t.Fatalf("workflowtest: stub %q: %v", target, err)
	}
	if harness.isCompensationTarget(target) {
		harness.compensations[target] = harness.counted(stub)
		return
	}
	harness.activities[target] = harness.counted(stub)
}

func (harness *Harness) isCompensationTarget(target string) bool {
	for _, definition := range harness.declared {
		for _, step := range definition.Steps() {
			if step.Compensation != nil && step.Compensation.Target == target {
				return true
			}
		}
	}
	return false
}

// Calls reports how many times the harness invoked the handler named target.
func (harness *Harness) Calls(target string) int {
	harness.mu.Lock()
	defer harness.mu.Unlock()
	return harness.calls[target]
}

// Start admits instanceID pinned to definition, with input as the instance
// input that every activity step receives. It fails the test if the
// definition is not registered or the instance already exists.
func (harness *Harness) Start(instanceID string, definition workflow.Definition, input []byte) {
	harness.t.Helper()
	started, err := workflow.NewHistoryEvent(workflow.HistoryEventSpec{
		Sequence: 1, InstanceID: instanceID, Kind: workflow.EventInstanceStarted,
		OccurredAt: harness.clock.Now(), Definition: definition.Reference(), Data: input,
	})
	if err != nil {
		harness.t.Fatalf("workflowtest: start %q: %v", instanceID, err)
	}
	harness.commit(instanceID, "start", workflow.TransitionSpec{
		InstanceID: instanceID, Definition: definition.Reference(), Events: []workflow.HistoryEvent{started},
	})
}

func (harness *Harness) commit(instanceID, label string, spec workflow.TransitionSpec) {
	harness.t.Helper()
	spec.ID = harness.nextID(instanceID, label)
	transition, err := workflow.NewTransition(spec)
	if err != nil {
		harness.t.Fatalf("workflowtest: %s %q: %v", label, instanceID, err)
	}
	harness.commitTransition(instanceID, label, transition)
}

func (harness *Harness) commitTransition(instanceID, label string, transition workflow.Transition) {
	harness.t.Helper()
	if err := harness.store.Commit(context.Background(), transition); err != nil {
		harness.t.Fatalf("workflowtest: commit %s for %q: %v", label, instanceID, err)
	}
}

func (harness *Harness) nextID(instanceID, label string) string {
	harness.sequence++
	return fmt.Sprintf("%s.%s.%d", instanceID, label, harness.sequence)
}

// Instance returns the replayed current state of instanceID.
func (harness *Harness) Instance(instanceID string) workflow.Instance {
	harness.t.Helper()
	instance, err := harness.store.Instance(instanceID)
	if err != nil {
		harness.t.Fatalf("workflowtest: instance %q: %v", instanceID, err)
	}
	return instance
}

// Run drives instanceID until it reaches a terminal status or waits on
// something the harness cannot supply. It commits each orchestration
// decision, processes the instance's due work through the production
// processors, and when only future work remains, such as a retry, advances the
// shared manual clock to it. Work it schedules is admissible for 24 hours of
// manual time. It returns the replayed instance; a running status means the
// instance is waiting, for example on a signal, an approval, an unknown
// activity outcome or an unsettled compensation. Timer and child work, and
// parallel admission, fail the test. See Config.CompensateOnFailure for failed
// outcomes.
func (harness *Harness) Run(instanceID string) workflow.Instance {
	harness.t.Helper()
	for range harnessMaxSteps {
		instance := harness.Instance(instanceID)
		if instance.Status() != workflow.StatusRunning {
			return instance
		}
		definition := harness.definition(instance)
		decision := harness.decide(instance, definition)
		switch decision.Kind() {
		case workflow.OrchestrationScheduled, workflow.OrchestrationRecorded, workflow.OrchestrationCompleted:
			harness.commitTransition(instanceID, decision.Kind().String(), decision.Transition())
		case workflow.OrchestrationFailed:
			if harness.compensateOnFailure {
				if harness.compensate(instance, definition) {
					continue
				}
				if !compensationsSettled(instance, definition) {
					return instance
				}
			}
			harness.commitTransition(instanceID, decision.Kind().String(), decision.Transition())
		case workflow.OrchestrationWaiting:
			if harness.drain(instanceID) || harness.advanceToNextWork(instanceID) {
				continue
			}
			return instance
		default:
			harness.t.Fatalf("workflowtest: unexpected decision %s for %q", decision.Kind(), instanceID)
		}
	}
	harness.t.Fatalf("workflowtest: %q did not settle within %d steps", instanceID, harnessMaxSteps)
	return workflow.Instance{}
}

func (harness *Harness) definition(instance workflow.Instance) workflow.Definition {
	harness.t.Helper()
	reference := instance.Definition()
	definition, err := harness.definitions.Resolve(reference.Name(), reference.Version())
	if err != nil {
		harness.t.Fatalf("workflowtest: resolve %s/%s: %v", reference.Name(), reference.Version(), err)
	}
	return definition
}

func (harness *Harness) decide(instance workflow.Instance, definition workflow.Definition) workflow.OrchestrationDecision {
	harness.t.Helper()
	now := harness.clock.Now()
	id := harness.nextID(instance.ID(), "decision")
	decision, err := workflow.NewOrchestrationDecision(workflow.OrchestrationDecisionSpec{
		TransitionID: id, WorkID: id, Instance: instance, Definition: definition,
		DecidedAt: now, Deadline: now.Add(harnessWorkWindow), IdempotencyKey: id,
		Input: instance.Input(),
	})
	if err != nil {
		harness.t.Fatalf("workflowtest: decide next step for %q: %v (the harness supports activity steps only)", instance.ID(), err)
	}
	return decision
}

// compensate schedules and drives every outstanding compensation and reports
// whether it scheduled any.
func (harness *Harness) compensate(instance workflow.Instance, definition workflow.Definition) bool {
	harness.t.Helper()
	steps := definition.Steps()
	scheduled := false
	for _, step := range slices.Backward(steps) {
		if step.Compensation == nil {
			continue
		}
		progress, exists := instance.Activity(step.Name)
		if !exists || progress.Status() != workflow.ActivityProgressSucceeded {
			continue
		}
		if _, compensated := instance.Compensation(step.Name); compensated {
			continue
		}
		now := harness.clock.Now()
		id := harness.nextID(instance.ID(), "compensate")
		transition, err := workflow.NewCompensationSchedule(workflow.CompensationScheduleSpec{
			TransitionID: id, WorkID: id, Instance: instance, Definition: definition,
			StepName: step.Name, Attempt: 1, IdempotencyKey: id,
			ScheduledAt: now, Deadline: now.Add(harnessWorkWindow), Input: progress.Result(),
		})
		if err != nil {
			harness.t.Fatalf("workflowtest: schedule compensation of %q for %q: %v", step.Name, instance.ID(), err)
		}
		harness.commitTransition(instance.ID(), "compensate", transition)
		scheduled = true
		for harness.drain(instance.ID()) || harness.advanceToNextWork(instance.ID()) {
		}
		instance = harness.Instance(instance.ID())
	}
	return scheduled
}

// compensationsSettled reports whether every succeeded step that declares
// compensation has a compensation that succeeded or was manually resolved.
func compensationsSettled(instance workflow.Instance, definition workflow.Definition) bool {
	for _, step := range definition.Steps() {
		progress, exists := instance.Activity(step.Name)
		if step.Compensation == nil || !exists || progress.Status() != workflow.ActivityProgressSucceeded {
			continue
		}
		compensation, _ := instance.Compensation(step.Name)
		if compensation.Status() != workflow.CompensationSucceeded &&
			compensation.Status() != workflow.CompensationManuallyResolved {
			return false
		}
	}
	return true
}

// drain claims and processes the instance's due work and reports whether it
// processed any. Other instances' work stays untouched.
func (harness *Harness) drain(instanceID string) bool {
	harness.t.Helper()
	worker := harness.worker()
	processed := false
	for {
		request, err := workflow.NewWorkClaimRequest(workflow.WorkClaimRequestSpec{
			Owner: harnessOwner, Now: harness.clock.Now(), LeaseDuration: harnessLease,
			Limit: workflow.MaxWorkClaimItems,
		})
		if err != nil {
			harness.t.Fatalf("workflowtest: claim request: %v", err)
		}
		leases, err := harness.store.claim(context.Background(), request, instanceID)
		if err != nil {
			harness.t.Fatalf("workflowtest: claim work: %v", err)
		}
		if len(leases) == 0 {
			return processed
		}
		for _, lease := range leases {
			work := lease.Work()
			if err := worker.Handle(context.Background(), lease); err != nil {
				harness.t.Fatalf("workflowtest: process %s work %q: %v", work.Kind(), work.ID(), err)
			}
			harness.failOnDeadLetter(work)
		}
		processed = true
	}
}

// failOnDeadLetter fails the test when processing dead-lettered work, such as
// an activity with no registered handler, because Run could never progress it.
func (harness *Harness) failOnDeadLetter(work workflow.PendingWork) {
	harness.t.Helper()
	for _, record := range harness.store.Work(work.InstanceID()) {
		if record.Work.ID() == work.ID() && record.State == WorkDeadLettered {
			harness.t.Fatalf("workflowtest: %s work %q for %q was dead-lettered with code %q",
				work.Kind(), work.ID(), work.InstanceID(), record.Code)
		}
	}
}

func (harness *Harness) advanceToNextWork(instanceID string) bool {
	next, exists := harness.store.nextAvailable(instanceID, harness.clock.Now())
	if !exists {
		return false
	}
	harness.clock.AdvanceTo(next)
	return true
}

func (harness *Harness) worker() *workflow.Worker {
	harness.t.Helper()
	activities, err := workflow.CompileActivities(mapValues(harness.activities)...)
	if err != nil {
		harness.t.Fatalf("workflowtest: compile activities: %v", err)
	}
	compensations, err := workflow.CompileActivities(mapValues(harness.compensations)...)
	if err != nil {
		harness.t.Fatalf("workflowtest: compile compensations: %v", err)
	}
	activityProcessor, err := workflow.NewActivityWorkProcessor(workflow.ActivityWorkProcessorConfig{
		Store: harness.store, Definitions: harness.definitions, Activities: activities,
		Clock: harness.clock, PageSize: harnessPageSize, MaxHistoryEvents: harnessMaxEvents,
	})
	if err != nil {
		harness.t.Fatalf("workflowtest: activity processor: %v", err)
	}
	compensationProcessor, err := workflow.NewCompensationWorkProcessor(workflow.CompensationWorkProcessorConfig{
		Store: harness.store, Definitions: harness.definitions, Compensations: compensations,
		Clock: harness.clock, PageSize: harnessPageSize, MaxHistoryEvents: harnessMaxEvents,
	})
	if err != nil {
		harness.t.Fatalf("workflowtest: compensation processor: %v", err)
	}
	worker, err := workflow.NewWorker(workflow.WorkerConfig{
		Store: harness.store, Clock: harness.clock, Owner: harnessOwner,
		Processor:     kindProcessor{activity: activityProcessor, compensation: compensationProcessor},
		MaxConcurrent: 1, ClaimLimit: 1, LeaseDuration: harnessLease, RenewEvery: harnessRenewEvery,
		PollInterval: time.Second, FinalizeTimeout: harnessFinalizeFor,
	})
	if err != nil {
		harness.t.Fatalf("workflowtest: worker: %v", err)
	}
	return worker
}

func mapValues(registry map[string]workflow.Activity) []workflow.Activity {
	activities := make([]workflow.Activity, 0, len(registry))
	for _, activity := range registry {
		activities = append(activities, activity)
	}
	return activities
}

// kindProcessor routes leased work to the processor for its kind.
type kindProcessor struct {
	activity     workflow.WorkProcessor
	compensation workflow.WorkProcessor
}

func (processor kindProcessor) Process(ctx context.Context, lease workflow.WorkLease) (workflow.WorkDecision, error) {
	switch kind := lease.Work().Kind(); kind {
	case workflow.WorkActivity:
		return processor.activity.Process(ctx, lease)
	case workflow.WorkCompensation:
		return processor.compensation.Process(ctx, lease)
	case workflow.WorkTimer, workflow.WorkChild, workflow.WorkPublication, workflow.WorkReconciliation:
		return workflow.WorkDecision{}, fmt.Errorf("workflowtest: the harness cannot process %s work", kind)
	default:
		return workflow.WorkDecision{}, fmt.Errorf("workflowtest: the harness cannot process %s work", kind)
	}
}

// AssertStatus fails the test unless instanceID has status.
func (harness *Harness) AssertStatus(instanceID string, status workflow.InstanceStatus) {
	harness.t.Helper()
	if got := harness.Instance(instanceID).Status(); got != status {
		harness.t.Fatalf("workflowtest: %q status = %s, want %s", instanceID, got, status)
	}
}

// AssertStepCompleted fails the test unless step of instanceID is a known
// success.
func (harness *Harness) AssertStepCompleted(instanceID, step string) {
	harness.t.Helper()
	progress, exists := harness.Instance(instanceID).Activity(step)
	if !exists {
		harness.t.Fatalf("workflowtest: %q step %q never ran", instanceID, step)
	}
	if progress.Status() != workflow.ActivityProgressSucceeded {
		harness.t.Fatalf("workflowtest: %q step %q is %s (code %q), want succeeded",
			instanceID, step, progress.Status(), progress.Code())
	}
}

// AssertCompensated fails the test unless step of instanceID was compensated
// successfully. Failed, unknown and manually resolved compensations fail it,
// because none of them is a successful rollback.
func (harness *Harness) AssertCompensated(instanceID, step string) {
	harness.t.Helper()
	progress, exists := harness.Instance(instanceID).Compensation(step)
	if !exists {
		harness.t.Fatalf("workflowtest: %q step %q was never compensated", instanceID, step)
	}
	if progress.Status() != workflow.CompensationSucceeded {
		harness.t.Fatalf("workflowtest: %q step %q compensation is %s (code %q), want succeeded",
			instanceID, step, progress.Status(), progress.Code())
	}
}
