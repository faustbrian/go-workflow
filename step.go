package workflow

import "time"

// The ActivityStep defaults are part of every definition fingerprint built
// with them, so they are frozen for v3: changing one would change the
// fingerprint of an unchanged definition and strand running instances.
const (
	// DefaultActivityTimeout is the attempt timeout ActivityStep selects.
	DefaultActivityTimeout = time.Minute
	// DefaultActivityPayloadLimit is the input and result byte allowance
	// ActivityStep selects.
	DefaultActivityPayloadLimit uint32 = 64 << 10
)

// DefaultActivityRetry returns the retry policy ActivityStep selects: three
// attempts, starting at one second and doubling up to one minute. It is a
// function so callers cannot change the frozen default.
func DefaultActivityRetry() RetryPolicy {
	return RetryPolicy{MaxAttempts: 3, InitialDelay: time.Second, MaxDelay: time.Minute}
}

// StepOption adjusts one StepSpec built by ActivityStep.
type StepOption func(*StepSpec)

// ActivityStep returns an activity StepSpec with documented defaults:
// DefaultActivityTimeout, DefaultActivityPayloadLimit for input and result,
// DefaultActivityRetry and no compensation. Options apply in order. It only
// fills the spec; NewDefinition still validates it, so invalid names, targets
// and option values are reported there.
func ActivityStep(name, target string, options ...StepOption) StepSpec {
	step := StepSpec{
		Name: name, Kind: StepActivity, Target: target,
		Timeout: DefaultActivityTimeout, InputLimit: DefaultActivityPayloadLimit,
		ResultLimit: DefaultActivityPayloadLimit, Retry: DefaultActivityRetry(),
	}
	for _, option := range options {
		if option != nil {
			option(&step)
		}
	}
	return step
}

// WithTimeout sets the attempt timeout.
func WithTimeout(timeout time.Duration) StepOption {
	return func(step *StepSpec) { step.Timeout = timeout }
}

// WithPayloadLimits sets the input and result byte allowances.
func WithPayloadLimits(input, result uint32) StepOption {
	return func(step *StepSpec) {
		step.InputLimit = input
		step.ResultLimit = result
	}
}

// WithRetry sets the semantic-attempt retry policy.
func WithRetry(policy RetryPolicy) StepOption {
	return func(step *StepSpec) { step.Retry = policy }
}

// WithCompensation declares a compensating activity. Zero Timeout,
// ResultLimit and Retry fields take the ActivityStep defaults; Target is
// required. Declaring compensation never schedules it automatically.
func WithCompensation(compensation CompensationSpec) StepOption {
	if compensation.Timeout == 0 {
		compensation.Timeout = DefaultActivityTimeout
	}
	if compensation.ResultLimit == 0 {
		compensation.ResultLimit = DefaultActivityPayloadLimit
	}
	if compensation.Retry == (RetryPolicy{}) {
		compensation.Retry = DefaultActivityRetry()
	}
	return func(step *StepSpec) {
		owned := compensation
		step.Compensation = &owned
	}
}
