package state

var allowedTransitions = map[WorkStatus]map[WorkStatus]bool{
	WorkPending: {
		WorkReady:             true,
		WorkBlockedOnApproval: true,
		WorkBlockedOnQuestion: true,
		WorkAbandoned:         true,
	},
	WorkReady: {
		WorkPending:           true,
		WorkClaimed:           true,
		WorkBlockedOnQuestion: true,
		WorkAbandoned:         true,
	},
	WorkClaimed: {
		WorkPlanning:          true,
		WorkImplementing:      true,
		WorkBlockedOnQuestion: true,
		WorkFailed:            true,
	},
	WorkPlanning: {
		WorkImplementing:      true,
		WorkBlockedOnQuestion: true,
		WorkBlockedOnApproval: true,
		WorkFailed:            true,
	},
	WorkBlockedOnQuestion: {
		WorkReady:        true,
		WorkClaimed:      true,
		WorkPlanning:     true,
		WorkImplementing: true,
		WorkFailed:       true,
	},
	WorkBlockedOnApproval: {
		WorkReady:        true,
		WorkClaimed:      true,
		WorkPlanning:     true,
		WorkImplementing: true,
		WorkFailed:       true,
	},
	WorkImplementing: {
		WorkVerifying:         true,
		WorkBlockedOnQuestion: true,
		WorkFailed:            true,
	},
	WorkVerifying: {
		WorkNeedsReview: true,
		WorkDone:        true,
		WorkFailed:      true,
	},
	WorkNeedsReview: {
		WorkDone:              true,
		WorkImplementing:      true,
		WorkBlockedOnQuestion: true,
		WorkFailed:            true,
	},
}

func CanTransition(from, to WorkStatus) bool {
	return allowedTransitions[from][to]
}
