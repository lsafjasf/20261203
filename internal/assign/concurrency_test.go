package assign

import (
	"sync"
	"testing"

	"contractdispatch/internal/domain"
)

func TestConcurrentDispatchSameContractSerializes(t *testing.T) {
	engine, st := testEngine(t)
	if _, err := engine.ParseContract(demoInput()); err != nil {
		t.Fatalf("parse: %v", err)
	}

	const goroutines = 20
	var wg sync.WaitGroup
	errs := make(chan error, goroutines)
	wg.Add(goroutines)
	for range goroutines {
		go func() {
			defer wg.Done()
			errs <- engine.DispatchContract("c1")
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent dispatch error: %v", err)
		}
	}

	assignments, err := st.LoadAssignments()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	// 每个条款恰好一条分派，锁保证不会出现重复写入或丢失。
	seen := map[string]int{}
	for _, a := range assignments {
		seen[a.ClauseID]++
	}
	for _, clause := range []string{"k1", "k2", "k3"} {
		if seen[clause] != 1 {
			t.Fatalf("clause %s assignment count = %d, want 1", clause, seen[clause])
		}
	}

	// 容量约束在并发下依然成立。
	reviewers, _ := st.LoadReviewers()
	caps := map[string]int{}
	for _, r := range reviewers {
		caps[r.ID] = r.Capacity
	}
	load := map[string]int{}
	for _, a := range assignments {
		if a.Status == domain.StatusBlocked {
			continue
		}
		load[a.ReviewerID]++
		if load[a.ReviewerID] > caps[a.ReviewerID] {
			t.Fatalf("reviewer %s over capacity: %d > %d", a.ReviewerID, load[a.ReviewerID], caps[a.ReviewerID])
		}
	}
}

func TestConcurrentDispatchDifferentContractsNoLostWrites(t *testing.T) {
	engine, st := testEngine(t)

	const contractCount = 8
	for i := range contractCount {
		in := ParseInput{
			ContractID: "cc" + string(rune('0'+i)),
			Name:       "并发合同",
			Clauses: []ParseClause{
				{ID: "k1", Title: "付款方式", Text: "价款支付", Version: "v2"},
				{ID: "k2", Title: "保密义务", Text: "机密数据", Version: "v3"},
			},
		}
		if _, err := engine.ParseContract(in); err != nil {
			t.Fatalf("parse %d: %v", i, err)
		}
	}

	var wg sync.WaitGroup
	errs := make(chan error, contractCount*2)
	for i := range contractCount {
		contractID := "cc" + string(rune('0'+i))
		wg.Add(2)
		go func() { defer wg.Done(); errs <- engine.DispatchContract(contractID) }()
		go func() { defer wg.Done(); errs <- engine.DispatchContract(contractID) }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("dispatch error: %v", err)
		}
	}

	assignments, err := st.LoadAssignments()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	// 8 个合同 × 2 条款，每条恰好一个分派，不能因并发丢写。
	if len(assignments) != contractCount*2 {
		t.Fatalf("assignments = %d, want %d", len(assignments), contractCount*2)
	}
	keys := map[string]bool{}
	for _, a := range assignments {
		key := a.ContractID + "/" + a.ClauseID
		if keys[key] {
			t.Fatalf("duplicate assignment for %s", key)
		}
		keys[key] = true
	}
}
