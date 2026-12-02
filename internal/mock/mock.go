// Package mock produces deterministic local stand-ins for retrieval
// results, answer candidates and tool side effects. No network access is
// used: the same query and seed always produce the same data.
package mock

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/rand"
	"time"

	"branchd/internal/domain"
)

var docTitles = []string{
	"会话分支设计指南",
	"工具副作用幂等性说明",
	"合并冲突处理手册",
	"上下文快照存储方案",
	"有向图遍历实践",
}

var docSources = []string{"local://kb/branching", "local://kb/side-effects", "local://kb/merging"}

var rationalePool = []string{
	"该候选综合了检索文档中的高分段落",
	"该候选优先引用最新分支的上下文",
	"该候选保留了历史分支的措辞",
	"该候选对冲突信息做了中性合并",
}

func seededRand(parts ...string) *rand.Rand {
	h := sha256.Sum256([]byte(joinParts(parts)))
	seed := binary.BigEndian.Uint64(h[:8])
	return rand.New(rand.NewSource(int64(seed)))
}

func joinParts(parts []string) string {
	out := ""
	for _, p := range parts {
		out += p + "|"
	}
	return out
}

// Retrieval builds a deterministic retrieval result for the given query.
func Retrieval(query string, now time.Time) domain.RetrievalResult {
	rng := seededRand("retrieval", query)
	count := 3 + rng.Intn(2)
	docs := make([]domain.Document, 0, count)
	for i := 0; i < count; i++ {
		title := docTitles[rng.Intn(len(docTitles))]
		docs = append(docs, domain.Document{
			ID:      domain.NewID("doc"),
			Title:   fmt.Sprintf("%s（片段 %d）", title, i+1),
			Snippet: fmt.Sprintf("围绕「%s」的本地 mock 片段 %d，包含分支、快照与副作用要点。", query, i+1),
			Score:   0.55 + rng.Float64()*0.44,
			Source:  docSources[rng.Intn(len(docSources))],
		})
	}
	return domain.RetrievalResult{
		ID:        domain.NewID("retr"),
		Query:     query,
		Documents: docs,
		CreatedAt: now,
	}
}

// Candidates builds deterministic answer candidates for a retrieval.
func Candidates(retrieval domain.RetrievalResult, now time.Time) []domain.AnswerCandidate {
	rng := seededRand("candidates", retrieval.ID, retrieval.Query)
	count := 2 + rng.Intn(2)
	out := make([]domain.AnswerCandidate, 0, count)
	for i := 0; i < count; i++ {
		out = append(out, domain.AnswerCandidate{
			ID:          domain.NewID("cand"),
			RetrievalID: retrieval.ID,
			Text: fmt.Sprintf(
				"候选 %d：基于「%s」的 %d 篇文档，建议保留上下文快照并在合并前检查共享副作用。",
				i+1, retrieval.Query, len(retrieval.Documents),
			),
			Score:     0.6 + rng.Float64()*0.39,
			Rationale: rationalePool[rng.Intn(len(rationalePool))],
		})
	}
	return out
}

var effectTargets = []string{
	"state/ticket.status",
	"state/config.json",
	"docs/session-notes.md",
}

// ToolCall builds a deterministic mocked tool call with one file-like side
// effect. Different branches writing the same target produce distinct
// content so the merge-conflict path is demonstrable. An empty target falls
// back to a deterministic choice from the mock target pool.
func ToolCall(branchID, messageID, query, targetOverride string, now time.Time) domain.ToolCall {
	rng := seededRand("tool", branchID, query)
	target := targetOverride
	if target == "" {
		target = effectTargets[rng.Intn(len(effectTargets))]
	}
	effect := domain.SideEffect{
		ID:         domain.NewID("eff"),
		ToolCallID: "",
		Kind:       "file_write",
		Target:     target,
		EffectKey:  "write:" + target,
		Content: fmt.Sprintf(
			"branch=%s\nquery=%s\nchecksum=%x\n",
			branchID, query, rng.Int63(),
		),
		Replayed:  false,
		CreatedAt: now,
	}
	call := domain.ToolCall{
		ID:          domain.NewID("call"),
		MessageID:   messageID,
		BranchID:    branchID,
		Tool:        "mock.writer",
		Arguments:   map[string]any{"target": target, "query": query},
		Status:      "succeeded",
		CreatedAt:   now,
		SideEffects: []domain.SideEffect{effect},
	}
	call.SideEffects[0].ToolCallID = call.ID
	return call
}
