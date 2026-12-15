package workflowtest

import (
	"sync"
	"time"

	workflow "github.com/faustbrian/go-workflow/v3"
)

// Clock is a manual workflow.Clock. Time moves only through Advance and
// AdvanceTo, which fire every timer that has become due. It is safe for
// concurrent use.
type Clock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*manualTimer
}

var _ workflow.Clock = (*Clock)(nil)

// NewClock returns a manual clock at start, normalized to UTC.
func NewClock(start time.Time) *Clock {
	return &Clock{now: start.Round(0).UTC()}
}

// Now returns the current manual time.
func (clock *Clock) Now() time.Time {
	clock.mu.Lock()
	defer clock.mu.Unlock()
	return clock.now
}

// Advance moves time forward by a nonnegative duration and fires due timers,
// under one lock. A negative duration panics, because a workflow clock must
// not move back.
func (clock *Clock) Advance(duration time.Duration) {
	if duration < 0 {
		panic("workflowtest: clock cannot move backwards")
	}
	clock.mu.Lock()
	defer clock.mu.Unlock()
	clock.moveTo(clock.now.Add(duration))
}

// AdvanceTo moves time to target and fires due timers. A target before the
// current time leaves the clock unchanged.
func (clock *Clock) AdvanceTo(target time.Time) {
	clock.mu.Lock()
	defer clock.mu.Unlock()
	clock.moveTo(target.Round(0).UTC())
}

// moveTo requires clock.mu.
func (clock *Clock) moveTo(target time.Time) {
	if target.After(clock.now) {
		clock.now = target
	}
	remaining := clock.timers[:0]
	for _, timer := range clock.timers {
		if timer.fireIfDue(clock.now) {
			continue
		}
		remaining = append(remaining, timer)
	}
	clear(clock.timers[len(remaining):])
	clock.timers = remaining
}

// NewTimer returns a timer that fires once manual time reaches now+duration.
// A nonpositive duration fires immediately.
func (clock *Clock) NewTimer(duration time.Duration) workflow.ClockTimer {
	clock.mu.Lock()
	defer clock.mu.Unlock()
	timer := &manualTimer{channel: make(chan time.Time, 1), due: clock.now.Add(duration)}
	if !timer.fireIfDue(clock.now) {
		clock.timers = append(clock.timers, timer)
	}
	return timer
}

type manualTimer struct {
	mu      sync.Mutex
	channel chan time.Time
	due     time.Time
	done    bool
}

func (timer *manualTimer) fireIfDue(now time.Time) bool {
	timer.mu.Lock()
	defer timer.mu.Unlock()
	if timer.done {
		return true
	}
	if now.Before(timer.due) {
		return false
	}
	timer.done = true
	timer.channel <- now
	return true
}

func (timer *manualTimer) C() <-chan time.Time { return timer.channel }

func (timer *manualTimer) Stop() bool {
	timer.mu.Lock()
	defer timer.mu.Unlock()
	stopped := !timer.done
	timer.done = true
	return stopped
}
