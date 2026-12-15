package workflow

// String methods return stable lowercase names for diagnostics and logs.
// An undeclared value returns the empty string, as OperatorAction.String does.

// String returns the stable lowercase name of the execution mode.
func (value ExecutionMode) String() string {
	switch value {
	case Orchestration:
		return "orchestration"
	case Choreography:
		return "choreography"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the step kind.
func (value StepKind) String() string {
	switch value {
	case StepActivity:
		return "activity"
	case StepSignal:
		return "signal"
	case StepTimer:
		return "timer"
	case StepChild:
		return "child"
	case StepParallel:
		return "parallel"
	case StepJoin:
		return "join"
	case StepRace:
		return "race"
	case StepApproval:
		return "approval"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the event kind.
func (value EventKind) String() string {
	switch value {
	case EventInstanceStarted:
		return "instance-started"
	case EventInstancePaused:
		return "instance-paused"
	case EventInstanceResumed:
		return "instance-resumed"
	case EventCancellationRequested:
		return "cancellation-requested"
	case EventInstanceCancelled:
		return "instance-cancelled"
	case EventInstanceCompleted:
		return "instance-completed"
	case EventInstanceFailed:
		return "instance-failed"
	case EventInstanceTerminated:
		return "instance-terminated"
	case EventDefinitionMigrated:
		return "definition-migrated"
	case EventContinuedAsNew:
		return "continued-as-new"
	case EventActivityScheduled:
		return "activity-scheduled"
	case EventActivityAttemptStarted:
		return "activity-attempt-started"
	case EventActivityAttemptSucceeded:
		return "activity-attempt-succeeded"
	case EventActivityAttemptFailed:
		return "activity-attempt-failed"
	case EventActivityAttemptUnknown:
		return "activity-attempt-unknown"
	case EventActivityRetryScheduled:
		return "activity-retry-scheduled"
	case EventTimerScheduled:
		return "timer-scheduled"
	case EventTimerFired:
		return "timer-fired"
	case EventSignalReceived:
		return "signal-received"
	case EventCompensationScheduled:
		return "compensation-scheduled"
	case EventCompensationAttemptStarted:
		return "compensation-attempt-started"
	case EventCompensationAttemptSucceeded:
		return "compensation-attempt-succeeded"
	case EventCompensationAttemptFailed:
		return "compensation-attempt-failed"
	case EventCompensationAttemptUnknown:
		return "compensation-attempt-unknown"
	case EventCompensationRetryScheduled:
		return "compensation-retry-scheduled"
	case EventCompensationManuallyResolved:
		return "compensation-manually-resolved"
	case EventOperatorCommandRecorded:
		return "operator-command-recorded"
	case EventRaceWon:
		return "race-won"
	case EventChildScheduled:
		return "child-scheduled"
	case EventChildCompleted:
		return "child-completed"
	case EventChildFailed:
		return "child-failed"
	case EventChildStartAttempted:
		return "child-start-attempted"
	case EventChildStarted:
		return "child-started"
	case EventChildStartFailed:
		return "child-start-failed"
	case EventChildStartUnknown:
		return "child-start-unknown"
	case EventChildStartRetryScheduled:
		return "child-start-retry-scheduled"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the instance status.
func (value InstanceStatus) String() string {
	switch value {
	case StatusRunning:
		return "running"
	case StatusPaused:
		return "paused"
	case StatusCancelling:
		return "cancelling"
	case StatusCompleted:
		return "completed"
	case StatusFailed:
		return "failed"
	case StatusCancelled:
		return "cancelled"
	case StatusTerminated:
		return "terminated"
	case StatusContinuedAsNew:
		return "continued-as-new"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the work kind.
func (value WorkKind) String() string {
	switch value {
	case WorkActivity:
		return "activity"
	case WorkTimer:
		return "timer"
	case WorkChild:
		return "child"
	case WorkPublication:
		return "publication"
	case WorkReconciliation:
		return "reconciliation"
	case WorkCompensation:
		return "compensation"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the orchestration decision kind.
func (value OrchestrationDecisionKind) String() string {
	switch value {
	case OrchestrationScheduled:
		return "scheduled"
	case OrchestrationWaiting:
		return "waiting"
	case OrchestrationCompleted:
		return "completed"
	case OrchestrationFailed:
		return "failed"
	case OrchestrationRecorded:
		return "recorded"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the work decision kind.
func (value WorkDecisionKind) String() string {
	switch value {
	case WorkComplete:
		return "complete"
	case WorkRetryDecision:
		return "retry"
	case WorkDeadLetterDecision:
		return "dead-letter"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the worker event kind.
func (value WorkerEventKind) String() string {
	switch value {
	case WorkerClaimFailed:
		return "claim-failed"
	case WorkerProcessingFailed:
		return "processing-failed"
	case WorkerLeaseLost:
		return "lease-lost"
	case WorkerWorkClaimed:
		return "work-claimed"
	case WorkerWorkReadmitted:
		return "work-readmitted"
	case WorkerProcessingStarted:
		return "processing-started"
	case WorkerLeaseRenewed:
		return "lease-renewed"
	case WorkerCompleted:
		return "completed"
	case WorkerRetryScheduled:
		return "retry-scheduled"
	case WorkerDeadLettered:
		return "dead-lettered"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the work disposition.
func (value WorkDisposition) String() string {
	switch value {
	case WorkRetry:
		return "retry"
	case WorkDeadLetter:
		return "dead-letter"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the activity outcome kind.
func (value ActivityOutcomeKind) String() string {
	switch value {
	case ActivitySucceeded:
		return "succeeded"
	case ActivityFailed:
		return "failed"
	case ActivityUnknown:
		return "unknown"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the activity progress status.
func (value ActivityProgressStatus) String() string {
	switch value {
	case ActivityProgressReady:
		return "ready"
	case ActivityProgressRunning:
		return "running"
	case ActivityProgressSucceeded:
		return "succeeded"
	case ActivityProgressFailed:
		return "failed"
	case ActivityProgressUnknown:
		return "unknown"
	case ActivityProgressRetryWaiting:
		return "retry-waiting"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the compensation progress status.
func (value CompensationProgressStatus) String() string {
	switch value {
	case CompensationReady:
		return "ready"
	case CompensationRunning:
		return "running"
	case CompensationSucceeded:
		return "succeeded"
	case CompensationFailed:
		return "failed"
	case CompensationUnknown:
		return "unknown"
	case CompensationRetryWaiting:
		return "retry-waiting"
	case CompensationManuallyResolved:
		return "manually-resolved"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the timer progress status.
func (value TimerProgressStatus) String() string {
	switch value {
	case TimerWaiting:
		return "waiting"
	case TimerFired:
		return "fired"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the instance list selection.
func (value InstanceListSelection) String() string {
	switch value {
	case ListActiveInstances:
		return "active"
	case ListArchivedInstances:
		return "archived"
	case ListAllInstances:
		return "all"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the transition reconciliation outcome.
func (value TransitionReconciliationOutcome) String() string {
	switch value {
	case TransitionMissing:
		return "missing"
	case TransitionCommitted:
		return "committed"
	case TransitionConflicting:
		return "conflicting"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the child start outcome kind.
func (value ChildStartOutcomeKind) String() string {
	switch value {
	case ChildStarted:
		return "started"
	case ChildStartFailed:
		return "failed"
	case ChildStartUnknown:
		return "unknown"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the child progress status.
func (value ChildProgressStatus) String() string {
	switch value {
	case ChildScheduled:
		return "scheduled"
	case ChildSucceeded:
		return "succeeded"
	case ChildFailed:
		return "failed"
	case ChildStartRunning:
		return "start-running"
	case ChildActive:
		return "active"
	case ChildStartFailedStatus:
		return "start-failed"
	case ChildStartUnknownStatus:
		return "start-unknown"
	case ChildStartRetryWaiting:
		return "start-retry-waiting"
	default:
		return ""
	}
}

// String returns the stable lowercase name of the store commit outcome.
func (value StoreCommitOutcome) String() string {
	switch value {
	case StoreCommitUnknown:
		return "unknown"
	case StoreCommitNotCommitted:
		return "not-committed"
	case StoreCommitCommitted:
		return "committed"
	default:
		return ""
	}
}
