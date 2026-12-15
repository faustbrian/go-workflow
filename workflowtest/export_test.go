package workflowtest

import "testing"

// Rebind returns a harness sharing h's state that reports failures to t, so
// tests can observe assertion failures without failing themselves.
func Rebind(h *Harness, t testing.TB) *Harness {
	return &Harness{
		t: t, store: h.store, clock: h.clock, definitions: h.definitions, declared: h.declared,
		activities: h.activities, compensations: h.compensations,
		compensateOnFailure: h.compensateOnFailure, calls: h.calls, sequence: h.sequence,
	}
}
