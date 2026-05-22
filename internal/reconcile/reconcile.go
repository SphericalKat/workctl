package reconcile

import (
	"fmt"
	"time"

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
	done := doneWork(st.Work)

	for i := range st.Work {
		item := &st.Work[i]
		switch item.Status {
		case state.WorkPending:
			if len(item.BlockedBy) == 0 && dependenciesDone(item.DependsOn, done) {
				item.Status = state.WorkReady
				item.UpdatedAt = nowText
				summary.Ready++
			}
		case state.WorkClaimed:
			if claimExpired(*item, now) {
				item.Status = state.WorkReady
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

	if err := s.SaveState(st); err != nil {
		return Summary{}, err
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

	return summary, nil
}

func doneWork(items []state.WorkItem) map[string]bool {
	done := make(map[string]bool, len(items))
	for _, item := range items {
		if item.Status == state.WorkDone {
			done[item.ID] = true
		}
	}
	return done
}

func dependenciesDone(dependsOn []string, done map[string]bool) bool {
	for _, id := range dependsOn {
		if !done[id] {
			return false
		}
	}
	return true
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
			key := contractID + "\x00" + item.ID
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
					"contract_id": contractID,
					"summary":     summary,
					"work_id":     item.ID,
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
		emitted[contractID+"\x00"+evt.WorkID] = true
	}
	return emitted
}

func consumes(item state.WorkItem, contractID string) bool {
	for _, consumed := range item.Consumes {
		if consumed == contractID {
			return true
		}
	}
	return false
}
