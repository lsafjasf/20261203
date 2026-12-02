package assign

import (
	"fmt"
	"time"

	"contractdispatch/internal/domain"
)

// categoryRiskWeight 分类本身的复杂度权重（0-25）。
var categoryRiskWeight = map[string]int{
	"违约":   20,
	"知识产权": 25,
	"争议解决": 18,
	"付款":   15,
	"交付":   12,
	"保密":   10,
	"终止":   8,
	"一般条款": 5,
}

// ComputeRisk 计算单条条款的截止风险。
// 分数 0-100：剩余时间越短、分类越复杂、修订次数越多，分数越高。
func ComputeRisk(clause domain.Clause, now time.Time) domain.RiskBasis {
	factors := make([]string, 0, 4)

	daysRemaining := int(clause.DueDate.Sub(now).Hours() / 24)

	var timeScore int
	switch {
	case daysRemaining < 0:
		timeScore = 55
		factors = append(factors, fmt.Sprintf("已超过截止日期 %d 天", -daysRemaining))
	case daysRemaining == 0:
		timeScore = 50
		factors = append(factors, "截止日期为今天")
	case daysRemaining <= 2:
		timeScore = 40
		factors = append(factors, fmt.Sprintf("仅剩 %d 天到期", daysRemaining))
	case daysRemaining <= 5:
		timeScore = 25
		factors = append(factors, fmt.Sprintf("剩余 %d 天到期", daysRemaining))
	default:
		timeScore = 10
		factors = append(factors, fmt.Sprintf("剩余 %d 天到期，时间充裕", daysRemaining))
	}

	categoryWeight := categoryRiskWeight[clause.Category]
	if categoryWeight == 0 {
		categoryWeight = categoryRiskWeight["一般条款"]
	}
	factors = append(factors, fmt.Sprintf("条款分类「%s」复杂度权重 %d", clause.Category, categoryWeight))

	revisionScore := 0
	if clause.Revision > 0 {
		revisionScore = min(15, clause.Revision*5)
		factors = append(factors, fmt.Sprintf("条款已修订 %d 次，历史变更加分 %d", clause.Revision, revisionScore))
	}

	score := timeScore + categoryWeight + revisionScore
	if score > 100 {
		score = 100
	}

	level := domain.RiskLow
	switch {
	case score >= 65:
		level = domain.RiskHigh
	case score >= 40:
		level = domain.RiskMedium
	}

	return domain.RiskBasis{
		ClauseID:      clause.ID,
		ContractID:    clause.ContractID,
		Score:         score,
		Level:         level,
		DueDate:       clause.DueDate,
		DaysRemaining: daysRemaining,
		Factors:       factors,
		ComputedAt:    now,
	}
}

// ComputeContractRisks 计算合同内全部条款的风险依据。
func ComputeContractRisks(contract domain.Contract, now time.Time) []domain.RiskBasis {
	risks := make([]domain.RiskBasis, 0, len(contract.Clauses))
	for _, clause := range contract.Clauses {
		risk := ComputeRisk(clause, now)
		risk.ContractID = contract.ID
		risks = append(risks, risk)
	}
	return risks
}
