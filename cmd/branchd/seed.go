package main

import (
	"branchd/internal/domain"
	"branchd/internal/service"
)

// seedDemo creates one session with two diverged branches touching the same
// mocked resource, plus a pending conflicted merge for the compare page.
func seedDemo(svc *service.Service) error {
	session, mainBranch, err := svc.CreateSession("产品评审会话", service.DefaultConfig(1))
	if err != nil {
		return err
	}
	if _, err := svc.SendMessage(session.ID, "整理本次评审的行动项"); err != nil {
		return err
	}

	alpha, err := svc.ForkBranch(session.ID, service.ForkRequest{
		Name:  "alpha-实验",
		Color: "#7ad06d",
	})
	if err != nil {
		return err
	}
	if _, err := svc.SwitchBranch(session.ID, alpha.ID); err != nil {
		return err
	}
	if _, err := svc.SendMessage(
		session.ID, "alpha 方案：强调检索质量",
		service.SendOptions{EffectTarget: "review/action-items.md"},
	); err != nil {
		return err
	}

	if _, err := svc.SwitchBranch(session.ID, mainBranch.ID); err != nil {
		return err
	}
	beta, err := svc.ForkBranch(session.ID, service.ForkRequest{
		Name:  "beta-实验",
		Color: "#f0a35e",
	})
	if err != nil {
		return err
	}
	if _, err := svc.SwitchBranch(session.ID, beta.ID); err != nil {
		return err
	}
	if _, err := svc.SendMessage(
		session.ID, "beta 方案：强调响应延迟",
		service.SendOptions{EffectTarget: "review/action-items.md"},
	); err != nil {
		return err
	}

	preview, err := svc.StartMerge(session.ID, service.MergeRequest{
		SourceID: alpha.ID,
		TargetID: beta.ID,
	})
	if err != nil {
		return err
	}
	_ = preview

	// Leave alpha active so the UI opens on a fork branch.
	if _, err := svc.SwitchBranch(session.ID, alpha.ID); err != nil {
		return err
	}

	// Bump a v2 configuration to demonstrate immutable historical snapshots.
	if _, err := svc.UpdateSessionConfig(session.ID, domain.ModelConfig{
		Provider:    "local-mock",
		Model:       "mock-2",
		Temperature: 0.2,
		MaxTokens:   4096,
	}); err != nil {
		return err
	}
	return nil
}
