package service

import (
	"encoding/json"
	"fmt"
	"sort"

	"branchd/internal/domain"
	"branchd/internal/graph"
	"branchd/internal/store"
)

// ListBranches returns the branches of a session ordered by creation time.
func (s *Service) ListBranches(sessionID string) []domain.Branch {
	branches := s.store.Branches.Filter(func(b *domain.Branch) bool {
		return b.SessionID == sessionID
	})
	sort.Slice(branches, func(i, j int) bool {
		return branches[i].CreatedAt.Before(branches[j].CreatedAt)
	})
	return branches
}

// branchMessages returns messages authored directly on branchID, time-sorted.
func (s *Service) branchMessages(branchID string) []domain.Message {
	messages := s.store.Messages.Filter(func(m *domain.Message) bool {
		return m.BranchID == branchID
	})
	sort.Slice(messages, func(i, j int) bool {
		return messages[i].CreatedAt.Before(messages[j].CreatedAt)
	})
	return messages
}

// ForkRequest carries optional overrides for the new branch.
type ForkRequest struct {
	Name      string
	MessageID string
	Config    *domain.ModelConfig
	UseLatest bool
	Color     string
}

// ForkBranch creates a new branch from any message on an existing branch.
// The context, retrieval ids and model config are snapshotted at fork time.
func (s *Service) ForkBranch(sessionID string, req ForkRequest) (*domain.Branch, error) {
	session, err := s.session(sessionID)
	if err != nil {
		return nil, err
	}
	source, err := s.branch(session.ActiveBranch)
	if err != nil {
		return nil, err
	}
	if source.SessionID != sessionID {
		return nil, fmt.Errorf("active branch does not belong to session")
	}

	messages := s.branchMessages(source.ID)
	pivot := len(messages) - 1
	if req.MessageID != "" {
		pivot = -1
		for i, msg := range messages {
			if msg.ID == req.MessageID {
				pivot = i
				break
			}
		}
		if pivot < 0 {
			return nil, fmt.Errorf("message %s not found on branch %s: %w",
				req.MessageID, source.ID, store.ErrNotFound)
		}
	}

	now := s.now().UTC()
	snapshotMessages := messages
	var pivotMessageID string
	if pivot >= 0 {
		snapshotMessages = messages[:pivot+1]
		pivotMessageID = messages[pivot].ID
	}
	messageIDs := make([]string, 0, len(snapshotMessages))
	retrievalIDs := []string{}
	for _, msg := range snapshotMessages {
		messageIDs = append(messageIDs, msg.ID)
		if msg.RetrievalID != "" {
			retrievalIDs = append(retrievalIDs, msg.RetrievalID)
		}
	}

	config := source.ModelConfig
	switch {
	case req.Config != nil:
		config = *req.Config
	case req.UseLatest:
		config = DefaultConfig(s.latestConfigVersion(session))
	}

	branch := &domain.Branch{
		ID:                   domain.NewID("br"),
		SessionID:            sessionID,
		Name:                 req.Name,
		ParentID:             source.ID,
		CreatedFromMessageID: pivotMessageID,
		CreatedAt:            now,
		ModelConfig:          config,
		Color:                req.Color,
	}
	if branch.Name == "" {
		branch.Name = fmt.Sprintf("branch-%s", branch.ID[len(branch.ID)-4:])
	}
	if branch.Color == "" {
		branch.Color = "#7ad06d"
	}
	snapshot := &domain.ContextSnapshot{
		ID:           domain.NewID("snap"),
		BranchID:     branch.ID,
		MessageIDs:   messageIDs,
		RetrievalIDs: retrievalIDs,
		CreatedAt:    now,
	}
	branch.ContextSnapshotID = snapshot.ID

	if err := s.store.Branches.Add(*branch); err != nil {
		return nil, err
	}
	if err := s.store.Snapshots.Add(*snapshot); err != nil {
		return nil, err
	}
	return branch, nil
}

func (s *Service) latestConfigVersion(session *domain.Session) int {
	if session.Metadata == nil {
		return 1
	}
	var version int
	if raw, ok := session.Metadata["configVersion"]; ok {
		if _, err := fmt.Sscanf(raw, "%d", &version); err != nil || version == 0 {
			return 1
		}
	}
	if version == 0 {
		return 1
	}
	return version
}

// UpdateSessionConfig bumps the session default configuration version.
// Historical branches keep their own immutable snapshots and are never
// rewritten; only future forks can opt into the new configuration.
func (s *Service) UpdateSessionConfig(sessionID string, config domain.ModelConfig) (int, error) {
	session, err := s.session(sessionID)
	if err != nil {
		return 0, err
	}
	version := s.latestConfigVersion(session) + 1
	config.Version = version
	payload, err := json.Marshal(config)
	if err != nil {
		return 0, err
	}
	err = s.store.Sessions.Update(func(candidate *domain.Session) bool {
		return candidate.ID == sessionID
	}, func(candidate *domain.Session) {
		if candidate.Metadata == nil {
			candidate.Metadata = map[string]string{}
		}
		candidate.Metadata["configVersion"] = fmt.Sprintf("%d", version)
		candidate.Metadata["configDraft"] = string(payload)
		candidate.UpdatedAt = s.now().UTC()
	})
	if err != nil {
		return 0, err
	}
	return version, nil
}

// SwitchResult reports what was restored during a branch switch. No tool is
// re-executed: existing side effects are marked as replayed and returned.
type SwitchResult struct {
	Session         *domain.Session     `json:"session"`
	Branch          *domain.Branch      `json:"branch"`
	ReplayedEffects []domain.SideEffect `json:"replayedEffects"`
	Messages        []domain.Message    `json:"messages"`
}

// SwitchBranch changes the active branch and replays stored side effects
// in-memory only (the persisted effects get a Replayed flag, no new writes).
func (s *Service) SwitchBranch(sessionID, branchID string) (*SwitchResult, error) {
	session, err := s.session(sessionID)
	if err != nil {
		return nil, err
	}
	target, err := s.branch(branchID)
	if err != nil {
		return nil, err
	}
	if target.SessionID != sessionID {
		return nil, fmt.Errorf("branch %s does not belong to session %s", branchID, sessionID)
	}

	gr := graph.New(s.store.Branches.All(), s.store.Merges.All())
	ancestors := gr.Ancestors(branchID)
	calls := s.store.ToolCalls.All()
	replayed := []domain.SideEffect{}
	now := s.now().UTC()
	for i := range calls {
		if !ancestors[calls[i].BranchID] {
			continue
		}
		for j := range calls[i].SideEffects {
			calls[i].SideEffects[j].Replayed = true
			replayed = append(replayed, calls[i].SideEffects[j])
		}
	}
	if err := s.store.ToolCalls.ReplaceAll(calls); err != nil {
		return nil, err
	}

	err = s.store.Sessions.Update(func(candidate *domain.Session) bool {
		return candidate.ID == sessionID
	}, func(candidate *domain.Session) {
		candidate.ActiveBranch = branchID
		candidate.UpdatedAt = now
	})
	if err != nil {
		return nil, err
	}
	session.ActiveBranch = branchID
	session.UpdatedAt = now

	messages := s.VisibleMessages(sessionID, branchID)
	return &SwitchResult{
		Session:         session,
		Branch:          target,
		ReplayedEffects: replayed,
		Messages:        messages,
	}, nil
}

// VisibleMessages returns messages visible on a branch, including messages
// inherited through fork ancestry and resolved merges, in time order.
func (s *Service) VisibleMessages(sessionID, branchID string) []domain.Message {
	gr := graph.New(s.store.Branches.All(), s.store.Merges.All())
	ancestors := gr.Ancestors(branchID)
	messages := s.store.Messages.Filter(func(m *domain.Message) bool {
		return m.SessionID == sessionID && ancestors[m.BranchID]
	})
	sort.Slice(messages, func(i, j int) bool {
		return messages[i].CreatedAt.Before(messages[j].CreatedAt)
	})
	return messages
}

// GraphView returns the serializable branch graph for a session.
func (s *Service) GraphView(sessionID string) graph.View {
	gr := graph.New(s.store.Branches.All(), s.store.Merges.All())
	return gr.RenderView(sessionID, s.store.Branches.All())
}
