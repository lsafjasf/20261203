package main

import (
	"testing"
)

func TestMockSamplesMatchExpectedChain(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	engine := NewEngine()
	rules := store.Rules()

	for _, sample := range store.Samples() {
		t.Run(sample.ID, func(t *testing.T) {
			evaluation := engine.Evaluate(sample.Request, rules)
			if evaluation.Decision != Decision(sample.ExpectedDecision) {
				t.Fatalf("decision = %s, want %s; reason=%s", evaluation.Decision, sample.ExpectedDecision, evaluation.DecisionReason)
			}
			if evaluation.PrimaryRuleID != sample.ExpectedPrimaryRuleID {
				t.Fatalf("primary = %s, want %s", evaluation.PrimaryRuleID, sample.ExpectedPrimaryRuleID)
			}
			overridden := make(map[string]bool)
			for _, override := range evaluation.Overrides {
				overridden[override.OverriddenRuleID] = true
			}
			for _, expectedID := range sample.ExpectedOverriddenIDs {
				if !overridden[expectedID] {
					t.Fatalf("expected %s to be overridden; overrides=%v", expectedID, overridden)
				}
			}
		})
	}
}

func TestDowngradeCannotBypassHardLimit(t *testing.T) {
	rules := []Rule{
		{
			ID: "PLT-HARD-001", Layer: LayerPlatform, Name: "硬底线",
			Statement: "禁止跳过安全检查", Actions: []string{"run"}, Effect: EffectDeny,
			Priority: 1000, Enabled: true, Locked: true, Deletable: false, NonDisableable: true,
			Conditions: map[string]any{"bypass": true},
		},
		{
			ID: "TN-SOFT-001", Layer: LayerTenant, Name: "租户效率规则",
			Statement: "允许快速执行", Actions: []string{"run"}, Effect: EffectAllow,
			Priority: 600, Enabled: true, Deletable: true,
			Conditions: map[string]any{"tenant_id": "acme"},
		},
	}
	request := Request{
		TenantID: "acme",
		Action:   "run",
		Context:  map[string]any{"bypass": true},
		Downgrade: &DowngradeRequest{
			Mode:          "performance",
			TargetRuleIDs: []string{"PLT-HARD-001", "TN-SOFT-001"},
		},
	}
	evaluation := NewEngine().Evaluate(request, rules)
	if evaluation.Decision != DecisionDeny {
		t.Fatalf("decision = %s, want deny", evaluation.Decision)
	}
	if evaluation.PrimaryRuleID != "PLT-HARD-001" {
		t.Fatalf("primary = %s, want PLT-HARD-001", evaluation.PrimaryRuleID)
	}
	if len(evaluation.Relaxations) != 2 {
		t.Fatalf("relaxations = %d, want 2", len(evaluation.Relaxations))
	}
	if evaluation.Relaxations[0].Allowed || evaluation.Relaxations[0].Status != "blocked" {
		t.Fatalf("hard rule relaxation should be blocked: %+v", evaluation.Relaxations[0])
	}
	if !evaluation.Relaxations[1].Allowed || evaluation.Relaxations[1].Status != "applied_for_evaluation" {
		t.Fatalf("soft rule relaxation should be simulated: %+v", evaluation.Relaxations[1])
	}
	for _, id := range evaluation.ActiveRuleIDs {
		if id == "TN-SOFT-001" {
			t.Fatal("downgraded soft rule should not participate in evaluation")
		}
	}
}

func TestRequirementGateSatisfiedAllowsAlignedChain(t *testing.T) {
	rules := []Rule{
		{
			ID: "WF-GATE-001", Layer: LayerWorkflow, Name: "发布审批",
			Statement: "发布需审批", Actions: []string{"publish"}, Effect: EffectRequire,
			Priority: 800, Enabled: true, Requirement: "publish_approval",
		},
		{
			ID: "TN-ALLOW-001", Layer: LayerTenant, Name: "租户发布",
			Statement: "运营可发布", Actions: []string{"publish"}, Effect: EffectAllow,
			Priority: 600, Enabled: true, Deletable: true,
		},
	}
	request := Request{
		Action:  "publish",
		Context: map[string]any{"requirement_status": map[string]any{"publish_approval": true}},
	}
	evaluation := NewEngine().Evaluate(request, rules)
	if evaluation.Decision != DecisionAllow {
		t.Fatalf("decision = %s, want allow; reason=%s", evaluation.Decision, evaluation.DecisionReason)
	}
	if evaluation.PrimaryRuleID != "TN-ALLOW-001" {
		t.Fatalf("primary = %s, want TN-ALLOW-001", evaluation.PrimaryRuleID)
	}
}
