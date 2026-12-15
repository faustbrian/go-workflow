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
// The harness supports activity steps and their compensations. Timer,
// signal, child, parallel, race and approval steps, and reconciliation of
// unknown outcomes, fail the test with a message naming the unsupported work.
package workflowtest
