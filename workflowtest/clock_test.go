package workflowtest_test

import (
	"testing"
	"time"

	"github.com/faustbrian/go-workflow/v3/workflowtest"
)

func TestClockMovesOnlyWhenAdvanced(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 3, 1, 12, 0, 0, 0, time.FixedZone("x", 3600))
	clock := workflowtest.NewClock(start)
	if !clock.Now().Equal(start) || clock.Now().Location() != time.UTC {
		t.Fatalf("Now() = %v, want %v in UTC", clock.Now(), start)
	}
	clock.Advance(90 * time.Second)
	if got := clock.Now().Sub(start); got != 90*time.Second {
		t.Fatalf("Advance moved %v, want 90s", got)
	}
	before := clock.Now()
	clock.AdvanceTo(before.Add(-time.Hour))
	if !clock.Now().Equal(before) {
		t.Fatal("AdvanceTo moved the clock backwards")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("Advance(negative) did not panic")
		}
	}()
	clock.Advance(-time.Second)
}

func TestClockTimersFireWhenDue(t *testing.T) {
	t.Parallel()

	clock := workflowtest.NewClock(time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC))
	immediate := clock.NewTimer(0)
	select {
	case <-immediate.C():
	default:
		t.Fatal("zero-duration timer did not fire")
	}
	if immediate.Stop() {
		t.Fatal("Stop() after firing = true")
	}

	later := clock.NewTimer(time.Minute)
	stopped := clock.NewTimer(time.Minute)
	if !stopped.Stop() {
		t.Fatal("Stop() before firing = false")
	}
	clock.Advance(59 * time.Second)
	select {
	case <-later.C():
		t.Fatal("timer fired early")
	default:
	}
	clock.Advance(time.Second)
	select {
	case fired := <-later.C():
		if !fired.Equal(clock.Now()) {
			t.Fatalf("timer fired at %v, want %v", fired, clock.Now())
		}
	default:
		t.Fatal("timer did not fire when due")
	}
	select {
	case <-stopped.C():
		t.Fatal("stopped timer fired")
	default:
	}
	clock.Advance(time.Hour)
	select {
	case <-later.C():
		t.Fatal("timer fired twice")
	default:
	}
}
