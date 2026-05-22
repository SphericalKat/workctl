package state

import "testing"

func TestCanTransitionAllowsWorkLifecycle(t *testing.T) {
	cases := []struct {
		from WorkStatus
		to   WorkStatus
	}{
		{WorkPending, WorkReady},
		{WorkReady, WorkClaimed},
		{WorkClaimed, WorkImplementing},
		{WorkImplementing, WorkVerifying},
		{WorkVerifying, WorkNeedsReview},
		{WorkNeedsReview, WorkDone},
	}
	for _, tc := range cases {
		if !CanTransition(tc.from, tc.to) {
			t.Fatalf("CanTransition(%q, %q) = false, want true", tc.from, tc.to)
		}
	}
}

func TestCanTransitionRejectsDoneToImplementing(t *testing.T) {
	if CanTransition(WorkDone, WorkImplementing) {
		t.Fatal("done work must not transition back to implementing")
	}
}

func TestCanTransitionRejectsTerminalReopen(t *testing.T) {
	for _, from := range []WorkStatus{WorkDone, WorkFailed, WorkAbandoned} {
		if CanTransition(from, WorkReady) {
			t.Fatalf("CanTransition(%q, ready) = true, want false", from)
		}
	}
}
