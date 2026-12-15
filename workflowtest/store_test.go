package workflowtest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	workflow "github.com/faustbrian/go-workflow/v3"
	"github.com/faustbrian/go-workflow/v3/workflowtest"
)

type storeFixture struct {
	store      *workflowtest.Store
	definition workflow.Definition
	now        time.Time
}

func newStoreFixture(t *testing.T) storeFixture {
	t.Helper()
	definition := ordersDefinition(t)
	registry, err := workflow.CompileDefinitions(definition)
	if err != nil {
		t.Fatal(err)
	}
	return storeFixture{store: workflowtest.NewStore(registry), definition: definition, now: time.Now().UTC()}
}

func (fixture storeFixture) start(t *testing.T, instanceID string) workflow.Transition {
	t.Helper()
	return fixture.startAs(t, instanceID, "start-"+instanceID)
}

func (fixture storeFixture) startAs(t *testing.T, instanceID, transitionID string) workflow.Transition {
	t.Helper()
	event, err := workflow.NewHistoryEvent(workflow.HistoryEventSpec{
		Sequence: 1, InstanceID: instanceID, Kind: workflow.EventInstanceStarted,
		OccurredAt: fixture.now, Definition: fixture.definition.Reference(),
	})
	if err != nil {
		t.Fatal(err)
	}
	transition, err := workflow.NewTransition(workflow.TransitionSpec{
		ID: transitionID, InstanceID: instanceID, Definition: fixture.definition.Reference(),
		Events: []workflow.HistoryEvent{event},
	})
	if err != nil {
		t.Fatal(err)
	}
	return transition
}

func (fixture storeFixture) schedule(t *testing.T, instanceID, transitionID, workID string, deadline time.Duration) workflow.Transition {
	t.Helper()
	instance, err := fixture.store.Instance(instanceID)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := workflow.NewOrchestrationDecision(workflow.OrchestrationDecisionSpec{
		TransitionID: transitionID, WorkID: workID, Instance: instance, Definition: fixture.definition,
		DecidedAt: fixture.now, Deadline: fixture.now.Add(deadline), IdempotencyKey: workID,
	})
	if err != nil {
		t.Fatal(err)
	}
	return decision.Transition()
}

func notCommitted(t *testing.T, err, cause error) {
	t.Helper()
	if !errors.Is(err, cause) || workflow.StoreCommitOutcomeOf(err) != workflow.StoreCommitNotCommitted {
		t.Fatalf("Commit() error = %v (outcome %s), want not-committed %v", err, workflow.StoreCommitOutcomeOf(err), cause)
	}
}

func TestStoreCommitEnforcesSequenceIdempotencyAndReplay(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newStoreFixture(t)
	start := fixture.start(t, "order-1")
	if err := fixture.store.Commit(ctx, start); err != nil {
		t.Fatal(err)
	}
	if err := fixture.store.Commit(ctx, start); err != nil {
		t.Fatalf("exact replay error = %v", err)
	}
	notCommitted(t, fixture.store.Commit(ctx, fixture.startAs(t, "order-1", "restart-order-1")), workflow.ErrStoreConflict)

	schedule := fixture.schedule(t, "order-1", "start-order-1", "work-1", time.Hour)
	notCommitted(t, fixture.store.Commit(ctx, schedule), workflow.ErrDuplicateTransition)

	schedule = fixture.schedule(t, "order-1", "schedule-1", "work-1", time.Hour)
	if err := fixture.store.Commit(ctx, schedule); err != nil {
		t.Fatal(err)
	}
	if err := fixture.store.Commit(ctx, fixture.start(t, "order-2")); err != nil {
		t.Fatal(err)
	}
	notCommitted(t, fixture.store.Commit(ctx, fixture.schedule(t, "order-2", "schedule-2", "work-1", time.Hour)), workflow.ErrInvalidStoreRequest)

	unknownDefinition, err := workflow.NewDefinition(workflow.DefinitionSpec{
		Name: "unregistered", Version: "1", Mode: workflow.Orchestration,
		Steps: []workflow.StepSpec{workflow.ActivityStep("a", "b")},
	})
	if err != nil {
		t.Fatal(err)
	}
	event, err := workflow.NewHistoryEvent(workflow.HistoryEventSpec{
		Sequence: 1, InstanceID: "order-3", Kind: workflow.EventInstanceStarted,
		OccurredAt: fixture.now, Definition: unknownDefinition.Reference(),
	})
	if err != nil {
		t.Fatal(err)
	}
	unregistered, err := workflow.NewTransition(workflow.TransitionSpec{
		ID: "start-order-3", InstanceID: "order-3", Definition: unknownDefinition.Reference(),
		Events: []workflow.HistoryEvent{event},
	})
	if err != nil {
		t.Fatal(err)
	}
	notCommitted(t, fixture.store.Commit(ctx, unregistered), workflow.ErrDefinitionNotFound)
	if _, err := fixture.store.Instance("order-3"); !errors.Is(err, workflow.ErrStoreNotFound) {
		t.Fatalf("rejected instance exists: %v", err)
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	notCommitted(t, fixture.store.Commit(canceled, fixture.start(t, "order-4")), context.Canceled)
	notCommitted(t, fixture.store.Commit(ctx, workflow.Transition{}), workflow.ErrInvalidStoreRequest)

	for id, want := range map[string]workflow.TransitionReconciliationOutcome{
		"schedule-1": workflow.TransitionCommitted, "never": workflow.TransitionMissing,
	} {
		reconciliation, err := workflow.NewTransitionReconciliation(workflow.TransitionReconciliationSpec{
			TransitionID: id, Fingerprint: schedule.Fingerprint(),
		})
		if err != nil {
			t.Fatal(err)
		}
		if got, err := fixture.store.ReconcileTransition(ctx, reconciliation); err != nil || got != want {
			t.Fatalf("ReconcileTransition(%s) = %s, %v, want %s", id, got, err, want)
		}
	}
	conflicting, err := workflow.NewTransitionReconciliation(workflow.TransitionReconciliationSpec{
		TransitionID: "schedule-1", Fingerprint: start.Fingerprint(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := fixture.store.ReconcileTransition(ctx, conflicting); err != nil || got != workflow.TransitionConflicting {
		t.Fatalf("ReconcileTransition(conflicting) = %s, %v", got, err)
	}
	if _, err := fixture.store.ReconcileTransition(canceled, conflicting); !errors.Is(err, context.Canceled) {
		t.Fatalf("ReconcileTransition(canceled) error = %v", err)
	}
}

func TestStoreHistoryPages(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newStoreFixture(t)
	for _, transition := range []workflow.Transition{fixture.start(t, "order-1")} {
		if err := fixture.store.Commit(ctx, transition); err != nil {
			t.Fatal(err)
		}
	}
	if err := fixture.store.Commit(ctx, fixture.schedule(t, "order-1", "schedule-1", "work-1", time.Hour)); err != nil {
		t.Fatal(err)
	}
	query := func(after uint64, limit uint32) workflow.HistoryQuery {
		q, err := workflow.NewHistoryQuery(workflow.HistoryQuerySpec{InstanceID: "order-1", AfterSequence: after, Limit: limit})
		if err != nil {
			t.Fatal(err)
		}
		return q
	}
	page, err := fixture.store.History(ctx, query(0, 1))
	if err != nil || len(page.Events()) != 1 || !page.HasMore() || page.NextAfterSequence() != 1 {
		t.Fatalf("History(first page) = %d events, more %t, next %d, %v", len(page.Events()), page.HasMore(), page.NextAfterSequence(), err)
	}
	page, err = fixture.store.History(ctx, query(1, 10))
	if err != nil || len(page.Events()) != 1 || page.HasMore() {
		t.Fatalf("History(last page) = %d events, more %t, %v", len(page.Events()), page.HasMore(), err)
	}
	for _, after := range []uint64{2, 3} {
		page, err = fixture.store.History(ctx, query(after, 10))
		if err != nil || len(page.Events()) != 0 || page.HasMore() || page.NextAfterSequence() != after {
			t.Fatalf("History(after %d) = %d events, more %t, next %d, %v, want an empty page",
				after, len(page.Events()), page.HasMore(), page.NextAfterSequence(), err)
		}
	}
	missing, err := workflow.NewHistoryQuery(workflow.HistoryQuerySpec{InstanceID: "missing", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.store.History(ctx, missing); !errors.Is(err, workflow.ErrStoreNotFound) {
		t.Fatalf("History(missing) error = %v", err)
	}
	if _, err := fixture.store.History(ctx, workflow.HistoryQuery{}); !errors.Is(err, workflow.ErrInvalidStoreRequest) {
		t.Fatalf("History(invalid) error = %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := fixture.store.History(canceled, query(0, 1)); !errors.Is(err, context.Canceled) {
		t.Fatalf("History(canceled) error = %v", err)
	}
}

func TestStoreLeasesAreFenced(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newStoreFixture(t)
	if err := fixture.store.Commit(ctx, fixture.start(t, "order-1")); err != nil {
		t.Fatal(err)
	}
	if err := fixture.store.Commit(ctx, fixture.schedule(t, "order-1", "schedule-1", "work-1", 20*time.Minute)); err != nil {
		t.Fatal(err)
	}
	claim := func(owner string, now time.Time, lease time.Duration) []workflow.WorkLease {
		request, err := workflow.NewWorkClaimRequest(workflow.WorkClaimRequestSpec{Owner: owner, Now: now, LeaseDuration: lease, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		leases, err := fixture.store.Claim(ctx, request)
		if err != nil {
			t.Fatal(err)
		}
		return leases
	}
	if got := claim("a", fixture.now.Add(-time.Second), time.Minute); len(got) != 0 {
		t.Fatalf("Claim(before available) = %d leases", len(got))
	}
	first := claim("a", fixture.now, 15*time.Minute)
	if len(first) != 1 || first[0].Token() != 1 || first[0].Attempt() != 1 || first[0].Owner() != "a" {
		t.Fatalf("Claim() = %+v", first)
	}
	if got := claim("b", fixture.now.Add(time.Minute), time.Minute); len(got) != 0 {
		t.Fatal("live lease was claimed twice")
	}
	expired := fixture.now.Add(15 * time.Minute)
	second := claim("b", expired, time.Minute)
	if len(second) != 1 || second[0].Token() != 2 || second[0].Attempt() != 2 {
		t.Fatalf("Claim(expired lease) = %+v", second)
	}

	complete := func(lease workflow.WorkLease, at time.Time) error {
		completion, err := workflow.NewWorkCompletion(workflow.WorkCompletionSpec{
			WorkID: lease.Work().ID(), Owner: lease.Owner(), Token: lease.Token(), CompletedAt: at,
		})
		if err != nil {
			t.Fatal(err)
		}
		return fixture.store.Complete(ctx, completion)
	}
	if err := complete(first[0], expired); !errors.Is(err, workflow.ErrStaleWorkLease) {
		t.Fatalf("Complete(stale token) error = %v", err)
	}
	renewal, err := workflow.NewWorkLeaseRenewal(workflow.WorkLeaseRenewalSpec{
		WorkID: "work-1", Owner: "b", Token: 2, Now: expired, ExtendBy: 15 * time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	renewed, err := fixture.store.Renew(ctx, renewal)
	if err != nil || !renewed.ExpiresAt().Equal(fixture.now.Add(20*time.Minute)) {
		t.Fatalf("Renew() = %v, %v, want expiry clamped to the deadline", renewed.ExpiresAt(), err)
	}

	failure, err := workflow.NewWorkFailure(workflow.WorkFailureSpec{
		WorkID: "work-1", Owner: "b", Token: 2, FailedAt: expired, Code: "busy",
		Disposition: workflow.WorkRetry, RetryAt: expired.Add(time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.store.Fail(ctx, failure); err != nil {
		t.Fatal(err)
	}
	if got := claim("c", expired.Add(30*time.Second), time.Minute); len(got) != 0 {
		t.Fatal("retried work was claimed before its retry time")
	}
	third := claim("c", expired.Add(time.Minute), time.Minute)
	if len(third) != 1 || third[0].Attempt() != 3 {
		t.Fatalf("Claim(after retry) = %+v", third)
	}
	if err := complete(third[0], expired.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	records := fixture.store.Work("order-1")
	if len(records) != 1 || records[0].State != workflowtest.WorkCompleted || records[0].Attempts != 3 || records[0].Code != "busy" {
		t.Fatalf("Work() = %+v", records)
	}
	if _, err := fixture.store.Renew(ctx, renewal); !errors.Is(err, workflow.ErrStaleWorkLease) {
		t.Fatalf("Renew(completed) error = %v", err)
	}
}

func TestStoreDeadLettersAndDeadlines(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newStoreFixture(t)
	if err := fixture.store.Commit(ctx, fixture.start(t, "order-1")); err != nil {
		t.Fatal(err)
	}
	if err := fixture.store.Commit(ctx, fixture.schedule(t, "order-1", "schedule-1", "work-1", time.Minute)); err != nil {
		t.Fatal(err)
	}
	request := func(now time.Time) workflow.WorkClaimRequest {
		claim, err := workflow.NewWorkClaimRequest(workflow.WorkClaimRequestSpec{Owner: "a", Now: now, LeaseDuration: 10 * time.Minute, Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		return claim
	}
	if leases, err := fixture.store.Claim(ctx, request(fixture.now.Add(time.Minute))); err != nil || len(leases) != 0 {
		t.Fatalf("Claim(at deadline) = %d, %v", len(leases), err)
	}
	leases, err := fixture.store.Claim(ctx, request(fixture.now))
	if err != nil || len(leases) != 1 || !leases[0].ExpiresAt().Equal(fixture.now.Add(time.Minute)) {
		t.Fatalf("Claim() = %+v, %v, want expiry clamped to the deadline", leases, err)
	}
	failure, err := workflow.NewWorkFailure(workflow.WorkFailureSpec{
		WorkID: "work-1", Owner: "a", Token: 1, FailedAt: fixture.now, Code: "poison",
		Disposition: workflow.WorkDeadLetter,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.store.Fail(ctx, failure); err != nil {
		t.Fatal(err)
	}
	if err := fixture.store.Fail(ctx, failure); !errors.Is(err, workflow.ErrStaleWorkLease) {
		t.Fatalf("Fail(dead letter twice) error = %v", err)
	}
	records := fixture.store.Work("order-1")
	if len(records) != 1 || records[0].State != workflowtest.WorkDeadLettered || records[0].Code != "poison" {
		t.Fatalf("Work() = %+v", records)
	}
	if leases, err := fixture.store.Claim(ctx, request(fixture.now)); err != nil || len(leases) != 0 {
		t.Fatalf("Claim(dead letter) = %d, %v", len(leases), err)
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := fixture.store.Claim(canceled, request(fixture.now)); !errors.Is(err, context.Canceled) {
		t.Fatalf("Claim(canceled) error = %v", err)
	}
	if _, err := fixture.store.Claim(ctx, workflow.WorkClaimRequest{}); !errors.Is(err, workflow.ErrInvalidStoreRequest) {
		t.Fatalf("Claim(invalid) error = %v", err)
	}
	if err := fixture.store.Fail(canceled, failure); !errors.Is(err, context.Canceled) {
		t.Fatalf("Fail(canceled) error = %v", err)
	}
	if err := fixture.store.Fail(ctx, workflow.WorkFailure{}); !errors.Is(err, workflow.ErrInvalidStoreRequest) {
		t.Fatalf("Fail(invalid) error = %v", err)
	}
	if err := fixture.store.Complete(canceled, workflow.WorkCompletion{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Complete(canceled) error = %v", err)
	}
	if err := fixture.store.Complete(ctx, workflow.WorkCompletion{}); !errors.Is(err, workflow.ErrInvalidStoreRequest) {
		t.Fatalf("Complete(invalid) error = %v", err)
	}
	if _, err := fixture.store.Renew(canceled, workflow.WorkLeaseRenewal{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Renew(canceled) error = %v", err)
	}
	if _, err := fixture.store.Renew(ctx, workflow.WorkLeaseRenewal{}); !errors.Is(err, workflow.ErrInvalidStoreRequest) {
		t.Fatalf("Renew(invalid) error = %v", err)
	}
	for state, want := range map[workflowtest.WorkState]string{
		workflowtest.WorkReady: "ready", workflowtest.WorkLeased: "leased", workflowtest.WorkCompleted: "completed",
		workflowtest.WorkDeadLettered: "dead-lettered", 0: "",
	} {
		if got := state.String(); got != want {
			t.Errorf("WorkState(%d).String() = %q, want %q", state, got, want)
		}
	}
}

func TestStoreCommitEnforcesDefinitionPinAndExistence(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	orders := ordersDefinition(t)
	other, err := workflow.NewDefinition(workflow.DefinitionSpec{
		Name: "orders", Version: "2", Mode: workflow.Orchestration,
		Steps: []workflow.StepSpec{workflow.ActivityStep("reserve", "inventory.reserve")},
	})
	if err != nil {
		t.Fatal(err)
	}
	registry, err := workflow.CompileDefinitions(orders, other)
	if err != nil {
		t.Fatal(err)
	}
	fixture := storeFixture{store: workflowtest.NewStore(registry), definition: orders, now: time.Now().UTC()}
	paused := func(instanceID string, reference workflow.DefinitionReference) workflow.Transition {
		event, err := workflow.NewHistoryEvent(workflow.HistoryEventSpec{
			Sequence: 2, InstanceID: instanceID, Kind: workflow.EventInstancePaused, OccurredAt: fixture.now,
		})
		if err != nil {
			t.Fatal(err)
		}
		transition, err := workflow.NewTransition(workflow.TransitionSpec{
			ID: "pause-" + instanceID + "-" + reference.Version(), InstanceID: instanceID,
			ExpectedSequence: 1, Definition: reference, Events: []workflow.HistoryEvent{event},
		})
		if err != nil {
			t.Fatal(err)
		}
		return transition
	}

	notCommitted(t, fixture.store.Commit(ctx, paused("order-1", orders.Reference())), workflow.ErrStoreNotFound)
	if err := fixture.store.Commit(ctx, fixture.start(t, "order-1")); err != nil {
		t.Fatal(err)
	}
	notCommitted(t, fixture.store.Commit(ctx, paused("order-1", other.Reference())), workflow.ErrStoreConflict)
	if err := fixture.store.Commit(ctx, paused("order-1", orders.Reference())); err != nil {
		t.Fatalf("Commit(pinned definition) error = %v", err)
	}
}
