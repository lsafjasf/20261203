package service

import (
	"fmt"

	"branchd/internal/domain"
	"branchd/internal/mock"
	"branchd/internal/store"
)

// SendMessageResult aggregates everything created for one user turn.
type SendMessageResult struct {
	UserMessage domain.Message           `json:"userMessage"`
	Assistant   domain.Message           `json:"assistant"`
	Retrieval   domain.RetrievalResult   `json:"retrieval"`
	Candidates  []domain.AnswerCandidate `json:"candidates"`
	ToolCall    domain.ToolCall          `json:"toolCall"`
}

// SendOptions controls optional mocked behavior of a user turn.
type SendOptions struct {
	// EffectTarget forces the mocked side effect onto one target so tests
	// and demos can make two branches touch the same resource.
	EffectTarget string
}

// SendMessage appends a user turn to the active branch, generating local
// mock retrieval data, answer candidates and a tool side effect.
func (s *Service) SendMessage(sessionID, content string, opts ...SendOptions) (*SendMessageResult, error) {
	session, err := s.session(sessionID)
	if err != nil {
		return nil, err
	}
	branch, err := s.branch(session.ActiveBranch)
	if err != nil {
		return nil, err
	}
	if branch.SessionID != sessionID {
		return nil, fmt.Errorf("active branch does not belong to session")
	}

	now := s.now().UTC()
	existing := s.branchMessages(branch.ID)
	var parentID string
	if len(existing) > 0 {
		parentID = existing[len(existing)-1].ID
	}

	userMsg := domain.Message{
		ID:              domain.NewID("msg"),
		SessionID:       sessionID,
		BranchID:        branch.ID,
		ParentMessageID: parentID,
		Role:            "user",
		Content:         content,
		CreatedAt:       now,
	}
	if err := s.store.Messages.Add(userMsg); err != nil {
		return nil, err
	}

	retrieval := mock.Retrieval(content, now)
	if err := s.store.Retrievals.Add(retrieval); err != nil {
		return nil, err
	}
	candidates := mock.Candidates(retrieval, now)
	for i := range candidates {
		if err := s.store.Candidates.Add(candidates[i]); err != nil {
			return nil, err
		}
	}
	var target string
	if len(opts) > 0 {
		target = opts[0].EffectTarget
	}
	toolCall := mock.ToolCall(branch.ID, "", content, target, now)
	if err := s.store.ToolCalls.Add(toolCall); err != nil {
		return nil, err
	}

	candidateIDs := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		candidateIDs = append(candidateIDs, candidate.ID)
	}
	assistant := domain.Message{
		ID:              domain.NewID("msg"),
		SessionID:       sessionID,
		BranchID:        branch.ID,
		ParentMessageID: userMsg.ID,
		Role:            "assistant",
		Content:         candidates[0].Text,
		ToolCallIDs:     []string{toolCall.ID},
		RetrievalID:     retrieval.ID,
		CandidateIDs:    candidateIDs,
		CreatedAt:       now.Add(1),
	}
	if err := s.store.Messages.Add(assistant); err != nil {
		return nil, err
	}

	err = s.store.Sessions.Update(func(candidate *domain.Session) bool {
		return candidate.ID == sessionID
	}, func(candidate *domain.Session) {
		candidate.UpdatedAt = now
	})
	if err != nil {
		return nil, err
	}

	return &SendMessageResult{
		UserMessage: userMsg,
		Assistant:   assistant,
		Retrieval:   retrieval,
		Candidates:  candidates,
		ToolCall:    toolCall,
	}, nil
}

// MessageDetail returns a message with its retrieval, candidates and calls.
type MessageDetail struct {
	Message    domain.Message           `json:"message"`
	Retrieval  *domain.RetrievalResult  `json:"retrieval,omitempty"`
	Candidates []domain.AnswerCandidate `json:"candidates"`
	ToolCalls  []domain.ToolCall        `json:"toolCalls"`
}

// DetailMessage hydrates all entities referenced by one message.
func (s *Service) DetailMessage(messageID string) (*MessageDetail, error) {
	msg, ok := s.store.Messages.Find(func(candidate *domain.Message) bool {
		return candidate.ID == messageID
	})
	if !ok {
		return nil, fmt.Errorf("message %s: %w", messageID, store.ErrNotFound)
	}
	detail := &MessageDetail{
		Message:    *msg,
		Candidates: []domain.AnswerCandidate{},
		ToolCalls:  []domain.ToolCall{},
	}
	if msg.RetrievalID != "" {
		if retrieval, ok := s.store.Retrievals.Find(func(r *domain.RetrievalResult) bool {
			return r.ID == msg.RetrievalID
		}); ok {
			detail.Retrieval = retrieval
			detail.Candidates = s.store.Candidates.Filter(func(c *domain.AnswerCandidate) bool {
				return c.RetrievalID == msg.RetrievalID
			})
		}
	}
	for _, callID := range msg.ToolCallIDs {
		if call, ok := s.store.ToolCalls.Find(func(c *domain.ToolCall) bool {
			return c.ID == callID
		}); ok {
			detail.ToolCalls = append(detail.ToolCalls, *call)
		}
	}
	return detail, nil
}

// ListRetrievals returns all mocked retrieval results for a session.
func (s *Service) ListRetrievals(sessionID string) []domain.RetrievalResult {
	messageIDs := map[string]bool{}
	for _, msg := range s.store.Messages.Filter(func(m *domain.Message) bool {
		return m.SessionID == sessionID
	}) {
		messageIDs[msg.ID] = true
	}
	var out []domain.RetrievalResult
	for _, retrieval := range s.store.Retrievals.All() {
		for _, msg := range s.store.Messages.All() {
			if msg.RetrievalID == retrieval.ID && messageIDs[msg.ID] {
				out = append(out, retrieval)
				break
			}
		}
	}
	return out
}
