package service

import (
	"encoding/json"
	"fmt"

	"branchd/internal/domain"
	"branchd/internal/graph"
)

// BranchExport is a self-contained snapshot of one branch, suitable for
// offline comparison or external archival.
type BranchExport struct {
	ExportedAt       string                   `json:"exportedAt"`
	Session          domain.Session           `json:"session"`
	Branch           domain.Branch            `json:"branch"`
	Snapshot         *domain.ContextSnapshot  `json:"snapshot,omitempty"`
	AncestorBranches []domain.Branch          `json:"ancestorBranches"`
	Messages         []domain.Message         `json:"messages"`
	ToolCalls        []domain.ToolCall        `json:"toolCalls"`
	Retrievals       []domain.RetrievalResult `json:"retrievals"`
	Candidates       []domain.AnswerCandidate `json:"candidates"`
	Graph            graph.View               `json:"graph"`
}

// ExportBranch serializes the full visible state of a branch to JSON bytes.
func (s *Service) ExportBranch(sessionID, branchID string) ([]byte, error) {
	session, err := s.session(sessionID)
	if err != nil {
		return nil, err
	}
	branch, err := s.branch(branchID)
	if err != nil {
		return nil, err
	}

	gr := graph.New(s.store.Branches.All(), s.store.Merges.All())
	ancestors := gr.Ancestors(branchID)
	export := BranchExport{
		ExportedAt:       s.now().UTC().Format("2006-01-02T15:04:05Z07:00"),
		Session:          *session,
		Branch:           *branch,
		AncestorBranches: []domain.Branch{},
		Messages:         []domain.Message{},
		ToolCalls:        []domain.ToolCall{},
		Retrievals:       []domain.RetrievalResult{},
		Candidates:       []domain.AnswerCandidate{},
		Graph:            gr.RenderView(sessionID, s.store.Branches.All()),
	}

	if snapshot, ok := s.store.Snapshots.Find(func(candidate *domain.ContextSnapshot) bool {
		return candidate.ID == branch.ContextSnapshotID
	}); ok {
		export.Snapshot = snapshot
	}
	for _, stored := range s.store.Branches.All() {
		if ancestors[stored.ID] {
			export.AncestorBranches = append(export.AncestorBranches, stored)
		}
	}
	retrievalIDs := map[string]bool{}
	for _, msg := range s.store.Messages.All() {
		if msg.SessionID == sessionID && ancestors[msg.BranchID] {
			export.Messages = append(export.Messages, msg)
			if msg.RetrievalID != "" {
				retrievalIDs[msg.RetrievalID] = true
			}
		}
	}
	for _, call := range s.store.ToolCalls.All() {
		if ancestors[call.BranchID] {
			export.ToolCalls = append(export.ToolCalls, call)
		}
	}
	for _, retrieval := range s.store.Retrievals.All() {
		if retrievalIDs[retrieval.ID] {
			export.Retrievals = append(export.Retrievals, retrieval)
			for _, candidate := range s.store.Candidates.All() {
				if candidate.RetrievalID == retrieval.ID {
					export.Candidates = append(export.Candidates, candidate)
				}
			}
		}
	}

	data, err := json.MarshalIndent(export, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal export: %w", err)
	}
	return data, nil
}
