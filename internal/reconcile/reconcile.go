package reconcile

import (
	"fmt"
	"time"

	"github.com/sphericalkat/workctl/internal/lifecycle"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
)

type Summary struct {
	Ready       int      `json:"ready"`
	SweptClaims []string `json:"swept_claims"`
	Impacted    []string `json:"impacted"`
}

func Run(root string) (Summary, error) {
	s := store.New(root)
	lock, err := s.TryLock()
	if err != nil {
		return Summary{}, err
	}
	defer lock.Close()

	st, err := s.LoadState()
	if err != nil {
		return Summary{}, err
	}
	events, err := s.LoadEvents()
	if err != nil {
		return Summary{}, err
	}

	now := time.Now().UTC()
	nowText := now.Format(time.RFC3339)
	summary := Summary{}

	for i := range st.Work {
		item := &st.Work[i]
		switch item.Status {
		case state.WorkReady:
			item.BlockedBy = lifecycle.UnresolvedBlockers(*item, st)
			if len(item.BlockedBy) > 0 {
				item.Status = lifecycle.BlockedStatusFor(item.BlockedBy[0], st)
				item.UpdatedAt = nowText
			} else if !lifecycle.DependenciesDone(*item, st) {
				item.Status = state.WorkPending
				item.UpdatedAt = nowText
			}
		case state.WorkPending, state.WorkBlockedOnQuestion, state.WorkBlockedOnApproval:
			originalStatus := item.Status
			originalBlockers := len(item.BlockedBy)
			item.BlockedBy = lifecycle.UnresolvedBlockers(*item, st)
			if lifecycle.BlockedStatus(originalStatus) && originalBlockers == 0 {
				item.Status = state.WorkPending
				item.UpdatedAt = nowText
			} else if len(item.BlockedBy) == 0 && lifecycle.DependenciesDone(*item, st) {
				item.Status = state.WorkReady
				item.UpdatedAt = nowText
				summary.Ready++
			} else if lifecycle.BlockedStatus(originalStatus) && len(item.BlockedBy) == 0 {
				item.Status = state.WorkPending
				item.UpdatedAt = nowText
			} else if originalBlockers != len(item.BlockedBy) {
				item.UpdatedAt = nowText
			}
		case state.WorkClaimed:
			if claimExpired(*item, now) {
				if lifecycle.DependenciesDone(*item, st) && !lifecycle.HasUnresolvedBlockers(*item, st) {
					item.Status = state.WorkReady
				} else {
					item.Status = state.WorkPending
				}
				item.ClaimedBy = ""
				item.ClaimedAt = ""
				item.ClaimTTLSeconds = 0
				item.UpdatedAt = nowText
				summary.SweptClaims = append(summary.SweptClaims, item.ID)
			}
		}
	}

	impactEvents := contractImpactEvents(st.Work, events, nowText)
	for _, evt := range impactEvents {
		summary.Impacted = append(summary.Impacted, evt.WorkID)
	}

	for _, evt := range impactEvents {
		if err := s.AppendEvent(evt); err != nil {
			return Summary{}, err
		}
	}
	if err := s.AppendEvent(state.Event{
		ID:        fmt.Sprintf("evt-reconcile.completed-%d", time.Now().UTC().UnixNano()),
		Type:      "reconcile.completed",
		Actor:     "workctl",
		CreatedAt: nowText,
		Payload: map[string]any{
			"ready":        summary.Ready,
			"swept_claims": summary.SweptClaims,
			"impacted":     summary.Impacted,
		},
	}); err != nil {
		return Summary{}, err
	}
	if err := s.SaveState(st); err != nil {
		return Summary{}, err
	}

	return summary, nil
}

func claimExpired(item state.WorkItem, now time.Time) bool {
	if item.ClaimTTLSeconds <= 0 || item.ClaimedAt == "" {
		return false
	}
	claimedAt, err := time.Parse(time.RFC3339, item.ClaimedAt)
	if err != nil {
		return false
	}
	return !claimedAt.Add(time.Duration(item.ClaimTTLSeconds) * time.Second).After(now)
}

func contractImpactEvents(items []state.WorkItem, events []state.Event, createdAt string) []state.Event {
	emitted := emittedImpacts(events)
	seen := map[string]bool{}
	var impactEvents []state.Event
	for _, evt := range events {
		if evt.Type != "contract.changed" {
			continue
		}
		contractID, ok := evt.Payload["contract_id"].(string)
		if !ok || contractID == "" {
			continue
		}
		summary, _ := evt.Payload["summary"].(string)
		for _, item := range items {
			if !consumes(item, contractID) {
				continue
			}
			key := impactKey(contractID, item.ID, evt.ID)
			if emitted[key] || seen[key] {
				continue
			}
			seen[key] = true
			impactEvents = append(impactEvents, state.Event{
				ID:        fmt.Sprintf("evt-contract.impacted-%s-%s-%d", contractID, item.ID, time.Now().UTC().UnixNano()),
				Type:      "contract.impacted",
				Actor:     "workctl",
				WorkID:    item.ID,
				CreatedAt: createdAt,
				Payload: map[string]any{
					"change_event_id": evt.ID,
					"contract_id":     contractID,
					"summary":         summary,
					"work_id":         item.ID,
				},
			})
		}
	}
	return impactEvents
}

func emittedImpacts(events []state.Event) map[string]bool {
	emitted := map[string]bool{}
	for _, evt := range events {
		if evt.Type != "contract.impacted" || evt.WorkID == "" {
			continue
		}
		contractID, ok := evt.Payload["contract_id"].(string)
		if !ok || contractID == "" {
			continue
		}
		changeEventID, _ := evt.Payload["change_event_id"].(string)
		emitted[impactKey(contractID, evt.WorkID, changeEventID)] = true
	}
	return emitted
}

func impactKey(contractID string, workID string, changeEventID string) string {
	return contractID + "\x00" + workID + "\x00" + changeEventID
}

func consumes(item state.WorkItem, contractID string) bool {
	for _, consumed := range item.Consumes {
		if consumed == contractID {
			return true
		}
	}
	return false
}
