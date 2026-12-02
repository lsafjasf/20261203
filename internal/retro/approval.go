package retro

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"
	"time"
)

type itemView struct {
	Kind     string
	ID       string
	Label    string
	Version  int
	Snapshot map[string]string
	Review   *Review
}

func findItem(state *State, kind, id string) (*itemView, error) {
	switch kind {
	case "timeline":
		for i := range state.Timeline {
			item := &state.Timeline[i]
			if item.ID == id {
				return &itemView{
					Kind: kind, ID: id, Label: item.Title, Version: item.Version,
					Snapshot: map[string]string{
						"occurredAt": item.OccurredAt, "title": item.Title, "detail": item.Detail,
					},
					Review: &item.Review,
				}, nil
			}
		}
	case "hypothesis":
		for i := range state.Hypotheses {
			item := &state.Hypotheses[i]
			if item.ID == id {
				return &itemView{
					Kind: kind, ID: id, Label: item.Statement, Version: item.Version,
					Snapshot: map[string]string{"statement": item.Statement, "confidence": item.Confidence},
					Review:   &item.Review,
				}, nil
			}
		}
	case "owner":
		for i := range state.Owners {
			item := &state.Owners[i]
			if item.ID == id {
				return &itemView{
					Kind: kind, ID: id, Label: item.Name + " · " + item.Role, Version: item.Version,
					Snapshot: map[string]string{
						"targetKind": item.TargetKind, "targetId": item.TargetID,
						"name": item.Name, "role": item.Role,
					},
					Review: &item.Review,
				}, nil
			}
		}
	case "action":
		for i := range state.Actions {
			item := &state.Actions[i]
			if item.ID == id {
				return &itemView{
					Kind: kind, ID: id, Label: item.Title, Version: item.Version,
					Snapshot: map[string]string{
						"title": item.Title, "detail": item.Detail, "owner": item.Owner,
						"dueDate": item.DueDate, "status": item.Status, "hypothesisId": item.HypothesisID,
					},
					Review: &item.Review,
				}, nil
			}
		}
	default:
		return nil, &ValidationError{Message: "unsupported item kind " + kind}
	}
	return nil, &NotFoundError{Kind: kind, ID: id}
}

func setItemVersion(state *State, kind, id string, version int) {
	switch kind {
	case "timeline":
		for i := range state.Timeline {
			if state.Timeline[i].ID == id {
				state.Timeline[i].Version = version
			}
		}
	case "hypothesis":
		for i := range state.Hypotheses {
			if state.Hypotheses[i].ID == id {
				state.Hypotheses[i].Version = version
			}
		}
	case "owner":
		for i := range state.Owners {
			if state.Owners[i].ID == id {
				state.Owners[i].Version = version
			}
		}
	case "action":
		for i := range state.Actions {
			if state.Actions[i].ID == id {
				state.Actions[i].Version = version
			}
		}
	}
}

func approveExisting(state *State, kind, id, by, note string, at time.Time) error {
	item, err := findItem(state, kind, id)
	if err != nil {
		return err
	}
	if by == "" {
		return &ValidationError{Message: "approver is required"}
	}
	previousVersion := item.Version
	stamp := at.UTC().Format(time.RFC3339)
	item.Review.Status = ReviewApproved
	item.Review.ApprovedBy = by
	item.Review.ApprovedAt = stamp
	item.Review.ApprovalNote = note
	item.Review.ReopenedAt = ""
	item.Review.ReopenReason = ""
	item.Review.ReopenEvidenceIDs = nil
	setItemVersion(state, kind, id, previousVersion+1)

	state.Approvals = append(state.Approvals, ApprovalRecord{
		ID:              fmt.Sprintf("APR-%03d", len(state.Approvals)+1),
		TargetKind:      kind,
		TargetID:        id,
		TargetLabel:     item.Label,
		ApprovedBy:      by,
		ApprovedAt:      stamp,
		ItemVersion:     previousVersion,
		ContentHash:     snapshotHash(item.Snapshot),
		ContentSnapshot: cloneMap(item.Snapshot),
		Note:            note,
	})
	return nil
}

func reopenApproved(state *State, kind, id, reason, evidenceID string, at time.Time) bool {
	item, err := findItem(state, kind, id)
	if err != nil || item.Review.Status != ReviewApproved {
		return false
	}
	item.Review.Status = ReviewReopened
	item.Review.ReopenedAt = at.UTC().Format(time.RFC3339)
	item.Review.ReopenReason = reason
	if evidenceID != "" && !contains(item.Review.ReopenEvidenceIDs, evidenceID) {
		item.Review.ReopenEvidenceIDs = append(item.Review.ReopenEvidenceIDs, evidenceID)
	}
	setItemVersion(state, kind, id, item.Version+1)
	state.ReopenLog = append(state.ReopenLog, ReopenRecord{
		ID:            fmt.Sprintf("REO-%03d", len(state.ReopenLog)+1),
		TargetKind:    kind,
		TargetID:      id,
		Reason:        reason,
		EvidenceID:    evidenceID,
		ReopenedAt:    at.UTC().Format(time.RFC3339),
		PreviousState: ReviewApproved,
	})
	return true
}

func snapshotHash(snapshot map[string]string) string {
	keys := make([]string, 0, len(snapshot))
	for key := range snapshot {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var builder strings.Builder
	for _, key := range keys {
		builder.WriteString(key)
		builder.WriteString("=")
		builder.WriteString(snapshot[key])
		builder.WriteString("\n")
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(builder.String())))
}

func cloneMap(source map[string]string) map[string]string {
	result := make(map[string]string, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
