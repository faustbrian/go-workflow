// Package workflowtest provides an in-memory store, a manual clock and a test
// harness for go-workflow definitions. It is for tests only: the store keeps
// everything in process memory, and the harness processes activity and
// compensation work through the same Worker, ActivityWorkProcessor and
// CompensationWorkProcessor a service uses.
//
// A saga test admits an instance, stubs its activities and runs it:
//
//	h := workflowtest.New(t, workflowtest.Config{
//		Definitions: []workflow.Definition{orders},
//		CompensateOnFailure: true,
//	})
//	h.StubActivity("inventory.reserve", workflow.ActivityOutcomeSpec{Kind: workflow.ActivitySucceeded})
//	h.StubActivity("payments.charge", workflow.ActivityOutcomeSpec{Kind: workflow.ActivityFailed, Code: "declined"})
//	h.StubActivity("inventory.release", workflow.ActivityOutcomeSpec{Kind: workflow.ActivitySucceeded})
//	h.Start("order-42", orders, []byte("order-42"))
//	h.Run("order-42")
//	h.AssertStepCompleted("order-42", "reserve")
//	h.AssertCompensated("order-42", "reserve")
//	h.AssertStatus("order-42", workflow.StatusFailed)
//
// The harness executes activity steps and their compensations. A signal,
// approval or race step, an unknown activity outcome, or an unsettled
// compensation leaves Run returning the running instance so the test can act
// on it. Timer and child work and parallel admission fail the test with a
// message naming the unsupported work.
//
// Activity.Execute enforces each attempt's deadline against the process wall
// clock, not the manual clock. The harness clock therefore starts at the
// current wall time by default, and advancing it only moves deadlines later.
package workflowtest
