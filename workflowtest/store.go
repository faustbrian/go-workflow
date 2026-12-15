package workflowtest

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	workflow "github.com/faustbrian/go-workflow/v3"
)

// WorkState is the lifecycle state of one stored work item.
type WorkState uint8

const (
	// WorkReady is due for a claim at or after its available time.
	WorkReady WorkState = 1
	// WorkLeased is owned by a live or expired lease.
	WorkLeased WorkState = 2
	// WorkCompleted was acknowledged through a live lease.
	WorkCompleted WorkState = 3
	// WorkDeadLettered was failed as poison work through a live lease.
	WorkDeadLettered WorkState = 4
)

// String returns the stable lowercase state name, or "" for an undeclared value.
func (state WorkState) String() string {
	switch state {
	case WorkReady:
		return "ready"
	case WorkLeased:
		return "leased"
	case WorkCompleted:
		return "completed"
	case WorkDeadLettered:
		return "dead-lettered"
	default:
		return ""
	}
}

// WorkRecord is a snapshot of one stored work item.
type WorkRecord struct {
	// Work is the committed pending work.
	Work workflow.PendingWork
	// State is the current lifecycle state.
	State WorkState
	// AvailableAt is the next admission time; retries move it forward.
	AvailableAt time.Time
	// Attempts counts claims, including expired-lease readmissions.
	Attempts uint32
	// Code is the latest retry or dead-letter classification.
	Code string
}

// Store is an in-memory workflow store for tests. It implements
// workflow.TransitionStore, workflow.ActivityExecutionStore and
// workflow.WorkStore and is safe for concurrent use. It is not durable and
// must not be used in production.
//
// Like the PostgreSQL adapter, it enforces the expected sequence and the
// instance's pinned definition reference, replays an exact transition
// idempotently, rejects a reused transition ID with different content, and
// fences every lease mutation by owner, token and expiry. It differs in four
// ways: it replays the complete next history on every commit and rejects an
// invalid one, where PostgreSQL trusts constructor validation; it claims
// strictly oldest-available first, with no per-tenant fairness ranking; it
// never returns StoreCommitUnknown, because nothing is committed after a
// failure; and a reused work ID fails with ErrInvalidStoreRequest instead of
// a driver uniqueness error.
type Store struct {
	mu          sync.Mutex
	definitions *workflow.Registry
	histories   map[string][]workflow.HistoryEvent
	pins        map[string]workflow.DefinitionReference
	transitions map[string]string
	work        map[string]*storedWork
}

type storedWork struct {
	work        workflow.PendingWork
	state       WorkState
	availableAt time.Time
	attempts    uint32
	token       uint64
	owner       string
	expiresAt   time.Time
	code        string
}

var (
	_ workflow.ActivityExecutionStore = (*Store)(nil)
	_ workflow.WorkStore              = (*Store)(nil)
)

// NewStore returns an empty store that validates every commit by replaying
// the complete next history against definitions.
func NewStore(definitions *workflow.Registry) *Store {
	return &Store{
		definitions: definitions,
		histories:   make(map[string][]workflow.HistoryEvent),
		pins:        make(map[string]workflow.DefinitionReference),
		transitions: make(map[string]string),
		work:        make(map[string]*storedWork),
	}
}

// Commit atomically appends the transition's history and work. An exact
// replay of a committed transition is a no-op. Every rejection is classified
// as StoreCommitNotCommitted because nothing was stored.
func (store *Store) Commit(ctx context.Context, transition workflow.Transition) error {
	if err := ctx.Err(); err != nil {
		return workflow.NewStoreCommitError(workflow.StoreCommitNotCommitted, err)
	}
	if !transition.Valid() {
		return workflow.NewStoreCommitError(workflow.StoreCommitNotCommitted, workflow.ErrInvalidStoreRequest)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if fingerprint, exists := store.transitions[transition.ID()]; exists {
		if fingerprint == transition.Fingerprint() {
			return nil
		}
		return workflow.NewStoreCommitError(workflow.StoreCommitNotCommitted, workflow.ErrDuplicateTransition)
	}
	history := store.histories[transition.InstanceID()]
	if len(history) == 0 && transition.ExpectedSequence() > 0 {
		return workflow.NewStoreCommitError(workflow.StoreCommitNotCommitted, workflow.ErrStoreNotFound)
	}
	if transition.ExpectedSequence() != uint64(len(history)) ||
		(len(history) > 0 && transition.Definition() != store.pins[transition.InstanceID()]) {
		return workflow.NewStoreCommitError(workflow.StoreCommitNotCommitted, workflow.ErrStoreConflict)
	}
	next := append(slices.Clone(history), transition.Events()...)
	replayed, err := workflow.Replay(store.definitions, next)
	if err != nil {
		return workflow.NewStoreCommitError(workflow.StoreCommitNotCommitted, err)
	}
	for _, work := range transition.Work() {
		if _, exists := store.work[work.ID()]; exists {
			return workflow.NewStoreCommitError(workflow.StoreCommitNotCommitted,
				fmt.Errorf("%w: work %q already exists", workflow.ErrInvalidStoreRequest, work.ID()))
		}
	}
	store.histories[transition.InstanceID()] = next
	// A committed EventDefinitionMigrated moves the pin to the migrated target.
	store.pins[transition.InstanceID()] = replayed.Definition()
	for _, work := range transition.Work() {
		store.work[work.ID()] = &storedWork{work: work, state: WorkReady, availableAt: work.AvailableAt()}
	}
	store.transitions[transition.ID()] = transition.Fingerprint()
	return nil
}

// History returns one validated forward page of an instance's history. A
// cursor at or past the last event returns an empty page, as PostgreSQL does;
// an unknown instance returns ErrStoreNotFound.
func (store *Store) History(ctx context.Context, query workflow.HistoryQuery) (workflow.HistoryPage, error) {
	if err := ctx.Err(); err != nil {
		return workflow.HistoryPage{}, err
	}
	if !query.Valid() {
		return workflow.HistoryPage{}, workflow.ErrInvalidStoreRequest
	}
	store.mu.Lock()
	history := store.histories[query.InstanceID()]
	store.mu.Unlock()
	if len(history) == 0 {
		return workflow.HistoryPage{}, workflow.ErrStoreNotFound
	}
	start := len(history)
	if query.AfterSequence() < uint64(len(history)) {
		// #nosec G115 -- AfterSequence is below len(history), so it fits int.
		start = int(query.AfterSequence())
	}
	end := min(start+int(query.Limit()), len(history))
	return workflow.NewHistoryPage(query, history[start:end], end < len(history))
}

// ReconcileTransition reports whether a transition identity committed with
// the same fingerprint.
func (store *Store) ReconcileTransition(
	ctx context.Context,
	reconciliation workflow.TransitionReconciliation,
) (workflow.TransitionReconciliationOutcome, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	fingerprint, exists := store.transitions[reconciliation.TransitionID()]
	switch {
	case !exists:
		return workflow.TransitionMissing, nil
	case fingerprint != reconciliation.Fingerprint():
		return workflow.TransitionConflicting, nil
	default:
		return workflow.TransitionCommitted, nil
	}
}

// Claim leases due ready work and expired leases, oldest available first,
// incrementing attempts and fencing tokens. Work past its deadline is never
// claimed, and lease expiry is clamped to the work deadline.
func (store *Store) Claim(ctx context.Context, request workflow.WorkClaimRequest) ([]workflow.WorkLease, error) {
	return store.claim(ctx, request, "")
}

// claim leases due work like Claim, limited to one instance when instanceID
// is not empty.
func (store *Store) claim(ctx context.Context, request workflow.WorkClaimRequest, instanceID string) ([]workflow.WorkLease, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !request.Valid() {
		return nil, workflow.ErrInvalidStoreRequest
	}
	now := request.Now()
	store.mu.Lock()
	defer store.mu.Unlock()
	candidates := make([]*storedWork, 0, len(store.work))
	for _, record := range store.work {
		due := (record.state == WorkReady && !record.availableAt.After(now)) ||
			(record.state == WorkLeased && !record.expiresAt.After(now))
		if due && record.work.Deadline().After(now) && (instanceID == "" || record.work.InstanceID() == instanceID) {
			candidates = append(candidates, record)
		}
	}
	slices.SortFunc(candidates, func(left, right *storedWork) int {
		return cmp.Or(left.availableAt.Compare(right.availableAt), cmp.Compare(left.work.ID(), right.work.ID()))
	})
	candidates = candidates[:min(len(candidates), int(request.Limit()))]
	leases := make([]workflow.WorkLease, 0, len(candidates))
	for _, record := range candidates {
		expiresAt := now.Add(request.LeaseDuration())
		if expiresAt.After(record.work.Deadline()) {
			expiresAt = record.work.Deadline()
		}
		lease, err := workflow.NewWorkLease(workflow.WorkLeaseSpec{
			Work: record.work, Owner: request.Owner(), Token: record.token + 1,
			Attempt: record.attempts + 1, ClaimedAt: now, ExpiresAt: expiresAt,
		})
		if err != nil {
			return nil, err
		}
		record.state, record.owner, record.expiresAt = WorkLeased, request.Owner(), expiresAt
		record.token++
		record.attempts++
		leases = append(leases, lease)
	}
	return leases, nil
}

// Renew extends a live lease to Now plus ExtendBy, clamped to the deadline.
func (store *Store) Renew(ctx context.Context, renewal workflow.WorkLeaseRenewal) (workflow.WorkLease, error) {
	if err := ctx.Err(); err != nil {
		return workflow.WorkLease{}, err
	}
	if !renewal.Valid() {
		return workflow.WorkLease{}, workflow.ErrInvalidStoreRequest
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	record, err := store.liveLease(renewal.WorkID(), renewal.Owner(), renewal.Token(), renewal.Now())
	if err != nil {
		return workflow.WorkLease{}, err
	}
	if !record.work.Deadline().After(renewal.Now()) {
		return workflow.WorkLease{}, workflow.ErrStaleWorkLease
	}
	expiresAt := renewal.Now().Add(renewal.ExtendBy())
	if expiresAt.After(record.work.Deadline()) {
		expiresAt = record.work.Deadline()
	}
	lease, err := workflow.NewWorkLease(workflow.WorkLeaseSpec{
		Work: record.work, Owner: record.owner, Token: record.token,
		Attempt: record.attempts, ClaimedAt: renewal.Now(), ExpiresAt: expiresAt,
	})
	if err != nil {
		return workflow.WorkLease{}, err
	}
	record.expiresAt = expiresAt
	return lease, nil
}

// Complete acknowledges work through a live lease.
func (store *Store) Complete(ctx context.Context, completion workflow.WorkCompletion) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !completion.Valid() {
		return workflow.ErrInvalidStoreRequest
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	record, err := store.liveLease(completion.WorkID(), completion.Owner(), completion.Token(), completion.CompletedAt())
	if err != nil {
		return err
	}
	record.state, record.owner, record.expiresAt = WorkCompleted, "", time.Time{}
	return nil
}

// Fail releases retryable work at its retry time or dead-letters it, through
// a live lease.
func (store *Store) Fail(ctx context.Context, failure workflow.WorkFailure) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !failure.Valid() {
		return workflow.ErrInvalidStoreRequest
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	record, err := store.liveLease(failure.WorkID(), failure.Owner(), failure.Token(), failure.FailedAt())
	if err != nil {
		return err
	}
	record.code, record.owner, record.expiresAt = failure.Code(), "", time.Time{}
	if failure.Disposition() == workflow.WorkRetry {
		record.state, record.availableAt = WorkReady, failure.RetryAt()
		return nil
	}
	record.state = WorkDeadLettered
	return nil
}

func (store *Store) liveLease(workID, owner string, token uint64, now time.Time) (*storedWork, error) {
	record, exists := store.work[workID]
	if !exists || record.state != WorkLeased || record.owner != owner || record.token != token ||
		!record.expiresAt.After(now) {
		return nil, workflow.ErrStaleWorkLease
	}
	return record, nil
}

// Instance replays the complete stored history of one instance.
func (store *Store) Instance(instanceID string) (workflow.Instance, error) {
	store.mu.Lock()
	history := slices.Clone(store.histories[instanceID])
	store.mu.Unlock()
	if len(history) == 0 {
		return workflow.Instance{}, workflow.ErrStoreNotFound
	}
	return workflow.Replay(store.definitions, history)
}

// Work returns snapshots of every stored work item for one instance, ordered
// by creation sequence and then work ID.
func (store *Store) Work(instanceID string) []WorkRecord {
	store.mu.Lock()
	defer store.mu.Unlock()
	records := make([]WorkRecord, 0)
	for _, record := range store.work {
		if record.work.InstanceID() != instanceID {
			continue
		}
		records = append(records, WorkRecord{
			Work: record.work, State: record.state, AvailableAt: record.availableAt,
			Attempts: record.attempts, Code: record.code,
		})
	}
	slices.SortFunc(records, func(left, right WorkRecord) int {
		return cmp.Or(cmp.Compare(left.Work.Sequence(), right.Work.Sequence()), cmp.Compare(left.Work.ID(), right.Work.ID()))
	})
	return records
}

// nextAvailable returns the earliest future admission time of one instance's
// ready work that is still before its deadline.
func (store *Store) nextAvailable(instanceID string, now time.Time) (time.Time, bool) {
	store.mu.Lock()
	defer store.mu.Unlock()
	var next time.Time
	for _, record := range store.work {
		if record.work.InstanceID() != instanceID || record.state != WorkReady ||
			!record.availableAt.After(now) || !record.work.Deadline().After(record.availableAt) {
			continue
		}
		if next.IsZero() || record.availableAt.Before(next) {
			next = record.availableAt
		}
	}
	return next, !next.IsZero()
}
